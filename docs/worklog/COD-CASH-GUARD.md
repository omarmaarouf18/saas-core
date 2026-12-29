# Worklog: COD-CASH-GUARD — bounded cash reports, and no skipped tests in the gates

## Task and scope
- Task ID: COD-CASH-GUARD
- Item IDs covered: SEC-09 (the cash mismatch part; there is still no proof of delivery)
- Touched: the COD completion in `services/user-service`, the owner order page, the test step of CI and of the local gate, two Redis tests, docs.
- Branch: `claude/project-thread-3lf21y`, from `logic-exploitation`.

## Decisions taken
- `actual_cash_amount` below 0 or above 1,000,000 (the limit deposits have) is refused with 400 before the job is read. An amount near the float limit became infinity in the database, and the owner's whole order list then came back empty.
- Reported cash that is not the order's price completes the job and sets `cash_review` (`expected_amount`, `recorded_amount`, `flagged_at`), like `distance_review` (ADR-0007). It never blocks the courier.
- The expected amount is the price the apps show: agreed, else suggested, else the trip fare. It is not the amount recomputed at completion, which follows later price changes and the GPS trail and would flag correct cash. Only an order with no stored price is compared with the recomputed amount.
- Zero still means "no amount reported", as the apps already use it: the server records its own amount and sets no flag.
- Only the owner and the console get the flag. The courier and the customer do not.
- The gates run `go test` through `scripts/go-test-noskip.sh`, which fails on any skipped test. The four subscription queue tests read `MONGODB_URI`, which nothing sets, so they skipped in CI. The two real-Redis tests read `REDIS_ADDR` and skipped too; they now read `REDIS_URI`.

## Changes per commit (message only — NO SHAs)
1. `fix(COD-CASH-GUARD): bound the reported cash and flag it when it is not the price`
2. `test(COD-CASH-GUARD): fail the gates on skipped Go tests`

## Verification
- `TestCompleteJob_CODCashGuard` fails on the old handler (negative, over the limit, overflow, and the three amounts that must be flagged; the owner's list is empty) and passes on the new one.
- `scripts/go-test-noskip.sh -count=1 ./...` in the five services and `shared/infra`, with MongoDB 7 and Redis 7: all pass, nothing skipped.
- `make check` before each commit, with the pinned Go and Flutter: PASS.

## Unverified
- A real phone, and the CI run itself: the branch is not pushed.

## Follow-ups / out-of-lane findings
- kyc-reviewer-console: `web/js/pages/jobs.js` names the flags it knows; `cash_review` needs a name there.
- `TestSSEHub_FCMPushParallelDeliveryAndStaleTokenCleanup` has a data race in the test itself. Fix it before `-race` goes into CI.
- `TestAdminTickets_CircuitBreaker_OpenHalfOpenClosedLifecycle` fails with Go 1.27.5 and passes with the pinned 1.26.12.

## Open questions
- none
