# Production Release & Hotfix Guide (WF-RELEASE)

This document describes how to release changes from `logic-exploitation` to production `main`, verify release gates, perform hotfixes, and handle post-deploy verification.

Production deploys automatically when commits land on `main` (via GitHub Actions `build-and-publish.yml` triggering `saas-core-deploy`). Releases are guarded so that untested or failing commits cannot be pushed to `main`.

---

## 1. Quick Release Summary

The release flow is a single guarded command executed by the repository owner:

```bash
# 1. Inspect current status of logic-exploitation vs origin/main & required gates
make release-status

# 2. (Optional) Run a dry-run to verify all guards pass without pushing
RELEASE_DRY_RUN=1 make release

# 3. Perform the release
make release
# Or, if CI runs are currently running, wait for them to finish:
make release RELEASE_WAIT=1
```

---

## 2. Release Commands

### `make release-status`

Inspects the release readiness of `logic-exploitation` without modifying anything (read-only):
- Resolves the HEAD commit of `logic-exploitation` (short SHA).
- Lists all commits ahead of `origin/main` (one line per commit).
- Queries GitHub Actions for the exact SHA (`gh run list --commit <sha>`) to check status and conclusion of the two required release gates:
  - **CI Gate** (`ci.yml`)
  - **Release Gate E2E** (`release-gate-e2e.yml`)
- Reports whether each gate is `completed/success`, `in_progress`, or failed.
- Exits 0 in all cases (unless `gh` CLI is missing), functioning as a non-blocking diagnostic tool.

### `make release`

Executes the guarded release to production `origin/main`. Before any action is taken, `make release` enforces all of the following preconditions:

1. **Current Branch**: Must be on `logic-exploitation`. Refuses if on `main` or any feature branch.
2. **Clean Tree**:
   - No tracked file modifications, staged changes, or uncommitted deletions.
   - Untracked files under tracked project directories (e.g. `services/`, `frontend/`, `scripts/`, `docs/`) cause refusal. Untracked files are only permitted if located in dedicated scratch directories (such as `scratch/` or `tmp/`). All untracked files are listed.
3. **Synchronized with Remote**: Local `logic-exploitation` must match `origin/logic-exploitation`. Run `make push` or `git pull` if diverged.
4. **Fast-Forward Ancestry**: `origin/main` must be an ancestor of `logic-exploitation`. Pushes must be fast-forward only.
5. **Required Gate Success on Exact SHA**:
   - Both **CI Gate** and **Release Gate E2E** must report `status: completed` and `conclusion: success` on the exact HEAD commit.
   - If either gate is queued, in progress, or failed, the release is refused.
   - With `RELEASE_WAIT=1` (or `--wait`), `make release` polls `gh run list --commit` every 30 seconds (up to 30 minutes) until both gates pass.

#### Confirmation and Push Mechanics
Once all preconditions pass:
1. Displays the list of commits ahead of `origin/main` that will be released.
2. Prompts the owner for typed confirmation:
   ```text
   Type 'release' to push <short_sha> to origin/main:
   ```
3. Pushes by exact commit SHA (`<sha>:main`) to GitLab and then to GitHub, guaranteeing that a concurrent push to `logic-exploitation` cannot inadvertently deploy an unverified commit. If one side fails, the other still gets the release, and the command names the missing side and exits non-zero.
4. Verifies `main == <sha>` on each side (`GITLAB_VERIFIED` for GitLab).
5. Prints:
   ```text
   RELEASE_VERIFIED: <short_sha>
   Deploy workflow: https://github.com/omarmaarouf18/saas-core/actions/workflows/build-and-publish.yml
   ```
6. Leaves the owner safely on `logic-exploitation` (never checking out `main`).

When GitHub is unreachable, or with `RELEASE_GITLAB=1 make release` when its Actions are stuck, the release goes to GitLab only: its pipeline tests and builds the commit, and the VM then deploys it. See [runbooks/GITHUB-DOWN.md](runbooks/GITHUB-DOWN.md), which also has the one-time GitLab setup of the laptop.

### `RELEASE_DRY_RUN=1 make release`

