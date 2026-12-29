#!/usr/bin/env bash
#
# scripts/test_mongo_users.sh — every compose stack gives each service its own
# MongoDB user variable with fallback to MONGO_URI, no non-mongo prod service
# receives Mongo root credentials, and the prod compose set matches SERVICES in
# infrastructure/deploy/mongo-users.sh (SEC-17).
#
#   bash scripts/test_mongo_users.sh
#   PROD_COMPOSE=<path> LOCAL_COMPOSE=<path> STAGING_COMPOSE=<path> \
#     MONGO_USERS_SCRIPT=<path> bash scripts/test_mongo_users.sh
#
# No `set -e`: a failing check must be reported, not abort the run.
set -uo pipefail
export LC_ALL=C

SCRIPT_PATH="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/$(basename "${BASH_SOURCE[0]}")"
ROOT="$(git rev-parse --show-toplevel 2>/dev/null || (cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd))"

PROD="${PROD_COMPOSE:-$ROOT/infrastructure/deploy/docker-compose.prod.yml}"
LOCAL="${LOCAL_COMPOSE:-$ROOT/infrastructure/docker-compose.yml}"
STAGING="${STAGING_COMPOSE:-$ROOT/infrastructure/staging/docker-compose.staging.yml}"
USERS_SCRIPT="${MONGO_USERS_SCRIPT:-$ROOT/infrastructure/deploy/mongo-users.sh}"

MONGO_URI_RE='^\$\{([A-Z][A-Z0-9_]*)_MONGO_URI:-\$\{MONGO_URI\}\}$'
fails=0
prod_vars=()
SELF_TEST_TMP=""

cleanup_self_test_tmp() {
	[ -z "$SELF_TEST_TMP" ] || rm -rf "$SELF_TEST_TMP"
}
trap cleanup_self_test_tmp EXIT

ok() { printf 'ok   %s\n' "$1"; }
bad() {
	printf 'FAIL %s\n' "$1"
	fails=$((fails + 1))
}

# Print "<service>\t<key>\t<value>" for every environment entry under top-level
# `services:` (two-space indented service keys), without PyYAML.
parse_compose_envs() {
	python3 - "$1" <<'PY'
import re
import sys


def clean_scalar(s: str) -> str:
    s = s.strip()
    if not s:
        return ""
    if s[0] in ("'", '"'):
        q = s[0]
        end = s.find(q, 1)
        if end != -1:
            return s[1:end]
    return re.sub(r"\s+#.*$", "", s).strip()


path = sys.argv[1]
in_services = False
found_services = False
cur_service = None
in_env = False
env_indent = None
entries = []

with open(path, "r", encoding="utf-8") as fh:
    for raw in fh:
        line = raw.rstrip("\r\n")
        stripped = line.strip()
        if not stripped or stripped.startswith("#"):
            continue
        indent = len(line) - len(line.lstrip(" "))

        if indent == 0:
            if re.match(r"^services:(?:\s*(?:#.*)?)?$", stripped):
                in_services = True
                found_services = True
            else:
                in_services = False
            cur_service = None
            in_env = False
            env_indent = None
            continue

        if not in_services:
            continue

        if indent == 2:
            in_env = False
            env_indent = None
            m = re.match(r"^([A-Za-z0-9_.-]+):(?:\s*(?:#.*)?)?$", stripped)
            cur_service = m.group(1) if m else None
            continue

        if cur_service is None:
            continue

        if indent == 4:
            if in_env and stripped.startswith("- "):
                pass
            elif re.match(r"^environment:(?:\s*(?:#.*)?)?$", stripped):
                in_env = True
                env_indent = None
                continue
            else:
                in_env = False
                env_indent = None
                continue

        if in_env and indent >= 4:
            if env_indent is None:
                env_indent = indent
            if indent != env_indent:
                continue
            if stripped.startswith("- "):
                body = clean_scalar(stripped[2:])
                if "=" in body:
                    k, v = body.split("=", 1)
                    k, v = k.strip(), v.strip()
                else:
                    k, v = body.strip(), ""
                if k:
                    entries.append((cur_service, k, v))
            elif ":" in stripped:
                k, v = stripped.split(":", 1)
                k = k.strip()
                v = clean_scalar(v)
                if k:
                    entries.append((cur_service, k, v))

if not found_services:
    sys.exit(2)

for svc, k, v in entries:
    print(f"{svc}\t{k}\t{v}")
PY
}

