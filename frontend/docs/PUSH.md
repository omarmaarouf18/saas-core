# Push notifications

Android push for the three Waddify apps (PUSH-FCM), on top of the backend
work in PUSH-BE / BE-GAPS-FIX. On iOS, Firebase starts when the config is in
the build (for App Check only), and push stays off (see
[iOS later](#ios-later)).

---

## 1. How it works

```
user-service ──POST /notifications/send──▶ notification-service (hub)
   (job events, title/body, job_id,          │ stores it, SSE to open apps,
    params)                                  │ and for each device token of
                                             │ the target user, the text in
                                             │ that token's language:
                                             ▼
                                   FCM HTTP v1 (OAuth2, service-account key)
                                             │
                                             ▼
                                  the phone (Firebase Messaging)
```

### What the server sends

One FCM message per registered device token of the notification's user
(`user_id`; broadcasts to a role or tenant without a user are never pushed):

| Part | Value |
|---|---|
| `notification.title` / `.body` | The text in the language the token registered with (PUSH-L10N, §1.1), e.g. "طلبك اتستلم" / "Your order was picked up". Tokens from apps that send no language get the server's English text (e.g. "Courier Picked Up"). |
| `data` | `id`, `type`, `tenant_id` always; `job_id` and `event_type` (= `type`) for job notifications; `event_type=admin_announcement` and `deep_link` (when set) for admin announcements; `params` (JSON string of allow-listed parameters: `variant`, `ticket_id`, `deep_link`, omitted when empty). All strings. |
| `android.priority` | `HIGH` |
| `android.notification.channel_id` | `qd_default` |

Job events and who gets them:

| Event (`event_type`) | Recipient | Sent by |
|---|---|---|
| `job_booked` | owner | user-service, on every new booking |
| `job_offer` | courier | owner dispatch / offer |
| `job_accepted` | customer | courier accepts |
| `job_picked_up` | customer | courier picks up |
| `job_delivered` | customer | job completed (COD and escrow) |
| `job_cancelled` | customer | cancelled by someone else (owner, approved courier request, system) |
| `cancellation_requested`, `cancellation_request_expired`, `cancellation_resolved`, `dispute_resolved` | owner / courier | cancellation flow |
| `admin_announcement` | broadcast / user | admin console (with optional `deep_link`) |

There is no `job_in_transit`: "picked up" is the in-transit event.

### 1.1 Language of the push text (PUSH-L10N, FE-NOTIF-RENDER)

When the app is in the background or closed, Android shows the push as the
server wrote it, so the server needs each phone's language:

- The app sends `locale` (`ar` / `en`, the language the app shows, chosen or
  auto-detected) with every token registration and refresh, and registers
  the token again when the user switches the language
  (`PushLocaleSync` → `PushNotificationService.setLocale`).
- auth-service stores it per token: one account can have an Arabic phone and
  an English tablet, each gets its own language.
- notification-service renders the text from one table of templates per
  event type (`services/notification-service/internal/templates/templates.go`)
  with the sender's parameters (fare, reason, ticket id…). The wording
  follows the app's own `ntf…` strings. Money is "EGP 1,250.50" /
  "1,250.50 ج.م", never `$`.
- Tokens without a language (1.x / 2.0.0 builds without PUSH-L10N) and types without a template
  get the server's English text, as before.
- In-app text resolution (history / SSE / push payload) follows this order:
  1. `texts[<app language>]` when present and non-empty (server-rendered translation)
  2. The local l10n copy per type
  3. The server `title`/`body`
- For `admin_announcement`: resolved from `params.title_ar`/`body_ar` vs `title_en`/`body_en`
  by active app language, with cross-language fallback to the other language, never showing raw
  English sender text when localized text exists.

### 1.2 Routing table and structured data rule (FE-NOTIF-RENDER)

#### The "Structured data, not body text" rule
Links are resolved strictly from structured fields (`job_id`, `params.ticket_id`, `params.variant`, `params.deep_link`), never by parsing IDs or English keywords from localized title/body text.
All regex body parsing (`jobIdFromBody`, `ticketIdFromBody`) and English keyword checks (`body.contains('approved')`) have been removed: push bodies are translated to Egyptian Arabic on Arabic devices, which previously caused English substring checks to fail.

#### Routing Table

| Notification Type / Event | Available Data | Role | Target | Destination |
|---|---|---|---|---|
| `job_*`, `cancellation_*`, `dispute_resolved` | `job_id` | `user` (Customer) | `job(id)` | Order tracking / detail page |
| `job_*`, `cancellation_*`, `dispute_resolved` | `job_id` | `owner` (Owner) | `job(id)` (fallback `order`) | Order detail |
| `job_*`, `cancellation_*`, `dispute_resolved` | `job_id` | `employee` (Courier) | `job(id)` (fallback `task`/`jobs`) | Task (offer/current job) or My jobs |
| `ticket_resolved`, `ticket_assigned` | `params.ticket_id` | `user`, `owner`, `employee` | `ticket(id)` | Support ticket chat (read-only if resolved) |
| `ticket_resolved`, `ticket_assigned` | (no ticket ID) | `user`, `owner`, `employee` | `tickets` | Support tickets list |
| `cancellation_resolved` | `params.variant == 'decline'` | `employee` (Courier) | `task` | Current Task page |
| `cancellation_resolved` | `params.variant == 'accept'` or missing (push tap) | `employee` (Courier) | `jobs` | My jobs tab (lists both outcomes) |
| `admin_announcement` | `deep_link: /orders/{id}` or `/jobs/{id}` | Customer → `job(id)`<br>Owner → `order(id)`<br>Courier → `jobs` | That order / My jobs | Strict ID regex: `[A-Za-z0-9_\-.:]{1,64}` |
| `admin_announcement` | `deep_link: /tickets[/{id}]` | `user`, `owner`, `employee` | `ticket(id)` / `tickets` | Ticket chat or tickets list |
| `admin_announcement` | `deep_link: /plan`, `/plans`, `/subscription`, `/subscriptions` | `owner` | `plan` | Plan & subscription page (no-op for other roles) |
| `admin_announcement` | `deep_link: /verification`, `/kyc`, `/kyb`, `/kye` | `owner`, `employee` | `verification` | Verification page (no-op for customer) |
| `admin_announcement` | No deep link, invalid link, or target role mismatch | Any role | None (detail sheet) | Opens `AnnouncementDetailSheet` bottom sheet with full title & body |

Push taps follow the exact same routing table (`PushTapHandler` via `NotificationTapRouter`). Foreground push notices with announcements without links provide a "View" button that opens `AnnouncementDetailSheet`.

### 1.3 FCM data params and payload size rule (NOTIF-CUSTOMER / issue #9)

To enable the app to route and render taps directly from push payloads, notification-service forwards structured parameters into the FCM `data` map as a JSON-encoded string under `data['params']`.

To strictly respect Firebase Cloud Messaging's **4096-byte limit** for data payloads:
- **Allow-list**: Only keys actively read by the app's tap router and rendering logic are included: `variant`, `ticket_id`, and `deep_link`.
- **Free-text exclusion**: Unbounded free-text fields (such as `title_*`, `body_*`, `note`, `reason`, `agent_name`) are strictly stripped from the push `data.params` map.
- If no allow-listed parameters are present on the notification, the `params` key is omitted from `data`.
- Announcement deep links in `params['deep_link']` must adhere to strict internal route patterns and cannot contain `.` or `..` segments (issue #33).

### What the app does

| When | What happens | Code |
|---|---|---|
| App start | `Firebase.initializeApp()` before `runApp`, guarded: a build without `google-services.json`, an unsupported platform or any error logs one line (`[PUSH] push disabled: …`) and the app runs with push off. On success the top-level background handler is registered. | `lib/services/push_setup.dart` |
| First frame | The `qd_default` channel is created (high importance), named in the app language ("Order updates" / "تحديثات الطلبات"), renamed when the language changes. | `PushChannelSync`, `lib/services/local_notifications.dart` |
| Sign-in (login, OTP, session restore) | Reads the permission, registers the token (`POST /auth/device-token {token, platform: "android", locale: "ar" \| "en"}`), follows `onTokenRefresh`. Never awaited: sign-in never waits for or fails on push; every call is time-boxed. | `PushNotificationService.onSignedIn` |
| First frame, language switch | The app language is passed to the push service; while signed in the token is registered again with the new `locale`, so background pushes follow the switch (§1.1). | `PushLocaleSync`, `PushNotificationService.setLocale` |
| ~2 s after a role shell first shows | Once per install (cleared by sign-out): a sheet "Turn on notifications?" with role-specific copy. "Turn on" opens the Android 13+ system dialog; "Not now" or closing it is remembered. Not shown when push is off, the phone was already asked, or notifications are already allowed (Android 12 and older). | `PushPermissionPrompt` |
| Account page → App | "Phone notifications: On / Off" row (asks again while Android still allows it, else opens the app's notification settings) and, when refused, a hint with "Open settings". Re-read when the app resumes. Hidden when push is off in the build. | `pushSettingsTile`, `PushOffHint` |
| Push, app open | Added to the notifications list and badge at once (deduped with the live stream by id), and shown as a system notification on `qd_default` with the app's own localized title/body for the type. | `PushTapHandler`, `NotificationsProvider.addFromPush` |
| Push, app in background or killed | Android shows the server's title/body on `qd_default` with the small icon `ic_stat_notification`. The background handler does nothing (every push has a `notification` part). | Firebase Messaging |
| Tap (any state) | Role-checked deep links from structured data (§1.2). Announcements without a link open the announcement detail sheet. A job that is gone or not the user's → "We couldn't open that order…" and the role's order list. A cold-start tap waits until the session is restored. | `NotificationTapRouter`, `push_tap_handler.dart`, `notification_rules.dart` |
| Sign-out | `POST /auth/device-token {action: "unregister"}` and the token is deleted on the phone. | `unregisterDeviceToken` |
| Session expired | No API call possible: the token is deleted on the phone; FCM answers the next send with `UNREGISTERED` and the server drops it. | `forgetLocalToken` |

---

## 2. Owner setup

Firebase project `qd-app-9687c`, Android apps
`app.waddify`, `app.waddify.console` and `app.waddify.employees`.

1. **Firebase app.** Firebase console → Project settings → General → Your
   apps → any of the three Android apps → download `google-services.json`
   (one file lists all three). (A new project: Add app → Android once per
   application ID, then download.)
2. **Local builds.** Put the file at `frontend/android/app/google-services.json`.
   It is in `frontend/.gitignore`; `git status` must never list it. Never
   commit it: this folder is mirrored to the public mobile repository. Without
   the file the app still builds and runs, with push off (Gradle prints
   `push disabled in this build`).
3. **CI (GitHub secret).** In `omarmaarouf18/quick-delivery-mobile` →
   Settings → Secrets and variables → Actions, secret
   `GOOGLE_SERVICES_JSON_B64` = the file, base64 on one line (already set):

   ```bash
   base64 -w0 frontend/android/app/google-services.json | gh secret set GOOGLE_SERVICES_JSON_B64 --repo omarmaarouf18/quick-delivery-mobile
   ```

   (macOS: `base64 -i frontend/android/app/google-services.json | gh secret set …`.)
   `build-apk.yml` decodes it before the builds. Without the secret, or when the
   file does not list all three application IDs, the build succeeds without push
   and the run summary says **push disabled in this build**; every run's
   summary has a "Push" line.
4. **Server key.** notification-service needs the Firebase service-account
   key of the **same** project: [docs/DEPLOYMENT.md](https://github.com/omarmaarouf18/saas-core/blob/main/docs/DEPLOYMENT.md)
   §9.4 (already installed in production; its log says
   `[FCM] push enabled (project qd-app-9687c, token ok)`).

---

## 3. How to test

### 3.1 One device, Firebase console

1. Build and install a **debug** build with the config file
   (`flutter run --flavor customer --dart-define=APP_CLIENT=customer`), sign in. The log prints
   `[FCM] token (debug build only): <token>` (release builds never log it).
   For a release build, read the token from the database instead:

   ```bash
   docker compose exec mongo mongosh -u root -p "$MONGO_INITDB_ROOT_PASSWORD" --authenticationDatabase admin "${AUTH_MONGO_DATABASE:-auth_db}" --quiet --eval 'db.users.findOne({email: "<your email>"}, {device_tokens: 1})'
   ```

2. Firebase console → Messaging → New campaign → Notifications → title and
   text → **Send test message** → paste the token → Test.
3. App in the background: the notification appears with the van icon in
   the "Order updates" channel. App open: the app shows it itself (same
   channel). Tapping it opens the app (no job: it just opens).

The server path (notification-service → FCM) has its own check:
DEPLOYMENT.md §9.4 step 6.

### 3.2 Real job flow, per role

Three accounts on two or three phones (customer, owner, courier). For each
event, try the app **open**, **in the background** (home button) and
**killed** (swiped away from recents):

| Step | Phone that gets the push | Tap opens |
|---|---|---|
| Customer books a service | owner: "New Booking" | that order's detail (owner) |
| Owner offers the job to a courier | courier: job offer | the Task tab |
| Courier accepts | customer: "Courier Assigned" | that order |
| Courier picks up | customer: "Courier Picked Up" | that order |
| Courier delivers | customer: "Delivered" | that order |
| Owner cancels a booking | customer: "Booking Cancelled" | that order |

App open: the notification is in the app language and the bell / list
shows it at once. Background or killed: the server's text in the app
language (§1.1); the accepted order shows the fare in EGP / ج.م. Switch the
language on the account page, background the app and repeat a step: the
push follows the new language. Then sign out on the customer phone and
repeat a step: no push arrives.

---

## 4. Troubleshooting

| Symptom | Check |
|---|---|
| No token, log `[PUSH] push disabled: Firebase not configured in this build` | The build has no `google-services.json`. CI: the run summary's Push line; set the secret (§2.3). |
| `FCM getToken error: … SERVICE_NOT_AVAILABLE` / `MISSING_INSTANCEID_SERVICE` | No Google Play services (emulator without a "Google APIs"/"Google Play" image, de-Googled phone) or no network. Push cannot work there; the app works without it. |
| Token registered, nothing arrives | notification-service log (`docker logs saas-notification-service \| grep FCM`): `no registered device tokens` (other account / token not registered), `SENDER_ID_MISMATCH` / `PERMISSION_DENIED` (server key from another Firebase project than the app's `qd-app-9687c`), `push disabled` (key, §9.4). |
| Permission denied | Account page shows "Phone notifications: Off" and the hint. Android shows its dialog at most twice; after that only Settings → Apps → Waddify → Notifications (the hint's "Open settings") can turn it on. |
| Arrives silently / no heads-up | Settings → Apps → Waddify → Notifications → "Order updates": allowed, "Alert"/"Pop on screen". Android fixes a channel's importance when it is created; if a user lowered it, only they (or a reinstall) can raise it. |
| Nothing while the app is closed on some phones (Xiaomi, Huawei, Oppo, Vivo, Samsung "sleeping apps") | Battery optimisation: set the app's battery use to "Unrestricted" / "No restrictions", allow Autostart (MIUI), remove it from "Sleeping apps". An app that was **force-stopped** (Settings → Force stop, or some OEM "clean" buttons) gets no push until it is opened again. |
| Pushes keep coming after sign-out | Sign-out unregisters and deletes the token; an expired session deletes it on the phone and the server drops it on the next send (one more push may arrive). |
| Background push text is English | The token was registered without a language (a build without PUSH-L10N, or the registration failed): open the app once while signed in. Types without a template (§1.1) are always English. |

---

## 5. Known server-side limits

From the contract check (PUSH-FCM item 5, read-only) and FE-NOTIF-RENDER findings:

- ~~`notification.title` / `body` are English strings; the `job_accepted`
  body names a fare with a `$` sign~~: fixed by PUSH-L10N (§1.1).
- Notifications without a `user_id` (role / tenant broadcasts) are never
  pushed, only streamed to open apps.
- FCM `data` carries only the allow-listed parameters (§1.3); the rest is in the
  notification history.

---

## iOS later

Firebase starts on iOS when the config is in the build, for App Check only;
push is off (guarded by `IOS_PUSH` in Dart and
`FirebaseMessagingAutoInitEnabled` in `ios/Runner/Info.plist`). The push code
itself is platform-neutral: permission goes through
`FirebaseMessaging.requestPermission`, the token registers with platform `ios`,
and taps use the same router. To turn push on:

1. **Apple Developer Program** membership (paid) for the team that signs the
   app.
2. **APNs auth key.** developer.apple.com → Certificates, IDs & Profiles →
   Keys → + → "Apple Push Notifications service (APNs)" → download the
   `.p8` (once only), note its Key ID and the Team ID. Firebase console →
   Project settings → Cloud Messaging → Apple app configuration → upload
   the APNs authentication key with those IDs.
3. **Firebase iOS apps (partly done, 2026-12-30).** The three iOS apps exist
   in Firebase (`app.waddify`, `app.waddify.console`, `app.waddify.employees`).
   For local builds, put each downloaded `GoogleService-Info.plist` at
   `frontend/ios/Firebase/<bundle id>/GoogleService-Info.plist` (ignored by
   `frontend/.gitignore`). The "Firebase config" build phase copies the right
   file into the app bundle; nothing needs to be added in Xcode.
4. **Xcode capabilities** (Runner target → Signing & Capabilities): **Push
   Notifications**, and **Background Modes → Remote notifications**.
5. **Deployment target.** firebase_messaging 16.7 needs iOS 15, which the
   project already targets (`IPHONEOS_DEPLOYMENT_TARGET`).
6. **Foreground display.** The local notifier is Android-only, so an iOS
   push that arrives while the app is open shows the in-app notice with
   "View". Optional: `FirebaseMessaging.instance.setForegroundNotificationPresentationOptions(alert: true, badge: true, sound: true)`
   to show the system banner instead.
7. **CI (partly done).** `tool/ios_firebase_config.sh` writes the three plists
   in `store-testing.yml` and `shorebird-patch.yml` from the secrets
   `GOOGLE_SERVICE_INFO_CUSTOMER_B64`, `GOOGLE_SERVICE_INFO_CONSOLE_B64` and
   `GOOGLE_SERVICE_INFO_EMPLOYEES_B64` ([STORE_TESTING.md](STORE_TESTING.md)).
   A missing secret gives a warning, and that app is built without Firebase.
8. **Turn push on (only after steps 2 and 4).** Build with
   `--dart-define=IOS_PUSH=true` (add it to the defines in `fastlane/Fastfile`
   and to `.github/workflows/build-apk.yml`, because
   `scripts/test_shorebird_release.sh` wants the same names in both) and remove
   `FirebaseMessagingAutoInitEnabled` from `ios/Runner/Info.plist` (and its
   check in `scripts/test_ios_firebase_config.sh`).
