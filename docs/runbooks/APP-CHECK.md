# Only our own apps (App Check)

The gateway can refuse every request that does not come from one of the three
Waddify apps, signed with one of our keys: the store key, the upload key or a
registered dev key (issue #28). **It is off until the owner turns it on**
(`APP_CHECK_MODE`). Turning it on too early locks out every installed app that
sends no proof, so follow the steps in order.

Current state:

- Android side of Firebase and Play is set up (2026-12-30).
- iPhone side of Firebase is set up (2026-12-30): the three iOS apps are
  registered in App Check with DeviceCheck. No iPhone build carries the Firebase
  config yet.
- Server mode (`APP_CHECK_MODE`) is still `off`.
- No app with the proof has been released yet.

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

In `off` mode (the default), the gateway checks nothing.

| Request | `off` (default) | `monitor` | `enforce` |
| :--- | :--- | :--- | :--- |
| Valid token of one of our apps | not checked | goes on | goes on |
| No token, expired, forged, of another app or project | not checked | goes on, counted | 403 `app_not_recognized` |
| Google's keys could never be read since the start | not checked | goes on, counted | 503 `app_check_unavailable` |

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

## Signing keys

| Build | Key | Held by | Scope |
| :--- | :--- | :--- | :--- |
| Google Play installs | Play App Signing key | Google | one per app |
| APKs on GitHub (`build-apk.yml`) and bundles uploaded to Play | upload key | us (Actions secret `ANDROID_UPLOAD_KEYSTORE_B64`) | one for all three apps |
| Dev builds | debug key | each developer's computer | per computer |

These keys are final: nothing has to be changed later. Google keeps the Play
App Signing key. For each app, Play shows a current key in two parts (classic
and post-quantum) and one previous key, so three fingerprints per app. The
debug key on the owner's laptop is valid until 2056-07-04.

**Upload key backup.** Keep the keystore file and its passwords in a safe place
outside the repo and GitHub (an Actions secret cannot be read back); see
[frontend/docs/STORE_TESTING.md](../../frontend/docs/STORE_TESTING.md), section
2.1. If it is lost, Play can reset the upload key, but GitHub APKs signed with
a new key do not install over the old ones, so those users must uninstall
first. It is not confirmed that a backup exists.

### When a key is added or changed

For a new developer or computer, an upload key reset, or a Play key upgrade:

1. Get the SHA-256 fingerprint (with the `keytool` command in step 1 below, or
   Play Console → *App integrity*).
2. Add it in Firebase → *Project settings → General* to each app it signs.
3. Add the row to the table below.

No server change and no new release are needed. When a computer is lost or a
developer leaves, delete that debug fingerprint from all three apps. A new upload
key or Play key also needs new SHA-1 clients, or Google sign-in fails in those
builds: see [SOCIAL-SIGN-IN.md](SOCIAL-SIGN-IN.md). Whoever holds a registered
key can make an app that the server accepts.

### Registered SHA-256 fingerprints

Each app has five registered SHA-256 fingerprints (15 registrations in total:
three Play keys per app, plus the upload key and the owner's laptop debug key
on all three). Which of Play's three fingerprints is current or previous was
not mapped.

| App | Key | SHA-256 |
| :--- | :--- | :--- |
| Waddify (`app.waddify`) | Play App Signing | `A5:07:F5:9B:74:6D:98:2D:E2:25:50:57:92:52:52:79:44:D8:48:82:4E:C5:9B:19:D0:5E:CC:57:0C:0D:9F:86` |
| Waddify (`app.waddify`) | Play App Signing | `25:20:99:7A:CF:13:75:94:CB:C0:FC:52:C9:85:8E:C4:95:14:1E:BE:65:85:A7:A8:CC:45:4F:A7:E9:A3:2F:57` |
| Waddify (`app.waddify`) | Play App Signing | `A5:4F:27:7F:D2:5A:B9:43:4F:F4:81:92:D0:39:EE:EA:C3:EB:65:78:4C:C8:91:19:08:54:5A:92:53:32:91:5E` |
| Waddify Console (`app.waddify.console`) | Play App Signing | `80:40:93:1C:AE:CF:97:02:D8:DE:9B:48:0F:F0:D8:3F:2A:D1:97:C9:C4:25:8F:FA:D3:67:68:FA:18:27:D8:B6` |
| Waddify Console (`app.waddify.console`) | Play App Signing | `20:7E:3F:54:7D:BC:72:82:14:D8:78:F9:DC:D8:63:EA:58:FF:48:6A:A3:45:F9:6B:74:64:DE:2A:29:2B:A5:E0` |
| Waddify Console (`app.waddify.console`) | Play App Signing | `D7:7F:4C:B8:2D:12:FC:11:80:6C:2A:0D:C2:1C:AA:3E:6D:98:35:4A:AE:6B:EA:7C:A6:4B:E1:2F:61:CE:78:5D` |
| Waddify Employees (`app.waddify.employees`) | Play App Signing | `65:17:20:E1:FA:05:3C:B6:98:D6:C0:FA:83:25:50:34:AA:85:8D:5A:42:1A:33:6C:76:F6:FD:F8:55:7E:4C:25` |
| Waddify Employees (`app.waddify.employees`) | Play App Signing | `16:7B:53:51:3F:29:3C:E9:56:BA:5E:AC:E3:44:04:46:05:E3:C7:4A:23:40:72:2A:E6:AA:01:BE:17:1D:7D:41` |
| Waddify Employees (`app.waddify.employees`) | Play App Signing | `E8:1A:27:17:CE:C8:38:11:AE:6F:2D:03:0F:71:9F:E1:C1:FD:37:65:10:47:A1:77:CE:F3:3B:C7:10:E6:76:E0` |
| All three apps | Upload key | `E9:93:F9:E4:E3:48:82:D6:F7:F4:3C:42:63:15:8B:95:B8:8D:B3:F2:5D:20:B8:47:1A:B5:81:19:75:6A:60:1E` |
| All three apps | Debug key (owner's laptop) | `AD:A1:5E:D9:22:D8:74:A3:AA:45:69:6E:30:5E:06:E5:67:CD:0D:78:09:03:18:64:C6:09:10:7A:7C:DA:8D:BC` |

## Turning it on

### 1. Firebase console, project `qd-app-9687c`

The Android setup (steps 1 to 3 below) was done on 2026-12-30. The older
Firebase app `com.saascore.frontend` is unused by this and is not registered.

1. *Project settings → General* (**done, 2026-12-30**): the SHA-256 of every
   certificate in the table above is registered on each Android app it signs
   (Play App Signing keys, upload key, and the owner's laptop debug key). To
   read a developer's debug key:
   `keytool -list -v -keystore ~/.android/debug.keystore -alias androiddebugkey -storepass android`
2. Play Console → each of the three apps → *App integrity → Play Integrity API
   → Link Cloud project* (**done, 2026-12-30**): linked to Cloud project "Qd
   app" (`qd-app-9687c`).
3. *Security → App Check → Apps* (**done, 2026-12-30**): the three Android apps
   are registered with **Play Integrity**, with these settings:
   - *PLAY_RECOGNIZED*: **not required**. Otherwise Google refuses the APKs from
     GitHub and all dev builds. The certificates of step 1 are still checked.
   - *LICENSED*: not required.
   - Device integrity: **Device integrity**, as Google advises for apps
     installed from outside Google Play.
   - Token time to live: **1 hour**.

   **Check after registering:** when an app is newly registered, Google may fill
   in its own defaults (*PLAY_RECOGNIZED* required), which would refuse GitHub
   APKs and dev builds. Open the settings of the app again after registering and
   set them as listed above.
4. iPhone (**done, 2026-12-30**): the three iOS apps are registered in App Check
   with **DeviceCheck** (*Security → App Check → Apps → the app → Register →
   DeviceCheck*): the `.p8` of the Apple key "Waddify DeviceCheck", Key ID
   `8NUQ4BPU45`, Team ID `D77HT9ZH22`, token time to live **1 hour**. Firebase
   also shows App Attest as registered; the apps do not use it.

   The `.p8` is with the owner. Never put it in the repo. If it is lost, make a
   new key at Apple, upload it for all three apps, then revoke the old one.
5. iPhone builds: CI puts each app's `GoogleService-Info.plist` in the build from
   the secrets `GOOGLE_SERVICE_INFO_CUSTOMER_B64`,
   `GOOGLE_SERVICE_INFO_CONSOLE_B64` and `GOOGLE_SERVICE_INFO_EMPLOYEES_B64`
   (the base64 of the file) in `quick-delivery-mobile`. A build without its
   secret shows a warning and sends no proof: `enforce` then locks out its
   iPhones. Check for that warning before `enforce`.

Emulators cannot pass. Register a debug token (App Check → the app → *Manage
debug tokens*) and build with `--dart-define=APP_CHECK_DEBUG_TOKEN=<token>`;
release builds ignore it. Treat it as a password.

### 2. Server: count without refusing

In the production `.env`, then redeploy the gateway:

```bash
APP_CHECK_MODE=monitor
APP_CHECK_PROJECT_NUMBER=922116812180
APP_CHECK_APP_IDS=1:922116812180:android:c66018a31e7748b7d2f381,1:922116812180:android:1458b1f19de031b2d2f381,1:922116812180:android:37b7ec9398538dd9d2f381,1:922116812180:ios:367ca106de27108ed2f381,1:922116812180:ios:8f7243f27971c6c3d2f381,1:922116812180:ios:e633591d81f1c96ed2f381
APP_CHECK_PROBE_KEY=<openssl rand -hex 32>
```

The project number and App IDs are identifiers, not secrets. `APP_CHECK_APP_IDS`
lists all six apps (comma-separated, without spaces):

| App | Platform | App ID |
| :--- | :--- | :--- |
| Waddify (`app.waddify`) | Android | `1:922116812180:android:c66018a31e7748b7d2f381` |
| Waddify Console (`app.waddify.console`) | Android | `1:922116812180:android:1458b1f19de031b2d2f381` |
| Waddify Employees (`app.waddify.employees`) | Android | `1:922116812180:android:37b7ec9398538dd9d2f381` |
| Waddify (`app.waddify`) | iPhone | `1:922116812180:ios:367ca106de27108ed2f381` |
| Waddify Console (`app.waddify.console`) | iPhone | `1:922116812180:ios:8f7243f27971c6c3d2f381` |
| Waddify Employees (`app.waddify.employees`) | iPhone | `1:922116812180:ios:e633591d81f1c96ed2f381` |

A wrong value stops the deploy in its pre-flight check. Put the same
`APP_CHECK_PROBE_KEY` on the VM, or the user check of
[MONITORING.md](MONITORING.md) alerts once the server refuses:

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
