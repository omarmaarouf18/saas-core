# Release and Deployment Runbook

The order of steps to take a change from a branch to production, with a link to
the document that owns each one. Details live there, not here.

| Step | Who | How | Details |
|---|---|---|---|
| 1. Work on a task branch | author | `make worktree-new`, then `make check && make commit FILES="..." MSG="..."` | [WORKFLOW.md](WORKFLOW.md) |
| 2. Merge into `logic-exploitation` and push | owner | `make push` from the main worktree, or merge the pull request | [WORKFLOW.md](WORKFLOW.md) |
| 3. Wait for the gates | GitHub | CI Gate and Release Gate E2E must be green on that commit | [RELEASE.md §7](RELEASE.md#7-what-must-pass-before-a-release) |
| 4. Release | owner | `make release-status`, then `make release` | [RELEASE.md](RELEASE.md) |
| 5. Build and deploy | automatic | `build-and-publish.yml` builds the images and updates `saas-core-deploy`; the runner on the VM deploys it | [DEPLOYMENT.md §7](DEPLOYMENT.md#7-automated-upgrades--continuous-deployment-self-hosted-runner-cd) |
| 6. Check production | owner | health, console, one real sign-in | [RELEASE.md §6](RELEASE.md#6-post-deploy-verification) |

Raw `git commit` and a push of `main` are blocked by the hooks; `make commit`
and `make release` are the only ways.

> [!WARNING]
> `build-and-publish.yml` runs on a push to `main` only. Never add
> `workflow_dispatch` to it: it was once started by hand on
> `logic-exploitation` and put unreviewed images in production.

## When something goes wrong

| Situation | Go to |
|---|---|
| A release misbehaves | [DEPLOYMENT.md §7.4](DEPLOYMENT.md#74-rollback-procedures-automated--manual). A failed health check rolls back by itself |
| The runner is offline | [DEPLOYMENT.md §7.3](DEPLOYMENT.md#73-manual-deployment--emergency-fallback) |
| GitHub is down | [runbooks/GITHUB-DOWN.md](runbooks/GITHUB-DOWN.md) |
| Urgent fix without the unreleased work | [RELEASE.md §5](RELEASE.md#5-hotfix-workflow-make-hotfix) |
| An alert fired | [runbooks/MONITORING.md](runbooks/MONITORING.md#what-to-do-when-each-alert-fires) |
| Data must be restored | [runbooks/BACKUP-RESTORE.md](runbooks/BACKUP-RESTORE.md) |
| A new server | [DEPLOYMENT.md §5](DEPLOYMENT.md#5-server-provisioning--initial-deployment) |

On the VM, run `docker compose` only from the runner's checkout:

```bash
cd /home/deploybot/actions-runner/_work/saas-core-deploy/saas-core-deploy
```

## Mobile apps

A push to `main` that changes `frontend/` also syncs it to
`quick-delivery-mobile`, which builds and publishes the APKs. That pipeline is
independent of the server deploy: either can fail alone. See
[frontend/docs/CI_CD.md](../frontend/docs/CI_CD.md).

## Databases

`auth_db`, `user_db`, `notification_db` and `gateway_db` belong to their
services. Chat keeps its data in the database named by `MONGO_INITDB_DATABASE`,
which is `saas_platform` in production.

> [!CAUTION]
> Never drop `saas_platform`: it holds every chat message and ticket. An older
> version of this runbook said to drop it. Any rename needs a
> `mongodump`/`mongorestore` migration.
