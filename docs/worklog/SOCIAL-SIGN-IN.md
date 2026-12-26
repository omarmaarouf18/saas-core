# Worklog: SOCIAL-SIGN-IN — Sign in with Google and Apple

## Task and scope
- Task ID: SOCIAL-SIGN-IN
- Item IDs covered: issue #12 (customers; couriers and owners keep email and password)
- Allowed paths: `services/auth-service/**`, `frontend/**`, `shared/infra/docgen/**`, compose and env templates, docs
- Branch: claude/social-sign-in, created from logic-exploitation

## Decisions taken
- Email that already has a verified customer account: the same account, linked. Accounts only exist after the emailed code, so nobody can wait for a victim behind an unconfirmed address.
- One emailed code, the first time only, when the provider does not run the address itself (Google: neither gmail.com nor Workspace; Apple: not icloud/me/mac/relay). It checked such an address once in the past, which does not prove that the mailbox still has the same owner.
- Google or Apple replaces the password and the 2-step code.
- A new customer gives a name (filled in when free) and a phone number once.
- "Hide My Email" makes a new account with Apple's relay address.
- An account without a password confirms deletion, email change and turning 2-step off by signing in with Google or Apple again. ID tokens work once and for 10 minutes.
- Android offers Google only; iPhone offers Google only together with Apple (App Review 4.8).
- Everything is off until configured, on the server (503 `social_disabled`) and in the app (no buttons).
- The Apple refresh token is kept encrypted and revoked when the account is erased, as Apple requires. If Apple stays unreachable for 72 hours after the due date, the erase goes ahead.

## Changes per commit (message only — NO SHAs)
1. `feat(auth): sign in with Google and Apple on the server (#12)`
2. `feat(frontend): Google and Apple sign-in in the customer app (#12)`

## Verification
- `make check` before every commit — PASS (Mongo and Redis in local containers without a password, through `MONGO_URI` / `REDIS_URI`)
- `go test -race ./...` in `services/auth-service` — ok
- `ruby -c frontend/fastlane/Fastfile` — `Syntax OK`

## Unverified
- A real sign-in with Google or Apple: tests use a fake provider on the server and replace the phone's sheets in the app. The list to try by hand is in `frontend/docs/SOCIAL_SIGN_IN.md`.
- The Android and iOS builds with the two new plugins: no Android SDK and no Mac here.
- Mail to an Apple relay address.

## Follow-ups / out-of-lane findings
- The production signing key (#60) needs its own Android client in Google Cloud.
- *Publish app* in Google Cloud needs a home page and a privacy policy link.

## Open questions
- none
