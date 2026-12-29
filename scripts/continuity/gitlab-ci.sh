#!/usr/bin/env bash
#
# scripts/continuity/gitlab-ci.sh — the jobs of .gitlab-ci.yml (CONTINUITY).
#
#   gitlab-ci.sh gate      the full local gate (`make ci-full`)
#   gitlab-ci.sh e2e       staging stack + tests/e2e
#   gitlab-ci.sh publish   build the production images and push them to the
#                          GitLab registry (runs only after gate and e2e). On
#                          main also the release that updater.sh deploys.
#
# gate and e2e run in one tools container on the Docker host's network, because
# the scripts they call expect Mongo, Redis and the staging stack on localhost.
set -eu

run_in_tools() {
	docker build -q -t continuity-ci scripts/continuity/ci-image >/dev/null
	docker run --rm --network host -v /var/run/docker.sock:/var/run/docker.sock \
		-v "$PWD:$PWD" -w "$PWD" -e CI=true -e KYC_CONSOLE_IMAGE_TAG -e CONSOLE_GIT_URL \
		continuity-ci bash -euo pipefail -c "$1"
}

# True only when GitHub says that it deployed this commit. No answer, or any
# doubt, means false: then the full pipeline runs, which costs only minutes.
github_deployed() {
	[ "${CI_PIPELINE_SOURCE:-}" = "push" ] || return 1
	# saas-core-deploy is private: without this token (fine-grained, read-only
	# Actions access to that repository) the answer is always "no".
	[ -n "${DEPLOY_STATUS_TOKEN:-}" ] || return 1
	wget -qO- --header "Authorization: Bearer $DEPLOY_STATUS_TOKEN" \
		"https://api.github.com/repos/omarmaarouf18/saas-core-deploy/actions/runs?status=success&per_page=20" 2>/dev/null |
		grep -F "deploy: sync full structure and update image tags to commit $CI_COMMIT_SHA" >/dev/null
}

skip_if_deployed() {
	if github_deployed; then
		echo "GitHub has deployed $CI_COMMIT_SHA; nothing to do here"
		exit 0
	fi
}

passed() { # passed <job>: publish needs this proof from both test jobs
	mkdir -p ci-passed
	echo "$CI_COMMIT_SHA" >"ci-passed/$1"
}

case "${1:-}" in
gate)
	skip_if_deployed
	# The same Mongo/Redis endpoints the gate defaults to on the laptop.
	docker run -d --name gate-mongo -p 27017:27017 -e MONGO_INITDB_ROOT_USERNAME=root \
		-e MONGO_INITDB_ROOT_PASSWORD=devpassword123 mongo:7 >/dev/null
	docker run -d --name gate-redis -p 6380:6379 redis:7-alpine \
		redis-server --requirepass devpassword123 >/dev/null
	# The gate compares against this branch name.
	git rev-parse -q --verify refs/heads/logic-exploitation >/dev/null ||
		git fetch -q origin logic-exploitation:refs/heads/logic-exploitation
	# Without the package config, dart format uses another style and fails.
	run_in_tools '(cd frontend && flutter pub get) && CI_SCOPE=full ./.githooks/pre-push'
	passed gate
	;;
e2e)
	skip_if_deployed
	# The job token can clone the console project once that project allows it.
	export CONSOLE_GIT_URL="${CONSOLE_GIT_URL:-https://gitlab-ci-token:${CI_JOB_TOKEN:-}@gitlab.com/${CI_PROJECT_NAMESPACE:-}/kyc-reviewer-console.git}"
	run_in_tools 'bash scripts/continuity/run-e2e.sh'
	passed e2e
	;;
publish)
	for job in gate e2e; do
		if [ "$(cat "ci-passed/$job" 2>/dev/null)" != "$CI_COMMIT_SHA" ]; then
			echo "$job did not test $CI_COMMIT_SHA, because GitHub has deployed it; nothing to publish"
			exit 0
		fi
	done
	rm -rf ci-passed
	echo "$CI_REGISTRY_PASSWORD" | docker login -u "$CI_REGISTRY_USER" --password-stdin "$CI_REGISTRY"
	# Exactly the services production runs from this repository.
	for svc in $(sed -n 's|.*/saas-core-\([a-z-]*\):IMAGE_TAG$|\1|p' infrastructure/deploy/docker-compose.prod.yml); do
		image="$CI_REGISTRY_IMAGE/$svc:$CI_COMMIT_SHA"
		docker build -q --platform linux/amd64 --target prod -f "services/$svc/Dockerfile" -t "$image" .
		docker push -q "$image"
	done
	# Last, so that a visible release always has its images.
	if [ "$CI_COMMIT_BRANCH" = "main" ]; then
		run_in_tools 'scripts/continuity/build-payload.sh . "$(git rev-parse HEAD)" release-payload'
		printf 'FROM scratch\nCOPY . /\n' |
			docker build -q --platform linux/amd64 --label "release.sha=$CI_COMMIT_SHA" \
				-t "$CI_REGISTRY_IMAGE/release:main" -f - release-payload
		docker push -q "$CI_REGISTRY_IMAGE/release:main"
	fi
	;;
*)
	echo "usage: gitlab-ci.sh gate | e2e | publish" >&2
	exit 2
	;;
esac
