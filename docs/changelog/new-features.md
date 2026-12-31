# New Features Changelog

This file tracks historical entries for the primary category: **New Features Changelog**.

## Sign-In Journey with the Pigeon (AUTH-FLIGHT)

- **Implementation Detail**: At launch the pigeon flies one loop and cuts out the circle of the sign-in page. It then follows the field in use, the ring around the circle fills with the finished fields, and an error drops out of the circle. A signed-in user is greeted by name at every cold start while the home screen loads behind it; a tap skips it, and "remove animations" leaves it out. The native launch screens are plain Ink. `QdTextField` and `QdOtpInput` got optional arguments whose defaults keep the old look.
- **Commit SHA**: ``c5d63c20a3c42679e846077133a64babfa564ded``
- **Related Commit SHAs**: ``9d30b2e6a9b221b1c1d649aae89333cc92c13fde``, ``d9ac774ea8970402409bdc96d58233e965931b1a``, ``75e790abec2b04582e86e8f21470f324085cad0b``, ``5e0c5951ba00bcb5c6d2758f274f3bc1bc1759d7``, ``f66633491a16bd21a8850ac20fa407cb93d269c4``
- **Verification**: per worklog (`make check`, frames of the journey rendered in the test runner, golden images; no real phone).
- **Worklog**: [docs/worklog/AUTH-FLIGHT.md](../worklog/AUTH-FLIGHT.md)

## Shorter Sign-In Pages in Console and Employees (LOGIN-SHORTEN)

- **Implementation Detail**: The line under the circle is gone and the staff note is one short line, so both pages fit a 360 x 800 phone without scrolling. The customer app is unchanged.
- **Commit SHA**: ``145309538e9ef22cd2d6b5ed41e770e8b6660346``
- **Verification**: per worklog (`make check`; heights measured in widget tests, not on a phone).
- **Worklog**: [docs/worklog/LOGIN-SHORTEN.md](../worklog/LOGIN-SHORTEN.md)

## App Animations (MOTION-1)

- **Implementation Detail**: Motion tokens (`QdMotion`, `frontend/lib/ui/motion.dart`) and eleven motions in the shared widgets and the customer and courier screens, such as the gliding courier marker and the delivered moment. All of them follow the phone's "remove animations" or "reduce motion" setting. No new package.
- **Commit SHA**: ``79b33a32f8445bf385c2b627b970b0c4735d8aba``
- **Related Commit SHAs**: ``e4d4353f7d1c43b7e6ac4988817bf4ea19ab28d0`` (customer and courier screens)
- **Verification**: per worklog (`make check`, frames looked at; no real phone).
- **Worklog**: [docs/worklog/MOTION-1.md](../worklog/MOTION-1.md)

## The App Decides the Role of a Google or Apple Sign-Up (SOCIAL-ROLE-BY-APP, EMPLOYEES-NO-GOOGLE, ADR-0030, #12)

- **Implementation Detail**: A new Google or Apple account made in Waddify is a customer and one made in Console is an owner with KYC pending, read from `X-App-Client`. Employees makes no account. An existing account signs in with the role it has, and the app shows the wrong-app page when needed. The Employees app then lost its Google button by the owner's decision; the server rules for it stay.
- **Commit SHA**: ``3b0be53d3f531f80d4b320527efaa7f399969ee8``
- **Related Commit SHAs**: ``809fb52e719772a4b0c69626d3eadf779ff00ff6`` (no Google button in Employees), ``56955a0b10ce951c31dc0b8cfe44b2cfa8f91bd0`` (docs)
- **Verification**: per worklog (the whole flow for each app against MongoDB and Redis with a fake provider, `make check`; no real Google sign-in in Console).
- **Worklog**: [docs/worklog/SOCIAL-ROLE-BY-APP.md](../worklog/SOCIAL-ROLE-BY-APP.md), [docs/worklog/EMPLOYEES-NO-GOOGLE.md](../worklog/EMPLOYEES-NO-GOOGLE.md)

## Two-Week Comparison for the Console Overview (CONSOLE-OVERVIEW-1)

- **Implementation Detail**: `GET /admin/overview/trends` in the auth, user and chat services compares the last seven days with the seven before. The services send counts and the console works out the rates. The value of the delivered jobs needs `money.view`. `jobs` has a new index on `created_at`.
- **Commit SHA**: ``25c5ee4cc9dbe113b78e51a5dc18967aa26b9cce``
- **Related Commit SHAs**: ``86133e726fea51e4c40a7b7052287d2fde6ab899`` (a test that failed at random)
- **Verification**: per worklog (`admin_trends_test.go`, `auth_overview_test.go`, `chat_overview_test.go`, `make check`; `tests/e2e` was not run).
- **Worklog**: [docs/worklog/CONSOLE-OVERVIEW-1.md](../worklog/CONSOLE-OVERVIEW-1.md)

## Account and Service Profiles, and Custom Console Roles (CONSOLE-PROFILES-1, ADR-0033)

- **Implementation Detail**: Opening an account or a service in the console shows everything collected about it, and owners, employees and services link to each other. What each level sees and does is one table, `rules` in `shared/infra/reviewerauth/permission.go`. Admins can make a custom role for one task; it starts empty and never holds a critical permission.
- **Commit SHA**: ``8fefba383b94a27bff9ba4a3f64173a2a1c35b4b``
- **Verification**: per worklog (`permission_test.go`, `admin_roles_test.go`, `admin_account_profile_test.go`, `admin_profile_test.go`, the route matrices, `make check`; `tests/e2e` was not run).
- **Worklog**: [docs/worklog/CONSOLE-PROFILES-1.md](../worklog/CONSOLE-PROFILES-1.md)

## Console Staff Levels, Team Page, Ticket Transfer and Approval Requests (CONSOLE-LEVELS-1, CONSOLE-TEAM-1, CONSOLE-TRANSFER-1, CONSOLE-APPROVALS-1, ADR-0033, #16)

- **Implementation Detail**: Every reviewer is `support`, `manager` or `admin`, and the service that owns the data enforces the level (`403 insufficient_role`); one without a level counts as `support`. Payout account details are masked, and an admin reveals them with a reason. Admins add, stop and re-level staff and renew tokens, which expire after 90 days. Managers move a ticket to a colleague. Support can ask for an action above their level, and a notification to everyone, a forced app version and giving admin access take two admins once there are two. The console pages are in `kyc-reviewer-console`, which also got a new design. Production chat follows once the current weft image is pinned.
- **Commit SHA**: ``ca54d6624df47f12e6bd111fe20eb15729f189b0``
- **Related Commit SHAs**: ``ab637da37e222d8772da77ae4b33b51a6503fc66`` (team), ``99cebe16d0274b520a9d321a48b9bc6ec63e6025`` (ticket transfer), ``42695754378df6e82f86bbbcc9dbdeb49de7c0f0`` (approval requests)
- **Verification**: per worklog (level tests per route, `TestApprovals_*`, `TestAdminTransferTicket`, `make check`; `tests/e2e` was not run in these tasks).
- **Worklog**: [docs/worklog/CONSOLE-LEVELS-1.md](../worklog/CONSOLE-LEVELS-1.md), [docs/worklog/CONSOLE-TEAM-1.md](../worklog/CONSOLE-TEAM-1.md), [docs/worklog/CONSOLE-TRANSFER-1.md](../worklog/CONSOLE-TRANSFER-1.md), [docs/worklog/CONSOLE-APPROVALS-1.md](../worklog/CONSOLE-APPROVALS-1.md)

## Sign In with Google and Apple in the Customer App (SOCIAL-SIGN-IN, #12)

- **Implementation Detail**: Android offers Google, iPhone offers Google and Apple. An email that already has a verified customer account is linked to it, and a new customer gives a name and phone once. Accounts without a password confirm sensitive actions by signing in with the provider again. Off until configured: the server answers 503 `social_disabled` and the app shows no buttons. Setup: `docs/DEPLOYMENT.md` Step 9.5 and `frontend/docs/SOCIAL_SIGN_IN.md`.
- **Commit SHA**: ``e79c1ac0b5f0374e4ae8fbc6b6b0a1d4c4e29ffb``
- **Verification**: per worklog (auth-service tests with `-race` and a fake provider; no real Google or Apple sign-in and no native build).
- **Worklog**: [docs/worklog/SOCIAL-SIGN-IN.md](../worklog/SOCIAL-SIGN-IN.md)

## The Address and the Map Pin Are One Thing (ADDR-PIN-LINK, #28)

- **Implementation Detail**: Choosing an address moves the pin and moving the pin writes its address, so the price and the courier's address cannot disagree by accident. Typed text that matches neither cannot be confirmed. When the pin's address cannot be looked up, which is always so without `GOOGLE_MAPS_SERVER_KEY`, the customer types it. A modified app can still send any pair.
- **Commit SHA**: ``c4e1e0a87bbe71e629adb9da9dafaffbf73ebf26``
- **Verification**: per worklog (Flutter tests; no real Google data and no phone).
- **Worklog**: [docs/worklog/ADDR-PIN-LINK.md](../worklog/ADDR-PIN-LINK.md)

## Road Route on the Map with the Remaining Distance (ROUTE-LINE)

- **Implementation Detail**: The customer and courier maps draw the route that the price came from and count down the distance on the phone, with no extra Google request. The points are kept for 7 days. Pin-to-address uses Geocoding v4, and search retries Arabic typed on an English keyboard.
- **Commit SHA**: ``93715e02256d212ba345a62569dae8284f16be35``
- **Verification**: per worklog (tests with and without a key against recorded shapes; no real Google data).
- **Worklog**: [docs/worklog/ROUTE-LINE.md](../worklog/ROUTE-LINE.md)

## Smoother Customer, Courier and Owner Apps (SMOOTH-UX)

- **Implementation Detail**: Ratings, notification actions and chat messages show at once and go back with a retry when the server refuses (`frontend/lib/ui/optimistic.dart`). Orders refresh live, booking keeps its data, and a new offer vibrates. Booking, accepting, delivery and cash still wait for the server.
- **Commit SHA**: ``6587c3fca733e1f7f0456f3a06f4996ae519b759``
- **Verification**: per worklog (1628 Flutter tests; no phone).
- **Worklog**: [docs/worklog/SMOOTH-UX.md](../worklog/SMOOTH-UX.md)

## Sign-In Restored on a New Android Phone, Server Part (RESTORE-SIGN-IN, #63)

- **Implementation Detail**: auth-service can sign a user in with an Android restore key (WebAuthn) under `/api/v1/auth/restore-key/`. The server keeps only the public key, and whatever ends all sessions of a user also deletes the user's keys. The feature is off, and answers 503, until `RESTORE_KEY_RP_ID` and `RESTORE_KEY_ORIGINS` are set. The app part is not built.
- **Commit SHA**: ``853bb1e2ddc73b52edd749098396db824c856c1c``
- **Verification**: per worklog (auth-service tests with a real MongoDB, 15 s fuzzing of the key parser). No real device has produced a key for this server yet.
- **Worklog**: [docs/worklog/RESTORE-SIGN-IN.md](../worklog/RESTORE-SIGN-IN.md)

## In-App Account Deletion (ACCOUNT-DELETE, #61)

- **Implementation Detail**: `DELETE /auth/user` with the password closes the account at once and erases it after 30 days; signing in before that brings it back. It answers 409 `account_deletion_blocked` while there are open jobs, wallet money or an unsettled payout. Jobs and money records are kept without personal fields, and an owner's staff accounts go with the owner. The app has the page under Account > Security for all three roles. The public deletion page is still missing.
- **Commit SHA**: ``2ab94ad9cd742c247eb576f373597fd035e1e3ab``
- **Related Commit SHAs**: ``c04195333fe1fcb79cc5e31876af0eacad370edc`` (app part)
- **Verification**: per worklog (`TestE2E_AccountDelete` against the five services run locally, Flutter suite). The Docker staging stack and a real phone were not tried.
- **Worklog**: [docs/worklog/ACCOUNT-DELETE.md](../worklog/ACCOUNT-DELETE.md)

## Missed Notifications Replayed on Reconnect (SSE-REPLAY, #25)

- **Implementation Detail**: Every `notification` event on the SSE stream has an `id:`. A client that reconnects with `Last-Event-ID` first gets the unread notifications it missed (at most the newest 100), then the live ones. The app remembers the last id and sends it; signing out forgets it.
- **Commit SHA**: ``fd9dda8678f80f05d710f67891902a9ffc311c8b``
- **Related Commit SHAs**: ``38650a2dc9bbcc727d5f0e9828f0960967147313`` (app part)
- **Verification**: per worklog (`services/notification-service/internal/handlers/stream_replay_test.go`, `frontend/test/providers/sse_resume_test.dart`). `tests/e2e` was not run locally.
- **Worklog**: [docs/worklog/SSE-REPLAY.md](../worklog/SSE-REPLAY.md)

## Maps and Address Verification Pass (MAPS-QA)

- **Implementation Detail**: Marker labels reach screen readers, a failed marker image is logged and retried once, and the place picker no longer overflows on a 320x640 screen. Adds contract tests for the geo and quote endpoints and booking flows against a fake Google server.
- **Commit SHA**: ``7d158f3d1ad9565856892d8c7d809b234f4926ae``
- **Verification**: per worklog (`make check`). Not checked on a device or against the live Google APIs.
- **Worklog**: [docs/worklog/MAPS-QA.md](../worklog/MAPS-QA.md)

## Road-Distance Pricing and Server Quote (ROAD-DISTANCE, #49)

- **Implementation Detail**: Trips are priced on the driving distance from Google Routes, with straight-line distance x 1.3 as the fallback. `POST /users/jobs/quote` gives the price before booking from the same function (`services/user-service/internal/handlers/trip_pricing.go`). Jobs store `distance_km`, `duration_min` and `distance_source`. MAPS-NOKEY later changed the case without a key.
- **Commit SHA**: ``2a5b74442ea343604239c890ec1b708540678527``
- **Verification**: per worklog (backend, contract and Flutter tests against fake servers). The live Routes API was not called.
- **Worklog**: [docs/worklog/ROAD-DISTANCE.md](../worklog/ROAD-DISTANCE.md)

## Address Search and Pin-to-Address (ADDR-GEO, #49)

- **Implementation Detail**: user-service proxies Google Places and Geocoding under `/users/geo/autocomplete`, `/users/geo/place` and `/users/geo/reverse`, with per-user rate limits and no server cache. The booking form suggests addresses and fills the address from the pin. Without `GOOGLE_MAPS_SERVER_KEY` the endpoints answer 503 `geo_unavailable` and the customer types the address.
- **Commit SHA**: ``d3440259eac8655aab7fd1739deee942aefceed8``
- **Verification**: per worklog (backend and Flutter tests against a fake Google server). The live APIs were not called.
- **Worklog**: [docs/worklog/ADDR-GEO.md](../worklog/ADDR-GEO.md)

## Google Maps SDK on the Four Map Screens (MAPS-SDK, ADR-0032, #49)

- **Implementation Detail**: `flutter_map` and the OpenStreetMap tiles were replaced by `google_maps_flutter` behind the `AppMap` wrapper in `frontend/lib/core/maps/app_map.dart`. Without a `MAPS_API_KEY` at build time the screens show "Map unavailable".
- **Commit SHA**: ``12111e7c7108291927509ab90c7d22ea60c7dd24``
- **Verification**: per worklog (Flutter suite with a fake map). No native build or device run in the task.
- **Worklog**: [docs/worklog/MAPS-SDK.md](../worklog/MAPS-SDK.md)

## Typed Address Required at Booking, with Building, Floor and Apartment (ADDR-REQUIRED, #6)

- **Implementation Detail**: For apps that send version 2.1.0 or newer, booking without a typed address answers `address_required` or `address_too_short`. Job locations and saved addresses gained optional `building`, `floor` and `apartment`, shown to courier, owner and customer. Older apps are not affected.
- **Commit SHA**: ``d3cf7f5dd9d9e93a5e793c8695705a1ef510cd8b``
- **Verification**: per worklog (backend tests, Flutter suite of 1445 tests, `make check`).
- **Worklog**: [docs/worklog/ADDR-REQUIRED.md](../worklog/ADDR-REQUIRED.md)

## Three Client Apps from One Flutter Codebase (SPLIT-APPS, ADR-0030)

- **Implementation Detail**: Authored [ADR-0030](../adr/0030-three-client-apps-from-one-codebase.md). Added Android product flavors `customer`, `console` and `employees` (application IDs `app.waddify`, `app.waddify.console`, `app.waddify.employees`; names Waddify, Waddify Console, Waddify Employees; per-flavor launcher tiles Ink / Nile / Sun). `AppClient` resolves the app from the `APP_CLIENT` define or the build flavor and stops a mismatched build at start-up; every request sends `X-App-Client`. Sign-in is gated per app with a wrong-app page naming the right app; signup creates a customer in Waddify and an owner in Waddify Console, and Waddify Employees has no signup. Version 3.0.0+1. Nine commits from the ADR (`1d30b70a...`) to the worklog; the flavors commit is cited below. Owner follow-up `a9de01ba...`: app title and notification stream follow `AppClient`.
- **Commit SHA**: ``e5ca93fcf0010c855ccad6942a13997424dc7e1d``
- **Verification**: per worklog (`make check` PASS, `flutter test` 1474 passed, `aapt dump badging` shows the three IDs and labels, a build without `--flavor` fails); owner release build of the console flavor produced `app-<abi>-console-release.apk`; on-device check pending.
- **Worklog**: [docs/worklog/SPLIT-APPS.md](../worklog/SPLIT-APPS.md)

## Waddify Palette, Readex Pro Font and In-App Brand Mark (REBRAND-THEME, ADR-0029)

- **Implementation Detail**: Audited all 47 `gold` / `onGold` / `goldTint` reads and classified them: rating stars moved to a new fixed-meaning `rating` token (unchanged `#FFC107`); actions and old-brand accents follow `gold`, now Waddify Nile (`#0E7C7B`, dark Nile Light `#2FB5B3`); added a `sun` / `onSun` pair. Navy surfaces and text became Ink `#10233F`, the light subtle fill Sand `#F7F6F2`, the dark set was re-derived from Ink; status colours unchanged. Replaced IBM Plex Sans Arabic with bundled Readex Pro (OFL, 4 weights, full Arabic glyph coverage). Added `QdBrandMark` (CustomPainter from `docs/design/waddify/mark.svg`) and put it on the splash and login brand tiles. App version 2.2.0+1. Re-baselined every golden. Two commits: the gold audit and new tokens (`7363bead...`), then the palette, font, mark, version and goldens (cited below).
- **Commit SHA**: ``841a7235f156737a921fe6aa4d1cc4b90140e06d``
- **Verification**: per worklog (`flutter analyze` clean, `flutter test` 1451 passed, `make check` PASS, contrast table, glyph coverage); goldens spot-checked by eye in review; on-device check pending.
- **Worklog**: [docs/worklog/REBRAND-THEME.md](../worklog/REBRAND-THEME.md)

## Waddify Launcher Icons, Notification Icon and Splash (REBRAND-ICON, ADR-0029)

- **Implementation Detail**: Rendered the Waddify mark (`docs/design/waddify/`) with `rsvg-convert` into the Android adaptive icon (Ink background colour, vector foreground, monochrome layer for themed icons) plus legacy `ic_launcher.png` per density, a white-silhouette notification icon (`ic_stat_notification.xml`), all iOS `AppIcon.appiconset` sizes (1024 px without alpha), and the splash (Ink background, centred white mark) for Android and iOS `LaunchImage`. Resource names unchanged, no new packages. Three commits: Android icons (cited below), iOS icons (`d306ba12...`), splash (`a2232ef6...`).
- **Commit SHA**: ``d4c2609121bd75fdfbadda3cf749ea19396bc606``
- **Verification**: per worklog (`file` sizes for every PNG, `flutter build apk --debug` PASS, `make check` PASS); on-device check unverified.
- **Worklog**: [docs/worklog/REBRAND-ICON.md](../worklog/REBRAND-ICON.md)

## Waddify Brand Name in App and Server Text (REBRAND-NAME, ADR-0029)

- **Implementation Detail**: Replaced "Quick Delivery" / "كويك ديليفري" with Waddify / ودّيفاي in the six ARB keys that name the brand (`otpFooterBrand`, `updBody`, `courBlockedPaused`, `ownPlanPendingNote`, `ownPlanChangeBody`, `ownPlanUpgradeBody`), `MaterialApp.title`, the app-name constant value, the gallery brand text, Android `android:label`, iOS `CFBundleDisplayName` / `CFBundleName`, the api-gateway version-gate message and the OTP email subject (with tests). Re-baselined the 10 goldens that show the name. Internal identifiers (`quickDeliveryAppName`, User-Agent `QuickDeliveryApp/1.0`, `Qd` prefix, bundle IDs) unchanged. Two commits: app strings, platform labels and goldens (cited below), server strings (`2c1054b6...`).
- **Commit SHA**: ``7c396601bd9c9ba9df6d4ff8d366008d72d734f8``
- **Verification**: per worklog (`flutter analyze` clean, `flutter test` 1445 passed, `make check` PASS for both services, contracts, docgen and frontend).
- **Worklog**: [docs/worklog/REBRAND-NAME.md](../worklog/REBRAND-NAME.md)

## Structured Notification Data Rendering & In-App Admin Announcements (FE-NOTIF-RENDER)

- **Implementation Detail**: Migrated in-app notification rendering from fragile regex body parsing to structured payload resolution (`texts[lang]`, `params['deep_link']`, `params['ticket_id']`, `params['variant']`). Added megaphone badge and localized `AnnouncementDetailSheet` for admin announcements without usable links, and updated push routing rules in `frontend/docs/PUSH.md`.
- **Commit SHA**: ``a120d845b53c03fad93c775795d0e19111158a73``
- **Verification**: per worklog (all unit and widget tests pass: structured links, announcement sheet, and push tap routing).
- **Worklog**: [docs/worklog/FE-NOTIF-RENDER.md](../worklog/FE-NOTIF-RENDER.md)

## Operations & Reviewer Console API Endpoints (ADMIN-API, ADMIN-API-FIX)

- **Implementation Detail**: Implemented complete reviewer console operations backend across microservices: `GET /admin/overview` aggregation, `GET /admin/jobs` multi-field search and unmasked detail, admin job cancellation and stuck COD completion (`POST /admin/jobs/{id}/complete-stuck-cod`), services moderation (hide/unhide/photo removal), subscriptions queue (`pending_payment`), merged audit log viewer, and admin announcements push fan-out (`POST /admin/notifications/send`). Documented in `docs/api/ADMIN_API.md`.
- **Commit SHA**: ``2263a51628b4e5d99bb5f8f42b9051c0b7ac6b8d``
- **Verification**: per worklog (comprehensive E2E test suite `TestE2E_AdminConsoleEndpoints` PASS).
- **Worklog**: [docs/worklog/ADMIN-API.md](../worklog/ADMIN-API.md)

## Android FCM Push Notification Client Integration & Local Channel Sync (PUSH-FCM)

