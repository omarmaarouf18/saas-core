# Bug Fixes Changelog

This file tracks historical entries for the primary category: **Bug Fixes Changelog**.

---

## The Forced Update Is Safe to Turn On (FORCE-UPDATE, ADR-0018, #7)

- **Implementation Detail**: With enforcement on, the gateway also blocked the console's `/admin/version`, the chat socket and the notification stream; they are exempt now. Each app gets the link of its own APK (`DownloadURLFor`), and an old single app gets the release page. The `download_url` stored in the console reaches old installs only. Release notes are in Arabic and English. Enforcement is still off.
- **Commit SHA**: ``b3e2b1af4b8d28aa54d10203c5e9df8259ac6238``
- **Verification**: per worklog (old and new gateway in a throwaway copy of the production stack, `scripts/test_apk_channel.sh`, `hostcheck-local.sh`, frontend tests).
- **Worklog**: [docs/worklog/FORCE-UPDATE.md](../worklog/FORCE-UPDATE.md)

## A Huge Page Number No Longer Breaks the Payout and Reconciliation Lists (PAGINATION-ADMIN, #42)

- **Implementation Detail**: Both admin lists use the shared pagination parser. A huge `page` overflowed the offset and answered 500; it is an empty page now.
- **Commit SHA**: ``1a58f82e3f7b40d1a5a5900625ed4aed00d9d1e2``
- **Verification**: per worklog (`TestAdminPayout_Pagination`, `TestAdminReconciliation_Pagination`, `make check`).
- **Worklog**: [docs/worklog/PAGINATION-ADMIN.md](../worklog/PAGINATION-ADMIN.md)

## Location Text That App Store Connect Asks For (IOS-LOCATION)

- **Implementation Detail**: `Info.plist` has `NSLocationAlwaysAndWhenInUseUsageDescription`. The app still asks for location only while in use. It needs a new store build.
- **Commit SHA**: ``ee1335b4b837f3fc360ca042e70b03d4a05cc1c4``
- **Verification**: per worklog (`scripts/test_ios_location_usage.sh`, `make check`; no iOS build).
- **Worklog**: [docs/worklog/IOS-LOCATION.md](../worklog/IOS-LOCATION.md)

## The Apps Open Without Waiting for Firebase (PERF-START)

- **Implementation Detail**: `main()` waited up to 5 seconds for Firebase; it now starts after the first frame. A restored session asks for its profile and notification history once instead of twice, at most 40 service photos stay in memory, and the owner's order list builds only the rows near the screen.
- **Commit SHA**: ``662493a51662ca203d0cf6db67a69481da6f3731``
- **Verification**: per worklog (`make check`, measured in tests with a simulated delay; no real phone).
- **Worklog**: [docs/worklog/PERF-START.md](../worklog/PERF-START.md)

## Brand Images in the Apps (BRAND-ASSETS)

- **Implementation Detail**: The Android push accent and the Android 12 launch screen use the current palette, the iOS Console and Employees apps have their own icons, and web, macOS and Windows no longer carry the Flutter logo. Decline on the price offer page takes the width of its label. AUTH-FLIGHT later removed the mark from the launch screens.
- **Commit SHA**: ``9144852260abdeca1ed05ee257db3d547e752a9f``
- **Related Commit SHAs**: ``19378f8b2981ce9086402945f580cd55e2107912`` (Decline button)
- **Verification**: per worklog (`make check`; no iOS build, no real phone).
- **Worklog**: [docs/worklog/BRAND-ASSETS.md](../worklog/BRAND-ASSETS.md)

## Chat Attachments in the Backup, and Two Deploy Gaps (BACKUP-WEFT-CHAT)

- **Implementation Detail**: The daily backup and the restore cover the weft chat's attachments volume, and `scripts/test_backup_volumes.sh` fails when a new production volume is forgotten. A fresh VM gets a certificate for the reviewer console. The per-ABI links of `app-release.json` point at files that exist.
- **Commit SHA**: ``29f035d3db5bd10441e485704ce15f2aa6e9bbf7``
- **Related Commit SHAs**: ``c28ed123430336c0e63d71801d24289114c61623`` (reviewer console certificate), ``55965bfa581f9f6e5bb7712950ba3cff28df2b99`` (per-ABI APK links)
- **Verification**: per worklog (`e2e-local.sh`; a production run on 2026-12-26 backed the volume up. A restore of such a run is unverified).
- **Worklog**: [docs/worklog/BACKUP-WEFT-CHAT.md](../worklog/BACKUP-WEFT-CHAT.md)

## A Database Outage Is Not "Missing" (CODE-AUDIT-1)

- **Implementation Detail**: When the database does not answer, handlers return 503 `service_unavailable` instead of "not found", "free plan" or an empty list, and the app keeps the session unless the refresh is really refused. Unused code is gone. The marketplace list reads subscriptions with one query, and the gateway keeps 64 idle connections per service.
- **Commit SHA**: ``bacd9ca7831ba901532b0fcc5f18bbc2abf46249``
- **Related Commit SHAs**: ``42818b8dbbf8e696ef4a241290e692c5ef362f9a`` (the app keeps the session), ``80b63b1c70966aa9c05c6793a2b6aac012582986`` (unused code), ``120e5f3d0957e31044a59ced6ba426043e4f7716`` (performance)
- **Verification**: per worklog (new tests failed before the fix, `go test ./...` in four services, `flutter test`; not run on a deployed stack).
- **Worklog**: [docs/worklog/CODE-AUDIT-1.md](../worklog/CODE-AUDIT-1.md)

## Services Finish Requests in Flight Before They Stop, and Dead Notification Streams Are Noticed (QUICK-FIXES-1)

- **Implementation Detail**: api-gateway, auth-service, user-service and notification-service exited as soon as a shutdown began, so a deploy could cut a request off. `handlerutil.ServeTLS` now waits up to 7 s for them, and open notification streams are broken at once so they do not hold it up. An idle stream carries a heartbeat every 30 s, announced in `X-Heartbeat-Seconds`; an app that knows it reconnects after three missed ones.
- **Commit SHA**: ``782000f4782ab8fedec7ebb8a21ef2e96cf221ad``
- **Verification**: per worklog (`shared/infra/handlerutil/serve_test.go`, `TestStream_IdleStreamSendsHeartbeats`, `frontend/test/core/sse_stream_test.dart`).
- **Worklog**: [docs/worklog/QUICK-FIXES-1.md](../worklog/QUICK-FIXES-1.md)

## Signing Out Empties the Notification List (NTF-SIGN-OUT)

- **Implementation Detail**: The next account on the same phone could see the previous one's notifications until its own list loaded. Signing out now empties the list and drops answers still on their way.
- **Commit SHA**: ``da41a46344cf425b0eeb56070c1f25b72b21b16e``
- **Verification**: per worklog (`frontend/test/providers/notifications_sign_out_test.dart`).
- **Worklog**: [docs/worklog/NTF-SIGN-OUT.md](../worklog/NTF-SIGN-OUT.md)

## Hidden Services and Suspended Owners Take No New Booking (HIDDEN-SERVICE-BOOKING, OFF-MARKET-SERVICES)

- **Implementation Detail**: A service hidden by moderation could still be booked by its ID, and a suspended owner's services stayed in the marketplace. Booking and the quote now answer `404 service_not_offered`, and the list and the single lookup leave them out. The list can lag a suspension by a minute. Orders booked before are not touched.
- **Commit SHA**: ``c2482af8280e4c972f27abb372e510b4af0b8465``
- **Related Commit SHAs**: ``497ce7bd21c0c0c3e37a31109bcd7ab05e61da70`` (suspended owners)
- **Verification**: per worklog (`hidden_service_booking_test.go`, `off_market_service_test.go`).
- **Worklog**: [docs/worklog/HIDDEN-SERVICE-BOOKING.md](../worklog/HIDDEN-SERVICE-BOOKING.md), [docs/worklog/OFF-MARKET-SERVICES.md](../worklog/OFF-MARKET-SERVICES.md)

## The App Knows Which Documents Are Uploaded (PROFILE-DOCS, #16)

- **Implementation Detail**: `GET /auth/user` now tells the user which verification documents exist, without their storage keys, so a document just uploaded no longer shows as needed. Installed apps work as they are.
- **Commit SHA**: ``5c32961c969834b894a4b3923363d6ea9f6647de``
- **Verification**: per worklog (`TestGetUser_ReportsUploadedDocumentsWithoutTheirKeys`).
- **Worklog**: [docs/worklog/PROFILE-DOCS.md](../worklog/PROFILE-DOCS.md)

## A New Offer Opens by Itself on the Courier's Phone (COURIER-OFFER-REFRESH)

- **Implementation Detail**: The courier shell refreshed only on `job_alert`, so an offer (`job_offer`, valid for 60 seconds) stayed hidden until the courier pressed Refresh. `frontend/lib/features/courier/courier_shell.dart` now refreshes on both types, and shows the new-offer notice only when the offer is not already on screen, so the notice no longer covers Accept and Decline.
- **Commit SHA**: ``f89262d478d0d33281e1762a67b499ca0042812d``
- **Verification**: per worklog (three new cases in `frontend/test/features/courier/courier_shell_test.dart`; Employees app run against the staging stack from sign in to a delivered cash order).
- **Worklog**: [docs/worklog/COURIER-OFFER-REFRESH.md](../worklog/COURIER-OFFER-REFRESH.md)

## Address Lookup Failures No Longer Block Booking (GEO-BREAKER)

- **Implementation Detail**: The gateway counted the 503 answers of the geo endpoints against the one circuit breaker of `/api/v1/users/`, so a missing Google key made quote and booking answer 502. `/api/v1/users/geo/` is now its own route with its own breaker (`services/api-gateway/internal/config/config.go`). The 503 `geo_unavailable` contract is unchanged.
- **Commit SHA**: ``396956b869ba7bc4390a4b44884f7471ac194474``
- **Verification**: per worklog (`TestGeoFailuresDoNotBlockBooking` fails without the new route and passes with it).
- **Worklog**: [docs/worklog/GEO-BREAKER.md](../worklog/GEO-BREAKER.md)

## Courier Fare, Customer Contact and Sign-Out Error (COURIER-RETRIAGE, #34, #36)

- **Implementation Detail**: Server: jobs carry `trip_price` for every category, offers also carry distance and duration, and the assigned courier gets the customer's name and phone while the job is active when the booking names no recipient. App: the courier, customer and owner pages show the agreed, else suggested, else trip fare; the offer page shows order number, recipient and the customer's own price; "Delivered, collected X" sends X as `actual_cash_amount`; cancellation banners show the courier's reason. After the server refuses a stored session, the sign-in page no longer opens with "Incorrect login details". The worklog lists each 2026-09 courier finding with its state; what is still open is in `AI_CONTEXT.md`.
- **Commit SHA**: ``b080e3630898861b74503be27478a85a8cbd345e``
- **Related Commit SHAs**: ``19edba4ec1fbac3db0b086f4f32d21a54ce9cba3`` (app part)
- **Verification**: per worklog (`services/user-service/internal/handlers/courier_price_contact_test.go`, new app tests and goldens, `make check`). `tests/e2e` was not run locally.
- **Worklog**: [docs/worklog/COURIER-RETRIAGE.md](../worklog/COURIER-RETRIAGE.md)

## Live Notifications Reconnect However the Stream Ends (SSE-RECONNECT)

- **Implementation Detail**: `flutter_client_sse` never reconnected after a normal end of the stream or a 502, and reconnected with the old session after sign-out. `frontend/lib/core/sse_stream.dart` replaces its connection code: it retries after 5 s, doubling up to 60 s, and stops when the subscription is cancelled. A 401 or 403 loads the history, which refreshes the token or signs out; an unchanged token is offered again every 60 s.
- **Commit SHA**: ``32c5acc0612a7da3601f9713946ffbe6442f3f50``
- **Verification**: per worklog (`frontend/test/core/sse_stream_test.dart` over real local HTTP connections). Not tried on a device.
- **Worklog**: [docs/worklog/SSE-RECONNECT.md](../worklog/SSE-RECONNECT.md)

## Pagination for the Tenant Audit Log (AUDIT-LOG-PAGES, AUDIT-LOG-PAGES-APP, #21)

- **Implementation Detail**: `GET /auth/audit-log` takes `limit` (default 50, maximum 200) and an opaque `cursor`, and adds `has_more` and `next_cursor`. A request with neither gets the newest 1000 entries, for installed apps. A cursor the server did not issue answers 400, and a database failure answers 500 instead of an empty list. The owner activity log loads 50 entries and offers "Show older".
- **Commit SHA**: ``ab3ba98d7c774e91bcd4ebdda597f75e2916dc94``
- **Related Commit SHAs**: ``0d182b20655fa903734d6c6b0ab3aa53134978d4`` (app part)
- **Verification**: per worklog (`TestGetAuditLog_Pagination`, `TestAuditLogLimit`, Flutter suite). Not run on a device.
- **Worklog**: [docs/worklog/AUDIT-LOG-PAGES.md](../worklog/AUDIT-LOG-PAGES.md), [docs/worklog/AUDIT-LOG-PAGES-APP.md](../worklog/AUDIT-LOG-PAGES-APP.md)

## Context and Stop Path for the Chat Hub (HUB-STOP, #24)

- **Implementation Detail**: The hub loop in `services/chat-service/internal/chat/hub.go` now takes a context and can be stopped, and `main` waits for its shutdown steps. `Client.TrySend` replaces plain sends, so a send to a client the hub just closed no longer panics the process. Design: the ADR-0005 addendum of 2026-12-25. This is saas-core's own chat-service; production runs the weft port.
- **Commit SHA**: ``ff9770b0bb4b14aee7dca3630fdd6a372e21b296``
- **Verification**: per worklog (chat-service tests with `-race`; SIGTERM on the built service exits 0). `docker stop` was not tried.
- **Worklog**: [docs/worklog/HUB-STOP.md](../worklog/HUB-STOP.md)

## Prices Stay the Same Without a Google Maps Key (MAPS-NOKEY)

- **Implementation Detail**: Without `GOOGLE_MAPS_SERVER_KEY`, `priceTrip` (`services/user-service/internal/handlers/trip_pricing.go`) uses the plain straight-line price from before ROAD-DISTANCE. The 1.3 factor applies only when a key is set and Google Routes fails. The three compose files pass the optional key.
- **Commit SHA**: ``b6fd2b1381eb7cfd4e28cff81426cb13ba782bed``
- **Verification**: per worklog (no-key case in `TestPriceTrip_RoadAndFallback` compares with the old formula).
- **Worklog**: [docs/worklog/MAPS-NOKEY.md](../worklog/MAPS-NOKEY.md)

## User-Targeted Notifications Reach Their User (NOTIF-CUSTOMER, #8, #9)

- **Implementation Detail**: Job notifications carry the owner's tenant, so the tenant filter hid them from customers. Live delivery and history now match on the recipient first (`hub.MatchesClient`, `store.UserNotificationFilter`), with indexes on `user_id` and `user_ids`. Old stored notifications became visible without a migration. The FCM data payload gained `variant`, `ticket_id` and `deep_link` (allow-list), and the server refuses `.` and `..` in deep-link ids.
- **Commit SHA**: ``076d1eb963134538adc44aa729eeb94b79e9d553``
- **Verification**: per worklog (hub, store and handler tests, push e2e tests against local databases). The full staging suite was not run.
- **Worklog**: [docs/worklog/NOTIF-CUSTOMER.md](../worklog/NOTIF-CUSTOMER.md)

## E2E Fake Serves the Internal Unregister Route (FIX-E2E-UNREG)

- **Implementation Detail**: The fake auth-service in `tests/e2e/push_fcm_oauth_test.go` still served the removed cleanup route, which failed the Release Gate after BE-HARDEN. It now serves `POST /auth/internal/device-token/unregister`, and answers 410 and fails the test when the old route is called.
- **Commit SHA**: ``a9e8e53b680a9f094aa94ab4b4491fc831a7dce1``
- **Verification**: per worklog (full `tests/e2e` suite against the local staging stack: 29 tests, 0 failures).
- **Worklog**: [docs/worklog/FIX-E2E-UNREG.md](../worklog/FIX-E2E-UNREG.md)

## Staging Encryption Key Alignment & 502 Bad Gateway Fix in Release Gate E2E (FIX-E2E-PHOTO)

- **Implementation Detail**: Resolved Release Gate E2E failures on staging: updated `scripts/staging_up.sh` to generate 64-hex random keys for `DOCUMENT_ENCRYPTION_KEY`, updated `services/api-gateway/internal/proxy/proxy.go` to preserve 503 status and `photo_storage_unavailable` error code across the proxy rather than falling back to 502 Bad Gateway, and updated `services/user-service/internal/handlers/services_handlers.go` to drain the request body before returning 503 when photo storage is disabled. Documented release gate behavior in `docs/RELEASE.md`.
- **Commit SHA**: ``baa1511dba3983dc005cc53a1d35a5516447ae08``
- **Verification**: per worklog (`TestE2E_ReleaseGate_PhotosDisabledFailsClosedWith503` and full E2E suite PASS).
- **Worklog**: [docs/worklog/FIX-E2E-PHOTO.md](../worklog/FIX-E2E-PHOTO.md)

## Backend Parity Fix: Event Name Normalization, Error Codes & Service Photo Delete (BE-GAPS-FIX)

- **Implementation Detail**: Resolved contract mismatches identified during frontend integration: normalized notification event types across SSE, history, and FCM to stable `type` field; mapped server validation error codes consistently (`conflict` / `job_state_changed` on lost pickup race, `photo_storage_unavailable` 503 on upload storage failure); added label validation (required, max 100 runes) for saved addresses in `services/auth-service/internal/handlers/auth.go`; and implemented automatic disk cleanup of replaced or cleared service photos via `storage.Deleter` in `shared/infra/storage/storage.go`.
- **Commit SHA**: ``144d945d699b420a03abe90a5647f59f8ca6f7b9``
- **Verification**: per worklog (`TestE2E_BEGapsFix` PASS, unit tests green in auth and user services).
- **Worklog**: [docs/worklog/BE-GAPS-FIX.md](../worklog/BE-GAPS-FIX.md)

## Linux Desktop Build Clang Compilation Fix (FE-LINUX-BUILD)

- **Implementation Detail**: Fixed Linux desktop compilation failure under Clang >= 15 toolchains in `frontend/linux/CMakeLists.txt` by adding `-Wno-deprecated-literal-operator` to prevent build failures on bundled plugin headers (e.g. `flutter_secure_storage_linux`) compiled with `-Wall -Werror`. Documented backend connectivity instructions in `frontend/CONNECTING_TO_BACKEND.md`.
- **Commit SHA**: ``4ca68c8913e9989afdf984507ccf15f636e6265c``
- **Verification**: per worklog (`flutter build linux` succeeds without compiler warnings or errors).
- **Worklog**: [docs/worklog/FE-LINUX-BUILD.md](../worklog/FE-LINUX-BUILD.md)

## Contract Test Token Refresh After Email Change (FIX-E2E-EMAIL)

- **Implementation Detail**: Updated `tests/e2e/contract_auth_test.go` to re-authenticate with the fresh token returned by email-change confirmation (`POST /auth/email-change/confirm`) and verify that the prior token receives 401 Unauthorized following SEC-PAY's session revocation.
- **Commit SHA**: ``c4fb9205f0092bf3fde08fcfcfd1dc107dc22519``
- **Verification**: per worklog (`make contract-test` and E2E test suite PASS).
- **Worklog**: [docs/worklog/FIX-E2E-EMAIL.md](../worklog/FIX-E2E-EMAIL.md)

## Auth Gate Launch Splash Scoped to Session Restore Only (HOTFIX-LOGIN)

- **Implementation Detail**: Fixed an issue where `LaunchSplash` was erroneously displayed during routine credential sign-in and registration attempts. Scoped splash display exclusively to initial application boot session restoration in `frontend/lib/features/auth/auth_gate.dart`.
- **Commit SHA**: ``60748cf2221aa202764d47ac12567dee2c25fe98``
- **Verification**: per worklog (widget tests verify splash displays on app boot and does not intercept login/signup).
- **Worklog**: [docs/worklog/HOTFIX-LOGIN.md](../worklog/HOTFIX-LOGIN.md)

## COD Delivery Completion Before Distance Reconciliation (FIX-COD-RECON)

- **Implementation Detail**: Fixed a state machine deadlock in `services/user-service/internal/handlers/jobs_handlers.go`: when a COD delivery completed with actual travel distance under 70% of booked distance, `CompleteJob` previously failed with 409 requiring escrow reconciliation. Since COD requires no escrow fund movement, COD jobs now transition directly to `completed` and record distance mismatch audit notes without blocking completion.
- **Commit SHA**: ``f0f4aae5629e90427d5e019f67db80bde96403ec``
- **Verification**: per worklog (regression tests in `services/user-service/internal/handlers/cod_distance_review_regression_test.go` and `tests/e2e/cod_under_distance_test.go`).
- **Worklog**: [docs/worklog/FIX-COD-RECON.md](../worklog/FIX-COD-RECON.md)

## Frontend Quickwins: Shipping Tile, Auth Splash, 8-Rune Password & Disposal Race (FE-QUICKWINS)

- **Implementation Detail**: Resolved six frontend defects: updated shipping home tile copy, removed misleading mock trends from wallet dashboard, added branded auth launch splash, updated client password validation to 8 runes matching SEC-03, handled 503/500 backend unavailable states gracefully, and eliminated a disposal race condition in `frontend/lib/providers/notifications_provider.dart`.
- **Commit SHA**: ``d6a45be4ac920aba665bccb5755d1f82e7e7290a``
- **Verification**: per worklog (`flutter test` PASS across all affected widget and provider tests, `flutter analyze` clean).
- **Worklog**: [docs/worklog/FE-QUICKWINS.md](../worklog/FE-QUICKWINS.md)

## Auth ID/OTP Generators Return Errors Instead of Exiting on crypto/rand Failure (BE-20)

- **Implementation Detail**: `generateID` and `generate6DigitOTP` in `services/auth-service/internal/handlers/auth.go` called `log.Fatalf` when the crypto/rand read failed — a process-wide exit from inside a request handler. Both now return `(string, error)` via a package-level `cryptoRandRead = rand.Read` seam (tests inject a failing reader; production code must not reassign it), and every call site (`Signup` OTP + user ID, `Login` OTP, `VerifyOTP` user ID) propagates the failure as a sanitized 500 `internal_error` through `handlerutil.WriteSafeError` before any state is written.
- **Commit SHA**: ``8880c23c2e7fea56c20580dc324a49ef47944bac``
- **Verification**: new `be20_rand_failure_test.go` covering both generators with an injected failing reader plus the handler-level 500 paths; `make ci` green before the commit. A pre-fix proof is not obtainable: the old code has no injectable reader, so the new failure-path tests cannot run against it (documented in the task worklog). ✅

## Frontend Cleanup F4: One-Intent-One-Control Booking Location Cards

- **Implementation Detail**: in `customer_marketplace_screen.dart` `_BookingDialogState`, the destination block's `add_destination_note_button` and `choose_destination_button` both called `_openLocationPicker(isPickup: false)` (two buttons, one function; note editing already lives inside the picker), and the pickup block's `use_current_location_pickup_button` (GPS pre-center) and `choose_pickup_button` both ended in the same picker while pickup still showed raw coordinates (`booking_pickup_coords_text`) — the exact problem already fixed for destination. Now each block is one card with one summary and one edit affordance: typed note when present, else `JobLocationMiniMap` preview (pickup gains `booking_pickup_minimap`; bare coordinate text is gone as the primary summary in both blocks — the mini-map's small secondary caption stays as the documented precision exception), plus the single Change action opening the shared `LocationPickerDialog`. Removed: `use_current_location_pickup_button` + `_useCurrentLocationForPickup` + `_isFetchingCurrentLocation` (the picker's own current-location FAB is the single entry with the identical permission-denied snackbar/error path, already covered by `location_picker_map_test.dart`), the now-unused `_openLocationPicker(initialOverride)` param, `booking_pickup_coords_text`, `add_destination_note_button`, and dead `addDestinationNoteBtn` ARB keys EN+AR (+`gen-l10n`). Recorded as `UX_PATTERNS.md` Rule 23. Palette frozen; no backend changes.
- **Commit SHA**: ``a36139e28794b70c28330972ed91e47408dfe4da``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` clean (0 issues), full `flutter test` 764/764 pass. `customer_marketplace_screen_test.dart` rewritten deliberately (controls asserted absent via `findsNothing`, not silently deleted): single-control + no-coords assertions per block, note-flow kept, current-location-via-FAB (picker opens at pickup fix, FAB stages GPS fix with no silent apply proven by the stale caption behind the dialog, Confirm applies proven by the new `30.1000, 31.1000` preview caption, denied-permission snackbar path proves Cairo fallback `30.0444, 31.2357` with nothing staged). `a5_error_handling_test.dart` gains `ensureVisible` (the taller pickup preview pushes the destination action below the fold). Test-harness note: re-opening the picker twice in one test races the buttons' real-clock 600ms tap debounce, so GPS application is asserted via the user-visible caption, not a second open. No golden churn (marketplace goldens capture the directory list, not the open booking dialog). `gofmt -l .` empty (no Go touched).

---

## Frontend Cleanup Sweep: Same Defect Classes (1 Fix + Findings Table)

- **Implementation Detail**: bounded sweep for (a) duplicate-handler controls, (b) raw machine strings, (c) label inconsistencies. Fixed only the unambiguous item: `depositMaxLimitError` AR used Latin `credit` against the app's own `كريدت` (`creditsAmountLine`) — one word, EN copy and its test assertion untouched (+`gen-l10n`). Findings table: PROPOSALS awaiting decision (not changed) — recon-queue unknown-reason default renders lowercase raw (`foo_bar`; proposal: share the F1 `humanizeAuditAction` fallback + widget test), wallet-ledger empty-description title / home tier chip / `StatusBadge` default shout uppercase raw codes (`DEPOSIT`, `PENDING PAYMENT`; proposals: F1-style localized mappings needing new ARB keys + copy sign-off), ~319 Title-Case EN values (proposal: full-file sentence-case migration with large golden churn). VERIFIED-OK (investigated, kept): trailing-colon row labels (`Trip Distance:` + separate value widget — consistent separator pattern), truncated tracking IDs (sanctioned per DESIGN_SYSTEM 2.7), mini-map/route coords captions (documented precision exception), Accept/Decline pairs + retry-banner handler sharing (Rule 8 opposing outcomes / Rule 19 single routine), AR Latin tokens (94 keys: placeholders, emails, PDF/OTP/GPS/IBAN — necessary), EN-with-Arabic (sole `langArabic` endonym per Rule 22). Palette frozen; no backend changes.
- **Commit SHA**: ``9f685ef4bfa04e09480534970849fc8cbf3142e8``
- **Verification**: `flutter analyze` clean, full `flutter test` 764/764 pass (no test changes needed — EN assertion untouched, AR error copy not golden-captured). `gofmt -l .` empty (no Go touched).

## Frontend Cleanup F3: Label Rules (No Parens, Sentence Case, Units in Inputs)

- **Implementation Detail**: rewrote every parenthesized label/hint in `app_en.arb` + `app_ar.arb` (the 39-key paren union: `allowedBoundLine`, `businessProofDesc`, `codOptionTitle`, `customerMarketplaceFilterRadius`, `devOtpAutoFilled` (AR), `documentOnFile`, `employeeJobsConfirmCodMessage` (EN), `employeeKyeTitle`, `employeeSetActive/ FrozenStatus`, `fileSizeExceededError`, `idFront/BackTitle`, `kycEmployee/OwnerDocsSub`, `kycRejectedBanner` (EN), `langArabic`, `langAuto`, `locationNoteLabel`, `myAccountAddressesSub`, `myAccountEmailLabel`, `negotiationExpiredBanner`, `otpSentToEmail` (AR), `ownerConfigAddressInvalid/BasePriceLabel/HoursInvalid/PricePerKmLabel/RadiusLabel`, `ownerKybTitle`, `payoutAccountDetailsBank/InstapayHint` (EN), `privateFeedbackLabel`, `settingsKycRowTitle`, `settingsTwoFactorAuth` (AR), `signupUsernameReq` (AR), `subFreeFeatureCod`, `ticketSubmittedSuccess`, `walletAmountCredits`, `walletLockedEscrow` — plus `walletTotalBalance`/`walletWithdrawable` shortened to `Total`/`Available` (AR `الإجمالي`/`للسحب`) so the 360dp breakdown strip no longer truncates) with exact key parity and `flutter gen-l10n`; zero `(`/`)` remain in non-metadata values (verified by scan). Rules recorded as `UX_PATTERNS.md` Rule 22: no parens in labels; units/currency in the input (`ThemedTextField` gains additive `prefixText`/`suffixText` passthrough — existing call sites unaffected — adopted on owner-config radius/base/per-km and the marketplace filter radius via a new localizable `unitKm` key `km`/`كم`); optional = trailing `· optional` (landmark note, private feedback — no prior consistent pattern existed, so one was picked); read-only = lock icon + helper text (email field already had both; label simplified to `Email address`); acronyms expanded in labels (`Cash on delivery`, `Identity verification`, `Owner/Employee verification`, `Identity card front/back`; acronym survives once in helpers where users need it: `codOptionSubtitle`, `betaEscrowNote`); sentence case on every touched string; hint examples via comma (`IBAN, e.g. …`, `…, max 10`, `…, e.g. 8:00 AM - 10:00 PM`); language entries keep native endonyms without parens (`عربي مصري`, `System default`/`لغة الجهاز`). Full old->new table is in the commit diff (`app_en.arb`/`app_ar.arb`, 76 lines each, surgical). Palette frozen; no backend changes.
- **Unrelated shared-widget fix**: `ThemedTextField` `prefixText`/`suffixText` passthrough (see above) — additive widget API, no existing call site behavior changed.
- **Commit SHA**: ``02ae32c62efc2362ee326b01c9e435301ac4493b``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` clean (0 issues), full `flutter test` 764/764 pass (incl. new `test/arb_label_guard_test.dart` 4/4: paren ban with explicit empty allowlist, EN/AR key parity, inline-unit ban; updated KYC/landmark-note/COD-confirm/negotiation-banner ×3/owner-config assertions). 12 goldens regenerated for intentional copy change and verified passing: settings/my_account/rating/wallet/subscription light+dark (0.35–0.56% diffs, single-label areas) and KYC light+dark (24% reflow from rewritten titles + colon-led doc subtitles). `gofmt -l .` empty (no Go touched).

---

## Frontend B1+B2+B3: Enum Labels, Server-Text Allowlist, KYC Header

