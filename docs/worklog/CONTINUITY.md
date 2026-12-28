# Worklog: CONTINUITY — deploy without GitHub

## Task and scope
- Task ID: CONTINUITY
- Item IDs covered: none (owner request, 2026-12-25)
- Allowed paths: `scripts/continuity/**`, `scripts/test_continuity.sh`, `.gitlab-ci.yml`, `docs/runbooks/GITHUB-DOWN.md`, `docs/README.md` (one row), `scripts/test_changed_scope.sh` (one line), `scripts/release.sh`, `scripts/test_release.sh`, `docs/RELEASE.md`, `docs/runbooks/MONITORING.md` (one row), this file, and one new hot-path file, `.github/workflows/mirror-gitlab.yml`: the owner asked for GitLab to follow GitHub by itself. For the automatic takeover also `infrastructure/deploy/deploy.yml` (one step) and `infrastructure/deploy/monitor/**` (one check).
- Branch: created from logic-exploitation

## Decisions taken
- GitLab holds the code copy, tests and images (owner's choice). It has no access to the VM.
- `deploy-direct.sh` renders the `run:` blocks of `deploy.yml` instead of copying them, so the two paths cannot drift. `scripts/test_continuity.sh` fails when a workflow change is not supported.
- Automatic takeover (owner request, second pull request): the VM pulls from GitLab instead of GitLab reaching the VM, so GitLab needs no production access. It triggers on "this release is not running after 10 minutes", not on "GitHub is unreachable", because the usual failure is stuck runners. Only for one VM; several servers need another design.
- The updater deploys only descendants of the running commit that were never tried on the VM. `deploy.yml` got one step so that a delayed GitHub job cannot replace a newer takeover.
- The GitLab pipeline runs on `main` and by hand only, because of the monthly minutes quota. On `main` it waits 20 minutes and ends at once if GitHub has deployed the commit. A CI variable on the push was not used for this: GitLab refuses the whole pipeline when the project does not allow such variables.

- `make release` pushes to GitLab and GitHub itself (owner request); the mirror workflow is the safety net. GitLab goes first, because the GitHub push starts the mirror, which would move GitLab's `main` during the push. The pre-push gate runs once per side; it is not bypassed for either.

## Changes per commit (message only — NO SHAs)
1. `feat(CONTINUITY): deploy production without GitHub`
2. `feat(CONTINUITY): release to GitHub and GitLab together`
3. `fix(CONTINUITY): follow rebased branches and the Flutter version of ci.yml`
4. `feat(CONTINUITY): deploy from GitLab by itself when GitHub does not`
5. `ci(CONTINUITY): let the GitLab pipeline be started through the API`
6. `fix(CONTINUITY): get the Flutter packages before the GitLab gate`
7. `feat(CONTINUITY): spend GitLab minutes only when GitHub does not deploy`
8. `fix(CONTINUITY): keep older releases out after a deploy from GitLab`

## Verification
- Drill on a throwaway VM container (sshd, its own Docker, no internet): first deploy to an empty VM, upgrade to a newer commit, and a deploy with a broken user-service that rolled back. All 5 services answered the deploy.yml health checks after each.
- `mirror-gitlab.yml`: its first run copied all 7 repositories to GitLab.
- Takeover drill on a throwaway VM with a local registry in place of GitLab: the updater waited its grace time, deployed the newer release with all 5 health checks passing, stayed quiet afterwards, and left a manual rollback alone.
- `snapshot.sh` with a test key: repositories restored from the encrypted bundles.
- `run-e2e.sh`: the E2E suite passed on its staging stack, with the console built from git.
- `scripts/test_continuity.sh` and `scripts/test_release.sh`: all tests pass.
- First real takeover (2026-12-26): a release pushed to GitLab only passed `gate`, `e2e` and `publish` there. The updater on the VM waited 10 minutes, deployed it by itself, all 5 health checks passed, and it has reported "up to date" since.

## Unverified
- The drill used stand-in base images (package downloads were blocked), a chat image built from the weft source, and test secrets.
- `deploy-direct.sh` without `--skip-gates`, `--gitlab`, and the images, `gh` and upload parts of `snapshot.sh` have not been run end to end.

- A release to both sides after a GitLab-only one has not been made yet. Until it is made, any run of `deploy.yml` in saas-core-deploy puts the older release back, because the copy there does not have the step that refuses it.

## Follow-ups / out-of-lane findings
- The updater's GitLab token (scope `read_registry`) expires on 2027-12-25.
- `RELEASE_GITLAB=1 make release` failed in its own pre-push gate, because the variable reached the cases of `scripts/test_release.sh`. Fixed there.
- `make ci-full` always failed: it exports `CI_SCOPE`, which broke five cases of `scripts/test_changed_scope.sh`. Fixed here, because the backup path runs the full gate.
- On a VM without certificates `deploy.yml` generates mTLS keys the containers cannot read (mode 600) and none for the reviewer console. `deploy-remote.sh` works around it; the normal pipeline still has it.
- Two consecutive releases of the side-loaded APKs are signed with different debug keys, so a phone cannot install one over the other.

## Open questions
- none
