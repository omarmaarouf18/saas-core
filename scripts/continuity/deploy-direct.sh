#!/usr/bin/env bash
#
# scripts/continuity/deploy-direct.sh — deploy production from the owner's
# laptop straight to the VM over SSH, without GitHub (CONTINUITY).
# Runbook: docs/runbooks/GITHUB-DOWN.md. Normal releases use `make release`.
#
# usage: scripts/continuity/deploy-direct.sh [--ref <commit|branch>] [--plan]
#            [--gitlab] [--images <dir>] [--skip-gates] [--allow-older]
#
#   --ref          what to deploy (default: logic-exploitation)
#   --plan         show what is deployed now and what would change, then stop
#                  (builds nothing, changes nothing)
#   --gitlab       use the images the GitLab pipeline built for this commit
#                  (it publishes them only after the gate and E2E passed)
#                  instead of testing and building on this laptop
#   --images DIR   directory with image archives (*.tar.gz) from a decrypted
#                  snapshot.sh, for images the VM cannot pull
#   --skip-gates   deploy without the full local gate and the E2E run
#   --allow-older  deploy a commit that does not contain what is live now
#
# Settings (environment): DEPLOY_HOST (quickdelivery-vm), DEPLOY_USER
# (deploybot), DEPLOY_DIR (the runner's workspace), SSH (ssh),
# DOCKER_BUILD_FLAGS (extra `docker build` flags), GITLAB_IMAGES
# (registry.gitlab.com/omarmaarouf-group/saas-core), CONSOLE_GIT_URL (see
# run-e2e.sh).
set -euo pipefail

DEPLOY_HOST="${DEPLOY_HOST:-quickdelivery-vm}"
DEPLOY_USER="${DEPLOY_USER:-deploybot}"
DEPLOY_DIR="${DEPLOY_DIR:-/home/$DEPLOY_USER/actions-runner/_work/saas-core-deploy/saas-core-deploy}"
SSH="${SSH:-ssh}"
GITLAB_IMAGES="${GITLAB_IMAGES:-registry.gitlab.com/omarmaarouf-group/saas-core}"
REF="logic-exploitation"
PLAN=0
SKIP_GATES=0
GITLAB=0
ALLOW_OLDER=0
IMAGES_DIR=""

die() {
	echo "ERROR: $*" >&2
	exit 1
}

while [ $# -gt 0 ]; do
	case "$1" in
	--ref) REF="${2:?--ref needs a value}"; shift 2 ;;
	--images) IMAGES_DIR="$(cd "${2:?--images needs a directory}" && pwd)"; shift 2 ;;
	--gitlab) GITLAB=1; shift ;;
	--plan) PLAN=1; shift ;;
	--skip-gates) SKIP_GATES=1; shift ;;
	--allow-older) ALLOW_OLDER=1; shift ;;
	*) die "unknown option: $1 (see the header of $0)" ;;
	esac
done

confirm() { # confirm <word> <prompt>
	local answer=""
	read -r -p "$2 Type '$1' to continue: " answer || true
	[ "$answer" = "$1" ] || die "stopped: '$1' was not typed"
}

# Runs a command on the VM as the deploy user, with stdin passed through. Give
# it </dev/null when there is nothing to send: ssh would eat the typed answers.
remote() {
	# shellcheck disable=SC2029,SC2086 # quoted for the remote shell; SSH may carry options
	$SSH "$DEPLOY_HOST" "sudo -n -u $DEPLOY_USER -H bash -c $(printf '%q' "$1")"
}

for tool in git docker python3 tar gzip; do
	command -v "$tool" >/dev/null || die "$tool is not installed"
done
ROOT="$(git rev-parse --show-toplevel)"
cd "$ROOT"
SHA="$(git rev-parse -q --verify "$REF^{commit}")" || die "no such commit: $REF"
SHORT="$(git rev-parse --short "$SHA")"

WORK="$(mktemp -d)"
cleanup() {
	git -C "$ROOT" worktree remove --force "$WORK/saas-core" >/dev/null 2>&1 || true
	rm -rf "$WORK"
}
trap cleanup EXIT
git worktree add -q --detach "$WORK/saas-core" "$SHA"

echo "=== Direct deploy of $SHORT to $DEPLOY_HOST (no GitHub) ==="
STATE="$(remote "uname -m; cat $(printf '%q' "$DEPLOY_DIR/docker-compose.yml") 2>/dev/null || true" </dev/null)" ||
	die "cannot run commands as $DEPLOY_USER on $DEPLOY_HOST over SSH"
case "$(head -n 1 <<<"$STATE")" in
x86_64) PLATFORM=linux/amd64 ;;
aarch64) PLATFORM=linux/arm64 ;;
*) die "unexpected answer from the VM: $(head -n 1 <<<"$STATE")" ;;
esac
LIVE="$(sed -n 's|.*/saas-core-api-gateway:\([0-9a-f]\{40\}\).*|\1|p' <<<"$STATE" | head -n 1)"

if [ -z "$LIVE" ]; then
	echo "Live now: nothing (new VM)"
else
	echo "Live now: ${LIVE:0:8}"
	if ! git merge-base --is-ancestor "$LIVE" "$SHA" 2>/dev/null; then
		[ "$ALLOW_OLDER" -eq 1 ] || die "$SHORT does not contain the live commit ${LIVE:0:8}; use --allow-older only for a deliberate rollback"
		echo "WARNING: $SHORT does not contain the live commit"
	else
		echo "Commits to deploy:"
		git log --oneline "$LIVE..$SHA"
	fi
