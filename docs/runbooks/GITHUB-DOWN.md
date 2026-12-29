# Runbook: deploying when GitHub is down (CONTINUITY)

GitHub Actions stays the normal pipeline ([RELEASE.md](../RELEASE.md)). This
runbook covers an outage, a locked account, or a lost account.

```text
normal:   laptop -> GitHub (CI, GHCR) -> runner on the VM   (and -> GitLab)
backup:   laptop -> GitLab (tests, images) <- the VM looks every 5 minutes
by hand:  laptop (tests, builds) ----------------------> SSH -> VM
```

The backup path works by itself (*Automatic takeover* below). The one by hand is
`scripts/continuity/deploy-direct.sh`, for when GitLab is down too. Both run the
steps of `infrastructure/deploy/deploy.yml`, so pre-flight, health checks and
rollback are the same as in a normal deploy. GitLab never gets access to the VM:
the VM reads from GitLab with a token that can only pull images.

## Automatic takeover

Whoever can merge into `main` on GitLab can deploy to production this way, without
access to the VM. Keep that right to the owner; others open merge requests.

`scripts/continuity/updater.sh` runs on the VM every five minutes. When GitLab has
tested and built a release and the VM is still not running it ten minutes later,
the VM deploys it from GitLab. It does not matter what is stuck on GitHub: the
whole site, Actions, or the runner.

It never deploys a release that

- does not contain the running commit, so an outdated copy cannot roll back;
- was already running or tried on this VM, so a rollback stays rolled back until
  the next release.

A GitHub job that was delayed and starts later waits for a running takeover, and
stops if its commit is older than the running one. When nothing on GitHub was
delayed, GitHub deploys first and the updater does nothing.

| To | On the VM |
|---|---|
| see what it did and why | `journalctl -u quickdelivery-updater.service` |
| stop it for now | `sudo touch /var/lib/quickdelivery-updater/HOLD` (delete the file to resume) |
| clear a reported failure | read the journal, fix and release; or `sudo rm /var/lib/quickdelivery-updater/FAILED` |

It cannot replace a GitHub job that hangs *on the VM* until that job ends, and a
new `weft-saas-chat` or console image still comes from GHCR.

## What depends on GitHub

| What | Where on GitHub | Without GitHub |
|---|---|---|
| Source of all repositories | repositories | GitLab copy (`push-gitlab.sh`), encrypted snapshot (`snapshot.sh`) |
| CI Gate and Release Gate E2E | Actions | GitLab pipeline (`.gitlab-ci.yml`), or the laptop |
| Service images | GHCR | GitLab registry, or built on the laptop |
| `weft-saas-chat` and console images | GHCR | already on the VM; on a new VM from the snapshot |
| Deploy to the VM | self-hosted runner | the updater on the VM, or `deploy-direct.sh` over SSH |
| `make release` | reads Actions results with `gh` | goes to GitLab only, whose pipeline tests the commit |
| Production secrets | not on GitHub: `/home/deploybot/.env` | daily backup ([BACKUP-RESTORE.md](BACKUP-RESTORE.md)) |
| Store and mobile build secrets | Actions secrets, which can never be read back | only what the owner keeps in `~/quickdelivery-secrets` |
| Issues and pull requests | GitHub | GitLab import (one time), encrypted snapshot |
| APK downloads and the forced-update link | GitHub Releases | see *Mobile* below |

## One-time setup

1. GitLab: the projects live in the `omarmaarouf-group` group, private, with the
   same names as on GitHub. `.github/workflows/mirror-gitlab.yml` keeps their
   branches and tags up to date by itself once it has a token: create a GitLab
   personal access token with only the `write_repository` scope, and save it in
   GitHub as the `saas-core` Actions secret `GITLAB_MIRROR_TOKEN`. Renew it before
   it expires; the workflow turns red when it stops working.
2. GitLab, project `kyc-reviewer-console`: *Settings > CI/CD > Job token
   permissions*, add `omarmaarouf-group/saas-core`. The E2E job builds the console
   from there when GHCR is down.
3. GitLab, project `saas-core`: *Build > Pipelines > New pipeline* on
   `logic-exploitation`, once, to see it pass before it is needed. After that it
   runs on every push to `main`, after 20 minutes and only if GitHub has not
   deployed the commit by then. A full run takes about 35 minutes of the 400 a
   month in the Free plan
   (*Settings > Usage quotas* of the group); when they are used up, GitLab builds
   nothing and only `deploy-direct.sh` is left.
   GitLab asks GitHub whether it deployed the commit, and `saas-core-deploy` is
   private, so it needs a token: on GitHub create a fine-grained personal access
   token for the repository `saas-core-deploy` only, with only *Actions:
   Read-only*, and save it in GitLab, project `saas-core`, *Settings > CI/CD >
   Variables*, as `DEPLOY_STATUS_TOKEN` (masked and protected). Without it, or
   after it expires, nothing breaks, but every release uses the full 35 minutes.
