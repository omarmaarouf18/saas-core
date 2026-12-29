# Frontend UX Patterns (Established by Fixing)

> Source: these rules were extracted from the actual diffs that fixed audit
> groups A (Auth), C (Customer), E (Employee/Owner), and S
> (Shared/Settings/Wallet) of
> [UI_UX_AUDIT_2026-09.md](../history/frontend/UI_UX_AUDIT_2026-09.md), not written upfront.
> Each rule cites the reference implementation that proves it. This doc
> grows incrementally — one section per fixed audit group — so a future
> reader can trust every rule below is already the codebase norm, not an
> aspiration.

## 1. Error display: persistent inline banner, snackbar as supplement only

Any auth/form failure the user must act on renders a persistent
`ThemedErrorBanner(message: <provider error>, onRetry: <same action>)`
anchored above the relevant field — never a snackbar alone. The
snackbar (`ThemedSnackBar.showError`, keeping its `onRetry`) stays as a
transient supplement, not the sole signal.

Reference implementations: `forgot_password_screen.dart:137-143` (the
original), then `login_screen.dart` (`login_error_banner`),
`signup_screen.dart` (`signup_error_banner`), `otp_screen.dart`
(`otp_verify_error_banner` / `otp_resend_error_banner` — two sites
because verify and resend need different retries, selected by a local
failure-source flag so only one renders),
`reset_password_otp_screen.dart:177-188`, and
`kyc_document_upload_screen.dart` (`kyc_refresh_error_banner`).

Supporting invariants established with the rule: providers store
failures on `_error` (e.g. `fetchUserProfile` now stores instead of
bare-`debugPrint`) so screens have something to read; `logout()` /
`forceLogout()` clear `_error` so logged-out screens never render a
previous session's failure.