Simulates the entire release process:
- Validates all preconditions (branch, clean tree, sync, fast-forward, completed CI & Release Gate runs).
- Displays commits ahead.
- Skips the typed confirmation and remote push.
- Prints `[DRY RUN] All release checks passed. Push would update origin/main to <short_sha>`.

---

## 3. Push Guardrail & Branch Protection

To prevent accidental pushes directly to `main` (such as the incident on 2026-10-26 where an owner remained on local `main`):
1. **`make push` & `.githooks/pre-push` Guard**:
   - Refuses pushes from `main`:
     ```text
     BLOCKED: cannot push directly from 'main'.
     Releases to production must be performed from 'logic-exploitation' via 'make release'.
     Run: git checkout logic-exploitation
     ```
   - Refuses pushes from agent branches (`agent/*`):
     ```text
     BLOCKED: agents never push; the owner merges and pushes from the main worktree
     ```
   - Refuses pushes from any other branch not named `logic-exploitation`.
2. **`make release` State**:
   - After a successful release, the owner remains on `logic-exploitation`.
   - Local `main` does not need to be manually checked out or updated for everyday development.

---

## 4. What to Do When a Gate is Red

If `make release-status` or `make release` reports that a required gate is red (e.g. `failure`):

1. **Do not force or bypass**: Never use `--no-verify` or attempt to bypass branch protection.
2. **Inspect the failure**:
   ```bash
   gh run list --commit <sha>
   gh run view <run-id> --log-failed
   ```
3. **Fix forward on `logic-exploitation`**:
   - If the failure is a lint, test, or contract issue, fix it on a task branch or directly on `logic-exploitation` following standard workflow (`make check && make commit`).
   - Push the fix to `logic-exploitation` via `make push`.
   - Wait for GitHub CI Gate and Release Gate E2E to complete on the new commit SHA.
4. **Re-check status**:
   ```bash
   make release-status
   ```
   Once both gates report `completed/success`, proceed with `make release`.

### Diagnosing Failures: Reading Gateway 502 vs Service 503

When Release Gate E2E fails with HTTP 502 or 503, distinguish between transport-level proxy errors and upstream service-level rejections:

#### 1. Gateway 502 Bad Gateway
- **Response Shape**:
  ```json
  {"error": "service unavailable", "target": "/api/v1/users/"}
  ```
- **Origin**: Generated directly by `services/api-gateway/internal/proxy/proxy.go` (`ErrorHandler`).
- **Meaning**: A transport or connection failure between `api-gateway` and the downstream microservice. Examples include TCP connection refused (`dial tcp ...: connect: connection refused`), network timeout, early connection closure / reset (`connection reset by peer`, `unexpected EOF`), or an unhandled transport breaker failure.
- **Log Signature**: In `api-gateway` container logs:
  ```text
  [PROXY ERROR] <METHOD> <PATH> → <TARGET_URL>: <error>
  [TRAFFIC] <METHOD> <GATEWAY_PATH> → 502 (<latency>)
  ```
- **Action**: Check if downstream container crashed or failed to start (`docker ps -a`, `docker logs <service>`), check mTLS certificate validity, or check whether upstream dropped the connection.

#### 2. Service 503 Service Unavailable
- **Response Shape**:
  ```json
  {"error": "photo storage unavailable", "code": "photo_storage_unavailable", "request_id": "..."}
  ```
- **Origin**: Generated by the backend service itself (e.g. `handlerutil.WriteSafeError` in `user-service`), passed through the gateway proxy preserving the HTTP 503 status and JSON payload.
- **Meaning**: The gateway successfully reached the backend microservice, but the service explicitly rejected the request because an internal subsystem or dependency is unavailable.
- **Log Signature**: In the backend service container logs:
  ```text
  [ERROR] <request_id> photo_storage_unavailable <METHOD> <PATH>: storage not initialized
  ```