# Print "<NAME>_MONGO_URI" for every entry in SERVICES=( ... ) of mongo-users.sh.
parse_script_services() {
	python3 - "$1" <<'PY'
import re
import sys

path = sys.argv[1]
in_array = False
found = False
names = []

with open(path, "r", encoding="utf-8") as fh:
    for raw in fh:
        line = raw.strip()
        if not in_array:
            if re.match(r"^SERVICES=\(\s*(?:#.*)?$", line):
                in_array = True
                found = True
            continue
        if line.startswith(")"):
            in_array = False
            break
        if not line or line.startswith("#"):
            continue
        m = re.match(r"""^["']([A-Za-z0-9_]+)(?:\s|["'])""", line)
        if m:
            names.append(f"{m.group(1)}_MONGO_URI")

if not found or not names:
    sys.exit(2)

for n in names:
    print(n)
PY
}

check_compose() {
	local label="$1" path="$2"
	if [ ! -r "$path" ]; then
		bad "$label: cannot read $path"
		return
	fi

	local env_lines
	if ! env_lines="$(parse_compose_envs "$path")"; then
		bad "$label: no top-level services: block found in $path"
		return
	fi

	local mongo_uri_count=0 bad_mongo_uri=0 dup_x=0 root_leak=0
	local -A x_owner=()
	local -A svc_mongo_count=()
	local svc key val x prev

	while IFS=$'\t' read -r svc key val; do
		[ -n "$svc" ] || continue

		if [ "$key" = "MONGO_URI" ]; then
			mongo_uri_count=$((mongo_uri_count + 1))
			prev="${svc_mongo_count[$svc]:-0}"
			svc_mongo_count[$svc]=$((prev + 1))
			if [ "${svc_mongo_count[$svc]}" -gt 1 ]; then
				bad "$label ($svc): defines MONGO_URI more than once"
				bad_mongo_uri=1
			fi
			if [[ "$val" =~ $MONGO_URI_RE ]]; then
				x="${BASH_REMATCH[1]}"
				if [ -n "${x_owner[$x]:-}" ] && [ "${x_owner[$x]}" != "$svc" ]; then
					bad "$label ($svc): shares ${x}_MONGO_URI with ${x_owner[$x]}"
					dup_x=1
				else
					x_owner[$x]="$svc"
				fi
				if [ "$label" = "prod" ]; then
					prod_vars+=("${x}_MONGO_URI")
				fi
			else
				bad "$label ($svc): MONGO_URI must be \${<X>_MONGO_URI:-\${MONGO_URI}}, got '$val'"
				bad_mongo_uri=1
			fi
		fi

		if [ "$label" = "prod" ] && [ "$svc" != "mongo" ]; then
			if [ "$key" = "MONGO_INITDB_ROOT_USERNAME" ] || [ "$key" = "MONGO_INITDB_ROOT_PASSWORD" ]; then
				bad "prod ($svc): must not receive $key (only mongo may)"
				root_leak=1
			elif [[ "$val" == *MONGO_INITDB_ROOT_USERNAME* ]] || [[ "$val" == *MONGO_INITDB_ROOT_PASSWORD* ]]; then
				bad "prod ($svc): $key must not reference Mongo root credentials"
				root_leak=1
			fi
		fi
	done <<<"$env_lines"

	if [ "$mongo_uri_count" -eq 0 ]; then
		bad "$label: no service defines MONGO_URI in $path"
	elif [ "$bad_mongo_uri" -eq 0 ] && [ "$dup_x" -eq 0 ]; then
		ok "$label: all $mongo_uri_count services use distinct \${<X>_MONGO_URI:-\${MONGO_URI}}"
	fi

	if [ "$label" = "prod" ] && [ "$root_leak" -eq 0 ]; then
		ok "prod: no service other than mongo receives MONGO_INITDB_ROOT_USERNAME or MONGO_INITDB_ROOT_PASSWORD"
	fi
}

check_script_sync() {
	if [ ! -r "$USERS_SCRIPT" ]; then
		bad "cannot read $USERS_SCRIPT"
		return
	fi

	local script_lines
	if ! script_lines="$(parse_script_services "$USERS_SCRIPT")"; then
		bad "no SERVICES table entries found in $USERS_SCRIPT"
		return
	fi

	local script_vars=()
	local -A seen_script=()
	local name dup_script=0
	while IFS= read -r name; do
		[ -n "$name" ] || continue
		if [ -n "${seen_script[$name]:-}" ]; then
			bad "mongo-users.sh SERVICES lists $name more than once"
			dup_script=1
		else
			seen_script[$name]=1
			script_vars+=("$name")
		fi
	done <<<"$script_lines"

	local prod_set="" script_set=""
	if [ "${#prod_vars[@]}" -gt 0 ]; then
		prod_set="$(printf '%s\n' "${prod_vars[@]}" | sort -u | paste -sd' ' -)"
	fi
	if [ "${#script_vars[@]}" -gt 0 ]; then
		script_set="$(printf '%s\n' "${script_vars[@]}" | sort -u | paste -sd' ' -)"
	fi

	if [ -n "$prod_set" ] && [ "$prod_set" = "$script_set" ]; then
		if [ "$dup_script" -eq 0 ]; then
			ok "prod *_MONGO_URI set matches SERVICES in mongo-users.sh ($prod_set)"
		fi
	else
		bad "prod *_MONGO_URI set ($prod_set) differs from SERVICES in mongo-users.sh ($script_set)"
	fi
}