4. Laptop: add its SSH key to GitLab (*Preferences > SSH Keys*), then run
   `ssh -T git@gitlab.com` once and accept the host key. `make release` pushes to
   GitLab with it.
5. VM, once: in GitLab, project `saas-core`, *Settings > Repository > Deploy
   tokens*, add a token with only `read_registry` and no expiry date. Then on the
   laptop, which asks for the token's username and value:
   ```bash
   scripts/continuity/install-updater.sh
   ```
   Install the monitor again too ([MONITORING.md](MONITORING.md)), so that it
   reports a failed takeover.
6. Laptop: `sudo dnf install age python3-pyyaml`, and
   `docker login registry.gitlab.com` with a personal access token that has only
   `read_registry`.
7. Put copies of the secrets GitHub holds into `~/quickdelivery-secrets` (mode
   700), one file each: `waddify-upload.jks` and its passwords,
   `google-services.json`, `MAPS_API_KEY`, the Play service account JSON, the App
   Store Connect `.p8` with its key and issuer ids, `MATCH_PASSWORD`, and the
   GitHub App `APP_ID` and private key.

## Keeping it fresh

`make release` pushes the release to GitLab itself. The mirror workflow is the
safety net: it copies every push to `saas-core`, and the other repositories every
six hours. Issues and pull requests were imported once and are not
updated there. For those, and for the secrets and images, take a snapshot on the
laptop every week:

```bash
scripts/continuity/snapshot.sh
```

`push-gitlab.sh` never deletes on GitLab and never overwrites `main`,
`logic-exploitation` or tags there, so an emptied GitHub account cannot empty the
copy. `snapshot.sh` encrypts to the same
key as the production backups; copy its output off the laptop, or set
`SNAPSHOT_SAS_FILE` to upload it to Azure Blob.

## Deploying by hand

Run from the laptop, in the main worktree.

1. If GitLab works, release to it and wait for its pipeline on `main`:
   ```bash
   make release                    # GitHub is unreachable
   RELEASE_GITLAB=1 make release   # GitHub works, but its Actions are stuck
   ```
   It ends with an error on purpose, because nothing is deployed yet. The
   pipeline starts after 20 minutes; *Build > Pipelines > New pipeline* on `main`
   starts one at once. The VM deploys the release about ten minutes after a
   pipeline passes; stop here if it does. If the
   release already reached GitHub and only its build is stuck, skip this step:
   GitLab has the commit too.
2. See what would change. This builds and changes nothing:
   ```bash
   scripts/continuity/deploy-direct.sh --plan
   ```
3. Deploy, with one of:
   ```bash
   scripts/continuity/deploy-direct.sh --gitlab   # images GitLab tested and built
   scripts/continuity/deploy-direct.sh            # test and build on this laptop
   ```
   It asks for the word `deploy` before it touches production, and ends with
   `DEPLOY_VERIFIED`. If a service fails its health check it rolls back to the
   version that was live and exits with an error.

`images are missing and cannot be pulled; nothing was changed` means the VM lacks
an image that only GHCR has. Decrypt the image files of the latest snapshot into
one directory, without the `images-` prefix, and add `--images <directory>`:

```bash
mkdir -p /tmp/images && for f in images-*.age; do
  n="${f#images-}"; age -d -i <private key file> "$f" >"/tmp/images/${n%.age}"
done
```

## New VM

Install Docker, create `deploybot` (in the `docker` group), restore
`/home/deploybot/.env` and the volumes with [BACKUP-RESTORE.md](BACKUP-RESTORE.md),
run `docker volume create caddy_data` if it was not restored, then deploy as above
with `--images`. The first deploy generates the mTLS certificates.

## Mobile

- Build the APKs on the laptop with the commands of
  `frontend/.github/workflows/build-apk.yml`.
- The app's forced-update link and the website point to GitHub Releases. The
  gateway accepts only `github.com` and `play.google.com` for `download_url`, so
  without GitHub set it to the Play Store page in the console.

## When GitHub is back

If a team merged into GitLab's `main` meanwhile, bring those commits over first,
because the VM refuses a release that does not contain what is running:

```bash
git fetch git@gitlab.com:omarmaarouf-group/saas-core.git main
git merge FETCH_HEAD    # on logic-exploitation
```

Then `make push` and `make release`. That puts GitHub's `main`
and `saas-core-deploy` back in line with production.

A self-hosted runner that has been offline for more than 14 days is
[removed by GitHub](https://docs.github.com/en/actions/how-tos/manage-runners/self-hosted-runners/remove-runners),
and a deploy job that finds no runner fails after 24 hours. After a long
shutdown of the VM, check *saas-core-deploy > Settings > Actions > Runners*
first; if `saas-vm-runner` is gone, register it again before releasing.