#### Case Study: Staging Key Provisioning & 502 Masking (`FIX-E2E-PHOTO`)
During CI Release Gate E2E runs on `logic-exploitation`, photo upload tests failed with `502 {"error": "service unavailable", "target": "/api/v1/users/"}`:
1. **Root Cause 1 (CI Staging Key)**: In CI runners where `.env.staging` did not pre-exist, `scripts/staging_up.sh` copied `.env.staging.example` without replacing placeholder keys. `DOCUMENT_ENCRYPTION_KEY` remained the literal placeholder `CHANGE_ME_64_HEX`. `user-service` failed closed on unusable keys, leaving photo storage uninitialized (`u.storage == nil`).
2. **Root Cause 2 (502 Masking)**: When photo uploads arrived, `user-service` correctly responded with `503 photo_storage_unavailable`. However, `api-gateway`'s transport wrapped calls with `resilience.NewRoundTripper`, which returned an error for HTTP statuses `>= 500`. `httputil.ReverseProxy` treated this as a transport failure, discarded the backend response, and invoked `ErrorHandler`, writing `502 Bad Gateway` to the client.
3. **Resolution**:
   - `scripts/staging_up.sh` provisions `.env.staging` with unique `openssl rand -hex 32` keys and random passwords (mode 600) and propagates credentials to CI environments.
   - `services/api-gateway/internal/proxy/proxy.go` inspects upstream status errors in `ErrorHandler` to pass through upstream 503 and `photo_storage_unavailable` responses rather than masking them with 502.
   - `services/user-service` limits and drains request bodies when storage is unavailable to protect TCP connection state.

---

## 5. Hotfix Workflow (`make hotfix`)

When an urgent production incident requires a fix without pulling in unreleased work from `logic-exploitation`:

```bash
make hotfix NAME=<slug>
```

### Hotfix Steps:
1. **Worktree Creation**:
   - Creates a new worktree at `../saas-core-wt/hotfix-<slug>`.
   - Branches directly from `origin/main` into `hotfix/<slug>`.
   - Installs git hooks and disables direct remote pushing in the hotfix worktree (Layer A push guard).
2. **Implement & Test Fix**:
   - Navigate to the hotfix worktree: `cd ../saas-core-wt/hotfix-<slug>`.
   - Make the minimal required fix.
   - Run scoped tests and commit: `make check && make commit FILES="..." MSG="hotfix: <slug> ..."`.
3. **Integrate into `logic-exploitation`**:
   - Production releases always go through `logic-exploitation` to keep history unified and ensure release gates run.
   - In the main worktree:
     ```bash
     cd "/path/to/repo"
     git checkout logic-exploitation
     git merge --no-ff hotfix/<slug>
     make check
     make push
     ```
4. **Release**:
   - Wait for the CI Gate and Release Gate E2E to pass on the merge commit on `logic-exploitation`.
   - Run `make release`.
5. **Clean Up**:
   ```bash
   make worktree-remove TASK=hotfix-<slug>
   # Or remove worktree directory and delete branch hotfix/<slug>
   ```

---

## 6. Post-Deploy Verification

After `make release` succeeds and `build-and-publish.yml` triggers deployment on the production VM:

1. **Monitor Deployment Workflow**:
   - Visit the printed workflow URL:
     `https://github.com/omarmaarouf18/saas-core/actions/workflows/build-and-publish.yml`
   - Confirm images build and the self-hosted deployment runner completes `deploy.yml`.
2. **Health Checks**:
   - Query gateway health:
     ```bash
     docker exec saas-api-gateway curl -sk https://localhost:8080/health
     ```
   - Check reviewer console health (saas-core ADR-0021):
     ```bash
     curl http://127.0.0.1:8090/healthz
     ```
