# Worklog: CONSOLE-PROFILES-1 — account and service profiles, custom console roles

## Task and scope
- Task ID: CONSOLE-PROFILES-1, follows CONSOLE-ADMIN-1 (ADR-0033)
- Allowed paths (lane from the task prompt): reviewer code of auth, user, chat, notification and gateway services, `shared/infra/reviewerauth`, `shared/infra/docgen`, `docs`
- Agent branch: claude/console-profiles, created from claude/console-admin-server-only

## Decisions taken
- Owner, 2026-12-26: opening an account shows everything collected from it; a service is treated like an account; owner, employees and services link to each other; what each level sees stays separate and easy to change.
- Owner, 2026-12-26: admins can make a custom role for one task. It starts empty and never holds a critical permission.
- What each level sees and does is one table, `rules` in `reviewerauth/permission.go`. Endpoints name a permission instead of a level; no level gained or lost anything.
- The list of critical permissions is a proposal the owner is reviewing. Suspending accounts and hiding services are in it.
- The photo of a service has its own reviewer endpoint: `photo_url` is a storage key, and the app's photo endpoint takes an app token.
- An answer names what it left out in `hidden`, so the console does not repeat the table.

## Changes per commit (message only — NO SHAs)
1. `feat(CONSOLE-PROFILES-1): account and service profiles, and custom console roles`

## Verification
- `permission_test.go`, `admin_roles_test.go`, `admin_account_profile_test.go`, `admin_profile_test.go` and the route matrices in `reviewer_roles_test.go`.
- `make check`.

## Not verified
- `tests/e2e` was not run: it needs the staging stack.

## Open questions
- None.
