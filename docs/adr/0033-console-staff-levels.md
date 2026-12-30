# ADR-0033: Console Staff Levels (Support, Manager, Admin)

- **Status**: Accepted (owner decision, 2026-12-25; sections 4 and 6 amended 2026-12-26: admin access is given on the server only; section 7, custom roles, added 2026-12-26; section 8, sign-in with an authenticator app, added 2026-12-29)
- **Date**: 2026-12-25
- **Related**: ADR-0023 (Modular Operations Console Expansion). This record replaces its permanent boundary 2 (uniform operator permission model) and narrows boundary 1 (no provisioning from the console). ADR-0021, ADR-0022.

---

## Context

ADR-0023 gave every console operator the same access: any valid `X-Reviewer-Token` could suspend accounts, open identity documents, decide disputes, message every user and change the forced app version. That fitted a console used by the owner alone. The owner now wants customer service staff in it, with management above them and an admin above both.

`GET /admin/payouts` also sent the full bank account of every tenant to any operator, although the console did not show it (issue #16).

---

## Decision

### 1. Three cumulative levels

A reviewer is `support`, `manager` or `admin`. Each level can do everything the ones below it can.

| Area | Support | Manager adds | Admin adds |
| :--- | :--- | :--- | :--- |
| Tickets | list, accept, reply, resolve their own | resolve any, transfer to a colleague | |
| Jobs | search and detail, phones masked until a reason is written | phones shown directly | |
| Cancel a job | only before a courier takes it | any open job | |
| Accounts | directory | suspend, reactivate | |
| Identity review and documents | | all of it | |
| Disputes and stuck COD | view | decide | |
| Subscriptions | view | activate and revoke, with a reason | |
| Marketplace services | view | hide, unhide, remove a photo | |
| Payouts | | view with masked accounts, reject | reveal an account, with a reason |
| Notifications | | one user or one tenant | a whole role or everyone |
| Audit log | their own actions | also those of support | everyone's |
| App versions | | | read and change |
| Console team | | | add, stop, change a level, renew a token; never gives admin access |

### 2. The owning service enforces the level

`GET /auth/reviewer/verify` returns the level as `role`, and `shared/infra/reviewerauth` carries it in `Identity.Role`. Every admin handler names the permission it takes where it authenticates (`requireReviewer`). Which level has a permission is one table, `rules` in `shared/infra/reviewerauth/permission.go`, so moving something to another level is a change of one line. A reviewer without it gets `403 insufficient_role` and a `REVIEWER_ACTION_DENIED` security event. What the console shows or hides is convenience, not the control.

Rules that depend on the record (support cancels before a courier, support resolves their own ticket) are part of the database update, so they hold under concurrent changes.

### 3. No level means support

A reviewer stored without a level, or with an unknown value, counts as `support`. The same applies to a verify answer without `role`.

### 4. Who sets levels

Admins are made only on the server, with `onboard-reviewer`, which the auth-service image ships. No endpoint adds an admin, promotes anyone to admin or shows a new token of another admin, not even with a second admin's approval: whoever gets hold of one admin token must not be able to make more admins with it. Admins add, stop and re-level staff and renew tokens through `/admin/team`, each time with a reason and an audit record. An admin cannot stop or re-level themselves, so one always remains; the command is the way back in for an admin who is stopped or whose token ran out.

### 5. Tokens expire

A reviewer token works for 90 days, then an admin renews it. A token from before this rule starts its 90 days at its first use, so nobody is locked out by the deploy. The console is told the expiry with every verify answer and warns its user. An admin's own token is renewed on the server too (section 8).

### 6. Approval requests

Support can ask management for an action above their level. The manager carries it out with their own token, so a request never carries access; it records who asked, why and who decided.

A notification to everyone and a forced app version take two admins. The owning service asks auth-service right before acting (`reviewerauth.RequireSecondAdmin`) and refuses when it gets no answer. The second admin repeats the action with the request's id; the values must be the same, and a request works once. While only one admin can sign in, the action needs only its confirmation and its audit record, so a team with one admin is not locked out.

Loosening the version policy needs no second admin, so a wrong forced version can be undone at once.

### 7. Custom roles, for one task

Beside the three levels an admin can make a role for someone brought in for one task (owner decision, 2026-12-26). It starts empty and holds only permissions picked one by one. One that is useless without another is refused until the other is picked too; nothing is added silently.

Critical permissions are never in a custom role: the team, its tokens and roles, app versions, any notification, money decisions (disputes, stuck cash, payouts, subscriptions) and full payout accounts, identity decisions, suspending accounts, hiding services, cancelling a job that has a courier, deciding approval requests, and the audit records of others. Whoever steals the token of a custom role can read what the role reads and misuse its few harmless actions, no more.

That holds in two places. auth-service refuses to store a critical permission, and `Identity.Can` in every service refuses it whatever is stored or sent. A role that is deleted from the database gives nothing. Services from before custom roles, and the weft chat service until it knows them, read `custom` as `support`, so they are released before the first custom role is made.

### 8. Signing in takes an authenticator app and the token

Owner decision, 2026-12-29 (issue #125). A stolen token alone must not open the console, and someone without a code must not see what is behind the sign-in page.

- **Code first, then token.** The code of any standard authenticator app (TOTP, 6 digits, 30 seconds) says whose it is, so the page asks for no name. The token must belong to the same person. A code works once. The answer to a wrong token does not say whether the token exists.
- **The token no longer goes with every request.** Sign-in gives a session of at most 12 hours, stored as a digest. Stopping someone or renewing their token ends it at once.
- **Token and app secret are made together** and shown once. An admin registers the app with a code that the member sends, which proves that the QR code reached the right phone. For an admin this happens on the server only, their own renewal included. The secret is stored encrypted with `OTP_AES_KEY`.
- **Backup codes** are for admins, whom nobody in the console can help: 8 codes, each works once, made with `onboard-reviewer`. For everyone else a lost phone means a new token.
- **The console serves nothing before the code.** Without its signed cookie only the sign-in page, its files and the sign-in and sign-out calls answer. Every other file is a 404, the console's own scripts included, and every other `/api/` path a 401. The cookie is a cover, not the control: every request is still checked by the owning service.
- **A chat that is already open outlives a sign-out.** The chat checks the reviewer once, when the socket opens. The console closes its own socket when someone signs out, and a stop, a renewal or a level change closes it on the server.
- **Tokens from before this change** worked alone until the owner ended that on 2026-12-30; now a token alone opens nothing, and whoever has no app needs a renewed token.

---

## Consequences

- Renewing a token every 90 days means scanning a new QR code.
- Whoever reads the message with the QR code and the one with the token can sign in as that member. They are sent in two places.
- An admin whose token expired, or who was stopped, needs someone with access to the server. That is true for renewing an admin's token in time, too.
- One admin can still stop the other and then act alone. Stopping must stay possible for one person, because it answers a stolen token; it is audited.
- A request is used up before the action runs. If the action then fails, it has to be requested again, which is the safe side of the two.

- **Rollout**: existing reviewers become `support` when this deploys, the owner included. Set the levels first (`docs/DEPLOYMENT.md`, "Console staff levels"); services from before this change ignore the field.
- Subscription activation now requires a `reason`, so the console version that sends one must be live first. The older services ignore it.
- Production chat is the weft port, which has its own ticket handlers. The ticket rules reach production only when weft enforces them too.
- A manager sees the records of people who are support today. When a support reviewer is promoted, their earlier records leave the managers' view.

## Alternatives Considered

- **Only permission lists, no levels**: the levels cover regular staff and are easy to review. A free list is for the exception, so it is named, limited to harmless permissions and recorded.
- **Enforcing in the console proxy only**: one place to change, but every service would still trust any reviewer token.
- **Treating reviewers without a level as admin**, to avoid the rollout step: a forgotten or mistyped level would then give full access.
