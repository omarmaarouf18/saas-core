# Physical Device Verification Checklist — Maps, Addresses & Road Distance

Use this checklist to sign off live Google Maps rendering, `/users/geo/*` address lookup, and `ROAD-DISTANCE` pricing on a physical Android (or iOS) device across all three Waddify apps before store/APK promotion.

> Follow [MAPS_LOCAL_DEV.md](MAPS_LOCAL_DEV.md) for key setup and per-flavor run commands.

---

## Pre-Flight Environment

- **Device / OS**: ___________________________
- **Build version / commit**: ___________________________
- **App builds tested** (all built with restricted `MAPS_API_KEY`):
  - Customer: `app.waddify` (`--flavor customer --dart-define=APP_CLIENT=customer`)
  - Owner Console: `app.waddify.console` (`--flavor console --dart-define=APP_CLIENT=console`)
  - Courier Employees: `app.waddify.employees` (`--flavor employees --dart-define=APP_CLIENT=employees`)
- **Backend**: `user-service` reachable via API Gateway with `GOOGLE_MAPS_SERVER_KEY` enabled for scenarios 1–3, 6, 8–10, and disabled/unset for scenarios 4 & 7.

---

## 1. Waddify Customer App (`app.waddify`)

### 1.1 Map Tiles & Light/Dark Style Rendering
- **Steps**: Open pickup/drop-off picker and an active order screen in Light mode, then switch phone/app theme to Dark mode. Pan and pinch-zoom.
- **Expected**: Google Maps vector tiles render sharply in both Light and Dark Waddify themes with smooth gestures and no OpenStreetMap tiles or watermark.
- `[ ] PASS   [ ] FAIL`   Notes: ___________________________

### 1.2 Pin Move Reverse Geocoding (`AR` + `EN`)
- **Steps**:
  1. In English (`en`), drag the picker map to a known street and lift your finger; wait for camera idle.
  2. Nudge the map slightly (`<= 15 m`) and stop.
  3. Type custom text into the Address field, then simulate offline/failed reverse geocode (airplane mode briefly) and move the pin.
  4. Switch app language to Arabic (`ar`) and drag the pin to another street.
- **Expected**:
  - Camera drag stops show `"Finding address..."` (`"بنحدد العنوان..."`) non-blockingly and populate the localized street/area text.
  - Micro-nudge `<= 15 m` does not trigger a redundant reverse lookup.
  - Failed reverse lookup keeps your typed text untouched.
- `[ ] PASS   [ ] FAIL`   Notes: ___________________________

### 1.3 Address Search Suggestions in Arabic RTL (`[ar]`)
- **Steps**: Switch language to Arabic (`ar`). Type at least 3 Arabic characters (e.g. `"قصر النيل"`) in the picker address field. Tap a suggestion from the dropdown.
- **Expected**: Suggestions list renders cleanly right-to-left without text clipping/overflow. Tapping a suggestion resolves Place Details (`GET /users/geo/place`), fills the address field, and snaps the map pin to that location.
- `[ ] PASS   [ ] FAIL`   Notes: ___________________________

### 1.4 Fallback When Server Key Is Missing (`/users/geo/*` -> `geo_unavailable`)
- **Steps**: Point against a `user-service` instance with `GOOGLE_MAPS_SERVER_KEY` unset (or invalid/blocked). Type in the picker address box and drag the pin.
- **Expected**: App shows the friendly manual-typing notice (never raw errors or crash). Typing an address manually still allows confirming the pin and completing a booking.
- `[ ] PASS   [ ] FAIL`   Notes: ___________________________

### 1.5 Missing App Key Degradation (`"Map unavailable"`)
- **Steps**: Install a build compiled **without** `--dart-define=MAPS_API_KEY=...`. Open Customer picker and active order tracking.
- **Expected**: Map frame displays `"Map unavailable"` cleanly (`Key('app_map_unavailable')`) instead of crashing or showing a blank tile box. Manual address entry, booking submit, order timeline, and order chat still work.
- `[ ] PASS   [ ] FAIL`   Notes: ___________________________

### 1.6 Road-Distance Booking Quote Matches Final Booked Price
- **Steps**: Choose pickup and drop-off points for a delivery or shipping service. Wait ~1 second for the booking card quote, note the `"X.X km · Y min"` line and quoted price (`EGP N`), then tap Book.
- **Expected**:
  - Booking summary shows road distance and duration (`"km · min"` / `"كم · دقيقة"`).
  - Created order price matches the server quote (`booked_price == quoted_price`, `distance_source == "road"`), and active order map displays pickup ring, drop-off square, and route polyline.
- `[ ] PASS   [ ] FAIL`   Notes: ___________________________

### 1.7 Routes API Disabled Fallback (`1.3x` Estimate + Rate-Limited Server Log)
- **Steps**: Unset `GOOGLE_MAPS_SERVER_KEY` on `user-service` (or block Routes API), request a booking quote twice in a row within 30 seconds, and complete a direct booking. Check `user-service` logs.
- **Expected**:
  - Quote & booking card show the approximate indicator (`~` / `"approx"` / `"تقريباً"`) and booking still succeeds (`distance_source == "estimate"`).
  - Server logs `[USER] Routes API fallback to 1.3x straight-line estimate (reason=unavailable)` **once** during that 1-minute window (not once per request), with no API key or coordinates printed.
- `[ ] PASS   [ ] FAIL`   Notes: ___________________________

---

## 2. Waddify Employees App (`app.waddify.employees`)

### 2.1 Offer & Active Job Road Distance, ETA, and Markers
- **Steps**: Sign in as a courier on `app.waddify.employees`. View an incoming offer and accept it to open the active job view.
- **Expected**:
  - Offer / job header displays the stored road distance (`km`) and duration (`min`).
  - Courier map loads Google Maps with pickup ring, drop-off square, self location dot, and route polyline; job status action buttons (`Arrive`, `Pick up`, `Deliver`) work both with and without `MAPS_API_KEY`.
- `[ ] PASS   [ ] FAIL`   Notes: ___________________________

### 2.2 Live GPS Location Tracking Smoothness
- **Steps**: Walk or drive short distances (or use mock GPS location updates) while watching the active courier map for 30+ seconds.
- **Expected**: The self dot (`courier_map_self`) tracks live GPS position updates smoothly without camera jitter, map reload flashes, or UI frame drops.
- `[ ] PASS   [ ] FAIL`   Notes: ___________________________

---

## 3. Waddify Console App (`app.waddify.console`)

### 3.1 Multi-Courier Fleet Map, Tap Sheet, and TalkBack Semantics
- **Steps**:
  1. Sign in as a business owner on `app.waddify.console` with at least 2 couriers reporting locations (e.g. one `available`, one `busy` / `offline`).
  2. Open the Fleet Map in Light & Dark modes.
  3. Tap a courier marker pin.
  4. Enable Android **TalkBack** and swipe across the courier markers.
- **Expected**:
  - All active couriers appear at their live positions with distinct status styling.
  - Tapping a courier pin opens the courier details bottom sheet.
  - TalkBack focuses each marker button and announces the courier's name and status clearly (no unlabeled buttons).
- `[ ] PASS   [ ] FAIL`   Notes: ___________________________

---

## Sign-Off

| App | Reviewer | Date | Result |
| :--- | :--- | :--- | :--- |
| `app.waddify` | | | `[ ] PASS  [ ] FAIL` |
| `app.waddify.employees` | | | `[ ] PASS  [ ] FAIL` |
| `app.waddify.console` | | | `[ ] PASS  [ ] FAIL` |
