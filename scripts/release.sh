#!/usr/bin/env bash
#
# scripts/release.sh — guarded release to production (WF-RELEASE).
#
# Preconditions:
#   1. Current branch is logic-exploitation
#   2. Clean working tree (untracked files listed; allowed only in standalone
#      scratch directories like scratch/ or tmp/, not under tracked dirs or at root)
#   3. local logic-exploitation == origin/logic-exploitation
#   4. origin/main is an ancestor of logic-exploitation (fast-forward only)
#   5. CI Gate and Release Gate E2E are completed and successful on the exact SHA
#      (no "in progress"; --wait flag polls every 30s up to a limit)
#
# Execution:
#   - Shows commit list ahead of origin/main
#   - Asks for typed confirmation ("release")
#   - Pushes <sha> to main on GitLab, then on GitHub (exact SHA to avoid races).
#     One side failing does not stop the other.
#   - Verifies main == <sha> on each side
#   - Prints GITLAB_VERIFIED / RELEASE_VERIFIED: <short sha> and the deploy
#     workflow run URL
#   - Exits 0 only when both sides have the release; otherwise names the side
#     that is missing and how to finish
#   - Leaves the repository on logic-exploitation
#
# GitHub unreachable: checks 3 and 4 use the last fetched origin refs, check 5 is
# left to the GitLab pipeline, and the release goes to GitLab only. Once that
# pipeline passes, the VM deploys it (docs/runbooks/GITHUB-DOWN.md).
#
# --gitlab (or RELEASE_GITLAB=1 make release): GitHub works but its Actions are
# stuck. Same as above, chosen by hand: GitLab only, tested by its pipeline.
#
# GITLAB_URL overrides the GitLab repository.
#
# RELEASE_DRY_RUN=1 (or --dry-run) performs all checks and confirmation, but skips push.
#
set -euo pipefail

WAIT_FLAG=0
DRY_RUN="${RELEASE_DRY_RUN:-0}"
POLL_INTERVAL="${RELEASE_POLL_INTERVAL:-30}"
POLL_LIMIT="${RELEASE_POLL_LIMIT:-60}"

while [ $# -gt 0 ]; do
	case "$1" in
		--wait) WAIT_FLAG=1; shift ;;
		--dry-run) DRY_RUN=1; shift ;;
		--gitlab) RELEASE_GITLAB=1; shift ;;
		*) echo "Unknown option: $1" >&2; exit 1 ;;
	esac
done

if [ "${RELEASE_WAIT:-0}" = "1" ]; then
	WAIT_FLAG=1
fi

REQUIRED_BRANCH="logic-exploitation"
REQUIRED_WORKFLOWS=("CI Gate" "Release Gate E2E")
GITLAB_URL="${GITLAB_URL:-git@gitlab.com:omarmaarouf-group/saas-core.git}"
# Only for GitLab: do not hang when it is down, and keep the connection open
# while the pre-push gate runs. The way GitHub is reached stays as it was.
GITLAB_SSH="${GIT_SSH_COMMAND:-$(git config core.sshCommand || echo ssh)} -o ConnectTimeout=15 -o ServerAliveInterval=30"
FAILURES=()

git_at() { # git_at <remote or url> <git arguments...>
	if [ "$1" = "$GITLAB_URL" ]; then
		GIT_SSH_COMMAND="$GITLAB_SSH" git "${@:2}"
	else
		git "${@:2}"
	fi
}
main_at() { # main_at <remote or url>: the commit main points to there
	git_at "$1" ls-remote "$1" refs/heads/main | awk '{print $1}'
}

echo "=== Guarded Production Release ==="
if [ "$DRY_RUN" = "1" ]; then
	echo "[DRY RUN MODE ENABLED]"
fi
echo

# 1. Branch check
CURRENT_BRANCH=$(git rev-parse --abbrev-ref HEAD)
if [ "$CURRENT_BRANCH" != "$REQUIRED_BRANCH" ]; then
	FAILURES+=("Current branch is '$CURRENT_BRANCH'; release must be performed from '$REQUIRED_BRANCH'. Switch to it: git checkout $REQUIRED_BRANCH")
fi

# 2. Clean tree check
if ! git diff --quiet; then
	FAILURES+=("Working tree has unstaged modifications to tracked files")
fi
if ! git diff --cached --quiet; then
	FAILURES+=("Index has staged uncommitted changes")
fi