- **Implementation Detail**: Integrated Firebase Cloud Messaging (`firebase_core 4.15.0`, `firebase_messaging 16.7.0`) and `flutter_local_notifications 22.3.1` in the Flutter app. Created notification channel `qd_default` with localized names ("Order updates" / "تحديثات الطلبات"). Added in-app permission prompt sheet, account settings notification toggle, and foreground push presentation. Documented architecture in `frontend/docs/PUSH.md`.
- **Commit SHA**: ``b40726f59f53ab60962bc0d4a39370681c7da4bb``
- **Verification**: per worklog (widget and unit tests pass with mocked method channels, clean analyze).
- **Worklog**: [docs/worklog/PUSH-FCM.md](../worklog/PUSH-FCM.md)

## FCM HTTP v1 OAuth2 Push Delivery in Notification Service (PUSH-BE)

- **Implementation Detail**: Implemented FCM HTTP v1 REST delivery in `services/notification-service` using standard library RFC 7523 JWT-bearer token minting (`services/notification-service/internal/fcm/token.go`, `services/notification-service/internal/fcm/fcm.go`) without external dependencies. Added in-memory OAuth2 token caching with refresh, retry with backoff on 429/5xx, safe stale token detection, and high-priority Android notifications (`channel_id: "qd_default"`).
- **Commit SHA**: ``ccdee0ab3364121fd2b93ba35fe6398af07dcb53``
- **Verification**: per worklog (`TestPushBE_NotificationServiceDeliversViaFCMOAuth` PASS, unit tests green).
- **Worklog**: [docs/worklog/PUSH-BE.md](../worklog/PUSH-BE.md)

## Frontend Integration of Service Photos, Saved Addresses & Error Code Handling (FE-BE-GAPS)

- **Implementation Detail**: Integrated backend capabilities in Flutter client: implemented `ServicePhotoScope` and `ServicePhotoStore` with in-memory caching and multipart upload, customer saved address management in place pickers, rune-length counters (`QdTextField.maxRunes`), server error code translation (`frontend/lib/features/customer/booking_rules.dart`, `frontend/lib/features/courier/courier_rules.dart`), and push notification tap routing (`frontend/lib/features/account/notifications/push_tap_handler.dart`).
- **Commit SHA**: ``a5b3667066e96ef4f0437a1cf3cce3c2863d2248``
- **Verification**: per worklog (`flutter test` PASS across 1,287 tests, `flutter analyze` clean).
- **Worklog**: [docs/worklog/FE-BE-GAPS.md](../worklog/FE-BE-GAPS.md)

## Backend Endpoints for Redesign A: Saved Addresses, Service Photos & KYE (USER-AUTH-BE)

- **Implementation Detail**: Built supporting backend endpoints required by the mobile redesign: customer saved addresses profile management in `services/auth-service/internal/handlers/auth.go` (`GET /auth/user`, `PUT /auth/user`, `PATCH /auth/user` with `saved_addresses`), service photo upload and retrieval in `services/user-service/internal/handlers/handlers.go` (`GET /users/services/photo`, `POST /users/services/photo`, `POST /users/services/photo/upload`), and employee KYE verification document upload handlers in `auth-service`.
- **Commit SHA**: ``fd40b1112b482a34912ebf99f31e6ac9740ad50a``
- **Verification**: per worklog (`TestE2E_UserAuthBEGaps` PASS, unit tests green across auth and user services).
- **Worklog**: [docs/worklog/USER-AUTH-BE.md](../worklog/USER-AUTH-BE.md)

## Consume Job Model V2 in Flutter Frontend: Recipient, Package & Address (FE-V2-CONSUME)

- **Implementation Detail**: Wired ADR-0028 V2 fields into customer booking and order detail screens: added recipient contact information ("Who receives it?"), package size/fragility options, structured street address text inputs with character limiters (`frontend/lib/features/account/saved_address_rules.dart`), and direct call/map actions via `url_launcher 6.3.2`.
- **Commit SHA**: ``758f01b4143e02ba6172409559dfa70449c64495``
- **Verification**: per worklog (widget tests verify client field validation and server 400 error mapping).
- **Worklog**: [docs/worklog/FE-V2-CONSUME.md](../worklog/FE-V2-CONSUME.md)

## Courier Application Shell: Offers, Active Job & My Jobs on Redesign A (FE-COURIER)

- **Implementation Detail**: Built the complete courier mobile experience on Redesign A (`frontend/lib/features/courier/`). Implemented `CourierShell`, incoming dispatch offer sheet with countdown ticker, active job progress view (pickup verification, cash-on-delivery collection), price negotiation responses, job history list (`frontend/lib/features/courier/jobs_page.dart`), and suspended/paused account gate.
- **Commit SHA**: ``8cdabeb693d55662bd5646009b4cc89f2c5ec98f``
- **Verification**: per worklog (all courier widget and golden tests pass, state transitions verified).
- **Worklog**: [docs/worklog/FE-COURIER.md](../worklog/FE-COURIER.md)

## Owner Service Setup, Fleet Map, Activity Log, Verification & Account (FE-OWNER-2, FE-OWNER-2b)

- **Implementation Detail**: Completed tenant owner management suite on Redesign A. Implemented `ServiceSetupPage` with photo upload, `FleetMapPage` for real-time courier tracking on OpenStreetMap, `ActivityLogPage` with categorized audit events, shared `VerificationPage` for KYB/KYE document uploads, and owner `AccountPage` with read-only wallet and plan upgrade request ceremony.
- **Commit SHA**: ``0fa4b130b7528934a8e81de7915ad16287e5cc08``
- **Verification**: per worklog (32 golden tests pass, widget tests pass, `flutter analyze` 0 issues).
- **Worklog**: [docs/worklog/FE-OWNER-2b.md](../worklog/FE-OWNER-2b.md)

## Job Model V2 Backend Support: Sub-Status, Recipient & Address Fields (JOB-V2-BE, ADR-0028)

- **Implementation Detail**: Implemented backend Job Model V2 domain logic in `services/user-service` per ADR-0028. Added fields `SubStatus`, `StatusHistory` with atomic transitions, `Recipient` (name, unmasked phone window during active job), `PackageDetails` (size, weight, fragile), and structured addresses with street lines and landmark notes.
- **Commit SHA**: ``10b1855c8fa15cd2a1c87b7c47143281a6df40aa``
- **Verification**: per worklog (unit and E2E tests `TestE2E_JobModelV2_CODPickupAndPhoneWindow` PASS).
- **Worklog**: [docs/worklog/JOB-V2-BE.md](../worklog/JOB-V2-BE.md)

## Owner Daily Workflow Shell: Today, Orders & Team on Redesign A (FE-OWNER-1)

- **Implementation Detail**: Implemented tenant owner core operations on Redesign A (`frontend/lib/features/owner/`). Built `OwnerShell`, `TodayPage` (active orders, revenue summary, quick stats), `OrdersPage` with status filters, order detail inspector, and `TeamPage` for courier roster management, active status toggling, and courier onboarding.
- **Commit SHA**: ``706d8f05ef1b8fd9a61872b8a813a8244f7d5979``
- **Verification**: per worklog (widget and golden test suites pass for Today, Orders, and Team tabs).
- **Worklog**: [docs/worklog/FE-OWNER-1.md](../worklog/FE-OWNER-1.md)

## Auth Gate, Launch Splash, Account & Support on Redesign A (FE-AUTH-ACCOUNT)

- **Implementation Detail**: Migrated authentication, account settings, support tickets, and notifications to Redesign A (`frontend/lib/features/auth/`, `frontend/lib/features/account/`). Implemented `AuthGate` with session restore splash, 2FA toggle, password reset with verification codes, support ticket creation with context IDs, and universal notification inbox with role-based routing.
- **Commit SHA**: ``11475037d9b2196e9ceafa5d703e5bc22a36e293``
- **Verification**: per worklog (`flutter test` PASS across auth, account, and support suites, 24 goldens verified).
- **Worklog**: [docs/worklog/FE-AUTH-ACCOUNT.md](../worklog/FE-AUTH-ACCOUNT.md)

## Customer Order Detail, Timeline & Post-Booking Actions on Redesign A (FE-CUST-2)

- **Implementation Detail**: Implemented customer order tracking on Redesign A (`frontend/lib/features/customer/order/order_detail_page.dart`). Added visual phase timeline (searching, proposed, active, completed, closed), courier call actions, live chat navigation, counter-offer response cards, and post-delivery blind rating submission.
- **Commit SHA**: ``125c8e5421d81675d0884c34e83f4f107def404d``
- **Verification**: per worklog (widget tests for all 5 order lifecycle phases pass, golden tests pass).
- **Worklog**: [docs/worklog/FE-CUST-2.md](../worklog/FE-CUST-2.md)

## Customer Booking Flow & Marketplace Shell on Redesign A (FE-CUST-1)

- **Implementation Detail**: Built the redesigned customer shell (`frontend/lib/features/customer/customer_shell.dart`), marketplace directory (`frontend/lib/features/customer/market_page.dart`), and booking dialog on top of Design System A. Added location picker with interactive pin placement and landmark notes, category filtering (Delivery, Ride, Shipping), and price calculation before booking confirmation.
- **Commit SHA**: ``9778326e4747b2b741f124a7358bc619cfdb2cf0``
- **Verification**: per worklog (customer booking widget and golden tests pass, `flutter analyze` clean).
- **Worklog**: [docs/worklog/FE-CUST-1.md](../worklog/FE-CUST-1.md)

## Redesign A Design System: Tokens, Components & UI Kit (FE-DS)

- **Implementation Detail**: Built the foundational Design System A in `frontend/lib/ui/`, establishing canonical tokens (`frontend/lib/ui/tokens.dart`), light/dark themes (`frontend/lib/ui/qd_theme.dart`), and reusable primitives (`QdButton`, `QdCard`, `QdTextField`, `QdBadge`). Added a debug-only interactive gallery at route `/qd-gallery` (`frontend/lib/ui/gallery/qd_gallery_screen.dart`) for visual verification of components across states.
- **Commit SHA**: ``20bc2532731cede9cbb3605f9a621b898c2f0149``
- **Verification**: per worklog (`flutter test` PASS across design system component tests, `flutter analyze` 0 issues).
- **Worklog**: [docs/worklog/FE-DS.md](../worklog/FE-DS.md)

## Employee Propose-a-Price (ADR-0006 ProposePrice, Employee Side)

