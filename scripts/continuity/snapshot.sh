#!/usr/bin/env bash
#
# scripts/continuity/snapshot.sh — encrypted copy of everything that lives only
# on GitHub (CONTINUITY). Runs on the owner's laptop while GitHub still works;
# deploy-direct.sh and docs/runbooks/GITHUB-DOWN.md use the result.
#
# usage: scripts/continuity/snapshot.sh
#
# One directory per run under SNAPSHOT_DIR, every file encrypted with age to
# the production backup key (infrastructure/deploy/backup/backup-recipient.pub):
#   git-<repo>.bundle.age     all branches and tags   (git clone <bundle>)
#   github-<repo>.json.age    issues, pull requests and comments
#   images-<name>.tar.gz.age  the container images production runs now
#   apk-<name>.age            the APKs of the latest mobile release
#   secrets-<name>.age        files the owner put in SECRETS_DIR (GitHub never
#                             shows a stored secret again, so this is the only
#                             way to have a copy)
#   SHA256SUMS
#
# Settings (environment):
#   SNAPSHOT_DIR           ~/quickdelivery-continuity
#   SECRETS_DIR            ~/quickdelivery-secrets (keystores, google-services.json, .p8 ...)
#   KEEP                   snapshots kept on this machine (3)
#   KYC_CONSOLE_IMAGE_TAG  console tag in production (default: tip of its main)
#   SNAPSHOT_SAS_FILE      when set: file (mode 600) with an Azure Blob container
#                          SAS URL (create+write); the snapshot is uploaded there
#   OWNER, REPOS, GIT_BASE GitHub owner, repository names, clone URL prefix
#   SKIP_IMAGES, SKIP_API  1 = leave out images / the parts read with gh
set -euo pipefail
umask 077

ROOT="$(git rev-parse --show-toplevel)"
OWNER="${OWNER:-omarmaarouf18}"
REPOS="${REPOS:-saas-core saas-core-deploy quick-delivery-mobile kyc-reviewer-console logiclink weft waddify-ios-certificates}"
MOBILE_REPO="quick-delivery-mobile"
GIT_BASE="${GIT_BASE:-https://github.com/$OWNER}"
SNAPSHOT_DIR="${SNAPSHOT_DIR:-$HOME/quickdelivery-continuity}"
SECRETS_DIR="${SECRETS_DIR:-$HOME/quickdelivery-secrets}"
KEEP="${KEEP:-3}"
RECIPIENTS="$ROOT/infrastructure/deploy/backup/backup-recipient.pub"

die() {
	echo "ERROR: $*" >&2
	exit 1
}
for tool in git age sha256sum gzip curl; do
	command -v "$tool" >/dev/null || die "$tool is not installed"
done
[ "${SKIP_IMAGES:-0}" = 1 ] || command -v docker >/dev/null || die "docker is not installed (or set SKIP_IMAGES=1)"
[ "${SKIP_API:-0}" = 1 ] || command -v gh >/dev/null || die "gh is not installed (or set SKIP_API=1)"

STAMP="$(date -u +%Y%m%dT%H%M%SZ)"
CACHE="$SNAPSHOT_DIR/cache"
OUT="$SNAPSHOT_DIR/$STAMP.partial"
mkdir -p "$CACHE" "$OUT"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK" "$OUT"' EXIT

seal() { age -R "$RECIPIENTS" -o "$OUT/$1.age"; } # stdin -> encrypted file

echo "=== Git repositories ==="
for repo in $REPOS; do
	mirror="$CACHE/$repo.git"
	if [ -d "$mirror" ]; then
		git -C "$mirror" remote update --prune >/dev/null
	else
		git clone -q --mirror "$GIT_BASE/$repo.git" "$mirror"
	fi
	if [ -z "$(git -C "$mirror" for-each-ref --count=1)" ]; then
		echo "empty $repo"
		continue
	fi
	git -C "$mirror" bundle create -q "$WORK/$repo.bundle" --all
	git -C "$mirror" bundle verify -q "$WORK/$repo.bundle"
	seal "git-$repo.bundle" <"$WORK/$repo.bundle"
	rm "$WORK/$repo.bundle"
	echo "ok $repo"
done