3. **Encrypted Photo Storage Verification (PROD-PHOTO-STORAGE)**:
   - Follow the post-deploy verification procedure detailed in [docs/DEPLOYMENT.md §9.3](DEPLOYMENT.md#step-93-service-photos-prod-photo-storage):
     - Inspect the encrypted storage volume:
       ```bash
       docker volume inspect saas_platform_service_photos_data --format '{{.Name}} {{.Mountpoint}}'
       docker exec saas-user-service sh -c 'id; ls -ldn /app/data/service_photos'
       ```
     - In the application (as a business owner on a paid plan), upload a test photo for a service and verify it displays on the service card.
     - Verify raw file encryption in the volume:
       ```bash
       docker run --rm --network none -v saas_platform_service_photos_data:/p:ro --entrypoint find mongo:7 /p -type f
       ```
     - Recreate the container to verify persistence:
       ```bash
       cd /home/deploybot/actions-runner/_work/saas-core-deploy/saas-core-deploy && docker compose up -d --force-recreate user-service
       ```
     - Re-open the service card in the app to confirm the photo remains accessible.
     - Delete the test photo via the application.

---

## 7. What Must Pass Before a Release

The gates marked **BLOCKING** must pass on the exact commit. `make release` enforces them by refusing a commit whose `CI Gate` or `Release Gate E2E` run is not green:

| # | Quality Gate Area | Verification Command / Target | Pipeline Job Name | Pass Threshold | Blocking Level |
| :-: | :--- | :--- | :--- | :---: | :---: |
| 1 | **Code Formatting & Repository Integrity** | `gofmt -l .`, SHA check, `scripts/check-go-version.sh`, `scripts/compose-validate.sh` | `ci.yml / lint-formatting` | 0 format issues, 0 broken SHA refs (doc drift is tested in `build-test (shared/infra)`) | **BLOCKING** |
| 2 | **Unit & Module Integration Suites** | `make ci-full` | `ci.yml / build-test` | 100% PASS across all 5 services + `shared/infra` | **BLOCKING** |
| 3 | **Route & Schema Parity Check** | `make backend-frontend-parity-check` | `ci.yml / lint-formatting` (`continue-on-error`) | Report of routes without a consumer in the app or console | Informational |
| 4 | **Inter-Service Schema Contracts** | `make contract-test` | Local gate & `ci.yml / contracts-test` | 100% PASS (0 drift) | **BLOCKING** |
| 5 | **Staging Critical User Journeys (CUJs)** | `go test -v ./tests/e2e -run "TestCUJ_"` | `release-gate-e2e.yml / e2e-release-gate` | 9/9 Journeys Pass (CUJ-A through CUJ-I) | **BLOCKING** |
| 6 | **Systematic API Contract Suite** | `go test -v ./tests/e2e -run "TestContract_"` | `release-gate-e2e.yml / e2e-release-gate` | 100% PASS (HTTP codes & schemas) | **BLOCKING** |
| 7 | **Standalone Security Regression Suite** | `go test -v ./tests/e2e -run "TestSecurity_"` | `release-gate-e2e.yml / e2e-release-gate` | 6/6 Attack Class Test Suites Pass | **BLOCKING** |
| 8 | **Static Security & Vulnerability Analysis** | `gosec ./...` && `govulncheck ./...` | `ci.yml / build-test` | 0 high/critical vulnerabilities | **BLOCKING** |
| 9 | **Client Application Gate** | `cd frontend && flutter test` | `ci.yml / flutter-test` | 100% PASS, 0 analyzer errors | **BLOCKING** |

- **One blocking gate fails**: no release, whatever the reason. Fix forward as in [section 4](#4-what-to-do-when-a-gate-is-red). A flaky result counts as a failure until it is understood.
- **Only a cosmetic or documentation defect is open**: staging is fine, and the owner decides when it goes to production.
- **Hotfixes** go through the same gates ([section 5](#5-hotfix-workflow-make-hotfix)). When GitHub is down, the GitLab pipeline runs the tests ([runbooks/GITHUB-DOWN.md](runbooks/GITHUB-DOWN.md)). The only exception is the owner's production CD hotfix in [CLAUDE.md](../CLAUDE.md): when the deploy pipeline itself is broken, the owner may commit the fix directly to `main` and must fast-forward `logic-exploitation` right after.
- After a hotfix, add a regression test that reproduces the defect, and record the incident in the changelog entry of the fix.

---

## 8. Going Back to the Previous Version

A deploy that fails its health check goes back by itself. To go back by hand, follow [DEPLOYMENT.md §7.4](DEPLOYMENT.md#74-rollback-procedures-automated--manual). It is the only place with those commands.
