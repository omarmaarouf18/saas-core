# Worklog: SOCIAL-ROLE-BY-APP — the app decides the role of a Google or Apple sign-up

## Task and scope
- Task ID: SOCIAL-ROLE-BY-APP
- Item IDs covered: issue #12
- Allowed paths: `services/auth-service/internal/handlers/social*`, `shared/infra/docgen/generator.go`, `frontend/**`, docs
- Branch: claude/social-role-by-app, created from claude/oauth-docs

## Decisions taken
- Owner decision: an account made in the customer app is a customer, in the Console an owner, and so on.
- The server reads the app from `X-App-Client`, which every request already carries. No header means the customer app. It is a claim, so it only leads to what `POST /auth/signup` gives to anyone: a customer, or an owner with KYC pending.
- The Employees app makes no account (ADR-0001). An existing employee may sign in with Google.
- An existing account signs in from any app with the role it has, as with a password, and the app shows the existing wrong-app page. This replaces the refusal `social_customers_only`.
- iPhone stays customer app only: the server accepts one Apple bundle ID, and Google needs Apple next to it there.

## Changes per commit (message only — NO SHAs)
1. `feat(auth): the app decides the role of a Google or Apple sign-up (#12)`
2. `docs: Google clients of the Console and Employees apps (#12)`

## Verification
- `make check` before the commit — PASS
- New server tests run the whole flow (first step, second step, stored user, session) for each app, against MongoDB and Redis with a fake provider

## Unverified
- A real Google sign-in in Console and Employees. Their six Android clients were made in Google Cloud on 2026-12-26.

## Follow-ups / out-of-lane findings
- Deploy the server before the apps: an old server refuses owners and makes customers out of Console sign-ups.
- The comment above `GOOGLE_SIGN_IN_CLIENT_IDS` in the `.env` examples still says "for customers" (hot path, not touched).

## Open questions
- none