Framework note learned while codifying this: a `SnackBar` carrying an
action persists by Material default
(`persist = persist ?? action != null` in the framework's `SnackBar`),
so retry-bearing snackbars legitimately outlive the 2s
`snackBarDisplay` window. Tests assert the *banner* survives past the
window, not snackbar absence.

## 2. OTP completion: full-length entry verifies immediately (call-site contract)

Every production `OtpPinInput` usage wires
`onCompleted: (_) => <that screen's verify action>`, guarded by the
verify path's in-flight check (`auth.isLoading` early-return) so a
paste-then-tap or double-completion cannot double-submit. The Verify
`PrimaryButton` additionally disables via `isLoading` plus its own
in-flight lock.

Deliberately a call-site contract, NOT a widget default:
`OtpPinInput.onCompleted` is optional and already fires consistently on
every full-length entry; the widget cannot verify (no provider access,
no form validation, no navigation, no busy-state ownership), so an
"auto-verify default" inside the widget would couple a reusable input
to auth flows. Reference: `otp_screen.dart:324-327` (original),
`reset_password_otp_screen.dart:212-221` (aligned by the A7 fix).

## 3. Focal action: one PrimaryButton per screen state

Each screen state has exactly one focal CTA — the `PrimaryButton`
(amber filled). Secondary actions are `SecondaryButton(isOutlined: true)`,
never filled, so they cannot compete for attention.

Reference before/after: `reset_password_otp_screen.dart` stacked a
filled Verify `PrimaryButton` over a filled Resend `SecondaryButton`
(two equal-weight amber CTAs); Resend is now outlined + refresh-icon,
full-width, matching `otp_screen.dart:385-393`. Same demotion applied
per-slot in `kyc_document_upload_screen.dart`: only the first
incomplete upload slot keeps the focal `PrimaryButton`
(`firstIncompleteKey`); remaining incomplete slots render outlined
`SecondaryButton`s with identical keys/text/handlers.

## 4. Busy state: every manual refresh/retry shows busy and locks re-trigger

Any manually-triggered refresh or retry action must show a busy
indicator and refuse re-trigger until it resolves. Reference:
`kyc_document_upload_screen.dart` (`_isRefreshing` flag set around
`fetchUserProfile`, early-return guard, AppBar refresh icon swapped for
an 18px spinner `kyc_refresh_busy` until resolve) — covering the
post-frame auto-refresh, the AppBar tap, and pull-to-refresh, which all
share `_refreshUserData`.

Size exception, recorded not hidden: the AppBar spinner is intentionally
a raw `CircularProgressIndicator`, because `ThemedLoadingIndicator` is a
centered full-size widget that cannot fit AppBar action bounds (tracked
against open audit item X-01's remaining-sites list).

## 5. Loading vs failure vs empty — three distinct states

Every fetch has three outcomes — in-flight, failed, genuinely empty —
and each renders visually distinctly. A screen that only branches on
`isEmpty` is presumed incomplete: loading flashes the empty card, and
failure masquerades as "nothing to show".

Reference implementations (audit group C):
- Provider flags distinguish in-flight from settled:
  `chat_provider.dart:25,52,73,98` (`_isLoadingHistory` set/cleared
  around `fetchChannelHistory`; the pre-existing `_isLoading` was owned
  by other flows and could never fire these branches).
- Screens gate the loader on the flag, not on emptiness:
  `ticket_chat_screen.dart:300` (`isLoading || isLoadingHistory`),
  `chat_screen.dart:281` (added `isLoadingHistory` arm —
  `isConnecting` is still false during history fetch),
  `customer_home_screen.dart:664-670` (activity skeleton while
  `isLoading && activeJobs.isEmpty`).
- Failures surface Rule 1's banner with retry instead of the empty
  render: `ticket_chat_screen.dart:289-294`
  (`chat.error != null && subscriptionError == null` →
  `ThemedErrorBanner(onRetry: _connectAndLoad)`, mirroring
  `chat_screen.dart:262-266`); `rating_screen.dart:38,105,131,136,440-446`
  (`_otherPartyStatusError` flag → `rating_status_error_banner`
  instead of the "waiting" visualizer); per-card
  `customer_marketplace_screen.dart:1309,1333-1361` (`_failed` flag →
  compact refresh retry instead of `noRatingsLabel`, which is now
  reserved for genuine zero counts).
- Home error composition: `customer_home_screen.dart` renders error,
  loading, list, or empty exclusively — the failure banner no longer
  co-renders above a contradictory "no orders" card.
- Send-failure parity: `ticket_chat_screen.dart:200`
  (`onRetry: _sendMessage`, straight copy of
  `chat_screen.dart:102-106`).

## 6. Dismiss gesture consistency: input dialogs lock, read-only dialogs may not

Any dialog collecting user input is `barrierDismissible: false` by
convention — an outside tap must never discard a draft. Read-only or
confirmation-only dialogs may remain dismissible.

Reference: the two locked outliers
`customer_tickets_screen.dart:56` and `job_status_screen.dart:1275`
(both `CreateTicketDialog` sites), matching the pre-existing majority
`customer_marketplace_screen.dart:757` (`_BookingDialog`) and
`cancel_job_dialog.dart:41`. The existing Cancel/close buttons remain
the single exit; no dialog named outside this set was touched. Invariance
re-verified in Group E (finding E18): `cancel_job_dialog.dart:41`
remains intentionally `barrierDismissible: false` to lock against accidental
draft destruction when collecting typed cancellation reasons.

## 7. Background progress indicator: animate unbounded waits

Any unbounded background wait the user cannot observe directly —
dispatch searching for a courier, polling, reconnect — gets a
lightweight animated signal, never static text alone.

Reference: shared `pending_pulse_dot.dart` (`PendingPulseDot`, 8px
fade loop on `AppMotion` tokens — one widget for all sites, not three
bespoke animations), wired where each screen's own pending condition
holds: `job_status_screen.dart:727,766,822-824` (`showPendingPulse`,
true only while status is exactly `pending_dispatch`),
`customer_jobs_screen.dart:356` (existing `isPendingDispatch` flag),
`customer_job_map_screen.dart:297` (the waiting notice itself only
renders while no marker arrived, so the dot renders and clears with
it — that screen carries no status field).

## 8. High-stakes action confirmation & decision-specific feedback

Irreversible, destructive, or financially consequential operations
(cancellations triggering customer escrow refunds, rejecting courier
cancellation requests, freezing worker access) must never fire immediately
on tap. They require explicit confirmation via `ConfirmActionDialog.show`
with `isDestructive: true`, explaining the concrete consequences upfront
(escrow refund amount, courier assignment status, login revocation).
Opposing outcomes must provide distinct, localized feedback rather than
generic status toasts.

Reference implementations:
- Owner cancellation request decisions (`home_screen.dart:1283-1324` /
  `_respondCancellationRequest`): Approve explains full escrow customer
  refund; Decline explains courier remains assigned to active job; both
  wrapped in `ConfirmActionDialog.show`. Success yields distinct localized
  snackbars (`ownerCancelRequestApproved`, `ownerCancelRequestDeclined`)
  and surfaces specific server error feedback on failure (audit E12, E26).
- Owner job cancellation (`home_screen.dart:1354-1375` / `_handleCancelJob`):
  Active job cancellation specifies upfront escrow refund warning
  (`ownerCancelJobEscrowWarning(amount)`) or plain cancellation notice
  (`ownerCancelJobPlainWarning`) inside `CancelJobDialog.show(bodyText: ...)`
  (audit E13).
- Worker account freeze/unfreeze (`employee_screen.dart:656-690`): Wrapped in
  `ConfirmActionDialog.show` with explicit warning copy
  (`freezeWorkerConfirmMessage(targetEmail)`) stating immediate login
  block and dispatch hiding (audit E14).

## 9. Actionable filtered empty states with one-tap recovery

When a search query, category, or status filter yields zero results, screens
must never render bare unstyled text or dead-end copy. Filtered views must
render `ThemedEmptyState` with a search-off icon
(`Icons.search_off_outlined`), clear descriptive copy explaining the zero
state, and a primary CTA ("Clear Filters") that resets the filter and search
controllers back to baseline in one tap. On empty map/location views, provide
a prominent refresh affordance.

Reference implementations:
- Employee roster (`employee_screen.dart:304-320`):
  `filtered_empty_employees_state` resets `_searchController` and
  `_statusFilter = 'all'` via `clearFiltersBtn` (audit E4).
- Owner history (`owner_history_screen.dart:373-387`):
  `filtered_empty_jobs_state` resets `_jobsSearchController` and
  `_jobsStatusFilter = 'all'` (audit E5).
- Reconciliation queue (`owner_reconciliation_queue_screen.dart:280-297`):
  `filtered_empty_recon_state` resets `_searchController` and
  `_selectedCategory = 'all'` (audit E6).
- Fleet live map (`owner_fleet_map_screen.dart:454-485`):
  `empty_fleet_refresh_button` inside empty fleet notice directly calls
  `hydrateOwnerFleet` (audit E7).

Supporting invariant: Empty states render only when fetch succeeded
(`error == null && !isLoading`); network failures branch to Rule 1 error
banners instead.

## 10. Touch target standard: 44×44px minimum bound

All interactive controls (filter chips, segmented pills, expansion/collapse
chevrons, icon toggles) must meet the standard 44×44px minimum touch target
size (`minWidth: 44, minHeight: 44`), even when visually compact. Use
`BoxConstraints(minHeight: 44, minWidth: 44)` with centered child alignment or
padded `ConstrainedBox` bounds.

Reference implementations:
- Shared `pill_filter_bar.dart:106-125`: `PillFilterBar` chip containers
  upgraded from fixed `height: 36` to `constraints: BoxConstraints(minHeight: 44, minWidth: 44)`
  and `alignment: Alignment.center`. Per repo shared-widget discipline, this
  single shared fix elevated touch target compliance across employee roster
  (`employee_screen.dart`), owner history (`owner_history_screen.dart`), and
  reconciliation queue (`owner_reconciliation_queue_screen.dart`) (audit E20).
- Fleet live map (`owner_fleet_map_screen.dart:320-448`): Floating filter pills
  (`fleet_filter_pill_all`, `fleet_filter_pill_on_route`,
  `fleet_filter_pill_idle`) constrained with `minHeight: 44, minWidth: 44`
  (audit E21).
- Employee jobs screen (`employee_jobs_screen.dart:1016-1046`): Job card detail
  expansion toggle wrapped in `ConstrainedBox(constraints: BoxConstraints(minHeight: 44, minWidth: 44))`
  with rounded ripple bounds (audit E22).

## 11. Form validation separation & progressive disclosure

Client-side input validation must be cleanly separated from top-level network
retry banners. Field-level validation belongs inline beneath the respective
inputs (`AutovalidateMode.onUserInteraction`) and must never trigger a
top-of-screen API retry banner. Non-text inputs (such as location/coordinate
pickers) require dedicated inline error notices. Long or multi-section
configuration forms must employ progressive disclosure (e.g. collapsible
`ExpansionTile` panels) to prevent form fatigue without removing
configuration capabilities.

Reference implementations:
- `owner_configuration_screen.dart`:
  - `ThemedErrorBanner(key: Key('owner_config_fetch_error_banner'))` is
    reserved exclusively for initial service fetch network failures
    (`_fetchError != null && services.isEmpty`) (audit E10).
  - Top-of-screen `_errorMessage` banner is reserved strictly for mutation API
    failures (`createService` / `updateOwnerServiceConfig`), while form
    validation errors (address, working hours, missing coordinates via
    `owner_config_location_inline_error`) render inline beneath their respective
    controls (audit E11, E15).
  - Progressive disclosure: 7-day schedule configuration wrapped in
    `ExpansionTile(key: Key('schedule_per_day_expansion_tile'))` inside
    transparent `Material` wrapper within `ThemedCard` (audit E17).
- Shared widget: `ThemedTextField` (`themed_text_field.dart`) exposes
  `autovalidateMode` parameter to allow declarative form validation on
  interaction without altering global defaults across the app.

## 12. Stale-while-revalidate telemetry & non-blocking background signals

Background network synchronization or telemetry revalidation on screens with
existing active content (such as live courier maps or job dispatch queues) must
NOT clear or flash existing data. Stale data must remain visible while
revalidating ("stale-while-revalidate"), accompanied by a slim, non-blocking
progress signal (`LinearProgressIndicator`) rather than full-screen blocking
loaders. Incoming push events (e.g. new dispatch alerts) surface transient
feedback (`ThemedSnackBar.showSuccess`) without interrupting current workflow.

Reference implementations:
- `map_tracking_provider.dart:84-176` and `owner_fleet_map_screen.dart:142-236`:
  `hydrateOwnerFleet` preserves existing `_employeeMarkers` during fetch,
  swapping atomically upon receipt; screen renders non-blocking
  `fleet_map_revalidating_indicator` (`LinearProgressIndicator`) across the
  top of the map instead of blanking the canvas (audit E16).
- `employee_jobs_screen.dart:230-265`: Refreshes render
  `LinearProgressIndicator(key: Key('employee_jobs_refresh_indicator'))` when
  jobs already exist, preventing silent content swaps under active couriers
  (audit E19).
- `employee_home_screen.dart:50-65`: Incoming `job_alert` WebSocket/push
  signals trigger transient
  `ThemedSnackBar.showSuccess(key: Key('job_alert_dispatch_snackbar'), l10n.newDispatchAlertMessage)`
  (audit E19).

## 13. Focal hierarchy elevation on multi-card control panels

When a control panel contains multiple configuration cards, the primary
operational entity (e.g. active employee roster) must visually dominate over
secondary or destructive management forms. Primary entities use elevated cards
(`variant: ThemedCardVariant.elevated`, semantic top accent colors, and domain
icon badges). Secondary or destructive operations (e.g. worker freeze/unfreeze)
must be demoted into warning-styled or collapsed disclosure panels. Deceptive
static or mock chips with no real functionality must be excised completely in
favor of genuine pending action queues.

Reference implementations:
- `employee_screen.dart:194-700`: Roster card elevated with primary brand
  accent and user-group badge; destructive freeze/unfreeze form demoted to an
  administrative warning panel with warning border and
  `ExpansionTile(key: Key('freeze_worker_expansion_tile'), initiallyExpanded: false)`
  (audit E23).
- `owner_configuration_screen.dart`: Business identity and pricing cards
  elevated with semantic icons (`Icons.storefront_outlined`,
  `Icons.payments_outlined`) and primary save CTA wrapped in dedicated
  `ThemedPanel` (audit E24).
- `home_screen.dart:1046-1120`: Excised static mock maintenance chip
  ("Van #402 engine warning") that routed to employee roster without
  maintenance functionality, preserving only real pending reconciliation queue
  alerts (`urgent_reconciliation_chip`) (audit E25).

## 14. Card-geometry-matched skeleton loaders

Initial loading states for structured lists, rosters, and administrative queues
must render animated skeleton placeholders matching the exact card geometry of
loaded data (avatar, title, subtitle badges, and actions), rather than bare
centered spinners. This prevents layout shifts and gives users immediate spatial
orientation. Reserve pull-to-refresh spinners exclusively for subsequent
updates when data is already displayed.

Reference implementations:
- Shared `skeleton_loader.dart`: Extended with `EmployeeRosterCardSkeleton`
  (worker avatar, username, email, ID badge, status chip),
  `AuditTrailCardSkeleton` (audit action, timestamp, client IP),
  `LedgerCardSkeleton` (financial category icon, description, job ID, amount),
  and `ReconciliationCardSkeleton` (escrow order header, failure detail rows,
  dual resolution actions).
- `employee_screen.dart:130-180`: Roster initial load uses `ListView.separated`
  of `EmployeeRosterCardSkeleton` (`employees_roster_skeleton_list`); audit trail
  uses `ListView.builder` of `AuditTrailCardSkeleton` (`audit_trail_skeleton_list`)
  (audit E1).
- `owner_history_screen.dart`: All three history tabs render dedicated card
  skeletons during initial fetch: `AuditTrailCardSkeleton` list
  (`owner_history_activity_skeleton_list`), `EmployeeJobCardSkeleton` list
  (`owner_history_jobs_skeleton_list`), and `LedgerCardSkeleton` list
  (`owner_history_ledger_skeleton_list`) (audit E2).
- `owner_reconciliation_queue_screen.dart`: Supplies `ReconciliationCardSkeleton`
  list (`reconciliation_queue_skeleton_list`) as `loadingWidget` to
  `ListScreenTemplate` (audit E3).

Test-harness note: `SkeletonLoader` uses an infinite shimmer loop on
`AppMotion` tokens; widget tests must pump fixed frames (`tester.pump()` and
`tester.pump(const Duration(milliseconds: 50))`), never `pumpAndSettle()`, which
would time out against the infinite animation.

## 15. First-paint hydration: never render defaults as fact

A screen that opens on a fresh provider (deep link, fresh login) must
self-hydrate its slice in `initState` and render an exclusive loader
until the first fetch settles — never provider defaults (`'free'` tier,
`$0.00` balances) presented as real data with the wrong CTAs enabled.

Reference implementations:
- `OwnerProvider.isDashboardHydrated` (flag set only on successful
  `fetchDashboardData`, mirroring the `fetchPlatformConfig` cached-value
  guard): `subscription_screen.dart` fetches in `initState` only when the
  flag is false, and renders `subscription_loading_indicator` exclusively
  while `isLoading` (audit S1); `wallet_screen.dart` fetches
  `fetchDashboardData` in `initState` token-guarded like its own refresh
  path (audit S16).
- Three exclusive states per Rule 5 hold on both screens: loading,
  error banner, or content — never loader-plus-stale-tier.

## 16. Section-level loading-vs-empty gates

On screens with several independently-fetched sections, EACH section
gates its empty state on `!isLoading` (or renders a section-level
shimmer): a mid-refresh list must never masquerade as empty, even when
a sibling slice already settled.

Reference: `wallet_screen.dart` payout + ledger sections render
`payout_section_loading` / `ledger_section_loading` (slim inline
`ThemedLoadingIndicator`s) while their list is empty AND `isLoading`
holds, reserving the genuine empty cards for settled emptiness
(audit S11).

Test-harness note: the pinned-loading test uses fixed-frame pumps, not
`pumpAndSettle()` — the inline spinners animate indefinitely, same
class of timeout as the Rule 14 skeleton shimmer.

## 17. Stored-error discrimination with status-aware copy

When the provider already stores `_error` + `_lastErrorStatusCode`
(post-A4 contract), the screen reads BOTH and picks copy by status:
429 lockout surfaces the verbatim server text (with wait time) under
its own banner key with NO retry affordance (retries extend the
lockout); other non-401 failures surface the stored
server/connectivity copy; only a true 401 keeps the generic
wrong-password string. Each failure source keeps its own banner with
its own retry (load-retry vs submit-retry never share a banner).

Reference implementations:
- `auth_provider.dart` `toggleTwoFactor` catch now stores
  `_lastErrorStatusCode` alongside `_error`, matching
  `fetchUserProfile` / `verifyResetCode`; the settings disable dialog
  branches on it (`disable_2fa_lockout_banner` vs
  `disable_2fa_password_error`), mirroring the reset-code lockout
  banner's `onRetry: isLockedOut ? null` (audit S5).
- `my_account_screen.dart` captures the stored profile-refresh error
  into `_loadError` and renders `my_account_load_error_banner` with a
  reload-then-repopulate retry, distinct from the submit-scoped banner
  (audit S4).

## 18. Billing-change confirmation ceremony

Any mutation with money consequences in either direction (immediate
charge on upgrade, immediate feature loss on downgrade) routes through
`ConfirmActionDialog.show` stating price, effective timing, and
feature consequences upfront — never one-tap. Downgrade is styled
`isDestructive: true`, matching the recon-resolve destructive
convention; the post-failure snackbar retry still re-fires the network
call directly (already-confirmed intent).

Reference: `subscription_screen.dart` `_confirmAndChangeSubscription`
with `subscriptionUpgradeConfirmTitle/Message` and
`subscriptionDowngradeConfirmTitle/Message` (EN + Egyptian-AR via
`gen-l10n`) (audit S7).

## 19. Last-good cache preservation + one refresh routine

A list-fetch failure must never wipe the cached list: keep last-good
data and let the Rule 1 banner + retry be the sole error signal, never
a contradictory empty state beside it. And every refresh entry point
on a screen (pull-to-refresh, banner retry, section empty-state
button) points at ONE routine refetching the SAME slices, so a failure
can never survive the retry placed next to it.

Reference implementations:
- `owner_provider.dart` `fetchPayoutRequests` catch keeps
  `_payoutRequests` and returns them (audit S6).
- `wallet_screen.dart` `_refreshAll()` (dashboard + config + payouts)
  serves pull, banner retry, and ledger-empty refresh alike —
  proven by the test where only the unified refresh surfaces a fresh
  payout outage as the wallet banner (audit S15).

## 20. Interaction locks on sensitive or in-flight operations

Sensitive dialogs lock dismissal to match the majority (input dialogs
`barrierDismissible: false` per Rule 6; close disabled while
submitting), and every mutating control locks for its whole round-trip
(disabled + progress indicator until resolve, per Rule 4's
refuse-re-trigger principle extended from refresh buttons to toggles).

Reference implementations:
- `email_change_dialog.dart`: `barrierDismissible: false` in `show()`
  (the two-step OTP state must survive outside taps) and close
  `onPressed: _isLoading ? null : pop`, mirroring
  `deposit_funds_dialog.dart` / `payout_request_dialog.dart` exactly
  (audit S12, S13).
- `settings_screen.dart`: `SettingsScreen` is now `StatefulWidget`
  (const constructor, all five call sites unchanged) holding
  `_toggling2fa` — the enable path sets it around the await
  (cleared in `finally`) and renders
  `settings_2fa_toggle_progress` instead of the switch while set, so
  rapid taps cannot queue multiple PATCHes (audit S10; same defect
  class as tracked E-05, different control).

## 21. Inline field-error ownership, delete-with-undo, actionable zero-states

Validation feedback lives AT the field that needs it: the input row
owns a dedicated `Form` scope with `AutovalidateMode.onUserInteraction`
so cap/empty errors render inline, never in a distant top banner; a
form `reset()` after each successful add prevents the cleared field
from flashing a spurious required error. Destructive-but-lightweight
deletes skip the confirmation dialog in favor of a success snackbar
with an Undo action that reinserts the exact item at its stored index.
Genuinely-empty collections render `ThemedEmptyState` (icon + copy +
action that focuses the input or adds typed text), never bare text.

Reference implementations (`my_account_screen.dart`, audit S9/S8/S3):
- `_addressFormKey` scope + inline validator reusing
  `myAccountMaxAddressesError` and new `myAccountAddressRequired`
  (EN + Egyptian-AR); submit-time >10 guard kept as a server-data
  safety net.
- `_removeAddress` follows with `myAccountAddressRemoved` snackbar
  (`my_account_address_removed_snackbar`) carrying `undoAction`
  (`UNDO`), reinserting at the clamped original index.
- Zero addresses render `my_account_no_addresses_state`
  (`Icons.location_on_outlined`, existing copy, `ADD` action) focusing
  `_newAddressFocusNode` or adding typed input.

Shared-widget notes (both additive, existing call sites unaffected):
`ThemedTextField` exposes `focusNode` passthrough; `ThemedSnackBar.showSuccess`
exposes `actionLabel`/`onAction` rendering a `SnackBarAction` mirroring the
`showError` retry pattern.

## 22. Label copy rules: no parens, sentence case, units in the input

User-facing labels and hints never contain parentheses. Units and
currency live in the input's `suffixText`/`prefixText` ("Coverage radius"
+ suffix "km"; "Base price" + prefix "$"), never in the label text.
Optionality is expressed one consistent way — a trailing "· optional"
in the label (`locationNoteLabel`, `privateFeedbackLabel`) — never
"(Optional)". Read-only state is expressed with a lock icon plus helper
text, never "(Read-Only)" (`my_account_screen.dart:441-459`: disabled
email field with lock `prefixIcon` and `myAccountEmailNote` caption).
Acronyms expand to plain words in labels ("Cash on delivery", "Identity
verification"); the acronym may appear once in a helper/subtitle if
users need it (`codOptionSubtitle`, `betaEscrowNote`). Labels and
buttons use sentence case throughout (proper nouns and brand names like
InstaPay keep their casing). Examples in hints use a comma, not
"(e.g. ...)". Balance-strip and chip labels stay short enough not to
truncate at 360dp (`walletTotalBalance` "Total", `walletWithdrawable`
"Available", `walletLockedEscrow` "Locked", `balanceTrendChipMock`
"+8.4%" — the longer predecessors overflowed the hero/strip rows with
yellow/black stripes in the wallet goldens). Language-picker entries
keep native endonyms with no parens (`langArabic` "عربي مصري",
`langAuto` "System default" / "لغة الجهاز").

Reference: F3 relabel pass (41 ARB keys rewritten EN + Egyptian-AR with
exact key parity; `ThemedTextField` `prefixText`/`suffixText`
passthrough; `unitKm` l10n key for the localizable "km"/"كم" suffix).
Guarded by `test/arb_label_guard_test.dart` (paren ban outside an
explicit — currently empty — allowlist, EN/AR key parity, inline-unit
ban on unit labels).

## 23. One intent, one control per location block

Each booking location block (pickup, destination) is one card with one
spatial summary and ONE edit affordance. The summary shows the typed
street/house/landmark note when present, otherwise `JobLocationMiniMap`
as the spatial preview — never bare coordinate text as the primary
summary (the mini-map's small secondary caption is the sanctioned
exception, kept deliberately for rural-handoff precision). The single
"Change" action (or whole-card tap) opens the picker, where the note
field already lives — so no second "add note" button may end in the
same picker. Likewise "use my current location" exists once, as the FAB
inside `LocationPickerMap` (same permission-denied snackbar and error
path); no second standalone button may end in the same picker unless it
produces a distinct outcome. Loading, permission-denied, and error
behavior of the surviving entry point are preserved, not reimplemented.

Reference: F4 unification in `customer_marketplace_screen.dart`
(`_BookingDialogState` pickup + destination blocks; removed
`use_current_location_pickup_button`,
`booking_pickup_coords_text`, `add_destination_note_button`,
`_useCurrentLocationForPickup`, and the dead `addDestinationNoteBtn`
ARB keys; added `booking_pickup_minimap`). Tests pin one edit control
per block, no primary-coords text in either block, and the FAB flow
(stage-without-apply, confirm-applies, denied-snackbar-applies-nothing).

## 24. Enum labels: one mapping per family, never raw codes

Backend enum codes (`payment_method`, `role`, tier, `payout_method`,
ledger `type`, escrow-failure reason, job `status`) never render through
`uppercaseLabel` as shouting machine text (`DEPOSIT`, `PENDING PAYMENT`).
Each family has one localized mapping in `lib/core/enum_labels.dart`
(EN + Egyptian-AR ARB keys, reusing existing keys where the meaning is
identical) with a `humanizeMachineCode` fallback (underscores to spaces,
sentence case) for unknown values and `statusUnknown` for empty ones.
`StatusBadge` keeps its known-status `status*` mappings; only its
unknown-status default humanizes now (badge uppercase styling of the
localized label is unchanged). The recon-queue unknown-reason default
routes through the same fallback (closes sweep S1). Truncated IDs stay
raw per the sanctioned tracking-ID convention.

Reference: B1 pass (7 families, 14 new `enum*` ARB keys, 19 call sites
across 12 screens + `StatusBadge` + recon queue). Guarded by the
`arb_label_guard_test.dart` enum-field scan (fails on any
`uppercaseLabel(<enum field>)`; fail-first proven with a planted probe)
and `test/enum_labels_test.dart` (per-family EN/AR + fallback cases).
Longer friendly names are layout-checked: the fare summary row and the
shared `RouteTimeline` metrics row both flex with ellipsis after this
pass fixed two real 360dp overflows they exposed (33px fare row, 214px
metrics row).

## Completion (full 62-finding audit closed)

Rules 1–4 came from audit group A (A1–A10); Rules 5–7 from audit group C
(C1–C10); Rules 8–14 from audit group E (E1–E26); Rules 15–21 from audit
group S (S1–S16). Table-verified tally: A 5 P1 / 5 P2 / 0 P3, C 0 / 3 / 7,
E 3 / 20 / 3, S 4 / 10 / 2 — 62/62 addressed, 0 deferred. (The audit
doc's §2 header prose claims "11 P1 / 39 P2"; the 62 table rows
themselves sum to 12 P1 / 38 P2 / 12 P3 — the rows are authoritative.)
The 11 §5 open questions Q1–Q11 explicitly need product/device
confirmation and were never findings, so they stay open and untouched
by design; the §4 verified-OK items were confirmed non-findings and
likewise untouched.