expect_fail() {
	local name="$1" pattern="$2" p="$3" l="$4" s="$5" u="$6"
	local out rc=0
	out="$(SKIP_SELF_TESTS=1 PROD_COMPOSE="$p" LOCAL_COMPOSE="$l" STAGING_COMPOSE="$s" MONGO_USERS_SCRIPT="$u" bash "$SCRIPT_PATH" 2>&1)" || rc=$?
	if [ "$rc" -ne 0 ] && grep -qF -- "$pattern" <<<"$out"; then
		ok "self-test ($name): rejected as expected"
	else
		bad "self-test ($name): expected failure matching '$pattern' (rc=$rc)"
	fi
}

run_self_tests() {
	SELF_TEST_TMP="$(mktemp -d)"
	local tmp="$SELF_TEST_TMP" out rc=0

	cat >"$tmp/good.yml" <<'EOF'
services:
  mongo:
    environment:
      MONGO_INITDB_ROOT_USERNAME: ${MONGO_INITDB_ROOT_USERNAME}
      MONGO_INITDB_ROOT_PASSWORD: ${MONGO_INITDB_ROOT_PASSWORD}
  api-gateway:
    environment:
      MONGO_URI: ${GATEWAY_MONGO_URI:-${MONGO_URI}}
  auth-service:
    environment:
      MONGO_URI: ${AUTH_MONGO_URI:-${MONGO_URI}}
EOF

	cat >"$tmp/good_users.sh" <<'EOF'
#!/usr/bin/env bash
SERVICES=(
	"GATEWAY svc_gateway - gateway_db"
	"AUTH svc_auth AUTH_MONGO_DATABASE auth_db"
)
EOF

	out="$(SKIP_SELF_TESTS=1 PROD_COMPOSE="$tmp/good.yml" LOCAL_COMPOSE="$tmp/good.yml" STAGING_COMPOSE="$tmp/good.yml" MONGO_USERS_SCRIPT="$tmp/good_users.sh" bash "$SCRIPT_PATH" 2>&1)" || rc=$?
	if [ "$rc" -eq 0 ]; then
		ok "self-test (baseline fixture): passes"
	else
		bad "self-test (baseline fixture): expected pass, got rc=$rc"
	fi

	cat >"$tmp/bad_form_prod.yml" <<'EOF'
services:
  mongo:
    environment:
      MONGO_INITDB_ROOT_USERNAME: ${MONGO_INITDB_ROOT_USERNAME}
      MONGO_INITDB_ROOT_PASSWORD: ${MONGO_INITDB_ROOT_PASSWORD}
  api-gateway:
    environment:
      MONGO_URI: ${MONGO_URI}
  auth-service:
    environment:
      MONGO_URI: ${AUTH_MONGO_URI:-${MONGO_URI}}
EOF
	expect_fail "bare MONGO_URI in prod" \
		"FAIL prod (api-gateway): MONGO_URI must be" \
		"$tmp/bad_form_prod.yml" "$tmp/good.yml" "$tmp/good.yml" "$tmp/good_users.sh"

	cat >"$tmp/bad_form_local.yml" <<'EOF'
services:
  api-gateway:
    environment:
      MONGO_URI: ${GATEWAY_MONGO_URI:-${MONGO_URI}}
  auth-service:
    environment:
      MONGO_URI: ${AUTH_MONGO_URI}
EOF
	expect_fail "missing fallback in local" \
		"FAIL local (auth-service): MONGO_URI must be" \
		"$tmp/good.yml" "$tmp/bad_form_local.yml" "$tmp/good.yml" "$tmp/good_users.sh"

	cat >"$tmp/bad_form_staging.yml" <<'EOF'
services:
  api-gateway:
    environment:
      MONGO_URI: ${GATEWAY_MONGO_URI:-${MONGO_URI}}
  auth-service:
    environment:
      - MONGO_URI=${MONGO_URI}
EOF
	expect_fail "list-form bare MONGO_URI in staging" \
		"FAIL staging (auth-service): MONGO_URI must be" \
		"$tmp/good.yml" "$tmp/good.yml" "$tmp/bad_form_staging.yml" "$tmp/good_users.sh"

	cat >"$tmp/shared_x.yml" <<'EOF'
services:
  api-gateway:
    environment:
      MONGO_URI: ${GATEWAY_MONGO_URI:-${MONGO_URI}}
  auth-service:
    environment:
      MONGO_URI: ${GATEWAY_MONGO_URI:-${MONGO_URI}}
EOF
	expect_fail "two services share X" \
		"FAIL local (auth-service): shares GATEWAY_MONGO_URI with api-gateway" \
		"$tmp/good.yml" "$tmp/shared_x.yml" "$tmp/good.yml" "$tmp/good_users.sh"

	cat >"$tmp/root_user_leak.yml" <<'EOF'
services:
  mongo:
    environment:
      MONGO_INITDB_ROOT_USERNAME: ${MONGO_INITDB_ROOT_USERNAME}
      MONGO_INITDB_ROOT_PASSWORD: ${MONGO_INITDB_ROOT_PASSWORD}
  api-gateway:
    environment:
      MONGO_URI: ${GATEWAY_MONGO_URI:-${MONGO_URI}}
      MONGO_INITDB_ROOT_USERNAME: ${MONGO_INITDB_ROOT_USERNAME}
  auth-service:
    environment:
      MONGO_URI: ${AUTH_MONGO_URI:-${MONGO_URI}}
EOF
	expect_fail "root username on non-mongo in prod" \
		"FAIL prod (api-gateway): must not receive MONGO_INITDB_ROOT_USERNAME" \
		"$tmp/root_user_leak.yml" "$tmp/good.yml" "$tmp/good.yml" "$tmp/good_users.sh"

	cat >"$tmp/root_pass_leak.yml" <<'EOF'
services:
  mongo:
    environment:
      MONGO_INITDB_ROOT_USERNAME: ${MONGO_INITDB_ROOT_USERNAME}
      MONGO_INITDB_ROOT_PASSWORD: ${MONGO_INITDB_ROOT_PASSWORD}
  api-gateway:
    environment:
      MONGO_URI: ${GATEWAY_MONGO_URI:-${MONGO_URI}}
  auth-service:
    environment:
      MONGO_URI: ${AUTH_MONGO_URI:-${MONGO_URI}}
      MONGO_INITDB_ROOT_PASSWORD: ${MONGO_INITDB_ROOT_PASSWORD}
EOF
	expect_fail "root password on non-mongo in prod" \
		"FAIL prod (auth-service): must not receive MONGO_INITDB_ROOT_PASSWORD" \
		"$tmp/root_pass_leak.yml" "$tmp/good.yml" "$tmp/good.yml" "$tmp/good_users.sh"

	cat >"$tmp/extra_in_prod.yml" <<'EOF'
services:
  mongo:
    environment:
      MONGO_INITDB_ROOT_USERNAME: ${MONGO_INITDB_ROOT_USERNAME}
      MONGO_INITDB_ROOT_PASSWORD: ${MONGO_INITDB_ROOT_PASSWORD}
  api-gateway:
    environment:
      MONGO_URI: ${GATEWAY_MONGO_URI:-${MONGO_URI}}
  auth-service:
    environment:
      MONGO_URI: ${AUTH_MONGO_URI:-${MONGO_URI}}
  user-service:
    environment:
      MONGO_URI: ${USER_MONGO_URI:-${MONGO_URI}}
EOF
	expect_fail "prod has service missing from mongo-users.sh" \
		"FAIL prod *_MONGO_URI set" \
		"$tmp/extra_in_prod.yml" "$tmp/good.yml" "$tmp/good.yml" "$tmp/good_users.sh"

	cat >"$tmp/extra_in_script.sh" <<'EOF'
#!/usr/bin/env bash
SERVICES=(
	"GATEWAY svc_gateway - gateway_db"
	"AUTH svc_auth AUTH_MONGO_DATABASE auth_db"
	"USER svc_user USER_MONGO_DATABASE user_db"
)
EOF
	expect_fail "mongo-users.sh has service missing from prod" \
		"FAIL prod *_MONGO_URI set" \
		"$tmp/good.yml" "$tmp/good.yml" "$tmp/good.yml" "$tmp/extra_in_script.sh"
}

check_compose prod "$PROD"
check_compose local "$LOCAL"
check_compose staging "$STAGING"
check_script_sync

if [ "${SKIP_SELF_TESTS:-0}" != "1" ]; then
	run_self_tests
fi

if [ "$fails" -ne 0 ]; then
	printf '%d check(s) failed\n' "$fails"
	exit 1
fi
echo "all mongo users checks passed"