- **Implementation Detail**: Closed the other deferred half of the employee pricing UI: the employee can now INITIATE the one-shot fare proposal (previously only respond). Backend `ProposePrice` (`POST /users/jobs/propose-price`) needed no changes — verified it already branches `proposerRole = "employee"` for the assigned employee, that fresh transport jobs sit in `awaiting_price_response` with `SuggestedPrice` and nil proposal (so `ProposedPrice == null` is exactly the propose state), and that the one-shot/no-re-propose constraint is structural (store CAS filter on `proposed_price: nil` + terminal `cancelled` decline path — left untouched, confirmed as-is). Frontend: new `EmployeeJobsProvider.proposePrice` (`frontend/lib/providers/employee_jobs_provider.dart`) mirroring `MarketplaceProvider.proposePrice`'s exact shape (`job_id`, `proposed_price`, `requester_token` via `ApiClient.proposePrice` — same endpoint, no second path), replacing the local entry with the server job plus `lastErrorStatusCode` (S5). `employee_jobs_screen.dart` gates three mutually exclusive states off `proposedPrice`/`proposedBy` (structural if/else — never both): propose form (new `employee_price_propose_panel_`, same 50–150% client bounds + inline `enterValidNumberError`/`priceRangeError` + responsive 340bp layout as the customer counter-offer form, new `employeeProposePriceTitle/Body` EN + Egyptian-AR) vs the existing respond panel (other party's proposal, byte-identical) vs a waiting countdown with no actions (own proposal — backend 400s self-responses; the customer already rendered `ProposedBy == "employee"` as its waiting case, so zero customer changes). Error matrix traced from the handler (no string-branching — copy decided from refreshed domain state): client bounds inline; 429 verbatim lockout with no retry and no refresh; 400/409 refresh-then-decide (other's proposal → `employeeProposalRacedError` notice above the converged respond actions with no retry; terminal/gone → `jobStateChangedError`; still-clean → bounds fallback); 404 refresh + friendly notFound; else friendly. Success flips the card to the waiting panel with `employeeProposeSuccessMsg`. No color-token changes (`AppColors` only); no shared-widget changes; no backend diff. Docs: `AI_CONTEXT.md` Issue-1 propose follow-up, `docs/frontend/STATUS.md` Phase-11 entry, ADR-0006 proposal appendix (decision text preserved).
- **Commits**: frontend ``3283381d9e85173c3fb76d3753888158bce7e734`` (no backend commit — handler/store verified sufficient as-is).
- **Verification**: `dart format --set-exit-if-changed lib/ test/` clean, `flutter analyze` (No issues found!), `gofmt -l .` empty, `make docs-check` exit 0. Tests: 10 new widget cases in `frontend/test/employee_jobs_screen_test.dart` (propose visibility + respond absence, out-of-range bounds error with no API call, non-numeric error, success propose→waiting + snackbar with exact provider args, 409 race incl. raced notice + converged respond panel + accept-chain clearing to Complete, terminal-400 card drop, bounds-fallback-400 with retry, 429 verbatim with no retry, 403 friendly, three-state mutual exclusivity across three fixtures) + 2 provider cases in `frontend/test/employee_jobs_provider_test.dart` (request shape + local proposal store, 400 rethrow + stored status), full `flutter test` 754/754 pass (was 742 + 12 new), goldens byte-identical (fixtures render no new-panel layout in the golden harness).

## Employee Live Trip Map, Customer Dropoff Marker & Booking Location Confirm

- **Implementation Detail**: Three map/location items on the existing live-map infrastructure (no new mechanics, backend untouched throughout). (1) Booking "Use My Location" fix (`frontend/lib/screens/customer_marketplace_screen.dart`): `_useCurrentLocationForPickup` fetched GPS and silently set pickup state with zero visual feedback — it now opens the SAME `LocationPickerDialog` confirm flow as manual placement, pre-centered on the fix (visible pin to verify/drag, note field, explicit Confirm; current-location is a faster start, not a silent bypass), plus an `_isFetchingCurrentLocation` busy lock; permission-denied/error snackbars unchanged. Destination side verified picker-only by construction (no silent entry existed), so the fix is pickup-only. (2) Customer dropoff marker (`frontend/lib/screens/customer_job_map_screen.dart`, `frontend/lib/providers/map_tracking_provider.dart`): the live map never rendered the trip end — provider hydrates `customerJobDestination` from `job.destination` (cleared on reset/teardown), screen renders `_createDropoffMarker` (amber `secondary` + `location_on` pin vs navy pickup + flag; new `mapDropoffBadge` EN + Egyptian-AR). (3) Employee live map (new `frontend/lib/screens/employee_job_map_screen.dart` mirroring the customer marker/layer pattern): navy pickup + amber dropoff + green on-device "you" marker via `GeolocatorPlatform.getPositionStream` (no backend round-trip, injectable for tests); declarative `initialCameraFit` autofit on open (maxZoom-guarded), one refit on first GPS fix, target-button refit on demand; bottom sheet with Option C note-primary addresses via new `JobLocation.addressSummary()` (coords fallback, not-set fallback for null destination); denied/error permission states render banners, never a silent empty map. Every employee job card gains an explicit `View Live Map` entry (`employee_live_map_button_${job.id}`, mirrors `open_map_tracking_button`); the static `JobLocationMiniMap` stays as the in-card preview. Tokens frozen (`AppColors` only); no shared-widget changes; no new colors.
- **Commits**: booking confirm ``9bbfc83014acd685605bfe3d896eae357efe7d2d``, customer dropoff ``023db8d6707673c1fbfd5304963e4738ff747434``, employee map ``3b95f1c6a6c9e4f78d31ed121fa78426174aa682`` (no backend commits — no handler changes needed anywhere).
- **Verification**: `dart format --set-exit-if-changed lib/ test/` clean, `flutter analyze` (No issues found!), `gofmt -l .` empty, `make docs-check` exit 0. Tests: booking pre-centered-dialog + no-silent-apply + confirm-applies + permission-denied parity (`customer_marketplace_screen_test.dart` 15/15); dropoff renders/distinct/absent + hydrate stores/tolerates-null (`map_tracking_test.dart` 17/17); 3 `addressSummary` units + 4 employee-map widget cases (3 markers + addresses, stream-update rebuild, denied degradation, null-destination fallback) + card-to-map navigation (new `employee_job_map_screen_test.dart`, shared `test/helpers/stub_tile_http.dart` serving valid tile bytes — sandbox 400s otherwise escape tile handling on camera moves and fail teardown); full `flutter test` 742/742 pass. Goldens: 6 employee baselines regenerated for the intended card button (diff reviewed: button region only; local Flutter matches the CI pin); customer-map goldens byte-identical (fixtures carry no destination).

## Actionable Employee Fare-Proposal Panel (ADR-0006 RespondPrice, Employee Side)

- **Implementation Detail**: Closed the deferred follow-up from the Issue-1 fare-pending panel pass (which shipped display-only with the negotiation UI explicitly deferred): the employee can now act on a price offer. Backend `RespondPrice` (`POST /users/jobs/respond-price`, `services/user-service/internal/handlers/jobs_handlers.go`) needed no changes — verified it already accepts role `employee` (`resolveTokenWithRole(requesterToken, "employee", "user", "customer")`), authorizes only the assigned customer/employee, accepts decision `accept`/`decline`, and is rate-limited. Frontend: new `EmployeeJobsProvider.respondPrice` (`frontend/lib/providers/employee_jobs_provider.dart`) mirroring `MarketplaceProvider.respondPrice`'s exact request shape (`job_id`, `decision`, `requester_token` via `ApiClient.respondPrice` — same endpoint, no second provider path), replacing the local entry with the server-returned job plus `lastErrorStatusCode` (S5 stored-error discrimination). `employee_jobs_screen.dart` pending panel (`employee_price_pending_panel_${job.id}`) gains Accept (`PrimaryButton` routed through `ConfirmActionDialog` per Rule 8 — a price accept is a financial commitment like the S7 subscription ceremony; new `employeePriceAcceptConfirmTitle/Message` keys EN + Egyptian-AR via `gen-l10n`) / Decline (outlined `SecondaryButton`, immediate, matching the customer proposal-response and dispatch-offer precedents). Decline behavior traced from backend, not assumed: terminal `cancelled` with reason `price_disagreement` via CAS `UpdateJobCancellation` (no `advanceCascade`, no redispatch — ADR-0006 Q2), so the card drops from the assigned list and the customer must rebook; accept flips to `active` (panel unmounts, Complete Job button appears). Expired offers disable both actions client-side (`employee_price_expiry_${job.id}` keeps the existing expired copy; races still 400 `proposal_expired` server-side). Errors render in a per-job `ThemedErrorBanner` (`employee_price_error_${job.id}`): 429 surfaces the verbatim server lockout text with no retry (retries extend the lockout), 409 maps to the shared `jobStateChangedError` copy with auto-refresh, 400 surfaces the curated server text. No color-token changes (`AppColors` only); no shared-widget changes. Docs: `AI_CONTEXT.md` Issue-1 follow-up, `docs/frontend/STATUS.md` Phase-11 entry, ADR-0006 implementation note appended (decision text preserved; employee `ProposePrice` initiation stays unwired/out of scope).
- **Commits**: frontend ``c6f8c22447f3d3ff7a52e0586ed693c9fb1fa8c6`` (no backend commit — handler verified sufficient as-is).
- **Verification**: `dart format --set-exit-if-changed lib/` clean, `flutter analyze` (No issues found!), 5 new widget cases in `frontend/test/employee_jobs_screen_test.dart` (accept confirm→active + Complete appears + accepted snackbar, decline immediate + card drops + declined notice, expired disables both actions with zero API calls, 403 friendly banner with retry, 429 verbatim lockout with no retry) + 3 new provider cases in `frontend/test/employee_jobs_provider_test.dart` (accept request-shape + local activation, decline cancelled/`price_disagreement`, 429 rethrow + stored status code), full `flutter test` 728/728 pass, 2 employee goldens byte-identical (fixtures carry no awaiting-price jobs).

## Customer/Owner-Typed Landmark Notes on Job Locations (Option C)

- **Implementation Detail**: Net-new optional free-text landmark note carried on locations end-to-end so humans stop reading raw coordinates. Backend (`610e0da...`): `Location.AddressNote` (`address_note`, omitempty both tags) + `MaxAddressNoteLength = 500`; `TrackJob` trims both locations' notes and rejects over-long ones with field-specific 400 `address_note_too_long` before any employee/KYC/escrow work (no format validation — landmark descriptions like "beside Ahmed's kiosk", not formal addresses). Job construction copies whole `Location` structs so the note flows automatically; serialization is struct-tag-driven so every fetch path (owner/customer/employee) returns it with zero per-endpoint edits. No ADR: passive display string below this repo's ADR bar (no transitions, auth, or money semantics — same class as `CreateServiceRequest.Address` and the `Destination` field, both shipless of ADRs); Option B/Nominatim stays separately undecided. Frontend (`9af4135...`): `JobLocation.addressNote` (+ fromJson trim/toJson omitempty); `LocationPickerDialog` gains an opt-in note field (`addressLabel/Hint/initialAddressNote/onAddressNoteChanged`, 500-cap mirroring backend, existing no-label call sites byte-identical); booking dialog captures pickup+destination notes, shows typed notes in place of raw coordinates, falls back to `JobLocationMiniMap` + an add-note affordance when absent, and unifies its three location buttons to outlined `SecondaryButton`s (was 2× raw `TextButton.icon` + 1× `OutlinedButton.icon`); `bookJob` takes optional note params (keys sent only when non-empty) incl. the `job_status_screen` re-book path; employee cards render the note as the primary destination label with the mini-map alongside (`JobLocationMiniMap.label`), mini-map-only when absent; `job_status_screen` shows the note under its destination label. Palette untouched; no new colors.
- **Commits**: backend ``610e0da8643a5ba6e5aab0c09fd42f1b95522a30``, frontend ``9af4135054b87c8b6a610633cf896b1a75f6e13f`` (no ADR — explicitly deemed unnecessary, reasoning above).
- **Verification**: backend — 3 new cases in `address_note_test.go` (trimmed round-trip incl. store read, over-long 400 with no record, absent-notes omitted-shape parity) against real mongo; full `user-service` module suite green (`go build/vet/test`, `gofmt` clean). Frontend — picker field cases (hidden without label, typing→callback, 500 cap declared, empty submit), `bookJob` payload cases (trimmed notes sent, blanks omitted), booking-flow cases (note picker→confirmation→payload; mini-map + affordance without note), employee note-primary case; `dart format`/`flutter analyze` clean, full `flutter test` green via pre-push gate, goldens byte-identical (fixtures carry no notes; booking dialog closed in goldens).

## Employee Cancellation-Request Workflow (ADR-0027)

- **Implementation Detail**: BREAKING change to the employee's cancel capability shipped in the prior "employee/customer cancel" task: direct employee cancellation is superseded — `POST /users/jobs/cancel` no longer accepts the employee role (owner/customer paths byte-identical), and employees now submit approval requests instead. Backend (`89ef850...`): `POST /users/jobs/request-cancellation` (assigned employee, `active`/`awaiting_price_response`, same reason validation; `CancellationRequest*` model fields; `Status` untouched; `CustomerJobResponse` deliberately field-free so customers see zero difference) + `POST /users/jobs/respond-cancellation` (owner only, `accept`/`decline`; CAS filter-on-`pending` with an explicit already-expired 409 no-op for late responses). Accept executes through a `CancelJob`-factored shared function (refund/escrow, reason, locks, audit — verified identical responses via the untouched existing `CancelJob` test suite); reject persists a queryable `rejected` outcome. 15-minute lazy expiry (`checkLazyCancellationRequestExpiry`, same sites as the price version) unassigns + re-dispatches via the real `advanceCascade` without cancelling the trip; escrow at expiry uses wallet-only `RollbackEscrow` + `locked_escrow_amount` zeroing (a later `CancelJob` would otherwise double-refund). Frontend (`3f4f4ed...`): `EmployeeJobsProvider.requestCancellation` (old `cancelJob` removed), `CancelJobDialog` optional request-copy params (defaults preserve legacy), pending/rejected banners + button gating on the employee card, owner dashboard pending block with reason + approve/decline (`OwnerProvider.respondCancellation`, 409-expired shown as raw server text). `APPLICATION_MAP.md` regenerated with curated rows.
- **Commits**: backend ``89ef8503ed873e39f64a58b30ce44f75d17fbbac``, frontend ``3f4f4ed43028e334b9d7b985c97a1d85e0ecd529`` (ADR itself: ``34aa75e08c64904647ba5f75c26f4fd79c657fd3``).
- **Verification**: backend — 8 new cases in `cancellation_request_test.go` (incl. wallet-record escrow proofs) + stale 403→401 assertion updated; full `user-service` module suite green. Frontend — B1 group rewritten (request-not-cancel, pending/rejected states) + new `owner_cancellation_respond_test.dart` (4 cases incl. late-response surfacing); `dart format`/`flutter analyze` clean, full `flutter test` 607/607 pass, 6 employee goldens regenerated for the button copy (customer/owner goldens unchanged). Push note: two `make push` attempts failed in the pre-push gate — once on a REAL caught regression (the stale 403 assertion above) and once on transient mongo pool pressure against an unrelated, in-isolation-green test — before the final green push.

## Two-Phase Password Reset (ADR-0026)

- **Implementation Detail**: Split the single-shot reset (`POST /auth/reset-password` taking `{email, otp, new_password}` + one all-at-once screen) into verify-code then set-password. Backend (`ccddf4e...`): new `POST /auth/reset-password/verify-code` (`{email, otp}` → the existing, untouched, race-safe `store.VerifyOTP`; success returns only `{"status","message"}`, never a token/session/user); `ResetPasswordRequest` drops `otp` and `ResetPassword` enforces stored `otp_verified==true` + unpassed `otp_expires_at` (deadline inherited from send time, documented in the ADR; the old distinguishable 404 branch is gone — all three failure causes share one generic 401). Direct contract change, no versioning (same-repo frontend+backend, no external consumers). Non-goals honored: `ForgotPassword` issuance, expiry duration, code generation, and `store.VerifyOTP` all untouched; `APPLICATION_MAP.md` regenerated with the endpoint curated into `KnownEndpoints`. Frontend (`4c9e213...`): `ForgotPasswordScreen` is email-only (keeps class/route name; unused `forgotPasswordSubtitle` key kept for history); new `reset_password_otp_screen.dart` (OTP verify via new `AuthProvider.verifyResetCode`; dev-OTP banner/auto-fill moved here; 429 surfaces the server lockout text incl. wait time via new `AuthProvider.lastErrorStatusCode`; resend reuses `forgotPassword`) and `reset_password_new_screen.dart` (code-less `resetPassword(email, newPassword)`; 401 → restart-from-email message, other errors raw with retry); 4 new ARB keys EN+Egyptian-AR (`gen-l10n`), existing `otpSubmitButton`/`otpSubtitle` reused, no visual redesign. `docs/frontend/STATUS.md` indexes the new screens and marks the old single-screen entry superseded.
- **Commits**: backend ``ccddf4e24b406d09c28d33e769c469c00a0d6659``, frontend ``4c9e2131c0e504f5051a67f764a68640787e7ab4`` (ADR itself: ``e320c85da59d841b1560cf36c25eb01714bf0124``).
- **Verification**: backend — 10 new cases in `reset_password_verify_code_test.go` + 6 existing `TestResetPassword_*` reworked to the two-phase flow; full `auth-service` module suite green (`go build/vet/test`, `gofmt` clean). Frontend — rewritten `forgot_password_screen_test.dart` (6 flow cases incl. a full 1→2→3→login run asserting the reset body carries no `otp` key) + `auth_provider_test.dart` round-trip extended; `dart format`/`flutter analyze` clean, full `flutter test` 600/600 pass, 2 forgot-password goldens regenerated for the intentional restructure.

## Job Cancellation for Employee Cards + Customer List Cards

- **Implementation Detail**: Backend `CancelJob` (`POST /users/jobs/cancel`, roles owner/employee/user/customer + mandatory non-empty reason) needed no changes — verified against `services/user-service/internal/handlers/jobs_handlers.go`, handler file untouched. (B1, net-new capability) New `EmployeeJobsProvider.cancelJob` (`frontend/lib/providers/employee_jobs_provider.dart`, mirroring `MarketplaceProvider.cancelJob`/`OwnerProvider.cancelJob` shape: POST `job_id` + `reason` + employee auth token, 400 on empty reason, local entry marked `cancelled` with the reason and full field preservation incl. `destination`) + a full-width Cancel button on the employee active-job card (`_buildJobCard` in `employee_jobs_screen.dart`) opening the generic `CancelJobDialog.show(...)` reused as-is (not forked, not rewritten). Eligibility reuses that screen's existing assigned-jobs rule (`status != completed && != cancelled`) — judgment call, stated explicitly: ACTIVE already-in-transit jobs ARE employee-cancellable (an employee may need to bail mid-trip; the mandatory reason is exactly what is recorded for accountability); the backend remains the final enforcer if a narrower rule is wanted later. Success messaging mirrors `job_status_screen`'s existing COD vs non-COD escrow-refund pattern (same l10n keys `ownerHomeJobCancelled`/`ownerHomeJobCancelledEscrowRefunded`) + assigned-list refresh. (B2, UX/reachability improvement on the already-existing customer capability — cancel itself is NOT new for customers) Same Cancel button + dialog wiring directly on `customer_jobs_screen.dart`'s job card, reusing the existing `MarketplaceProvider.cancelJob` (no second provider method), with `job_status_screen`'s exact eligibility (`isPending || isPendingDispatch`) so the list card and the detail screen never disagree. `job_status_screen`'s own cancel button was KEPT (list entry is additive quick access; the detail screen keeps its context and remains covered by the pre-existing `job_cancellation_test.dart` suite). Tapping the list-card Cancel button opens only the dialog, never the card's `JobStatusScreen` navigation. No shared-widget change (nothing under `frontend/lib/widgets/` touched).
- **Commit SHA**: ``7a98308c09e6ed5d45b7a5c01c25dd7edbf15256``
- **Verification**: `dart format --set-exit-if-changed lib/` clean, `flutter analyze` (No issues found!), 6 new cases in `frontend/test/job_cancel_buttons_test.dart` (B1 button visible/enabled only when eligible + absent for completed/cancelled, B2 parity visibility incl. active excluded, dialog opens on tap without navigating to the detail screen, successful confirm triggers provider cancel + list refresh on both sides with the success snackbar, no-disabled-state regression), full `flutter test` 591/591 pass (was 585 + 6 new). Only the 6 employee goldens regenerated for the new button; customer goldens unchanged (fixtures render no eligible jobs).

## OTP Email Security Disclaimer (Resend Dispatcher)

- **Implementation Detail**: Copy-only extension in `services/auth-service/internal/otp/resend_dispatcher.go` (`Dispatch`): both `Html` (as a second `<p>`) and `Text` bodies now append "If you did not request this code, you can safely ignore this email — no account changes will be made." after the existing code/expiry sentence. EN-only by precedent — the OTP Subject/Html/Text were already EN-only and no Arabic copy exists anywhere in the auth-service OTP path. Subject, From, 5-minute expiry, and dispatch/error-handling logic untouched; the existing `html.EscapeString(codeClean)` sanitization pattern is kept and no new interpolation was introduced (the disclaimer is static text).
- **Commit SHA**: ``b5be5510b8ffde55ad9e3a0e9b5417da5432500c``
- **Verification**: `TestResendDispatcher_Dispatch_Success` extended with disclaimer-substring assertions for both Html and Text alongside the pre-existing code assertions (nothing replaced). `gofmt -l` clean, `go build ./...` / `go vet ./...` clean, full `auth-service` module `go test ./...` green (all packages ok, incl. handlers 25.2s suite).

## OTP Screen Visual Redesign (Logo + Professional Footer)

- **Implementation Detail**:
  - **Logo (`frontend/lib/screens/otp_screen.dart`)**: Centered Quick Delivery brand mark (`SvgPicture.asset('assets/branding/qd_logo.svg')`, `Key('otp_qd_logo')`, 72x72 with semantics label) rendered above the verification card on the screen's main content column. Uses the already-committed `frontend/assets/branding/qd_logo.svg` asset — a search of the local machine's Documents/Downloads/Pictures folders found no newer/different QD logo image file, so nothing was overwritten. Required adding the `flutter_svg: ^2.3.0` dependency and declaring the asset in `frontend/pubspec.yaml` (previously only `assets/fonts/` was declared).
  - **Footer**: Non-interactive professional footer (`Key('otp_screen_footer')`) below the card: company name line ("Quick Delivery") + reassurance line ("Never share your verification code with anyone."). Verified via grep that no Terms/Privacy/Support URL or contact exists anywhere in `frontend/lib`, so no link was fabricated. New `otpFooterBrand`/`otpFooterNote` strings in EN + Egyptian-AR (`متشاركش كود التحقق بتاعك مع أي حد.`) with `flutter gen-l10n` regeneration.
  - **Design system**: Logo sizing/spacing and footer typography (`AppTypography.caption`) and colors (`Theme.of(context).colorScheme.onSurfaceVariant`) follow the existing `theme.dart` tokens and this screen's established `Theme.of(context)` pattern; no new visual language introduced. `OtpPinInput` input logic deliberately untouched (already fully token-compliant), so no shared-widget change applies.
  - **Tests (`frontend/test/otp_screen_redesign_test.dart`, +5)**: logo renders by Key with the exact committed asset path and sits above the card headline; footer copy + brand render and sit below the resend button; AR-locale footer copy; OTP-entry/resend/verify affordances unchanged (6 PIN boxes, Verify + Resend handlers attached); incomplete-code validation error still surfaces. Existing `auth_screens_test.dart` + `otp_rtl_arabic_test.dart` re-run clean as baseline.
- **Commit SHA**: ``d8cf1059fe4e2c0ffa10cbea932e6cc620eaf3d1``
- **Verification**: `dart format --set-exit-if-changed lib/` clean, `flutter analyze` (No issues found!), `flutter test` full suite 581/581 pass (was 576 + 5 new). Only the 2 OTP goldens regenerated (`otp_screen_mobile_360x800.png`, `otp_screen_dark_mobile_360x800.png`) for the intentional layout change; all other goldens byte-identical.

## Marketplace Out-of-Service Badge (ADR-0025, Step 4)

- **Implementation Detail**:
  - **Model (`frontend/lib/models/marketplace_service.dart`)**: `fromJson` parses nullable `is_open_now`/`reopens_at` (RFC3339 → `DateTime.tryParse`); null/absent means unknown schedule and must not render any badge.
  - **Badge (`frontend/lib/screens/customer_marketplace_screen.dart`)**: `_buildServiceCard` renders an `is_open_now == false` row (`key: Key('service_out_of_service_badge')`) with warning styling: exact `outOfServiceBadge` text ("Out of Service" / "مغلق دلوقتي"), or the composed `outOfServiceReopensAt` string with locale-formatted time (`MaterialLocalizations.formatTimeOfDay`, so EN shows 12h AM/PM and AR shows Arabic digits + صباحًا/مساءً) when `reopens_at` is present. Nothing else on the card changes and the Book button stays enabled — the TrackJob 402 is the real gate, keeping behavior correct even with a stale badge.
  - **Localization**: New `outOfServiceBadge` + `outOfServiceReopensAt` (with `{time}` placeholder) keys in EN + AR with `flutter gen-l10n` regeneration.
  - **Tests (`frontend/test/customer_marketplace_screen_test.dart`, +3)**: exact badge copy without reopen time (plus fromJson false/null parsing), composed reopen-time text, and null/true schedules rendering no badge with cards otherwise unchanged. 360dp overflow guards included.
- **Commit SHA**: ``623f32b6bee42aa643592ee88ae0fd5d2bc2589d``
- **Verification**: `dart format` clean, `flutter analyze` (No issues found!), `flutter test` full suite 576/576 pass (was 573), goldens byte-identical (badge only renders on data the fixtures omit). `make docs-check` passes.
- **Scope note**: closes ADR-0025 (ADR Proposed in step 1, Accepted in step 2, editor in step 3, badge here).

## Owner Weekly Schedule Editor (ADR-0025, Step 3)

- **Implementation Detail**:
  - **Editor (`frontend/lib/screens/owner_configuration_screen.dart`)**: New "Weekly Schedule" card section: set-hours entry (defaults to `same_daily`), `same_daily`/`per_day` mode toggle, platform `showTimePicker` dialogs for open/close (12h or 24h presentation per device, always normalized to 24h `HH:mm` before sending), 7 weekday rows with per-day open/close pickers (disabled while off) and off switches, remove-hours button for explicit clear, and GET pre-population that never marks the editor touched (loaded values submit as no-ops).
  - **Provider (`frontend/lib/providers/owner_provider.dart`)**: `updateOwnerServiceConfig` accepts and sends `schedule_mode`/`open_time`/`close_time`/`per_day_schedule`/`timezone` (nulls omitted from the PUT body, matching the existing field pattern). The screen sends timezone as null so the backend `Africa/Cairo` default applies; untouched editors send none of the 5 fields, touched-but-cleared editors send `schedule_mode: ""`.
  - **Localization**: New EN + Egyptian-AR `schedule*` keys (section copy, mode labels, open/close/off labels, 7 weekday names) with `flutter gen-l10n` regeneration.
  - **Tests (`frontend/test/owner_configuration_screen_test.dart`, +4)**: same_daily sends open/close and omits per_day (via dialog-OK flow); per_day sends 7 well-formed entries with Wednesday off; untouched editor omits all 5 fields; pre-populated hours render yet still submit as no-ops.
- **Commit SHA**: ``77f2fa57215eed6b6f582fedf5accb39c6c3e963``
- **Verification**: `dart format` clean, `flutter analyze` (No issues found!), `flutter test` full suite 573/573 pass (was 569). `make docs-check` passes.
- **Scope note**: editor slice only; customer marketplace badge (step 4) follows.

## Working-Hours Out-of-Service — Backend Schema, Evaluation & Gates (ADR-0025, Step 2)

- **Implementation Detail**:
  - **Schema (`services/user-service/internal/models/models.go`)**: Additive `ScheduleMode`/`OpenTime`/`CloseTime`/`PerDaySchedule`/`Timezone` on `Service`, `CreateServiceRequest` (plain values), and `UpdateServiceRequest` (pointers, matching the `WorkingHours` pattern). Legacy `working_hours` string untouched; no migration. `ServiceWithPrice` gains computed, non-persisted `is_open_now` (always present) and `reopens_at` (explicit JSON null when unknown/not computable).
  - **Pure evaluation (`models/schedule.go`)**: `EvaluateServiceSchedule(svc, now)` — unknown or incomplete schedules return open/nil (legacy behavior preserved); `same_daily` windows, overnight ranges spanning midnight, and `per_day` tables with `is_off` days and next-opening search (all-off yields nil reopen). Timezone via `LoadLocation` with `Africa/Cairo` fallback, never an error. `ValidateServiceSchedule` rejects bad modes, malformed/out-of-range `HH:mm`, equal open/close, non-7 or duplicate/bad weekday tables, and stray times without a mode — never silently coerces.
  - **Write paths (`handlers/services_handlers.go`)**: `CreateService` validates the schedule pre-auth (400 `invalid_schedule` + field message); `UpdateService` validates the effective schedule (stored values overridden by provided ones) and supports explicit clear via `schedule_mode: ""` (companions cleared too). Timezone stored as-is (fallback happens at eval).
  - **Read/booking paths**: store `ListServices` attaches `is_open_now`/`reopens_at` per item (pure CPU, nothing filtered — opposite rule from ADR-0024); `TrackJob` rejects via `rejectIfHoursClosed` with 402 `outside_working_hours` + "This business is out of service right now." (reopening time appended when computable), placed after the ADR-0024 gates where the service record is available in each path (lookup path runs pre-KYC; owner-token path necessarily post-KYC since the service loads later — still before all dispatch/escrow work). Log-only on rejection (off-hours attempts are routine, not review-worthy anomalies).
  - **Tests**: table-driven `models/schedule_test.go` (13 evaluation cases incl. overnight both sides, off-day reopen, bad-tz Cairo fallback, DST-robust assertions; 16 validation cases) plus handler wiring `handlers/working_hours_test.go` (listing attaches fields with explicit-null contract, 402 copy + no job record, open/unknown pass-through, create/update 400s + persistence + clear). Full `user-service` module suite passes with zero skips — every pre-existing service fixture (all five fields empty) behaves exactly as before, confirming the unknown-schedule=open contract.
- **Commit SHA**: ``924df95914651ba9b311d8335fc5b8519c5f1a9f``
- **Verification**: `gofmt` clean, `go build ./...` + `go vet ./...` clean, `go test ./... -count=1` in `user-service` 100% pass (0 skips) against dedicated no-auth mongo + local redis. `make docs-check` passes.
- **Scope note**: backend slice only; owner schedule editor (step 3) and marketplace badge (step 4) follow as frontend commits. ADR-0025 flipped Proposed → Accepted in this same commit.

## Expired-Subscription Closed Status — Listing Filter & Booking Gate (ADR-0024, Steps 1–2)

- **Implementation Detail**:
  - **Closed definition (`services/user-service/internal/models/models.go`)**: New nil-safe `Subscription.IsClosed(now)` single predicate — missing subscription, non-paid tier, or past `ExpiresAt`; zero `ExpiresAt` keeps its documented "no expiry" meaning. `requireTier`'s `PlanPaid` branch delegates to it, so every existing paid gate (`CreateService`, `UpdateService`, wallet deposit, payout request, reconciliation resolve, location updates, internal subscription check) fails closed on expiry with zero per-endpoint edits.
  - **Listing filter (`store/mongodb.go`, `handlers/services_handlers.go`)**: New `ListServicesOpenOnly` reuses the `ListServices` geo query unchanged and drops closed tenants' services post-query (per-distinct-tenant subscription lookup); the public `GET /users/services` handler serves it, so customers need no client-side logic. Unfiltered `ListServices` is kept for owner/debug use. Accepted limitation (per ADR): pages may come back short when closed tenants occupy slots.
  - **Booking gate (`handlers/handlers.go`, `handlers/jobs_handlers.go`)**: New `rejectIfTenantClosed` helper writes 402 `service_unavailable` with customer-safe copy ("This business is temporarily closed and cannot accept new bookings right now." — never `upgrade_required`/tier language). `TrackJob` calls it at both tenant-resolution points (owner-JWT path and service-lookup path), before employee verification, payment validation, KYC lookup, dispatch, and escrow locking; no job record is created on rejection.
  - **Scope boundary (deliberate)**: `OwnerProvider.fetchServices()` uses the same public listing path and no separate owner endpoint exists, so a closed owner's configuration form loads unpopulated; writes were already paid-gated and the subscription renewal path is untouched.
  - **Tests (`handlers/closed_status_test.go`)**: `TestRequireTier_SubscriptionExpiry` (7-case table), `TestSubscription_IsClosed_Predicate`, `TestListServices_ExcludesClosedTenants` (open/expired/free/nosub tenants; asserts the unfiltered store path still returns all), `TestTrackJob_ClosedTenantRejected` (both paths + copy assertions + no job record), `TestTrackJob_OpenTenantProceeds` (201 pass-through). Pre-existing `TrackJob`/`ListServices` suites that never seeded subscriptions now seed open paid+future fixture subs (test-only maintenance; the owner-spoof security test keeps its 403 by seeding its spoof tenant open).
- **Commit SHA**: ``8a500c246603b680930fdb958c101358f4b24caf``
- **Verification**: Verified via `gofmt` (clean), `go build ./...` + `go vet ./...` (clean), and full `go test ./... -count=1` in `user-service` (100% pass, 159 top-level + 211 subtests, 0 skips) against a dedicated no-auth mongo (`--ulimit nofile=64000:64000`, per the repo's own EMFILE fix — a default-ulimit container crashed mid-suite) plus a local redis for the ADR E2E tests. `make docs-check` passes. The dedicated closed-booking audit event is the immediate follow-up commit, not this one.
- **Scope note**: Step 3 of the closed-status track (ADR-0024 Proposed at this commit); the audit event (step 4) flips the ADR to Accepted.

## Marketplace Service Cards — Working Hours & Coverage Radius (Public Company Profile Card, Frontend Slice)

- **Implementation Detail**:
  - **Model (`frontend/lib/models/marketplace_service.dart`)**: `MarketplaceService.fromJson` now parses the owner-configured public profile fields the backend already exposes on `GET /users/services` — `working_hours`, `coverage_radius_km`, `address`, `photo_url` — as nullable optionals, so older payloads and all existing constructor call sites keep working unchanged.
  - **Card UI (`frontend/lib/screens/customer_marketplace_screen.dart`)**: `_buildServiceCard` renders `working_hours` (`Hours: …`) and `coverage_radius_km` (`Coverage: … km`) rows with schedule/radar icons beside the existing rating row, rendered conditionally (services without the fields show no new rows). `address`/`photo_url` are parsed and available on the model but deliberately NOT rendered on the compact card in this pass.
  - **Localization**: New ARB keys `workingHoursLine`/`coverageRadiusLine` in `app_en.arb` and Egyptian colloquial `app_ar.arb`, with `flutter gen-l10n` regeneration of the committed `app_localizations_*.dart` files.
  - **Tests (`frontend/test/customer_marketplace_screen_test.dart`)**: New widget test asserting `fromJson` parses all four fields from a backend-shaped payload and that the card renders both rows via `Key('service_working_hours_text')` / `Key('service_coverage_radius_text')` finders (second unconfigured card proves conditional rendering), with a 360dp overflow guard.
- **Commit SHA**: ``56e24ac1c0cffe4c32402a586897b9c03e57a5c3``
- **Verification**: Verified via `flutter analyze` (No issues found!) and `flutter test` (569/569 pass, including the new test). `make docs-check` passes. No backend change, no ADR.
- **Scope note**: This closes only the customer-visible frontend slice; subscription-driven closed-status (filtering/gating/logging) is specified and implemented separately.

## KYC Document Reviewer Access & Support Ticket File Attachments

- **Implementation Detail**:
  - **Shared Storage Extraction (`shared/infra/storage/`)**:
    - Extracted `LocalStorage`, `DocClaims`, AES-256-GCM cipher, and HMAC-SHA256 signed URL token generation/validation with claims (`GetSignedURLWithClaims`, `ValidateSignedURLTokenWithClaims`) into compile-time shared package. Aliased in `services/auth-service/internal/storage/storage.go`.
    - Added unit tests in `shared/infra/storage/storage_test.go` verifying encryption/decryption at rest, tampering detection, claims round-trip, and token expiration.
  - **Shared Handlerutil (`shared/infra/handlerutil/`)**:
    - Updated `MaxBytesMiddleware` in `shared/infra/handlerutil/max_bytes.go` to permit up to 10MB for request paths containing `/attachment`.
    - Added test case in `shared/infra/handlerutil/max_bytes_test.go`.
  - **Auth Service (`services/auth-service/`)**:
    - `internal/handlers/auth.go`: Implemented `GetUserDocuments` registered under `GET /auth/reviewer/user-documents` and alias `/auth/kyb-kye/user-documents`. Enforces reviewer authentication (`reviewer != nil`), mandatory non-empty audit reason (1–1000 characters), generates fresh signed URLs for all non-empty document slots (`id_front`, `id_back`, `selfie`, `business_proof`) regardless of approval/rejection user status, and emits security events (`DOCUMENT_VIEWED`, `USER_DOCUMENTS_RETRIEVED`).
    - `internal/handlers/user_documents_test.go`: Added unit tests verifying reviewer authorization, mandatory reason validation, 404 on non-existent users, signed URL issuance, and security event shipping.
  - **Chat Service (`services/chat-service/`)**:
    - `internal/chat/hub.go`: Added `AttachmentKey`, `AttachmentURL`, `AttachmentName`, `AttachmentType`, `AttachmentSize` to `Message` struct.
    - `internal/store/mongodb.go`: Updated `PersistMessage` and `GetHistory` to persist and return attachment fields in MongoDB `chat_messages` collection.
    - `internal/config/config.go`: Added storage base directory, base URL, encryption key, and signing secret configuration.
    - `internal/handlers/chat.go`:
      - Handlers support `storage.Storage` injection via `NewChat`.
      - Implemented `UploadTicketAttachment` on `POST /chat/tickets/{id}/attachment`, `POST /tickets/{id}/attachment`, `POST /chat/tickets/attachment`, and `POST /tickets/attachment`. Enforces 10MB body limit, multipart form parsing, magic-byte MIME type detection (JPEG, PNG, PDF), channel participant authorization via `canAccessChannel`, AES-256-GCM encrypted storage, signed URL issuance with claims, message persistence, and real-time WebSocket broadcast.
      - Implemented `ViewAttachment` on `GET /chat/attachments/view` and `GET /attachments/view`. Validates token claims via HMAC-SHA256 and re-verifies live ticket channel access in MongoDB via `canAccessChannel` before streaming decrypted file bytes.
    - `internal/handlers/attachment_test.go`: Added comprehensive test suite verifying image and PDF upload, 10MB size limit rejection, MIME type validation, participant download, non-participant 403 rejection, and live access revocation.
  - **Reviewer Console (`kyc-reviewer-console`)**:
    - `internal/proxy/proxy.go` & `cmd/server/main.go`: Added proxy forwarding for `/api/documents/user`, `/api/tickets/attachment`, `/api/chat/attachments/view`.
    - `web/index.html`, `web/app.js`, `web/style.css`: Added User Documents modal dialog with mandatory audit reason and refresh action, "KYC Docs" buttons in Accounts Directory and Ticket Chat header, and ticket chat file picker, preview bar, and thumbnail/PDF cards (committed and pushed in `9f28f85`).
  - **Flutter Mobile Client (`frontend/`)**:
    - `lib/models/chat_message.dart`: Added attachment fields with full JSON serialization and deserialization.
    - `lib/core/api_client.dart`: Updated `postMultipart` to strip conflicting `Content-Type` header, support optional form fields, and allow `http.Client` test injection in `ApiClient` constructor.
    - `lib/providers/chat_provider.dart`: Added `uploadTicketAttachment` method calling `/chat/tickets/{id}/attachment` and appending non-duplicate messages.
    - `lib/screens/ticket_chat_screen.dart`: Added `PickedAttachment` and `TicketAttachmentPicker` types with `onPickAttachment` constructor callback, attach button (`key: Key('ticket_chat_attach_button')`) in input bar, upload flow with client-side 10MB validation, image thumbnail preview, and PDF document card with formatted file size.
    - `test/ticket_chat_attachment_test.dart`: Added 6 unit and widget tests covering model serialization, multipart header handling, provider upload, attachment button interaction, PDF card rendering, and resolved ticket input lock.
  - **Shared Docgen & Application Map**:
    - Updated `shared/infra/docgen/generator.go` with all new auth-service and chat-service endpoints and regenerated `docs/APPLICATION_MAP.md`.
- **Commit SHA**: ``8cd086275c39dcb441c75e409574a56e23d9d6d9``
- **Verification**: Verified via `shared/infra` tests (100% pass), `services/auth-service` tests (100% pass), `services/chat-service` tests (100% pass), `kyc-reviewer-console` Go & Node.js tests (100% pass), `flutter analyze` (0 issues), `flutter test` (568/568 pass), `bash scripts/frontend_composition_gate.sh` (pass), `make docs-check` (pass), and `make ci` (pass).

## Customer Support Ticket History & Real-Time Chat (GAP-01 & GAP-02)

- **Implementation Detail**:
  - **Chat Service (`services/chat-service/`)**:
    - `internal/store/mongodb.go`: Added `ListCustomerTickets(ctx context.Context, customerID string, page, limit int64)` querying `complaint_tickets` by authenticated `customer_id`, sorted by `created_at: -1`, with pagination clamping (default 20, max 100).
    - `internal/handlers/chat.go`: Implemented `GetCustomerTickets` handler registered under `GET /chat/tickets/mine` and `GET /tickets/mine` with user JWT authentication, caller customer isolation, and per-user/per-IP rate limiting.
    - `internal/handlers/chat_test.go`: Added `TestGetCustomerTickets_IsolationAndPagination` testing IDOR customer isolation (customer Alice cannot access customer Bob's tickets), pagination clamping, 401 unauthenticated rejection, and 405 method validation.
  - **Shared Docgen & Application Map**:
    - Registered `GET /chat/tickets/mine` and `GET /tickets/mine` in `shared/infra/docgen/generator.go` and regenerated `docs/APPLICATION_MAP.md` via `make docs`.
  - **Flutter Mobile App (`frontend/`)**:
    - `lib/models/support_ticket.dart`: Created `SupportTicket` model with JSON serialization, status helpers (`isResolved`, `isOpen`, `isInProgress`), and formatted timestamp display.
    - `lib/core/api_client.dart`: Added `getCustomerTickets({int page = 1, int limit = 20})` querying `/chat/tickets/mine`.
    - `lib/providers/chat_provider.dart`: Generalized channel architecture to support arbitrary channels (`ticket:<ticketID>` alongside `job:<jobID>`); implemented `fetchCustomerTickets` with pagination and refresh state.
    - `lib/widgets/status_badge.dart`: Extended `StatusBadge` to support `resolved` (semantic green) and `assigned` (brand primary blue) badge styles.
    - `lib/screens/customer_tickets_screen.dart`: Implemented customer tickets list screen with `ListScreenTemplate`, `PillFilterBar` (All, Open, Resolved), ticket cards with status badges and resolution note previews, empty state with new ticket action, and FAB opening `CreateTicketDialog`.
    - `lib/screens/settings_screen.dart`: Added "Support Tickets" row in Settings screen navigating to `CustomerTicketsScreen`.
    - `lib/screens/ticket_chat_screen.dart`: Implemented dedicated ticket conversation screen connecting to `ticket:<id>` WebSocket channel and REST history, showing ticket metadata, message bubbles, prominent resolution banner with resolution note, input bar disabled on resolved tickets, and real-time transition on incoming `ticket_resolution` messages.
    - `lib/screens/notifications_screen.dart`: Wired `ticket_resolved` notification routing to automatically navigate to `TicketChatScreen` or `CustomerTicketsScreen`.
    - `lib/l10n/`: Added localized strings in English (`app_en.arb`) and Egyptian Colloquial Arabic (`app_ar.arb`). Ran `flutter gen-l10n`.
  - **Testing**:
    - Created `frontend/test/customer_tickets_test.dart` with 11 comprehensive unit and widget tests covering ticket listing, filter pills, empty state, FAB creation, channel subscription, message sending, resolved banner display, disabled input bar, dynamic real-time resolution transition, Settings screen row navigation, and notification routing.
- **Commit SHA**: ``8326ae12efc2fc2776a8fd3deea5a0f704640570``
- **Verification**: Verified via `go test ./...` in `services/chat-service` (100% pass), `make docs-check` (100% pass), `flutter analyze` (0 issues), `flutter test` (514/514 pass, 0 failures), and `TestDartFilesMentionedInStatus` (pass).

## Ops Console Expansion: Subscriptions & Support Tickets (ADR-0023 Modules A & B)

- **Implementation Detail**:
  - **Ops Console Scope Closure (ADR-0023)**: Closed console scope to exactly 5 tabs: (1) Pending Submissions (KYC), (2) Accounts Directory (ADR-0022), (3) Disputes & Escrow Reconciliation (Module 1.1), (4) Subscriptions (Module A), and (5) Support Tickets (Module B). Explicitly documented dropped catalog items (Payouts, Ledger, Audit Viewer, Global Search, Gateway Health) with rationale in ADR-0023.
  - **User Service (`services/user-service/`)**:
    - `internal/models/models.go`: Added `PlanCancelled PlanTier = "cancelled"`, extended `Subscription` struct with `Reason`, `ActivatedBy`, `RevokedBy`, and `UpdatedAt`. Added DTOs (`AdminSubscriptionListResponse`, `AdminActivateSubscriptionRequest`, `AdminRevokeSubscriptionRequest`).
    - `internal/store/mongodb.go`: Added `ListSubscriptions` (paginated, with status and search filters), `AdminActivateSubscription` (atomic CAS activation to `PlanPaid`), and `AdminRevokeSubscription` (atomic CAS revocation to `PlanCancelled` with mandatory reason).
    - `internal/handlers/admin_subscription_handlers.go`: Implemented `AdminListSubscriptions`, `AdminActivateSubscription`, and `AdminRevokeSubscription` with reviewer auth (`authenticateReviewer`), mandatory reason validation (1-1000 chars), and audit event shipping (`ADMIN_SUBSCRIPTION_ACTIVATED` / `ADMIN_SUBSCRIPTION_REVOKED`).
    - `internal/handlers/admin_subscription_test.go`: Comprehensive test suite testing reviewer auth, listing, activation, revocation, and repro-first CAS concurrency race.
  - **Chat Service (`services/chat-service/`)**:
    - `internal/store/mongodb.go`: Extended `ComplaintTicket` with `Subject`, `ResolutionNote`, `ResolvedBy`, `ResolvedAt`, and `UpdatedAt`. Added `ListTickets` (paginated, with status and search filters) and `AdminResolveTicket` (atomic CAS resolution releasing assigned agents).
    - `internal/handlers/admin_tickets.go`: Implemented `AdminListTickets` and `AdminResolveTicket` with reviewer auth (`authenticateReviewer`), mandatory resolution notes (1-1000 chars), and security event shipping (`ADMIN_TICKET_RESOLVED`).
    - `internal/handlers/admin_tickets_test.go`: Comprehensive test suite testing reviewer auth, listing, note validation, resolution, and repro-first CAS concurrency race.
  - **Reviewer Console (`kyc-reviewer-console`)**:
    - `internal/config/config.go`: Added `ChatServiceURL` configuration.
    - `internal/proxy/proxy.go` & `cmd/server/main.go`: Added proxy forwarding and validation for `/api/subscriptions`, `/api/subscriptions/activate`, `/api/subscriptions/revoke`, `/api/tickets`, `/api/tickets/resolve`.
    - `web/index.html`, `web/app.js`, `web/style.css`: Added "Subscriptions" and "Support Tickets" tabs, tables, toolbars, pagination controls, and action modals for tier activation, revocation (mandatory reason), and ticket resolution (mandatory notes).
    - `internal/proxy/proxy_test.go`: Added proxy unit test cases for token forwarding and validation across both modules.
- **Commit SHA**: ``395dafa0c23d69686b058be83eee6f771b49f82a``
- **Verification**: Verified via `go test ./...` in `services/user-service` and `services/chat-service` (100% pass), `go test ./...` in `kyc-reviewer-console` (100% pass), `gosec` (0 issues), and `make docs-check` (pass).

## Reviewer Account Directory, Search, and Account Suspension / Reactivation (ADR-0022)


- **Implementation Detail**:
  - **Auth Service (`services/auth-service/`)**:
    - `internal/models/models.go`: Added `AccountStatus` (`AccountStatusActive = "active"`, `AccountStatusSuspended = "suspended"`), `SuspensionReason`, `SuspendedAt`, and `ReactivatedAt` fields to `models.User` alongside `EffectiveAccountStatus()` helper. Added request/response DTOs (`AccountDirectoryItem`, `AccountDirectoryResponse`, `SuspendAccountRequest`, `ReactivateAccountRequest`).
    - `internal/store/mongodb.go`: Implemented `ListAccounts` with pagination, role/status filters, and case-insensitive regex search across `username`, `email`, and `_id`. Implemented atomic CAS methods `SuspendUser` and `ReactivateUser`.
    - `internal/handlers/auth.go`:
      - Enforced account suspension checks in `Login` (403 `account is suspended`), `VerifyOTP` 2FA verification (403 `account is suspended`), and `VerifyEmployeeAssignment`.
      - Registered reviewer endpoints: `GET /auth/accounts`, `POST /auth/accounts/suspend`, `POST /auth/accounts/{id}/suspend`, `POST /auth/accounts/reactivate`, `POST /auth/accounts/{id}/reactivate`.
      - Added mandatory suspension reason validation (1-1000 chars), audit log append (`ACCOUNT_SUSPENDED` / `ACCOUNT_REACTIVATED`), security event shipping, active JWT session invalidation (`jwtutil.RevokeAllUserTokens`), and fire-and-forget user notifications via notification-service `POST /notifications/send`.
    - `internal/handlers/account_suspension_test.go`: Added comprehensive integration tests covering login lockout, 2FA lockout, employee assignment blocking, accounts listing & search, mandatory reason validation, CAS concurrency, audit logging, and notification dispatch.
  - **Reviewer Console (`kyc-reviewer-console`)**:
    - `internal/proxy/proxy.go` & `cmd/server/main.go`: Added proxy handlers and route wiring for `/api/accounts`, `/api/accounts/suspend`, `/api/accounts/reactivate`.
    - `web/index.html`, `web/app.js`, `web/style.css`: Added tabbed navigation for Pending Queue vs Accounts Directory, accounts search and filter toolbar, pagination controls, status badges, and modal dialogs for suspend (with required reason) and reactivate.
- **Commit SHA**: ``619dde1b774f0a7a118baf5693e080f9c5d70eb7``
- **Verification**: Verified via `go test ./...` in `services/auth-service` (100% pass), `go test ./...` in `kyc-reviewer-console` (100% pass), `make docs-check` (pass), and `flutter test` (496/496 pass).

## Stitch Unified UI Implementation — Batch E (Employee Experience & Final Verification)

- **Implementation Detail**:
  - **Batch E Target Screens (3 Screens Verified Against `logistics_core_unified` including 2 `_final_fidelity` references)**:
    - [`employee_home_screen.dart`](../../frontend/lib/screens/employee_home_screen.dart) (`employee_home/`): Preserved 3-tab employee shell (`Jobs`, `History`, `Settings`), app header logo with QuickDelivery icon, verification quick action button navigating to `KycDocumentUploadScreen`, real-time notifications bell, and dynamic tab title resolution.
    - [`employee_jobs_screen.dart`](../../frontend/lib/screens/employee_jobs_screen.dart) (`employee_jobs_final_fidelity/` - **Authoritative Final Fidelity**): Current Active Job cards with `RouteTimeline` (dock/gate notes, coordinates, and payment method chips), real-time background geolocation tracking indicator banner with app settings fallback, COD completion confirmation modal, chat button navigating to `ChatScreen`, `PrimaryButton(trailingIcon: Icons.arrow_forward)` for Complete Job, and developer status simulation testing tools.
    - [`employee_history_screen.dart`](../../frontend/lib/screens/employee_history_screen.dart) (`employee_history_final_fidelity/` - **Authoritative Final Fidelity**): Completed & Cancelled job cards with `ThemedCard`, timestamp badges, customer information, payment method tags, escrow status indicators, and empty state placeholder.
  - **Full 28-Screen Unified UI Matrix Verification**: Verified all 28 mapped screens across Authentication (5), Global (4), Customer Experience (6), Owner Portal & Fleet (10), and Employee Experience (3) conform to the centralized Stitch design system (`AppColors.primary` #0D1321, `AppColors.secondary` #FFC107, `AppColors.primaryContainer` #151B2A, tokenized typography, radius, elevation).
  - **Automated Test Coverage**: Verified 100% pass across all 260 unit and widget tests in Flutter test suite.
- **Commit SHA**: ``53ccd0678e0289e7d9559e14677254dd41863148``
- **Verification**: Verified via `dart format .`, `flutter analyze` (0 issues), `flutter test` (260/260 pass), and pre-push hooks gate. ✅

## Stitch Unified UI Implementation — Batch D (Owner Portal & Fleet Management Screens)

- **Implementation Detail**:
  - **Batch D Target Screens (10 Screens Verified Against `logistics_core_unified` including 2 `_final_fidelity` references)**:
    - [`home_screen.dart`](../../frontend/lib/screens/home_screen.dart) (`owner_dashboard/`): Preserved strict invariant Tab 2 = Employees, Deep Navy header bar with QD branding and notification bell badge, compact wallet balance badge, inline 3-metric summary card (Subscription tier, Employee count, Escrow review count), quick access cards for Wallet, Subscription, Services, Fleet Map, and active jobs list.
    - [`employee_screen.dart`](../../frontend/lib/screens/employee_screen.dart) (`employee_management/`): Preserved 2-tab view ("Manage Workers" & "Audit Trail"), search bar, `PillFilterBar` status filtering (`All`, `Active`, `Frozen`), employee cards with `EntityAvatar`, freeze/unfreeze actions, and worker registration modal with `PrimaryButton(trailingIcon: Icons.arrow_forward)`.
    - `service_screen.dart` (`owner_service_management_final_fidelity/` - **Authoritative Final Fidelity**): Verified KYC approval gate banner, service list cards with base price and per-KM rate chips, empty state with creation CTA, Amber Gold FAB, and `CreateServiceDialog` with `PrimaryButton(trailingIcon: Icons.arrow_forward)`. *(Note [2026-08-29]: `service_screen.dart` and `CreateServiceDialog` were removed in commit `a486414` — owner service creation/editing now lives exclusively in `owner_configuration_screen.dart`.)*
    - [`owner_configuration_screen.dart`](../../frontend/lib/screens/owner_configuration_screen.dart) (`business_configuration/`): Structured form cards for business information, category selector, location picker with interactive map dialog, pricing fields, photo preview container with gallery picker, and `PrimaryButton(trailingIcon: Icons.arrow_forward)`.
    - [`kyc_document_upload_screen.dart`](../../frontend/lib/screens/kyc_document_upload_screen.dart) (`kyc_verification/`): Owner KYB and Employee KYE document upload slots with status banners (`approved`, `pending`, `rejected`), preview/replace flows, and `PrimaryButton(trailingIcon: Icons.arrow_forward)` for file submission.
    - [`wallet_screen.dart`](../../frontend/lib/screens/wallet_screen.dart) (`wallet_transactions/`): Total balance, withdrawable balance, and locked escrow cards, payout request history list with status badges, transaction ledger with positive/negative indicators, deposit funds modal, and `PrimaryButton(trailingIcon: Icons.arrow_forward)` for payout requests.
    - [`subscription_screen.dart`](../../frontend/lib/screens/subscription_screen.dart) (`subscription_plans/`): Current active plan banner with status indicators, Free vs Professional plan cards with feature checkmarks, RECOMMENDED badge, and `PrimaryButton(trailingIcon: Icons.arrow_forward)` for upgrades.
    - [`owner_fleet_map_screen.dart`](../../frontend/lib/screens/owner_fleet_map_screen.dart) (`fleet_tracking_map/`): Real-time fleet tracking map with OpenStreetMap tiles, live courier pins with employee ID badges, floating zoom controls (+ / -), center on fleet button, and empty state notice.
    - [`owner_history_screen.dart`](../../frontend/lib/screens/owner_history_screen.dart) (`owner_history/`): 3-tab history view (`Activity Log`, `Jobs History`, `Ledger History`), `ThemedTextField` search, `PillFilterBar` status tabs (`All`, `Completed`, `Cancelled`), and detailed job/audit tiles.
    - [`owner_reconciliation_queue_screen.dart`](../../frontend/lib/screens/owner_reconciliation_queue_screen.dart) (`reconciliation_queue_final_fidelity/` - **Authoritative Final Fidelity**): Disputed delivery cards with locked escrow amounts, failure reason banners, note cards, and dual action controls (Refund Customer / Release to Employee `PrimaryButton(trailingIcon: Icons.arrow_forward)`).
  - **Automated Test Coverage**: Verified 100% pass across all 260 unit and widget tests in Flutter test suite.
- **Commit SHA**: ``e83e1fbc4ebd3b7565ec792ce5d7a3c7ae081838``
- **Verification**: Verified via `dart format .`, `flutter analyze` (0 issues), `flutter test` (260/260 pass), and pre-push hooks gate. ✅

## Stitch Unified UI Implementation — Batch C (Customer Experience)

- **Implementation Detail**:
  - **Batch C Target Screens (6 Screens Verified Against `logistics_core_unified` including 2 `_final_fidelity` references)**:
    - [`customer_home_screen.dart`](../../frontend/lib/screens/customer_home_screen.dart) (`customer_home/`): Integrated Deep Navy header bar with QuickDelivery branding and notification badge, Quick Booking "Where to?" search affordance with `PrimaryButton` trailing arrow icon, 4-category bento tiles, and live active activity summary card with instant navigation to orders.
    - [`customer_jobs_screen.dart`](../../frontend/lib/screens/customer_jobs_screen.dart) (`my_jobs/`): Preserved `PillFilterBar` with dynamic counts across status tabs (`All`, `In Transit`, `Completed`, `Cancelled`), unified job cards with `ThemedCard`, price chips in Amber Gold, and cancellation reason highlights.
    - [`customer_marketplace_screen.dart`](../../frontend/lib/screens/customer_marketplace_screen.dart) (`marketplace/`): Refined location picker dialog and booking confirmation modal with `PrimaryButton(trailingIcon: Icons.arrow_forward)`, service category badges, rating indicators, and COD payment terms.
    - [`job_status_screen.dart`](../../frontend/lib/screens/job_status_screen.dart) (`job_status_final_fidelity/` - **Authoritative Final Fidelity**): Connected Live Route Tracking card with `onTap` to push full interactive `CustomerJobMapScreen`, preserved Fulfillment Progress timeline with Amber pulse container for active transit, verified courier driver card with direct Chat Support link, negotiable price proposal countdown and counter-offer flow, and `PrimaryButton` with `trailingIcon: Icons.arrow_forward` for rating completion.
    - [`customer_job_map_screen.dart`](../../frontend/lib/screens/customer_job_map_screen.dart) (`customer_job_map_final_fidelity/` - **Authoritative Final Fidelity**): Built fullscreen live map canvas with OpenStreetMap tile layer, custom Deep Navy pickup marker and Amber Gold pulse courier marker, floating zoom in/out and target center controls, and rounded bottom sheet overlay with job ID, live status, and "Back to Status" action button.
    - [`rating_screen.dart`](../../frontend/lib/screens/rating_screen.dart) (`customer_rating/`): Refined blind rating presentation with job context header, driver avatar (`EntityAvatar`), 5-star Amber Gold rating picker, multiline feedback text field, blind lock-in visualizer, and `PrimaryButton(trailingIcon: Icons.arrow_forward)`.
  - **Automated Test Coverage**: Verified 100% pass across all 260 unit and widget tests in Flutter test suite.
- **Commit SHA**: ``aeed4ea258f3bf918d5719b6fe71827522501a9e``
- **Verification**: Verified via `dart format .`, `flutter analyze` (0 issues), `flutter test` (260/260 pass), and pre-push hooks gate. ✅

## Stitch Unified UI Implementation — Batch B (Global & Communication Screens)

- **Implementation Detail**:
  - **Batch B Target Screens (4 Screens Verified Against `logistics_core_unified`)**:
    - [`settings_screen.dart`](../../frontend/lib/screens/settings_screen.dart) (`settings/`): Integrated Deep Navy header bar with notifications action button, profile avatar card with `EntityAvatar`, grouped section containers (`ThemedCard`) for Account, Preferences (Light/Dark/System theme and English/Arabic/System language segmented controls), Support, and destructive logout `PrimaryButton`.
    - [`my_account_screen.dart`](../../frontend/lib/screens/my_account_screen.dart) (`my_account/`): Integrated top profile header with `EntityAvatar`, structured `ThemedCard` profile info form with readonly email + change email modal affordance, editable username with badge icon, phone field, frequent addresses list editor with add/remove actions, and `PrimaryButton` with `trailingIcon: Icons.arrow_forward`.
    - [`notifications_screen.dart`](../../frontend/lib/screens/notifications_screen.dart) (`notifications/`): Adopted `PillFilterBar` category chips (`All`, `Jobs`, `System`, `Alerts`), chronological sections (`Today`, `Yesterday`, `Earlier`), unread left amber accent indicator bars, type-specific icon containers (`Icons.local_shipping_outlined`, `Icons.warning_amber_rounded`, `Icons.system_update_alt_rounded`), and tap-to-read / dismiss actions.
    - [`chat_screen.dart`](../../frontend/lib/screens/chat_screen.dart) (`chat/`): Aligned message bubbles to Stitch dark slate container (`AppColors.primaryContainer` for sender with `rounded-tr-none`, `AppColors.surface` for receiver with `rounded-tl-none`), preserved critical `sender_username` display semantics, and updated send button to Amber Gold `AppColors.secondary`.
  - **Automated Test Coverage**: Verified 100% pass across all 260 unit and widget tests in Flutter test suite.
- **Commit SHA**: ``7a8f307a7eb6c865a3bf211757bf1d3c901fc9a6``
- **Verification**: Verified via `dart format .`, `flutter analyze` (0 issues), `flutter test` (260/260 pass), and pre-push hooks gate. ✅

## Stitch Unified UI Implementation — Batch A (Foundation & Auth/Global Screens)

- **Implementation Detail**:
  - **Unified Design Foundation (`frontend/lib/core/theme.dart`, `frontend/lib/widgets/primary_button.dart`)**:
    - Harmonized Material 3 tokens with `logistics_core/DESIGN.md`: added `primaryContainer` (`#151B2A`), `onPrimaryContainer` (`#7E8395`), `secondaryContainer` (`#FDC003`), `onSecondaryContainer` (`#6C5000`), `errorContainer` (`#FFDAD6`), and `onErrorContainer` (`#93000A`) to `AppColors`.
    - Extended `PrimaryButton` with optional `trailingIcon` parameter (used across Stitch primary conversion CTAs with `Icons.arrow_forward`).
  - **Batch A Target Screens (5 Screens Verified Against `logistics_core_unified`)**:
    - [`login_screen.dart`](../../frontend/lib/screens/login_screen.dart) (`login/`): Integrated `PrimaryButton` with `trailingIcon: Icons.arrow_forward`, external centered headline, inline "Forgot Password?" affordance, and discrete QD logo header badge.
    - [`signup_screen.dart`](../../frontend/lib/screens/signup_screen.dart) (`signup/`): Integrated `PrimaryButton` with `trailingIcon: Icons.arrow_forward`, 2-card interactive role selector, rune-aware username field, and external footer navigation.
    - [`otp_screen.dart`](../../frontend/lib/screens/otp_screen.dart) (`otp_verification/`): Integrated `PrimaryButton` with `trailingIcon: Icons.arrow_forward`, 6-digit `OtpPinInput`, dev OTP banner, and `SecondaryButton` for resending code.
    - [`forgot_password_screen.dart`](../../frontend/lib/screens/forgot_password_screen.dart) (`forgot_password/`): Integrated `PrimaryButton` with `trailingIcon: Icons.arrow_forward`, 2-stage password reset flow, and `OtpPinInput`.
    - [`update_required_screen.dart`](../../frontend/lib/screens/update_required_screen.dart) (`update_required/`): Integrated `PrimaryButton` with `trailingIcon: Icons.arrow_forward`, mandatory update hero badge, and `ThemedCard` version comparison container.
  - **Automated Test Coverage**: Added unit and widget tests for `PrimaryButton` trailing icon in `test/shared_widgets_test.dart`. Total 260 tests passing (100%).
- **Commit SHA**: ``8c9068089f28194bb90f09cbf32a7f227ebacec9``
- **Verification**: Verified via `dart format .`, `flutter analyze` (0 issues), `flutter test` (260/260 pass), and pre-push hooks gate. ✅

## Google Stitch Visual Redesign Implementation (Batches A–E)

- **Implementation Detail**:
  - **Design Tokens & Primary CTA Evolution (`frontend/lib/widgets/primary_button.dart`, `frontend/lib/core/theme.dart`, `docs/frontend/BRAND_IDENTITY.md`, `docs/frontend/DESIGN_SYSTEM.md`)**:
    - Updated `PrimaryButton` default fill to `AppColors.secondary` (Amber Gold `#FFC107`) with `AppColors.onSecondary` (Deep Navy `#0D1321`) text for primary conversion CTAs, while preserving crimson red `AppColors.error` for destructive confirmation actions and active-state tap scaling.
    - Deep Navy (`AppColors.primary`) remains the structural header, dark background, and dark surface anchor.
    - Extended typography scale with `headlineMd` (20pt) and `labelSm` (10pt).
  - **Modern Reusable Shared UI Components (`frontend/lib/widgets/`)**:
    - `OtpPinInput` (`otp_pin_input.dart`): 6 discrete square digit input boxes with auto-advance, backspace focus retreat, clipboard paste, error border highlighting, and external controller sync.
    - `PillFilterBar` (`pill_filter_bar.dart`): Reusable horizontal scrollable category chip bar with active/inactive states, badge counts, tap debounce, and full `InkWell` touch targets.
    - `RouteTimeline` (`route_timeline.dart`): 2-point vertical route connector (dark pickup dot, vertical line, red dropoff dot, dock/bay notes, distance/time/cargo metrics row).
    - `ThemedCard` (`themed_card.dart`): Added optional `onTap` parameter with `Material` and `InkWell` ripple integration.
  - **Batch A (Authentication & Onboarding — 5 screens)**: Upgraded `login_screen.dart`, `signup_screen.dart`, `otp_screen.dart`, `forgot_password_screen.dart`, and `update_required_screen.dart` with external centered headlines, inline password/resend links, 2-card role selection, and discrete PIN boxes.
  - **Batch B (Customer Marketplace & Tracking — 5 screens)**: Upgraded `customer_home_screen.dart`, `customer_jobs_screen.dart`, `job_status_screen.dart`, `customer_marketplace_screen.dart`, and `customer_job_map_screen.dart` with top "Where to deliver?" Quick Booking module, pill filter chips, live shipment tracking cards, map preview header, and driver contact cards.
  - **Batch C (Tenant Owner Operations & Services — 5 screens)**: Upgraded `home_screen.dart` (Bento metrics grid, 48pt balance display, dark subscription tier card), `employee_screen.dart` (search bar, worker status filter chips, roster cards), `owner_configuration_screen.dart` (2:1 aspect ratio dashed photo uploader, 2-column pricing grid), `service_screen.dart`, and `kyc_document_upload_screen.dart` (2x2 document grid).
  - **Batch D (Financial Management & Fleet Oversight — 5 screens)**: Upgraded `wallet_screen.dart` (Deep Navy Balance Hero card, side-by-side withdraw/deposit actions), `subscription_screen.dart` (highlighted Professional tier card with Best Value styling), `owner_fleet_map_screen.dart`, `owner_history_screen.dart` (added `ThemedTextField` search + `PillFilterBar` across completed/cancelled jobs), and `owner_reconciliation_queue_screen.dart` (added search + `PillFilterBar` category chips across distance/time/other disputes).
  - **Batch E (Employee Shell, Support & Communication — 8 screens)**: Upgraded `employee_jobs_screen.dart` and `employee_history_screen.dart` (integrated `RouteTimeline` 2-point route connectors with dock/bay notes and metrics), `employee_home_screen.dart` (3-tab persistent navigation container hosting jobs and history sub-views), `settings_screen.dart` (top Profile Summary card, grouped preference containers), `my_account_screen.dart`, `notifications_screen.dart`, `chat_screen.dart`, and `rating_screen.dart` (interactive gold star rating selector).
  - **Automated Test Coverage**: Added 40 unit and widget tests in `test/shared_widgets_test.dart` and updated auth/job tests for 100% pass across all 259 tests.
- **Commit SHA**: ``31ebcce8dd8284c098fe9e1bb4c5e10007ca2965``
- **Verification**: Verified via `dart format .`, `flutter analyze` (0 issues), `flutter test` (259/259 pass), RTL layout check with `ar_EG`, live backend connectivity against `https://api.logiclinkeg.tech`, `make docs-check`, and pre-push hooks gate. ✅

## Maps, Dialogs & Update Required Screen Design System Migration

- **Implementation Detail**:
  - **Live Tracking & Fleet Maps (`frontend/lib/screens/customer_job_map_screen.dart`, `frontend/lib/screens/owner_fleet_map_screen.dart`)**:
    - Replaced raw `CircularProgressIndicator` with `ThemedLoadingIndicator`.
    - Replaced raw `Material` floating overlay notices with `ThemedCard(variant: ThemedCardVariant.elevated)`.
    - Replaced raw marker typography styles with tokenized `AppTypography.labelMd.copyWith(fontSize: 10, fontWeight: FontWeight.bold)`.
    - Replaced raw reconnecting/error banners with `ThemedWarningBanner` and `ThemedErrorBanner`.
  - **Dialog Components (`frontend/lib/widgets/cancel_job_dialog.dart`, `frontend/lib/widgets/confirm_action_dialog.dart`)**:
    - `CancelJobDialog`: Replaced raw `TextField` with `ThemedTextField`; replaced raw action buttons with `SecondaryButton(isFullWidth: false)` and `PrimaryButton(isFullWidth: false, isDestructive: true, isLoading: _isSubmitting)`; replaced inline error text with `ThemedErrorBanner`.
    - `ConfirmActionDialog`: Replaced raw `TextButton`/`ElevatedButton` with `SecondaryButton(isFullWidth: false)` and `PrimaryButton(isFullWidth: false, isDestructive: isDestructive)`.
    - `PrimaryButton` (`frontend/lib/widgets/primary_button.dart`): Added `isDestructive: bool = false` parameter rendering filled `AppColors.error` background for destructive confirmation actions.
  - **Update Required Screen (`frontend/lib/screens/update_required_screen.dart`)**:
    - Replaced version comparison container with `ThemedCard`.
    - Replaced raw `ElevatedButton.icon` with `PrimaryButton`.
    - Replaced hardcoded padding and border radii with `AppSpacing` and `AppRadius` tokens.
  - **Widget Test Coverage (`frontend/test/cancel_job_dialog_test.dart`, `frontend/test/job_cancellation_test.dart`)**: Added automated tests covering `CancelJobDialog` rendering, validation, submission, and error states; updated button widget finders.
- **Commit SHA**: ``0091b8eb23f3be77f0681d976a08a7dcc1ecd825``
- **Verification**: Verified via `dart format .`, `flutter analyze` (0 issues), `flutter test` (212/212 pass), `make docs-check`, and pre-push hooks gate. ✅

## Subscription Screen Design System Migration

- **Implementation Detail**:
  - **Pending Payment Banner (`frontend/lib/screens/subscription_screen.dart`)**: Replaced hand-coded pending payment container with `ThemedWarningBanner` (semantically accurate for the non-blocking "Pending activation. Please contact support to complete payment." warning state).
  - **Plan Card Highlights (`frontend/lib/screens/subscription_screen.dart`)**: Migrated `_buildPlanCard` to use `ThemedCard(variant: highlighted ? ThemedCardVariant.highlighted : ThemedCardVariant.normal)` eliminating manual border-side and shadow overrides.
  - **Current Plan Inverted Header Card (`frontend/lib/screens/subscription_screen.dart`)**: Preserved intentional inverted solid primary styling (`ThemedCard(color: AppColors.primary)`) as it represents a dark hero container rather than an outlined card.
  - **Typography Standardization (`frontend/lib/screens/subscription_screen.dart`)**: Replaced raw `fontSize: 36` with `AppTypography.headlineLg.copyWith(fontWeight: FontWeight.bold)` (32pt headline token).
  - **Widget Test Coverage (`frontend/test/subscription_screen_test.dart`)**: Added automated widget test suite testing free tier active state, highlighted professional card, pending payment warning banner, and tier upgrade actions.
- **Commit SHA**: ``de9f1e93f787d12eadf9fdc10814bf592adc83d3``
- **Verification**: Verified via `dart format .`, `flutter analyze` (0 issues), `flutter test` (209/209 pass), `make docs-check`, and pre-push hooks gate. ✅

## KYC Document Upload & Owner Reconciliation Design System Migration

- **Implementation Detail**:
  - **KYC Upload Screen Standardization (`frontend/lib/screens/kyc_document_upload_screen.dart`)**:
    - Replaced hand-rolled `_buildApprovedLockedBanner` container with tokenized `ThemedSuccessBanner`.
    - Standardized hand-rolled "Uploaded" green status pill with tokenized `StatusBadge(status: 'uploaded', compact: true)` (extended `StatusBadge` in `frontend/lib/widgets/status_badge.dart` to support the `'uploaded'` status key).
    - Replaced raw `fontSize: 13` font override with formal token `AppTypography.bodySm` (added to `AppTypography` in `frontend/lib/core/theme.dart`).
    - Replaced raw `CircularProgressIndicator` box in slot action buttons with `SecondaryButton(isLoading: isUploading)` / `PrimaryButton(isLoading: isUploading)`.
  - **Owner Reconciliation Queue Screen Standardization (`frontend/lib/screens/owner_reconciliation_queue_screen.dart`)**:
    - Replaced raw `CircularProgressIndicator` with `ThemedLoadingIndicator`.
    - Replaced raw `fontSize: 18` override on order header with `AppTypography.titleMd.copyWith(color: AppColors.primary, fontWeight: FontWeight.bold)`.
    - Replaced raw `OutlinedButton.icon` / `ElevatedButton.icon` pair with `SecondaryButton(isFullWidth: false, isOutlined: true, isDestructive: true, icon: Icons.undo)` and `PrimaryButton(isFullWidth: false, icon: Icons.check_circle_outline)` side-by-side in `Row`. Extended `SecondaryButton` (`frontend/lib/widgets/secondary_button.dart`) to support `isDestructive` styling with `AppColors.error`.
  - **Test Suite Updates (`frontend/test/kyc_document_upload_screen_test.dart`, `reconciliation_queue_test.dart`)**: Updated KYC upload widget tests to verify standardized uppercase `StatusBadge` `'UPLOADED'` rendering alongside `ThemedSuccessBanner` lock state.
- **Commit SHA**: ``95ec302c6464f225d7602a2081791d5b28563bb5``
- **Verification**: Verified via `dart format .`, `flutter analyze` (0 issues), `flutter test` (205/205 pass), `make docs-check`, and pre-push hooks gate. ✅

## Design System Component Extensions (In-Row Sizing, ThemedCardVariant, ThemedBanner)

- **Implementation Detail**:
  - **In-Row Button Sizing (`frontend/lib/widgets/primary_button.dart`, `frontend/lib/widgets/secondary_button.dart`)**: Added `isFullWidth: bool = true` and `height: double? = 52` parameters to `PrimaryButton` and `SecondaryButton`. When `isFullWidth` is `false`, the button sizes to its intrinsic content width using `MainAxisSize.min` and unconstrained width, enabling side-by-side row placements while preserving full-width block defaults for all existing call sites.
  - **ThemedCard Variants (`frontend/lib/widgets/themed_card.dart`)**: Introduced `ThemedCardVariant` enum (`normal`, `highlighted`, `elevated`) with automatic token-driven border and elevation resolution. `highlighted` renders a 2px `AppColors.secondary` amber border with `shadowLevel2` (for featured subscription plans and promo cards); `elevated` renders `shadowLevel3` for floating map overlays; `normal` preserves 1px `outlineVariant` border with `shadowLevel1` by default.
  - **Unified ThemedBanner & Warning/Info Banners (`frontend/lib/widgets/themed_banner.dart`, `themed_error_banner.dart`, `themed_success_banner.dart`)**: Added unified `ThemedBanner` supporting `ThemedBannerType.error`, `ThemedBannerType.success`, `ThemedBannerType.warning`, and `ThemedBannerType.info` alongside dedicated `ThemedWarningBanner` and `ThemedInfoBanner` widgets with tokenized amber/blue styling, action buttons, and dismiss callbacks. Refactored `ThemedErrorBanner` and `ThemedSuccessBanner` to delegate to `ThemedBanner` with zero breaking changes to existing call sites.
  - **ThemedSnackBar Extensions (`frontend/lib/widgets/themed_success_banner.dart`)**: Added `ThemedSnackBar.showWarning` and `ThemedSnackBar.showInfo` floating toasts.
  - **Automated Widget Test Suite (`frontend/test/shared_widgets_test.dart`)**: Added test coverage verifying `isFullWidth` toggle, `ThemedCardVariant` styling/shadow levels, `ThemedWarningBanner`/`ThemedInfoBanner` dismiss/retry actions, and floating warning/info snackbars.
- **Commit SHA**: ``d7418b73176a14b05cba92d4119e7ad05a750dd0``
- **Verification**: Verified via `dart format .`, `flutter analyze` (0 issues), `flutter test` (205/205 pass), `make docs-check`, and pre-push hooks gate. ✅

## OTP-Verified Email Change Flow (POST /auth/email-change/request & POST /auth/email-change/confirm)

- **Implementation Detail**:
  - **Backend (`auth-service`)**:
    - `models/models.go`: Added `EmailChangeRequest`, `EmailChangeConfirmRequest`, and `PendingEmailChange` data models.
    - `store/mongodb.go`: Created `pending_email_changes` collection with a unique index on `user_id`. Added `SetPendingEmailChange` (AES-256-GCM encrypts OTP, 5-min expiration, upserts record), `GetPendingEmailChange`, `GetAndConsumePendingEmailChange` (validates OTP via constant-time comparison, checks expiration, atomically deletes record on success), and `UpdateEmail`. Updated `StartOTPCleanup` worker to periodically purge expired pending email changes.
    - `handlers/auth.go`: Implemented `POST /auth/email-change/request` (validates JWT, email format, non-sameness, and case-insensitive email uniqueness check against existing users; rate-limits by IP and user ID; generates 6-digit OTP and dispatches to new email) and `POST /auth/email-change/confirm` (validates 6-digit OTP, updates user email in MongoDB, consumes pending record, and issues fresh signed JWT token reflecting updated email claim).
    - `handlers/email_change_test.go`: Added unit test suite covering full lifecycle happy path, duplicate/taken email conflict (409), current email request (400), wrong/expired OTP (401), rate-limiting (429), and unauthenticated access (401).
  - **Frontend (Flutter)**:
    - `AuthProvider` (`frontend/lib/providers/auth_provider.dart`): Added `requestEmailChange(newEmail)` and `confirmEmailChange(otp)` methods with error handling, loading states, and automatic local user/token storage updates upon successful email confirmation.
    - `MyAccountScreen` (`frontend/lib/screens/my_account_screen.dart`): Replaced static read-only email note with an interactive "Change Email" action button triggering a two-step `EmailChangeDialog` (Step 1: enter new email -> call request endpoint; Step 2: enter 6-digit OTP code -> call confirm endpoint with dev_otp auto-fill support in local mode). Updated `myAccountEmailNote` and added localized strings in `app_en.arb` and `app_ar.arb`.
    - `my_account_screen_test.dart`: Added widget tests for the `EmailChangeDialog` flow (validation, request, OTP entry, success snackbar, and dialog dismissal).
- **Commit SHA**: ``217be08c0407a560bca20a89d556d2ab35442a35``
- **Verification**: Verified via Go unit test suite (`go test ./...` in `auth-service`, 100% pass), `flutter analyze` (0 issues found), `flutter test` (100% pass, 194/194 tests passed), `make docs-check`, and `.githooks/pre-push` gate exit code 0. ✅

## Owner Home Screen Settings Navigation Duplication Removal

- **Implementation Detail**:
  - **Duplicate Navigation Path Elimination (`frontend/lib/screens/home_screen.dart`)**: Audited role-branching logic in `home_screen.dart`. Removed the duplicate top AppBar settings `IconButton` (`key: const Key('settings_button')`) from the tabbed Owner role branch (`isOwner == true`), making Settings reachable exclusively via the bottom navigation bar (`owner_nav_tab_settings`).
  - **Preserved Non-Tabbed Fallback Access**: Retained the AppBar settings `IconButton` in the fallback non-tabbed branch (`!isOwner`) where no bottom navigation bar exists, preserving Settings access for basic/unrecognized roles.
- **Commit SHA**: ``20b66174a93713d3a5f35bdb2095614e863f0684``
- **Verification**: Verified via `grep -n "Icons.settings"` (0 duplicate access paths remaining), `flutter analyze` (0 issues found), `flutter test` (100% pass, 191/191 tests passed), `make docs-check`, and `.githooks/pre-push` gate exit code 0. ✅

## Enterprise UI/UX Polish & Frontend Hardening Pass

- **Implementation Detail**:
  - **1. Raw Numeric Coordinates Removal**: Replaced raw decimal coordinate strings (`"${_customerLat.toStringAsFixed(4)}, ${_customerLon.toStringAsFixed(4)}"`) across `customer_marketplace_screen.dart`, `job_status_screen.dart`, `employee_jobs_screen.dart`, and `service_screen.dart` with neutral map preview labels (`l10n.customerMarketplaceChooseMap`, `"📍 Delivery Location"`, `"📍 Service Location"`).
  - **2. Streamlined Marketplace Filter Bar**: Restructured `CustomerMarketplaceScreen` control panel into a clean 2-row layout separating Location/Radius controls from Category/Sort filters, preserving widget keys (`choose_location_map_button`, radius field, category, sort dropdowns) while eliminating visual crowding.
  - **3. WCAG AA Compliant Dark Mode Contrast Pass**: Replaced `ColorScheme.fromSeed` generated Material scheme in `quickDeliveryDarkTheme` (`lib/core/theme.dart`) with explicit, hand-tuned dark mode color scheme tokens (`surface: Color(0xFF0F172A)`, `onSurface: Color(0xFFF8FAFC)` with 15.8:1 contrast, `onSurfaceVariant: Color(0xFFCBD5E1)` with 10.5:1 contrast, `primary: Color(0xFFFFC107)` with 13.5:1 contrast, `scaffoldBackgroundColor: Color(0xFF0A0E17)`).
  - **4. Brand Name Translation Exclusion**: Consolidated fixed brand name constant `quickDeliveryAppName = 'Quick Delivery'` in `lib/core/constants.dart`. Removed localized `"appName"` from `app_en.arb` and `app_ar.arb` and updated composite string templates (`signupSubtitle`, `quickDeliveryDashboard`, `ownerHomeTabTitleDashboard`) to keep the brand name un-localized across all locales.
  - **5. Button Auto-Scaling & Multi-Line Text Wrapping**: Added `maxLines: 2` support and `FittedBox(fit: BoxFit.scaleDown)` font-size auto-scaling inside `PrimaryButton` and `SecondaryButton` to prevent long localized labels from truncating with ellipsis.
  - **6. Interactive Owner Image Upload Section**: Replaced raw text URL field `_photoUrlController` in `OwnerConfigurationScreen` with an interactive image upload container featuring a 64x64dp preview thumbnail card, placeholder fallback icon, image URL/path display, and `OutlinedButton.icon` (`owner_config_pick_image_button`) calling `_pickImage`.
  - **7. Form Validator Hardening & Accuracy Suite**: Audited and hardened form field validators across `signup_screen.dart`, `login_screen.dart`, `forgot_password_screen.dart`, and `employee_screen.dart`. Enforced precise email regex (`r'^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$'`), 3-30 character username bounds with Arabic/Latin Unicode support (`r'^[a-zA-Z0-9_\s\u0600-\u06FF]+$'`), and clear localized error messages. Created unit test suite `frontend/test/form_validators_test.dart`.
- **Commit SHAs**: ``4396883a214a65551e97cc4a57a472227c82a2fa``, ``f669ab9c62b196c6d8d7366f979125b6fa1fb793``, ``1562d0cc584d9ee3927b8ebfa3cae49c38250e92``, ``e76082644256a7472bede50605cf21682a89fb20``, ``5f428f86256b5c0772739a0a1f471f01567c8958``, ``e393590a96f825526c0c832795700417efe446bc``, ``5962e9d0b6025dcf5af3ee0155e746bc9d9b2737``
- **Verification**: Verified via `flutter analyze` (0 issues found), `flutter test` (100% pass, 191/191 tests passed), `make docs-check`, and `.githooks/pre-push` gate exit code 0. ✅

## Phase 5 Performance Perception & Skeleton Loading States (UI/UX Roadmap)

- **Implementation Detail**:
  - **Skeleton Shimmer Primitive (`frontend/lib/widgets/skeleton_loader.dart`)**: Built reusable shimmer placeholder animation block (`SkeletonLoader`) driven by `AppMotion.durationSlow` loop animation and `AppColors.outlineVariant` gradient sweep. Accepts configurable width, height, and border radius (`AppRadius`) parameters.
  - **Per-Screen Card Geometry Skeletons**: Built 4 exact-geometry card skeleton widgets matching real card dimensions, padding, avatars, and layout bounds: `MarketplaceCardSkeleton`, `HomeDashboardSkeleton`, `EmployeeJobCardSkeleton`, and `WalletScreenSkeleton`.
  - **Animated Cross-Fade Transitions**: Wired `AnimatedSwitcher` (`AppMotion.durationMedium`, `AppMotion.curveStateChange`) across initial async loading states in `customer_marketplace_screen.dart`, `home_screen.dart`, `employee_jobs_screen.dart`, and `wallet_screen.dart`. Preserved existing `RefreshIndicator` pull-to-refresh spinner behavior for subsequent updates.
  - **Widget & Unit Test Suite (`frontend/test/skeleton_loader_test.dart`)**: Created 9 widget & state transition tests verifying skeleton rendering on initial load, provider state transitions, and smooth cross-fade to real content.
- **Commit SHA**: ``cf957f56a6342a9f02dfb1d9afbe61b1004ed881``
- **Verification**: Verified via `flutter analyze` (0 issues found), `flutter test` (100% pass, 186/186 tests passed), live backend health check against `https://api.logiclinkeg.tech/health` (HTTP 200 OK), `make docs-check`, and `.githooks/pre-push` gate exit code 0. ✅

## ADR-0017 Zero-Commission Subscription-Only Revenue Model & Gateway Readiness

- **Implementation Detail**:
  - **Zero-Commission COD Completion**: Created `CompleteCODJob` in `store/mongodb.go` for pure cash collection logging with 0 wallet mutation. Updated `CompleteJob` COD path and `ResolveReconciliation` to log collection timestamps without wallet balance deduction.
  - **100% Electronic Payment Credits**: Updated `ReleaseEscrowWithSplit` in `store/mongodb.go` to release 100% of escrow balance to tenant owner withdrawable balance with 0% platform commission. Set default platform fee percentage to 0.0%.
  - **Owner Payout Request Capability**: Added `PayoutRequest` model, `payout_requests` MongoDB collection, and store methods (`CreatePayoutRequest`, `GetPayoutRequests`). Exposed endpoints `POST /users/wallet/payout/request` and `GET /users/wallet/payout/requests` with IDOR owner authorization and withdrawable balance checks.
  - **Gateway-Ready Feature Flag**: Added `ELECTRONIC_PAYMENTS_ENABLED` feature flag to `config.go` (defaulting to `false`). Gated non-COD payment methods in `TrackJob`.
  - **Test Suite (`services/user-service/internal/handlers/payout_and_cod_zero_fee_test.go`)**: Built unit tests `TestCODZeroFeeCompletion`, `TestOwnerPayoutRequestFlow`, and `TestElectronicPaymentsFeatureFlag`. Updated `escrow_state_audit_test.go` and `handlers_test.go` for 0% commission assertions.
- **Commit SHA**: ``63d300dbca13738da64edaaa18ec9d43292e0e44``
- **Verification**: Verified via `gofmt`, `go build`, `go vet`, and `go test -v ./...` (100% test pass). ✅

## Phase 15 (b) Customer Home Redesign & (d) Employee Capability Audit & Screen Redesign (ADR-0014)

- **Implementation Detail**:
  - **Employee Capability Audit (`docs/frontend/EMPLOYEE_CAPABILITY_AUDIT.md`)**: Audited all 11 employee-gated backend endpoints across `user-service`, `auth-service`, `notification-service`, and `chat-service`. Identified 2 reachability gaps in `EmployeeJobsScreen`: (1) Employee Chat missing card action button, and (2) Verification Upload (`POST /auth/kye/upload`) missing entry point. (Commit `8afbc4c`).
  - **Customer Home 4-Tab Redesign (`frontend/lib/screens/customer_home_screen.dart`)**: Restructured customer role interface around a persistent 4-tab bottom navigation bar (`NavigationBar` with `IndexedStack` lazy tab hydration preserving scroll positions). Tabs: Home (dashboard with greeting, 4 quick access category tiles for Delivery, Ride, Shipping, and Browse All, recent activity summary card, and quick booking banner), Services (relocated marketplace directory), History (relocated customer orders list), and Settings. Embedded persistent top app bar with notification bell. (Commit `ebdbf1a`).
  - **Employee Capabilities Screen Redesign (`frontend/lib/screens/employee_jobs_screen.dart`)**: Resolved reachability gaps by adding Verification Documents icon button (`key: Key('employee_verification_button')`) in AppBar navigating to `KycDocumentUploadScreen` and Chat button (`key: Key('employee_chat_button_<job_id>')`) on active job cards navigating to `ChatScreen`.
  - **Widget & Unit Tests**: Created `frontend/test/customer_home_screen_test.dart` and `frontend/test/employee_jobs_screen_audit_test.dart`.
- **Commit SHAs**: `8afbc4c` (Audit), `ebdbf1a` (Implementation)
- **Verification**: Verified via `flutter analyze` (0 issues found), `flutter test` (126/126 full test suite pass), live backend health check against `https://api.logiclinkeg.tech`, and `make docs-check`. ✅

## Self-Service Profile Update & Frequent Addresses (PATCH /auth/user - ADR-0014)

- **Implementation Detail**: Extended `User` model (`services/auth-service/internal/models/models.go`) with `FrequentAddresses []string` and added `UpdateProfileRequest` DTO. Built `PATCH /auth/user` handler in `auth-service` (`services/auth-service/internal/handlers/auth.go`) allowing authenticated users to update their `username`, `phone`, and `frequent_addresses` (capped at max 10 entries). Enforced strict IDOR protection by deriving target user ID solely from validated JWT claims (rejecting mismatched payload user IDs with 403 Forbidden) and stripping/ignoring sensitive field smuggling (`email`, `password`, `role`, `kyc_status`). Created test suite in `services/auth-service/internal/handlers/user_profile_test.go`. Regenerated `docs/APPLICATION_MAP.md` via `make docs`.
- **Commit SHA**: ``ad55855bf797c7c4acbf840a2a42f8a0c8483ca2``
- **Verification**: Verified via `gofmt -w .`, `go build ./...`, `go vet ./...`, `go test ./...`, `gosec`, and `make docs-check`. ✅

## Service Model Owner Configuration Fields & UpdateService Handler (ADR-0014)

- **Implementation Detail**: Extended `Service` model (`services/user-service/internal/models/models.go`) with `PhotoURL`, `Address`, `WorkingHours`, and `CoverageRadiusKM`. Extended `CreateServiceRequest` and added `UpdateServiceRequest` DTOs. Built `UpdateService` handler in `user-service` (`services/user-service/internal/handlers/handlers.go`) and MongoDB store (`UpdateService`), supporting `PUT /users/services` and `POST /users/services/update` with KYC approval checks and IDOR tenant ownership protection. Built unit test suite (`services/user-service/internal/handlers/service_owner_config_test.go`) verifying service creation with new fields, updating existing service fields, backward compatibility for legacy payloads omitting new fields, and IDOR protection. Regenerated `docs/APPLICATION_MAP.md` via `make docs`.
- **Commit SHA**: ``405d0de263d2f8fd6e554800caa565b7cf311238``
- **Verification**: Verified via `gofmt -w .`, `go build ./...`, `go vet ./...`, `go test ./...`, and `make docs-check`. ✅

## Interactive Map-Based Location Picker (ADR-0014 Decision #5)

- **Implementation Detail**: Implemented interactive map-based location picker replacing legacy Latitude/Longitude text input fields in `customer_marketplace_screen.dart`. Created reusable `LocationPickerMap` widget (`frontend/lib/widgets/location_picker_map.dart`) built with `flutter_map`, `latlong2`, and `geolocator`. Reused `requestLocationPermission()` helper from `core/location_permission.dart` for a "Use My Location" re-center button (defaulting to Cairo `30.0444, 31.2357` if permission is denied or service disabled). Integrated into `customer_marketplace_screen.dart` via a centered Dialog presenting the interactive map and a "Confirm Location" button, updating latitude/longitude state used by `fetchServices()` and job booking navigation while preserving compact Radius (KM) input. Created widget tests in `frontend/test/location_picker_map_test.dart` and `frontend/test/customer_marketplace_screen_test.dart`.
- **Commit SHA**: ``0e355d5fa55f61579beaacf53c130c741ee6918d``
- **Verification**: Verified via `flutter analyze` (0 issues found), `flutter test` (117/117 full test suite pass), `make docs-check`, and `.githooks/pre-push` gate validation. ✅

## Unified Settings Screen (Account Action Center) & Theme Persistence (ADR-0014 Part 1)

- **Implementation Detail**: Implemented Part 1 of the Unified Settings screen per ADR-0014. Created `ThemeProvider` (`frontend/lib/providers/theme_provider.dart`) managing dynamic `ThemeMode` (Light, Dark, System) and persisting choices across app restarts via `FlutterSecureStorage` under key `theme_mode`. Wired `ThemeProvider` into `main.dart` `MultiProvider` and `MaterialApp`. Created `SettingsScreen` (`frontend/lib/screens/settings_screen.dart`) featuring: (1) 3-way SegmentedButton theme mode selector, (2) Language row with "Coming Soon" badge and feedback snackbar, (3) Role-conditional sections ("Owner Configuration" for owner, "My Account" for customer/user, omitted for employee) with "Coming Soon" badges, (4) Support section ("Customer Service") with coming-soon feedback and `// TODO: wire to POST /chat/tickets once built` comment, and (5) Centralized red Logout button calling `logoutAndClearProviders`. Replaced duplicated Logout buttons in `home_screen.dart`, `customer_marketplace_screen.dart`, and `employee_jobs_screen.dart` with a single Settings gear icon. Created unit/widget test suite in `frontend/test/settings_screen_test.dart`.
- **Commit SHA**: ``88a392ebe86aabe97315c95cab6f56be3234cee5``
- **Verification**: Verified via `flutter analyze` (0 issues found) and `flutter test` (112/112 unit & widget tests pass cleanly). ✅

## Frontend Batch 1 Auth & Token Lifecycle Wiring

- **Implementation Detail**: Implemented full Auth & Token Lifecycle wiring (Batch 1 of `FRONTEND_INTEGRATION_SCOPE.md`). Updated `ApiClient` (`frontend/lib/core/api_client.dart`) with a concurrency-locked HTTP 401 response interceptor that executes silent `/auth/refresh` calls using current JWT, retries original requests on success, and invokes `onAuthFailed` on failure. Extended `AuthProvider` (`frontend/lib/providers/auth_provider.dart`) with `logout()` (calling `POST /auth/logout` and unregistering FCM device token), `forgotPassword(email)` (calling `POST /auth/forgot-password`), and `resetPassword(email, otp, newPassword)` (calling `POST /auth/reset-password`). Created `ForgotPasswordScreen` and `ResetPasswordScreen` following existing OTP/themed UI conventions (`ThemedTextField`, `PrimaryButton`, `ThemedErrorBanner`). Added "Forgot password?" link to `LoginScreen` and wired `logoutAndClearProviders` across all main role screens (`home_screen.dart`, `customer_marketplace_screen.dart`, `employee_jobs_screen.dart`). Updated `STATUS.md` file tracking index. Verified end-to-end against live backend at `https://api.logiclinkeg.tech`.
- **Commit SHA**: ``272294b8b51621928c08c7ee649c0d8e65255889``
- **Verification**: Verified via `flutter test` (46/46 full suite pass), `flutter analyze` (0 issues), live backend `curl` responses (`POST /auth/forgot-password` 200 OK, `POST /auth/reset-password` 401 on invalid OTP, `POST /auth/refresh` 401 on invalid JWT, `POST /auth/logout` 401 on invalid JWT), and pre-push hook validation (`.githooks/pre-push` gate exit code 0). ✅

## Frontend Owner Escrow Reconciliation Review Screen & Provider Implementation

- **Implementation Detail**: Implemented Flutter frontend Owner Escrow Reconciliation Review screen and provider consuming backend endpoints `GET /users/jobs/reconciliation-queue` and `POST /users/jobs/reconciliation-resolve`. Created `ReconciliationJob` model (mapping `escrowFailureReason` to human-readable explanations like "Distance mismatch — under 70% of booked distance"), `ReconciliationProvider` (with queue fetching and resolution execution, surfacing 409 conflict and 429 rate-limit responses explicitly), and `OwnerReconciliationQueueScreen` (card list with detailed notes, locked escrow amounts, empty/loading states, and confirmation dialogs before fund movement). Wired provider in `main.dart` and added navigation entry points in `home_screen.dart` (AppBar icon & dashboard metric card).
- **Commit SHA**: ``cd94f15851ca13b561f05aad65b424e598461f22``
- **Verification**: Verified via `flutter analyze` (0 issues found), `flutter test test/reconciliation_queue_test.dart` (5/5 widget tests pass), `flutter test` (all pass), `make docs-check`, and `.githooks/pre-push` gate (exit code 0). ✅

## Admin/Owner Escrow Reconciliation Review Endpoints Implementation

- **Implementation Detail**: Implemented owner/admin escrow reconciliation queue review and resolution endpoints in `user-service`. Added `GET /users/jobs/reconciliation-queue` for tenant owners to list jobs in status `escrow_reconciliation_required` with full context (`ReconciliationNote`, `EscrowFailureReason`, `LockedEscrowAmount`). Added `POST /users/jobs/reconciliation-resolve` accepting resolution decisions (`release_to_employee` or `refund_to_customer`), executing fund release/refund via existing wallet/escrow methods, updating job status and reconciliation fields, and shipping security audit events (`ESCROW_RECONCILIATION_RESOLVED`). Enforced strict owner role gating (`resolveTokenWithRole`), tenant isolation IDOR protection, identity-based rate limiting (30 req/min), and status idempotency (409 Conflict on double resolution). Added `{owner_id, status}` index to MongoDB store (`GetReconciliationQueueByOwner`). Updated ADR-0007 tradeoffs to reflect completed Redis throttle migration.
- **Commit SHA**: ``cba5f6c82dcd85cd4192261f5c9d973b12faaf21``
- **Verification**: Verified via `go test ./services/user-service/internal/handlers -run "TestGetReconciliationQueue|TestResolveReconciliation"` (8/8 subtests pass), `go test ./services/user-service/internal/handlers/...` (all pass), `make docs-check`, `gofmt -l .`, and `.githooks/pre-push` gate (exit code 0). ✅

## ADR-0008 Live Employee Map Tracking Backend & End-to-End Verification

- **Implementation Detail**: Implemented backend support for ADR-0008 Live Employee Map Tracking across microservices. Extended `canAccessChannel` in `services/chat-service/internal/handlers/chat.go` to authorize `"fleet:<owner_id>"` channel subscriptions for users with the `"owner"` role. Wired `UpdateJobLocation` in `services/user-service/internal/handlers/handlers.go` to send background HTTP location broadcast POST requests to `chat-service` for BOTH `"job:<job.ID>"` and `"fleet:<job.OwnerID>"`. Added `active_only=true` query filtering to `GET /users/jobs/owner` for initial fleet hydration. Added `CurrentLocation` field to `OwnerJobResponse` DTO and `NewOwnerJobResponse` mapping. Built `TestADR0008_E2E_LiveEmployeeMapTracking` non-mocked integration test verifying real WebSockets connections, `"fleet:<owner_id>"` channel subscription authorization, and real-time location update broadcasts. Updated ADR-0008 status to Accepted.
- **Commit SHA**: ``17ebd52e1d88246c5141f793abfd08c5515cc133``
- **Verification**: Verified via `go test ./services/chat-service/...` (`TestCanAccessChannel` 11/11 subtests pass), `go test ./services/user-service/...` (`TestADR0008_E2E_LiveEmployeeMapTracking` passes cleanly), `gofmt -l .`, `make docs-check`, `flutter analyze` (0 issues), and `flutter test` (10/10 tests pass). ✅

## ADR-0008 Live Employee Map Tracking Frontend Implementation

- **Implementation Detail**: Implemented ADR-0008 Flutter frontend screens, provider, and models for live employee map tracking using `flutter_map` (v7.0.2) and OpenStreetMap raster tiles with required custom `User-Agent` header (`QuickDeliveryApp/1.0`) and configurable compile-time tile URL template (`MAP_TILE_URL`). Created `OwnerFleetMapScreen` for tenant owners (subscribing to `fleet:<owner_id>` WebSocket stream with initial state hydration via `GET /users/jobs/owner`) and `CustomerJobMapScreen` for customer active job tracking (subscribing to `job:<job_id>` WebSocket stream with initial state hydration via `GET /users/jobs/get`). Added `MapTrackingProvider` with initial HTTP hydration and WebSocket streaming, exponential backoff reconnection, and connection status banners.
- **Commit SHA**: ``7e3c3eb59faaab14f1d576ac217a50e221e3e116``
- **Verification**: Verified via `flutter analyze` (0 issues) and `flutter test` (6 new widget unit tests in `map_tracking_test.dart` passing cleanly). ✅

## Negotiable Transport Pricing Handler Wiring & Endpoints

- **Implementation Detail**: Updated `TrackJob` for `transport` category services to initialize `JobStatusAwaitingPriceResponse`, compute `SuggestedPrice`, validate optional customer initial proposal, and defer escrow locking. Added endpoints `POST /users/jobs/propose-price` (single-shot proposal enforcement, ±50% bound check, 5m expiry timer) and `POST /users/jobs/respond-price` (accept sets `AgreedPrice` and activates job; decline cancels with `price_disagreement`). Implemented lazy proposal expiry in `GetJob` and proposal endpoints. Added unit test suite `TestNegotiableTransportPricing`.
- **Commit SHA**: ``036901ba292a73d2bf67cd14603f643d5d25e74c``
- **Verification**: Verified via `gofmt -l .`, `go vet ./...`, `go test ./... -v -race -count=1`, `make docs-check`, and pre-push CI gate. ✅

## Negotiable Transport Pricing Data Model Foundation

- **Implementation Detail**: Added negotiable pricing fields to `Job` struct (`SuggestedPrice`, `ProposedPrice`, `ProposedBy`, `AgreedPrice`, `PriceProposalExpiresAt`), defined explicit `JobStatusAwaitingPriceResponse` enum state, and implemented `ValidPriceProposal` validation helper enforcing bounds $[0.5 \times P_{\text{system}}, 1.5 \times P_{\text{system}}]$.
- **Commit SHA**: ``beac4e3030b1909cbc08ee6cdefe32923198b185``
- **Verification**: Verified via `go test ./... -v -race -count=1` from `services/user-service` passing all table-driven unit tests. ✅

## Owner Employee Listing Endpoint (GET /auth/employees)

- **Implementation Detail**: Added GET /auth/employees endpoint letting tenant owners list all employees registered under their account. Authenticated via JWT (Authorization Bearer header or owner_token query parameter), IDOR-protected by resolving owner ID directly from claims, returns employee ID, username, email, is_active status (including frozen accounts), and created_at while omitting sensitive fields. Protected by Redis-backed rate limiting (30 req/min per owner).
- **Commit SHA**: ``13e6c2b832667cec57135811e3a122727b730eea``
- **Verification**: Verified via auth-service unit tests (TestGetEmployees) and E2E curl testing against Docker stack. ✅

## COD Platform Fee Overdraft

- **Implementation Detail**: Deducts 15% platform fee directly from Owner e-wallet upon job completion, allowing negative balances.
- **Commit SHA**: ``6edf1b7c825b37cc15b16dbc348026c4b689724b``
- **Verification**: Verified in `user-service/internal/store/mongodb.go`. ✅

## Rating & Comment System

- **Implementation Detail**: Rating and comment submissions on completed jobs with average rating queries.
- **Commit SHA**: ``6edf1b7c825b37cc15b16dbc348026c4b689724b``
- **Verification**: Verified in `user-service/internal/handlers/handlers.go`. ✅

## Job Cancellation & Escrow Refund

- **Implementation Detail**: Added job status cancelled, CancelJob handler, validation checks, and automatic escrow refund to owner.
- **Commit SHA**: ``6edf1b7c825b37cc15b16dbc348026c4b689724b``
- **Verification**: Verified via user-service integration tests. ✅

## Live Location Tracking

- **Implementation Detail**: Broadcast real-time employee locations via WebSockets to owner and client.
- **Commit SHA**: ``6b473a730fa632e45dea42335c2b899488e0aad3``
- **Verification**: Verified via integration tests and E2E simulation. ✅

## Redis Rate Limiting Stage 1: Wrapper & Config

- **Implementation Detail**: Created shared ratelimit package wrapping Redis client with atomic Lua scripts, and updated all 5 config packages to load REDIS_URI.
- **Commit SHA**: ``b8e33bf7f793d6bcf4a67927a4db4bc182daf275``
- **Verification**: Verified via compilation and unit tests. ✅

## Redis Rate Limiting Stage 2: api-gateway

- **Implementation Detail**: Migrated the api-gateway edge rate limiter to use the Redis-backed wrapper.
- **Commit SHA**: ``198123af7a0597195afc587c036b29bd42ee15b3``
- **Verification**: Verified via compilation. ✅

## Redis Rate Limiting Stage 3: auth-service

- **Implementation Detail**: Migrated the auth-service dual-key (IP + email) rate limiter to use Redis.
- **Commit SHA**: ``a1011c78986282bc86368cac253804b2b04a79d5``
- **Verification**: Verified via compilation and test execution. ✅

## Redis Rate Limiting Stage 4: chat, user & notification services

- **Implementation Detail**: Migrated rate limiters in chat, user, and notification services to use Redis-backed wrapper.
- **Commit SHA**: ``315a0aa7cf056b4782759c5b6c5c75d46792e5e5``
- **Verification**: Verified via compilation and test execution. ✅

## Redis Rate Limiting Stage 6: Verification & Concurrency Tests

- **Implementation Detail**: Created concurrency and cross-instance rate limit tests, and ran full test suite verification.
- **Commit SHA**: ``a24759a6621f053c202fdcfeded9e0c1117be9c8``
- **Verification**: Verified via integration and concurrency tests. ✅

## Resilience Stage 1: Wrapper Client

- **Implementation Detail**: Created shared resilience package implementing retry-with-backoff + jitter and circuit-breaker wrapper around http.Client.
- **Commit SHA**: ``d44b18ef176d2a3877d065376f67ecad374afe27``
- **Verification**: Verified via compilation. ✅

## Resilience Stage 2 & 3: Wiring & Fail-Closed Errors

- **Implementation Detail**: Wired separate circuit breaker and retry instances into internal HTTP clients and proxies, returning 503 Service Unavailable and failing closed on timeouts.
- **Commit SHA**: ``d81e578f9c6c7042cea715d7f6eba8a57922764f``
- **Verification**: Verified via compilation and test execution. ✅

## Resilience Stage 4: Observability & Health Integration

- **Implementation Detail**: Configured structured logs for circuit breaker transitions and exposed dependency breaker status on /health endpoints.
- **Commit SHA**: ``c6a6013cd021e518650a80280b29aa6d298f8c95``
- **Verification**: Verified via compilation and test execution. ✅

## Resilience Stage 5: Resilience Tests & Verification

- **Implementation Detail**: Created unit and integration tests verifying retry limit capping, circuit breaker trip/recovery transitions, and fail-closed security properties.
- **Commit SHA**: ``c7a5049f90956626b333ea1fbaf1dfcc593fc5b4``
- **Verification**: Verified via integration tests. ✅

## Complaint Routing Stage 1: Data Model

- **Implementation Detail**: Added database collections, Go model structs, and indexes for support agents and complaint tickets in chat-service store.
- **Commit SHA**: ``d4d6e95a5a2d2dec1ca4ed2cc0b91ddc5ac41a0c``
- **Verification**: Verified via compilation. ✅

## Complaint Routing Stage 3, 4, 5: WebSocket & HTTP Wiring

- **Implementation Detail**: Wired complaint ticket channel/access checks into chat WebSocket/Hub, added structured security audit logging, and applied Redis rate limiter.
- **Commit SHA**: ``e211e6dc8c79bf271e66f6fe63b54e5d38598a28``
- **Verification**: Verified via compilation. ✅

## Complaint Routing Stage 6: Concurrency & Access Tests

- **Implementation Detail**: Added unit and concurrency tests proving atomic support agent assignment, queueing, and IDOR mitigation for ticket access.
- **Commit SHA**: ``16dc62ede98c8bb0ce5aaf41ceea267e0cbe11c7``
- **Verification**: Verified via test execution. ✅

## KYB/KYE Data Model

- **Implementation Detail**: Extended auth-service User model to support IDFrontDoc, IDBackDoc, SelfieDoc, BusinessProofDoc, and review metadata.
- **Commit SHA**: ``d4d6e95a5a2d2dec1ca4ed2cc0b91ddc5ac41a0c``
- **Verification**: Verified via compilation. ✅

## KYB/KYE Local Storage

- **Implementation Detail**: Created local-disk storage implementation (securing document files on disk and generating short-lived signed token URLs).
- **Commit SHA**: ``2fc19e412253afda248acab62720bdaa2bbe9da4``
- **Verification**: Verified via compilation. ✅

## KYB/KYE Uploads & Reviews

- **Implementation Detail**: Implemented file validation, multipart uploads, pending submissions list, review gating, signed document views, and audit logging.
- **Commit SHA**: ``35dab58ce5cc4150e778b32c1ca66c66de43431e``
- **Verification**: Verified via integration tests. ✅

## Reviewers Collection

- **Implementation Detail**: Added reviewers collection, unique token indexing, and query/insert methods in auth-service store.
- **Commit SHA**: ``1f46ed23763eca30135f43afdd0f52589174ec0f``
- **Verification**: Verified via compilation. ✅

## Username Field & Validation

- **Implementation Detail**: Added `Username` field to the `User` model and `SignupRequest` structs (required, not omitempty). Added a validation check to `Signup` handler requiring 3-30 character username length (measured by runes to support multi-byte strings) and allowed character whitelist supporting both Latin and Arabic scripts (U+0600–U+06FF) alongside spaces, digits, and underscores, while blocking unsafe injection strings. Enforced global uniqueness on `username` via a MongoDB unique index in `ensureIndexes`, returning clear, differentiated errors (`username already taken` vs `email already registered`) on duplicate key conflicts.
- **Commit SHA**: ``7fa065a742bb209cfc8fe9e0a13a960495066bf0``
- **Verification**: Verified via `TestSignupUsernameValidation` covering success, missing, short/long, invalid chars, valid Arabic, mixed Arabic/Latin, XSS tag rejection, and differentiated duplicate-key errors. ✅

- **Implementation Detail**: Updated `GET /auth/user` response to return `username`. Updated `GET /auth/kyb-kye/pending` (`GetPendingKYBKYESubmissions`) response to return `username` per submission. Updated `chat-service` to cache usernames upon WebSocket handshake (refreshed at connection init time or every 60 seconds on cache expiry), attach it to WebSocket clients, and embed `sender_username` inside real-time messages and the persisted database schema as a point-in-time snapshot captured at send-time (historical messages preserve the username active when sent). Support agents are assigned a fallback display name matching `Agent <agent_id>` because they are system operators who do not have a standard `models.User` record.
  On the frontend: added a username input field to the signup and employee registration forms with rune-aware length check and dynamic RTL text direction detection for Arabic script input. Updated `UserProfile` and `ChatMessage` Dart models to parse `username` and `sender_username` respectively. Propagated the username display to the chat screen (with agent/legacy user fallbacks), home dashboard banners, profile detail tables, and employee dashboard screen.
  
  *Security & Minimal Disclosure Design*: To resolve employee usernames on the job status screen client-side without exposing sensitive attributes (such as `kyc_status`, `role`, `tenant_id`, `email`), a scoped public profile endpoint (`GET /auth/user/public-profile`) was introduced. It requires a valid signed requester token and returns only the target user's `id` and `username` (public display name lookups are allowed, but sensitive account data is strictly protected from disclosure).
- **Commit SHA (backend)**: `0c7930212a897a3f31daa42dab802597089fd0f5`
- **Commit SHA (frontend)**: `74ffbb7e4d269c405b6caff4c883459430508e22`
- **Verification**: Verified via backend integration tests in `auth-service` and `chat-service`, and Flutter widget tests in `widget_test.dart` asserting signup validation logic and chat sender name rendering. ✅

## Programmatic Dark Theme

- **Implementation Detail**: Added programmatic dark theme support to the Flutter frontend application using `quickDeliveryDarkTheme`. Seeded the dark scheme from `Color(0xFF0D1321)` with `Brightness.dark`, overriding the `secondary` role to preserve the brand gold (`Color(0xFFFFC107)`). Configured `MaterialApp` with both light and dark themes and set `themeMode` to `ThemeMode.system`.
- **Commit SHA**: ``149c3a823908a144511f1226767f17d4505ee80b``
- **Verification**: Verified via `flutter analyze` and widget tests confirming clean compilation and theme initialization. ✅

## Server-Sent Events Notifications

- **Implementation Detail**: Built the SSE notifications screen (Phase 6 - SSE) on the frontend. Created `NotificationModel` and `NotificationsProvider` to subscribe to the API Gateway proxied SSE stream `/notifications/stream?token=<token>` using the `flutter_client_sse` package. Implemented `NotificationsScreen` with category chip filtering, chronological group splits (Today, Yesterday, Earlier), dynamic connection status/errors banner, and deep-link tracking to `JobStatusScreen`. Registered the provider in `main.dart` and added a notification bell icon with an unread badge to dashboard AppBars in `home_screen.dart`, `customer_marketplace_screen.dart`, and `employee_jobs_screen.dart`.
- **Commit SHA**: ``a025ecebaad7edfeeb4f2dd7f620856c664d7cf9``
- **Verification**: Verified via `flutter analyze` and widget tests checking clean compilation, state mapping, and setup. ✅

## Subscription Plans Screen

- **Implementation Detail**: Built the Subscription screen (Phase 7 - Ratings & Subscriptions) on the frontend. Created `SubscriptionScreen` and wired it to `OwnerProvider.updateSubscription` to interact with POST `/users/subscription`. Displays the current subscription tier, supports instant downgrades/switches to the Free Plan, and alerts/warns the user when the Professional Plan is selected and activation is pending manual approval. Integrated the page navigation as a tap interaction on the "Subscription Tier" dashboard card in `home_screen.dart`.
- **Commit SHA**: ``eed6786bb28254b553cd272e6d979c18ff58abfb``
- **Verification**: Verified via `flutter analyze` and widget tests checking clean compilation and metric integration. ✅

## Blind Rating Screen

- **Implementation Detail**: Built the Blind Rating screen (Phase 7 - Ratings & Subscriptions) on the frontend. Created `RatingScreen` supporting 1-5 star score selection and text comment inputs. Wired it via `MarketplaceProvider.rateJob` to query POST `/users/jobs/rate`. Implemented a fallback in the backend handler `RateJob` so that it accepts the raw ratee user ID directly when JWT resolution fails, correcting a design gap where the frontend previously had to pass the other party's private token. Queries the user's received ratings via GET `/users/ratings` to dynamically determine if the partner has rated the job, displaying a live blind status card. Added the navigation trigger button to `JobStatusScreen` for completed jobs.
- **Commit SHA**: ``8d3d17752486b92d71435108f6803e4ac22d07d9``
- **Verification**: Verified via backend unit tests (`TestUserServiceHandlers`) and frontend static analysis + widget tests. ✅

## Rating Summary Component

- **Implementation Detail**: Built the reusable `RatingSummaryCard` (Phase 7 - Ratings & Subscriptions) on the frontend. Renders an average star rating using full, half, and empty icons, alongside a total review count. Embedded the component inside the Owner dashboard welcome panel to show service reputation, and inside Customer Marketplace service cards to highlight carrier trustworthiness.
- **Commit SHA**: ``f01d25be38c7d0cdd70f59ca696c043e2f0db08e``
- **Verification**: Verified via `flutter analyze` and widget tests confirming clean layout integration. ✅

## Request Field Token Aliases

- **Implementation Detail**: Added clearer `_token` field name aliases alongside legacy `_id` and raw parameter names across Go backend handlers (`user-service` and `auth-service`) to resolve naming clarity issues (since these fields carried signed JWT tokens instead of raw database IDs). Implemented alias mappings for: `user_token` (as alias for `user_id` / `id`), `owner_token` (as alias for `owner_id`), `employee_token` (as alias for `employee_id`), `requester_token` (as alias for `requester_token`), `tenant_token` (as alias for `tenant_id`), and `rated_by_token`/`rated_user_token` (as aliases for `rated_by`/`rated_user`). Enforced backward compatibility by resolving either variant, preferring the new naming. Updated API generator `KnownEndpoints` descriptions and updated `APPLICATION_MAP.md` via `make docs`.
- **Commit SHA**: ``f967906b413fedadc38dae163766697c9e7aeb60``
- **Verification**: Verified via backend integration test suites (`TestTokenNameAliasesCompatibility` in `user-service`, `TestTokenNameAliasesInAuth` in `auth-service`) and local `make docs-check`. ✅

## Resend Email OTP Dispatcher

- **Implementation Detail**: Implemented `ResendDispatcher` in `services/auth-service/internal/otp/resend_dispatcher.go` to dispatch 2FA and signup OTP codes via the Resend REST API (`POST https://api.resend.com/emails`). Configured non-local mode (`APP_ENV!=local`) to activate `ResendDispatcher` when `RESEND_API_KEY` is present and fall back to `MockSMSDispatcher` with a warning when omitted. Preserved `MockSMSDispatcher` for local development (`APP_ENV=local`). Input parameters and log outputs are sanitized against carriage return/newline characters to prevent header and log injection vulnerabilities (satisfying gosec G704/G705/G706 rules). Added `RESEND_API_KEY` and `RESEND_FROM_EMAIL` configuration settings to `auth-service` and `infrastructure/.env.example`.
- **Commit SHA**: ``a95e5254d6b58706f6174a67187b0b722c43f711``
- **Verification**: Verified via unit tests (`TestResendDispatcher_Dispatch_Success`, `TestResendDispatcher_Dispatch_APIErrorResponse`, `TestResendDispatcher_Dispatch_NetworkError`, `TestResendDispatcher_Dispatch_InputSanitizationAndValidation`) using an `httptest.Server` mock, and full-scope gosec scanning. ✅

## Forgot Password & Reset Password Endpoints

- **Implementation Detail**: Implemented `POST /auth/forgot-password` and `POST /auth/reset-password` in `auth-service` reusing the existing AES-256-GCM encrypted OTP infrastructure (`SetOTP` / `VerifyOTP` in `mongodb.go`). `POST /auth/forgot-password` returns an anti-enumeration generic 200 OK response regardless of email existence, rate limits per IP and per email, generates/encrypts a 5-minute OTP code, and dispatches it via `a.dispatcher.Dispatch`. `POST /auth/reset-password` validates `email`, `otp`, and `new_password`, enforces IP/email rate-limiting lockouts, calls `store.VerifyOTP`, bcrypt-hashes the new password, updates the user password, and clears OTP fields (`otp_code`, `otp_verified`, `otp_expires_at`) to prevent replay attacks. Added unit test suite covering (a) identical anti-enumeration response for existing vs non-existent emails, (b) forgot-password rate limiting, (c) reset-password password update and old password failure, (d) invalid/expired OTP rejection with generic error & rate-limit recording, (e) missing password policy validation, and (f) OTP reuse prevention. Updated API map documentation via `make docs`.
- **Commit SHA**: ``ee443e39358b7f4c06fe7eb2f2a57b2f4e4c8d79``
- **Verification**: Verified via `go test -v ./internal/handlers -run "TestForgotPassword_|TestResetPassword_"` (6/6 pass) and `make docs`. ✅

## Job Completion Frontend Wiring

- **Implementation Detail**: Wired `POST /users/jobs/complete` into the Flutter frontend. Added `completeJob(String jobId)` method to `EmployeeJobsProvider` (`frontend/lib/providers/employee_jobs_provider.dart`) and rendered "Complete Job" action button in `EmployeeJobsScreen` (`frontend/lib/screens/employee_jobs_screen.dart`) exclusively for active/in-progress jobs. Features confirmation modal (`ConfirmActionDialog`), double-submission loading state, inline error banner via `friendlyErrorMessage`, and immediate job status update to COMPLETED. Added 4 widget tests (`frontend/test/employee_jobs_screen_test.dart`).
- **Commit SHA**: ``8f20aa6c78ec97ccf4adb605b57003743579880d``
- **Verification**: Verified via `flutter analyze` (0 issues) and `flutter test` (100% pass, 50/50 test cases). ✅

## Job Cancellation Frontend Wiring (POST /users/jobs/cancel)

- **Implementation Detail**: Wired `POST /users/jobs/cancel` into the Flutter frontend with strict role-specific and state-specific authorization logic. Added `cancelJob` method to `MarketplaceProvider` (`frontend/lib/providers/marketplace_provider.dart`) and `OwnerProvider` (`frontend/lib/providers/owner_provider.dart`). Created reusable `CancelJobDialog` (`frontend/lib/widgets/cancel_job_dialog.dart`) requiring a non-empty cancellation reason (confirm button disabled when empty). For tenant Owners: rendered "Cancel Job" buttons on `home_screen.dart` (Owner Dashboard) for pending and active jobs. For Customers: rendered "Cancel Job" button on `job_status_screen.dart` for pending jobs, and presented "Open a Complaint Ticket" affordance for active jobs with `// TODO` annotation referencing upcoming ticket endpoint wiring. Cancel buttons are completely omitted for completed and cancelled jobs. Added 6 widget tests in `frontend/test/job_cancellation_test.dart`.
- **Commit SHA**: ``c9e9c9cdbc8bdce1194098ccb5c4d67a4f457fa1``
- **Verification**: Verified via `flutter analyze` (0 issues) and `flutter test` (100% pass, 57/57 test cases). ✅

## Device GPS Location Permission Infrastructure (Part 1 of 2)

- **Implementation Detail**: Added `geolocator: ^12.0.0` dependency to `frontend/pubspec.yaml` (resolving cleanly without version conflicts against `web_socket_channel`). Configured foreground-only Android permission (`ACCESS_FINE_LOCATION`, `ACCESS_COARSE_LOCATION` in `AndroidManifest.xml`) and iOS permission (`NSLocationWhenInUseUsageDescription` in `Info.plist`). Created isolated `requestLocationPermission` helper utility (`frontend/lib/core/location_permission.dart`) returning unified `LocationPermissionResult` enum (`granted`, `denied`, `deniedForever`, `serviceDisabled`). Added unit test suite in `frontend/test/location_permission_test.dart` using `MockGeolocatorPlatform` with `MockPlatformInterfaceMixin` covering all permission result states.
- **Commit SHA**: ``0ee8e7858bcb87dd1e92bbcbc4c121155f673546``
- **Verification**: Verified via `flutter analyze` (0 issues) and `flutter test` (100% pass, 64/64 test cases). ✅

## Employee Screen Visual Redesign & Presentation Overhaul

- **Implementation Detail**: Redesigned `EmployeeJobsScreen` (`frontend/lib/screens/employee_jobs_screen.dart`) while retaining its single-screen sectional dashboard architecture. Upgraded solid gray `AppBar` to transparent header (`backgroundColor: Colors.transparent`, `elevation: 0`, `scrolledUnderElevation: 0`) matching owner and customer home screen navigation headers. Added top gradient welcome card featuring user profile badge and glanceable live GPS tracking status pill (`TweenAnimationBuilder` scale animation). Converted Action Simulator into interactive `ChoiceChip` selection chips for rapid event text population. Restructured `_buildJobCard` visual hierarchy with highlighted destination coordinates container, subordinate metadata chips (Customer ID, Payment Method, Escrow), and bottom action bar separating Real-time Chat (`key: Key('employee_chat_button_<job_id>')`) and Job Completion (`key: Key('complete_job_button_<job_id>')`). Preserved all key identifiers and directional RTL properties.
- **Commit SHA**: ``9a80b3f06df2bfe64efe1acc4ef2da5ab1bbaf23``
## Real-Time Job-Assignment Notifications End-to-End Wiring

- **Implementation Detail**: Wired up real-time job-assignment notifications end-to-end across `user-service`, `notification-service`, and the Flutter frontend. Added `NotificationServiceURL` configuration to `user-service/internal/config/config.go` (default `http://localhost:3004`). In `user-service/internal/handlers/handlers.go`, added `notificationClient` (`resilience.NewClient` with 2 retries and 5s timeout) and `broadcastJobAlert` non-blocking helper goroutine executing on `TrackJob` when an `EmployeeID` is assigned. The request includes `X-Internal-Token` header and JSON body `{tenant_id, job_id, employee_id, service_name, description}` without delaying or failing parent job creation. In `notification-service/internal/handlers/handlers.go`, updated `jobAlertRequest` and `BroadcastJobAlert` to accept `employee_id` and assign `UserID: req.EmployeeID` on `hub.Notification` so targeted push notifications work. On the frontend (`frontend/lib/screens/employee_home_screen.dart`), wired a `NotificationsProvider` listener to reactively call `_refreshData()` whenever a `job_alert` SSE event arrives. Added integration test suite `services/user-service/internal/handlers/job_alert_broadcast_test.go`.
- **Commit SHA**: ``6b7fd32e2db76f8ca7afb337b11ec633d4ab0104``
- **Verification**: Verified via `make ci` (0 issues across all Go services), `flutter analyze` (0 issues), `flutter test` (100% pass across 202 test cases), and `make docs-check`. ✅









## Payout Rejection-Refund Store Capability (ADR-0018 Console Prerequisite)

- **Implementation Detail**: Owner payout requests deduct funds at creation time, but the rejection path did not exist — the `rejected` `PayoutStatus` was defined with no code path to reach it, so a rejected payout would silently consume the owner's money. Added `MongoDB.RejectPayoutRequest(ctx, payoutID, reason)` in `services/user-service/internal/store/mongodb.go`: a CAS-guarded `FindOneAndUpdate` on `status == "requested"` (making double-rejection and mutation of approved/paid requests impossible), atomic restoration of `withdrawable_balance` and `total_balance`, a new `models.TxPayoutRefund` ledger entry type recording the refund with the rejection reason, and reason persistence on the request document. Deliberately exposes NO public endpoint — administrative fulfillment/rejection remains deferred to the standalone Support Agent Console per ADR-0018; this commit delivers the store capability that console will invoke.
- **Commit SHA**: ``4155c7370ab9b3d926bcaa69a05bfb3920029e7b``
- **Verification**: New store regression test `TestRejectPayoutRequest_RestoresBalancesAndLedgers` passes: asserts balances 100→60 after request creation and 60→100 after rejection, `PayoutStatusRejected` + recorded reason on the request document, presence of a 40.0 `payout_refund` ledger entry, and an error on double-rejection via the CAS guard. Full user-service module suite passes (config/handlers/models/store all `ok`). ✅

## Component Library Screen & Golden Snapshot Regression Tests (P6)

- **Implementation Detail**:
  - Built debug-only `ComponentLibraryScreen` (`frontend/lib/screens/component_library_screen.dart`) — Storybook-style catalog rendering all shared widgets in loading/error/empty/success/interactive states; assert-gated to kDebugMode and registered at `/component-library` only in debug builds.
  - Added `test/golden_screens_test.dart`: 7 golden tests / 8 snapshot baselines covering the P0 migrated pair (`notifications_screen`, `owner_reconciliation_queue_screen`), P2 archetype representatives (`customer_jobs_screen` list template, `login_screen` form template), and the component library at mobile/tablet/desktop viewports.
  - Bundled Poppins (OFL) under `assets/fonts/` with `GoogleFonts.config.allowRuntimeFetching = false` for deterministic, offline-safe typography (production behavior change: brand fonts no longer fetched at runtime).
  - Fixed two real overflow defects surfaced by the multi-viewport golden pass: `StatusBadge` (shared widget — Flexible + ellipsis inside badge Row) and reconciliation queue AppBar titleWidget Row.
- **Commit SHA**: ``35c7a2aa646f3fc296ee8f8496d11c413f4a5d94``
- **Verification**: Verified via golden generation run (`flutter test --update-goldens test/golden_screens_test.dart`, 7/7 pass), baseline verification run without --update-goldens (7/7 pass), full suite `flutter test` (304/304 All tests passed), and `flutter analyze` (No issues found!). ✅

## Breakpoint Goldens for P0 Proof-of-Concept Screens (Responsive QA Extension)

- **Implementation Detail**: Extended `test/golden_screens_test.dart` with tablet (768x1024) and desktop web (1280x800) golden variants for both P0 proof-of-concept screens (`notifications_screen`, `owner_reconciliation_queue_screen`), completing the multi-viewport responsive check for the proof-of-concept pair before full-rollout viewport expansion. Golden count: 12 baselines across 7 tests.
- **Commit SHA**: ``185cc9d4b5b9087242f5d902493918e0038747ea``
- **Verification**: Verified via regeneration run (`flutter test --update-goldens`, 7/7 pass) and baseline verification run without --update-goldens (7/7 pass). ✅

## KYC/KYB/KYE Mandatory Rejection Reason & Review-Outcome Notification Dispatch (ADR-0021 Backend Slice)

- **Implementation Detail**: Published ADR-0021 (Accepted) executing ADR-0013's deferred Support Agent Console scoped to KYC/KYB/KYE review (support-ticket resolution remains separately deferred). In `services/auth-service/internal/handlers/auth.go`, `ReviewKYBKYESubmissions` now rejects `action == "reject"` requests lacking a non-blank reason with `400 {"error": "reason is required for rejection"}` (API-layer defense in depth per ADR-0021; whitespace-only treated as empty via `strings.TrimSpace`) and enforces a 1000-character reason bound mirroring the `RateJob` comment limit. After a successfully persisted approve/reject (CAS update + audit/security events unchanged), the handler fires an asynchronous outcome notification to notification-service's existing internal endpoint `POST /notifications/send` using a dedicated `resilience.ResilienceClient` and new `NOTIFICATION_SERVICE_URL` config (default `https://notification-service:3004`) in `internal/config/config.go`: payload `{type: kyc_approved|kyc_rejected, tenant_id: <target TenantID>, user_id: <target ID>, title, body}` where the rejection body carries the reason (matching the established `broadcastJobAlert` inter-service pattern with `X-Internal-Token`; empty-secret fail-fast preserved by existing config validation). Dispatch failure is logged distinctly under `[KYC-NOTIFY]` with CR/LF-safe fields and never fails the review — persistence and notification are deliberately decoupled (no inline retry this iteration, deferred per ADR-0021). Corrected stale inter-service claim in `docs/APPLICATION_MAP.md` (user-service invokes only `/notifications/broadcast/job-alert`; auth-service is the `/notifications/send` caller).
- **Commit SHA**: ``ec9dc80c84320c883de78f5fa56086487b44a077``
- **Verification**: New regression suite `services/auth-service/internal/handlers/kyc_review_outcome_test.go` (5 tests): reject-without-reason returns 400 with the exact error string; whitespace-only reason returns 400; >1000-char reason returns 400 while the user remains `pending_super_admin_approval`; reject-with-reason persists `rejected` + reason; approve-without-reason still returns 200 and persists `approved`; httptest notification stub captures exactly one dispatch asserting `X-Internal-Token`, type `kyc_rejected`, correct `user_id`/`tenant_id`, and reason text in body; a 500-ing notification-service leaves the review 200 OK with approved state persisted. Full local verification (`MONGO_URI` against local authenticated Mongo): auth-service `go test ./... -count=1` all packages ok (handlers 28.981s), `go build ./...` + `go vet ./...` clean, gofmt clean; notification-service suite ok; shared/infra suite ok. ✅

## Consumer KYC Rejection Popup & Outcome Notification Reception (ADR-0021 Frontend Slice)

- **Implementation Detail**: Consumer-app notification-reception slice of ADR-0021 (the only `frontend/` touch permitted by the ADR-0013 boundary — receiving/displaying review outcomes, no reviewer capability). `NotificationModel` (`frontend/lib/models/notification_model.dart`) now parses the optional `user_id` targeting field emitted by notification-service single-user sends. `NotificationsProvider` (`frontend/lib/providers/notifications_provider.dart`) broadcasts `kyc_rejected` events on a new `kycRejectionStream` (broadcast StreamController, closed on dispose) alongside normal list insertion. New shared widgets: `InfoAlertDialog` (`frontend/lib/widgets/info_alert_dialog.dart`, single-action informational dialog — acknowledgement only, unlike decision-style `ConfirmActionDialog`) and `KycRejectionDialogHost` (`frontend/lib/widgets/kyc_rejection_dialog_host.dart`, mounted in `MaterialApp.builder` in `frontend/lib/main.dart`; subscribes to the stream while authenticated, resubscribes on user change, and presents an immediate dialog with the localized title + server-provided rejection reason to the targeted user only — other tenant members connected to the same tenant-scoped SSE channel see the list/badge entry only, since SSE delivery is tenant-scoped). `notifications_screen.dart` added `kyc_approved`/`kyc_rejected` to the Alerts category filter and alert card styling. `kyc_approved` requires no new UI: existing profile-driven status display already reflects approval. l10n: new `kycRejectedDialogTitle` key (EN "Verification Rejected" / AR "تم رفض التحقق"), gen-l10n regenerated; ack button reuses existing `close`. STATUS.md file index updated for both new widget files.
- **Commit SHA**: ``f5d8de7152e0875e566a7154d2ef9334f095f1f0``
- **Verification**: New widget test suite `frontend/test/kyc_rejection_dialog_test.dart` (5 tests): SSE `kyc_rejected` event lands in notifications list AND on `kycRejectionStream` while `kyc_approved` does not hit the stream; `user_id` optional-field parsing; host shows the dialog with localized title, reason text, and Close action for the targeted user; host suppresses the dialog when targeted at a different user; `InfoAlertDialog` dismisses on acknowledge. Verified via `flutter analyze` (No issues found!) and full `flutter test` suite 412/412 passed (baseline 407 + 5 new); golden baselines byte-identical (untouched). ✅

## Standalone KYC/KYB/KYE Reviewer Console Repository Bootstrap (ADR-0021 Console Slice)

- **Implementation Detail**: Bootstrapped `omarmaarouf18/kyc-reviewer-console` (private) per ADR-0021's Accepted tech decision — a Go 1.26 stdlib thin service + vanilla browser UI deployed **inside the internal network** (the saas-core api-gateway strips `X-Internal-Token` from all inbound client requests, so no external app can reach reviewer endpoints directly; this console is the server-side component that holds the internal secret). Auth is a stateless pass-through: the browser sends only the reviewer's `X-Reviewer-Token` (held in tab-scoped sessionStorage); the console injects `X-Internal-Token` on every proxied call and makes no authorization decisions. Features: token login probe, pending queue view (`GET /auth/kyb-kye/pending`), review action view with reason field required-and-validated client-side when rejecting (mirroring the now-mandatory auth-service rule; 1000-char bound), and document viewing via `/api/documents/view` streaming proxy (signed view URLs are consumed server-side; browsers cannot attach headers to `<img>` requests). Hardening: empty-secret fail-fast config guard (Q23 discipline), CR/LF-sanitized request logging (G706), bounded request bodies, read/write timeouts, optional mTLS upstream client matching other saas-core services, non-root Docker image. CI/CD: repo's own gate workflow (gofmt/build/vet/test/gosec) plus `contract-sync.yml` responding to a new saas-core `.github/workflows/trigger-reviewer-console-sync.yml` that fires `repository_dispatch` when pushes to `main` touch the reviewer API contract surface — dispatch-based rather than git-subtree-based because this repo holds original code, not a mirror. Repo docs: README.md (setup/auth model/saas-core connection), AI_CONTEXT.md, docs/ARCHITECTURE.md describing the end-to-end notification loop.
- **Commit SHA**: ``019ccce4752522a8f8b19b1d960f0a43116da1d4``
- **Verification**: Local: `gofmt -l .` clean, `go vet ./...` clean, `go test ./... -count=1` all packages ok (config guard tests + proxy httptest suite asserting both-token forwarding, upstream-not-called-on-invalid-payload, document byte relay integrity). GitHub repo created via authenticated `gh` and pushed; console CI run executed on push (result recorded in session report). saas-core trigger workflow committed alongside; requires operator setup of `REVIEWER_CONSOLE_PAT` secret before first live dispatch. ✅

## Sequential Accept/Decline Dispatch Cascade & Courier Pricing at Acceptance

- **Implementation Detail**: Replaced forced synchronous auto-dispatch with a sequential cascade offering jobs to available proximity-ranked couriers with a 60-second accept/decline window. Customer bookings (`POST /users/jobs/track`) without an explicit employee ID create jobs in `pending_dispatch` status with `current_offered_employee_id` and `offer_expires_at = now + 60s`, deferring distance computation, fare pricing, and escrow locking until courier acceptance. Couriers can accept (`POST /users/employee/jobs/{id}/accept`) or decline (`POST /users/employee/jobs/{id}/decline`). Accepting calculates final distance pricing from the accepting courier's location, locks escrow, and transitions the job to `active` (or `awaiting_price_response` for transport services). If declined or timed out, the cascade automatically advances to the next-nearest courier. Couriers with an active job cannot accept another job (409 `courier_busy`), couriers with stale locations >5m cannot accept (409 `location_stale`), and exhausted cascades or zero-courier states transition the job to `unavailable` returning HTTP 201 with a customer busy state rather than HTTP 422 dead-end. Frontend updated with real-time 60s countdown card in `EmployeeJobsScreen`, busy state card with retry action in `JobStatusScreen`, and `StatusBadge` support for `pending_dispatch` and `unavailable`.
- **Commit SHA**: ``48b5b9855a8adaff3151319d5d8e92a63dc53ca4``
- **Verification**: Verified via dedicated repro suite `cascade_dispatch_repro_test.go` (6/6 tests passing), updated end-to-end pricing tests in `employee_dispatch_pricing_test.go`, `make docs`, `make docs-check`, full Go tests passing, `gosec` scan passing with 0 issues, `frontend_composition_gate.sh` passed, and `flutter test` (491/491 tests passing). ✅

## Accept-Before-Pricing Flow: Frontend & Boundary Sweep Alignment

- **Implementation Detail**: Completed full-app audit and alignment for the accept-before-pricing cascade model. In `frontend/lib/screens/customer_marketplace_screen.dart`, added a localized caption notice under the estimated total in the booking dialog clarifying that the estimate is based on the store address and final fare is calculated from the assigned courier's proximity once accepted. In `frontend/lib/screens/job_status_screen.dart`, updated `_formattedFare` to explicitly return localized "Unavailable" rather than claiming it is still matching a courier when cascade is exhausted, and wired the "Retry Booking" action on the busy card to `_retryBooking()`, which submits a brand-new booking (`bookJob`) starting a fresh cascade from the top with loading/error handling. In `frontend/lib/screens/customer_jobs_screen.dart`, excluded `unavailable` and `pending_dispatch` jobs from rendering delivery progress bars, grouped `unavailable` under unfulfilled/cancelled filter counts, and displayed "Matching courier..." where price is pending. On the backend, updated `CancelJob` in `services/user-service/internal/store/mongodb.go` to support cancelling jobs in `pending_dispatch` and clear `current_offered_employee_id` and `offer_expires_at`, halting the cascade immediately. In `services/user-service/internal/handlers/jobs_handlers.go`, updated `CancelJob` to allow customer and owner cancellation of `pending_dispatch` without blocking on unrecorded escrow or claiming false refunds, and added asynchronous customer notifications via `POST /notifications/send` upon courier acceptance (`broadcastCourierAccepted` with final fare) and upon cascade exhaustion (`broadcastJobUnavailable`).
- **Commit SHA**: ``c17d90e49231a682414ae0d2b159402dbf1f74fb``
- **Verification**: Verified via dedicated repro suite `cascade_dispatch_repro_test.go` (7/7 tests passing including new cancellation test), `gosec` (0 issues), frontend composition gate clean, widget tests passing in `customer_jobs_screen_test.dart`, `job_cancellation_test.dart`, and `customer_marketplace_screen_test.dart`, and full Flutter test suite (495/495 tests passing). ✅

## Support Ticket Admin Resolution Customer Notification & System Chat Delivery (ADR-0023 Feature Completion)

- **Implementation Detail**: Implemented customer delivery for admin ticket resolution in `chat-service` (`services/chat-service/internal/handlers/admin_tickets.go`), completing the missing delivery step in `AdminResolveTicket` (ADR-0023). Following existing patterns (`notification-service` internal dispatch and `PersistMessage` store pattern): (1) upon successful atomic CAS resolution in MongoDB, persists a system chat message into the ticket channel (`ticket:<ticketID>`) with `sender_id: "system:support"`, `sender_username: "Support Team"`, `type: "ticket_resolution"`, and content containing the resolution note, broadcasting to active WebSocket subscribers via `hub.Broadcast`; (2) dispatches an internal customer notification to `notification-service` (`POST /notifications/send`) using `resilience.ResilienceClient` and newly added `NOTIFICATION_SERVICE_URL` config (`http://localhost:3004` local default, `https://notification-service:3004` in production via `infrastructure/deploy/docker-compose.prod.yml` and `infrastructure/docker-compose.yml`), targeted directly at `ticket.CustomerID` (`global: true`, `type: "ticket_resolved"`, `title: "Support Ticket Resolved"`, `body: "Your ticket (<id>) has been resolved: <note>"`), which feeds into the consumer app's existing `NotificationsScreen` / SSE notification pipeline; (3) handles delivery failure gracefully — if `notification-service` returns an error (e.g. 500 outage), the resolution remains recorded in MongoDB, the chat message is persisted, and the reviewer response returns `customer_notified: false` with `notify_error` details instead of silently swallowing the failure.
- **Commit SHA**: ``c4c7766edb5d7730daecb6dc42e01d7a44c89730``
- **Verification**: New unit and integration test suite in `services/chat-service/internal/handlers/admin_tickets_test.go` (`TestAdminResolveTicket_NotificationAndChatMessageDelivery`): verified happy-path notification delivery to `notification-service` with `X-Internal-Token`, correct `user_id`, title, and resolution note in body, and verified system chat message persistence in MongoDB; verified graceful failure handling during notification service outage (500 status) where resolution succeeds with HTTP 200, `customer_notified: false`, and `notify_error` populated. Verified `services/chat-service/internal/config/config_test.go` for default and explicit `NOTIFICATION_SERVICE_URL`. Full `chat-service` test suite passed (6/6 packages ok), `flutter analyze` clean (0 issues), and frontend ticket/notification widget tests passing. ✅

## Early Customer-Courier Chat Channel & Offer Window Messaging (Part B)

- **Implementation Detail**: Extended the customer-courier chat system to allow messaging *during* the offer window before the courier commits to accepting the job (e.g. asking about parking, instructions, or notes):
  1. **Unified Authorization**: Extended `services/chat-service/internal/handlers/chat.go:canAccessChannel` so an employee currently holding an active offer on a job (`job.Status == "pending_dispatch" && job.CurrentOfferedEmployeeID == claims.UserID`) can read and send messages in `job:<job_id>`. This mirrors the identical root authorization check in `services/user-service/internal/handlers/jobs_handlers.go:GetJob` (F-01), preventing drift between job detail and chat access.
  2. **Dynamic Channel Lifecycle**: As dispatch cascade advances or expires, authorization seamlessly shifts to the newly offered courier, while previous or unoffered couriers receive 403 Forbidden.
  3. **Customer UI**: In `frontend/lib/screens/job_status_screen.dart`, when a job is in `pending_dispatch` with an offered courier, renders an early offered courier status card ("Courier found, reviewing your request...") with a direct chat icon button navigating to `ChatScreen(jobId: job.id)`.
  4. **Courier UI**: In `frontend/lib/screens/employee_jobs_screen.dart`, added a "Chat with Customer" button on the incoming offer card alongside Accept and Decline actions.
  5. **Localization**: Added `courierFoundReviewing`, `earlyChatAvailableHint`, and `chatWithCustomer` strings in English (`app_en.arb`) and Arabic (`app_ar.arb`).
- **Commit SHA**: ``c2911322da031261e8bad8c9a05388e6443e1481``
- **Verification**:
  - Backend: 5 test cases in `services/chat-service/internal/handlers/chat_test.go` verifying offered courier can read/send messages during offer, unoffered couriers cannot, and authorization revokes/shifts upon decline, expiry, and cascade advance.
  - Frontend: Widget tests in `frontend/test/early_customer_courier_chat_test.dart` (3/3 passing) verifying offered courier card and chat entry points on both customer and courier screens.
  - Full `flutter analyze` clean (0 issues) and `flutter test` passing. ✅

## Employee Availability Listing Endpoint (GET /users/employees/available)

- **Implementation Detail**: Added `GET /users/employees/available` endpoint in `user-service` (`services/user-service/internal/handlers/jobs_handlers.go`), wrapping `store.GetFreshEmployeeLocations` with `EmployeeLocationFreshnessWindow` (5 minutes). Supports: (1) Tenant owners querying available employees under their tenant (IDOR-protected against querying other tenants); (2) Customers querying available couriers for a specific tenant by passing `tenant_id` query parameter; (3) Employees querying availability within their own tenant; (4) Internal services via `X-Internal-Token` with `tenant_id` parameter. Protected with isolated sliding window rate limiting (60 req/min). Returns JSON with `count`, `tenant_id`, and `employees` slice. Registered routes in `handlers.go` and documented in `shared/infra/docgen/generator.go` and `docs/APPLICATION_MAP.md`.
- **Commit SHA**: ``91f983b24a0b197b4c9c982c6114e816bfc4c7cc``
## Courier Manual Online/Offline Availability Toggle (GAP-04)

- **Implementation Detail**: Added manual Online/Offline availability controls for couriers across the Flutter client, closing GAP-04. In `EmployeeLocationProvider` (`frontend/lib/providers/employee_location_provider.dart`), added `isAvailableOnline` and `setAvailableOnline(bool, {String? userToken})`, persisting status across app sessions via `FlutterSecureStorage` under key `courier_available_online` (defaulting to online). When offline, availability pings (`POST /users/employee/location`) and periodic 60s heartbeats are suppressed so the courier is not offered dispatch cascades, while live tracking for in-progress active deliveries (`_activeJobId != null`) continues uninterrupted (F-01 invariant). In `EmployeeJobsScreen` (`frontend/lib/screens/employee_jobs_screen.dart`), added `_buildAvailabilityCard` displaying clear status indicators, helper explanations ("Accepting new delivery requests" / "Not accepting new delivery requests"), and an adaptive switch (`courier_availability_switch`). To prevent couriers from evading active delivery tracking, the switch is disabled when an active job is assigned (`hasActiveJob == true`), showing a dedicated lock notice ("Availability locked during active job"). Added full Egyptian Arabic RTL localization and updated golden screenshot baselines.
- **Commit SHA**: ``63e43c937df74e5a4154dc9272fd42eba310fcfe``
- **Verification**: Verified via dedicated unit and widget test suite `frontend/test/gap04_courier_availability_test.dart` (8/8 tests passing: initial online state, persistence roundtrip, offline ping/heartbeat suppression, widget card rendering, toggle interaction, active job disabled lock state, and RTL Arabic rendering), full `flutter test` (524/524 passed), `flutter analyze` (0 issues), and `frontend_composition_gate.sh` passing. ✅

## User Profile Account Standing & Suspension Banner (GAP-05)

- **Implementation Detail**: Added account standing and suspension metadata display across the Flutter client and auth-service, closing GAP-05. In `auth-service` (`services/auth-service/internal/handlers/auth.go`), `GetUser` (`GET /auth/user`) now returns `account_status` via `user.EffectiveAccountStatus()` and surfaces `suspension_reason` when present. In `frontend/lib/models/user_profile.dart`, added `accountStatus`, `suspensionReason`, `isSuspended`, and `isActiveAccount` fields/getters to `UserProfile`. In `frontend/lib/screens/my_account_screen.dart`, added a prominent `ThemedBanner` (`Key('account_suspended_banner')`) below the display header that renders when `user.isSuspended` is true, surfacing the administrator's suspension reason (with localized fallback to `accountStatusSuspendedDefaultReason`). Added `Key('account_status_badge')` and `Key('account_status_overview_badge')` to visually reflect active (green) vs suspended (red) status. When suspended, profile modification actions (`my_account_save_button` and `change_email_button`) are disabled. Added symmetric English and Egyptian Arabic localization strings (now 738/738 symmetric keys).
- **Commit SHA**: ``d618da95712dcae1ff2f15ce32319823c56eda57``
- **Verification**: Verified via backend unit test in `account_suspension_test.go` asserting `GET /auth/user` returns `account_status` and `suspension_reason`, dedicated frontend unit and widget test suite `frontend/test/gap05_account_status_test.dart` (8/8 tests passing: JSON deserialization, getters, banner rendering, fallback reason, active badge, disabled buttons, desktop overview badge, and RTL Arabic rendering), full `flutter test` (532/532 passed), `flutter analyze` (0 issues), and `golden_screens_test.dart` passing. ✅
