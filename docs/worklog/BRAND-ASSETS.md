# Worklog: BRAND-ASSETS — audit of the brand images in the apps

## Task and scope
- Task ID: BRAND-ASSETS
- Item IDs covered: none (owner request: check the branding and assets so no image has a bug)
- Allowed paths: `frontend/**` (native assets, one chat widget, tests), this file
- Agent branch: `claude/project-thread-iefchk`, created from `main`

## Decisions taken
- Checked: every icon, splash and notification image on Android, iOS, macOS, web and Windows (size, alpha, safe zone, colour) and the screen goldens.
- Android push accent was still the old yellow; now Nile, the same as the in-app notification.
- Android 12+ ignores the splash bitmap, so `values-v31` / `values-night-v31` give the system splash the Ink background and the mark. The icon is a separate drawable because the console and employees launcher foregrounds have Ink parts.
- iOS console and employees used the customer icon; each has its own set, same artwork as Android.
- Web, macOS and Windows still had the Flutter logo and the name "frontend". They are not released, but now carry the Waddify icon and name. The macOS `PRODUCT_NAME` stays `frontend` (it is also the binary name).
- Chat photos hold a 160 dp space while loading.
- Price offer page: Decline takes the width of its label (up to half the row). In Arabic at 360 dp it was cut ("مش موا..."). The two `ord_proposal` goldens changed for this.
- All PNGs are rendered from `docs/design/waddify/app-icon.svg`.

## Verification
- See the commit's `make check`.

## Unverified
- iOS build (needs macOS). Splash and push colour on a real phone.

## Follow-ups / out-of-lane findings
- none

## Open questions
- none
