# Only our own apps (App Check)

The gateway can refuse every request that does not come from one of the three
Waddify apps, signed with one of our keys: the store key, the upload key or a
registered dev key (issue #28). **It is off until the owner turns it on**
(`APP_CHECK_MODE`). Turning it on too early locks out every installed app that
sends no proof, so follow the steps in order.

## How it works

1. The app asks Firebase App Check for a token. On Android, Google (Play
   Integrity) checks which certificate the installed app is signed with. On an
   iPhone, Apple (DeviceCheck) confirms that the app is from our developer team.
2. Google signs the token. It is valid for one hour by default. The app sends it as
   `X-Firebase-AppCheck` with every request, the chat socket, the notification
   stream and the chat images included.
3. The gateway checks the signature against Google's public keys, the project,
   the app ID and the expiry (`services/api-gateway/internal/appcheck`).

The app never vouches for itself: a signature or a key that the app reports can
be copied into a modified app, so no such header counts.

| Request | `monitor` | `enforce` |
| :--- | :--- | :--- |
| Valid token of one of our apps | goes on | goes on |
| No token, expired, forged, of another app or project | goes on, counted | 403 `app_not_recognized` |
| Google's keys could never be read since the start | goes on, counted | 503 `app_check_unavailable` |

Keys that were read once stay in use while Google does not answer. Not checked:
health checks, the admin routes, and callers with a certificate of the internal
CA (the console, our services). They have checks of their own.

The version gate (ADR-0018) comes first, so an old app is told to update.

## What it does not stop

- **A copied token.** A token is not tied to a request. Someone who can read
  the traffic of a genuine app on their own phone can use its token elsewhere
  until it expires.
- **A changed phone.** A rooted phone that hides it from Google may pass, and a
  fake GPS position works in the genuine app too.
- **A pin and an address that disagree** in the genuine app: the customer can
  still write another address in the notes.

## Turning it on

### 1. Firebase console, project `qd-app-9687c`

1. *Project settings → General*: add the SHA-256 of **every** certificate that
   may talk to the server to each of the three Android apps:
   - the **Play App Signing** key of that app (Play Console → *App integrity*),
   - the **upload key**, for the APKs on GitHub,
   - each developer's **debug key**:
     `keytool -list -v -keystore ~/.android/debug.keystore -alias androiddebugkey -storepass android`

   Whoever holds a registered key can make an app that the server accepts.
2. Play Console → each app → *App integrity → Play Integrity API → Link Cloud
   project*: `qd-app-9687c`.
3. *Security → App Check → Apps*: register the three Android apps with **Play
   Integrity**. In its advanced settings:
   - *PLAY_RECOGNIZED*: **not required**. Otherwise Google refuses the APKs from
     GitHub and all dev builds. The certificates of step 1 are still checked.
   - *LICENSED*: not required.
   - Device integrity: **Device integrity**, as Google advises for apps
     installed from outside Google Play.
4. iPhone: add the three iOS apps (bundle IDs as on Android) and register them
   with **DeviceCheck**; it asks for a DeviceCheck key (`.p8`) from
   developer.apple.com → *Keys*. The iPhone builds also need
   `GoogleService-Info.plist`, which the build does not have yet
   ([frontend/docs/PUSH.md](../../frontend/docs/PUSH.md), "iOS later"). Until
   then an iPhone sends no proof, and `enforce` locks out all iPhones.

Emulators cannot pass. Register a debug token (App Check → the app → *Manage
debug tokens*) and build with `--dart-define=APP_CHECK_DEBUG_TOKEN=<token>`;
release builds ignore it. Treat it as a password.

### 2. Server: count without refusing

In the production `.env`, then redeploy the gateway:

```bash
APP_CHECK_MODE=monitor
APP_CHECK_PROJECT_NUMBER=<Project settings → General → Project number>
APP_CHECK_APP_IDS=<the App IDs of the six apps, comma-separated, 1:…>
APP_CHECK_PROBE_KEY=<openssl rand -hex 32>
```

A wrong value stops the deploy in its pre-flight check. Put the same key on the
VM, or the user check of [MONITORING.md](MONITORING.md) alerts once the server
refuses:

```bash
sudo install -m 600 /dev/null /etc/quickdelivery-monitor/probe-key
sudo nano /etc/quickdelivery-monitor/probe-key
```

That key only reads and signs in; it cannot book.

### 3. Release the apps

A new store and APK release: the proof uses native code, so a Shorebird patch
cannot add it.

### 4. Read the counts

Every 10 minutes the gateway logs one line:

```bash
docker logs --since 24h saas-api-gateway 2>&1 | grep 'APP-CHECK'
```

```text
[APP-CHECK] last 10m0s: no-token customer/3.0.0=41, no-token-starting customer/3.1.0=6, ok customer/3.1.0=212
```

| Count | Meaning |
| :--- | :--- |
| `ok` | our app |
| `no-token` | an app from before this release, or not our app |
| `no-token-starting` | our app in its first seconds; under `enforce` it waits and repeats |
| `no-token-failed` | Google or Apple gave this app no token: find out why before `enforce` |
| `bad-token` | a token that is expired, forged or of another project |
| `unchecked` | Google's keys could not be read |

The app and version are what the caller says, so they are a guide, not proof.

### 5. Try it both ways

With `APP_CHECK_MODE=enforce` on staging or a local stack:

1. The app from Google Play, the APK from GitHub and a dev build each sign in
   and book.
2. **The same APK signed with an unregistered key is refused.** This proves the
   settings of step 1.3; do not skip it:

   ```bash
   keytool -genkey -keystore /tmp/other.jks -alias x -keyalg RSA -storepass other123 -dname CN=x
   apksigner sign --ks /tmp/other.jks --ks-pass pass:other123 waddify.apk
   ```

### 6. Refuse

When the versions in use all show `ok`:

1. Raise the minimum version (ADR-0018) to the release of step 3, so older apps
   get the update page.
2. Set `APP_CHECK_MODE=enforce` and redeploy the gateway.

**To undo:** `APP_CHECK_MODE=monitor` (or `off`) and redeploy. Nothing else changes.

## Limits

Play Integrity allows 10,000 requests a day for a project by default. The app
asks again at about half the life of a token. When the App Check page shows that
the limit is near, make the token live longer (App Check → the app → *Token time
to live*, at most 7 days) or ask Google for more. A longer life also makes a
copied token work longer.

## Sources

Read on 2026-12-30:
[verifying tokens](https://firebase.google.com/docs/app-check/custom-resource-backend),
[Play Integrity provider](https://firebase.google.com/docs/app-check/android/play-integrity-provider),
[its settings](https://firebase.google.com/docs/reference/appcheck/rest/v1/projects.apps.playIntegrityConfig),
[quota](https://developer.android.com/google/play/integrity/setup).