if [ "${SKIP_API:-0}" != 1 ]; then
	echo "=== Issues, pull requests, latest APKs ==="
	for repo in $REPOS; do
		{
			gh api --paginate "repos/$OWNER/$repo/issues?state=all&per_page=100"
			gh api --paginate "repos/$OWNER/$repo/issues/comments?per_page=100"
			gh api --paginate "repos/$OWNER/$repo/pulls/comments?per_page=100"
		} >"$WORK/$repo.json"
		seal "github-$repo.json" <"$WORK/$repo.json"
		rm "$WORK/$repo.json"
	done
	mkdir "$WORK/apk"
	gh release download --repo "$OWNER/$MOBILE_REPO" --pattern '*.apk' --dir "$WORK/apk"
	for f in "$WORK"/apk/*.apk; do seal "apk-$(basename "$f")" <"$f"; done
	rm -r "$WORK/apk"
fi

if [ "${SKIP_IMAGES:-0}" != 1 ]; then
	echo "=== Container images ==="
	console="${KYC_CONSOLE_IMAGE_TAG:-$(git -C "$CACHE/kyc-reviewer-console.git" rev-parse main)}"
	git -C "$CACHE/saas-core-deploy.git" show main:docker-compose.yml |
		sed -n 's/^    image: *//p' | sed "s|\${KYC_CONSOLE_IMAGE_TAG[^}]*}|$console|" | sort -u >"$WORK/images"
	while read -r image; do
		tag="${image%@sha256:*}"
		docker image inspect "$image" >/dev/null 2>&1 || docker pull -q --platform linux/amd64 "$image" >/dev/null
		# Saved by tag: an image saved by digest loads without any name.
		[ "$tag" = "$image" ] || docker tag "$image" "$tag"
		docker save "$tag" </dev/null | gzip -1 | seal "images-$(tr '/:' '__' <<<"$tag").tar.gz"
		echo "ok $tag"
	done <"$WORK/images"
fi

echo "=== Secrets ==="
found=0
if [ -d "$SECRETS_DIR" ]; then
	while IFS= read -r -d '' f; do
		seal "secrets-$(basename "$f")" <"$f"
		found=$((found + 1))
	done < <(find "$SECRETS_DIR" -maxdepth 1 -type f -print0)
fi
if [ "$found" -eq 0 ]; then
	echo "WARNING: no files in $SECRETS_DIR; this snapshot has NO copy of the GitHub secrets"
else
	echo "ok $found files"
fi

(cd "$OUT" && sha256sum -- *.age >SHA256SUMS)

if [ -n "${SNAPSHOT_SAS_FILE:-}" ]; then
	echo "=== Upload ==="
	[ "$(stat -c %a "$SNAPSHOT_SAS_FILE")" = 600 ] || die "$SNAPSHOT_SAS_FILE must have mode 600"
	sas="$(head -n 1 "$SNAPSHOT_SAS_FILE" | tr -d '\r\n\t ')"
	[[ "$sas" == https://*.blob.core.windows.net/*\?* ]] || die "$SNAPSHOT_SAS_FILE does not hold a container SAS URL"
	for f in "$OUT"/*; do
		# The URL is a secret: curl reads it from stdin, not from its arguments.
		code="$(printf 'url = "%s/continuity/%s/%s?%s"\n' "${sas%%\?*}" "$STAMP" "$(basename "$f")" "${sas#*\?}" |
			curl -K - -sS --retry 3 --upload-file "$f" -H 'x-ms-blob-type: BlockBlob' -o /dev/null -w '%{http_code}')"
		[ "$code" = 201 ] || die "upload of $(basename "$f") failed: HTTP $code"
	done
fi

mv "$OUT" "$SNAPSHOT_DIR/$STAMP"
find "$SNAPSHOT_DIR" -mindepth 1 -maxdepth 1 -type d -regextype posix-extended -regex '.*/[0-9]{8}T[0-9]{6}Z' |
	sort | head -n "-$KEEP" | while IFS= read -r old; do rm -rf -- "$old"; done
echo "SNAPSHOT OK: $SNAPSHOT_DIR/$STAMP ($(du -sh "$SNAPSHOT_DIR/$STAMP" | cut -f1))"
[ -n "${SNAPSHOT_SAS_FILE:-}" ] || echo "This copy is on this laptop only: set SNAPSHOT_SAS_FILE, or copy it to another disk."