# Check untracked files
UNTRACKED=$(git ls-files --others --exclude-standard)
if [ -n "$UNTRACKED" ]; then
	echo "Untracked files present:"
	echo "$UNTRACKED" | sed 's/^/  /'
	FORBIDDEN_UNTRACKED=()
	while IFS= read -r f; do
		[ -n "$f" ] || continue
		# Dedicated scratch directories like scratch/ and tmp/ are allowed
		case "$f" in
			scratch/*|tmp/*) ;;
			*)
				FORBIDDEN_UNTRACKED+=("$f")
				;;
		esac
	done <<<"$UNTRACKED"

	if [ "${#FORBIDDEN_UNTRACKED[@]}" -gt 0 ]; then
		FAILURES+=("Untracked files found outside scratch directories (allowed only in scratch/ or tmp/): ${FORBIDDEN_UNTRACKED[*]}")
	fi
fi

# 3. Synchronize with remote
GITHUB_UP=1
if ! main_at origin >/dev/null; then
	GITHUB_UP=0
	echo "WARNING: GitHub is not reachable (error above). Comparing with the last fetched origin refs."
fi
GITLAB_UP=1
if ! main_at "$GITLAB_URL" >/dev/null; then
	GITLAB_UP=0
	echo "WARNING: GitLab is not reachable (error above)."
	echo "  First time on this machine? See 'One-time setup' in docs/runbooks/GITHUB-DOWN.md."
fi
TO_GITHUB="$GITHUB_UP"
[ "${RELEASE_GITLAB:-0}" != "1" ] || TO_GITHUB=0
if [ "$TO_GITHUB" -eq 0 ] && [ "$GITLAB_UP" -eq 0 ]; then
	if [ "$GITHUB_UP" -eq 0 ]; then
		FAILURES+=("Neither GitHub nor GitLab is reachable")
	else
		FAILURES+=("--gitlab was given, but GitLab is not reachable")
	fi
fi
git fetch origin logic-exploitation main >/dev/null 2>&1 || true

if ! LOCAL_SHA=$(git rev-parse --verify "refs/heads/${REQUIRED_BRANCH}^{commit}" 2>/dev/null); then
	FAILURES+=("Local branch '$REQUIRED_BRANCH' does not resolve to a commit")
	LOCAL_SHA=""
fi

REMOTE_LOGIC_SHA=$(git rev-parse --verify "refs/remotes/origin/${REQUIRED_BRANCH}^{commit}" 2>/dev/null || true)
if [ -z "$REMOTE_LOGIC_SHA" ]; then
	FAILURES+=("Remote branch 'origin/$REQUIRED_BRANCH' does not exist")
elif [ "$GITHUB_UP" -eq 1 ] && [ -n "$LOCAL_SHA" ] && [ "$LOCAL_SHA" != "$REMOTE_LOGIC_SHA" ]; then
	FAILURES+=("Local $REQUIRED_BRANCH ($LOCAL_SHA) does not match origin/$REQUIRED_BRANCH ($REMOTE_LOGIC_SHA). Run 'make push' or 'git pull' first")
fi

# 4. Fast-forward ancestry check
REMOTE_MAIN_SHA=$(git rev-parse --verify "refs/remotes/origin/main^{commit}" 2>/dev/null || true)
if [ -z "$REMOTE_MAIN_SHA" ]; then
	FAILURES+=("Remote branch 'origin/main' does not exist")
elif [ -n "$LOCAL_SHA" ]; then
	if ! git merge-base --is-ancestor "$REMOTE_MAIN_SHA" "$LOCAL_SHA"; then
		FAILURES+=("origin/main ($REMOTE_MAIN_SHA) is not an ancestor of $REQUIRED_BRANCH ($LOCAL_SHA); fast-forward merge to main is impossible")
	elif [ "$REMOTE_MAIN_SHA" = "$LOCAL_SHA" ]; then
		FAILURES+=("origin/main is already up to date with $REQUIRED_BRANCH ($LOCAL_SHA); nothing to release")
	fi
fi

# 5. Required CI status check on target SHA
if [ -n "$LOCAL_SHA" ] && [ "$TO_GITHUB" -eq 1 ]; then
	if ! command -v gh >/dev/null 2>&1; then
		FAILURES+=("'gh' CLI tool is required to verify workflow runs but was not found on PATH")
	else
		TARGET_SHORT_SHA=$(git rev-parse --short "$LOCAL_SHA")
		echo "Checking required workflows for $TARGET_SHORT_SHA..."

		check_workflows() {
			local json
			json=$(gh run list --commit "$LOCAL_SHA" --json workflowName,name,status,conclusion,url 2>/dev/null || true)
			if [ -z "$json" ]; then
				echo "NONE"
				return 0
			fi
			echo "$json"
		}

		poll_count=0
		while true; do
			RUNS_JSON=$(check_workflows)
			ALL_SUCCESS=1
			ANY_IN_PROGRESS=0
			ANY_FAILED=0
			FAILED_DETAILS=()

			if [ "$RUNS_JSON" = "NONE" ]; then
				ANY_IN_PROGRESS=1
				FAILED_DETAILS+=("No workflow runs found yet for commit $TARGET_SHORT_SHA")
			elif ! command -v jq >/dev/null 2>&1; then
				FAILURES+=("'jq' is required to parse GitHub workflow runs")
				break
			else
				for wf in "${REQUIRED_WORKFLOWS[@]}"; do
					WF_INFO=$(echo "$RUNS_JSON" | jq -r --arg name "$wf" '
						[.[] | select((.workflowName == $name) or (.name == $name))] | first // empty
					')
					if [ -z "$WF_INFO" ] || [ "$WF_INFO" = "null" ]; then
						ANY_IN_PROGRESS=1
						ALL_SUCCESS=0
						FAILED_DETAILS+=("$wf: run not found")
					else
						STATUS=$(echo "$WF_INFO" | jq -r '.status // "unknown"')
						CONCLUSION=$(echo "$WF_INFO" | jq -r '.conclusion // "pending"')
						URL=$(echo "$WF_INFO" | jq -r '.url // ""')
						if [ "$STATUS" = "completed" ] && [ "$CONCLUSION" = "success" ]; then
							:
						elif [ "$STATUS" = "completed" ]; then
							ALL_SUCCESS=0
							ANY_FAILED=1
							FAILED_DETAILS+=("$wf: completed with conclusion '$CONCLUSION' ($URL)")
						else
							ALL_SUCCESS=0
							ANY_IN_PROGRESS=1
							FAILED_DETAILS+=("$wf: status is '$STATUS', conclusion is '$CONCLUSION' ($URL)")
						fi
					fi
				done
			fi

			if [ "$ALL_SUCCESS" -eq 1 ]; then
				echo "All required workflows passed on $TARGET_SHORT_SHA:"
				for wf in "${REQUIRED_WORKFLOWS[@]}"; do
					echo "  ✓ $wf (completed/success)"
				done
				break
			fi

			# If in wait mode and pending/in_progress without definitive failure
			if [ "$WAIT_FLAG" -eq 1 ] && [ "$ANY_FAILED" -eq 0 ] && [ "$poll_count" -lt "$POLL_LIMIT" ]; then
				poll_count=$((poll_count + 1))
				echo "Waiting for workflows to complete (attempt $poll_count/$POLL_LIMIT, polling every ${POLL_INTERVAL}s)..."
				sleep "$POLL_INTERVAL"
				continue
			fi

			# Definite failure or wait disabled or timeout
			for detail in "${FAILED_DETAILS[@]}"; do
				FAILURES+=("Workflow gate unsatisfied: $detail")
			done
			if [ "$ANY_FAILED" -eq 0 ]; then
				FAILURES+=("If GitHub Actions is down, let GitLab test and build this commit instead: RELEASE_GITLAB=1 make release")
			fi
			break
		done
	fi
fi

# Print all failures and exit if any
if [ "${#FAILURES[@]}" -gt 0 ]; then
	echo
	echo "ERROR: Release preconditions failed (${#FAILURES[@]} error(s)):" >&2
	for err in "${FAILURES[@]}"; do
		echo "  - $err" >&2
	done
	exit 1
fi

echo
echo "Commits to release to production:"
git log --oneline "${REMOTE_MAIN_SHA}..${LOCAL_SHA}"
echo
if [ "$TO_GITHUB" -eq 0 ]; then
	echo "This goes to GitLab only. GitHub's checks were not read: the GitLab pipeline tests this"
	echo "commit, and the VM deploys it after the pipeline passed."
	echo
elif [ "$GITLAB_UP" -eq 0 ]; then
	echo "GitLab is not reachable: this goes to GitHub only."
	echo
fi

# Typed confirmation
CONFIRM=""
if [ -n "${RELEASE_CONFIRM:-}" ]; then
	CONFIRM="$RELEASE_CONFIRM"
else
	read -r -p "Type 'release' to confirm release to production: " CONFIRM
fi

if [ "$CONFIRM" != "release" ]; then
	echo "Release aborted by user (input did not match 'release')." >&2
	exit 1
fi

SHORT_SHA=$(git rev-parse --short "$LOCAL_SHA")

if [ "$DRY_RUN" = "1" ]; then
	echo
	echo "[DRY RUN] All preconditions met and confirmation received."
	[ "$GITLAB_UP" -eq 0 ] || echo "[DRY RUN] Would execute: git push $GITLAB_URL ${LOCAL_SHA}:main"
	[ "$TO_GITHUB" -eq 0 ] || echo "[DRY RUN] Would execute: git push origin ${LOCAL_SHA}:main"
	echo "[DRY RUN] Release dry run completed successfully for ${SHORT_SHA}."
	exit 0
fi

# GitLab goes first: pushing to GitHub starts the mirror workflow, which would
# move GitLab's main while this push waits for the pre-push gate.
# What counts is where main points afterwards, not the exit code of the push.
release_to() { # release_to <name> <remote or url>
	echo
	echo "Pushing ${LOCAL_SHA} to main on $1..."
	git_at "$2" push "$2" "${LOCAL_SHA}:refs/heads/main" || true
	[ "$(main_at "$2" || true)" = "$LOCAL_SHA" ]
}

GITLAB_OK=0
if [ "$GITLAB_UP" -eq 1 ] && release_to GitLab "$GITLAB_URL"; then
	GITLAB_OK=1
	echo "GITLAB_VERIFIED: ${SHORT_SHA}"
fi

GITHUB_OK=0
if [ "$TO_GITHUB" -eq 1 ] && release_to GitHub origin; then
	GITHUB_OK=1
	echo
	echo "RELEASE_VERIFIED: ${SHORT_SHA}"
fi

if [ "$GITHUB_OK" -eq 0 ]; then
	{
		echo
		echo "NOT DEPLOYED YET: GitHub's main did not get ${SHORT_SHA}."
		if [ "$GITLAB_OK" -eq 1 ]; then
			echo "  GitLab has it. The VM deploys it about 10 minutes after its pipeline passes (it starts in 20 minutes, or at once by hand)."
			echo "  To deploy sooner, after the pipeline: scripts/continuity/deploy-direct.sh --gitlab"
			echo "  When GitHub works again, run 'make push' and 'make release'."
		else
			echo "  GitLab did not get it either, so nothing will be deployed."
		fi
	} >&2
	exit 1
fi

# Find and print deploy workflow run URL
DEPLOY_URL=""
if command -v gh >/dev/null 2>&1; then
	# Allow brief moment for GitHub to register workflow run on main
	for _ in $(seq 1 3); do
		DEPLOY_JSON=$(gh run list --commit "$LOCAL_SHA" --json workflowName,name,url 2>/dev/null || true)
		if [ -n "$DEPLOY_JSON" ]; then
			DEPLOY_URL=$(echo "$DEPLOY_JSON" | jq -r '
				[.[] | select((.workflowName | test("Build|Deploy|Publish"; "i")) or (.name | test("Build|Deploy|Publish"; "i")))] | first | .url // empty
			' 2>/dev/null || true)
			[ -n "$DEPLOY_URL" ] && break
		fi
		sleep 1
	done
fi

if [ -n "$DEPLOY_URL" ]; then
	echo "Deploy workflow run URL: $DEPLOY_URL"
else
	REPO_URL=$(gh repo view --json url -q .url 2>/dev/null || true)
	if [ -n "$REPO_URL" ]; then
		echo "Deploy workflow runs: ${REPO_URL}/actions"
	else
		echo "Deploy workflow runs: check repository GitHub Actions"
	fi
fi

# Owner remains on logic-exploitation
echo "Current branch remains: $(git rev-parse --abbrev-ref HEAD)"

if [ "$GITLAB_OK" -eq 0 ]; then
	{
		echo
		echo "ERROR: ${SHORT_SHA} is released on GitHub, but GitLab did not get it."
		echo "  The deploy is not affected. mirror-gitlab.yml may still copy it; to do it now:"
		echo "    git push $GITLAB_URL ${LOCAL_SHA}:refs/heads/main"
	} >&2
	exit 1
fi
