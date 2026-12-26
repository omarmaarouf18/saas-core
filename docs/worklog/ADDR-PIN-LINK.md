# Worklog: ADDR-PIN-LINK — the address and the map pin are one thing

## Task and scope
- Task ID: ADDR-PIN-LINK (issue #28, owner decision 2026-12-25)
- Paths: `frontend/lib/features/customer/{picker_page,booking_page}.dart`,
  `frontend/lib/features/account/saved_addresses_page.dart`, `frontend/lib/l10n/`, `frontend/test/`

## Problem
The price comes from the pin, the courier reads the address, and the app let them disagree. ADDR-GEO
filled one from the other, but the customer could still:
- type any address and confirm without moving the pin;
- confirm the old address while the new pin's address was loading, or after that lookup failed;
- press "my location" with an address already filled;
- edit the text of a saved address and keep its pin.

## Decisions taken
- Choosing an address moves the pin, and moving the pin writes its address. Typed text that is neither
  cannot be confirmed or saved, and a line says what to do.
- Building, floor, apartment and landmark stay free: they do not move the pin.
- A new drop-off starts on the pickup with no address, so it must be chosen. A pickup without an address
  gets one when its picker opens.
- When the pin's address cannot be looked up (no key, Google down, rate limit, nothing found there), the
  customer types it. Otherwise nobody could book.
- Saved places are trusted as they are.
- No server change. The server cannot tell whether free text matches a pin without paying Google for each
  booking and rejecting honest wording. Old app versions are handled by raising the minimum version.

## Not covered
- App versions before this one, until the minimum version is raised.
- A modified app, which can send any address with any pin. Issue #28 stays open for this.
- Typed addresses while the lookup is unavailable, which is always the case without `GOOGLE_MAPS_SERVER_KEY`.
- A different address written in the landmark note, and saved addresses that already disagree.
- The company address on the owner's service page: optional text that no booking price uses.

## Verification
- `make check`: see the pull request.

## Unverified
- Real Google data and a real phone.

## Open questions
- none