- **Implementation Detail**: (B1) new `frontend/lib/core/enum_labels.dart` — one localized mapping per enum family (payment/role/tier/payout-method/txn-type/escrow-reason/job-status; 14 new `enum*` EN+Egyptian-AR keys, existing keys reused where identical) with `humanizeMachineCode` fallback (never raw uppercase); 19 call sites across 12 screens converted (closing sweep S1–S4: recon-unknown-reason, wallet-ledger + owner-history txn titles, home/subscription tier chips, `StatusBadge` unknown default now sentence-case — badge uppercase styling of localized labels unchanged). (B2) `auth_provider` verbatim shipping replaced by `_authBannerMessage` (429 lockout + 5 exact curated strings the live backend intentionally emits: wrong-credential/wrong-code/dup copy — verified in `auth.go`; everything else → friendly copy, so backend regressions can't leak into banners; 3 provider mocks aligned to the real strings) and map-tracking WS errors routed to localized copy (reconnect-cancel behavior kept). (B3) KYC status header stacks title over compact badge (was `Verification ...` at 360dp). Longer friendly labels exposed two real overflows, fixed not papered: fare summary row 33px + shared `RouteTimeline` metrics row 214px, both flex+ellipsis (shared-widget change called out in commit). Rule 24 added to `UX_PATTERNS.md`. Sentence-case migration stays a PROPOSAL: 320/861 EN values Title-Case-ish, churn ≈ all 63 goldens — awaiting go.
- **Commit SHA**: ``34a47dde66912d151cb8c2a3d4ed864a69da52c0``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` clean, full `flutter test` 781/781 (new `enum_labels_test` 16/16; guard enum-field scan fail-first proven with planted probe; a8 overflow suite green incl. the two fixed overflows). 16 goldens regenerated; 6 viewed directly (kyc stacking, metric ellipses, mapped labels, no stripes/collateral); dark twins byte-verified; job_status re-render byte-identical. `gofmt -l .` empty (no Go touched).

## Frontend Cleanup F1+F2: Audit-Trail Friendly Labels + Client-IP Removal, Wallet Fee-Line Removal

- **Implementation Detail**: (F1) `employee_screen.dart` audit-trail card rendered `clientIpLine(entry['client_ip'])` (employee device IPs visible to the tenant owner) and the raw backend action code via `AppTypography.uppercaseLabel(action)` (`ACCOUNT_SUSPENDED`, `KYC_REVIEWED`, `DOCUMENT_VIEWED`). The IP line is removed from the UI and the dead `clientIpLine` ARB keys deleted EN+AR; action codes now render through a single shared mapping in new `frontend/lib/core/audit_labels.dart` (`auditActionLabel`: `ACCOUNT_SUSPENDED` -> "Account suspended", `ACCOUNT_REACTIVATED` -> "Account reactivated", `KYC_REVIEWED` -> "Identity review completed", `DOCUMENT_VIEWED` -> "Document viewed" via 4 new EN + Egyptian-Arabic ARB keys `auditActionAccountSuspended/AccountReactivated/KycReviewed/DocumentViewed` + `flutter gen-l10n`; unknown codes fall back to `humanizeAuditAction` (underscores -> spaces, sentence case, e.g. `SOME_NEW_EVENT` -> "Some new event"), never the raw uppercase code; free-form employee-typed actions ("Arrived at Pickup") pass through untouched; empty action renders the existing `unknownActionLabel`). The same helper replaces the raw uppercase title in `owner_history_screen.dart` `_buildActivityCard` (same defect class, no IP shown there). (F2) the `platformFeeLine` block (`Platform fee: {fee}%` under Request Payout) is removed from `wallet_screen.dart` per product decision; grep evidence showed `OwnerProvider.platformFeePercentage` + `fetchPlatformConfig` (`GET /users/platform/config`) had no other consumer (only `wallet_screen.dart` + `owner_provider.dart` + test mocks), so the field/getter/fetch method, both `platformFeeLine` ARB keys, and all test mocks (`golden_screens_test.dart`, `skeleton_loader_test.dart`, `owner_payout_test.dart` incl. its `/users/platform/config` fake branch) are removed. Adjacent 360dp fix in the touched screen: hero badge `AVAILABLE BALANCE` -> `BALANCE` and trend chip `+8.4% vs last mo` -> `+8.4%` (EN+AR) — the old pair overflowed the hero Row by 73px (yellow/black stripes, light wallet golden failing; reproduced at pristine HEAD via `git stash`, so pre-existing, not introduced here); no more overflow after the fix. Palette frozen — no `AppColors` values changed. No backend changes.
- **Backend follow-up (report only, NOT changed)**: `GET /auth/audit-log` (`services/auth-service/internal/handlers/auth.go` `GetAuditLog`) still returns full `AuditEntry` documents including `client_ip` to any caller whose JWT `UserID == tenant_id` — i.e. the tenant owner still receives every employee's device IP over the wire (`models.AuditEntry.ClientIP`, `bson:"client_ip"`, populated from `getClientIP(r)` at `POST /auth/employee/action`). The owner is the employees' employer/admin and the endpoint is tenant-scoped (403 otherwise), so this is a legitimate-admin-sees-telemetry shape rather than a cross-tenant leak; but since the UI no longer displays IPs, the field is now dead weight on the wire carrying employee PII (device IPs) to owner devices where it can be cached/logged. Recommendation: restrict server-side — either stop persisting `ClientIP` for routine employee actions, or strip `client_ip` from the `GET /auth/audit-log` response (keep it in CloudWatch security events where it belongs). Decision + server change deferred to the user.
- **Commit SHA**: ``c6997f08e9de0d78b3faa9e505b4a63b830cc6c4``
- **Verification**: `dart format --set-exit-if-changed` clean (2 test files reformatted), `flutter analyze` clean (0 issues), full `flutter test` 760/760 pass (was 595+65 new since that count — suite now totals 760 incl. new `test/audit_action_labels_test.dart` 10/10: EN+AR mapping, unknown-code humanization, free-form pass-through, widget no-IP/friendly-label case). `platform_config_test.dart` rewritten as F2 removal guards (no fee line under live config incl. 7.5% and 0.0% responses, `platform_wallet_id` never rendered). `owner_history_screen_test.dart` expectation updated (`EMPLOYEE TOGGLE` -> `Employee toggle`). Wallet light+dark goldens regenerated for the intentional layout change (fee line gone, shorter hero copy, overflow stripes gone) and verified passing. `gofmt -l .` empty (no Go touched).

## Employee Fare-Pending Panel, Destination Mini-Map, Provider Preservation (Issues 1+2A)

- **Implementation Detail**: Two employee-facing product issues, root-caused before fixing: (Issue 1) the "missing Complete Job button" is NOT a wrong gate — backend `CompleteJob`/`UpdateJobLocation` 409/403 anything non-`active` (verified in `jobs_handlers.go`), delivery jobs reach `active` at booking/accept while transport/ride jobs legitimately wait in `awaiting_price_response` (created there at `TrackJob`, activated only by `RespondPrice`-accept) with zero employee-side negotiation UI (employee screen has no price actions vs the customer's full negotiation card; `RespondPrice` authorizes the employee but nothing calls it) — so the `isActive` gate stays and the card now communicates: new `employee_price_pending_panel` (proposed fare via new `employeePricePendingTitle/Body/Expiry` EN+Egyptian-AR keys, live m:ss countdown reusing the screen's 1s tick, expired-proposal copy reusing `negotiationExpiredBanner`) instead of a bare status chip. A full employee negotiation UI (propose/respond) is intentionally NOT built here — backend-authorized but a feature-sized scope; recorded as finding F-flagged item in the sweep doc. (Issue 2 Option A) `JobLocation` has only lat/lng everywhere (no address field frontend or backend), so destination cards showed raw pairs — new shared `JobLocationMiniMap` (non-interactive `flutter_map` thumbnail at z15 with pin, same OSM tile template + UA constants, exact coords kept as small caption) rendered via a new backward-compatible `RouteTimeline.dropoffMap` slot at both employee card sites; `DESTINATION_ADDRESS_PROPOSAL.md` records the Option A/B tradeoffs with Option B (stored Nominatim display strings) STOPPED for decision — no backend work started. Adjacent integrity fix in the same accept→active→complete chain: `EmployeeJobsProvider` local rebuilds on `completeJob`/`acceptJobOffer`-fallback dropped `destination`/offer/cancellation-request fields (the destination map would vanish right after accepting); both now preserve all fields like `requestCancellation` already did. `EMPLOYEE_FUNCTIONAL_FINDINGS_2026-09.md` lists the Issue-3 sweep (9 frontend-only + 7 needs-backend open incl. blind offer-accept F1, all listed-not-fixed). Palette untouched; no new colors.
- **Commit SHA**: ``cdc87489e847edc3e7cdd67aa43edb0deaa63fa9``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` clean (0 warnings), `employee_jobs_screen_test.dart` +3 Issue-1/2 cases (awaiting-price hides Complete + shows panel/price/countdown + cancel available + map rendered; expired shows expired banner; no-destination shows fallback without map), `employee_jobs_provider_test.dart` +1 preservation case (accept fallback keeps destination/proposed/cancel-request state, clears offer expiry), `job_location_mini_map_test.dart` (pin/coords/slot/text-branch; 3/3). Golden fixtures carry no destinations → goldens byte-identical. Full `flutter test` suite green via pre-push gate. Backend checks (`gofmt -l .`, `shared/infra` tests via `make docs-check`) green.

---

## Shared Location Picker Dialog and Inline Spinner Closing Identity Gaps (Visual Audit V2)

- **Implementation Detail**: Per the fresh UI visual audit (`docs/frontend/UI_VISUAL_AUDIT_2026-09.md`, gaps G1–G2), two UI patterns the identity implied were never built as components: (G1) the location-picker dialog shell existed as 4 byte-near-identical inline copies (`customer_home_screen.dart`, `customer_marketplace_screen.dart` ×2, `owner_configuration_screen.dart` — same width-cap formula, `lg` radius, `md` inset/padding, title row, `md`-clipped map, confirm button) differing only in copy/keys/callback — new shared `LocationPickerDialog` (`title`/`initialLocation`/`confirmLabel`/`confirmButtonKey`/`confirmTrailingIcon`/`dialogKey`/`onConfirmed`, majority geometry, dismissible unchanged) adopted at all 4 sites (−300 lines, per-site dialog/confirm keys preserved so existing tests pass; owner-config picker normalizes to the majority size formula); (G2) bounded busy spinners existed ad-hoc in 5 places/3 sizes (8px dot, 18px refresh swaps, 20px send/attach/enable) while `ThemedLoadingIndicator` cannot serve small bounds (UX_PATTERNS Rule 4 size exception) — new shared `ThemedInlineSpinner` (`size`/`color`/size-ruled `strokeWidth`: hairline 1.5 ≤12px, standard 2.0 above) adopted at all 6 sites incl. the S10 settings progress. Palette untouched. `docs/frontend/STATUS.md` widget index extended with both files.
- **Commit SHA**: ``4951fe4be4f6e3844259fc0a7eecf1dca55d296a``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` clean (0 warnings), new `location_picker_dialog_test.dart` (chrome/keys, confirm-fires-selection-and-pops, close-without-callback, trailing icon; 4/4 passed) and `themed_inline_spinner_test.dart` (exact square box, color passthrough, stroke-width rule + override; 3/3 passed); adoption suites re-run green (customer_home, marketplace, owner_config, tickets, cancellation, jobs, sse). Full `flutter test` suite green via pre-push gate. Backend checks (`gofmt -l .`, `shared/infra` tests via `make docs-check`) green.

---

## Value-Identical Token Migration Across Screens and Widgets (Visual Audit V1)

- **Implementation Detail**: Per the fresh UI visual audit (`docs/frontend/UI_VISUAL_AUDIT_2026-09.md`, findings V-T1–V-T8), the A8 token pass held with narrow, genuine drift — every fix below is value-identical (zero pixels, no golden churn): 77 raw icon sizes migrated to `AppIconSize` (`14→xs, 16→sm, 24→md, 32→lg, 48→xl`), including a new `AppIconSize.smMd = 20.0` gap token (mirroring the `AppRadius.smMd` precedent) absorbing all 38 `size: 20` sites across screens and shared buttons; `Colors.white` fleet-marker border and `AppColors.surface` map-pin borders unified to `AppColors.onPrimary` (same `#FFFFFF`, dark-proof semantics); raw `SizedBox(2/4)`, `vertical: 2`, and `AppSpacing.xs / 2` mapped to `xxs`/`xs`; raw 300ms durations and `Curves.easeInOut` mapped to `durationMedium`/`curveStateChange`; `StatusBadge` hand-rolled `toUpperCase()` routed through `AppTypography.uppercaseLabel`; marketplace unread count badge rebuilt on `ThemedPanel` (pixel-parity geometry) and the subscription plans header adopted to `ThemedSectionHeader`. Palette untouched — no token color value changed. Sizes 18/22/28/36 have no token and stay raw as a documented open proposal (future snap with golden regen).
- **Commit SHA**: ``9cedc0b15598f028644430b6e89002f795adeb1d``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` clean (0 warnings), new `design_token_compliance_test.dart` regression guard (documented token values + source scans for raw hex/bare palette/icon sizes/spacing-motion values/status-badge transforms; 5/5 passed — it caught the two missed `vertical: 2` paddings mid-task). Unchanged goldens are the pixel-identity proof (full suite green via pre-push gate). Backend checks (`gofmt -l .`, `shared/infra` tests via `make docs-check`) green.

---

## Restore Notification Dismiss Target to 44px (Audit S14)

- **Implementation Detail**: Per `docs/frontend/UI_UX_AUDIT_2026-09.md` finding S14, the per-card dismiss `IconButton` overrode Material's 48px default down to 24×24px constraints nested inside the card's own navigation tap area, inviting mis-taps in both directions (delete when opening, open when deleting). Restored `BoxConstraints(minWidth: 44, minHeight: 44)` keeping the 16px `AppIconSize.sm` visual and zero padding — same repair shape as the A8 banner-dismiss restoration and the E20–E22 44px convention (Rule 10), now with a stable `dismiss_notification_<id>` key. No shared-widget change (single call site).
- **Commit SHA**: ``dd746348c3a7243c63f20deaded1bc3697d07149``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` clean (0 warnings), `notifications_screen_test.dart` + 1 new S14 case asserting the 16px visual with ≥44px constraints on both axes. Full `flutter test` suite green via pre-push gate. Backend checks (`gofmt -l .`, `shared/infra` tests via `make docs-check`) green.

---

## Lock 2FA-Enable Switch During Round-Trip (Audit S10)

- **Implementation Detail**: Per `docs/frontend/UI_UX_AUDIT_2026-09.md` finding S10, enabling 2FA awaited `auth.toggleTwoFactor(true)` with the switch static for the whole round-trip, so rapid taps queued multiple PATCHes (same defect class as tracked E-05, different control). `SettingsScreen` is now `StatefulWidget` (const constructor and all five call sites unchanged) holding a `_toggling2fa` flag: the enable path sets it around the await (cleared in `finally`), and while set the switch is replaced by a 20px progress indicator (`settings_2fa_toggle_progress`), refusing re-trigger until resolve — mirroring the disable path's existing `_isLoading` handling. The disable flow (confirm + password dialogs) is untouched.
- **Commit SHA**: ``330cc4d415d33ea221fff975de060af62ad27e73``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` clean (0 warnings), `settings_screen_test.dart` mock extended with a `toggleGate` completer + 1 new S10 case (mid-round-trip switch absent with progress shown and exactly one PATCH queued via fixed-frame pumps; resolved switch back ON with `onChanged` live and success snackbar). Pre-existing enable/disable tests pass unchanged. Full `flutter test` suite green via pre-push gate. Backend checks (`gofmt -l .`, `shared/infra` tests via `make docs-check`) green.

---

## My-Account Address Inline Validation, Empty State, and Delete Undo (Audit S9/S3/S8)

- **Implementation Detail**: Per `docs/frontend/UI_UX_AUDIT_2026-09.md` findings S9, S3, and S8, the frequent-addresses card scattered its feedback: (S9) the 10-cap and empty-add errors surfaced (if at all) in the distant top form banner while the field had no validator — the add row now owns a `_addressFormKey` scope with `AutovalidateMode.onUserInteraction` and a validator returning the inline cap message (`myAccountMaxAddressesError`, reused) or the empty hint (new `myAccountAddressRequired`, EN + Egyptian-AR via `flutter gen-l10n`); `_addAddress` validates first, and a form `reset()` after each successful add prevents the cleared field from flashing a spurious required error (locked by test); the submit-time >10 guard stays as a server-data safety net; (S3) the zero-addresses bare italic text is now a `ThemedEmptyState` (location icon, existing `myAccountNoAddresses` copy, `myAccountAddButton` action) that adds typed input directly or focuses the field when empty; (S8) the one-tap delete keeps its red affordance but follows with an "Address removed — UNDO" snackbar (new `myAccountAddressRemoved` + `undoAction` keys) that reinserts the exact text at its stored index.
- **Shared Widget Changes**: `themed_text_field.dart` gains an optional `FocusNode` passthrough (programmatic focus; additive, existing call sites unaffected); `themed_success_banner.dart` `showSuccess` gains optional `actionLabel`/`onAction` rendering a `SnackBarAction` mirroring the `showError` retry pattern (additive, existing callers render exactly as before).
- **Commit SHA**: ``982c5aa8f36266fab60cef3f9009081ef6dc2189``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` clean (0 warnings), `my_account_screen_test.dart`: pre-existing 11th-address test rewritten to the inline contract (cap text inline, top banner absent) + 3 new cases (S9 empty-add inline hint with nothing added; S3 empty state renders, action adds typed input, no spurious error after add; S8 delete → snackbar → UNDO restores at original index ahead of Work; 12/12 passed). Full `flutter test` suite green via pre-push gate. Backend checks (`gofmt -l .`, `shared/infra` tests via `make docs-check`) green.

---

## Lock Email-Change Dialog Dismiss to Match Money Dialogs (Audit S12/S13)

- **Implementation Detail**: Per `docs/frontend/UI_UX_AUDIT_2026-09.md` findings S12 and S13, the two-step email-change dialog was the outlier against the deposit/payout/password-dialog majority on both dismiss axes: (S12) `show()` left `barrierDismissible` at its default `true`, so an outside tap discarded the step-2 OTP state (`_targetEmail`) and forced a restart — now `barrierDismissible: false`, keeping the explicit close button as the single exit (consistent-dismiss Rule 6: input-collecting dialogs lock); (S13) the close button popped unconditionally, allowing mid-request dismissal during in-flight `requestEmailChange`/`confirmEmailChange` calls the siblings deliberately prevent — now `onPressed: _isLoading ? null : pop`, mirroring `deposit_funds_dialog.dart`/`payout_request_dialog.dart` exactly.
- **Commit SHA**: ``4ac6a5d77718c1c47026eb2be97d8b8e2535a0a5``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` clean (0 warnings), `email_change_dialog_test.dart` mock extended with an optional `requestGate` completer + 2 new cases (S12 barrier tap leaves the dialog and step-1 field mounted; S13 close `onPressed` is null mid-submit via fixed-frame pumps, re-enabled with step 2 rendered after release; 9/9 passed). Full `flutter test` suite green via pre-push gate. Backend checks (`gofmt -l .`, `shared/infra` tests via `make docs-check`) green.

---

## Keep Payout Cache on Error and Unify Wallet Refresh (Audit S6/S15)

- **Implementation Detail**: Per `docs/frontend/UI_UX_AUDIT_2026-09.md` findings S6 and S15: (S6) `OwnerProvider.fetchPayoutRequests` wiped `_payoutRequests = []` in its catch, so a transient payout-list failure cleared the cached list and the screen showed the "no payouts" empty state *and* the error banner simultaneously — conflicting signals with the empty state's withdraw CTA active on possibly stale balances — now the catch keeps the last-good list and lets the banner + retry be the sole error signal; (S15) the wallet's three refresh paths had divergent coverage (pull-to-refresh and banner retry refetched dashboard + config + payouts while the ledger empty-state button refetched dashboard only, so a payout-list failure survived the retry placed next to it) — extracted one `_refreshAll()` routine on the screen state and pointed all three call sites at it (distinct from tracked O-07, which is dialog-side).
- **Commit SHA**: ``c4a54cc19c2c7a6f76efff340db58c4541b0e33e``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` clean (0 warnings), `owner_payout_test.dart` fake extended with a `failPayoutRequests` outage switch + 2 new cases (S6 plain provider test: cached entry survives the failing refetch with error set; S15 widget test: ledger empty-state refresh after a fresh outage surfaces `wallet_screen_error`, which the old dashboard-only refresh could never produce; 11/11 passed). Full `flutter test` suite green via pre-push gate. Backend checks (`gofmt -l .`, `shared/infra` tests via `make docs-check`) green.

---

## Surface Stored Load and 2FA-Disable Errors Distinctly (Audit S4/S5)

- **Implementation Detail**: Per `docs/frontend/UI_UX_AUDIT_2026-09.md` findings S4 and S5, two screens ignored already-stored provider failures: (S4) `MyAccountScreen._loadAndPrepopulate` never read the post-A4 stored `fetchUserProfile` error, so the user edited a silently stale profile with the submit-time banner as the first signal — now the stored error is captured into a dedicated `_loadError` state rendering `my_account_load_error_banner` with its own `_retryLoad` retry (re-fetch then repopulate), kept separate from the submit-scoped `my_account_error_banner` per the one-banner-per-retry rule; (S5) the 2FA-disable password dialog always showed the generic wrong-password string even for 429 lockouts (inviting retries that extend the lockout) — `AuthProvider.toggleTwoFactor` now stores `_lastErrorStatusCode` alongside `_error` (mirroring `fetchUserProfile`/`verifyResetCode`), and the dialog catch reads both: 429 surfaces the verbatim server lockout text with wait time under its own `disable_2fa_lockout_banner` key with no retry affordance (mirroring the reset-code lockout banner), other non-401 failures surface the stored server/connectivity copy, and only a true 401 keeps the generic wrong-password string.
- **Commit SHA**: ``c30cc4281374385a51f8e14cfe8eb7a1354117f7``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` clean (0 warnings), `my_account_screen_test.dart` mock extended with controllable fetch failure + 2 new S4 cases (load banner with stored copy and no submit banner; reload retry re-fetches and clears), `settings_screen_test.dart` mock extended with stored error/status doubles + 2 new S5 cases (429 lockout copy under its own key with no wrong-password text and exactly one attempt; offline connectivity copy), while pre-existing test (g2) still proves the generic copy for true 401s. Full `flutter test` suite green via pre-push gate. Backend checks (`gofmt -l .`, `shared/infra` tests via `make docs-check`) green.

---

## First-Paint Hydration Gating on Subscription and Wallet (Audit S1/S11/S16)

- **Implementation Detail**: Per `docs/frontend/UI_UX_AUDIT_2026-09.md` findings S1, S11, and S16, three screens rendered defaults/zeros/empties as fact before their first fetch resolved (same defect class, one shared fix pattern): (S1) `SubscriptionScreen` had no `initState` fetch, so a cold start rendered the default `'free'` tier as fact — wrong plan card active, wrong CTA enabled, `pending_payment` banner hidden — now it self-hydrates via `fetchDashboardData` when the new `OwnerProvider.isDashboardHydrated` flag is false (mirroring the `fetchPlatformConfig` cached-value guard) and renders an exclusive `subscription_loading_indicator` while `isLoading`, matching the wallet gate; (S16) `WalletScreen.initState` never called `fetchDashboardData`, so a fresh provider rendered `$0.00` balances with no loading and no error — now it does (token-guarded, like the refresh path); (S11) wallet payout/ledger sections branched on `isEmpty` only, flashing "no payouts / no transactions" mid-refresh with cached dashboard data — each empty state is now gated on `!isLoading`, with the in-flight window rendering slim inline section loaders (`payout_section_loading` / `ledger_section_loading`) instead of the "no data" cards.
- **Commit SHA**: ``49bcd6f81dd4b49d9f89d67524568e0fa4561b89``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` clean (0 warnings), `subscription_screen_test.dart` mock extended with controllable `mockIsLoading`/`mockDashboardHydrated` + 3 new S1 cases (cold start self-hydrates, hydrated slice not refetched, loader owns first paint), `owner_payout_test.dart` + 2 new cases (S16 real-provider hydration asserts `isDashboardHydrated` + `500.00` hero; S11 pinned-loading provider asserts section loaders with zero empty-state text, using fixed-frame pumps since the spinners animate indefinitely). Golden `_MockOwnerProvider` overrides all three fetches as no-ops with `isLoading false`, so wallet/subscription goldens are pixel-unchanged. Full `flutter test` suite green via pre-push gate. Backend checks (`gofmt -l .`, `shared/infra` tests via `make docs-check`) green.

---

## Confirm Subscription Billing Changes with Consequence Dialog (Audit S7)

- **Implementation Detail**: Per `docs/frontend/UI_UX_AUDIT_2026-09.md` finding S7, both subscription buttons fired `_changeSubscription` one-tap with zero confirmation — upgrade immediately charges $19.99/mo, downgrade silently drops Pro features — with less ceremony than the payout two-step confirm in the same app. Both call sites now route through `_confirmAndChangeSubscription`, which presents `ConfirmActionDialog.show` stating the consequence upfront (new EN + Egyptian-AR `subscriptionUpgradeConfirmTitle/Message` and `subscriptionDowngradeConfirmTitle/Message` keys via `flutter gen-l10n`; downgrade styled `isDestructive: true`, matching the recon-resolve destructive convention) and fires `_changeSubscription` only on confirm. The post-failure snackbar retry still re-fires the network call directly (already-confirmed intent, legitimate retry per the retry-must-re-fire-network rule).
- **Commit SHA**: ``2f6d2f473cabdf754e48eed22f9b22acdc426209``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` clean (0 warnings), `subscription_screen_test.dart`: pre-existing one-tap upgrade test rewritten to the confirm flow (dialog opens, nothing fires, confirm fires `paid`) plus 3 new S7 cases (upgrade dialog states $19.99 consequence and Cancel bills nothing; confirm fires `updateSubscription(paid)`; downgrade dialog states feature loss, is destructive, confirm fires `free`; 10/10 passed). Full `flutter test` suite green via pre-push gate. Backend checks (`gofmt -l .`, `shared/infra` tests via `make docs-check`) green.

---

## Gate Notifications Empty State on History Loading (Audit S2)

- **Implementation Detail**: Per `docs/frontend/UI_UX_AUDIT_2026-09.md` finding S2, the notifications screen's `ListScreenTemplate` invocation omitted `isLoading`, so every cold start rendered the empty state — complete with its "Back to Home" pop action — while `fetchHistory` was still in flight, and a tap during load exited the screen (mini pop-trap). Passed `isLoading: provider.isLoadingHistory` (one-line change, as the audit suggested) so the template's loading state wins mid-fetch; history-fetch errors keep surfacing via the existing header `notifications_error_banner` (whose retry re-runs `initSse`, covering both SSE and history recovery), which the audit explicitly allowed keeping.
- **Commit SHA**: ``3e36c8d484bf79bcb1b5a59d63753d68fe9d9470``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` clean (0 warnings), `notifications_screen_test.dart` extended with a controllable `mockLoadingHistory` flag on the mock provider plus 2 new cases (mid-fetch renders `list_template_loading` with no "Back to Home" pop action; settled empty still renders the empty state; 7/7 passed). Full `flutter test` suite green via pre-push gate. Backend checks (`gofmt -l .`, `shared/infra` tests via `make docs-check`) green.

---

## Skeleton Loading Placeholders Across Employee Roster, Owner History, and Recon Queue (Audit E1, E2, E3)

- **Implementation Detail**: Per `docs/frontend/UI_UX_AUDIT_2026-09.md` findings E1, E2, and E3, initial loading states across owner and employee screens relied on bare centered spinners rather than skeleton layout placeholders:
  - Employee Roster & Audit Trail (E1): In `employee_screen.dart`, replaced `ThemedLoadingIndicator` with `ListView.separated` of `EmployeeRosterCardSkeleton` (`key: Key('employees_roster_skeleton_list')`) during initial roster fetch, and a `ListView.builder` of `AuditTrailCardSkeleton` (`key: Key('audit_trail_skeleton_list')`) during initial audit trail fetch, reserving pull-to-refresh for subsequent network updates.
  - Owner History Tabs (E2): In `owner_history_screen.dart`, replaced bare centered `ThemedLoadingIndicator` spinners across all three tabs with skeleton card lists matching real card geometries: `AuditTrailCardSkeleton` list (`key: Key('owner_history_activity_skeleton_list')`) for the Activity tab, `EmployeeJobCardSkeleton` list (`key: Key('owner_history_jobs_skeleton_list')`) for the Jobs tab, and `LedgerCardSkeleton` list (`key: Key('owner_history_ledger_skeleton_list')`) for the Ledger tab.
  - Reconciliation Queue (E3): In `owner_reconciliation_queue_screen.dart`, supplied a `ListView.builder` of `ReconciliationCardSkeleton` (`key: Key('reconciliation_queue_skeleton_list')`) as `loadingWidget` to `ListScreenTemplate`, eliminating the template's default fallback spinner.
  - Shared Widget: Extended `frontend/lib/widgets/skeleton_loader.dart` with reusable skeleton primitives: `EmployeeRosterCardSkeleton` (matching worker avatar, username, email, ID badge, and status chip), `AuditTrailCardSkeleton` (matching audit event action, timestamp, and client IP), `LedgerCardSkeleton` (matching financial icon, description, job ID, and amount), and `ReconciliationCardSkeleton` (matching escrow order header, failure detail rows, and dual resolution buttons).
- **Commit SHA**: ``3e432e18307c844fba9f14ab5c3f6ccaec96cf7a``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` clean (0 warnings), widget and primitive unit tests added/updated in `skeleton_loader_test.dart` (asserting all 4 new skeleton primitives render exact shimmer structures; 13/13 passed), `owner_employees_test.dart` (asserting roster and audit trail skeletons on initial load; 13/13 passed), `owner_history_screen_test.dart` (asserting skeletons across Activity, Jobs, and Ledger tabs; 9/9 passed), and `reconciliation_queue_test.dart` (asserting reconciliation card skeletons on initial load; 11/11 passed). Full golden screen test suite passed 58/58 byte-identical (`golden_screens_test.dart`). Backend checks (`gofmt -l .`, `shared/infra` tests) green.

## Fleet Map Stale-While-Revalidate, Non-Blocking Refresh Signals, Focal Roster Elevation, and Dashboard Real Urgency (Audit E16, E18, E19, E23, E25)

- **Implementation Detail**: Per `docs/frontend/UI_UX_AUDIT_2026-09.md` findings E16, E18, E19, E23, and E25, owner and employee workflows lacked background refresh signals, wiped maps on revalidation, suffered from card hierarchy competition, and contained deceptive static mock actions:
  - Fleet Map Stale-While-Revalidate (E16): In `map_tracking_provider.dart:84–176`, updated `hydrateOwnerFleet` to retain existing markers during network revalidation rather than clearing them upfront, assembling `freshMarkers` locally and updating `_employeeMarkers` atomically. In `owner_fleet_map_screen.dart`, kept map canvas and markers rendered while revalidating, adding a non-blocking `LinearProgressIndicator(key: Key('fleet_map_revalidating_indicator'))` along the top of the map layer.
  - Reason-Typed Cancel Dialog Modal Dismiss Lock (E18): Confirmed and documented architectural invariance per `UX_PATTERNS.md` Rule 6 on `cancel_job_dialog.dart:39–49` (`barrierDismissible: false`), ensuring user-input drafts collecting typed cancellation reasons cannot be discarded accidentally by outside taps.
  - Non-Blocking Background Refresh Signals (E19): In `employee_jobs_screen.dart:230–265`, added a non-blocking `LinearProgressIndicator(key: Key('employee_jobs_refresh_indicator'))` during background refreshes when jobs are already loaded, preventing silent content swaps under active couriers. In `employee_home_screen.dart:50–65`, wired incoming `job_alert` notifications to trigger a transient `ThemedSnackBar.showSuccess(key: Key('job_alert_dispatch_snackbar'), l10n.newDispatchAlertMessage)`.
  - Employee Roster Focal Hierarchy and Warning Disclosure (E23): In `employee_screen.dart:194–700`, elevated the registered worker roster as the primary focal element (`variant: ThemedCardVariant.elevated`, `topAccentColor: Theme.of(context).colorScheme.primary`, and leading domain icon badge). Demoted the destructive worker freeze/unfreeze form to an administrative warning panel (`topAccentColor: error`, warning border, `ExpansionTile(key: Key('freeze_worker_expansion_tile'), initiallyExpanded: false)`).
  - Removal of Static Mock Maintenance Chip (E25): In `home_screen.dart:1046–1120`, removed the deceptive static mock vehicle maintenance chip ("Van #402 engine warning") which previously routed users to the worker roster without any maintenance capability, retaining exclusively the real pending reconciliation queue action (`urgent_reconciliation_chip`).
  - Localization: Added `newDispatchAlertMessage` and `freezeWorkerSubtitle` in `app_en.arb` and `app_ar.arb`.
- **Commit SHA**: ``e5273b49ccdc9dce133328b0711c66cdd4fcada1``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` clean, widget and unit tests added in `map_tracking_test.dart` (asserting linear revalidation indicator and stale marker retention; 13/13 passed), `employee_jobs_screen_audit_test.dart` (asserting non-blocking linear progress; 6/6 passed), `employee_home_screen_test.dart` (asserting transient dispatch alert snackbar on job_alert; 7/7 passed), `owner_employees_test.dart` (asserting focal roster and collapsed freeze expansion tile; 12/12 passed), and `owner_home_screen_test.dart` (asserting removal of fake maintenance chip; 15/15 passed). Full golden test suite passed 58/58 byte-identical. Backend `gofmt -l .` and `shared/infra` tests clean.

## Owner Configuration Screen Fetch Retry, Inline Validation, Progressive Disclosure, and Visual Hierarchy (Audit E10, E11, E15, E17, E24)

- **Implementation Detail**: Per `docs/frontend/UI_UX_AUDIT_2026-09.md` findings E10, E11, E15, E17, and E24, the owner service configuration experience lacked fetch failure recovery, mixed client-side form validation into top-level network retry banners, lacked inline coordinate error indicators, suffered from form length fatigue, and had flat visual hierarchy:
  - Fetch Failure & Retry Banner (E10): In `owner_configuration_screen.dart`, added `_fetchError` state and `ThemedErrorBanner(key: Key('owner_config_fetch_error_banner'), message: _fetchError!, onRetry: _loadAndPrepopulate)` displayed when initial service loading fails and services are empty.
  - Client Validation vs API Error Separation (E11, E15): Separated client-side form validation errors from top network retry banners. Reserved `_errorMessage` banner strictly for API failure responses (`createService` / `updateOwnerServiceConfig`). Added `autovalidateMode: AutovalidateMode.onUserInteraction` across form fields, validated business address and working hours inline (`ownerConfigAddressInvalid`, `ownerConfigHoursInvalid`), made coverage radius inline-required (> 0), and surfaced inline coordinate validation errors (`owner_config_location_inline_error`) directly below the location picker button when latitude/longitude are unset.
  - Progressive Disclosure for Working Hours (E17): Wrapped the 7-day schedule configuration in an `ExpansionTile(key: Key('schedule_per_day_expansion_tile'), initiallyExpanded: true)` inside a `Material(color: Colors.transparent)` wrapper within `ThemedCard`, preventing vertical form bloat while preserving full customization access.
  - Visual Hierarchy Elevation (E24): Styled business identity and pricing cards with semantic domain icon badges (`Icons.storefront_outlined`, `Icons.payments_outlined`), semantic top accent and border colors (`topAccentColor`, `borderSide`), and wrapped the primary save action in a dedicated focal container panel (`ThemedPanel`).
  - Shared Widget: Added `autovalidateMode` parameter to `ThemedTextField` (`frontend/lib/widgets/themed_text_field.dart`), allowing underlying `TextFormField` validation modes to be configured declaratively without modifying default validation behavior elsewhere.
- **Commit SHA**: ``80f01783e5fc2576a57e6da79781d7ac82413ad9``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` clean, widget tests added in `owner_configuration_screen_test.dart` (asserting fetch error banner with retry re-fetch, client validation not triggering top retry banner, missing location inline error, and per-day ExpansionTile; 19/19 passed), full golden suite passed 58/58 (`golden_screens_test.dart`). Backend checks (`gofmt -l .`, `shared/infra` tests) green.

## Upfront Escrow Consequence on Cancel and Worker Freeze Confirmation Dialog (Audit E13/E14)

- **Implementation Detail**: Per `docs/frontend/UI_UX_AUDIT_2026-09.md` findings E13 and E14, destructive owner-side workflows lacked upfront consequence explanations and confirmation guards:
  - Owner Cancel Job Dialog (`home_screen.dart:1354–1375`): When an owner initiates cancellation on an active job with locked escrow, the dialog now provides explicit upfront warning copy (`l10n.ownerCancelJobEscrowWarning(amount)`) detailing the immediate automatic customer refund, or plain cancellation consequence (`l10n.ownerCancelJobPlainWarning`) for COD jobs, via the existing `bodyText` parameter on `CancelJobDialog.show`.
  - Worker Account Freeze/Unfreeze (`employee_screen.dart:656–690`): Wrapped the worker status toggle submission in `ConfirmActionDialog.show`. For freezing (`isFreezing = true`), displays `l10n.freezeWorkerConfirmTitle` and `l10n.freezeWorkerConfirmMessage(targetEmail)` ("Are you sure you want to freeze worker {email}? This will immediately block their login and hide them from active dispatch.") with destructive styling (`isDestructive: true`). For unfreezing, displays `l10n.unfreezeWorkerConfirmTitle` and `l10n.unfreezeWorkerConfirmMessage(targetEmail)`.
  - Localization: Added `ownerCancelJobEscrowWarning`, `ownerCancelJobPlainWarning`, `freezeWorkerConfirmTitle`, `freezeWorkerConfirmMessage`, `unfreezeWorkerConfirmTitle`, and `unfreezeWorkerConfirmMessage` in `app_en.arb` and Egyptian-AR `app_ar.arb`.
- **Commit SHA**: ``b1521f897e82fc57ed69f4160b3283b1dfd5b794``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` clean, widget tests added in `owner_cancellation_respond_test.dart` (asserting upfront escrow warning copy on `CancelJobDialog`, 6/6 passed) and `owner_employees_test.dart` (asserting freeze confirmation dialog presentation, consequence copy, cancel aborting without API call, and confirm dispatching `setActive: false`; 11/11 passed). Full Flutter test suite green.

## Enforce 44px Minimum Touch Targets Across Shared PillFilterBar, Fleet Map, and Jobs Screen (Audit E20-E22)

- **Implementation Detail**: Per `docs/frontend/UI_UX_AUDIT_2026-09.md` findings E20, E21, and E22, interactive controls on owner and employee screens fell below the standard 44×44px touch target:
  - Shared Widget: `PillFilterBar` (`pill_filter_bar.dart:106–125`): Replaced fixed `height: 36` with `constraints: BoxConstraints(minHeight: 44, minWidth: 44)` and `alignment: Alignment.center`. Per repo shared-widget discipline, this fix directly resolves sub-44px targets on employee roster (`employee_screen.dart`), owner history (`owner_history_screen.dart`), and reconciliation queue (`owner_reconciliation_queue_screen.dart`).
  - Fleet Live Map (`owner_fleet_map_screen.dart:320–448`): Expanded floating filter pills (`_selectedFilter == 'all'`, `'on_route'`, `'idle'`) with `constraints: BoxConstraints(minHeight: 44, minWidth: 44)` and `alignment: Alignment.center`, and added test keys (`fleet_filter_pill_all`, `fleet_filter_pill_on_route`, `fleet_filter_pill_idle`).
  - Employee Jobs Screen (`employee_jobs_screen.dart:1016–1046`): Wrapped details toggle `InkWell` child in `ConstrainedBox(constraints: BoxConstraints(minHeight: 44, minWidth: 44))` with `vertical: AppSpacing.xs` padding and rounded ripple radius, preserving compact visual styling while meeting 44×44 touch target requirements.
- **Commit SHA**: ``b7414d13cdb01f51c8065503193eca2ce92c2046``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` clean, widget geometry tests added in `shared_widgets_test.dart` (asserting `PillFilterBar` chips meet min 44px height and width), `map_tracking_test.dart` (asserting floating pills meet min 44px height and width), and `employee_jobs_screen_audit_test.dart` (asserting details toggle meets min 44px height and width). Golden screen baselines re-rendered under pinned Flutter suite and all 58/58 passed (`golden_screens_test.dart`). Backend checks (`gofmt -l .`, `shared/infra` tests) green.

## Actionable Empty States and Recovery Across Roster, History, Recon Queue, and Fleet Map (Audit E4-E7)

- **Implementation Detail**: Per `docs/frontend/UI_UX_AUDIT_2026-09.md` findings E4, E5, E6, and E7, filtered views and empty notices across owner and employee screens lacked iconography, descriptions, or recovery affordances:
  - Employee Roster (`employee_screen.dart:304–320`): Replaced bare filtered-empty text with `ThemedEmptyState` (`filtered_empty_employees_state`) featuring `search_off_outlined` icon, `noWorkersMatchFilter` title, `adjustFiltersDesc` description, and `clearFiltersBtn` action resetting `_searchController` and `_statusFilter = 'all'`.
  - Owner History (`owner_history_screen.dart:373–387`): Replaced bare filtered-empty text on Jobs sub-tab with `ThemedEmptyState` (`filtered_empty_jobs_state`) featuring `search_off_outlined` icon, `noJobsMatchFilter` title, `adjustFiltersDesc` description, and `clearFiltersBtn` action resetting `_jobsSearchController` and `_jobsStatusFilter = 'all'`.
  - Reconciliation Queue (`owner_reconciliation_queue_screen.dart:280–297`): Replaced bare filtered-empty text with `ThemedEmptyState` (`filtered_empty_recon_state`) featuring `search_off_outlined` icon, `noReconMatchFilter` title, `adjustFiltersDesc` description, and `clearFiltersBtn` action resetting `_searchController` and `_selectedCategory = 'all'`.
  - Fleet Live Map (`owner_fleet_map_screen.dart:454–485`): Added `empty_fleet_refresh_button` `IconButton` (`Icons.refresh`) to `_buildEmptyFleetNotice` invoking `provider.hydrateOwnerFleet(widget.token!)` directly from the notice card.
  - Localization: Added `clearFiltersBtn` ("Clear Filters" / "مسح الفلاتر") and `adjustFiltersDesc` ("Try adjusting your search query or status filter." / "جرب تعديل كلمة البحث أو فلتر الحالة.") in `app_en.arb` and Egyptian-AR `app_ar.arb`.
- **Commit SHA**: ``58e14e5fce63bd817de6929f0661ae4c42ce958c``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` clean, widget tests added in `owner_employees_test.dart` (E4, 9/9 passed), `owner_history_screen_test.dart` (E5, 6/6 passed), `reconciliation_queue_test.dart` (E6, 10/10 passed), and `map_tracking_test.dart` (E7, 10/10 passed). Golden suite updated for fleet map notice refresh button and all 58/58 passed (`golden_screens_test.dart`). Backend `gofmt -l .` clean, `shared/infra` tests pass.

## Persistent Inline Error Banners on Audit Trail Tab and Fleet Map (Audit E8/E9)

- **Implementation Detail**: Per `docs/frontend/UI_UX_AUDIT_2026-09.md` findings E8 and E9, stored-but-unread provider errors masqueraded as empty states on the employee roster audit tab (`employee_screen.dart:703–792`, `owner_provider.dart:211–213`) and the fleet live map (`owner_fleet_map_screen.dart:142–236, 574–587`, `map_tracking_provider.dart:128–131, 166–168`). On the audit trail tab, surfaced `ThemedErrorBanner(key: Key('audit_log_error_banner'), message: ownerProvider.error!, onRetry: _refreshAuditLog)` and suppressed the contradictory "No audit events recorded" empty state when fetch fails. On the fleet map, captured available-employees sub-fetch failures in `MapTrackingProvider._error`, gated the empty fleet notice on `provider.error == null`, and surfaced `provider.error` via `ThemedErrorBanner(key: Key('fleet_map_error_banner'), message: provider.error!, onRetry: () => provider.hydrateOwnerFleet(widget.token!))` inside `_buildConnectionBanner`.
- **Commit SHA**: ``946adc98dfd49aaa65663fb154a2166623a72b4f``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` clean, `owner_employees_test.dart` extended with 2 new cases (asserting error banner on audit fetch failure, empty state suppression, and retry triggering; 8/8 passed), `map_tracking_test.dart` extended with 2 new cases (asserting error banner on fleet hydration failure, empty notice suppression, retry callback, and empty notice rendering on clean zero-state; 10/10 passed), golden screens tests 58/58 passed byte-identical. No backend changes.

## Owner Cancellation Request Confirmation Dialog and Decision-Specific Toasts (Audit E12/E26)

- **Implementation Detail**: Per `docs/frontend/UI_UX_AUDIT_2026-09.md` findings E12 and E26, owner approve and decline decisions on employee cancellation requests fired immediately with zero confirmation on tap, followed by a generic "Request resolved." toast for opposite outcomes (`home_screen.dart:114–136, 1283–1319`). Wrapped both decisions in `ConfirmActionDialog.show` within `_respondCancellationRequest`, stating the exact consequence upfront (approve confirms job cancellation and full escrow refund to customer, styled with `isDestructive: true`; decline confirms courier remains assigned to active job). On success, replaced the generic toast with decision-specific localized strings (`ownerCancelRequestApproved` / `ownerCancelRequestDeclined`, EN + Egyptian-AR via `flutter gen-l10n`).
- **Commit SHA**: ``c9d2a902adef957a8cbfcf37971f56816fc502f8``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` clean, `owner_cancellation_respond_test.dart` updated and extended (asserting dialog presentation, consequence copy, cancel aborts submission with 0 provider calls, approve/decline confirm flows, and distinct success snackbar copy; 5/5 passed), full `flutter test` 640/640 green. No backend changes.

## Unavailable Job Status Keeps a Single Retry CTA (Audit C10)

- **Implementation Detail**: Per `docs/frontend/UI_UX_AUDIT_2026-09.md` finding C10, `job_status_screen.dart` rendered two identical retry buttons for `unavailable` jobs — one inside `_buildUnavailableBusyCard`, one in `_buildActionButtons` (same `_retryBooking` handler, same `retryBookingAction` copy, shared `_isRetrying` flag). Removed the action-row duplicate (`job_status_unavailable_retry_button`); kept the in-card button (`job_status_retry_button`) because it sits directly under the all-couriers-busy explanation, closest to the failure context. Purely structural — no behavior change, since both were already in sync.
- **Commit SHA**: ``3020b8a6861211e4844d7a9e774f23810c537fcd``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` (No issues found!), 1 new case in `frontend/test/job_cancellation_test.dart` (in-card retry present, action-row key absent, exactly one `PrimaryButton` on screen), `job_cancellation_test.dart` 12/12 green. No backend changes.

## Shared Pending Pulse Dot for Dispatch-Search Waits (Audit C9)

- **Implementation Detail**: Per `docs/frontend/UI_UX_AUDIT_2026-09.md` finding C9, three screens rendered static text while `pending_dispatch` (a minutes-long background search) ran underneath. Root-cause call: one new shared widget `frontend/lib/widgets/pending_pulse_dot.dart` (`PendingPulseDot` — 8px dot, 500ms `repeat(reverse: true)` fade via `AppMotion` tokens, no new dependencies, no custom painters) instead of three bespoke animations, so the signal is identical everywhere and future screens inherit it. Wired at all three sites, each gated on its own pending condition: `job_status_screen.dart` step-1 subtitle (`showPendingPulse` param on `_buildFulfillmentStep`, true only while status is exactly `pending_dispatch` and not cancelled — cleared on assignment); `customer_jobs_screen.dart` fare row next to the existing `matchingCourierLabel` (existing `isPendingDispatch` flag); `customer_job_map_screen.dart` waiting notice (this screen carries no status field — the notice's own markers-empty visibility condition IS the pending gate, so the dot renders and clears with it). Shared-widget note per repo rule: this ADDS a widget (no existing shared widget modified), consumed by exactly these three screens.
- **Commit SHA**: ``f6c23b44c7114385e652c067128b2fa19acdafce``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` (No issues found!), 6 new cases (dot present/absent per site: job-status stepper, jobs card, map notice with/without marker). Blast radius from the looping animation, all caught by the full-suite gate and fixed in the same step: 5 pre-existing tests that `pumpAndSettle`d a pending-dispatch screen timed out (2 early-chat, B2 cancel visibility, 2 cancellation flows) — converted to fixed pumps with C9 comments, assertions unchanged; goldens regenerated full-file with exactly 2 baselines moving (`customer_job_map_{,dark_}mobile_360x800.png`, the intended dot; job-status/jobs goldens byte-identical — their fixtures are not pending). Full `flutter test` 638/638 green. Test-harness rule recorded on the widget itself: screens showing the dot must be pumped with fixed frames, never settle. No backend changes.

## Ticket Dialogs Locked Against Outside-Tap Dismiss (Audit C8)

- **Implementation Detail**: Per `docs/frontend/UI_UX_AUDIT_2026-09.md` finding C8, the two `CreateTicketDialog` show sites (`customer_tickets_screen.dart:50-58`, `job_status_screen.dart:1260-1269`) used bare `showDialog`, so an outside tap discarded typed subject/description with no confirmation. Added `barrierDismissible: false` to exactly those two sites, matching the majority convention for input dialogs (`customer_marketplace_screen.dart:755-758`, `cancel_job_dialog.dart:39-41`); the existing Cancel button remains the single exit. `cancel_job_dialog.dart` and all other dialogs untouched per the audit's scope.
- **Commit SHA**: ``9f7c2efa2418ce59e51507bab00888cfc1ceeb75``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` (No issues found!), 2 new cases (one per site: open dialog, type a draft subject, tap outside at `Offset(10, 10)` — dialog and draft both survive), `customer_tickets_test.dart` + `create_ticket_test.dart` 22/22 green. No backend changes.

## Customer Home Activity Loading State (Audit C1)

- **Implementation Detail**: Per `docs/frontend/UI_UX_AUDIT_2026-09.md` finding C1, the recent-activity section rendered the `customerJobsEmpty` card while `fetchCustomerJobs` was in flight (zero loading references in the file). `_buildActiveJobsSection` now takes `marketplace.isLoading` and branches three exclusive states: fetch error + empty → the existing B1-F1 retryable banner (unchanged); loading + empty + no error → two `EmployeeJobCardSkeleton` rows (key `customer_home_activity_skeleton`); jobs present → the list (kept during refresh, stale-while-revalidate, so no flash); loaded-empty + no error → the existing empty card. Skeleton choice: reused `EmployeeJobCardSkeleton` — its title-plus-badge row geometry is the closest existing primitive to the activity card; `MarketplaceCardSkeleton` models booking cards (avatar/price layout) and `HomeDashboardSkeleton` is a full-dashboard skeleton, so neither fits this section. Note the error composition tightened as a side effect: previously the banner co-rendered above the "no orders" card on failure; now error + empty renders the banner alone (the B1-F1 regression test asserts only the banner, still green).
- **Commit SHA**: ``af2fe90245e93168b859e95aee852f2e398d907a``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` (No issues found!), 4 new cases in `frontend/test/customer_home_screen_test.dart` (skeleton present + empty/error absent while loading; empty card with no skeleton when loaded-empty; banner-only with error + loading; cached list kept during refresh), full home suite 11/11 green. Test-harness note: the group pumps fixed frames, never `pumpAndSettle` — the shimmer loops forever and settle times out. No backend changes.

## Customer Fetch Failures No Longer Masquerade as Empty State (Audit C2–C7)

- **Implementation Detail**: Per `docs/frontend/UI_UX_AUDIT_2026-09.md` Step-1 group, reusing `docs/frontend/UX_PATTERNS.md` Rule 1 exactly (persistent `ThemedErrorBanner` + `onRetry`, no pattern variation). **C2/C3** (`chat_provider.dart`, `ticket_chat_screen.dart`, `chat_screen.dart`): `fetchChannelHistory` never set `_isLoading` (owned by ticket create/attachment flows), so both screens' loading branches were dead during history fetch and every open flashed the empty placeholder — new dedicated `_isLoadingHistory` flag set/cleared around the fetch (existing `_isLoading` semantics untouched); ticket-chat loader branch is now `chat.isLoading || chat.isLoadingHistory` (preserves the attachment-upload loader), job-chat branch is `messages.isEmpty && (isConnecting || isLoadingHistory)`. **C4** (`ticket_chat_screen.dart`): failed history fetch stored on `chat.error` but never read — added the Rule-1 banner branch above the message stream, byte-for-byte the `chat_screen.dart:262-266` shape (`chat.error != null && subscriptionError == null` → `ThemedErrorBanner(onRetry: _connectAndLoad)`). **C5** (`customer_marketplace_screen.dart` `ServiceRatingWidget`): per-card `_failed` flag — failure renders a compact refresh `IconButton` retry affordance (full Rule-1 banner too heavy for a card row) instead of the `noRatingsLabel`, which is now reserved for genuine zero counts. **C6** (`rating_screen.dart`): `_otherPartyStatusError` flag set in the status-check catch — `_buildBlindStatusVisualizer` renders a retryable `ThemedErrorBanner` (`rating_status_error_banner`, new `ratingStatusCheckFailed` EN + Egyptian-AR key) instead of the "waiting for other party" state; the AppBar refresh action doubles as retry. **C7** (`ticket_chat_screen.dart`): send-failure snackbar gains `onRetry: _sendMessage` — straight copy of `chat_screen.dart:102-106` (text was already preserved on failure in both).
- **Commit SHA**: ``ee7cc716a175f44fa1d393c671bd04aee79fea0e``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` (No issues found!), new `frontend/test/customer_failure_states_test.dart` 7/7 pass — each test positively distinguishes failure from the old misleading render (C2/C3: loader present + empty icon absent mid-fetch, then loader absent + placeholder present on success-empty; C4: banner present on failure, gone after retry-success while the same placeholder renders banner-free; C5: label absent + retry present on failure, star row after retry, plus a genuine-zero case keeping label with no retry; C6: waiting copy absent + error banner present on failure, reversed after AppBar-retry; C7: text preserved + RETRY action present, second tap re-fires). Neighboring suites green (ticket attachment, early courier chat, marketplace, rating, chat dedup, tickets, create-ticket — 56/56 combined). Follow-up `80b5e4d...`: the new `isLoadingHistory` getter broke one existing suite (`employee_jobs_screen_audit_test` pumps `ChatScreen` with an `implements ChatProvider` mock lacking the getter) — caught by the pre-push full-suite gate, fixed by declaring `isLoadingHistory = false` on all four `implements ChatProvider` test mocks; full suite re-verified 626/626. No backend changes.

## KYC Refresh Error/Busy/Focal + Reset-Flow Back Links and Resend Demotion (Audit A4/A5/A6/A8/A9/A10)

- **Implementation Detail**: Per `docs/frontend/UI_UX_AUDIT_2026-09.md` Step-3 group. **A4** (`auth_provider.dart`, `kyc_document_upload_screen.dart`): `fetchUserProfile` stored nothing on failure (bare `debugPrint`), so both KYC refresh paths rendered stale status with zero signal — it now clears `_error` at start and stores `friendlyErrorMessage(e)` + status code on failure (mirroring all 8 sibling methods; signature stays `Future<void>` so the 5 existing callers and the `MockAuthProvider` override are untouched), and the KYC body shows `ThemedErrorBanner(message: auth.error!, onRetry: _refreshUserData)` (key `kyc_refresh_error_banner`) above the status card. Blast-radius checked: `home`/`owner_configuration` never read `auth.error`; `my_account` reads it only in its submit catch (unaffected); login/signup/OTP banners cleared at each submit start, plus Step-1 logout clearing, so no stale error leaks across screens. **A5** (`reset_password_new_screen.dart`): the session-expired banner keeps its message but gains a `SecondaryButton` "Back to email step" (key `reset_back_to_email_button`, new `resetBackToEmailStep` EN + Egyptian-AR key) that `pushAndRemoveUntil`s a fresh `ForgotPasswordScreen` — replacing `onRetry: null` with an explicit next action; network (non-401) failures keep banner + retry with no back button. **A6** (both reset screens): footers off the misleading "Already have an account? Sign In" copy (which only `pop()`s one step) to step-specific Back links with back icon — "Back to email step" on screen 2 (pop lands on screen 1), "Back to code step" on screen 3 (pop lands on screen 2), new `resetBackToCodeStep` key; "Sign In" copy now lives only on screen 1 where pop() truly returns to Login. **A8** (`reset_password_otp_screen.dart`): Resend demoted to `SecondaryButton(isOutlined: true, icon: Icons.refresh)`, full-width (dropped the `Align(centerEnd)` wrapper) — byte-for-byte the otp_screen resend contract, so Verify is the single amber focal CTA. **A9** (`kyc_document_upload_screen.dart`): build computes `firstIncompleteKey` (first slot with neither server doc nor local pick) and passes `isFirstIncomplete` into `_buildDocumentSlotCard` — only that slot keeps the focal `PrimaryButton`; remaining incomplete slots render outlined `SecondaryButton` with the same key/text/handler (button text counts in tests unchanged: still 4×/3× "Upload Document"). **A10** (same screen): `_isRefreshing` flag set around `fetchUserProfile` (early-return re-trigger guard included) drives the AppBar action — 18px spinner (key `kyc_refresh_busy`, button key `kyc_refresh_button`) until resolve — covering post-frame auto-refresh, AppBar tap, and pull-to-refresh, which share `_refreshUserData`. The AppBar spinner is intentionally a raw `CircularProgressIndicator`: `ThemedLoadingIndicator` is a centered full-size widget that cannot fit AppBar action bounds (flagged for open audit item X-01's remaining-sites list rather than hidden).
- **Commit SHA**: ``013eadb8919c566587e65591ee99dce6c87b583e``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` (No issues found!), full `flutter test` 619/619 pass (was 607 pre-task: +4 Step-1, +1 Step-2, +7 Step-3 — 4 forgot flow/back-link/resend-style cases, 3 KYC A4/A9/A10 cases). Goldens: full-file `--update-goldens` + re-verify 58/58 — exactly 2 baselines changed (`kyc_document_upload_{,dark_}mobile_360x800.png`, the intended A9 restyle; login/signup/otp/forgot goldens byte-identical since their banners are error-state-only). No backend changes.

## Reset OTP Screen Auto-Verifies on PIN Completion (Audit A7)

- **Implementation Detail**: Per `docs/frontend/UI_UX_AUDIT_2026-09.md` finding A7, `otp_screen.dart` auto-submitted on PIN completion (`onCompleted: _submit`) while `reset_password_otp_screen.dart` only called `state.didChange(code)` — users trained by the login OTP screen waited on the reset screen for something that never happened. Root-cause call, deliberately a call-site patch and NOT a widget change: `OtpPinInput.onCompleted` is an optional `ValueChanged<String>?` that the widget already fires consistently on every full-length entry (`otp_pin_input.dart:150-160`); only two production call sites exist (the third usage is the debug-only component library), and the widget cannot perform verification itself (no provider access, no form validation, no navigation, no busy-state ownership) — a widget-level "auto-verify default" would couple a reusable input to auth flows, so the defect is the missing contract at the call site. Fix: `onCompleted: (_) => _verifyCode()` on the reset screen, plus an `auth.isLoading` early-return guard at the top of `_verifyCode` so a completion event landing mid-flight (paste + manual tap, or a second full-length keystroke) cannot double-submit — `verifyResetCode`/`forgotPassword` both hold `isLoading` for the whole round-trip, and the Verify `PrimaryButton` additionally disables via `isLoading` plus its own in-flight lock.
- **Commit SHA**: ``c0046986224d5cc9f908d7720761f1f04e2970b6``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` (No issues found!), `frontend/test/forgot_password_screen_test.dart` 8/8 pass — the existing wrong-code case now proves auto-submit (banner with zero taps, then manual retry makes call 2), plus a new gated-Completer case proving a second completion mid-flight is absorbed (still exactly 1 verify call, error banner on release). Neighboring OTP suites (`auth_inline_error_banner_test`, `otp_screen_redesign_test`, `otp_rtl_arabic_test`, `shared_widgets_test` OtpPinInput cases) unaffected — widget API unchanged.

## Persistent Inline Error Banners on Login, Signup, OTP (Audit A1/A2/A3)

- **Implementation Detail**: Per `docs/frontend/UI_UX_AUDIT_2026-09.md` findings A1–A3, `login_screen.dart`, `signup_screen.dart`, and `otp_screen.dart` surfaced auth failures only via `ThemedSnackBar.showError` — no persistent in-place signal. Fix copies the proven `forgot_password_screen.dart:137-143` pattern verbatim: a `ThemedErrorBanner(message: auth.error!, onRetry: _submit)` above the email field (login, key `login_error_banner`), above the username field (signup, key `signup_error_banner`), and inside the OTP card above the PIN input. OTP keeps TWO banner sites (keys `otp_verify_error_banner` / `otp_resend_error_banner`, `onRetry: _submit` vs `_resendCode`) selected by a new local `_failedAction` flag (`verify`/`resend`, set in each failure branch, cleared on resend success) — two unconditional sites would have rendered the same provider message twice, so exactly one renders at a time while each failure mode keeps its correct retry. Snackbars are kept untouched as transient supplements (they already carried the correct `onRetry`). Supporting provider hardening in `auth_provider.dart`: `logout()` and `forceLogout()` now clear `_error`/`_lastErrorStatusCode`, so the new logged-out banners can never render a previous session's failure (e.g. a failed profile refresh followed by logout). Test-harness note discovered while writing the tests: a `SnackBar` carrying an action persists by Material default (`persist = persist ?? action != null` in the framework's `SnackBar`), so retry-bearing snackbars legitimately outlive the 2s `snackBarDisplay` window even in fake-async — verified with throwaway probes (deleted afterwards); the new tests therefore assert the *banner* survives past the window, not snackbar absence.
- **Commit SHA**: ``165beab9e3f2623692dea26c2793bd465eef8c93``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` (No issues found!), new `frontend/test/auth_inline_error_banner_test.dart` 4/4 pass (each pumps 3s past the snackbar window and asserts the banner persists + no navigation on failure; verify-vs-resend banner exclusivity asserted both ways), neighboring suites green (`auth_screens_test`, `auth_provider_test`, `settings_screen_test`, `otp_screen_redesign_test`, `forgot_password_screen_test`, `otp_rtl_arabic_test` — 51/51 combined), goldens untouched (banners render only on error state).

## Password-Reset Phase 2 Bound to a Possession Token (ADR-0026 Gap)

- **Implementation Detail**: ADR-0026's phase 2 (`POST /auth/reset-password`) authorized on email + stored `otp_verified` + `otp_expires_at` — nothing proving the caller is the party that supplied the correct OTP in phase 1, so anyone knowing only the target's email could complete a reset during the verified window (reproduced pre-fix with a real test: email-alone phase 2 returned 200 `{"message":"password reset successfully"}`). Fix, all in `auth-service` plus the Flutter carrier: (1) `store.VerifyOTPAndIssueResetToken` mints 32 `crypto/rand` bytes (base64url, 43 chars) and writes the SHA-256 hex digest + `reset_token_expires_at` (independent 10-minute clock from verification, not the send-time `otp_expires_at`) inside the SAME atomic `FindOneAndUpdate` keyed on the exact OTP ciphertext — the existing resend/race protection extends to the token with no second write (shared `consumeOTP` core; `VerifyOTP` itself delegates with nil extras so the login 2FA flow is byte-identical in behavior); the raw token is returned exactly once in the verify-code response, never logged/persisted. (2) Re-verification overwrites the token fields (rotation) and `SetOTP` clears them (resend alone kills the live token). (3) `ResetPasswordRequest` gains `reset_token`; phase 2 hashes the submission and constant-time-compares against the stored digest plus the token-expiry check — unknown email, no token, wrong token, and expired token all return the SAME generic `invalid or expired reset verification` 401, and a missing/empty token falls into that 401 too (deliberately no distinct 400, so "no token" is indistinguishable from "bad token"); success clears the token fields in the same update (single-use); IP/email rate limiting untouched. `otp_verified` is still set (shared core) but no longer authorizes phase 2. (4) Flutter: `AuthProvider` holds `resetToken` (set on verify, cleared on reset success — no statics), screen 2 navigates on receipt, screen 3 submits the held token and shows the restart message without firing when absent. `APPLICATION_MAP.md` regenerated with curated `KnownEndpoints` rows; ADR-0026 gains an amendment section (original decision text preserved verbatim).
- **Commit SHA**: ``213210bd759c24b5d2cdbda0019528ccc09e70e2``
- **Verification**: Gap reproduced pre-fix with a real test (`PRE-FIX email-alone phase2 status=200 body={"message":"password reset successfully","status":"success"}`); post-fix the same test gets the generic 401. 5 new cases in `reset_password_token_test.go` (email-alone gap, wrong-token byte-identical to unknown-email, single-use, re-verify rotation, resend-kills-token) + `SuccessCarriesNoToken` renamed to assert token-only carriage; all existing phase-2 callers re-threaded with captured tokens. `gofmt`/`go build`/`go vet` clean, full `auth-service` module suite green. Frontend: `dart format`/`flutter analyze` clean, full `flutter test` 601/601 pass (goldens unchanged — the token is invisible), `make ci` full gate green.

## Cancel-Button Nested-Tap Test Now Asserts No Detail Navigation

- **Implementation Detail**: The `frontend/test/job_cancel_buttons_test.dart` case "Tapping cancel opens dialog, not the detail screen" (added by the prior employee/customer-cancel task) only asserted the dialog opens without exception — the test's own name claimed no-navigation, but gesture-arena "inner button wins" was implied, never verified. Additive fix, not a replacement: kept the dialog-opens assertion and added the explicit negative `expect(find.byType(JobStatusScreen), findsNothing)` after tapping the list-card Cancel button, plus the previously-missing `job_status_screen.dart` import. Matcher convention taken from this codebase's existing navigation tests (`customer_jobs_screen_test.dart` asserts `find.byType(JobStatusScreen)`/`findsOneWidget` for the positive card-tap case) — nothing invented. No production-code change (`customer_jobs_screen.dart`, providers, dialog all untouched).
- **Commit SHA**: ``f3cedf7796804c3502df03685bd0abc1ec2b37a5``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` (No issues found!), targeted `flutter test test/job_cancel_buttons_test.dart` 6/6 pass (incl. the strengthened case), full `flutter test` 595/595 pass, `shared/infra` `go test ./...` green (changelog-edit requirement).

## Fleet Map Showed Raw Employee IDs Instead of Names (Owner Usability)

- **Implementation Detail**: Every pin/sidebar entry on `OwnerFleetMapScreen` (`frontend/lib/screens/owner_fleet_map_screen.dart`, 6 `employeeId` render sites: pin label ~204, avatar initials ~429, card title ~446) rendered the raw truncated `employeeId` — unreadable for a non-technical business owner. The username was already available via `GET /auth/employees` (`EmployeeResponse{ID, Username,...}` in `services/auth-service/internal/handlers/auth.go`), already held by `OwnerProvider.employees` (`List<dynamic>` roster maps) — no second fetch introduced: the screen only calls `fetchEmployees(token)` when that list is still empty, and joins markers to the roster by `id`. `EmployeeMarkerData` (`frontend/lib/models/employee_marker.dart`) gains a nullable `employeeName` (tolerant `fromJson` passthrough, `copyWith` support); `MapTrackingProvider.setEmployeeNameLookup` backfills stored markers and stamps all 4 marker-creation sites (fleet hydration ×2, customer hydration, live `location_update`), preserving a prior name on heartbeats when no lookup is set. The screen re-derives the lookup every build from a nullable `OwnerProvider?` watch (verified supported by provider 6.1.5+1; missing provider → empty lookup, no crash) and applies changes post-frame behind a `mapEquals` change guard plus a `mounted` check — so a roster fetch completing after markers render still resolves names (no race, one frame of fallback at most). Unmatched/stale IDs render `Unknown: <truncated-id>` via the existing `statusUnknown` l10n key (no new ARB keys; never bare "null"), and avatar initials use the name's first letter, falling back to the legacy ID-derived characters. `CustomerJobMapScreen` deliberately untouched (courier-ID display to customers is out of scope; its `courier-77` assertions pass unchanged). No shared-widget change.
- **Commit SHA**: ``0770204e8313542d71bfbdfe5c96acd5096ca511``
- **Verification**: 4 new cases in `frontend/test/owner_fleet_map_names_test.dart` (resolved name on pin + card with name-derived initial, `Unknown: <truncated>` fallback with ID-derived initials, missing-provider no-crash fallback, provider backfill/clear/late-heartbeat unit); `map_tracking_test.dart` owner-screen assertions updated to the fallback (roster-less fixtures). `dart format --set-exit-if-changed` clean, `flutter analyze` (No issues found — incl. fixing 2 self-introduced lints mid-task: a redundant import and a null-aware-on-short-circuit warning), full `flutter test` 595/595 pass (was 591 + 4 new), fleet-map goldens byte-identical (golden fixtures seed no markers).

## Clear-All Notifications Gateway Routing Bug (Bare Collection Path 3xx)

- **Implementation Detail**: The Flutter "clear all" action (`NotificationsProvider.clearAll()` → `apiClient.delete('/notifications')`, the natural REST shape for the collection) never reached `notification-service`. Root cause at the gateway mux layer (confirmed via `git blame`/current read before fixing): every route in `services/api-gateway/internal/config/config.go` ends in `/` (notifications at line 109), which Go's `http.ServeMux` treats as subtree-only, so `mux.Handle(route.Prefix, handler)` in `services/api-gateway/cmd/main.go` left the exact bare path (`/api/v1/notifications`) to ServeMux's automatic redirect (observed `307` + `Location: /api/v1/notifications/` with empty body on this toolchain for both DELETE and OPTIONS at the mux layer) instead of proxying it — while `DELETE /notifications/{id}` already satisfied the subtree match and worked. Fixed at the mux registration level via an extracted `registerServiceRoutes` helper (`cmd/main.go`) that mounts each exact bare-path companion (`strings.TrimSuffix(prefix, "/")`) with the same proxy handler alongside its subtree pattern, so both shapes proxy directly with no redirect in between for every HTTP method including OPTIONS/DELETE. Frontend call and backend `DeleteAll` handler deliberately untouched. One mechanism note for future readers: the gateway's `Logging` middleware short-circuits OPTIONS with 200 before the mux, so the browser-visible failure was the DELETE itself being 3xx-redirected (method-preserving redirects on non-GET verbs are mishandled by some clients) — the regression test therefore pins the mux layer directly.
- **Commit SHA**: ``df2f93349c8c439175e2ea1e0a01d7b60ad79954``
- **Verification**: Fail-first repro (temporary test replicating the old single-pattern registration) showed `BEFORE method=DELETE status=307 location="/api/v1/notifications/" body=""` and identical for OPTIONS; after the fix, 3 new cases in `services/api-gateway/cmd/route_registration_test.go` pass (bare-path DELETE → direct 200 `{"message":"all notifications deleted"}` with the fake backend observing `DELETE /notifications` and zero `Location`/3xx; bare-path OPTIONS → direct 204; `DELETE /api/v1/notifications/<id>` still proxies to `DELETE /notifications/<id>`). `gofmt -l` empty, `go build ./...` / `go vet ./...` / `go test ./... -count=1` green for both `api-gateway` (6/6 packages incl. `cmd`) and `notification-service` (5/5 packages) modules.

## Employee RouteTimeline Showed Static Labels Instead of Per-Job Coordinates

- **Implementation Detail**: Both `RouteTimeline` instantiations in `frontend/lib/screens/employee_jobs_screen.dart` (incoming-offer card `_buildIncomingOfferCard` and active-job card `_buildJobCard`) passed static l10n strings (`clientAddressConfirmedLabel`, `employeeJobsDestinationCoordinates`) as the `pickupDetail`/`dropoffDetail` lines, so every job rendered identical text instead of its own route data. Per `RouteTimeline`'s contract (bold primary `*Address` line + secondary `*Detail` sub-line), the `*Address` params stay as static section titles (`pickupLocationLabel`/`deliveryDestinationLabel`), while the `*Detail` params now render real data via the shared, testable `JobLocation.formatCoordinates()` (`"30.0444, 31.2357"`, 4-decimal, matching the `customer_marketplace_screen` precedent): pickup from `job.location`, dropoff from `job.destination` with an explicit `routeDestinationNotSetYet` fallback (new EN + Egyptian-AR string) when `destination == null` — never "0.0, 0.0", never a crash. No address field was invented and no geocoding API was called (none exists in this codebase). Adjacent cleanup in the same commit: `app_en.arb` had a duplicate `pickupLocationLabel` key (confirmed via grep, identical values); removed the second definition in both `app_en.arb` and `app_ar.arb` (same duplication) + `gen-l10n`. The now-unused `clientAddressConfirmedLabel`/`employeeJobsDestinationCoordinates` keys were deliberately kept — `pickupLocationLabel`/`deliveryDestinationLabel` remain intentional static titles on other screens (`employee_history_screen`, `job_status_screen`, `customer_marketplace_screen`), so nothing else referenced the removed dup and no key another screen needs was deleted.
- **Commit SHA**: ``cc555cfa2f0f9ad42baad4eb8e4f07bb11fc28be``
- **Verification**: `dart format --set-exit-if-changed` clean, `flutter analyze` (No issues found!), 4 new cases in `frontend/test/employee_route_coordinates_test.dart` (formatter unit, active-card coords, offer-card coords, null-destination fallback; old static strings asserted absent), full `flutter test` 585/585 pass (was 581 + 4 new). Only the 6 employee goldens regenerated for the intentional content change; all other goldens byte-identical.

## Missing Timezone Database in Production Image Broke Working-Hours Evaluation (ADR-0025)

- **Symptom**: Owner sets hours 9–9 in the config screen and save looks fine, but a customer order reports the business closed with a mismatched reopen time (e.g. noon).
- **Root Cause**: Not a code-logic bug at any seam — the real owner-screen interaction yields a byte-exact `same_daily` 09:00/21:00 payload (proven via widget-driven capture), `UpdateService` persists it verbatim, and the evaluator/listing/TrackJob all agree at real local time. The fault is environmental: the `alpine:3.20` production image ships no zoneinfo and no Go toolchain, so `time.LoadLocation("Africa/Cairo")` fails in prod and `loadScheduleLocation` silently degrades to UTC. A 09:00–21:00 Cairo business then reads closed all morning with reopens 09:00Z, which Cairo devices render as noon. Unit/integration tests never caught it because dev/CI hosts (and the Go toolchain's bundled `zoneinfo.zip`) resolve Cairo fine — including inside `golang:1.26.6-alpine`, which misled one reproduction attempt.
- **Fix (`services/user-service/internal/models/schedule.go`)**: `import _ "time/tzdata"` embeds the IANA database in the binary so `Africa/Cairo` resolves everywhere the binary runs, independent of host zoneinfo. No other service uses `LoadLocation`, so no other binary needs the import; no Dockerfile change needed.
- **Regression Test (`TestLoadScheduleLocation_NeverDegradesToUTC`, `models/schedule_test.go`)**: Pins the contract that Cairo (and its fallback) never degrade to UTC plus the EEST offset at a reference instant. Proven fail-first (`--- FAIL: TestLoadScheduleLocation_NeverDegradesToUTC`) and post-fix pass by running the compiled package tests inside bare `alpine:3.20`; full models suite also passes there post-fix.
- **Commit SHA**: ``dc96a95e38d052444085980baf7dd7d68702e1d4``
- **Verification**: `gofmt`/`go build`/`go vet` clean; full `go test ./... -count=1` in `user-service` 100% pass (0 skips) against dedicated no-auth mongo + local redis; scratch reproduction files removed before committing.

## Tier 1 Behavioral Audit Remediations (Resource Leaks, Rating Lockout, Money Flow Retry, and Chat Deduplication)

- **Implementation Detail**:
  - **TicketChatScreen WebSocket Disposal Teardown (`ticket_chat_screen.dart`, `chat_provider.dart`)**:
    - Resolved critical defect where `ticket_chat_screen.dart` scheduled `chat.disconnect()` inside `addPostFrameCallback((_) { if (mounted) { chat.disconnect(); } })`. Because `mounted` is always `false` after `dispose()`, the disconnect callback was dead code, leaking WebSocket connections and reconnect timers indefinitely.
    - Caches `ChatProvider` in `didChangeDependencies()` and invokes `disconnect()` synchronously in `dispose()`.
    - Hardened `chat_provider.dart` `disconnect()` to absorb notifications safely if called during widget tree disposal phases.
    - Added regression tests in `frontend/test/a6_disposal_test.dart` asserting disconnect on disposal.
  - **Customer Rating Flow Role Lockout & Party Resolution (`ratings_handlers.go`, `rating_screen.dart`)**:
    - Resolved critical defect where customers were prompted on `JobStatusScreen` to rate completed deliveries, but `RateJob` strictly enforced Owner <-> Employee ratings, returning HTTP 403 Forbidden on customer ratings.
    - Backend: Updated `services/user-service/internal/handlers/ratings_handlers.go` `RateJob` authorization matrix to allow Customer <-> Courier (`job.UserID` <-> `job.EmployeeID`) and Customer <-> Owner (`job.UserID` <-> `job.OwnerID`). Added self-rating (`400 Bad Request`) and incomplete job (`400 Bad Request`) guards.
    - Frontend: Updated `frontend/lib/screens/rating_screen.dart` `_determineParties()` to dynamically route between courier, customer, and owner based on user role and job assignees.
    - Added backend unit test suite `services/user-service/internal/handlers/ratings_target_guard_regression_test.go` covering 9 role authorization scenarios, and updated `frontend/test/rating_screen_test.dart` and `frontend/test/golden_screens_test.dart`.
  - **Pseudo-Retry on Money Dialog Error Banners (`deposit_funds_dialog.dart`, `payout_request_dialog.dart`)**:
    - Resolved high-severity UX bug where error banner "Retry" actions simply cleared the banner state (`setState(() => _dialogError = null)`) instead of re-submitting transactions.
    - In `deposit_funds_dialog.dart`: Extracted `_handleDeposit()` and wired `ThemedErrorBanner.onRetry: _isSubmitting ? null : _handleDeposit` and `onDismiss: () => setState(() => _dialogError = null)`.
    - In `payout_request_dialog.dart`: Extracted `_handlePayout()` and `_handleContinue()` and wired `ThemedErrorBanner.onRetry` and `onDismiss` across both form and confirmation steps.
    - Added regression tests verifying transaction re-submission in `frontend/test/deposit_funds_dialog_test.dart` and `frontend/test/payout_request_dialog_test.dart`.
  - **Chat Message Deduplication Silently Dropping Repeated Content (`chat-service`, `chat_provider.dart`)**:
    - Resolved high-severity defect where `ChatProvider._handleIncomingData` deduplicated messages purely on raw text, dropping consecutive identical messages (e.g. "Yes", "OK", "Thank you").
    - Backend: Added message `ID` and `CreatedAt` to `chat.Message` in `services/chat-service/internal/chat/hub.go`, and updated `services/chat-service/internal/store/mongodb.go` to store and return them in `PersistMessage` and `GetHistory`.
    - Frontend: Updated `frontend/lib/models/chat_message.dart` to parse `id` and `createdAt` with fallbacks. Updated `frontend/lib/providers/chat_provider.dart` deduplication to verify message ID matches or 2-second timestamp proximity rather than discarding repeated content.
    - Added tests in `services/chat-service/internal/store/mongodb_test.go` and `frontend/test/chat_provider_deduplication_test.dart`.
- **Verification**: Verified across `go test ./services/user-service/...` (100% pass), `go test ./services/chat-service/...` (100% pass), `flutter analyze` (0 issues), `flutter test` (545/545 pass), `make backend-frontend-parity-check` (100% pass), `make docs-check` (clean).

## Trip Distance Pricing (Pickup to Destination) and Mandatory Booking Destination

- **Implementation Detail**:
  - **Backend (`services/user-service/`)**:
    - Corrected fundamental money-correctness bug where job pricing was derived from courier proximity to pickup (`haversineKm(loc, courierLoc)`), causing jobs with close couriers to be severely underpriced and distant couriers to be overpriced regardless of actual trip distance.
    - Updated `TrackJob` (direct assignment) to compute distance from `req.Location` to `req.Destination`: `haversineKm(req.Location.Latitude, req.Location.Longitude, req.Destination.Latitude, req.Destination.Longitude)`.
    - Updated `AcceptJobOffer` (offer cascade acceptance) to compute distance from `job.Location` to `job.Destination`: `haversineKm(job.Location.Latitude, job.Location.Longitude, job.Destination.Latitude, job.Destination.Longitude)`. Courier proximity is completely ignored for pricing with zero dispatch fee.
    - Updated `CompleteJob` fallback distance computation to prioritize `job.Destination`.
    - Enforced mandatory `Destination` on all bookings across all service categories in `TrackJob` (`req.Destination != nil` and within valid bounds `[-90,90], [-180,180]` and not `(0,0)`), rejecting missing or invalid coordinates with HTTP 400 `invalid_coordinates`.
    - `internal/models/models.go`: Added `Destination Location` field to `Job`, `CreateJobRequest`, and response DTOs (`CustomerJobResponse`, `OwnerJobResponse`, `EmployeeJobResponse`).
    - Zero historical migration: existing jobs and historical escrow records left untouched as-is.
    - Audited and verified all 11 `haversineKm` call sites across the codebase.
    - Added comprehensive repro test suite `trip_distance_pricing_repro_test.go` proving the before-and-after dollar calculations on direct assignment and cascade acceptance.
  - **Frontend (`frontend/`)**:
    - `lib/models/job.dart`: Added `destination` field and updated `Job.fromJson`.
    - `lib/providers/marketplace_provider.dart`: Added `destinationLatitude` and `destinationLongitude` parameters to `bookJob`.
    - `lib/screens/customer_marketplace_screen.dart`: Updated `_BookingDialog` with interactive pickup and destination map pickers (`LocationPickerMap`), live Haversine trip distance calculation (`_tripDistanceKM`), dynamic suggested price estimate (`_estimatedPrice`), placeholder `" — "` when destination is unset, disabled booking button until destination selected, and updated trip distance pricing notice (`estimatedPriceTripNotice`).
    - `lib/screens/job_status_screen.dart`: Updated `_retryBooking` with destination coordinates.
    - `lib/l10n/app_en.arb` & `app_ar.arb`: Added 10 localized keys across English and Arabic for trip destination and distance UI.
  - **E2E & Integration Suites (`tests/e2e/`, `services/user-service/`)**:
    - Updated `tests/e2e/cuj_a_test.go` with destination coordinates and asserted `BookedDistance > 15.0 km` (actual trip distance Downtown -> Airport).
    - Updated `tests/e2e/contract_user_test.go` with positive destination booking and negative boundary tests for missing destination and invalid destination coordinates (34/34 routes pass).
    - Updated `cuj_d_test.go`, `cuj_f_test.go`, `cuj_g_test.go`, `auth_matrix_test.go`, and all `user-service` integration test payloads with destination coordinates.
- **Verification**: Verified via `go test ./...` in `services/user-service` (100% pass), `go test ./tests/contracts/...` (100% pass), `go test ./tests/e2e/...` (100% pass), `dart format` (clean), `flutter analyze` (0 issues), and `flutter test` (532/532 tests pass).

## Environment-Driven MONGO_URI Fallback in Integration Tests

- **Implementation Detail**: Resolved CI test failures across `user-service` and `chat-service` caused by hardcoded MongoDB credentials (`mongodb://root:devpassword123@...`) in newly added and legacy test files (`admin_reconciliation_test.go`, `admin_subscription_test.go`, `admin_tickets_test.go`, `balance_leak_regression_test.go`, `idempotency_race_regression_test.go`, `employee_dispatch_pricing_test.go`). Updated all test harnesses to read `os.Getenv("MONGO_URI")` first matching CI service credentials, falling back to local defaults only when `MONGO_URI` is unset. Added missing `"os"` package imports and verified repository-wide with 0 unhandled hardcoded test credentials remaining.
- **Verification**: Verified via `go test ./...` across all 5 Go services, `make docs-counts`, `make docs-check`, `make ci`. ✅

## Zero-Commission Platform Fee Remnants Cleanup (ADR-0017 Parity)

- **Implementation Detail**:
  - **Backend (`services/user-service/`)**:
    - `internal/store/mongodb.go`: Corrected stale seed log at line 204 from `Platform config seeded (15% fee)` to `Platform config seeded (0% fee)` to align log outputs with ADR-0017 zero-commission model.
    - `internal/handlers/handlers_test.go`: Corrected test comment at line 1673 from `15% of 50.0 = 7.5` to `0% (0.0). net = 50.0`.
  - **Frontend (`frontend/`)**:
    - `lib/l10n/app_en.arb` & `app_ar.arb`: Removed outdated text stating that platform fee is deducted on job completion from `employeeJobsConfirmCodMessage` ("This will mark Job #{jobId} as completed." / "سيتم تحديد الطلب #{jobId} كمكتمل.").
    - `test/platform_config_test.dart`: Added explicit test case asserting that `WalletScreen` displays `Platform fee: 0%` when `platform_fee_percentage` is 0.0.
- **Commit SHA**: ``619dde1b774f0a7a118baf5693e080f9c5d70eb7``
- **Verification**: Verified via `go test ./...` in `services/user-service` (100% pass), `flutter analyze` (0 issues), and `flutter test` (496/496 pass).

## Synchronous Auto-Dispatch, Real Courier Location Pricing, and Standalone Heartbeat Pings

> [!NOTE]
> **Superseded Model**: The synchronous forced auto-dispatch and immediate HTTP 422 rejection described in this entry were superseded on 2026-08-30 by the sequential accept/decline cascade dispatch model (accept-before-pricing, 60s offer countdown window, deferred distance pricing/escrow locking upon courier acceptance, and `pending_dispatch`/`unavailable` states; see [New Features Changelog](new-features.md)). The underlying courier location tracking, heartbeat pings, and Haversine proximity calculations introduced here remain foundational and are reused by the cascade.

- **Implementation Detail**:
  - **User Service (`services/user-service/`)**:
    - `internal/models/models.go`: Added `EmployeeLocation` model (`TenantID`, `EmployeeID`, `Latitude`, `Longitude`, `UpdatedAt`), `EmployeeLocationPingRequest`, and snapshotted fields on `models.Job`: `BookedDistance float64` and `AssignedEmployeeLocation *Location`.
    - `internal/store/mongodb.go`: Added `employee_locations` collection with compound unique index on `(tenant_id, employee_id)` and TTL index on `updated_at`. Implemented `UpsertEmployeeLocation`, `GetEmployeeLocation`, and `GetFreshEmployeeLocations` (scoped to tenant within freshness window). Added courier location seeding for test and demo tenants in `ensureSeedData`.
    - `internal/handlers/handlers.go`: Registered route `POST /users/employee/location` and documented in `docs/APPLICATION_MAP.md`.
    - `internal/handlers/jobs_handlers.go`:
      - Implemented `UpdateEmployeeLocation`: enforces authenticated `"employee"` role, validates coordinate bounds, applies 3-second minimum update interval gate (Redis backed), and validates speed plausibility against prior ping (rejects jumps > 150 km/h with 400 `implausible_speed`).
      - Implemented `findNearestAvailableEmployee`: queries fresh employee locations within a 5-minute window (`EmployeeLocationFreshnessWindow`), verifies employee active status via auth-service (`verifyEmployeeAssignment`), computes Haversine distance from customer pickup coordinates, and synchronously selects the closest courier. Returns `ErrNoCouriersAvailable` (HTTP 422 `no_couriers_available`) if none are available.
      - Updated `TrackJob`: when `req.EmployeeID == ""`, automatically runs synchronous auto-dispatch (`findNearestAvailableEmployee`). For direct-assign (`req.EmployeeID != ""`), verifies the assigned courier has a recorded location, rejecting with HTTP 422 `employee_location_unavailable` if absent. Replaced buggy business address pricing (`haversineKm(..., svc.Latitude, svc.Longitude)`) with actual assigned courier location. Snapshots `BookedDistance` and `AssignedEmployeeLocation` directly onto the created `Job`.
      - Updated `CompleteJob`: uses snapshotted `job.BookedDistance` for final reconciliation and escrow payouts, completely removing the business address fallback.
      - Updated `UpdateJobLocation`: dual-writes active job coordinates to `UpsertEmployeeLocation` to maintain standalone courier freshness during job runs.
    - Added dedicated test suite `employee_dispatch_pricing_test.go` covering standalone pings, throttle and speed plausibility rejection, fresh vs stale query filtering, nearest-candidate selection, 422 rejection paths, and mathematical proof that ride/delivery pricing derives from courier location rather than business address.
  - **Frontend (`frontend/`)**:
    - `lib/core/error_messages.dart`: Added `ErrorMessages.noCouriersAvailable` ("No couriers are currently available in your area. Please try again shortly.") and mapped HTTP 422 in `friendlyErrorMessage`.
    - `lib/providers/employee_location_provider.dart`: Added `startAvailabilityTracking(userToken)` and `stopAvailabilityTracking()` to ping `/users/employee/location` while online/available with no active job.
    - `lib/screens/employee_jobs_screen.dart`: Wired `_refreshJobs` to trigger `startAvailabilityTracking` when `activeJobs` is empty.
    - `lib/core/location_permission.dart`: Added defensive error handling for platform exceptions.
    - Added unit tests in `employee_location_tracking_test.dart` and `error_messages_test.dart` validating availability pings and 422 mapping.
- **Commit SHA**: ``1e78904a3c892e35ad3725590f15cb9d268480af``
- **Verification**: Verified via `go test ./...` in `services/user-service` (100% pass, 0 failures), `go test ./shared/infra/...` (100% pass including `TestChangelogCommitSHAs` and `TestDocgenFreshness`), `flutter analyze` (0 issues), `bash scripts/frontend_composition_gate.sh` (all checks passed), and `flutter test` (491/491 tests passed).

## Notification Mutation Filter Role-Blindness Fix and Graceful 404 Handling

- **Implementation Detail**:
  - **Notification Service (`services/notification-service/`)**:
    - `internal/store/mongodb.go`: Updated `userMutationFilter` signature to `(tenantID, userID string, roles []string, notificationID string) bson.M` and added `{"roles": bson.M{"$in": roles}}` to the recipient `$or` clause, aligning mutation permissions with `ListForUser` recipient visibility. Threaded `roles` through `Store` interface, `MongoDB`, and `memoryStore` for `MarkRead`, `MarkAllRead`, `Delete`, and `DeleteAll`.
    - `internal/handlers/handlers.go`: Extracted authenticated caller's role via `authenticateHeader(r)`, resolved role hierarchy (`resolveUserRoles`), and passed roles into store mutation calls.
    - `BroadcastJobAlert`: Retained `notif.UserID = req.EmployeeID` for live SSE and FCM push delivery to the assigned employee via `hub.Broadcast(notif)`, but cleared persisted `storeDoc.UserID = ""` so stored document is scoped by `Roles: ["owner", "employee", "client"]`, preventing 404 errors for co-recipients.
    - Added regression tests in `mongodb_test.go` (`TestMongoDB_BroadcastJobAlert_OwnerAndCustomerMarkReadDelete_Success`, `TestMongoDB_GlobalNotification_RoleScoped_MarkReadDelete_Success`) verifying owners, clients, and cross-tenant users can mark read and dismiss broadcast/global notifications without 404s.
  - **Frontend (`frontend/lib/providers/notifications_provider.dart`)**:
    - In `markAsRead(id)` and `dismiss(id)`, gracefully handled `ApiClientException` with status code 404 as already handled/deleted on the server, preventing error banners ("This item isn't available.") and avoiding rollback re-insertion of ghost items.
    - Added unit tests in `notifications_provider_persistence_test.dart` verifying 404 responses during dismiss and markAsRead do not surface error banners or restore dismissed items.
- **Commit SHA**: ``f6bf9f7ca3a89305887ebc8cead7216716774459``
- **Verification**: Verified via `go test ./...` in `services/notification-service` (100% pass, 0 failures), and `flutter test` across all frontend tests (490/490 passed).

## Isolated Per-Action Rate Limiters Across User Endpoints

- **Implementation Detail**:
  - Replaced the monolithic `newHandlerLimiter(5, "user")` in `services/user-service/internal/handlers/handlers.go` with dedicated, isolated per-action rate limiters:
    - `trackLimiter` (20 req/min, `user:track`): Customers and employees tracking or booking jobs; high interactive frequency.
    - `proposePriceLimiter` (20 req/min, `user:propose_price`): Active price negotiation interactions during quote negotiation.
    - `respondPriceLimiter` (20 req/min, `user:respond_price`): Acceptance/counter-proposals during price negotiations.
    - `cancelJobLimiter` (10 req/min, `user:cancel_job`): Sensitive state transition; 10/min prevents abuse while accommodating real retries.
    - `rateJobLimiter` (10 req/min, `user:rate_job`): Job completion rating submissions; 10/min prevents rating spam.
    - `depositLimiter` (10 req/min, `user:deposit`): Financial deposit attempts; 10/min provides strict financial abuse protection.
    - `ticketLimiter` (10 req/min, `user:ticket`): Support/complaint ticket creation budget reservation.
  - Updated handlers in `jobs_handlers.go`, `ratings_handlers.go`, and `wallet_handlers.go` to invoke their respective per-action limiter.
  - Added comprehensive test suite `isolated_rate_limiters_test.go` proving bursts on one action (e.g. `trackJob`) do not starve or throttle independent user actions (e.g. `cancelJob`, `proposePrice`, `respondPrice`, `rateJob`, `walletDeposit`), and verifying Redis key isolation.
- **Commit SHA**: ``f5d2909da2bef1d2feab2fa72e6c82dc9269f239``
- **Verification**: Verified via `go test ./...` in `services/user-service` (100% pass, 0 failures), and targeted test suite `go test -v ./internal/handlers/ -run TestIsolatedRateLimiters`.

## Functional UI/UX Fixes: Dark Mode Contrast, OTP RTL Layout, and KYC Scroll/Performance

- **Implementation Detail**:
  - **Shared Widgets (`frontend/lib/widgets/`)**:
    - `status_badge.dart`: Fixed low contrast in dark theme by mapping status strings to theme tokens: `active` to `Theme.of(context).colorScheme.primary` (contrast jumped from 1.04:1 failure to 8.97:1 PASS), `cancelled`/`rejected` to `context.semanticColors.danger` (5.29:1 PASS), and `pending`/`unverified` to `Theme.of(context).colorScheme.outline` (4.33:1 PASS).
    - `themed_empty_state.dart`: Switched static `AppColors.outline` with alpha to theme-aware `Theme.of(context).colorScheme.outline`.
    - `themed_loading_indicator.dart`: Switched static `AppColors.primary` valueColor to `Theme.of(context).colorScheme.primary`.
    - `route_timeline.dart`: Switched pickup dot from static `AppColors.primary` to `Theme.of(context).colorScheme.primary`.
    - `info_list_tile.dart`: Standardized leading icon color fallback to `Theme.of(context).colorScheme.primary`.
    - `confirm_action_dialog.dart`: Confirm button foreground now dynamically uses semantic danger or theme primary.
    - `create_service_dialog.dart`, `deposit_funds_dialog.dart`, `email_change_dialog.dart`, `payout_request_dialog.dart`: Standardized dialog headers to `onSurface`, field prefix icons to `onSurfaceVariant`, and dropdown borders to theme `outlineVariant`/`primary`.
    - `form_screen_template.dart`: Added optional `onRefresh` parameter that wraps `scrollableBody` in a root `RefreshIndicator`, preventing nested scrollable starvation.
    - `otp_pin_input.dart`: Wrapped PIN box Row in `Directionality(textDirection: TextDirection.ltr)` and configured `TextField(textDirection: TextDirection.ltr)` so digit boxes always render left-to-right regardless of ambient app locale; updated focused border and digit text styles to theme primary.
  - **Screens Hardened (`frontend/lib/screens/`)**: Remediated remaining low-contrast dark mode elements in `notifications_screen.dart`, `wallet_screen.dart`, `customer_marketplace_screen.dart`, `employee_jobs_screen.dart`, `job_status_screen.dart`, `rating_screen.dart`, `owner_fleet_map_screen.dart`, `owner_configuration_screen.dart`, `customer_home_screen.dart`, `customer_job_map_screen.dart`, `home_screen.dart`, `employee_screen.dart`, `owner_history_screen.dart`, `service_screen.dart`, `my_account_screen.dart`, `update_required_screen.dart`, `chat_screen.dart`, `owner_reconciliation_queue_screen.dart`.
  - **OTP Screen RTL & Arabic Localization (`otp_screen.dart`, `app_ar.arb`)**: Isolated user email in a dedicated LTR widget to prevent bidi text displacement; smoothed Arabic label `otpCodeLabel` to "كود التحقق المكون من 6 أرقام"; updated dev OTP label with clean parenthesis notation; added 4 regression tests in `test/otp_rtl_arabic_test.dart`.
  - **KYC Screen Scroll Freeze & Performance (`kyc_document_upload_screen.dart`)**: Eliminated redundant nested `RefreshIndicator` and `SingleChildScrollView` by passing `onRefresh: _refreshUserData` directly to `FormScreenTemplate`; added `cacheWidth: 144, cacheHeight: 144` to `Image.memory` and `maxWidth: 1920, maxHeight: 1920, imageQuality: 85` to `ImagePicker` calls; added regression tests `(f)` and `(g)` in `test/kyc_document_upload_screen_test.dart`.
- **Commit SHA**: ``697c489092a8a8d75983dc63105bcf6d943f6a68``
- **Verification**: Verified via `dart format .`, `flutter analyze` (0 issues), full `flutter test` (100% pass, 418/418 tests passed), and deliberate golden baseline updates in `test/golden_screens_test.dart`. ✅

## Remediation of Stitch Mockup Freight & Warehousing Content Leak

- **Implementation Detail**:
  - **Root Cause**: The Stitch-derived UI redesign (commits `6856458` through `c8de30a`) used Google Stitch mockups as an implementation reference without a domain content-accuracy review pass before merging, causing generic freight, warehousing, loading bay/dock, and supply chain placeholder copy to leak into production Flutter code.
  - **`customer_home_screen.dart`**: Replaced generic freight/warehousing placeholder copy across category tiles with real quick delivery and home services copy ("Fast on-demand delivery for orders, packages, and essentials.", "Local ride booking, moving transport, and courier transport.", "On-demand home cleaning, maintenance, and handyman services.", "Browse all available home services and delivery options."). Updated category icon from `Icons.warehouse_outlined` to `Icons.home_repair_service_outlined`.
  - **`employee_jobs_screen.dart`**: Replaced "Pickup Depot / Loading Bay" and "Dock / Gate Access Verified" placeholder text with "Pickup Location" and "Client Address Confirmed".
  - **`employee_history_screen.dart`**: Replaced "Pickup Depot" and "Dispatched & Logged" with "Pickup Location" and "Order Dispatched".
  - **`job_status_screen.dart`**: Corrected misleading code comment `// Cargo load & vehicle spec` above payment details to `// Payment method & fare details`.
  - **`service_screen.dart`**: Replaced "Configure and monitor active logistics services." with "Configure and monitor active business services.".
  - **`theme.dart`**: Corrected comment tag from `Stitch Kinetic Logistics` to `Stitch Unified Theme`.
  - **`update_required_screen.dart`**: Updated "Enhanced security protocols for shipment tracking." to "Enhanced security protocols for order and delivery tracking.".
  - **`app_en.arb` & `app_ar.arb`**: Updated `ownerConfigNameHint` from "e.g. Quick Cargo Express" / "مثلاً: النسر للشحن السريع" to "e.g. Quick Delivery Services" / "مثلاً: النسر للخدمات السريعة".
  - **`shared_widgets_test.dart`**: Updated `RouteTimeline` widget tests to use realistic Egyptian address examples instead of US logistics parkway/dock/pallets mock data.
- **Commit SHA**: ``7de3442a319640c606d2612edbdfc8fe81e118c6``
- **Verification**: Verified via `flutter analyze` (0 issues), `flutter test` (100% pass, 260/260 tests passed), and literal grep proving zero remaining freight/warehousing/dock placeholder content in `frontend/lib/`. ✅

## Corrected Unauthorized Reintroduction of KYB/KYE Reviewer Screens (Re-Reverting Commit ab9073a)

- **Implementation Detail**:
  - **Enforcement of ADR-0013 Scope Boundary**: Re-reverted commit `ab9073ab497d26a30b67c4bcf53ae045eec5cab0` which had reintroduced administrative KYC/KYB reviewer interfaces into the consumer mobile app.
  - **Deleted Screens & Dialogs**: Removed `frontend/lib/screens/kyb_kye_review_screen.dart` and `frontend/lib/widgets/document_viewer_dialog.dart`.
  - **Provider Cleanup**: Removed `fetchPendingSubmissions`, `fetchDocumentBytes`, and `reviewSubmission` from `frontend/lib/providers/auth_provider.dart`.
  - **Navigation Routes Removed**: Removed `KybKyeReviewScreen` role-gated root route and `reviewer_queue_button` AppBar actions from `frontend/lib/screens/home_screen.dart`.
  - **Tests Removed**: Deleted `frontend/test/kyb_kye_review_screen_test.dart` (13 tests), returning consumer app test suite to 254 passing tests.
  - **Cross-Reference**: Documented in [ADR-0013](../adr/0013-support-agent-console-as-separate-client-application.md) addenda.
- **Commit SHA**: ``54baeb8df27334dd8c5167d72b79900f693ad1b6``
- **Verification**: Verified via `dart format .`, `flutter analyze` (0 issues), and `flutter test` (100% pass, 254/254 tests passed). ✅

## Real-Time Communication, Map Tracking & Job Details (Consistency Audit Batch 5)

- **Implementation Detail**:
  - **`job_status_screen.dart`**: Migrated raw `TextField` with custom `InputDecoration` on counter-offer input to `ThemedTextField(key: const Key('counter_offer_input'), controller: _counterOfferController, prefixIcon: Icon(Icons.attach_money, size: AppIconSize.sm, color: AppColors.outline))` with inline `_proposalError` messaging.
  - **`rating_screen.dart`**: Replaced un-tokenized `AppTypography.bodyMd.copyWith(fontSize: 13, color: AppColors.onSurfaceVariant)` with canonical `AppTypography.bodySm.copyWith(color: AppColors.onSurfaceVariant)`.
  - **`owner_history_screen.dart`**: Standardized TabBar typography to `AppTypography.bodySm.copyWith(fontWeight: FontWeight.bold)` and `AppTypography.bodySm` across both tab shells, and standardized spacing from magic numbers to `AppSpacing.xxs`.
  - **`customer_job_map_screen.dart`**: Replaced magic padding number `horizontal: 6` with canonical token `AppSpacing.xs`, removed un-tokenized `fontSize: 10` overrides from marker labels, adjusted Marker bounds to `60.0` with `MainAxisSize.min` Column to prevent flex overflows, and verified strict `AppColors` token adoption.
  - **`owner_fleet_map_screen.dart`**: Replaced raw `Colors.white` with `AppColors.onPrimary`, replaced magic padding `horizontal: 6` with `AppSpacing.xs`, removed `fontSize: 10` override, and standardized Marker bounds to `60.0` with `MainAxisSize.min`.
  - **`employee_home_screen.dart`, `employee_jobs_screen.dart`, `home_screen.dart`**: Removed `fontSize: 10` overrides on unread notification badges so standard `AppTypography.labelMd` applies.
- **Commit SHA**: ``b65b8a1f0100c4c7bd1db3758f842a1993c524d7``
- **Verification**: Verified via `dart format .`, `flutter analyze` (0 issues), and `flutter test` (100% pass, 267/267 tests passed). ✅

## Attempted KYB/KYE Reviewer Screen Restoration (Subsequently Re-Reverted)

- **Implementation Detail**:
  - **Context**: Commit `ab9073ab497d26a30b67c4bcf53ae045eec5cab0` attempted to restore `KybKyeReviewScreen`, `DocumentViewerDialog`, `AuthProvider` reviewer methods, and `home_screen.dart` navigation routes under the mistaken impression that the original removal was an error.
  - **Re-Reversion**: Following explicit project owner reconfirmation of the ADR-0013 scope boundary, all restored reviewer screens, dialogs, routes, and provider methods were re-reverted and permanently removed from the consumer Flutter app binary.
- **Commit SHA**: ``ab9073ab497d26a30b67c4bcf53ae045eec5cab0``
- **Status**: Re-reverted.

## Owner Operations & Service Management (Consistency Audit Batch 4)

- **Implementation Detail**:
  - **`wallet_screen.dart`**: Replaced inline `_showPayoutRequestDialog` and `_showDepositDialog` implementations with standalone reusable `PayoutRequestDialog.show(context)` and `DepositFundsDialog.show(context)`, eliminating over 420 lines of inline boilerplate. Standardized transaction ledger job chip typography override from `fontSize: 10` to canonical `AppTypography.labelMd`.
  - **`owner_configuration_screen.dart`**: Standardized location picker map dialog header typography to `AppTypography.titleMd.copyWith(fontWeight: FontWeight.bold)`. Replaced raw `OutlinedButton.icon` location and photo picker buttons with canonical `SecondaryButton(key: Key(...), isOutlined: true, isFullWidth: false)`.
  - **`service_screen.dart`**: Replaced duplicate inline `_showCreateServiceDialog` implementations (~230 lines) in both the empty state and floating action button with `CreateServiceDialog.show(context, ownerId: user.id)`. Wired `ThemedSnackBar.showSuccess` and `ThemedSnackBar.showError`.
  - **`employee_screen.dart`**: Standardized registered worker roster items using `EntityAvatar(name: username, radius: 20)` and `StatusBadge`, and tokenized email and IP address typography to `AppTypography.labelLg` and `AppTypography.labelMd`. Applied `isDestructive: !_togSetActive` to `PrimaryButton` in worker freeze/unfreeze form. Replaced raw `AlertDialog` success popup with `ThemedSnackBar.showSuccess`.
  - **`owner_reconciliation_queue_screen.dart`**: Replaced raw error column and `ElevatedButton` with `ThemedErrorBanner(message: provider.error!, onRetry: () => provider.fetchQueue())`.
  - **`payout_request_dialog.dart`**: Extracted standalone 2-step payout request dialog widget supporting Step 1 (amount, method dropdown, account details) and Step 2 (warning confirmation banner, account preview) with `ThemedTextField`, `ThemedErrorBanner`, `ThemedSuccessBanner`, `PrimaryButton`, `SecondaryButton`, and responsive 360dp bounding.
  - **`deposit_funds_dialog.dart`**: Extracted standalone deposit dialog widget supporting amount input, validation (max 1M credits limit), error banner, Cancel, and Confirm `PrimaryButton` with responsive 360dp bounding.
  - **`create_service_dialog.dart`**: Extracted standalone create service dialog widget supporting service name, category dropdown, base price, price per KM, lat/lon bounds validation (-90..90, -180..180), Cancel, and Create `PrimaryButton` with responsive 360dp bounding.
- **Commit SHA**: ``8c864e4b3daabdffd58fe808ea7251efcd86c786``
- **Verification**: Verified via `dart format .`, `flutter analyze` (0 issues), `flutter test` (100% pass, 254/254 tests passed including new dedicated test suites `test/payout_request_dialog_test.dart`, `test/deposit_funds_dialog_test.dart`, and `test/create_service_dialog_test.dart`), and 360dp narrow viewport rendering tests. ✅

## Settings, Account & Notifications Center (Consistency Audit Batch 3)

- **Implementation Detail**:
  - **`settings_screen.dart`**: Removed bespoke `_segmentedButtonStyle` with hardcoded hex colors and font sizes; aligned `SegmentedButton` directly with canonical `SegmentedButtonThemeData` from `theme.dart`. Standardized section labels and button segment typography to `AppTypography.titleMd` and `AppTypography.labelLg`. Replaced raw `ElevatedButton.icon` with `PrimaryButton(key: Key('settings_logout_button'), text: l10n.settingsLogout, icon: Icons.logout, isDestructive: true)` providing built-in 600ms tap-debounce protection (`AppMotion.debounceGuard`) and destructive styling (`AppColors.error`).
  - **`my_account_screen.dart`**: Migrated raw "Change Email" `OutlinedButton.icon` to `SecondaryButton(key: Key('change_email_button'), isOutlined: true, isFullWidth: false)`. Migrated raw "+ Add Address" `ElevatedButton` to `PrimaryButton(key: Key('my_account_add_address_button'), isFullWidth: false)`. Extracted inline `EmailChangeDialog` into a standalone reusable widget file.
  - **`notifications_screen.dart`**: Replaced hand-rolled `AlertDialog` clear confirmation dialog with canonical `ConfirmActionDialog.show(context, isDestructive: true)`. Standardized delete icon sizes to `AppIconSize.sm` and added `AppMotion.debounceGuard` tap-debounce protection to notification card items.
  - **`email_change_dialog.dart`**: Extracted standalone reusable dialog widget with responsive 360dp bounds, `ThemedTextField`, `ThemedErrorBanner`, `ThemedSuccessBanner`, and `PrimaryButton`.
- **Commit SHA**: ``6b5be11f3107687d301e00c9fbe21671c97fc968``
- **Verification**: Verified via `dart format .`, `flutter analyze` (0 issues), `flutter test` (100% pass, 234/234 tests passed including new dedicated test suites `test/email_change_dialog_test.dart` and `test/notifications_screen_test.dart`), and `make docs-check`. ✅

## High-Traffic Customer & Auth Experience (Consistency Audit Batch 2)

- **Implementation Detail**:
  - **`customer_marketplace_screen.dart`**: Replaced raw `ElevatedButton` location picker with `SecondaryButton(isOutlined: true)`, standardized dialog title typography with `AppTypography.titleMd`, refactored `_BookingDialog` with `ThemedWarningBanner`, `PrimaryButton(isFullWidth: false)`, and `SecondaryButton(isFullWidth: false)` in responsive `Row`/`Wrap` layout preventing horizontal overflow on 360dp mobile viewports, and standardized category chip tokens (`AppTypography.labelLg`, `AppSpacing.base`, `AppSpacing.xxs`).
  - **`customer_home_screen.dart`**: Standardized unread notification badge typography to `AppTypography.labelMd`, "Browse All" header action to `AppTypography.labelLg` and `AppIconSize.sm`, category tile icons to `AppIconSize.lg`, and converted `_CustomerHomeDashboardTab` into a `StatefulWidget` with `AppMotion.debounceGuard` tap-debounce protection on quick category tiles.
  - **`customer_jobs_screen.dart`**: Migrated raw retry `ElevatedButton` to `PrimaryButton`, standardized typography to `AppTypography.bodySm`, and replaced hardcoded padding and icon dimensions with `AppSpacing.sm`, `AppIconSize.sm`, and `AppIconSize.xs`.
  - **`login_screen.dart`**: Standardized QD logo wordmark typography to `AppTypography.titleMd` and icon size to `AppIconSize.md`, and wrapped "Forgot Password?" and "Sign Up" navigation text buttons with `AppMotion.debounceGuard`.
  - **`signup_screen.dart`**: Wrapped "Already have an account? Sign In" navigation text button with `AppMotion.debounceGuard`.
  - **`otp_screen.dart`**: Replaced raw `TextButton` resend code trigger with `SecondaryButton(isOutlined: true, icon: Icons.refresh)` with debounced tap protection.
- **Commit SHA**: ``0742970a26df8d8de4331123fe4325d1532edffd``
- **Verification**: Verified via `dart format .`, `flutter analyze` (0 issues), `flutter test` (100% pass, 223/223 tests passed including new test suite `test/auth_screens_test.dart` and 360dp narrow viewport test in `test/customer_marketplace_screen_test.dart`). ✅

## Shared Widgets & Foundation Hardening (Consistency Audit Batch 1)

- **Implementation Detail**:
  - **`create_ticket_dialog.dart`**: Removed fixed `SizedBox(width: 100/130)` button wrappers, utilizing `SecondaryButton(isFullWidth: false)` and `PrimaryButton(isFullWidth: false)` to prevent RenderFlex horizontal overflows on narrow 360dp mobile viewports. Standardized reference ID metadata text to `AppTypography.bodySm` and replaced raw `ScaffoldMessenger` SnackBar with `ThemedSnackBar.showSuccess`.
  - **`entity_avatar.dart`**: Replaced raw `TextStyle` definitions with `GoogleFonts.poppins(color: fg, fontWeight: FontWeight.bold, fontSize: radius * 0.8)`. Wrapped `onTap` callback with 600ms tap-debounce protection (`AppMotion.debounceGuard`) to prevent double-submit and race conditions during async navigation.
  - **`rating_summary_card.dart`**: Replaced hardcoded star icon sizes with `AppIconSize.md`, vertical divider spacing arithmetic with `AppSpacing.baseSm`, sub-element spacing with `AppSpacing.xxs`, and score summary text to `AppTypography.bodySm`.
  - **`stat_card.dart`**: Standardized header icon size to `AppIconSize.md`, trend indicator icon size to `AppIconSize.xs`, and trend label gap to `AppSpacing.xs`.
  - **`status_badge.dart`**: Replaced spacing arithmetic and hardcoded icon dimensions with canonical tokens: `compact ? AppSpacing.xxs : AppSpacing.xs` vertical padding, `compact ? AppSpacing.xs : AppSpacing.sm` horizontal padding, and `compact ? AppIconSize.xs : AppIconSize.sm` icon size.
  - **`location_picker_map.dart`**: Replaced raw `ScaffoldMessenger` SnackBars with `ThemedSnackBar.showError` and standardized floating action button label to `AppTypography.labelLg.copyWith(color: AppColors.onPrimary)`.
- **Commit SHA**: ``4f4623c0a7f287942d7845ac81ff1cc0fa376022``
- **Verification**: Verified via `dart format .`, `flutter analyze` (0 issues), `flutter test` (100% pass, 216/216 tests passed including 35 unit/widget tests in `test/shared_widgets_test.dart`), and 360dp narrow viewport rendering test. ✅

## Owner Reconciliation Queue Refresh & Retry Wiring Fix

- **Implementation Detail**:
  - **Provider Refresh Connection (`frontend/lib/screens/owner_reconciliation_queue_screen.dart`)**: Resolved a functional defect identified during the UI consistency audit where `_onRefresh` was stubbed as an empty static function (`static Future<void> _onRefresh() async {}`), causing both pull-to-refresh and the empty-state "Refresh Queue" / "Retry" action to be silent no-ops.
  - **Dynamic State Scope (`frontend/lib/screens/owner_reconciliation_queue_screen.dart`)**: Converted `_onRefresh` into a non-static instance method on `_OwnerReconciliationQueueScreenState` that accesses `BuildContext` and invokes `Provider.of<ReconciliationProvider>(context, listen: false).fetchQueue()`, ensuring proper reloading and UI state re-rendering across empty, error, and populated states.
  - **Behavioral Regression Test Suite (`frontend/test/reconciliation_queue_test.dart`)**: Added tests `(f)`, `(g)`, `(h)`, and `(i)` verifying:
    - Empty-state "Refresh Queue" button triggers `fetchQueue()` and transitions UI to populated job list upon data arrival.
    - Pull-to-refresh on empty queue triggers `fetchQueue()`.
    - Pull-to-refresh on populated queue triggers `fetchQueue()`.
    - Error-state "Retry" button triggers `fetchQueue()` and transitions UI from error message to loaded state.
- **Commit SHA**: ``ade35b15e893175b263cb6c9a07489480d6a8046``
- **Verification**: Verified via `dart format .`, `flutter analyze` (0 issues), `flutter test` (196/196 pass), `make docs-check`, and pre-push hooks gate. ✅

## SegmentedButton Contrast Defect Resolution & Typography Refinement

- **Implementation Detail**:
  - **Color Contrast Resolution (`frontend/lib/core/theme.dart`, `frontend/lib/screens/settings_screen.dart`)**: Fixed real, screenshot-confirmed contrast and legibility defect in `SegmentedButton` (Theme Mode and Language selectors in `SettingsScreen`). Previously, unselected segments relied on Material 3 default color resolution, which rendered text and icons in low-contrast, washed-out pale gray. Added explicit `segmentedButtonTheme` to both `quickDeliveryTheme` (Light) and `quickDeliveryDarkTheme` (Dark) and explicit `_segmentedButtonStyle(context)` in `SettingsScreen` resolving unselected foreground to `AppColors.onSurface` (Light: `#1A1C1C` on `#EEEEEE` container, 13.1:1 contrast) and `0xFFF8FAFC` (Dark: on `#1E293B` container, 11.5:1 contrast), exceeding WCAG AA minimums (>= 4.5:1).
  - **Typography & Font Size Optimization**: Reduced segment label font size from default 14sp to compact 12sp (`AppTypography.labelLg` scale) and applied bold font weight (`FontWeight.bold` / `FontWeight.w700`), reinforcing legibility and tactile visual hierarchy without overflowing mobile viewports.
  - **Theme-Aware Icon & Background Alignment**: Updated `SettingsScreen` scaffold, app bar, and list tile leading/trailing icons to dynamic `Theme.of(context).colorScheme` values (`colorScheme.primary`, `colorScheme.outline`, `scaffoldBackgroundColor`), ensuring consistent high-contrast rendering across light and dark themes.
  - **Automated Contrast Ratio & Style Test Suite (`frontend/test/settings_screen_test.dart`)**: Added widget test `(f)` calculating mathematical relative luminance contrast ratios for both unselected and selected states in Light and Dark mode, asserting compliance with WCAG AA (>= 4.5:1), 12sp font size, and bold font weight.
- **Commit SHA**: ``c3fd65b3aa35cfc376394a8eb29d0900259d3799``
- **Verification**: Verified via `dart format .`, `flutter analyze` (0 issues), `flutter test` (197/197 pass), `make docs-check`, and pre-push hooks gate. ✅

## Standalone Container Build Dependency Resolution for API Gateway

- **Implementation Detail**: Added `go.mongodb.org/mongo-driver/v2` dependencies to `services/api-gateway/go.mod` (introduced by version-gating MongoDB client initialization in `internal/version/version.go`). In multi-module monorepos, `go.work` resolves sibling modules during local development, but container builds (`services/api-gateway/Dockerfile`) build in module isolation where all direct dependencies must be present in the module's `go.mod`.
- **Commit SHA**: ``36c776b1beda5c43158d6310d155469fbc94b610``
- **Verification**: Verified via `GOWORK=off go build ./cmd/main.go` across all 5 microservices, `make docs-check`, and pre-push hook validation. ✅

## Restoration of Independent Dual-Layer Rate Limiting for GetLedger (Correction to `45431d5`)

- **Implementation Detail**:
  - **Correction — Independent IP Rate Limiter (`services/user-service/internal/handlers/handlers.go`)**: Restored the pre-authentication IP-based rate limiter on `GetLedger` (`ledgerIPLimiter`, `user:ledger_ip`, 60 req/min) using a dedicated, decoupled `handlerutil.RateLimiter` field on `UserService`. This corrects the unauthorized removal of the IP check in commit `45431d5` while preserving true dual-layer protection.
  - **Dual-Layer Execution Model**: `GetLedger` evaluates `ledgerIPLimiter` (`get_ledger_ip:` + ip) BEFORE token resolution to guard against unauthenticated ledger scraping attempts. Validated requests are subsequently evaluated against `ledgerLimiter` (`ledger_tenant:` + tenantID) AFTER token resolution. Both limiters operate on completely independent Redis budgets (separate key namespaces and limiter instances), eliminating the single-bucket double-charge bug.
  - **Independent Test Suite (`services/user-service/internal/handlers/read_rate_limiters_test.go`)**: Added `TestGetLedger_IPRateLimitCheck` (verifying `ledgerIPLimiter` independently triggers HTTP 429 across different tenants) and `TestGetLedger_TenantRateLimitCheck` (verifying `ledgerLimiter` independently triggers HTTP 429 across different IPs), while re-confirming `TestReadRateLimiters_Independence`.
- **Commit SHA**: ``8c6d982c3aba99642ffc3d11cf5c9ec22f21d577``
- **Verification**: Verified via `go build ./...`, `go vet ./...`, `go test ./...` (100% pass across all 6 modules), `make docs-check`, and pre-push hooks gate. ✅

## Shared-Bucket Rate Limiter Refactoring & GetLedger Double-Charge Resolution

- **Implementation Detail**:
  - **Independent Rate Limiter Instances (`services/user-service/internal/handlers/handlers.go`)**: Replaced single shared `readLimiter` (`user:read`, 30 req/min) in `UserService` struct and `NewUserService` with 5 independent `RateLimiter` instances: `ownerJobsLimiter` (`user:owner_jobs`, 60 req/min), `customerJobsLimiter` (`user:customer_jobs`, 60 req/min), `ledgerLimiter` (`user:ledger`, 60 req/min), `ratingsLimiter` (`user:ratings`, 30 req/min), and `reconciliationLimiter` (`user:reconciliation`, 30 req/min). Navigating one screen (e.g. Wallet) no longer drains the rate budget of unrelated screens (e.g. Job History).
  - **Single Tenant-Scoped Check for `GetLedger` (`services/user-service/internal/handlers/handlers.go`)**: Removed redundant pre-authentication IP rate-limit check (`"get_ledger_ip:" + ip`) in `GetLedger`. Token resolution and role validation (`resolveTokenWithRole`) now execute first. Validated requests are evaluated against a single tenant-scoped check (`ledger_tenant:<tenantID>`), eliminating the double-charge bug that previously deducted 2 credits per request.
  - **Nil Receiver Store Safety (`services/user-service/internal/store/mongodb.go`)**: Added nil receiver checks (`if s == nil || s.ledger == nil`) to `store.MongoDB` read methods (`GetLedger`, `GetJobsByOwner`, `GetJobsByCustomer`, `GetRatingsForUser`) preventing nil pointer panics during isolated unit test execution.
  - **Cross-Service Audit & Dedicated Unit Test Suite**: Audited `chat-service`, `notification-service`, `auth-service`, and `api-gateway`, confirming no shared-bucket patterns exist in other services. Added `services/user-service/internal/handlers/read_rate_limiters_test.go` with `TestGetLedger_SingleRateLimitCheck` and `TestReadRateLimiters_Independence`.
- **Commit SHA**: ``d743f8109416b9104e73b18867201c004c112be5``
- **Verification**: Verified via `go build ./...`, `go vet ./...`, `go test ./...` (100% pass across all 6 modules), `make docs-check`, and pre-push hooks gate. ✅

## Remediation & Removal of Unnecessary Test Retry Loop in Chat Service Concurrency Test

- **Implementation Detail**:
  - **Removal of Unnecessary Test Retry Loop (`services/chat-service/internal/handlers/chat_test.go`)**: Audit of commit `1e49e77...` revealed that the 3-attempt retry loop with `10ms` sleep added around `CreateTicketAndAssign` in `TestComplaintRoutingConcurrency` was a misdiagnosis. The underlying test failure was caused by unauthenticated connection ordering in `connectTestMongoDB`, which was already resolved by commit `cc54b63...`. Removed the retry loop, restoring direct single-call execution. Verified 20/20 clean passes under `go test -v -race -count=20`.
  - **Revert of Inert `SetMaxPoolSize(100)` & CAS Audit Comment (`services/chat-service/internal/store/mongodb.go`)**: Reverted redundant `SetMaxPoolSize(100)` in `NewMongoDB` because 100 is already the mongo-driver v2 (`go.mongodb.org/mongo-driver/v2`) default, making `SetMaxPoolSize(100)` a complete no-op. Audited `CreateTicketAndAssign` and confirmed its single-document `FindOneAndUpdate` is a verified atomic Compare-And-Swap (CAS) operation that cleanly handles `mongo.ErrNoDocuments` without race conditions. Added explicit audit documentation comment above `FindOneAndUpdate`.
- **Commit SHA**: ``94fe6e43987396fb609c62185bb254db953a2a3f``
- **Verification**: Verified via `gofmt`, `go vet ./...`, and `go test -v -race -count=20 ./...` (20/20 pass). ✅

## Business Location Map Selection in Owner Configuration & Services Directory Distance Filter Fix (BUG 1 & BUG 2)

- **Implementation Detail**:
  - **Owner Configuration Location Selection (`frontend/lib/screens/owner_configuration_screen.dart`, `frontend/lib/providers/owner_provider.dart`)**: Fixed BUG 1 where `OwnerConfigurationScreen` hardcoded Cairo coordinates (`latitude: 30.0444, longitude: 31.2357`) for every service creation/configuration. Integrated `LocationPickerMap` (`frontend/lib/widgets/location_picker_map.dart`, per ADR-0014) into `OwnerConfigurationScreen` with an interactive map dialog. Added `latitude` and `longitude` optional parameters to `updateOwnerServiceConfig` in `OwnerProvider` to pass coordinates on `PUT /users/services`. Pre-populates the map picker with the service's stored coordinates if editing, while falling back to Cairo as map center for new services (requiring pin confirmation before form submission).
  - **Services Tab Unfiltered Directory Filter (`frontend/lib/screens/customer_marketplace_screen.dart`)**: Fixed BUG 2 where `_nearBy` was hardcoded to `final bool _nearBy = true`, forcing distance radius filtering and hiding businesses outside Cairo. Made `_nearBy` a mutable state variable defaulting to `false` (returning all directory services across all locations per ADR-0014 when reached via the Services tab), and added a visible `Nearby Only` toggle switch control allowing customers to optionally filter by distance.
  - **Localization & Unit Tests**: Added localization keys (`ownerConfigLocationLabel`, `ownerConfigLocationReq`, `customerMarketplaceFilterNearby`) to `app_en.arb` and `app_ar.arb`. Updated widget tests in `frontend/test/owner_configuration_screen_test.dart` and `frontend/test/customer_marketplace_screen_test.dart` verifying map picker selection, coordinate submission, `nearBy: false` default, and distance toggle behavior.
- **Commit SHA**: ``0cc9fc6ecdb40edb5f91384008a4879593de18b5``
- **Verification**: Verified via `dart format .`, `flutter analyze` (0 issues), `flutter test` (100% pass across 196 tests), `make docs-check`, and pre-push hooks gate. ✅

## Atomic Single-Use Email Change OTP Consumption (`GetAndConsumePendingEmailChange`)

- **Implementation Detail**:
  - **Single-Operation Atomic FindOneAndDelete (`services/auth-service/internal/store/mongodb.go`)**: Replaced non-atomic `FindOne` followed by separate `DeleteOne` in `GetAndConsumePendingEmailChange` with a single atomic `FindOneAndDelete` operation. The prior implementation (introduced in commit `9a94d94...`) claimed single-use atomic deletion but suffered from a TOCTOU race condition where concurrent requests could both execute `FindOne` and validate the same OTP before either `DeleteOne` completed.
  - **Single-Attempt OTP Security Pattern**: `FindOneAndDelete` atomically fetches and deletes the pending record in one round trip. Expiry and OTP verification are evaluated against the returned record; if the OTP is wrong or expired, the record remains consumed (single-attempt pattern), requiring the user to request a fresh OTP and preventing brute-force code guessing.
  - **Concurrency Regression Test (`services/auth-service/internal/handlers/email_change_test.go`)**: Added `TestEmailChange_ConcurrentConfirmRace` firing 2 concurrent goroutines submitting the same valid OTP simultaneously. Asserts exactly one request receives `200 OK` while the second receives a clean rejection, and verifies the user email in MongoDB is correctly updated to `new_email`. Tested with `go test -v -race -count=20` to verify zero data races and 100% test stability.
- **Commit SHA**: ``488723bda77c89b4a4387d8170cbab5c456b53f5``
- **Verification**: Verified via `go test -v -race -count=20 ./internal/handlers -run TestEmailChange_ConcurrentConfirmRace` (20/20 pass), full `auth-service` test suite (`go test ./...`, 100% pass), `make docs-check`, and `.githooks/pre-push` gate exit code 0. ✅

## Repository Dead-Code & Scratch Directory Cleanup Pass

- **Implementation Detail**:
  - **Removal of Untracked Scratch Directory (`scratch/`)**: Removed temporary python audit scripts (`audit_debt.py`, `audit_hierarchy.py`, `audit_motion.py`, `audit_states.py`, `audit_widgets.py`) and temporary text finding files (`design_debt_findings.txt`, `hierarchy_findings.txt`, `motion_findings.txt`, `states_findings.txt`) committed during earlier UI audit passes. Added `scratch/` to `.gitignore`.
  - **Polling Interval Magic Numbers Remediation (`frontend/lib/screens/job_status_screen.dart`)**: Replaced inline magic duration calls (`Duration(seconds: 5)`, `Duration(seconds: 1)`) with named class constants `_jobStatusPollingInterval` and `_countdownTimerInterval`.
  - **Chat Empty State Clarifying Documentation (`frontend/lib/screens/chat_screen.dart`)**: Documented why `ThemedEmptyState` intentionally omits an action button in empty chat views (since the persistent text input bar and send button are rendered directly below).
  - **Codebase Dead-Code Sweep**: Ran `go vet ./...` across all 6 Go modules (`services/api-gateway`, `services/auth-service`, `services/chat-service`, `services/notification-service`, `services/user-service`, `shared/infra`) and `flutter analyze` across frontend, confirming 0 dead code or unused import warnings.
- **Commit SHA**: ``0c046f526420a0c8d1b94cdca01ed5a7b829f08d``
- **Verification**: Verified via `make ci` (full Go backend & Flutter frontend suite passing 100%), `make docs-check`, and `.githooks/pre-push` gate exit code 0. ✅

## ADR-0017 Migration Script Database Name Target Remediation (Finding #8 Alignment)

- **Implementation Detail**: Remediated critical migration script bug in `docs/DEPLOYMENT.md` §11.1 where the ADR-0017 `platform_config` migration script targeted the obsolete shared database name `saas_platform` instead of `user_db` (`${USER_MONGO_DATABASE:-user_db}`). Following Finding #8's database-per-service separation, `user-service` connects to `user_db`. Running the old script would have left production charging the old 15% platform fee. Updated `docs/DEPLOYMENT.md` §11.1 and `mongodump` backup commands, as well as `README.md` manual database ops procedures (`users` -> `auth_db`, `subscriptions` -> `user_db`). Executed the corrected migration against live `user_db.platform_config` setting `platform_fee_percentage: 0.0`.
- **Commit SHA**: ``d97ef3a3ef5051be2b4adb85cc67004b35237ee4``
- **Verification**: Verified via `mongosh` against `user_db.platform_config` returning `{ _id: "global", platform_fee_percentage: 0 }`. Passed `go test ./shared/infra/changelog_validation_test.go`. ✅

## Removal of Dead DeductCODFee Store Method (ADR-0017 Cleanup)

- **Implementation Detail**: Removed `DeductCODFee` store method from `services/user-service/internal/store/mongodb.go` and corresponding test step in `mongodb_test.go`. The function was dead code left over from pre-ADR-0017 fee-deduction logic and contradicted the zero-commission COD model implemented in commit ``aaaacc531ffe24a9aa6da3c99231844ef4fa8803`` (where `CompleteCODJob` in `handlers.go` performs pure status-only logging with 0% platform fee and zero wallet mutation). Updated architecture maps (`DESIGN.md`, `docs/APPLICATION_MAP.md`, `docs/BUSINESS_LOGIC_AUDIT.md`, `docs/adr/0017-zero-commission-subscription-only-revenue-model.md`).
- **Commit SHA**: ``431d42a8c0c426fe66037257d42878a84f74c73f``
- **Verification**: Verified via `gofmt`, `go build`, `go vet`, `go test ./services/user-service/...` (100% pass), and repo-wide grep confirming zero remaining references. ✅

## COD Job Cancel/Complete Race Condition & AgreedPrice Escrow Refund Math (Audit Findings 1 & 2)

- **Implementation Detail**:
  - **Finding 1 Fix (`services/user-service/internal/store/mongodb.go`)**: Added atomic CAS status precondition `status: {$in: [JobStatusActive, JobStatusPending, JobStatusAwaitingPriceResponse, JobStatusEscrowReconciliationRequired, JobStatusCancelled]}` to `CancelJob`, eliminating the race condition between concurrent `CompleteJob` and `CancelJob` requests. Returned HTTP 409 Conflict when a non-cancellable state transition occurs.
  - **Finding 2 Fix (`services/user-service/internal/handlers/handlers.go`)**: Updated `CancelJob` refund calculation to inspect `job.AgreedPrice` before falling back to `job.LockedEscrowAmount`, eliminating stranded locked escrow on negotiated transport cancellations.
  - **Test Suite (`services/user-service/internal/handlers/business_logic_audit_fixes_test.go`)**: Built integration tests `TestFinding1_CODCancelCompleteRaceCondition` and `TestFinding2_CancelJob_NegotiatedTransport_AgreedPriceRefund`.
- **Commit SHA**: ``85a5c0478729593363a1beb309b9d6e14cb5145d``
- **Verification**: Verified via `gofmt`, `go build`, `go vet`, and `go test -v ./...`. ✅

## Settings KYC Role Gating, Redundant Refresh Button Cleanup, and Owner Arabic Localization

- **Implementation Detail**:
  1. **Settings KYC Role Gating (Bug 1)**: Updated `frontend/lib/screens/settings_screen.dart` to gate identity verification (KYC/KYB) display with `showKycRow = user != null && (user.role == 'owner' || user.role == 'employee') && user.kycStatus != 'approved'`. Updated `frontend/test/settings_screen_test.dart` to verify customer role (`user`) hides the KYC row even when unverified, while owner and employee roles display the row when unverified and hide it when approved.
  2. **Redundant Refresh Button Cleanup (Bug 2)**: Removed redundant refresh `IconButton` widgets from AppBar `actions` across 5 screens (`employee_jobs_screen.dart`, `home_screen.dart`, `customer_jobs_screen.dart`, `kyb_kye_review_screen.dart`, `owner_reconciliation_queue_screen.dart`) while retaining `RefreshIndicator` pull-to-refresh gestures. Added widget tests covering `RefreshIndicator` pull gestures in `employee_jobs_screen_audit_test.dart` and `owner_home_screen_test.dart`.
  3. **Owner Arabic Localization Pass (Bug 3)**: Extracted and localized ~90 hardcoded strings across `home_screen.dart`, `owner_history_screen.dart`, `employee_jobs_screen.dart`, and `settings_screen.dart`. Added keys to `app_en.arb` and natural Egyptian colloquial Arabic translations (`ar_EG`) in `app_ar.arb`. Ran `flutter gen-l10n`.
- **Commit SHA**: ``13a554168c2c358079ce5b806352d931f84e61b2``
- **Verification**: Verified via `flutter analyze` (0 issues found), `flutter test` (167/167 pass 100%), live backend health check (`https://api.logiclinkeg.tech/health` -> `{"status":"ok"}`), and `.githooks/pre-push` gate passing cleanly. ✅

## /users/services/update HTTP Method Restriction & PATCH /auth/user Docgen Registration

- **Implementation Detail**: Restricted `/users/services/update` route in `services/user-service/internal/handlers/handlers.go` to HTTP `POST`, `PUT`, and `PATCH` methods (returning 405 Method Not Allowed for GET/DELETE/etc). Extended AST route parser in `shared/infra/docgen/generator.go` to handle `http.MethodPatch` selector expressions and added `PUT/PATCH /users/services/update` and `PATCH /auth/user` entries to `KnownEndpoints`. Regenerated `docs/APPLICATION_MAP.md` via `make docs` and confirmed `PATCH /auth/user` and `/users/services/update` appear in generated application map without TODOs.
- **Commit SHA**: ``d43b5ecf997c1758fda7940debdd2c2dff846954``
- **Verification**: Verified via `gofmt -w .`, `go build ./...`, `go vet ./...`, `go test ./...`, and `make docs-check`. ✅

## LocationPickerMap Dialog & Dropdown Sizing Mobile Overflow Fix

- **Implementation Detail**: Fixed fixed-size container overflow (`width: 500, height: 550`) in `_openLocationPickerDialog` inside `customer_marketplace_screen.dart`. Replaced fixed dimensions with dynamic `MediaQuery` viewport calculations (`dialogWidth = screenSize.width > 600 ? 500.0 : screenSize.width * 0.92`, `dialogHeight = screenSize.height > 700 ? 550.0 : screenSize.height * 0.85`) with `insetPadding: const EdgeInsets.all(AppSpacing.md)`. Wrapped header title `Text` in `Expanded` to prevent horizontal header overflow on small viewports. Added `isExpanded: true` to Category and Sort By `DropdownButtonFormField` widgets to prevent dropdown item text overflow. Added explicit 360x800 mobile viewport regression tests in `customer_marketplace_screen_test.dart` and 330x480 narrow container tests in `location_picker_map_test.dart`.
- **Commit SHA**: ``e82cbf79a6db429bc1bfcf9c2a3bd116925f7f5a``
- **Verification**: Verified via `flutter analyze` (0 issues found), `flutter test` (119/119 full test suite pass cleanly including 360x800 mobile viewport regression tests), and `make docs-check`. ✅

## ProposePrice Concurrency Race Test Assertion Flakiness Fix

- **Implementation Detail**: Resolved flaky test assertion in `TestProposePrice_ConcurrencyRace_OverwrittenProposalPrevention` (`services/user-service/internal/handlers/negotiation_concurrency_test.go`). Production data integrity and atomic CAS write in `store.UpdateJobPriceProposal` (`{_id, status, proposed_price: nil}`) were verified as 100% correct (preventing any double-proposals, `successCount == 1` always held). However, the test assertion previously rejected HTTP 400 `proposal_already_submitted` rejections occurring when the losing concurrent goroutine executed an early non-atomic snapshot read before hitting the CAS path. Updated the test assertion to accept either valid rejection outcome (400 `proposal_already_submitted` or 409 `job_state_changed`), and added an explanatory comment above the early non-atomic read in `services/user-service/internal/handlers/handlers.go` clarifying that atomic CAS enforcement remains the authoritative protection mechanism. No production handler logic or business behavior was changed.
- **Commit SHA**: ``ecec165c399b7c70f0c04991c0c5c402a1fdfffc``
- **Verification**: Verified via `go test ./services/user-service/...` passing 100% cleanly and `go test ./services/user-service/internal/handlers/... -run TestProposePrice_ConcurrencyRace_OverwrittenProposalPrevention -count=20 -race` passing 20 consecutive iterations with 0 failures. ✅

## Forgot Password Consolidation Dead Code Cleanup

- **Implementation Detail**: Removed unused `ResetPasswordScreen` (`frontend/lib/screens/reset_password_screen.dart`) left behind after consolidating the forgot password flow into a single-step screen in commit `f2495a3...`. Updated `docs/frontend/STATUS.md` and `docs/frontend/ARCHITECTURE.md` to keep documentation and docgen verification tests in sync.
- **Commit SHA**: ``bbd869d891205089877a5f1e0a46a2e6814360ca``
- **Verification**: Verified via `grep` confirming 0 remaining references, `flutter analyze` passing with 0 issues, and `flutter test` passing 106/106 tests cleanly. ✅

## Deferred User Account Creation Until OTP Verification & IsConfirmed Removal Fix

- **Implementation Detail**: Fixed permanent login block for confirmed accounts and restructured owner/user registration flow. User accounts for `RoleOwner` and `RoleUser` are now stored in a dedicated `pending_signups` MongoDB collection (encrypted with AES-256-GCM and 5-minute expiry) during `Signup`. Accounts are persisted to the `users` collection only when `VerifyOTP` succeeds, making DB existence inherently mean "confirmed" and eliminating the redundant `IsConfirmed` field across models, store methods, handlers, and unit tests. Employee signups remain immediate and auto-confirmed. Fixed abandoned signups by overwriting existing pending records for the same email during subsequent signup attempts.
- **Commit SHA**: ``c9e27c4a322ed7725af7454f692f6b51184a2d91``
- **Verification**: Verified via `go test ./...` across all Go microservices passing cleanly, including 4 new unit test cases covering abandoned signup overwrites, confirmed user login after JWT expiry, 5-minute pending signup expiration, and wrong OTP failures without user creation. ✅

## UpdateJobLocation `requireTier` Error Branch Missing Return Fix

- **Implementation Detail**: Resolved a critical control-flow defect in `user-service` (`UpdateJobLocation` in `services/user-service/internal/handlers/handlers.go`). When `requireTier` returned a non-`ErrUpgradeRequired` internal error, the handler invoked `clearInFlight()` and `writeJSON(w, http.StatusInternalServerError, ...)` but lacked a `return` statement. This missing return allowed execution to fall through to speed checks and database persistence, attempting to process the update and write a second HTTP 200 response header. This single root cause explained two symptoms: (1) security control-flow bypass where 500 error responses continued execution, and (2) concurrent race test failure (`UpdateJobLocation_Throttle_Concurrent_Race_Handling` getting `[200 200]`) due to `clearInFlight()` releasing the in-flight lock prematurely on fallthrough. Added missing `return` statement immediately following `writeJSON(500)`. Explicitly noted that prior local analysis framing this as an "in-memory path" issue investigated the correct symptom but the wrong layer; the fix belongs in shared control flow. Added regression test `UpdateJobLocation RequireTier InternalError Regression Guard` in `handlers_test.go`.
- **Commit SHA**: ``89d1f0423315851a25479564996b0620a7ce34f6``
- **Verification**: Verified via `go test ./services/user-service/internal/handlers/... -run TestUserServiceHandlers/UpdateJobLocation_Throttle -race -count=20` passing 20 consecutive iterations, `TestUserServiceHandlers/UpdateJobLocation_RequireTier_InternalError_Regression_Guard` passing, and `make ci`. ✅

## WalletDeposit Upper Limit

- **Implementation Detail**: Enforced a maximum limit of 1,000,000 on WalletDeposit amounts in user-service.
- **Commit SHA**: ``a1e965f76f3b2e436b1f76d3c13d0d390e6529f1``
- **Verification**: Verified via user-service unit tests. ✅

## Graceful Employee Deactivation

- **Implementation Detail**: Gated new job assignment in TrackJob behind employee IsActive lookup. Allowed deactivated employees to complete existing in-progress jobs.
- **Commit SHA**: ``ebe5f62e41459ede18a1a9a4644d9e99cb5574cd``
- **Verification**: Verified via auth-service and user-service integration tests. ✅

## Per-Job Location Throttling

- **Implementation Detail**: Throttled consecutive location updates under 3s per Job ID with in-flight reservations and rollback.
- **Commit SHA**: ``8ba1b34dd5fbb068f43bd94ce29692620ce8877e``
- **Verification**: Verified via unit, race, and integration tests. ✅

## CORS headers on SSE stream errors

- **Implementation Detail**: Moved Access-Control-Allow-Origin header injection to the top of SSE Stream handler so that connection error responses are readable by browser JS.
- **Commit SHA**: ``bb80f2bcc6dde695861c6547db6152662b7e1e0a``
- **Verification**: Verified via compilation and test execution. ✅

## Removed dead SSE Done channel

- **Implementation Detail**: Deleted the unused Done channel field from SSEClient and its initialization as client connection disconnects are already handled gracefully by the context and Send channel closure.
- **Commit SHA**: ``0d9caf82127392992ac60677ad1f0ca60760d7c6``
- **Verification**: Verified via compilation and test execution. ✅

## Random Notification IDs

- **Implementation Detail**: Switched notification ID generation from UnixNano timestamp to crypto/rand-based 16-byte random hex string to eliminate collision risks.
- **Commit SHA**: ``8cab6c2fe22909455ebed3f351706a0d0d8f6967``
- **Verification**: Verified via compilation and test execution. ✅

## Token Refresh Panic on Expired Token

- **Implementation Detail**: Updated `ValidateToken` in `jwtutil` to return the parsed claims even when `ErrExpiredToken` is encountered. This prevents nil-pointer panics in `/auth/refresh` when accessing `claims.ExpiresAt` on expired tokens.
- **Commit SHA**: ``5ac1d9e3173d94f91bb2c8d6217795a1c7775e62``
- **Verification**: Verified via auth-service unit tests (`TestTokenRefresh`) and jwtutil unit tests (`TestValidateToken_Expired`). ✅

## Signup Rollback on OTP Set Failure

- **Implementation Detail**: Updated `Signup` in `auth-service` to delete/rollback the newly created user record in MongoDB if generating/saving the OTP code via `SetOTP` fails. This prevents leaving an orphaned user record in a stuck `is_confirmed = false` state.
- **Commit SHA**: ``5a17284748a87a5b24467d4397183e7b8b5768f7``
- **Verification**: Verified via auth-service unit tests (`TestSignupRollbackOnOTPFailure`). ✅

## KYB/KYE Signed URL Error Propagation

- **Implementation Detail**: Captured and propagated S3/local storage `GetSignedURL` errors in `GetPendingKYBKYESubmissions` (`/auth/kyb-kye/pending`). Server-side failures are now logged with details and surfaced in the client response under `document_errors` per submission rather than silently rendering an empty URL.
- **Commit SHA**: ``f95367ee3f2cc95be594c795037c874d219269b9``
- **Verification**: Verified via auth-service integration tests (`TestGetPendingKYBKYESubmissions_StorageError`). ✅


## Unconfirmed User OTP Verification Deadlock & Resend Path

- **Implementation Detail**: Added a new `POST /auth/resend-otp` endpoint to `auth-service` allowing unconfirmed users to request a fresh OTP. This breaks the deadlock where an unconfirmed account could not log in, sign up again, or trigger a new code. The endpoint validates parameters, enforces IP and email rate limiting via the existing rate limiter, prevents identity/state leakage by returning a generic success message if the account doesn't exist or is already confirmed, and updates the OTP and expiration in MongoDB. Updated the Flutter frontend's `OtpScreen` to include a "Resend Code" button that invokes this endpoint, dynamically handles the response, and displays the new dev OTP code in development environments.
- **Commit SHA**: ``119f4f1d2b38527ecb13280574334506b3456a83``
- **Verification**: Verified via auth-service unit tests (`TestOTPResendFlow`). ✅

## Resilience Client Connection Leak Fix

- **Implementation Detail**: Corrected a resource leak in `ResilienceClient.Do` and `ResilienceRoundTripper.RoundTrip` where intermediate responses returned by the circuit breaker execution on HTTP 5xx failures were not closed during retries or prior to returning the error, leading to connection/file descriptor leaks. Added explicit body closure on error states.
- **Commit SHA**: ``eb0ddb54b537358b46f00b82b9540d069b531705``
- **Verification**: Verified via `shared/infra/resilience/resilience_test.go` (`TestResilienceClient_ConnectionLeak`). ✅

## Documentation Sync and Code Formatting Drift Correction

- **Implementation Detail**: Corrected formatting drift in the notification-service tests, synchronized the APPLICATION_MAP.md Git commit version, and established a pre-commit verification gate in CLAUDE.md to require gofmt, go build, and go test checks before code changes are committed and pushed.
- **Commit SHA**: ``4e57ef7c5127730198f67800f80b260ab877a2fd``
- **Verification**: Verified by executing formatting checks (`gofmt -l .`) and running the documentation AST/SHA validators (`TestDocgenFreshness` and `TestChangelogCommitSHAs`). ✅

## API Gateway Container go.sum Drift

- **Implementation Detail**: Ran `go mod tidy` in the `api-gateway`, `chat-service`, and `notification-service` modules to resolve build-blocking dependency drift. The addition of CloudWatch logging dependencies in `shared/infra/handlerutil/security_logs.go` caused `docker compose build` to fail for `api-gateway` with a missing module entry in `go.sum`. Added missing indirect dependencies to `api-gateway/go.mod` and cleanups to `chat-service/go.mod` and `notification-service/go.mod`.
- **Commit SHA**: ``8d62ee0e54b60a0aff65059039fa9557950b52b8``
- **Verification**: Verified by executing a clean `docker compose down`, `docker compose build --no-cache`, and `docker compose up -d` locally, confirming the gateway successfully builds, resolves dependencies, listens on HTTPS port 8080, and responds to health checks. ✅

## UpdateJobLocation Throttle Rollback Test Flakiness

- **Implementation Detail**: Eliminated a timing race in `TestUserServiceHandlers/UpdateJobLocation_Throttle_Error_Rollback` where a polling goroutine canceled the request context to simulate a database write failure. On slower CI machines, the write could complete before the cancel signal, causing the request to succeed (returning 200 instead of 500) and setting a new throttle timestamp, which then caused the retry call to fail with 429. Added an unexported test hook `updateJobLocationBeforeWriteHook` on `UserService` to allow the test to deterministically synchronize and cancel the context *after* the in-flight state is established but *before* the MongoDB write is executed.
- **Commit SHA**: ``b6cae1753e1146c5b1900cafbce9935f3b18389f``
- **Verification**: Verified via `services/user-service` handlers tests (`TestUserServiceHandlers/UpdateJobLocation_Throttle_Error_Rollback`) running in a tight loop of 50 runs with zero failures. ✅

## Notification-Service Handlers Test Sleep Auditing

- **Implementation Detail**: Audited and replaced 5 flaky, fixed `time.Sleep` calls in `services/notification-service/internal/handlers/handlers_test.go` with deterministic polling loops using generous timeouts (2s). Introduced a thread-safe `safeRecorder` helper struct to prevent data races on `httptest.ResponseRecorder`'s unsynchronized `bytes.Buffer` when polling for writes concurrently. Staggered client disconnect stress testing is now synchronized to wait for active hub registration before scheduling disconnect timers, ensuring robust execution under load.
- **Commit SHA**: ``f6aedfa84b70cba80ba9f88370dc376b24c55dea``
- **Verification**: Verified via `services/notification-service` handlers tests running in a loop of 50 runs under the Go race detector with zero failures. ✅

## Chat-Service Hub Test Sleep Auditing

- **Implementation Detail**: Audited and replaced flaky `time.Sleep` calls in `services/chat-service` tests. Replaced the fixed `time.Sleep(50 * time.Millisecond)` in `internal/chat/hub_test.go` with a deterministic, thread-safe polling loop on `hub.ClientCount()` and `hub.ChannelCount()` to synchronize after concurrent client unregistrations. The remaining `time.Sleep` calls in `hub_test.go` (spacing simulated active overlapping traffic) and `chat_test.go` (spacing database write timestamps) were verified as safe timing configurations with no active I/O races, and were left unmodified.
- **Commit SHA**: ``51c50e96efba171d6c0b115db0601972ee508389``
- **Verification**: Verified via `services/chat-service` unit and stress tests running in a loop of 50 runs under the Go race detector with zero failures. ✅

## Resend From-Email Configuration Validation

- **Implementation Detail**: Enforced fail-fast startup validation in `auth-service`'s `config.Load()` requiring `RESEND_FROM_EMAIL` to be specified whenever `RESEND_API_KEY` is set. Removed silent fallback to Resend's shared test domain (`onboarding@resend.dev`), preventing production deployments from accidentally dispatching emails from the sandbox address.
- **Commit SHA**: ``7cd13c04e407ae527d8a641193d0cb37fc2db777``
- **Verification**: Verified via `services/auth-service/internal/config` unit tests (`TestLoad_ResendConfig`) covering error on missing sender email, success on full config, and un-gated fallback when Resend is disabled. ✅

## Rate Limiting for RateJob and GetRatings Handlers (Item #3)

- **Implementation Detail**: Resolved deep-tester Item #3 (severity 5/10, priority 6/10). Added IP-based rate limiting via `u.limiter.CheckAndRecord` to `RateJob` (`POST /users/jobs/rate`) and `GetRatings` (`GET /users/ratings`), matching the security controls on `TrackJob` and `WalletDeposit` to prevent request flooding and rating enumeration attacks.
- **Commit SHA**: ``12fde32e15a4f150ac9f10f6f9223ff2163f5d5c``
- **Verification**: Verified via `go test ./services/user-service/internal/handlers -run TestRateJobAndGetRatings_RateLimiting -v` (asserting 429 Too Many Requests response after exceeding rate limit). ✅

## Expected Role Enforcement via resolveTokenWithRole (Item #4)

- **Implementation Detail**: Resolved deep-tester Item #4 (severity 4/10, priority 6/10). Replaced raw `resolveToken` calls with `resolveTokenWithRole` across handlers, enforcing expected roles (`owner`, `employee`, `user`/`customer`) during JWT claim resolution and rejecting tokens early on role mismatch.
- **Commit SHA**: ``a81a75323978195cf3d22c40dbc2c9400adc89a7``
- **Verification**: Verified via `go test ./services/user-service/internal/handlers -run TestResolveTokenWithRole -v` (asserting role matching, multi-role acceptance, and role mismatch rejection). ✅

## Rating Summary Access Model for Authenticated Requesters (Item #5)

- **Implementation Detail**: Resolved deep-tester Item #5 (severity 4/10, priority 5/10). Updated `GetRatings` (`GET /users/ratings`) to authenticate the caller via JWT token while allowing target `user_id` query parameter to specify any candidate employee/user ID. This enables business flows such as owners evaluating candidate employee rating summaries before hiring without requiring possession of the candidate's JWT token.
- **Commit SHA**: ``0213d4674fbd411923b1511262417edecceda47d``
- **Verification**: Verified via `go test ./services/user-service/internal/handlers -run TestUserServiceHandlers/GetRatings -v` (asserting authenticated owner query for target employee rating summary returns 200 OK). ✅

## Dual-Layer Rate Limiting for GetLedger Handler (Item #6)

- **Implementation Detail**: Resolved deep-tester Item #6 (severity 3/10, priority 4/10). Added IP-based and tenant-based rate limiting via `u.limiter.CheckAndRecord` to `GetLedger` (`GET /users/ledger`), matching the financial rate limiting protections on `WalletDeposit` to prevent ledger scraping and resource exhaustion attacks.
- **Commit SHA**: ``2398fcd44ee834b78f073d424c9cb08e7ad5094a``
- **Verification**: Verified via `go test ./services/user-service/internal/handlers -run TestGetLedger_RateLimiting -v` (asserting 429 Too Many Requests response after 5 requests from same IP). ✅

## Test Payment Bypass Gating & Production Safeguard (Item #7)

- **Implementation Detail**: Resolved deep-tester Item #7 (severity 3/10, priority 4/10). Hardened payment bypass controls in `TrackJob` and `WalletDeposit` to require the explicit environment variable `ALLOW_TEST_PAYMENT_BYPASS=true` in addition to non-production environment checks (`APP_ENV=test` or `local`). Added startup validation in `config.Load()` that immediately fails service startup if `ALLOW_TEST_PAYMENT_BYPASS=true` is set when `APP_ENV=production`.
- **Commit SHA**: ``0a8cfb789c6eb95b40087557884d179ff58863a7``
- **Verification**: Verified via `go test ./services/user-service/internal/config -run TestLoad_AllowTestPaymentBypass -v` (asserting production startup error) and `go test ./services/user-service/internal/handlers -run TestTestPaymentBypass_Gating -v` (asserting 400 Bad Request when flag is unset). ✅

## RateJob Comment Sanitization & Length Bound (Item #8)

- **Implementation Detail**: Resolved deep-tester Item #8 (severity 3/10, priority 3/10). Added 1000-character maximum length validation on incoming comments in `RateJob` (`POST /users/jobs/rate`) and sanitized comments using `html.EscapeString` server-side to neutralize HTML/XSS injection payloads. Confirmed frontend rendering in `frontend/lib` uses standard Flutter `Text` widgets to display comments strictly as plain text.
- **Commit SHA**: ``48546bdb5f768af3d75aadb73c5adb7fdf414595``
- **Verification**: Verified via `go test ./services/user-service/internal/handlers -run TestRateJob_CommentSanitizationAndLengthLimit -v` (asserting 400 Bad Request response when comment exceeds 1000 characters). ✅

## E2E Integration Test Redis Port Resolution & Nil Safety Guards

- **Implementation Detail**: Fixed hardcoded Redis port (`localhost:6380`) in `adr0006_e2e_integration_test.go` and `adr0007_e2e_integration_test.go` to dynamically parse `REDIS_URI` / `REDIS_ADDR` with fallback to default port `6379`, matching `ci.yml` runner configuration (`redis://localhost:6379`). Added Redis `Ping` connectivity checks to skip E2E integration tests gracefully when Redis is unreachable, and added explicit HTTP status code assertions and nil pointer safety guards across all test subtests to prevent test runner crashes. Updated documentation guidelines requiring explicit disclosure of local vs CI environment verification scope.
- **Commit SHA**: ``cd824bfc90427e18d5ccab9ddde5c441fdec93c7``
- **Verification**: Verified via local Go test execution (`go test ./services/user-service/internal/handlers -run TestADR0006_E2E_NegotiableTransportPricing -v` and `TestADR0007_E2E_DeliveryGPSReconciliation -v`). Pending GitHub Actions CI runner verification. ✅

## Negotiable Transport Pricing Escrow Locking & Reconciliation Fallback in RespondPrice

- **Implementation Detail**: Resolved non-COD negotiable transport job escrow locking gap in `RespondPrice` (`POST /users/jobs/respond-price`). When a price proposal is accepted (`decision == "accept"`), `LockEscrow` locks the agreed price in the owner wallet before transitioning status to `active`. On `UpdateJobLockedEscrow` persistence failure, `performRollbackEscrow` executes with single retry; if rollback fails, the job transitions to `models.JobStatusEscrowReconciliationRequired` with `ReconciliationNote` set, preventing silent unrecorded escrow state and routing the job to `GET /users/jobs/reconciliation-queue`.
- **Commit SHA**: ``e8eb530ebcd0529369596d87f807052b55ff7d8a``
- **Verification**: Verified via `go test ./services/user-service/internal/handlers -run TestRespondPrice_EscrowLockingAndReconciliationFallback -v` (6/6 passing including COD skip, insufficient funds 400, rollback failure reconciliation queue routing, and full accept-then-complete end-to-end chain) and `make docs-check`. ✅

## AI_CONTEXT.md Orphaned Commit SHA Citation Correction

- **Implementation Detail**: Corrected an orphaned commit SHA citation in `AI_CONTEXT.md` under "Verified Android Emulator End-to-End Backend Connectivity". The citation previously referenced an orphaned reflog object (short ref `05b5ca7...`, no longer reachable from branch history) resulting from a local `git commit --amend`, which was caught by CI SHA validation. Updated the entry to cite the real commit (`807f98bbca30bf072824b11892a60af02ff310ba`) that introduced the verification entry.
- **Commit SHA**: ``930c346070c5f866ce0638ab0d091e9abae95e38``
- **Verification**: Verified via local SHA verification loop (`grep -oE '[0-9a-f]{40}' AI_CONTEXT.md docs/changelog/*.md | while read -r line; do sha=$(echo "$line" | cut -d: -f2); if ! git cat-file -e "$sha^{commit}" 2>/dev/null; then echo "BLOCKED: fabricated/non-existent SHA $sha"; fi; done` printed 0 output). ✅

## Android Gradle compileSdk Pinning for AAR Metadata Alignment

- **Implementation Detail**: Resolved Android APK compilation failure caused by AAR metadata requirement mismatch. The transitive dependency `flutter_plugin_android_lifecycle` (v2.0.35, pulled in via `file_picker: ^8.0.0`) requires compiling against Android SDK 36 (`compileSdkVersion 36`), whereas default `flutter.compileSdkVersion` resolved to a lower version. Updated `frontend/android/app/build.gradle.kts` to explicitly pin `compileSdk = 36`. Exact error signature resolved: `checkDebugAarMetadata... Dependency 'flutter_plugin_android_lifecycle' requires 'compileSdkVersion' 36 or higher`. Updated troubleshooting matrix in `frontend/CONNECTING_TO_BACKEND.md`.
- **Commit SHA**: ``c1f00d3d026207acb4f78741afaae121c07afa88``
- **Verification**: Verified via `flutter analyze` (0 issues), `flutter test` (35/35 test suites passing), and local SHA verification check. ✅

## Job Completion Payment Method Distinction (COD vs Non-COD cash_collected Gate)

- **Implementation Detail**: Resolved a financial-logic bug in `completeJob()` (`frontend/lib/providers/employee_jobs_provider.dart` and `frontend/lib/screens/employee_jobs_screen.dart`). Previously introduced in commit `8f20aa6...`, `completeJob()` hardcoded `cash_collected: true` for all job completion requests sent to `POST /users/jobs/complete`. For COD (cash-on-delivery) jobs, the backend handler (`handlers.go:CompleteJob`) checks `cash_collected: true` as an explicit confirmation gate to trigger immediate platform-fee deduction from the tenant owner's wallet. Hardcoding this to `true` automatically triggered fee deduction on COD jobs without verifying cash was physically collected by the employee. Updated `completeJob(String jobId, {bool cashCollected = false})` signature to pass `cashCollected` dynamically based on `job.paymentMethod`. Updated `EmployeeJobsScreen` confirmation dialog copy to differentiate COD jobs (`"Confirm Cash Collection & Complete"` with explicit physical cash collection prompt) vs non-COD jobs (`"Complete Job"`). Updated widget tests in `frontend/test/employee_jobs_screen_test.dart` to verify COD vs non-COD dialog copy and payload parameter distinction. Audit of previous test gap: earlier tests used a single COD job fixture and mocked `completeJob` without inspecting the `cash_collected` payload boolean.
- **Commit SHA**: ``73dc64ca3d34bf45333df400cc1fff336e1cf166``
- **Verification**: Verified via `flutter analyze` (0 issues) and `flutter test` (51/51 test cases passing across all 5 widget test cases covering COD vs non-COD flows). ✅

## Separate WebSocket & Read-Endpoint Rate Limiters from Write-Action Limits

- **Implementation Detail**: Separated overly-restrictive blanket 5-req/min rate limiters into dedicated read and connection limiters to prevent chat lockouts during normal client lifecycle reconnections and smooth out high-frequency data browsing. In `chat-service` (`services/chat-service/internal/handlers/chat.go`), introduced `wsLimiter` (`chat:ws`, 30 req/min) for `GET /chat/ws`, while keeping `HandleCreateTicket` on `limiter` (`chat`, 5 req/min). In `user-service` (`services/user-service/internal/handlers/handlers.go`), introduced `readLimiter` (`user:read`, 30 req/min) for read-heavy endpoints (`GetOwnerJobs`, `GetCustomerJobs`, `GetLedger` at both call sites, `GetRatings`, `GetReconciliationQueue`), while preserving 5 req/min write limits on `WalletDeposit`, `RateJob`, `CancelJob`, `ProposePrice`, `RespondPrice`, `TrackJob`, and `ResolveReconciliation`.
- **Commit SHA**: ``131a8a8133b8a4b7f58ada9a92cb0ed0cc0e6e96``
- **Verification**: Verified via unit test suites in `chat-service` (`TestHandleWebSocket_RateLimiting`) and `user-service` (`TestGetJobsByOwner`, `TestGetJobsByCustomer`, `TestRateJob_RateLimiting`, `TestGetLedger_RateLimiting`, `TestGetReconciliationQueue`), `gofmt`, `go build`, and `go vet`. ✅






## Resilience Wrapper Cancelled Streamed Proxied Responses (SSE Dead Through Gateway)

- **Implementation Detail**: Fixed a Critical availability defect in `shared/infra/resilience/resilience.go` affecting both `ResilienceClient.Do` and `ResilienceRoundTripper.RoundTrip`. The per-attempt timeout context was created with `context.WithTimeout` and released via `defer cancel()` INSIDE the circuit-breaker closure; because the closure returns the `*http.Response` immediately after headers arrive, `cancel()` fired before `httputil.ReverseProxy` (or any caller) read the body, truncating every streamed/large proxied response — production SSE notification streams through the API gateway died right after the first buffered chunk. The fix bounds only time-to-response-headers using a stoppable `time.AfterFunc` timer and transfers cancellation ownership to a new `cancelReadCloser` body wrapper that fires `cancel` exactly once on `Body.Close()`, keeping bodies readable for their full caller-governed lifetime while still releasing context resources on error paths. Added regression tests in `shared/infra/resilience/resilience_test.go` (`TestResilienceRoundTripper_StreamingResponseSurvivesBodyRead`, `TestResilienceClient_StreamingResponseBodyReadable`) and the previously missing integration test wiring `ResilienceRoundTripper` into the real reverse proxy in `services/api-gateway/internal/proxy/proxy_test.go` (`TestProxyStreamingResponseWithResilientTransport`) — prior proxy tests injected `http.DefaultTransport`, bypassing the wrapper entirely, which is why the defect shipped.
- **Commit SHA**: ``aac250b30a4b31e27879625403c0e49adebfd098``
- **Verification**: Bug reproduced on unfixed code with literal failures `context canceled` (both resilience regression tests) and `unexpected EOF` (gateway integration test); post-fix all three tests PASS, plus `go build ./...`, `go vet ./...`, and full `go test ./... -count=1` pass in both `shared/infra` and `services/api-gateway`. ✅

## GetJob Job-ID Resolution & Customer Map Hydration (user_token Alias Collision)

- **Implementation Detail**: `GET /users/jobs/get` resolved the job ID from the `user_token` query parameter FIRST, falling back to `id`. The Flutter map-tracking provider (`MapTrackingProvider.hydrateCustomerJob`) sent both parameters (`?id=<jobID>&user_token=<JWT>`), so the backend looked up the JWT string as a job ID and customer map hydration always failed with 404 — initial courier position on the customer tracking map never loaded. The handler now resolves the job ID solely from `id` (party authorization still requires `requester_id`/`requester_token`, unchanged). `MapTrackingProvider.hydrateCustomerJob` updated to send `{id, requester_id}`, matching the contract already used successfully by `MarketplaceProvider.fetchJobStatus` polling.
- **Commit SHA**: ``ee50f26df5ec65935c7a6d4d2117cd30e3742d6d``
- **Verification**: New regression test `TestGetJob_UserTokenParamDoesNotShadowJobID` — pre-fix literal failure: "expected 200 when id and user_token are both supplied, got 404 {"error":"job not found"}"; post-fix asserts 200 for `?id=&requester_id=` and that appending a legacy `user_token` can no longer shadow ID resolution. Frontend: `flutter analyze` → "No issues found!", `flutter test test/map_tracking_test.dart` → "All tests passed!" (6/6). Full user-service module suite passes. ✅

## CreateTicketDialog Ticket ID Display & Snackbar Render Order

- **Implementation Detail**: Two defects in the ticket-creation success path (`frontend/lib/widgets/create_ticket_dialog.dart`). (1) The dialog read `res['id']` from the create response, but chat-service serializes `ComplaintTicket.ID` with JSON tag `ticket_id` — every success toast displayed "Ticket ID: " with an empty value. (2) The dialog called `Navigator.of(context).pop(res)` BEFORE invoking `ThemedSnackBar.showSuccess(context, …)`; popping first deactivated the dialog's context, so `ScaffoldMessenger.of(context)` resolved against an unmounted element and the success snackbar never rendered at all — affecting real users, not just tests. The snackbar now displays the backend `ticket_id` and is shown before pop.
- **Commit SHA**: ``2239300c8bb44082b1e19ef74676a8378e9692b8``
- **Verification**: New widget test "Success snackbar displays the real backend ticket_id" — pre-fix literal failure: "Found 0 widgets with text containing Ticket ID: ticket-999"; post-fix passes. Full `test/create_ticket_test.dart`: 6/6 pass. `flutter analyze`: "No issues found!". ✅

## Cancellation Reason Missing from Customer Job History DTO

- **Implementation Detail**: `CustomerJobResponse` (`services/user-service/internal/models/models.go`) — the redacted DTO served by `GET /users/jobs/mine` — omitted `cancellation_reason`, so the Flutter "My Orders" screen's cancellation callout (`customer_jobs_screen.dart` reads `job.cancellation_reason`) could never render why an order was cancelled. Added the field (`json:"cancellation_reason,omitempty"`) and mapped it in `NewCustomerJobResponse`. The customer is a party to their own job, so no disclosure concern arises.
- **Commit SHA**: ``7518259e33fa6eedef8f1966df6f4f05a61e87aa``
- **Verification**: New unit test `TestNewCustomerJobResponse_IncludesCancellationReason` — pre-fix literal failure: "expected cancellation_reason in marshaled DTO, got: {\"id\":\"job-cxl-1\",...\"status\":\"cancelled\"...}" (field absent); post-fix asserts the reason round-trips through JSON. Full user-service module suite passes (config/handlers/models/store all `ok`). ✅

## WebSocket Origin Policy Decoupling (Non-Browser Clients + Configurable Client Origin)

- **Implementation Detail**: Two coupled realtime-availability defects. (1) `chat-service`'s `CheckOrigin` enforced strict `Origin == allowedOrigin`, rejecting handshakes with no Origin header — exactly what non-browser clients (dart:io `WebSocket` on Android/iOS, CLI tools) send — so mobile connections depended on forging a browser-only header. The decision is now `isOriginAllowed`: empty Origin admitted (CSRF is a browser threat model), present Origin matched exactly. (2) The Flutter client hardcoded `headers: {'Origin': 'http://localhost:3000'}` in both `ChatProvider` and `MapTrackingProvider`; changing the server's `ALLOWED_ORIGIN` in production would have broken every WebSocket handshake with no client-side remedy short of source edits. Replaced with the `chatWsOrigin` constant (`String.fromEnvironment('CHAT_WS_ORIGIN', defaultValue: 'http://localhost:3000')`) in `frontend/lib/core/constants.dart`, pairable per build via `--dart-define`. End-to-end production origin pairing remains NOT device-verified and is documented as such in AI_CONTEXT.md.
- **Commit SHA**: ``e49425cb0b0d2343b14d319577085c52462e66d4``
- **Verification**: New table test `TestIsOriginAllowed` passes (empty → admit; exact match → admit; scheme-mismatch/suffix-spoof (`localhost:3000.evil.com`)/foreign origins → reject). Full chat-service suite passes. Frontend: `flutter analyze` → "No issues found!", full `flutter test` → "+289: All tests passed!". ✅

## RTL Directional Alignment & Accessibility Semantics Hardening (P7)

- **Implementation Detail**:
  - Fixed two trailing-edge `Alignment.centerRight` alignments (home_screen job-card cancel action, wallet_screen platform-fee note) to `AlignmentDirectional.centerEnd` so they mirror correctly under RTL (ar_EG). Full directional audit: zero `EdgeInsets.only(left:/right:)` in screens/, all fromLTRB paddings symmetric.
  - Added accessibility tooltips to all 11 previously-unlabeled icon-only `IconButton`s via 6 new localized arb keys (`tooltipClose`, `tooltipOpenChat`, `tooltipRemoveAddress`, `tooltipZoomIn`, `tooltipZoomOut`, `tooltipRecenter`; English + Egyptian Arabic). Post-fix audit: 0 icon-only buttons without semantics.
  - Aligned two widget-test harnesses (customer_marketplace, owner_configuration) with the production MaterialApp by adding localization delegates; tooltips use the null-safe `context.l10n` fallback convention.
- **Commit SHA**: ``f54f867119470cba0060985255b671d658899796``
- **Verification**: Verified via `flutter analyze` (No issues found!), full suite `flutter test` (304/304 All tests passed), and re-run of the icon-only button audit script (0 remaining). ✅

## Complete Frontend l10n Sweep — All Hardcoded UI Strings Routed Through ARB (Audit A2)

**Date**: 2026-08-22
**Category**: Bug Fix / Localization
**Related Commit SHA**: ``679660737018f3d5959062cfedb6aeae3be69ec8``

- **Re-runnable Audit Script (`scripts/frontend_l10n_audit.py`)**: Multiline-aware full-text scanner auditing string literals at `Text(`/`Text.rich(`/`uppercaseLabel(`/provider-error/named-property call sites across all 87 dart files under `frontend/lib` (excluding l10n infra and theme.dart). Skips test keys, routes, asset paths, snake_case enums, lowercase technical tokens, and literals already interpolating `l10n.*`. Pre-fix: **241 literals audited, 202 flagged** (168 real fixes + 34 accepted exceptions).
- **Scanner Blind Spots Found & Fixed Manually**: 29 validator `return "..."` literals (employee_screen ×10, signup ×3, create_service_dialog ×8, deposit_funds_dialog ×2, forgot_password ×1, otp_screen ×1, email_change_dialog ×2 + required-label), 4 StatCard `value:` unit strings ("X Credits" — property not in scanner list), 5 ternary-branch copy strings (courier-assigned variants, employee freeze/unfreeze labels), and 2 KYC subtitle ternaries.
- **ARB Keys Added**: 185 keys injected into `app_en.arb` + Egyptian colloquial `app_ar.arb` via idempotent injector script `scripts/add_a2_l10n_keys.py`; `flutter gen-l10n` regenerated. Placeholders use the existing `@key` metadata convention. English output is byte-identical to prior literals (zero visual/copy change).
- **Call Sites Replaced**: All flagged sites routed through `context.l10n`/local `l10n` across 24 screen files, 8 widget files, and 1 provider file, with `const` dropped where localization made expressions non-const.
- **Dead Provider Error Strings Removed**: Two hardcoded GPS error strings in `EmployeeLocationProvider` were never rendered by any UI path (the permission-denied/service-disabled states render their own localized panel); removed rather than localized. Verified no test asserted them.
- **Accepted Exceptions (33, documented not fixed)**: brand names ('Quick Delivery' in MaterialApp.title; 'QD' login logotype), 4 `#QD-<id>` tracking-ID badges (brand format, no translatable word), and 27 strings in the kDebugMode-gated debug-only component library screen (never shipped to production users).
- **Golden Date-Dependency Root Cause & Fix**: The notifications golden fixtures used timestamps pinned to 2026-08-21 while `_getSectionTitle` grouped against the real system clock — guaranteeing failure every day after generation date (first reproduced on clean HEAD at commit ``d0e487e...``, pre-existing). Added injectable `clock` parameter to `NotificationsScreen`, pinned it in the harness, and regenerated baselines using the FULL-file command (single-test filtered regeneration produces baselines inconsistent with full-suite global state — capture-ordering caveat now documented in STATUS.md).
- **Verification**: `flutter analyze` → No issues found!; `dart format --set-exit-if-changed lib/` → exit 0; `scripts/frontend_composition_gate.sh` → pass; full suite `flutter test` → **305/305 All tests passed**; post-fix audit re-run → **33 flagged = exactly the documented exceptions**; golden verification run repeated 3× → 7/7 each. ✅
## Collision-Proof Ledger & Record ID Generation (tx-%d Nanosecond Collisions)

- **Implementation Detail**: All persisted record IDs in `user-service` built from `time.Now().UnixNano()` (`fmt.Sprintf("tx-%d", …)` and the `payout-%d` / `rate-%d` / `sub-%d` variants) collide whenever two concurrent operations read the wall clock in the same nanosecond. Because `TransactionLedger.ID` maps to `_id`, the losing insert aborts with a duplicate-key error — and `Deposit`, `LockEscrow`, and `RejectPayoutRequest` only log that failure, silently dropping the immutable audit entry for a real money movement (balance mutated, no ledger trace). Replaced all 12 UnixNano-based `_id` generation sites with a collision-proof scheme: `newRecordID(prefix, suffix)` in `services/user-service/internal/store/mongodb.go` producing `<prefix>-<8 crypto/rand bytes hex><suffix>` (e.g. `tx-a1b2c3d4e5f60718-release`), matching the existing `handlers.generateID` entropy pattern. Covered sites: ledger entries in `Deposit`, `LockEscrow`, `ReleaseEscrowWithSplit` (-release/-payout pair), `CreatePayoutRequest` (+ its `-payout-req` entry), `RefundEscrow` (-refund), `RollbackEscrow` (-rollback), `RejectPayoutRequest`; payout request IDs; rating IDs (`rate-` + `generateID()`); subscription IDs (`sub-` + `generateID()`).
- **Commit SHA**: ``a2e20e55c9771a31ae29deee29bce5dfe72d07b2``
- **Verification**: New two-layer regression test `TestLedger_ConcurrentDepositNoIDCollision`. Pre-fix literal failure (Layer 1 exercised the verbatim production expression under 20000 concurrent generations): `PRODUCTION ID EXPRESSION COLLIDES UNDER CONCURRENCY: 84 duplicate tx IDs out of 20000 generations (each duplicate would abort its ledger insert on _id)` with colliding samples `tx-1787373670033391766`, `tx-1787373670033666447`, `tx-1787373670033797848` logged; repeated runs produced 79–101 duplicates every time. Layer 2 (end-to-end) seeded 400 concurrent `Deposit` calls against live MongoDB and asserts one persisted deposit ledger entry per deposit — this layer passed even pre-fix on this host (Linux nanosecond clock resolution spreads DB-bound goroutines' clock reads; documented honestly rather than claimed as a pre-fix failure). Post-fix: full test passes 5/5 consecutive runs (`go test ./internal/store -run TestLedger_ConcurrentDepositNoIDCollision -count=5` → `ok ... 2.413s`, EXIT_CODE=0). Full user-service suite passes: config/handlers/models/store all `ok` via `go test ./... -count=1` (EXIT_CODE=0). ✅

## RefundEscrow Fallback-Path Compensating Reverts (Partial-Failure Inconsistency)

- **Implementation Detail**: `MongoDB.RefundEscrow` (`services/user-service/internal/store/mongodb.go`) executes three sequential steps — job CAS (deduct `locked_escrow_amount`, set status `cancelled`), wallet CAS (`escrow_balance -= amount`, `withdrawable_balance += amount`), ledger insert. Inside the non-transactional fallback path (standalone mongod without replica-set transactions, or session-start failure), each step commits immediately; if a later step failed, nothing undid earlier ones — a wallet-step failure left the job cancelled with its lock deducted and funds stranded, and a ledger-step failure left funds moved to withdrawable with zero audit trail and the job mutated. Added compensating reverts mirroring the established `ReleaseEscrowWithSplit` pattern: prior job status is captured before mutation, `revertJob()` fires on wallet-step failure, and `revertWalletAndJob()` fires on ledger-step failure — all gated to fallback mode where transaction abort cannot clean up.
- **Commit SHA**: ``78d4d144a59ecaa7f0745f638bcf9ecaf3f1461a``
- **Verification**: New regression test `TestRefundEscrow_FallbackLedgerFailureRevertsFunds` deterministically forces the final step to fail by rebinding the unexported ledger collection handle to an invalid namespace (steps a+b complete normally). Pre-fix literal failure, identical across 3+ runs: `FUNDS NOT COMPENSATED AFTER LEDGER FAILURE: escrow=0.00 withdrawable=100.00, want escrow=60.00 withdrawable=40.00 (money moved with no audit trail and no revert)` + `JOB MUTATION NOT COMPENSATED: status="cancelled" locked=0.00, want active/60.00`. Post-fix: 5/5 consecutive passes (`go test ./internal/store -run TestRefundEscrow_FallbackLedgerFailureRevertsFunds -count=5` → `ok ... 2.103s`). A wallet-step-failure variant was attempted but proved vacuous (the sabotaged handle is shared with the entry read, aborting before any mutation) and was removed rather than kept green for the wrong reason — documented in the test file header. Full user-service suite: config/handlers/models/store all `ok`. ✅

## COD Actual-Cash Capture & Phantom Fee Display Removal

- **Implementation Detail**: Two financial-display/capture defects in `CompleteJob` (`services/user-service/internal/handlers/jobs_handlers.go`). (1) COD completions never recorded how much cash was actually collected — the employee collects real money at the door, but the system only logged a recomputed estimate from CURRENT service pricing; on-site shortfalls/discounts were silently unrecoverable and the response echoed the estimate as fact. Added `actual_cash_amount` to `CompleteJobRequest` and `models.Job` (+`OwnerJobResponse`), persisted cent-rounded inside `CompleteCODJob`'s atomic status flip, and echoed as `total_amount`. (2) Non-COD completion responses derived a percentage fee/net split from mutable `platform_config` (defaulting to 15%) while `ReleaseEscrowWithSplit` credits 100% per ADR-0017 — under any legacy/non-zero config the displayed `net_to_tenant` contradicted the real credit by exactly the phantom fee. Response now reflects actual movement: `platform_fee: 0`, `net_to_tenant == released amount`. Also added `store.UpsertPlatformConfig` (ops parity with `UpsertSubscription`).
- **Commit SHA**: ``0f031bf2a21a72515a367d86b589b4be54bf8d76``
- **Verification**: New regression tests `TestCompleteJob_CODCapturesActualCashCollected` and `TestCompleteJob_NonCODResponseMatchesRealCredit`. Pre-fix literal failures: `PHANTOM COLLECTION AMOUNT: response total_amount = 100, want 85.50 (the actually-collected cash)` + `CASH COLLECTION DATA GAP: persisted job JSON {...} lacks actual_cash_amount=85.5 (real cash collected was never captured)`; and with a simulated legacy 15% config: `PHANTOM FEE DISPLAY: wallet was credited 100.00 but response net_to_tenant = 85.00 (displayed split contradicts real fund movement)` + `PHANTOM FEE DISPLAY: response platform_fee = 15.00, want 0`. Post-fix: both pass 3/3 consecutive runs; full user-service suite passes (`go test ./... -count=1`: config/handlers/models/store all `ok`). ✅

## Money-Precision Cent Boundaries (float64 Ingestion Rounding)

- **Implementation Detail**: Client-supplied monetary values flowed into the financial pipeline as raw float64 with sub-cent residue intact: transport fare proposals (`TrackJob`), standalone proposals (`ProposePrice`), accepted prices driving escrow locks (`RespondPrice`), wallet deposits, and payout deductions. Examples reproduced pre-fix: deposit `10.99999999` produced `total_balance = 10.9999999900`; payout `20.0055555` was logged by `%.2f` formatting as `amount=20.01` while storing and deducting the unrounded value (withdrawable drifted to `479.9944445000`). Added a single sanctioned helper `roundMoney()` (half-away-from-zero at cents) in `services/user-service/internal/handlers/handlers.go`, applied at all five ingestion boundaries: TrackJob proposal, ProposePrice (re-validated after rounding), RespondPrice active/agreed price, WalletDeposit (post-validation, zero-after-round rejected), RequestPayout (same).
- **Coverage vs Deferred (float64 money audit)**: Covered — all client-money ingestion boundaries above; server-computed amounts were already cent-rounded (`math.Round(...*100)/100`) in TrackJob pricing, CompleteJob ADR-0007 settlement, COD actual-cash capture, and exact-locked-escrow release/refund. **Deferred**: full integer-minor-units migration of `Wallet`/`TransactionLedger`/`PayoutRequest`/`Service` money fields — requires coordinated MongoDB document migration, API contract changes for every consumer, and frontend currency formatting changes; explicitly out of scope for this pass and tracked as the follow-up architectural task.
- **Commit SHA**: ``09ad08bcbff6a74ad3b7a34c6ee8f72f29b822ce``
- **Verification**: Five new regression tests in `money_precision_regression_test.go`. Pre-fix literal failures: `UNROUNDED PROPOSAL PERSISTED: proposed_price = 40.123456789, want 40.12`; `proposed_price = 51.9876543210, want 51.99`; `UNROUNDED AGREED PRICE: agreed_price = ...want 44.44`; `SUB-CENT DEPOSIT RESIDUE: total_balance = 10.9999999900, want 11.00`; `SUB-CENT PAYOUT RESIDUE: payout amount = 20.0055555000, want 20.01` + `SUB-CENT PAYOUT DEDUCTION DRIFT: withdrawable = 479.9944445000, want 479.99`. Post-fix: all five pass 3/3 consecutive runs; full user-service suite passes. ✅

## Semver Prerelease Parsing in Client Version Gate

- **Implementation Detail**: `ParseSemVer` (`services/api-gateway/internal/version/semver.go`) stripped `+build` metadata but not `-prerelease` suffixes, so `"1.2.3-beta"` yielded patch component `"3-beta"` and `strconv.Atoi` failed — the `VersionGate` middleware rejected every prerelease client build. The prerelease segment is now stripped after build-metadata stripping; numeric major.minor.patch drives the minimum-version comparison (prerelease ordering is not required by the gate).
- **Commit SHA**: ``218748d7100e7fce5d8b39b4fdeaad81810ad173``
- **Verification**: New table cases (`1.2.3-beta`, `1.2.3-beta.1+build5`, `v2.0.0-rc.2`). Pre-fix literal failures: `invalid semver integers in "1.2.3-beta"` (+ both other variants). Post-fix: full api-gateway suite passes (iputil/middleware/proxy/version all `ok`). ✅

## Rejected-Payout Fund Stranding on Restore Failure (QA Audit Q2)

- **Implementation Detail**: Independent QA audit finding. `MongoDB.RejectPayoutRequest` (`services/user-service/internal/store/mongodb.go`) consumed its `requested -> rejected` CAS **before** the wallet restore, which was a separate unguarded write. When the restore failed — wallet document missing (`MatchedCount == 0`) or a transient error — the function returned with the payout already `rejected`: retry was refused by the consumed CAS slot ("not found or not in requested state"), no compensating path existed anywhere, and no `payout_refund` ledger entry was ever written — the owner's deducted funds were permanently stranded with zero audit trace. The wallet restore is now wrapped in a compensating revert mirroring the established RefundEscrow/ReleaseEscrowWithSplit pattern: any restore failure reverts the status flip through a guarded CAS back to `requested` (rejection_reason unset) so the rejection stays retryable; if the compensation itself fails it logs `[USER-STORE] CRITICAL` with the payout ID. Double-reject CAS protection and the happy path are unchanged.
- **Commit SHA**: ``03d88c370cc665720208a106438bf6b8ff072d11``
- **Verification**: New regression test `TestRejectPayoutRequest_FailedRejectStaysRetryable` (wallet document removed mid-flow). Pre-fix literal failure: `STRANDED REJECTION: payout consumed by failed reject (status="rejected"); must revert to "requested" so the rejection can be retried` with first reject error `wallet for tenant qa-stuck-reject not found while restoring rejected payout` and retry refused via `not found or not in requested state`. Post-fix: test passes 5/5 consecutive runs including full recovery arc (retry after wallet recreation restores withdrawable to exactly the refund amount, one `payout_refund` ledger entry, terminal status `rejected`, triple-reject still CAS-refused). Full user-service suite green (config/handlers/models/store all `ok`; handlers 219s against isolated QA containers). Disclosure: one uncaptured store-package transient occurred during the first post-fix full-suite run (output beyond the FAIL line not retained); four subsequent store runs plus a complete suite run were all green — attributed to slow mounted-FS variance, noted per repo honesty rules rather than silently retried. ✅

## Payout Request Idempotency Keys (QA Audit Q1)

- **Implementation Detail**: Independent QA audit finding. `POST /users/wallet/payout/request` had no idempotency handling — a client network retry of the same logical request created duplicate payout requests and deducted funds twice (pre-fix literal repro: `first attempt status=201, retry status=201; payout requests created=2, withdrawable=100.00 (started 500.00)`). With an `Idempotency-Key` header (or body field) present, the request is now reserved atomically via Redis SETNX namespaced per verified owner (`idempotency:payout:<tenant>:<key>`, 24h TTL, pending marker), mirroring TrackJob's established pattern (`services/user-service/internal/handlers/handlers.go`). Retries replay the stored payout as a **drop-in HTTP 200 with the identical top-level shape as the 201 create** plus an `X-Idempotent-Replay: true` header; concurrent in-flight duplicates receive `409 duplicate_request_in_progress`; failure paths release the reservation so legitimate retries work. Requests without a key keep unchanged per-request semantics; Redis unavailability degrades to non-idempotent operation (logged), matching TrackJob's availability behaviour.
- **Commit SHA**: ``4e30aad8079c6f81f4c3d7abbdbe4c9485e41725``
- **Verification**: New regression test `TestRequestPayout_IdempotencyKeyReplaysAndDeduplicates`. Pre-fix literal failures: `RETRY NOT REPLAYED: same Idempotency-Key returned 201, want 200`; `RETRY DOUBLE-CREATED: retry returned payout "payout-16bb…", want original "payout-5a9e…" (funds deducted twice)`; `DOUBLE DEDUCTION: withdrawable = 100.00 after keyed retry, want 300.00`. Post-fix: passes 3/3 consecutive runs asserting replay parity (same payout ID, replay header set on retry and absent on create), single deduction (300.00 after keyed pair), independent creation under a distinct key, legacy no-key behavior (4 total requests, exactly 420.00 deducted). Full user-service suite green against isolated QA containers. ✅

## CancelJob Trap Arms Removed — Narrow Reason Stamping (QA Audit Q5)

- **Implementation Detail**: Independent QA audit finding (latent HIGH / current MEDIUM). `MongoDB.CancelJob`'s `$in` filter included `escrow_reconciliation_required` and `cancelled` while the write touched only status/reason — never locked escrow. Safety depended entirely on the handler's undocumented RefundEscrow-first ordering: any direct/internal caller cancelling a reconciliation-flagged funded job would strand the lock permanently (resolution gated on recon state; every other guarded path excludes cancelled). Reproduced live pre-fix: `TRAP ARM CONFIRMED: direct store cancel of a reconciliation-flagged FUNDED job succeeded — job status="cancelled", locked_escrow_amount=60.00 still recorded, wallet escrow_balance=60.00 still held, and no refund path remains`. Split into two operations: `CancelJob` is now the non-money transition only (`$in`: active/pending/awaiting_price_response), and new `SetCancellationReason` stamps the reason through a CAS filtered strictly on `status=cancelled`. Handler wiring: COD jobs cancel directly through the narrowed op (no escrow involved); non-COD jobs stamp via `SetCancellationReason` after their existing RefundEscrow call. Reconciliation-flagged jobs are now correctly reachable only via their dedicated resolution path, and a rejected direct cancel leaves the job fully recoverable (verified: post-rejection RefundEscrow restores balances to 100.00/0.00).
- **Commit SHA**: ``be46de20e3fc6c873be45c6d7e7a3c912c57d8c6``
- **Verification**: New store-level regression tests in `cancel_job_guard_regression_test.go`. Pre-fix literal failure quoted above. Post-fix: `TestCancelJob_ReconFundedJobNotSilentlyCancellable` and `TestSetCancellationReason_OnlyStampsCancelledJobs` pass 3/3 consecutive runs each (rejection + state preservation + recovery arc; reason stamping refuses non-cancelled jobs). Full user-service suite green on the fix branch (`go test ./... -count=1`: config/handlers/models/store all `ok`, including all pre-existing COD/non-COD/reconcile cancel flows through the split path). ✅

## Double-Submit Protection for Network-Triggering Controls (QA Audit A4)

- **Implementation Detail**: Systematic audit of every `onPressed:`/`onTap:` across all 28 production screens and 30 widgets (~170 tap sites), each traced to its provider call and classified: NONE / DEBOUNCE-600MS / ISLOADING-DISABLE / LOCAL-BUSY-FLAG. The six headline money flows were already triple-guarded (booking dialog confirm, deposit, payout two-step, subscription change, employee complete-job, KYC per-slot upload — local flag set synchronously before the first await plus wired `isLoading`). Four real gaps closed:
  - **Priority 1 — reconciliation resolve (escrow release/refund)**: after `ConfirmActionDialog` closed, `await provider.resolveJob(...)` ran with no busy state on `owner_reconciliation_queue_screen.dart`; a second Release/Refund confirm during the pending POST fired a duplicate money-moving request (the exact window a slow backend leaves open). New `_resolvingJobId` flag scopes strictly to the post-confirm await — buttons hard-disable with spinners, entry refuses re-entry. A pre-dialog variant was tried first and REVERTED after the existing suite demonstrated it shows misleading in-flight spinners while the user is merely deciding.
  - **Template fix — PrimaryButton/SecondaryButton in-flight lock**: when the handler returns a Future, the button ignores taps until completion. The pre-existing 600ms timestamp debounce cannot cover calls that outlive it (the classic second tap when "nothing happened"). Zero call-site changes; sync handlers keep pure timestamp behavior. This alone also closes settings-screen logout (previously debounce-only).
  - **chat_screen send**: raw InkWell with zero guard and controller cleared only post-await — double-tap delivered duplicate messages; `_isSending` flag now guards both InkWell and keyboard-send paths.
  - **ThemedBanner retry**: raw TextButton shared by ~10 screens (three re-fire state-changing submits) now carries the standard 600ms tap guard with injectable `nowProvider`.
- **Commit SHA**: ``4babf7cb205d727cc325ac1585f5b48f19776ba8``
- **Verification**: new `frontend/test/a4_double_submit_test.dart` asserts network-call/handler COUNTS (not disabled visuals): double-taps past the debounce window against completer-gated mocks fire exactly once — both button types, banner retry, reconciliation resolve end-to-end through the confirm dialog (including spinner-state and hard-disable assertions mid-flight), chat send, logout. Full suite 369 passed / 0 failed (baseline 361 at `e50cce0`); `flutter analyze` 0 issues. Deferred as documented-benign: read-only refresh IconButtons ×5, marketplace search/switch/sort GET triggers, OTP auto-submit keystroke path (server rate-limits), `FormScreenTemplate` busy wiring currently supplied by zero callers (dead-but-correct template path noted for future adoption). ✅

## Error-Handling Consistency Across All Network Call Sites (QA Audit A5)

- **Implementation Detail**: Failure-path audit of all 43 provider network methods plus ApiClient internals and every caller: try/catch presence, sink (getter/swallow/rethrow), UI surface, message style, plus fire-and-forget futures and timeout behaviour. Findings closed:
  - **No request timeout existed anywhere** (`api_client.dart`): a hung backend left loading states unresolved forever — including money flows mid-dialog. Every request path now carries an injectable `requestTimeout` (default 30s; refresh POST included), `HttpClient.connectionTimeout` 15s, and `TimeoutException` passes through the catch-alls so the established `friendlyErrorMessage` mapper renders connectivity copy.
  - **HTTP 426 forced-update gate was dead code**: `ApiClient.onUpdateRequired` was never assigned, so a mandated update surfaced as unmapped-status generic text. New `UpdateGate` (lib/core/update_gate.dart) wired in main.dart through a shared navigator key: navigates to `UpdateRequiredScreen` replacing the whole stack, idempotent per session, defensive body parsing with screen-side defaults.
  - **Raw exception dumps on four user-facing failures**: booking confirm (`bookingFailed(e.toString())`), subscription change (literally `"Error: <dump>"` via a copy-pasted rating l10n key), rating submit, create-service dialog, chat send — all now route through `friendlyErrorMessage(e)` inside their existing message templates (status-mapped copy; non-auth contract intentionally discards backend strings).
  - **verifyOtp token-less 2xx was a silent dead-end** on an auth-critical flow: success-shaped response without a token returned false with `_error == null`, rendering nothing. Now sets the generic fallback so the OTP screen always shows feedback.
  - **Marketplace outage masqueraded as empty state**: failed `fetchServices` rendered "No services found nearby." — customers read a backend outage as "no couriers exist". Wired the template's `errorMessage`/`errorWidget` (retryable banner) following the customer_jobs pattern.
  - **updateOwnProfile** now prefers the provider's stored verbatim message (auth-path endpoint), aligning with the adjacent email-change dialog pattern.
- **Commit SHA**: ``0e4a42c6b850991b4220c61160ee0d5b1c5b8066``
- **Verification**: new `frontend/test/a5_error_handling_test.dart` — 10 failure simulations asserting user-visible outcomes: hung-mock transport timeouts throw `TimeoutException` (get+post) and map to connectivity copy; 426 fires the callback + throws status-426 + gate navigates exactly once; marketplace outage shows retryable banner and NOT the empty-state copy; booking/subscription/create-service/chat failures show mapped copy with zero raw `Exception:`/backend-string leakage; verifyOtp dead-end sets visible error. Existing rating-screen failure test re-pinned from asserting the raw dump to asserting the friendly contract. Full suite **379 passed / 0 failed** (baseline 369 at `8040a7c`); `flutter analyze` 0 issues. Deferred with reasoning: map-screen hydration errors remain unread (both screens render only subscription errors — widget harness for flutter_map tiles doesn't exist yet); job-status poll stays silent by design pending a product decision on poll-failure UX; employee audit-log/service/home dashboard informational reads share the silent-empty pattern (batch follow-up candidate); no global `runZonedGuarded`/`FlutterError.onError` net (app-level hardening decision); three hardcoded-EN success strings (l10n debt, not error-path). ✅

## Disposal Correctness & Live-Connection Teardown (QA Audit A6)

- **Implementation Detail**: State-management audit of every `ChangeNotifier` subclass (11 providers), every `State<T>` holding controllers/subscriptions/timers/focus nodes across 28 screens + 30 widgets, plus all `addListener` pairings and `Timer.periodic` sites. Cross-referenced creation sites against dispose bodies file by file. Findings closed:
  - **P1 — chat_screen disconnect was dead code** (`lib/screens/chat_screen.dart`): dispose() scheduled the ChatProvider teardown inside a post-frame callback guarded by `if (mounted)` — `mounted` is always false once dispose runs, so `disconnect()` never executed and the app-lifetime provider's WebSocket, stream subscription, and exponential-backoff reconnect timer survived every screen pop. Literal pre-fix repro: `Expected: <1> / Actual: <0>` on a spy-provider disconnect counter.
  - **P1 — map screens never disconnected at all** (`customer_job_map_screen.dart`, `owner_fleet_map_screen.dart`): both call `MapTrackingProvider.connectAndSubscribe(...)` in initState with zero `disconnect()` call sites anywhere in the codebase — job/fleet location streams kept pumping after leaving either map. Pre-fix repro: `Expected: <1> / Actual: <0>` ×2.
  - **Shared-pattern fix over one-offs**: new `frontend/lib/core/provider_connection_cleanup.dart` mixin. Screens register teardown closures while `context` is valid; they run exactly once when the State disposes, unconditionally (no mounted guard — the precise bug class being fixed), deferred to end-of-frame so `notifyListeners()` never fires during tree finalization. Adopted by chat + both map screens.
  - **Same-frame unmount ordering hardening exposed by the new teardown**: when a screen and its ancestor `ChangeNotifierProvider` unmount together (logout swaps whole tree), the deferred disconnect can land after the framework disposed the provider. `ChatProvider.disconnect()` and `MapTrackingProvider.disconnect()` are now disposal-tolerant (`_isDisposed` guard; silent `_teardownConnection()` shared with dispose). Surfaced by the localization/employee-audit suites mid-pass; regression-tested directly (`disconnect()` after `dispose()` is a silent no-op).
  - **P2 — NotificationsProvider SSE lifecycle**: the `.listen()` result was discarded (uncancellable subscription); `unsubscribe()` early-returned on `!_isConnected`, skipping cleanup precisely when an errored-but-open connection most needed releasing; and any MyApp rebuild (theme/locale/auth changes) while disconnected spawned a duplicate SSE HTTP connection. Now the provider owns its stored subscription, cancels-before-replace (at most one underlying connection ever), unsubscribes unconditionally, overrides dispose, and exposes an injectable `sseStreamSource` for lifecycle tests. Honest limitation: pre-fix duplication was externally unobservable (the discarded listen result made it invisible to any test), so this item's pre-fix evidence is code-level audit rather than a failing repro; post-fix behaviour is proven by 5 regression tests against a fake stream source.
  - **P3 — OtpPinInput auxiliary focus nodes**: `_buildPinBox` allocated `FocusNode()` inline per box per build (6 fresh nodes per keystroke-driven rebuild), never disposed; now created once in initState and disposed. Measured pre-fix via instance-identity across rebuilds: `Expected: true / Actual: false`.
  - **P3 — my_account_screen email field** allocated an inline `TextEditingController(text: userEmail)` on every rebuild; now an owned, disposed field populated from profile load. **ChatScreen one-shot scroll timer** is now cancelled on dispose (hardening; no user-visible crash path was provable because `hasClients` guards the callback).
- **Commit SHA**: ``dfccd42e229ecabd5f196ffa7826c1250a69fc11``
- **Verification**: new `frontend/test/a6_disposal_test.dart` (spy-provider disconnect counters for all three screens, OTP focus-node identity across rebuilds, post-dispose no-op safety ×2) and `frontend/test/a6_notifications_sse_test.dart` (5 SSE lifecycle assertions). All headline repros failed before the fix and pass after. Two existing suites (`employee_jobs_screen_audit_test.dart`, `localization_test.dart`) initially failed against the stricter teardown contract — their `MockChatProvider` gained the now-mandatory `disconnect()` implementation, converting them into extra coverage of the new guarantee. Full suite **390 passed / 0 failed** (baseline 379 at `afb425d`); `flutter analyze` 0 issues; `dart fix --dry-run` reports nothing to fix (re-confirming the const-constructor pass completeness). Deferred: `component_library_screen.dart` inline controller (kDebugMode-gated debug catalog, zero production exposure); map-screen `Consumer<MapTrackingProvider>` body scope left as-is (marker updates are the high-frequency notify source and must rebuild the marker layer anyway — Selector cannot reduce meaningful work). ✅

## Dark-Mode Correctness & Visual-Consistency Pass (V1 — evidence-driven)

- **Implementation Detail**: Full 28-screen light+dark evidence set rendered via a deterministic scratch harness (pinned Flutter 3.44.6 == CI pin, bundled Poppins preloaded) and visually reviewed screen-by-screen. Findings and fixes, all at token/shared-widget level:
  - **WCAG failures in dark tokens** (`theme.dart`): `outlineVariantDark` #475569 measured 2.36:1 against dark containers (3:1 UI floor) — border hierarchy re-pinned to `outlineDark` #7C8DA6 (5.71/5.29/4.33 on scaffold/surface/container) and `outlineVariantDark` #64748B (4.06/3.75/3.07). New dark `errorContainer/onErrorContainer` pair #5C1A22/#FFDAD6 (10.00:1) replacing the light pair that rendered as a washed-out pink block. New `AppSemanticColors` ThemeExtension exposing brightness-aware success/warning/danger (#4ADE80/#FBBF24/#F87171 in dark — the static light constants collapse to ~2.3–3.9:1 on dark surfaces); read via `context.semanticColors`, light values unchanged.
  - **Static light-tuned color reads migrated**: every `AppColors.success/warning/danger` site (0 remain), all `AppColors.surface/onSurfaceVariant/scaffoldBackground` reads, and `AppColors.primary`-as-foreground sites (headlines/data → `colorScheme.onSurface`, links/accents/icons → `colorScheme.primary`; navy hero/banner/chip backgrounds deliberately kept as brand chrome). Shared widgets fixed at token level: `StatCard` (invisible metric values), `ThemedSectionHeader` + `ThemedEmptyState` (invisible titles), `SecondaryButton` (invisible outlined/destructive labels), `ThemedTextField` (invisible hints, scheme-aware borders).
  - **Three real 360dp overflow bugs** (all pre-existing at the base commit, surfaced by the evidence render): `kyc_document_upload_screen` status card Row +24px (Expanded+ellipsis title); `owner_configuration_screen` location row +96px (LayoutBuilder stacks the map-picker button below coordinates <420dp); `employee_jobs_screen` location-permission banner +8.2px (Expanded+ellipsis title).
  - **AppBar consistency (V-area 3)**: `service_screen` gained its AppBar title (new `myServicesTitle` l10n key en+ar); `customer_jobs_screen` and `subscription_screen` duplicate in-body page headings removed where the AppBar already carries the title (embedded-tab variants keep in-body headers — they render no AppBar). Definitive per-screen AppBar audit: all 28 screens now render chrome exclusively through `AppShell`/templates with the navy default; the only title-less screens are the deliberate full-bleed auth/update gates and embedded tab children.
  - **Typography scale audit (V-area 2)**: zero `fontSize:` outside `core/theme.dart` except two geometry-derived avatar-initial sites (`radius * 0.8` in `entity_avatar.dart`, deliberate); zero raw `TextStyle(` constructions in screens/widgets. No scale gaps found — no new roles needed.
  - **Golden baselines**: 12 regenerated full-file under the pinned environment (light-mode diffs reviewed pixel-by-pixel — only intended hint-tone/headline microshifts); 5 new dark mobile baselines + dark golden tests added (component library, login, notifications, customer jobs, reconciliation queue). `dark_theme_hex_verification_test` re-pinned; `owner_payout_test` made viewport-robust (`ensureVisible`) for the new wallet AppBar.
- **Commit SHA**: ``c4fb6cd84d86dc9bc587cd537b3fe87ccbc89839``
- **Verification**: `flutter analyze` 0 issues; full `flutter test` 462/462 (committed suite 401 = prior 396 + 5 dark goldens; remaining 61 in the deliberately-uncommitted scratch evidence harness). Evidence PNGs reviewed for every dark screen; remaining known-invisible items are harness-only artifacts (MaterialIcons/monospace/Arabic glyphs never rendered in golden env — pre-existing, identical in CI baselines; Ahem-width "Pric" dropdown truncation absent with real Poppins). Deferred: owner-dashboard silent-empty body on provider errors (A5 deferred batch), sort-dropdown label width (harness-font artifact), reconciliation order-label wrap tightness (cosmetic). Decluttering proposals (V-area 5) held for explicit approval — not implemented in this pass. ✅

## Decluttering Pass V2 — Five Densest Screens (user-approved direction)

- **Implementation Detail**: Implements the approved progressive-disclosure direction from the V1 report. Owner Dashboard: jobs preview capped at 3 + VIEW ALL JOBS (History tab), Fleet Overview + Service Reputation sections folded into the quick-access cluster (compact Fleet Live Map card + header-less RatingSummaryCard; 4 cards via a shared `_quickAccessCard` builder that stacks full-width <420dp), urgent actions collapsed to one dismissible row, plus a pre-existing 360dp hero fix (wallet badge starved the title to one glyph/line — LayoutBuilder stacks the badge) and a Flexible trend-chip ellipsis. Job Status: fare boxes -> summary row with expandable itemized breakdown (`fare_details_toggle`); negotiation matrix collapsed behind `negotiation_panel_toggle` (countdown pill retained, expired banner always visible). Marketplace: filter card 3 rows -> one quick-filter row + Filters bottom sheet (Nearby/map/radius relocated, keys preserved, redundant search icon removed), service cards trimmed to title/category/distance/rating/est-price/Book. Employee Jobs: welcome card slimmed to one row; subordinate chips behind a per-card Details toggle. Wallet: three StatCard rows folded into one slim inline breakdown row.
- **Commit SHA**: ``4cbfac1a4dd574c787e82680f4643c13267360d7``
- **Verification**: `flutter analyze` 0 issues; full `flutter test` 462/462; official golden baselines byte-identical (untouched); before/after evidence renders reviewed light+dark for all five screens (before-set captured from the pre-change tree via stash with the timed-pump harness fix that also un-blanked the home_screen capture — entrance-animation artifact, harness-only). Tests updated deliberately where controls relocated/collapsed (A8 overflow guards, negotiable-transport flows, marketplace map/nearby). New l10n keys: ownerHomeViewAllJobs, ownerHomeFleetSub, marketplaceFiltersTooltip, jobCardDetailsToggle (en+ar). ✅

## UI/UX Audit Remediation — Banner Retry l10n Leak, Close-Button Semantics & Tap Targets

- **Implementation Detail**: Re-ran the A8 audit methodology against the post-V2 tree; 3 live findings confirmed, all concentrated in shared widgets:
  - **Hardcoded English "Retry" leaked into Arabic locale** (`frontend/lib/widgets/themed_banner.dart`): constructor default `retryLabel = "Retry"` plus inline `widget.retryLabel ?? "Retry"` fallback rendered English on every retryable banner (~10+ screens) regardless of locale, despite the existing ARB key (`app_ar.arb` `"retry": "حاول تاني"`). Default removed; fallback now resolves via null-safe `context.l10n.retry`. No caller passes `retryLabel`, so no caller-by-caller review was required — this resolves one instance of the A8-deferred widget-default-parameter class at widget level.
  - **5 unlabeled icon-only close IconButtons** gained localized tooltips (`context.l10n.tooltipClose`): `create_service_dialog.dart`, `deposit_funds_dialog.dart`, `email_change_dialog.dart`, `payout_request_dialog.dart`, `themed_banner.dart`. The P7b "0 unlabeled" semantics sweep was screens/-scoped and missed these widget-side sites.
  - **Banner dismiss tap target restored to Material 48dp minimum**: removed `padding: EdgeInsets.zero` + empty `BoxConstraints()` + visual-only `splashRadius: 20` overrides (effective touch target was ~18×18px).
- **Commit SHA**: ``31a7941254a4322585c116de8c66d589a7048302``
- **Verification**: 6 new regression tests (Arabic retry label via ARB delegate; null-safe English fallback without delegate; tooltip presence ×5 dialogs/banner; ≥44dp tap-target assertion). Full suite 407/407 passed; `flutter analyze` 0 issues; golden baselines byte-identical (no regeneration needed); `dart format --set-exit-if-changed lib/` clean. Verified via local execution only. ✅

## Global Per-IP Rate Bucket Exhausted by SSE Reconnect Churn (Full API Lockout)

**Date**: 2026-08-26
**Category**: Bug Fix / Availability
**Related Commit SHA**: ``70def3268ee14d087977e72698e7ebd882b1b613``

- **Observed live on quickdelivery-vm**: after the day's stack force-recreates killed open SSE streams, one mobile client's EventSource reconnect loop drove 438 `GET /api/v1/notifications/stream` 429s in ~6 minutes — and because the gateway enforced ONE global 100 req/min per-client-IP bucket across ALL routes, every unrelated endpoint for that user (auth/user, ratings, employees) locked out with exponential backoff up to 300s. Steady-state single-user load measured at 39/min: uncomfortably near the shared ceiling even without churn.
- **Root cause**: connect attempts of a long-lived/reconnecting endpoint drew from the same per-IP budget as ordinary REST traffic; aggressive client reconnect behavior (multiple concurrent streams per tenant observed in notification-service hub logs) turned any network blip or deploy into a full-API lockout cascade.
- **Fix**: route-aware rate limiting via `middleware.RateLimitWithOverrides` — `/api/v1/notifications/stream` now draws from its own isolated Redis bucket (`gateway-sse`, same 100/min budget) so stream churn can no longer starve general API access; all other routes keep the original bucket and budgets unchanged.
- **Regression tests**: SSE-bucket exhaustion leaves the general bucket untouched and vice versa; nil-overrides path reproduces legacy shared-bucket semantics. Full api-gateway suite green locally.

## Rate-Limit Escalation Spiral, Undersized General Budget, Lockable Health Probes

**Date**: 2026-08-26
**Category**: Bug Fix / Availability
**Related Commit SHA**: ``dab71b90de4e58c1d9cd6bcbb6c1c2ee8be8dbc9``

- **Escalation spiral**: `checkAndRecord` left the counter in place when a lockout engaged, so a client crossing 100/min resumed ABOVE the limit after the first (30s, sub-window) lockout and was instantly re-locked with a doubled penalty — for as long as the app kept retrying. Counter is now deleted on lockout engage; post-lockout always starts from a fresh budget. Verified via miniredis test incl. fast-forward past expiry.
- **Undersized budget**: general gateway bucket raised 100 → 300 req/min per IP against measured ~40/min single-user steady state (headroom for multi-device CGNAT households). SSE bucket unchanged.
- **Lockable health probes**: Docker HEALTHCHECK probes (::1) shared the loopback bucket with local diagnostics; when it locked, probes returned 429 and the container flapped "unhealthy". Loopback callers are now exempt from gateway rate limiting entirely; fail-closed on Redis outage still applies to all external traffic (fail-closed test updated to a non-loopback address to match the new contract).
- Follow-up to ``70def3268ee14d087977e72698e7ebd882b1b613`` (SSE bucket isolation).

## Services Directory Owner Identity Resolution from Authorization Header

**Date**: 2026-08-28
**Category**: Bug Fix / Authentication
**Related Commit SHA**: ``96f50f95f412ade80d4d2d3346cc75b03ec374fb``

- **Problem**: Owner Configuration save (`POST /users/services` and `PUT /users/services` in `services_handlers.go`) failed with HTTP 401 (`"invalid owner token: ... token contains an invalid number of segments"`) because the handler parsed the JSON body's `owner_id` (raw database ID e.g. `"usr-12345"` sent by `owner_configuration_screen.dart` and `create_service_dialog.dart`) as a JWT rather than extracting the bearer token from the `Authorization: Bearer <jwt>` request header attached automatically by `api_client.dart`.
- **Fix**: Added `resolveOwnerAuthToken` helper in `services_handlers.go` mirroring `wallet_handlers.go` convention to extract bearer token from `Authorization` header first, with fallback to `owner_token` and `owner_id` body fields. Updated `CreateService` and `UpdateService` to authenticate via the resolved token.
- **Verification**: Verified via `service_owner_config_repro_test.go` (`TestOwnerConfigurationSave_ReproLiveError` passing with 200 OK for `UpdateService` and 201 Created for `CreateService`), `go build ./...`, `gofmt -l .` clean, full user-service test suite passing, and `flutter analyze` 0 issues.

## Owner Configuration Screen KYC Verification Status Badge & Banner Restoration

**Date**: 2026-08-29
**Category**: Bug Fix / UI/UX
**Related Commit SHA**: ``b427579762bcd0213207e1811626801eb8ebcb94``

- **Problem**: Following the consolidation of `ServiceScreen` and `CreateServiceDialog` into `OwnerConfigurationScreen`, the account's KYC verification status badge (`StatusBadge` showing "Approved" / "Verified") was missing from `OwnerConfigurationScreen`. After completing or saving a service configuration flow, owners could not view their account's verification status, and unapproved owners were not surfaced a verification status banner.
- **Fix**: Added reactive `AuthProvider` user profile reading in `OwnerConfigurationScreen.build`, rendered `StatusBadge` in the Business Identity header reflecting `user.kycStatus` (persisting across form lifecycle and save operations), added interactive `_buildKycBanner` (navigating to `KycDocumentUploadScreen` on tap) for unapproved/pending/rejected states, added unconditional `authProvider.fetchUserProfile()` in `_loadAndPrepopulate()`, added post-save `authProvider.fetchUserProfile()` refresh in `_submitForm()`, and updated golden test baselines.
- **Verification**: Added comprehensive regression widget tests in `owner_configuration_screen_test.dart` (`KYC verification status badge remains visible on load and after save`, `KYC pending status displays warning banner and pending badge, tapping navigates to upload screen`, and `KYC rejected status displays warning banner and rejected badge`), confirming failure prior to the fix and passing post-fix. Full test suite (488/488 passed), `flutter analyze` 0 issues, golden tests 58/58 passed, and `frontend_composition_gate.sh` 100% clean.

## Reviewer Console CSS Specificity & chat-service Upstream Port Corrections

**Date**: 2026-09-02
**Category**: Bug Fix / Reviewer Console & Operations
**Related Commit SHA**: ``0a61a0d54e648ec73c4160ec799b7fca30b7aa61``

- **CSS Hidden-Specificity Bug**: `web/style.css` defined `#login-view { display: grid; ... }` with ID-selector specificity, overriding the User Agent stylesheet default `[hidden] { display: none; }` behavior. Setting `hidden` in `app.js` on successful sign-in left `#login-view` computed as `display: grid`, rendering the login card over the authenticated dashboard. Added global `[hidden] { display: none !important; }` in `web/style.css` in `kyc-reviewer-console` (commit `a1c12c7...`).
- **chat-service Port Misconfiguration**: `kyc-reviewer-console` defaulted `ChatServiceURL` to `https://chat-service:3005`, but `chat-service` listens on port `3001`. This caused `GET /api/tickets` to fail with HTTP 502 (`dial tcp 172.20.0.8:3005: connect: connection refused`). Corrected fallback default to `https://chat-service:3001` in console config and proxy constructors, and explicitly added `USER_SERVICE_URL: https://user-service:${USER_SERVICE_PORT}` and `CHAT_SERVICE_URL: https://chat-service:${CHAT_SERVICE_PORT}` to `infrastructure/deploy/docker-compose.prod.yml`.
- **Dynamic Badge Counters & Session Resume**: Added `refreshBadgeCounts()` in `web/app.js` to query `/api/queue`, `/api/reconciliation/queue`, `/api/subscriptions`, and `/api/tickets` in parallel upon login and tab switches, populating live badge counts immediately; added session bootstrap on page reload.
- **Static Asset Cache Note**: Product owner reported the fix not visually appearing post-deploy; likely browser cache on unversioned static assets (`web/style.css`, `web/app.js` served via plain `http.FileServer` with no `Cache-Control` headers or cache-busting query params) — hard-refresh/incognito verification requested, root cause not yet confirmed.
- **Verification**: Go unit tests in console passing; headless Chromium CDP automation verified post-login `#login-view: none` / `#app-view: block` computed styles (0 overlap); live production curl against all 5 endpoints (`/api/queue`, `/api/accounts`, `/api/reconciliation/queue`, `/api/subscriptions`, `/api/tickets`) returning 200 OK on `quickdelivery-vm`.

## SSE Notification Delivery Across Replicas & Local-First Fan-Out (QA Audit Q18)

**Date**: 2026-09-04
**Category**: Bug Fix / Reliability & Architecture
**Related Commit SHA**: `8667def9c34c96b8c1ebd5abebeee3756f0e71da`

- **Problem / Gap**: Documented architectural finding Q18 from the original backend QA audit (and referenced in ADR-0005): When Redis was configured, `notification-service`'s `Broadcast()` relied solely on Redis Pub/Sub loopback (`PSubscribe("notify:*")`) for local client delivery — `publish success ≠ local delivery`. If the publishing replica experienced a transient network hiccup, subscriber connection drop, or startup-window race before Redis subscription was established, `rdb.Publish()` returned a nil error, but connected local clients never received notifications.
- **Root Cause**: `Broadcast(n)` executed `deliverLocal(n)` only when `rdb == nil`. With Redis active, local delivery required a full Redis round-trip back to the origin instance's own subscriber loop. In a single-replica or multi-replica setup, any subscriber hiccup, lag, or startup race dropped notifications locally without surfacing any error.
- **Fix**:
  1. **Local-First Delivery**: `Broadcast()` now dispatches immediately to connected local clients in-process (`deliverLocal(n)`) on the origin replica before publishing to Redis, guaranteeing local delivery regardless of Redis network state or subscriber health.
  2. **Origin-ID Deduplication**: Outbound Redis Pub/Sub messages are wrapped in a `hubPubSubPayload` envelope containing `OriginInstanceID` (matching `chat-service`'s proven design). When the message loops back over Redis Pub/Sub to the origin replica, the subscriber loop identifies the matching instance ID and drops the echo, preventing duplicate notifications. A fallback preserves compatibility with un-enveloped raw payloads.
  3. **Subscription Readiness Gating**: The SSE stream handler (`GET /notifications/stream`) awaits `hub.WaitForReady(waitCtx)` (which synchronizes on `pubsub.Receive()`) before registering the client and sending `event: connected`, closing the startup-window subscription race.
- **Verification**:
  - `q18_test.go`: Comprehensive unit tests verifying (a) local-first delivery succeeds immediately even when the subscriber connection is abruptly closed, (b) cross-instance Redis delivery and origin deduplication (clientA receives 1 message, clientB receives 1 message, no echo duplicates), and (c) subscription readiness gating closes the startup-window race.
  - `notification_docker_integration_test.go`: Updated multi-instance integration test against real Docker Redis (`localhost:6380`, `devpassword123`) verifying local-first resilience under subscriber connection interruption.
  - `live_smoke_test.go`: End-to-end HTTP SSE smoke test opening a real stream to `/notifications/stream`, receiving `event: connected`, receiving a live notification dispatched via `POST /notifications/send` (KYC review outcome), and receiving cross-instance broadcast via Redis Pub/Sub.
  - All unit, integration, and smoke tests passing across `services/notification-service/...` (100% green).

## Employee Availability Reporting Pipeline, Dispatch Discovery, and Owner Fleet Map Hydration

- **Implementation Detail**:
  - **Employee Location Tracking (`frontend/lib/providers/employee_location_provider.dart`)**:
    - Stationary courier discovery fix: `_startLocationStream` now immediately calls `_geolocator.getCurrentPosition()` upon going online / starting availability tracking so stationary couriers immediately transmit their coordinates without having to move >= 10 meters first.
    - Freshness window heartbeat: Added periodic 60-second timer (`_availabilityHeartbeatTimer`) that transmits heartbeat pings to `POST /users/employee/location`, keeping employee locations fresh within the backend's 5-minute freshness window (`EmployeeLocationFreshnessWindow`).
    - Stricter throttle interval gating: Tracked `_lastSentTime` in `_sendAvailabilityPing` to strictly enforce the 3.5s minimum interval gate on availability pings.
  - **Idle Courier Permission Alert (`frontend/lib/screens/employee_jobs_screen.dart`)**:
    - Extracted the location permission and service disabled warning banner (`_buildLocationPermissionBanner()`) from inside active job cards to the screen root, ensuring couriers with 0 assigned jobs (idle/available) immediately see permission warnings (`Key('location_permission_denied_banner')`) and can navigate to app settings.
  - **Real-Time Fleet Broadcast (`services/user-service/internal/handlers/jobs_handlers.go`)**:
    - In `UpdateEmployeeLocation`, added asynchronous broadcast to `chat-service` on channel `"fleet:" + tenantID` via `/chat/internal/broadcast-location`, ensuring owners connected to the fleet WebSocket stream receive live location updates for idle/available couriers.
  - **Owner Fleet Map Hydration & Dual-Source Markers (`frontend/lib/providers/map_tracking_provider.dart`)**:
    - Updated `hydrateOwnerFleet` to fetch both available idle couriers (`GET /users/employees/available`) and active job couriers (`GET /users/jobs/owner`), populating markers for idle drivers with `jobId: null`.
    - Handled WebSocket incoming location updates with empty/null `job_id` appropriately.
  - **Owner Fleet Map Visualization & Filtering (`frontend/lib/screens/owner_fleet_map_screen.dart`)**:
    - Wired interactive filter pills ('All Fleet', 'On Route', 'Idle') using mutable `_selectedFilter` state.
    - Rendered distinct visual markers: idle/available couriers render vibrant green pins and success badges (`context.semanticColors.success`), while on-route couriers render primary/secondary badges.
    - Updated driver selection card to display an "Idle" status indicator when `employee.jobId == null`.
- **Commit SHA**: ``4b39eefcb10f92fa9af31b30cea80987abd97467``
- **Verification**:
  - `frontend/test/employee_location_tracking_test.dart`: Added test `(g)` for stationary courier initial ping and test `(h)` for idle permission banner visibility (8/8 pass).
  - `frontend/test/map_tracking_test.dart`: Added tests `(d)` for idle marker styling / filter switching and `(e)` for dual-source fleet hydration (8/8 pass).
  - `services/user-service/internal/handlers/employee_dispatch_pricing_test.go`: Added `TestUpdateEmployeeLocation_BroadcastsToFleetChannel` verifying real-time WebSocket fleet broadcast (passes 100%).
  - Golden screen tests in `frontend/test/golden_screens_test.dart` (58/58 pass).
  - Full Flutter test suite (503/503 pass) and full Go backend suite passing.

## API Gateway SSE Streaming Flusher & ReverseProxy Unbuffered Delivery Fix

- **Implementation Detail**:
  - **`http.Flusher` Implementation on `statusRecorder` (`services/api-gateway/internal/middleware/logging.go`)**: The `Logging` middleware wrapped all incoming requests' `http.ResponseWriter` with `statusRecorder` struct, which only implemented `WriteHeader` and `Hijack`. Because `statusRecorder` embedded `http.ResponseWriter` (an interface lacking `Flush()`), type assertion `rw.(http.Flusher)` evaluated to `false`. When reverse-proxying streaming responses (e.g. SSE `/api/v1/notifications/stream`), Go's `httputil.ReverseProxy` could not flush data to the client, buffering all stream bytes until EOF (which never occurs on open SSE connections) and causing clients to time out with 0 bytes received. Implemented `Flush()` on `statusRecorder` to delegate to `sr.ResponseWriter.(http.Flusher)`.
  - **Immediate Flush on `ReverseProxy` (`services/api-gateway/internal/proxy/proxy.go`)**: Set `FlushInterval: -1` on `httputil.ReverseProxy`, ensuring that streaming writes are immediately flushed to the downstream client as soon as they are received from the upstream service.
  - **Test Suite Cleanup (`services/api-gateway/internal/proxy/proxy_test.go`)**: Corrected `TestLoggingExcludesSensitiveData` cleanup to restore prior `log.Writer()` instead of setting `log.SetOutput(nil)` which caused nil pointer dereferences on subsequent `log.Printf` calls.
- **Commit SHA**: ``6d4383e8001982a23951a99321a87d4e5e36127e``
- **Verification**:
  - Unit tests in `services/api-gateway/internal/middleware/logging_test.go`: Added `TestLogging_StatusRecorderImplementsFlusher` proving `statusRecorder` implements `http.Flusher` and flushes underlying response writers (passes 100%).
  - Integration tests in `services/api-gateway/internal/proxy/proxy_test.go`: Added `TestProxyStreamingResponse_WithLoggingMiddleware_FlushesImmediately` proving that when wrapped with `middleware.Logging`, streaming events are immediately flushed to the client while the upstream stream is held open (passes 100%).
  - Live Production Verification: Connected a real SSE client to `https://api.logiclinkeg.tech/api/v1/notifications/stream?token=<user_jwt>`, immediately received `event: connected`, triggered a live notification via `POST /notifications/send`, and captured literal delivery of `event: notification` in real time.

## Dispatch Cascade Notification Isolation & Tracking Lifecycle Full Remediation

**Date**: 2026-09-09
**Category**: Bug Fix / Dispatch Architecture & Real-Time Tracking
**Target Branch**: `logic-exploitation`
- **Commit SHA**: ``99e4bc5a8ddbd1b46ac91dcc2e193650747a9410``

- **Problem / Gap**: An adversarial QA audit of the order, dispatch cascade, and tracking flow identified seven interconnected defects spanning `notification-service`, `user-service`, and the Flutter frontend:
  1. **N-01 (CRITICAL)**: SSE hub `hub.go:deliverLocal()` ignored `notification.UserID`, delivering private job offers targeted at a specific courier to all connected employees within the tenant.
  2. **N-02 (HIGH)**: `notification-service` history query `mongodb.go:ListForUser` contained role-matching clauses that leaked other couriers' private job offers to any employee querying their notification feed.
  3. **B-01 (HIGH)**: `user-service` candidate selection in `jobs_handlers.go:findNextAvailableEmployee()` only excluded `JobStatusActive` and `JobStatusAwaitingPriceResponse`, allowing couriers with active pending dispatch offers to be offered concurrent jobs and starving downstream available couriers.
  4. **B-02 (HIGH)**: Couriers with jobs locked in `JobStatusEscrowReconciliationRequired` or holding active job locks (`loc.ActiveJobID`) were still considered available in candidate ranking and could accept new jobs.
  5. **A-01 (MEDIUM)**: Candidate ranking sort was non-deterministic for equidistant couriers, causing candidate ordering to vary non-deterministically across repeated executions.
  6. **F-01 (HIGH)**: Flutter `EmployeeJobsScreen` killed live courier tracking on route whenever the courier navigated away to another tab or screen (e.g. Chat or Notifications) via `deactivate()`.
  7. **F-02 (MEDIUM)**: Periodic availability heartbeats with null or empty `job_id` sent to `MapTrackingProvider` clobbered existing active job markers on the owner's live fleet map, switching active couriers to "Idle".

- **Implementation Details**:
  - **Backend - Notification Service (`services/notification-service/`)**:
    - `internal/hub/hub.go`: In `deliverLocal(n)`, added client-level user targeting guards. If `n.UserID != ""` and `client.UserID != n.UserID`, skip delivery; if `len(n.UserIDs) > 0` and the client's `UserID` is not in the set, skip delivery. Broad tenant/role broadcasts continue delivering to matching roles only when `UserID` is empty and `UserIDs` is empty.
    - `internal/store/mongodb.go`: In `ListForUser` and `userMutationFilter`, scoped the `roles: {"$in": roles}` filter with `user_id: {"$in": [nil, ""]}` and `user_ids: {"$in": [nil, []]}`, ensuring private targeted notifications are never exposed to other role members via notification history or mutation endpoints.
  - **Backend - User Service (`services/user-service/`)**:
    - `internal/handlers/jobs_handlers.go`:
      - In `findNextAvailableEmployee`, checked `loc.ActiveJobID` against active non-terminal jobs and added busy exclusions for `JobStatusEscrowReconciliationRequired` (B-02) and active unexpired `JobStatusPendingDispatch` offers held by the courier (`aj.CurrentOfferedEmployeeID == loc.EmployeeID && aj.OfferExpiresAt.After(now)`) (B-01).
      - In `AcceptJobOffer`, added `ej.Status == models.JobStatusEscrowReconciliationRequired` to the busy courier check.
      - In `findNextAvailableEmployee`, implemented deterministic tie-breaking for equidistant couriers using `loc.EmployeeID` ascending as secondary sort key: `math.Abs(candidates[i].dist - candidates[j].dist) > 1e-6` checks distance, falling back to `candidates[i].loc.EmployeeID < candidates[j].loc.EmployeeID` (A-01).
  - **Frontend (`frontend/`)**:
    - `lib/screens/employee_jobs_screen.dart`: Removed `deactivate()` hook which called `stopTracking(notify: false)`, ensuring live GPS tracking continues uninterrupted when couriers navigate between tabs or push other screens (F-01).
    - `lib/providers/map_tracking_provider.dart`: In `_handleLocationUpdate`, preserved existing marker `jobId` when receiving heartbeat pings with null or empty `job_id`, resetting `jobId` to null only on explicit terminal events (`job_completed` / status completed) (F-02).
- **Verification**:
  - `services/notification-service/internal/handlers/dispatch_notification_isolation_test.go`: Added repro tests for N-01 and N-02 (`TestRepro_N01_SSEHubIgnoresUserID_BroadcastsPrivateOfferToAllEmployees`, `TestRepro_N02_NotificationHistoryQueryLeaksOtherCouriersOffers`) passing 100%.
  - `services/notification-service/internal/store/mongodb_test.go`: Added `TestRepro_N02_MongoDB_ListForUser_Scoping` passing 100%.
  - `services/user-service/internal/handlers/dispatch_cascade_isolation_repro_test.go`: Added dedicated repro tests for B-01 (`TestRepro_B01_CourierWithPendingOfferNotReoffered`), B-02 (`TestRepro_B02_CourierInReconciliationExcludedFromOffers`), and A-01 (`TestRepro_A01_EquidistantCouriersDeterministicTieBreaking`) passing 100%.
  - `frontend/test/dispatch_tracking_lifecycle_repro_test.dart`: Added widget tests for F-01 (live tracking survives navigation to chat screen) and unit tests for F-02 (heartbeat pings preserve active job marker on owner map) passing 100%.
  - All unit, integration, and repro suites passing: Go services (100% pass), `flutter analyze` (0 issues), and `flutter test` (516/516 pass).

## Mobile WebSocket Origin Handshake Normalization and Reviewer Console Incident Audit

**Date**: 2026-09-15
**Category**: Bug Fix / Real-Time WebSocket Messaging & Console Resilience
**Target Branch**: `logic-exploitation`

- **Problem / Gap**:
  1. **Customer-side Ticket Chat Blocked (Bug 1)**: Mobile clients were unable to send messages in ticket chat. Tapping send threw `"WebSocket is not connected"` because the WebSocket upgrade failed with HTTP 403 (`websocket: request origin not allowed by Upgrader.CheckOrigin`). In `frontend/lib/core/constants.dart`, `chatWsOrigin` defaulted to `'http://localhost:3000'` and was sent as an artificial `Origin` header by `chat_provider.dart` and `map_tracking_provider.dart`, which production `chat-service` rejected under `ALLOWED_ORIGIN=https://logiclinkeg.tech,https://kyc.logiclinkeg.tech`.
  2. **Reviewer Console Kickout / "Weird Crash" (Bug 2)**: Reviewers reported an unexpected kickout to login accompanied by a browser console error during ticket resolution. Runtime logs proved `chat-service` did not crash/panic (restart count 0) and the reviewer's WebSocket connected cleanly at `06:44:18`. In `kyc-reviewer-console/web/app.js`, an unhandled 401 response in `submitResolveTicket()` invoked `logout()` (wiping session storage and routing to login) while throwing an uncaught `Error: unauthorized` in the browser.

- **Implementation Details**:
  - **Backend (`services/chat-service/`)**:
    - `internal/handlers/chat.go`: In `isOriginAllowed`, explicitly admitted `"http://localhost:3000"` alongside `""` and `"https://kyc.logiclinkeg.tech"`. This allows all previously built and deployed mobile release APKs to connect immediately without requiring immediate app store / release updates.
    - `internal/handlers/chat_test.go`: Added test case `{"http://localhost:3000", true}` to `TestIsOriginAllowed` under multi-domain production origins.
  - **Frontend (`frontend/`)**:
    - `lib/core/constants.dart`: Changed `chatWsOrigin` `defaultValue` to `''`.
    - `lib/providers/chat_provider.dart` & `lib/providers/map_tracking_provider.dart`: Changed WebSocket headers to `chatWsOrigin.isNotEmpty ? {'Origin': chatWsOrigin} : null`. Native mobile (`dart:io`) clients omit the artificial `Origin` header by default, allowing the backend to natively accept non-browser clients without CSRF gating.

- **Verification**:
  - `services/chat-service/internal/handlers/chat_test.go`: `TestIsOriginAllowed` passes 100%.
  - `frontend`: `flutter analyze lib/ test/` (0 issues), `dart format` (0 changed), unit and integration tests across early chat, tickets, and map tracking pass 100%.
  - Pre-push gate: `make ci` passed 100% (Go build, vet, test, govulncheck, gosec dev scanner, and 532/532 Flutter tests).

## Reviewer Authentication Transient Failure Discrimination (HTTP 503 vs 401)

**Date**: 2026-09-15
**Category**: Bug Fix / Support Ticket Operations & Auth Resilience
**Target Branch**: `logic-exploitation`

- **Problem / Gap**:
  - In `services/chat-service/internal/handlers/admin_tickets.go`, `verifyReviewerToken` converted all errors verifying tokens with `auth-service` into an undifferentiated error.
  - When `auth-service` experienced transient network errors, HTTP 429 rate limits, HTTP 5xx errors, timeouts, or circuit breaker trips, `authenticateReviewer`'s callers (`AdminListTickets`, `AdminResolveTicket`, `AdminAcceptTicket`) converted that error into HTTP 401 Unauthorized.
  - This 401 caused the reviewer console (`kyc-reviewer-console`) to treat transient infrastructure failures as an expired session, immediately calling `logout()` and kicking the reviewer out to the login screen. Furthermore, `submitResolveTicket()` lacked `try...catch` handling, turning the 401 rejection into an unhandled promise rejection ("weird crash").

- **Implementation Details**:
  - **Chat Service (`services/chat-service/`)**:
    - `internal/handlers/admin_tickets.go`: Defined sentinel error `var ErrServiceUnavailable = errors.New("service_unavailable")`.
    - `verifyReviewerToken`: Discriminated genuine authentication rejections (HTTP 401/403 from `auth-service`, which still return standard errors mapped to 401) from transient failures (network errors, HTTP 429, HTTP 5xx, or unparseable responses), which wrap `ErrServiceUnavailable`.
    - Implemented `writeReviewerAuthError(w, err)` helper: if `errors.Is(err, ErrServiceUnavailable)`, responds with HTTP 503 Service Unavailable and JSON `{"error":"service_unavailable","message":"Authentication service is temporarily unavailable. Please try again later."}`, preserving existing HTTP 401 response for true auth rejections.
    - Updated `AdminListTickets`, `AdminResolveTicket`, and `AdminAcceptTicket` to use `writeReviewerAuthError(w, err)`.
  - **Reviewer Console (`kyc-reviewer-console`, commit `7fa8d94...`)**:
    - `web/app.js`: Wrapped `submitResolveTicket()` and sibling action dialog handlers in `try...catch...finally` blocks, surfacing retryable errors in `#resolve-ticket-error` without crashing or clearing session state.
    - Preserved session expiration policy in `api()`: only genuine 401 responses call `logout()`, while transient 503 responses return to dialog callers for retry.
  - **Unit Testing**:
    - `services/chat-service/internal/handlers/admin_tickets_test.go`: Added `TestAdminTickets_Authentication_TransientFailureDiscrimination` verifying 7 failure modes (401, 403, 429, 500, 502, 503, network unreachable) across all 3 admin endpoints (`AdminListTickets`, `AdminResolveTicket`, `AdminAcceptTicket`), asserting that transient errors return HTTP 503 and explicitly never 401.

- **Verification**:
  - `services/chat-service/internal/handlers/admin_tickets_test.go`: `TestAdminTickets_Authentication_TransientFailureDiscrimination` passed 100% (0.64s).
  - Uncached module tests: `go test -count=1 ./services/chat-service/...` passed 100%.
  - Shared infra tests: `go test -count=1 ./shared/infra/...` passed 100%.
  - `kyc-reviewer-console`: Go unit tests (`go test -count=1 ./...`) and Node.js frontend tests (`node --test web/app_test.js`) passed 100%.
  - Code hygiene: `gofmt -l .` empty, `go vet` clean.

## Reviewer Support Ticket Action Circuit Breaker Lifecycle Integration Verification

**Date**: 2026-09-19
**Category**: Bug Fix / Support Ticket Operations & Auth Resilience
**Target Branch**: `logic-exploitation`
- **Commit SHA**: ``7868df08ae5c453b6e679d6451c92009eddf0477``

- **Problem / Gap**:
  - Investigation into reported intermittent HTTP 503 errors on reviewer support ticket actions (`/admin/tickets`, `/admin/tickets/accept`, `/admin/tickets/resolve`) revealed that `chat-service`'s `authClient` (`resilience.NewClient(client, "auth-service", 2, 5*time.Second)`) wraps reviewer token verification with a global `gobreaker` circuit breaker (`ReadyToTrip: consecutiveFailures >= 5`, `Timeout: 15s`, `MaxRequests: 3`, `Interval: 10s`).
  - While commit `9e6cb60...` properly mapped transient errors to 503 instead of 401, deterministic end-to-end integration test coverage was needed to verify the circuit breaker's complete state machine lifecycle (`closed` -> `open` -> `half-open` -> `closed`), fail-fast execution (<50ms, 0 upstream HTTP requests) during open windows, and live state reporting via `resilience.GetBreakerStats()`.
  - Furthermore, timing analysis of `Interval: 10s` vs `attemptTimeout: 5s` confirmed that sequential timeouts alone cannot trip the breaker (as 3 attempts exceed 10s and trigger interval reset); only fast failures (HTTP 5xx / connection drops) or concurrent bursts accumulate 5 consecutive failures.

- **Implementation Details**:
  - `services/chat-service/internal/handlers/admin_tickets_test.go`:
    - Added `TestAdminTickets_CircuitBreaker_OpenHalfOpenClosedLifecycle` standing up a fake `auth-service` HTTP mock server failing with multiple failure modes (HTTP 500, HTTP 503, TCP socket drop via `http.Hijacker`) for the first 5 calls, then succeeding.
    - Verified Phase 1: Calls 1–5 fail through `AdminListTickets` (attempts 1–3) and `AdminAcceptTicket` (attempts 4–5), returning HTTP 503 and tripping the breaker to `open`.
    - Verified Phase 2: Subsequent calls (`AdminResolveTicket`, `AdminListTickets`, `AdminAcceptTicket`) fail fast in <50ms with HTTP 503 without executing any upstream HTTP calls.
    - Verified Phase 3 & 4: After the 15-second `Timeout` window expires, the breaker transitions to `half-open`, allows probe requests that succeed with HTTP 200 OK, and transitions back to `closed` after exactly `MaxRequests: 3` consecutive successes.
    - Asserted `resilience.GetBreakerStats()` state transitions across all 4 phases (`closed` -> `open` -> `half-open` -> `closed`).

- **Verification**:
  - `TestAdminTickets_CircuitBreaker_OpenHalfOpenClosedLifecycle`: passed 100% (16.13s).
  - Uncached module tests: `go test -count=1 ./services/chat-service/...` passed 100%.
  - Shared infra tests: `go test -count=1 ./shared/infra/...` passed 100%.
  - Code hygiene: `gofmt -l .` empty, `go vet` clean.








