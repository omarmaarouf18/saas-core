#!/usr/bin/env bash
#
# infrastructure/deploy/mongo-users.sh — one MongoDB user per service, instead
# of the shared root (SEC-17). Runbook: docs/runbooks/MONGO-USERS.md.
#
# Run it on the VM as root or deploybot:
#   mongo-users.sh create              create the users and check them. No service
#                                      uses them yet: their connection strings
#                                      wait in ENV_FILE.mongo-users. Running it
#                                      again keeps the passwords that exist and
#                                      sets users and roles right (do that after
#                                      a restore of the database).
#   mongo-users.sh enable [NAME...]    copy the strings into ENV_FILE, for the
#                                      named services or for all
#   mongo-users.sh disable [NAME...]   take them out again: back to MONGO_URI
#   mongo-users.sh status              what each service is set to and really uses
#
# NAME is GATEWAY, AUTH, USER, NOTIFICATION or CHAT. enable and disable only
# edit ENV_FILE and print the compose command that recreates the services.
#
# No password is printed, or passed as a command argument. The root user stays
# for backups, restores and this script, which reads it inside the container.
#
# Settings (environment): MONGO_CONTAINER (saas-mongo), ENV_FILE
# (/home/deploybot/.env), CONTAINER_PREFIX (saas-).
set -euo pipefail
export LC_ALL=C
umask 077

case $- in *x*)
	echo "mongo-users.sh: refusing to run with xtrace (set -x) enabled: it would print passwords" >&2
	exit 2
	;;
esac

MONGO_CONTAINER="${MONGO_CONTAINER:-saas-mongo}"
ENV_FILE="${ENV_FILE:-/home/deploybot/.env}"
CONTAINER_PREFIX="${CONTAINER_PREFIX:-saas-}"
PENDING="$ENV_FILE.mongo-users"

# <NAME> <user> <variable in ENV_FILE with the database name> <default database>
# <NAME>_MONGO_URI is the variable docker-compose.prod.yml reads. "-" means that
# compose passes no name to the service, so the default is always used.
SERVICES=(
	"GATEWAY svc_gateway - gateway_db"
	"AUTH svc_auth AUTH_MONGO_DATABASE auth_db"
	"USER svc_user USER_MONGO_DATABASE user_db"
	"NOTIFICATION svc_notification NOTIFICATION_MONGO_DATABASE notification_db"
	"CHAT svc_chat MONGO_INITDB_DATABASE saas_platform"
)

die() {
	printf 'mongo-users.sh: ERROR: %s\n' "$*" >&2
	exit 1
}

env_get() { # env_get <file> <variable>: its last value, without quotes
	[ -f "$1" ] || return 0
	sed -n "s/^$2=//p" "$1" | tail -n 1 | sed -E "s/[[:space:]]+\$//; s/^\"(.*)\"\$/\1/; s/^'(.*)'\$/\1/"
}

compose_service() { # compose_service <NAME>
	case "$1" in
	GATEWAY) echo api-gateway ;;
	*) echo "${1,,}-service" ;;
	esac
}

selected() { # selected [NAME...]: checks the names; none means all
	local name known
	known=" $(printf '%s\n' "${SERVICES[@]}" | cut -d' ' -f1 | paste -sd' ') "
	[ $# -gt 0 ] || {
		printf '%s\n' "${SERVICES[@]}" | cut -d' ' -f1
		return 0
	}
	for name in "$@"; do
		[[ "$known" == *" $name "* ]] || die "unknown service '$name' (known:$known)"
		printf '%s\n' "$name"
	done
}

# Replace ENV_FILE's content in one step, with its owner and mode kept.
replace_env() { # new content on stdin
	local tmp
	tmp="$(mktemp "$ENV_FILE.XXXXXX")"
	cat >"$tmp"
	[ -s "$tmp" ] || {
		rm -f "$tmp"
		die "refusing to write an empty $ENV_FILE"
	}
	chmod --reference="$ENV_FILE" "$tmp"
	[ "$(id -u)" -ne 0 ] || chown --reference="$ENV_FILE" "$tmp"
	mv "$tmp" "$ENV_FILE"
}

print_next() { # print_next <NAME...>
	local name services=""
	for name in "$@"; do services+=" $(compose_service "$name")"; done
	echo "Nothing is restarted yet. In the deployment folder run:"
	echo "  docker compose --env-file .env up -d --no-deps$services"
	echo "then: $0 status"
}

# Reads one JSON list from stdin: [{user, db, pwd}]. Creates or corrects each
# user, then signs in as it and checks that the other databases are closed.
CREATE_JS='
const want = JSON.parse(require("fs").readFileSync(0, "utf8"));
const open = (user, pwd) => connect("mongodb://" + encodeURIComponent(user) + ":" + encodeURIComponent(pwd) +
  "@127.0.0.1:27017/admin?authSource=admin&serverSelectionTimeoutMS=10000");
