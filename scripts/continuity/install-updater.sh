#!/usr/bin/env bash
#
# scripts/continuity/install-updater.sh — one-time install of the GitLab updater
# on the production VM, run from the owner's laptop (CONTINUITY). Runbook:
# docs/runbooks/GITHUB-DOWN.md. Running it again updates the script and token.
#
# It asks for a GitLab deploy token of the saas-core project with only the
# read_registry scope. The token goes over SSH straight into `docker login` of
# the deploy user; it is not echoed and not kept on this laptop.
#
# Settings (environment): DEPLOY_HOST (quickdelivery-vm), DEPLOY_USER
# (deploybot), SSH (ssh).
set -euo pipefail

DEPLOY_HOST="${DEPLOY_HOST:-quickdelivery-vm}"
DEPLOY_USER="${DEPLOY_USER:-deploybot}"
SSH="${SSH:-ssh}"
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

as_root() { # as_root <script>: stdin is passed through
	# shellcheck disable=SC2029,SC2086 # quoted for the remote shell; SSH may carry options
	$SSH "$DEPLOY_HOST" "sudo -n bash -c $(printf '%q' "set -euo pipefail; $1")"
}

read -r -p "GitLab deploy token username (gitlab+deploy-token-...): " username
[[ "$username" =~ ^[A-Za-z0-9+._-]+$ ]] || {
	echo "ERROR: that is not a token username" >&2
	exit 1
}
read -r -s -p "GitLab deploy token (not shown): " token
echo
printf '%s' "$token" | as_root "sudo -u $DEPLOY_USER -H docker login -u '$username' --password-stdin registry.gitlab.com 2>&1 | grep -x 'Login Succeeded'"
unset token

tar -C "$HERE" -czf - updater.sh quickdelivery-updater.service quickdelivery-updater.timer | as_root "
	d=\$(mktemp -d)
	trap 'rm -rf \"\$d\"' EXIT
	tar -C \"\$d\" -xzf -
	install -d -m 0755 /usr/local/lib/quickdelivery-updater
	install -m 0755 \"\$d/updater.sh\" /usr/local/lib/quickdelivery-updater/updater.sh
	install -m 0644 \"\$d/quickdelivery-updater.service\" \"\$d/quickdelivery-updater.timer\" /etc/systemd/system/
	install -d -m 0755 -o $DEPLOY_USER -g $DEPLOY_USER /var/lib/quickdelivery-updater
	systemctl daemon-reload
	systemctl enable --now quickdelivery-updater.timer
	systemctl start quickdelivery-updater.service
	journalctl --no-pager -n 5 -o cat -u quickdelivery-updater.service
"
echo "Installed. It checks GitLab every 5 minutes and stays quiet while GitHub deploys normally."