fi

# The deployment files, made by the same step the normal pipeline runs.
mkdir -p "$WORK/saas-core-deploy" "$WORK/payload/tree"
python3 "$ROOT/scripts/continuity/render_steps.py" sync \
	"$WORK/saas-core/.github/workflows/build-and-publish.yml" "$SHA" >"$WORK/sync.sh"
(cd "$WORK" && bash -e sync.sh) >"$WORK/sync.log" 2>&1 || {
	cat "$WORK/sync.log" >&2
	die "could not build the deployment files"
}
cp -R "$WORK/saas-core-deploy/." "$WORK/payload/tree/"
python3 "$ROOT/scripts/continuity/render_steps.py" deploy \
	"$WORK/saas-core/infrastructure/deploy/deploy.yml" >"$WORK/payload/steps.sh"
cp "$ROOT/scripts/continuity/deploy-remote.sh" "$WORK/saas-core/infrastructure/certs/generate-certs.sh" "$WORK/payload/"

COMPOSE="$WORK/payload/tree/docker-compose.yml"
mapfile -t BUILD < <(sed -n "s|.*/saas-core-\([a-z-]*\):$SHA\$|\1|p" "$COMPOSE")
[ "${#BUILD[@]}" -gt 0 ] || die "no service image for $SHORT in docker-compose.yml"
# The console tag lives in the VM's .env; it is an image tag, not a secret.
# shellcheck disable=SC2016 # expanded on the VM
CONSOLE_TAG="$(remote 'sed -n "s/^KYC_CONSOLE_IMAGE_TAG=//p" "$HOME/.env" 2>/dev/null | tail -n 1' </dev/null)"
mapfile -t OTHER < <(sed -n 's/^    image: *//p' "$COMPOSE" | grep -v ":$SHA\$" |
	sed "s|\${KYC_CONSOLE_IMAGE_TAG[^}]*}|${CONSOLE_TAG}|")

echo "Build here and send: ${BUILD[*]}"
if [ "$PLAN" -eq 1 ]; then
	echo "Other images: ${OTHER[*]}"
	echo "PLAN ONLY: nothing was built or changed"
	exit 0
fi

if [ "$GITLAB" -eq 1 ]; then
	echo "=== Tests: the GitLab pipeline of $SHORT ==="
elif [ "$SKIP_GATES" -eq 1 ]; then
	confirm "skip gates" "This deploys $SHORT to production without tests."
else
	echo "=== Full local gate (stands in for CI Gate) ==="
	if bash scripts/gate-stamp.sh covers "$(git rev-parse "$SHA^{tree}")" full; then
		echo "already passed on this exact tree"
	else
		(cd "$WORK/saas-core" && CI_SCOPE=full ./.githooks/pre-push)
	fi
	echo "=== E2E on a local staging stack (stands in for Release Gate E2E) ==="
	(cd "$WORK/saas-core" && bash "$ROOT/scripts/continuity/run-e2e.sh")
fi

echo "=== Images ==="
: >"$WORK/payload/shipped"
for svc in "${BUILD[@]}"; do
	image="ghcr.io/omarmaarouf18/saas-core-$svc:$SHA"
	if [ "$GITLAB" -eq 1 ]; then
		docker pull -q --platform "$PLATFORM" "$GITLAB_IMAGES/$svc:$SHA" >/dev/null ||
			die "GitLab has no $svc image for $SHORT: did its pipeline pass?"
		docker tag "$GITLAB_IMAGES/$svc:$SHA" "$image"
		echo "pulled $svc"
		continue
	fi
	# shellcheck disable=SC2086 # DOCKER_BUILD_FLAGS is a list of flags
	docker build -q --platform "$PLATFORM" ${DOCKER_BUILD_FLAGS:-} --target prod \
		-f "$WORK/saas-core/services/$svc/Dockerfile" -t "$image" "$WORK/saas-core" >/dev/null
	echo "built $svc"
done

confirm "deploy" "Ready to deploy $SHORT to production ($DEPLOY_HOST)."

echo "=== Sending images ==="
on_vm() { remote "docker image inspect $(printf '%q' "$1") >/dev/null 2>&1" </dev/null; }
for svc in "${BUILD[@]}"; do
	image="ghcr.io/omarmaarouf18/saas-core-$svc:$SHA"
	docker save "$image" | gzip -1 | remote "gunzip | docker load"
done
for image in "${OTHER[@]}"; do
	on_vm "$image" && continue
	tag="${image%@sha256:*}"
	archive="$IMAGES_DIR/$(tr '/:' '__' <<<"$tag").tar.gz"
	if [ -n "$IMAGES_DIR" ] && [ -f "$archive" ]; then
		remote "gunzip | docker load" <"$archive"
		echo "$tag" >>"$WORK/payload/shipped"
	else
		echo "$image is not on the VM; the VM will try to pull it"
	fi
done

echo "=== Deploying ==="
tar -C "$WORK/payload" -czf - . | remote "
	set -e
	d=\$(mktemp -d)
	trap 'rm -rf \"\$d\"' EXIT
	tar -C \"\$d\" -xzf -
	bash \"\$d/deploy-remote.sh\" \"\$d\" $(printf '%q' "$DEPLOY_DIR") $SHA </dev/null
"

echo
echo "Deployed $SHORT without GitHub. When GitHub is back, run 'make push' and"
echo "'make release' for this commit, so GitHub's main matches production again."