const root = open(process.env.MONGO_INITDB_ROOT_USERNAME, process.env.MONGO_INITDB_ROOT_PASSWORD);
for (const w of want) {
  if (root.getSiblingDB(w.db).getCollectionNames().length === 0) {
    throw new Error("database " + w.db + " (for " + w.user + ") is empty or missing: wrong name? Nothing was changed.");
  }
}
for (const w of want) {
  const roles = [{ role: "readWrite", db: w.db }];
  const exists = root.getUser(w.user) !== null;
  if (exists) root.updateUser(w.user, { pwd: w.pwd, roles });
  else root.createUser({ user: w.user, pwd: w.pwd, roles });
  const mine = open(w.user, w.pwd);
  const n = mine.getSiblingDB(w.db).getCollectionNames().length;
  for (const other of [...want.map((o) => o.db).filter((d) => d !== w.db), "admin"]) {
    let refused = false;
    try { mine.getSiblingDB(other).getCollection(other === "admin" ? "system.users" : "x").findOne(); }
    catch (e) { refused = e.code === 13; }
    if (!refused) throw new Error(w.user + " can read " + other);
  }
  print((exists ? "updated " : "created ") + w.user + ": reads and writes " + w.db + " (" + n + " collections), every other database refused");
}
'

cmd_create() {
	local entry name user var db uri pwd json="" lines=""
	for entry in "${SERVICES[@]}"; do
		read -r name user var db <<<"$entry"
		if [ "$var" != "-" ]; then
			uri="$(env_get "$ENV_FILE" "$var")"
			db="${uri:-$db}"
		fi
		[[ "$db" =~ ^[A-Za-z0-9_-]+$ ]] || die "database name of $name is not usable"
		# Keep the password in use, else the waiting one, else make one.
		uri="$(env_get "$ENV_FILE" "${name}_MONGO_URI")"
		[ -n "$uri" ] || uri="$(env_get "$PENDING" "${name}_MONGO_URI")"
		if [ -n "$uri" ]; then
			[[ "$uri" =~ ^mongodb://$user:([0-9a-f]{48})@ ]] || die "${name}_MONGO_URI was not written by this script; remove it first"
			pwd="${BASH_REMATCH[1]}"
		else
			pwd="$(openssl rand -hex 24)"
		fi
		json+="${json:+,}{\"user\":\"$user\",\"db\":\"$db\",\"pwd\":\"$pwd\"}"
		lines+="${name}_MONGO_URI=mongodb://$user:$pwd@mongo:27017/?authSource=admin"$'\n'
	done
	# Saved before the users exist, so that an interrupted run loses no password.
	printf '%s' "$lines" >"$PENDING"
	chmod 600 "$PENDING"
	[ "$(id -u)" -ne 0 ] || chown --reference="$ENV_FILE" "$PENDING"
	printf '[%s]' "$json" | docker exec -i "$MONGO_CONTAINER" mongosh --quiet --norc --nodb --eval "$CREATE_JS" ||
		die "the users are not ready; no service was changed"
	echo "Users ready. A service uses its own user only after 'enable': see $0 status"
}

cmd_enable() {
	local names name line add=""
	names="$(selected "$@")"
	mapfile -t names <<<"$names"
	for name in "${names[@]}"; do
		line="$(env_get "$PENDING" "${name}_MONGO_URI")"
		[ -n "$line" ] || die "no waiting string for $name: run '$0 create' first"
		add+="${name}_MONGO_URI=$line"$'\n'
	done
	{
		without "${names[@]}"
		printf '%s' "$add"
	} | replace_env
	print_next "${names[@]}"
}

cmd_disable() {
	local names
	names="$(selected "$@")"
	mapfile -t names <<<"$names"
	[ -n "$(env_get "$ENV_FILE" MONGO_URI)" ] || die "$ENV_FILE has no MONGO_URI to go back to"
	without "${names[@]}" | replace_env
	print_next "${names[@]}"
}

without() { # without <NAME...>: ENV_FILE less their lines, ending in a newline
	local pattern
	pattern="$(printf '%s|' "$@")"
	sed -E "/^(${pattern%|})_MONGO_URI=/d" "$ENV_FILE" | awk 1
}

cmd_status() {
	local entry name user container set_to uses
	for entry in "${SERVICES[@]}"; do
		read -r name user _ <<<"$entry"
		container="$CONTAINER_PREFIX$(compose_service "$name")"
		set_to="shared"
		[ -z "$(env_get "$ENV_FILE" "${name}_MONGO_URI")" ] || set_to="$user"
		uses="$(docker inspect --format '{{range .Config.Env}}{{println .}}{{end}}' "$container" 2>/dev/null |
			sed -nE 's|^MONGO_URI=mongodb://([^:@/]*):.*|\1|p' || true)"
		printf '%-26s .env: %-17s running with: %s\n' "$container" "$set_to" "${uses:-not found}"
	done
}

[ $# -ge 1 ] || {
	sed -n '/^# Run it/,/^# (\/home/p' "$0" | sed 's/^# \{0,1\}//' >&2
	exit 2
}
cmd="$1"
shift
[ -r "$ENV_FILE" ] || die "$ENV_FILE is not a readable file"
# Follow a link, so that the real file is replaced and not the link.
ENV_FILE="$(readlink -f "$ENV_FILE")"
PENDING="$ENV_FILE.mongo-users"
case "$cmd" in
create) cmd_create ;;
enable) cmd_enable "$@" ;;
disable) cmd_disable "$@" ;;
status) cmd_status ;;
*) die "unknown command '$cmd' (create, enable, disable, status)" ;;
esac
