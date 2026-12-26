# Worklog: NO-COMMISSION — Remove the platform commission concept

## Task and scope
- Task ID: NO-COMMISSION
- Item IDs covered: none
- Allowed paths: `services/user-service/**`, `frontend/lib/**`, `frontend/test/**`, `tests/e2e/contract_user_test.go`, `shared/infra/docgen/generator.go` (one endpoint description), `scripts/add_a2_l10n_keys.py` (one old key), docs, this file
- Branch: `claude/remove-commission`, created from `logic-exploitation`

## Decisions taken
- The rate was already 0%, and settlement never read the stored percentage. Every amount stays the same.
- `GET /users/platform/config` stays, because the apps read `digital_payments_enabled` from it. It returns only that field and no longer needs a database document, so its 404 answer is gone.
- `POST /users/jobs/complete` loses `platform_fee`, `platform_fee_pct` and `net_to_tenant`. No version of the app ever read them.
- Older app versions read `platform_fee_percentage` for a line in the wallet only when the field is present, so without it the line does not show.
- The server no longer seeds the `platform_config` document or the `platform-central` wallet. Existing ones are left in the database, unused.
- An escrow release still writes the same two ledger rows with the same amounts. Only their description text changed.
- Ledger rows of type `platform_fee` stored before ADR-0017 stay. The app shows them with the existing "Fee deduction" label.
- The "No commission on your orders" line is removed from the owner's plan page.

## Changes per commit (message only — NO SHAs)
1. `refactor(NO-COMMISSION): remove the platform commission concept`

## Verification
- `make check` — see the pull request.
- Six plan page goldens changed. The only difference is the removed line.
- Search for commission names in the code: what is left is the label for old ledger rows and the tests that check that the fields are gone.

## Unverified
- The production database was not opened, so its stored percentage was not checked. It has no effect on settlement, before or after this change.
- Not run on a phone.

## Follow-ups / out-of-lane findings
- For the owner when folding: `AI_CONTEXT.md` says "0% commission" in the escrow row, and `docs/frontend/STATUS.md` describes the fee line and the zero-commission phase.

## Open questions
- none
