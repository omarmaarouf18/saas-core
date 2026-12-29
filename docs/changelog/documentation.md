# Documentation Changelog

This file tracks historical entries for the primary category: **Documentation Changelog**.

---

## Duplicates and Dead Steps Removed from the Docs (DOCS-CLEAN-1)

- **Implementation Detail**: Seven duplicate or finished documents and the mockups of screens deleted in 2.0.0 are gone, and finished audits moved to `docs/history/`. The release steps are in `docs/RELEASE.md` and the manual deploy and rollback commands in `docs/DEPLOYMENT.md` sections 7.3 and 7.4 only. Changelogs, ADRs and worklogs were kept whole. DOCS-FOLD-TOTP later added the console sign-in to these shared docs.
- **Commit SHA**: ``00c57fbf50e14eb9a19a4b4af7ffa34de14e623d``
- **Related Commit SHAs**: ``e5236e8897a8f798d86ef63399ae4ee57c963416``, ``5194371f9fe11a790d45f33f8a54350fd98c84e9``, ``54db237693f5870684fd0019498c1d5701cf7870``
- **Verification**: per worklog (`make check`).
- **Worklog**: [docs/worklog/DOCS-CLEAN-1.md](../worklog/DOCS-CLEAN-1.md)

## Documentation Checked Against the Code (DOCS-AUDIT-1)

- **Implementation Detail**: The deployment, backup, monitoring, release, staging, CI and mobile guides, the application map and the admin API examples were compared with the code and corrected. Old audits and proposals stay in place and are marked Historical in `docs/README.md`.
- **Commit SHA**: ``f6ca53570d4e5db9dc093f1b78acb8c32d35e0cc``
- **Related Commit SHAs**: ``b21e8a9c9bd6d9dde9387c60f9091140c836c8f6`` (release, staging, CI and workflow guides), ``d23c60a97803c069de53c9f73efdd4942c0421e7`` (mobile app guides), ``571ce1dbec484476a5fb0c96e56da0246a7f5ae0`` (application map, admin API and index)
- **Verification**: per worklog (`make check`; nothing was checked on the production VM).
- **Worklog**: [docs/worklog/DOCS-AUDIT-1.md](../worklog/DOCS-AUDIT-1.md)

## Runbook for Sign-In with Google and Apple (OAUTH-DOCS, #12)

- **Implementation Detail**: `docs/runbooks/SOCIAL-SIGN-IN.md` holds the state, the flow, the client IDs and how to turn Apple on. The server steps stay in `docs/DEPLOYMENT.md` and the app steps in `frontend/docs/SOCIAL_SIGN_IN.md`.
- **Commit SHA**: ``445dd8715fae765ef328632fcaba4d3e9deadb92``
- **Verification**: per worklog (compared with the code, `make check`).
- **Worklog**: [docs/worklog/OAUTH-DOCS.md](../worklog/OAUTH-DOCS.md)

## Shared Docs Catch-Up to 2026-12-26 (DOCS-FOLD-3, DOCS-FOLD-4, CONSOLE-RELEASE-ORDER)

- **Implementation Detail**: 41 worklogs folded on 2026-12-25 (#5) and the 17 that were still missing after it. The console release order is one numbered list in `docs/DEPLOYMENT.md`. `docs/frontend/ARCHITECTURE.md`, the sync troubleshooting table and the README runbooks describe the current app and console.
- **Commit SHA**: ``2faf3731eb55327ce12a1c50bb932d8267a3507c``
- **Related Commit SHAs**: ``30fdfc6285f4f47c23c968074d03b7ecef5ab76d`` (console release order)
- **Verification**: per worklog (`make check`).
- **Worklog**: [docs/worklog/DOCS-FOLD-3.md](../worklog/DOCS-FOLD-3.md), [docs/worklog/DOCS-FOLD-4.md](../worklog/DOCS-FOLD-4.md), [docs/worklog/CONSOLE-RELEASE-ORDER.md](../worklog/CONSOLE-RELEASE-ORDER.md)

## Every Endpoint Described in the Application Map (DOCGEN-KNOWN, #11)

- **Implementation Detail**: 15 endpoints had TODO cells in `docs/APPLICATION_MAP.md`; all are described, and `TestNoTODOCells` fails when a new route has no description. The generator follows a method check into a helper of the same package. The stale unregister flow and the website repository name in `docs/REPOSITORY_MAP.md` were fixed.
- **Commit SHA**: ``fb03bbed535fc80736a9ddcc281b3e2c1e774c06``
- **Verification**: per worklog (`TestNoTODOCells` fails on the old generator).
- **Worklog**: [docs/worklog/DOCGEN-KNOWN.md](../worklog/DOCGEN-KNOWN.md)

## Shared Docs Catch-Up to November 2026 (DOCS-FOLD)

- **Implementation Detail**: Folded the worklogs merged up to FE-NOTIF-RENDER into the changelog, rewrote the stale parts of `AI_CONTEXT.md`, updated `docs/frontend/STATUS.md`, `docs/README.md` and `docs/REPOSITORY_MAP.md`, and corrected invented details found in review.
- **Commit SHA**: ``4bba40098e2a4b44f323956a2af1c4f8a9826b5a``
- **Verification**: per worklog (`make docs-check`, all cited commits checked).
- **Worklog**: [docs/worklog/DOCS-FOLD.md](../worklog/DOCS-FOLD.md)

## Waddify Rebrand Decision Record, Brand Spec and Mark Assets (REBRAND-DOCS, ADR-0029)

- **Implementation Detail**: Authored [ADR-0029](../adr/0029-rebrand-to-waddify.md) recording the rebrand from Quick Delivery to Waddify / ودّيفاي (neutral-platform positioning, brand architecture, taglines, 55° pigeon mark, palette, Readex Pro, in/out of scope), the brand spec [docs/design/WADDIFY_BRAND.md](../design/WADDIFY_BRAND.md) and the mark assets in `docs/design/waddify/`. Marked `docs/frontend/BRAND_IDENTITY.md` superseded. Priority P0 (tracker #54).
- **Commit SHA**: ``531873a4079d87113a2875ce8b4011baab6ce5d6``
- **Verification**: per worklog (`make check` PASS, docs infra-tests; all relative links resolve; SVGs parse; contrast claims checked).
- **Worklog**: [docs/worklog/REBRAND-DOCS.md](../worklog/REBRAND-DOCS.md)

## Job Model V2 Architecture Decision Record (JOB-MODEL-V2-ADR, ADR-0028)

- **Implementation Detail**: Authored [ADR-0028](../adr/0028-job-model-v2.md) defining Job Model V2. Standardized sub-status state transitions, status change history audit trails, recipient details (name, unmasked phone window), package metadata (size, weight, description), and structured addresses with street lines and landmark notes.
- **Commit SHA**: ``2832673939387c89a554df20531935c228093e8b``
- **Verification**: per worklog (`make docs-check` PASS, ADR index updated).
- **Worklog**: [docs/worklog/JOB-MODEL-V2-ADR.md](../worklog/JOB-MODEL-V2-ADR.md)

## Repository Tidy: Historical Documentation Archive & Single Docs Index (CLN-02)

- **Implementation Detail**: Archived 14 superseded historical documents into `docs/history/` to reduce clutter and documentation drift. Consolidated documentation navigation into a single authoritative index at `docs/README.md`. Updated all inbound markdown links across the repository and verified link integrity.
- **Commit SHA**: ``31f20aa164f2fbdb4041d3802e36cfcd80379ec3``
- **Verification**: per worklog (`make check` PASS, zero broken links across markdown files).
- **Worklog**: [docs/worklog/CLN-02.md](../worklog/CLN-02.md)

## Re-baseline of 109 Remediation Findings (RB-01)

- **Implementation Detail**: Re-baselined all 109 historical remediation findings from the security audit against the active codebase. Verified that fixes remained in place across microservice authentication, authorization boundaries, rate limiters, error sanitization, and database isolation. Documented the audit state in `docs/audit/REBASELINE-2026-10.md`.
- **Commit SHA**: ``540fc5748445aeece361bcc60345535e28200250``
- **Verification**: per worklog (`make check` PASS, all unit and contract tests green).
- **Worklog**: [docs/worklog/RB-01.md](../worklog/RB-01.md)

## Repository & Documentation Diet and Slim AI_CONTEXT Swap (CLN-01)

- **Implementation Detail**: Archived historical sections of `AI_CONTEXT.md` (architecture delivery records, done narratives, closed open items) into `docs/history/ai-context-archive-2026-09.md` with boundary markers. Swapped in a condensed `AI_CONTEXT.md` focused on current state, active architecture, standing rules, and open items. Created the initial unified `docs/README.md` index.
- **Commit SHA**: ``8dee2c05ae49fbae4faa70ff196871c80d716794``
- **Verification**: per worklog (`make check` PASS, mechanical diff extraction between markers, markdown link check).
- **Worklog**: [docs/worklog/CLN-01.md](../worklog/CLN-01.md)

## UI Visual Audit 2026-09 + DESIGN_SYSTEM Drift Refresh (Process/Documentation)

- **Implementation Detail**: This entry is process/documentation, not shippable behavior — no application code changed. (a) New audit `docs/frontend/UI_VISUAL_AUDIT_2026-09.md`: fresh visual-design-only pass (token compliance, reuse, consistency, identity gaps) over all 31 production screens + 36 shared widgets against `DESIGN_SYSTEM.md` + `theme.dart`, with the color palette explicitly frozen and `design/stitch-export/` explicitly excluded as non-identity. Records 9 fixed groups, 1 reverted-with-rationale (employee-history escrow decimals: `toFixed(2)` overflows the RouteTimeline metrics row at 360dp and the `Flexible` rescue truncates fitting labels — redesign deferred, not dropped), 9 documented suggestions/observations, and better-practice notes P1–P5. (b) `DESIGN_SYSTEM.md` refresh: dialog-radius truth (`md` standard), container/scrim/semantic token rows, `smMd` + `labelUppercase` rows, all 26 stale catalog param cells corrected, widget count 34→36 with 2 new rows, debt table `service_screen` purge (55→53). (c) `ThemedInlineSpinner` demo row in the live `component_library_screen.dart` catalog.
- **Commit SHA**: ``c315507797a35b633d3a2d9372f74e36078185f8``
- **Verification**: Docs-only change (+1 catalog demo row, no behavior). `make docs-check` and `make docs-counts` verified; component-library goldens byte-identical (demo row below the 800px fold).

---

## UX_PATTERNS.md Extended with Shared/Settings-Group Rules 15–21, Full 62-Finding Audit Closed (Process/Documentation)

- **Implementation Detail**: This entry is process/documentation, not shippable behavior — no application code changed. Extends `docs/frontend/UX_PATTERNS.md` with the seven norms established by remediating audit group S (Shared/Settings/Wallet) of `docs/frontend/UI_UX_AUDIT_2026-09.md` (all 16 of 16 findings addressed, 0 deferred): Rule 15 (first-paint hydration — never render provider defaults as fact; `isDashboardHydrated` flag; audit S1, S16), Rule 16 (section-level loading-vs-empty gates with inline section loaders; audit S11), Rule 17 (stored-error discrimination with status-aware copy — 429 lockout verbatim with no retry, one banner per retry; audit S4, S5), Rule 18 (billing-change confirmation ceremony with price/timing/feature-loss copy; audit S7), Rule 19 (last-good cache preservation plus one unified refresh routine; audit S6, S15), Rule 20 (interaction locks — sensitive-dialog dismiss/submit locks and mutating-control round-trip lock; audit S12, S13, S10), Rule 21 (inline field-error ownership with reset-after-add, delete-with-undo snackbar, actionable zero-states; audit S9, S8, S3). Replaces the trailing Scope section with a Completion section recording the table-verified full-audit tally — A 5 P1 / 5 P2, C 0 P1 / 3 P2 / 7 P3, E 3 P1 / 20 P2 / 3 P3, S 4 P1 / 10 P2 / 2 P3 = 62/62 fixed, 0 deferred (the audit §2 header prose claims "11 P1 / 39 P2" but its 62 table rows sum to 12 P1 / 38 P2 / 12 P3; rows authoritative) — and noting the 11 §5 open questions Q1–Q11 and §4 verified-OK items intentionally untouched. `AI_CONTEXT.md` and `docs/frontend/STATUS.md` updated in the same commit to mark the full audit complete. Written last from Steps 1–9 diffs with every citation re-verified against the active tree.
- **Commit SHA**: ``1cf9814174a2971a9c7519ea9444cd70045a1e1d``
- **Verification**: Docs-only change — no application code paths touched. All 16 of 16 Group S findings confirmed addressed (0 deferred); Q1–Q11 confirmed untouched (zero code references added); §4 items confirmed untouched. `make docs-check` and `make docs-counts` verified.

---

## UX_PATTERNS.md Extended with Owner/Employee-Group Rules 8–14 (Process/Documentation)

- **Implementation Detail**: This entry is process/documentation, not shippable behavior — no application code changed. Extends `docs/frontend/UX_PATTERNS.md` with seven interaction norms established by remediating audit group E (Employee/Owner) of `docs/frontend/UI_UX_AUDIT_2026-09.md` (all 26 of 26 findings addressed, 0 deferred): Rule 8 (high-stakes action confirmation & decision-specific feedback — irreversible/destructive actions require `ConfirmActionDialog.show(isDestructive: true)` with explicit consequences and distinct outcome feedback; audit E12, E13, E14, E26), Rule 9 (actionable filtered empty states with one-tap recovery — zero-result filters render `ThemedEmptyState` with `clearFiltersBtn` resetting query and status in one tap, prominent map refresh; audit E4, E5, E6, E7), Rule 10 (touch target standard — 44×44px minimum bound across chips, filter pills, and detail toggles via `BoxConstraints(minHeight: 44, minWidth: 44)`; audit E20, E21, E22), Rule 11 (form validation separation & progressive disclosure — field validation isolated inline under inputs via `autovalidateMode` rather than top retry banners, collapsible `ExpansionTile` for dense schedules; audit E10, E11, E15, E17), Rule 12 (stale-while-revalidate telemetry & non-blocking background signals — preserve cached data during sync with slim `LinearProgressIndicator` and transient dispatch toasts; audit E16, E19), Rule 13 (focal hierarchy elevation on multi-card control panels — primary entity elevated with brand accents/badges while destructive forms are demoted to collapsed warning disclosure, removing deceptive mock chips; audit E23, E24, E25), Rule 14 (card-geometry-matched skeleton loaders — animated layout skeletons matching target card structures rather than bare centered spinners; audit E1, E2, E3). Rule 6 updated with invariance confirmation from E18 (`cancel_job_dialog.dart:41` remains intentionally `barrierDismissible: false` to lock against draft loss). Written last from Batches 1–8 diffs with every citation re-verified against the active tree. `AI_CONTEXT.md` and `docs/frontend/STATUS.md` updated in the same commit.
- **Commit SHA**: ``422613fb93a5471102c91927eb6ca1ab7ddd9d83``
- **Verification**: Docs-only change — no application code paths touched. All 26 of 26 Group E audit findings confirmed addressed (0 deferred). Citations verified against current file contents. `make docs-check` and `make docs-counts` verified.

---

## UX_PATTERNS.md Extended with Customer-Group Rules 5–7 (Process/Documentation)

- **Implementation Detail**: This entry is process/documentation, not shippable behavior — no application code changed. Extends `docs/frontend/UX_PATTERNS.md` (created by the Auth-group task) with the three norms actually established by remediating audit group C (Customer) of `docs/frontend/UI_UX_AUDIT_2026-09.md`: Rule 5 (loading vs failure vs empty — three distinct states; a screen branching only on `isEmpty` is presumed incomplete), Rule 6 (dismiss-gesture consistency — input dialogs lock with `barrierDismissible: false`), Rule 7 (background progress indicator — unbounded waits get a lightweight animated signal). Written last, from the Step 1–5 diffs, with every `file:line` citation re-verified against the edited tree before committing. Per the task brief, C10 (one-off structural dedup) was deliberately left uncodified. `AI_CONTEXT.md` + `docs/frontend/STATUS.md` updated in the same commit to mark the Customer group remediated.
- **Commit SHA**: ``e188206a045fa76d12969a5e9ccaea07bc02a9d0``
- **Verification**: Docs-only change — no code paths touched. `git show --stat` on the cited commit confirms exactly 3 files; citation re-verification caught no drift (all numbers taken from post-edit grep this session).

---

## UX_PATTERNS.md Extracted from Audit Auth-Group Fixes (Process/Documentation)

- **Implementation Detail**: This entry is process/documentation, not shippable behavior — no application code changed. New reference doc `docs/frontend/UX_PATTERNS.md` codifies the four interaction norms actually established by remediating audit group A (Auth) of `docs/frontend/UI_UX_AUDIT_2026-09.md`: (1) error display — persistent `ThemedErrorBanner` with `onRetry`, snackbar as transient supplement only (reference: `forgot_password_screen.dart` + Step-1 screens); (2) OTP completion — full-length PIN entry verifies immediately via a call-site `onCompleted` contract guarded by the verify path's in-flight check (Step-2 root-cause call documented: widget-level default rejected, `OtpPinInput` cannot verify); (3) focal action — one `PrimaryButton` per screen state, secondaries outlined (Step-1/Step-3 before/after); (4) busy state — every manual refresh/retry shows busy and locks re-trigger (A10 fix, with the AppBar-spinner size exception recorded against open item X-01). The doc opens by pointing back to the source audit and states its incremental growth discipline explicitly: Confirmation Dialog, Empty State, Skeleton Screens, and later-group patterns get sections only when their fixes land. `docs/frontend/STATUS.md` Known Gaps audit bullet and `AI_CONTEXT.md` updated in the same commit to mark the Auth group remediated.
- **Commit SHA**: ``7974fe6abb04b116a27b8bef9f1cccd52a8a96ea``
- **Verification**: Docs-only change — no code paths touched. `git show --stat` on the cited commit confirms exactly 3 files (`UX_PATTERNS.md` created, `AI_CONTEXT.md` + `STATUS.md` pointers); all `file:line` citations in the new doc re-verified against the Step 1–3 tree before committing (three drifted line numbers from subsequent edits corrected pre-commit).

---

## Documentation Freshness Audit #3 — Full Repository Sweep (Post-Console-Expansion)

- **Implementation Detail**: Completed Audit #3 across all 69 markdown files in `saas-core` and 4 markdown files in `kyc-reviewer-console` following the full expansion and scope closure of the Reviewer & Operations Console (ADR-0022 Account Management and ADR-0023 Modules 1.1 Disputes & Reconciliation, Module A Subscriptions, and Module B Support Tickets):
  1. Updated `docs/APPLICATION_MAP.md`: Updated Section 1 Connection Diagram and Service Inventory with reviewer console connections across `auth-service` (KYC & Accounts), `user-service` (Disputes & Subscriptions), and `chat-service` (Support Tickets). Added `admin_subscription_handlers.go` and `admin_tickets.go` to internal handler architecture inventories. Resolved `<!-- TODO: verify manually -->` placeholder for `POST /users/employee/location` in `generator.go` and regenerated endpoint tables.
  2. Updated `docs/adr/README.md`: Transitioned ADR-0023 from `Proposed` to `Accepted (Final Console Scope Closed — 5 Active Tabs)` and ensured all ADR entries (0001 through 0023) are consistently indexed.
  3. Updated `docs/REPOSITORY_MAP.md`: Updated console scope from identity-only review to the full 5-module Operations Console (`kyc-reviewer-console`), superseding a separate `support-agent-console` repository.
  4. Standardized Branch Status Conventions: Clarified features currently implemented and active on `logic-exploitation` and console `main` versus deployed production state on `main` / `quickdelivery-vm`.
  5. Verified Zero-Commission Consistency: Confirmed all active architectural documents reflect ADR-0017 0.0% platform fee and subscription-only revenue model without stale 15% references.
  6. Updated `kyc-reviewer-console` documentation: Overhauled `kyc-reviewer-console/README.md`, `kyc-reviewer-console/AI_CONTEXT.md`, and `kyc-reviewer-console/docs/ARCHITECTURE.md` to comprehensively document the 5 active modules, downstream URLs (`USER_SERVICE_URL`, `CHAT_SERVICE_URL`), two-token proxy architecture, single permission level, and tab-by-tab execution and notification flows.
  7. Synchronized changelog counts across `docs/changelog/README.md` and `AI_CONTEXT.md` (Total: 400 entries — Security: 129, New Features: 72, Infra: 58, Bug Fixes: 86, Docs: 41, Localization: 4, Refactoring: 10).
- **Verification**: Verified via `make docs`, `make docs-counts`, `make docs-check`, `make ci`. ✅

## Documentation Freshness Audit #2 — Full Repository Sweep (Post-Cascade)

- **Implementation Detail**: Completed Audit #2 across all 66 markdown files repository-wide following major architectural milestones (sequential cascade dispatch model, accept-before-pricing flow, standalone KYC reviewer console ADR-0021, and per-action rate-limiting isolation):
  1. Updated `docs/APPLICATION_MAP.md` §1 connection diagram and service inventory with `kyc-reviewer-console` (`omarmaarouf18/kyc-reviewer-console`, port 8090, `kyc.logiclinkeg.tech`), updated `user-service` handlers (`AcceptJobOffer`, `DeclineJobOffer`, `HeartbeatLocation`), and corrected outbound calls to include `notification-service` (`POST /notifications/send` and `/notifications/broadcast/job-alert`).
  2. Overhauled `docs/APPLICATION_MAP.md` §3 Actor Flows (Job Lifecycle): replaced superseded forced auto-dispatch with the sequential accept/decline cascade dispatch model (`pending_dispatch`, 60-second offer countdown, accept/decline cascade, `unavailable` state on exhaustion, distance pricing computed from accepting courier coordinates, escrow locked upon acceptance). Corrected historical 15% platform fee claim to 0% fee per ADR-0017 zero-commission model.
  3. Corrected `docs/BUSINESS_LOGIC_AUDIT.md` §3 tracing of `LockedEscrowAmount` to reflect deferred escrow locking for cascade bookings in `AcceptJobOffer`, and updated stale handler file citations from `handlers.go` to modularized handler files (`jobs_handlers.go`, `services_handlers.go`, `wallet_handlers.go`).
  4. Corrected broken links: updated `docs/adr/0007-delivery-shipping-gps-reconciliation.md` link from `0002-escrow-wallet-system.md` to `0002-per-job-escrow-integrity.md`, and cleaned dead markdown links pointing to deleted `service_screen.dart` across `docs/changelog/new-features.md` and `docs/frontend/STITCH_VISUAL_AUDIT_V2.md`.
  5. Annotated `docs/changelog/bug-fixes.md` synchronous auto-dispatch entry with a prominent note clarifying that forced synchronous dispatch and HTTP 422 rejections were superseded by the sequential accept/decline cascade model.
  6. Updated component and widget counts: corrected reusable widget count from 32 to 33 in `DESIGN.md` and `docs/frontend/DESIGN_SYSTEM.md`, completed the 33-widget table catalog in `DESIGN_SYSTEM.md` (adding `AppShell`, `DashboardScreenTemplate`, `FormScreenTemplate`, `ListScreenTemplate`, `ThemedPanel`, `InfoAlertDialog`, `KycRejectionDialogHost`).
  7. Updated `docs/frontend/STATUS.md`: removed stale `service_screen` deferral note, updated ARB key count from 687 to 702 en=ar symmetric, and added entry for the Functional UI/UX Fixes pass (commit `697c489`).
  8. Updated `docs/adr/0021-kyc-kyb-kye-reviewer-console.md` and `docs/adr/README.md` to mark ADR-0021 as "Accepted and implemented", and updated `docs/REPOSITORY_MAP.md` to clarify the existence of `kyc-reviewer-console`.
  9. Appended Addendum 2 to `docs/adr/0016-tiered-rate-limits-for-ux-over-uniform-security-floor.md` documenting per-action write-rate-limiting isolation (20/min track/propose/respond, 10/min cancel/rate/deposit/ticket, 60/min owner/customer/ledger, 30/min accept/decline/ratings/reconciliation/payout/subscription, edge 300/min with loopback exemption).
  10. Synchronized changelog index counts in `docs/changelog/README.md` and `AI_CONTEXT.md` (Security: 129, New Features: 70, Infra: 58, Bug Fixes: 85, Docs: 40, Localization: 4, Refactoring: 10 — total 396).
  11. Implemented `make docs-counts` target and automated documentation drift test in `shared/infra/docgen` to close the recurring drift gap.
- **Verification**: Verified via `make docs`, `make docs-counts`, `make docs-check`, `make ci`. ✅

## Documentation-Accuracy Remediation & Reference Integrity Audit

- **Implementation Detail**: Completed a comprehensive documentation-accuracy verification and remediation pass:
  1. Removed stale `CreateServiceDialog` row from `docs/frontend/DESIGN_SYSTEM.md` component reference table.
  2. Annotated historical present-tense reference to `service_screen.dart` in `docs/changelog/new-features.md` with a non-destructive note pointing to `OwnerConfigurationScreen`.
  3. Updated `docs/APPLICATION_MAP.md` §1 notification-service description to cover durable MongoDB persistence (`notification_db`, `notifications`), compound indexes, 30-day TTL index, per-recipient read/dismiss tracking (`read_by`, `dismissed_by`), and 5 authenticated REST endpoints.
  4. Hardened `shared/infra/docgen/generator.go` (`ParseHandlers` test file exclusion, `Mark` prefix method inference, `authenticateHeader` JWT recognition) and regenerated `docs/APPLICATION_MAP.md` to correct `POST /notifications/{id}/read` (method POST, User JWT auth, zero `<!-- TODO -->` placeholders).
  5. Remediated stale screen/widget counts and references in `README.md` (Owner Role mapping to `OwnerConfigurationScreen`), `docs/frontend/ARCHITECTURE.md` (27 screens, 26 shared widgets), and `docs/frontend/STATUS.md` (28 total / 27 production screens).
  6. Added permanent standing rules in `AI_CONTEXT.md` (§Documentation System and §Standing Working Rule) establishing mandatory reference updates and handler-verified auth/method claims in the same commit.
- **Commit SHA**: ``9fa5d4d93979974fb0e1db3206ffd2f2b7dacb88``
- **Verification**: Verified via `make docs`, `make docs-check`, `make ci` (all 485 frontend tests, backend build/vet/test, govulncheck, gosec passing). ✅

## API Gateway Version Gating Collection Alignment in Docgen & Application Map

- **Implementation Detail**: Aligned the MongoDB collection target for the mobile version gating admin endpoints (`GET /api/v1/admin/version-config` and `PUT /api/v1/admin/version-config`) in `shared/infra/docgen/generator.go` and `docs/APPLICATION_MAP.md` from `version_config` to `platform_versions` to match `services/api-gateway/internal/version/version.go`, ADR-0018 §2.2, and `docs/DEPLOYMENT.md` §11.3. Updated `api-gateway`'s inventory description in Section 1 to document MongoDB `platform_versions` database persistence and minimum version gating responsibilities.
- **Commit SHA**: ``dbd3ee56aa73ea82b4aaa92d465b4e6aafc196ae``
- **Verification**: Verified via `make docs`, `make docs-check`, `gofmt -l .`, and `go test ./...` in `shared/infra/docgen`. ✅

## Full Repository Documentation Freshness Audit & Gap-Filling Pass

- **Implementation Detail**: Completed a comprehensive, repository-wide documentation freshness audit and gap-filling sweep across all architectural specifications, ADRs, application maps, deployment guides, audit logs, and changelog indices:
  1. Updated `shared/infra/docgen/generator.go` and regenerated `docs/APPLICATION_MAP.md` via `make docs`: added complete descriptions, exact caller permissions, and storage targets for 9 recently introduced or updated endpoints (`POST/DELETE /auth/device-token`, `POST /auth/email-change/request`, `POST /auth/email-change/confirm`, `POST /users/wallet/payout/request`, `GET /users/wallet/payout/requests`, `PATCH /users/services`, `GET /api/v1/admin/version-config`, `PUT /api/v1/admin/version-config`), eliminating all `<!-- TODO: verify manually -->` placeholders and default `Public` tags.
  2. Updated ADR statuses: transitioned `ADR-0007` (GPS trail settlement reconciliation) to `Accepted` reflecting complete implementation in `CompleteJob`, and transitioned `ADR-0013` (Support agent console separate app) to `Accepted (Scope Boundary Enforced)` reflecting owner confirmation and reviewer screen removal.
  3. Disambiguated duplicate Phase 15 entries in `docs/frontend/STATUS.md` into `Phase 15A` and `Phase 15B`, and clarified the subsequent re-reversion of reviewer screens per ADR-0013.
  4. Updated `docs/REPOSITORY_MAP.md`: refreshed header commit pin, documented strict CD pre-flight and health-gated rollback per ADR-0015, and replaced deprecated `DEPLOY_REPO_PAT` triage references with GitHub App credentials (`APP_ID` / `APP_PRIVATE_KEY`).
  5. Updated `docs/BUSINESS_LOGIC_AUDIT.md`: transitioned Finding 1 (COD race condition) and Finding 2 (AgreedPrice escrow refund) to `Resolved (Remediated & Verified in Code)` with citations to `mongodb.CancelJob` CAS status guard and `CancelJob` handler math.
  6. Updated `docs/FRONTEND_CONSISTENCY_AUDIT.md`: transitioned status to `COMPLETED & 100% IMPLEMENTED (All 5 Remediation Batches Landed & Verified)` citing all 5 batch commit SHAs and test pass metrics.
  7. Refreshed category entry counts across `docs/changelog/README.md` and `AI_CONTEXT.md` to reflect actual index counts (104 security fixes, 56 new features, 49 infrastructure, 55 bug fixes, 33 documentation, 4 localization, 2 refactoring).
- **Commit SHA**: ``855bcf9e8049bc14b236a6ecef60444d76914787``
- **Verification**: Verified via `make docs-check`, `go test ./...` in shared/infra, and full git commit SHA reachability check (`FAILED_SHA=0`). ✅

## Full Repository Documentation Freshness Re-Audit & Remediation

- **Implementation Detail**: Executed a comprehensive documentation freshness audit across all 55 markdown documents in the repository following significant backend, infrastructure, and architectural landings (handlers modularization, Redis Sentinel HA support, graceful shutdown across all 5 services, CD health rollback hardening, KYC document encryption at rest, rate limiter decoupling, and zero-commission model). Remediated all identified discrepancies:
  1. Updated `docs/APPLICATION_MAP.md` and `docs/REPOSITORY_MAP.md` headers with current Git commit pins.
  2. Updated `docs/DEPLOYMENT.md` §5.2 to document Redis Sentinel environment variables (`REDIS_SENTINEL_ADDRS`, `REDIS_SENTINEL_MASTER_NAME`, `REDIS_SENTINEL_PASSWORD`) and updated §7.4 to document automated health-gated CD rollback (`set -euo pipefail`, compose rollback, container recreation, `verify_service_health`).
  3. Standardized `docs/adr/0018-client-app-semantic-versioning-and-enforcement-gate.md` status line and added ADR-0018 to `docs/adr/README.md` index.
  4. Updated user-service handler citations across `docs/frontend/STATUS.md`, `docs/FRONTEND_INTEGRATION_SCOPE.md`, `docs/BUSINESS_LOGIC_AUDIT.md`, `docs/audit/shared-module-review.md`, `DESIGN.md`, and `IMPLEMENTATION.md` to reference post-refactoring domain-scoped handler files (`jobs_handlers.go`, `wallet_handlers.go`, `services_handlers.go`, `subscription_handlers.go`, `ratings_handlers.go`).
  5. Corrected Phase 2 status in `docs/frontend/UI_UX_ENTERPRISE_ROADMAP.md` executive summary table to `[100% COMPLETE & VERIFIED]`.
  6. Updated database reference in `docs/local/APP_MAP.md` architecture diagram from legacy `saas_platform` to isolated `user_db`.
  7. Corrected documentation link in `frontend/CONNECTING_TO_BACKEND.md` pointing to `docs/DEPLOYMENT.md`.
- **Commit SHA**: ``01096e2ebb43ef8e9f5540fa5ff5a2951433f6d5``
- **Verification**: Verified via `make docs-check` (all commit SHAs valid, all markdown links consistent), `git cat-file -e`, and full test suite passes across all microservices and frontend. ✅

## Visual Hierarchy & Card Presentation Overhaul (Phase 4)

- **Implementation Detail**: Extended `ThemedCard` with explicit `elevation` parameter support. Standardized static/resting cards to `AppElevation.shadowLevel1List` (control panel, empty containers, job details, worker info, audit logs) and interactive/tappable cards to `AppElevation.shadowLevel2List` (marketplace service booking cards, price counter-offer card, worker registration form, worker status form, employee active job cards) across 5 target screens (`customer_marketplace_screen.dart`, `job_status_screen.dart`, `wallet_screen.dart`, `employee_screen.dart`, `employee_jobs_screen.dart`). Re-ran `scratch/audit_hierarchy.py` confirming **0** remaining findings. Updated `docs/frontend/DESIGN_SYSTEM.md`, `docs/frontend/UI_UX_ENTERPRISE_ROADMAP.md` (Phase 4 evidence), `docs/frontend/STATUS.md` (Phase 23 entry), and `AI_CONTEXT.md`.
- **Commit SHA**: ``efdba37a6399564ee18a8ba336587c5e25fcaf31``
- **Verification**: Verified via `scratch/audit_hierarchy.py` (0 remaining findings), `flutter analyze` (0 issues), and `flutter test` (177/177 pass 100%). ✅

## Empty, Error & Success State Polish (Phase 3)

- **Implementation Detail**: Standardized `ThemedEmptyState` (sized icon `AppIconSize.xl`, `AppTypography.titleMd`, and contextual primary action buttons across all empty screens), `ThemedErrorBanner` (active `onRetry` callbacks wired to re-trigger failed provider calls across all error states), and introduced `ThemedSuccessBanner` / `ThemedSnackBar` helpers (floating toast notifications with `AppColors.success`/`AppColors.error`, icons, and `AppMotion.snackBarDisplay` 2s duration across 13 screens). Re-ran `scratch/audit_states.py` confirming **0** unhandled state findings. Updated `docs/frontend/DESIGN_SYSTEM.md`, `docs/frontend/UI_UX_ENTERPRISE_ROADMAP.md` (Phase 3 evidence), `docs/frontend/STATUS.md` (Phase 22 entry), and `AI_CONTEXT.md`.
- **Commit SHA**: ``f31ad8251eee557ff9b0a025da9ba1a07d7c7bd0``
- **Verification**: Verified via `scratch/audit_states.py` (0 unhandled state findings), `flutter analyze` (0 issues), and `flutter test` (177/177 pass 100% including 4 new widget state test cases). ✅

## Motion, Transitions & Micro-Interactions (Phase 2)

- **Implementation Detail**: Replaced all hardcoded `Duration` and raw `Curves` instances across screen & widget files with canonical `AppMotion` tokens (`durationFast`, `durationMedium`, `durationMediumSlow`, `durationSlow`, `snackBarDisplay`, `curveEntrance`, `curveBounce`). Extended `frontend/lib/core/theme.dart` with `AppMotion.durationMediumSlow` (400ms), `AppMotion.snackBarDisplay` (2s), and `AppMotion.debounceGuard` (600ms). Added interactive `AnimatedScale` (0.96) micro-interaction tap feedback to `PrimaryButton` and `SecondaryButton` while preserving the 600ms tap-debounce logic. Re-ran `scratch/audit_motion.py` confirming **0** remaining motion findings. Updated `docs/frontend/DESIGN_SYSTEM.md`, `docs/frontend/UI_UX_ENTERPRISE_ROADMAP.md` (Phase 2 evidence), `docs/frontend/STATUS.md` (Phase 21 entry), and `AI_CONTEXT.md`.
- **Commit SHA**: ``d8b0b2fe6db33ddd27944dc96701dfe74d333d18``
- **Verification**: Verified via `scratch/audit_motion.py` (0 motion findings), `flutter analyze` (0 issues), and `flutter test` (173/173 pass 100% including 2 new scale tap feedback widget test cases). ✅

## Design Token System Migration & Debt Cleanup (Phase 1)

- **Implementation Detail**: Replaced all 55 catalogued instances of hardcoded values across 16 files with canonical `AppColors`, `AppSpacing`, `AppRadius`, and `AppTypography` design tokens. Extended `frontend/lib/core/theme.dart` with clean intermediate tokens (`AppSpacing.xxs/baseSm/xxl/xxxl`, `AppRadius.xxs/smMd/lgXl`). Re-ran `scratch/audit_debt.py` confirming **0** remaining debt findings. Updated `docs/frontend/DESIGN_SYSTEM.md` (§2 tokens table, §5 debt backlog), `docs/frontend/UI_UX_ENTERPRISE_ROADMAP.md` (Phase 1 completion evidence), `docs/frontend/STATUS.md` (Phase 20 tracker entry), and `AI_CONTEXT.md`.
- **Commit SHA**: ``a855699b603e3b998d2dbd2a40d219193d4aa01f``
- **Verification**: Verified via `scratch/audit_debt.py` (0 findings), `flutter analyze` (0 issues), `flutter test` (171/171 pass 100%), and RTL `ar_EG` layout validation. ✅

## Enterprise Design System & Brand Identity Specification (Phase 19)

- **Implementation Detail**: Extended `frontend/lib/core/theme.dart` with enterprise design tokens (`AppElevation`, `AppMotion`, `AppIconSize`, and expanded `AppRadius`). Authored `docs/frontend/BRAND_IDENTITY.md` establishing color rationale, logo rules, Egyptian colloquial Arabic voice guidance, and Uber/Talabat UI benchmarks. Authored `docs/frontend/DESIGN_SYSTEM.md` detailing token references, complete 18-widget component catalog, composition patterns, 55-instance design debt backlog, and RTL layout rules. Authored `docs/frontend/UI_UX_ENTERPRISE_ROADMAP.md` establishing a 6-phase follow-up roadmap (Phases 1–6). Indexed all documents in `README.md` and `docs/frontend/STATUS.md` (Phase 19).
- **Commit SHA**: ``94f0425b08bd5a853f15b65475d472bcf4046556``
- **Verification**: Verified via `flutter analyze` (0 issues), `flutter test` (171/171 pass 100%), and `go test ./shared/infra/docgen/...` (pass). ✅

## Phase 18 (ADR-0017) Frontend Status Tracker Accuracy Alignment

- **Implementation Detail**: Updated `docs/frontend/STATUS.md` Phase 18 and `AI_CONTEXT.md` to align tracking status with completed ADR-0017 backend implementation. Marked sub-items (a) Fee-Splitting Removal (`aaaacc531ffe24a9aa6da3c99231844ef4fa8803`), (b) COD Pure Log Entry (`aaaacc531ffe24a9aa6da3c99231844ef4fa8803`, `431d42a8c0c426fe66037257d42878a84f74c73f`), (c) Owner Payout Request Capability (backend API endpoints `POST /users/wallet/payout/request` & `GET /users/wallet/payout/requests`, `aaaacc531ffe24a9aa6da3c99231844ef4fa8803`), and (d) Production Data Correction (`d97ef3a3ef5051be2b4adb85cc67004b35237ee4`, `255b6ec60e86fb0e287e334d0fa46749de9f2830`) as `[VERIFIED]`. Explicitly noted sub-item (c) covers backend API endpoints only (frontend UI pending under sub-item e), and retained sub-item (e) Frontend 0% Fee & Payout UI as `[PLANNED, NOT STARTED]`.
- **Commit SHA**: ``1597f118c1b448bbc5e814228eefd6d4668e5fd7``
- **Verification**: Verified via `git diff --stat` confirming 0 code changes, and passed `go test ./shared/infra/changelog_validation_test.go`. ✅

## ADR-0017 Zero-Commission Subscription-Only Revenue Model Architecture

- **Implementation Detail**: Authored `docs/adr/0017-zero-commission-subscription-only-revenue-model.md` defining the business-model pivot to a 0% platform transaction commission revenue model (monthly SaaS subscription fee as sole platform revenue source). Established 0% commission across all payment channels, pure log-entry COD collection without wallet balance mutation, centralized electronic payment credits with tenant owner withdrawal/payout request capability, and remediation removing legacy fee deduction paths. Indexed in `docs/adr/README.md`, appended root cause notes in `docs/BUSINESS_LOGIC_AUDIT.md`, registered Phase 18 tracking entry in `docs/frontend/STATUS.md`, and updated `AI_CONTEXT.md`.
- **Commit SHA**: ``a2835440a8b3795fbb3c8551c09a621bf7e78f58``
- **Verification**: Verified via `make docs-check` and git history verification. ✅

## Business Logic Audit Report (Finding 1 & Finding 2)

- **Implementation Detail**: Produced formal business logic audit report `docs/BUSINESS_LOGIC_AUDIT.md` documenting confirmed findings in `services/user-service` job lifecycle and escrow financial logic. Detailed Critical Finding 1 (COD job cancel/complete race condition in `store.CancelJob`) and Medium Finding 2 (`AgreedPrice` omitted in `CancelJob` refund calculation, trapping owner funds in escrow). Documented 4 verified-sound security controls (atomic escrow release double-complete protection, backend KYC enforcement, tenant scope isolation, and employee IDOR protection) and explicit scope limits. Updated `README.md` documentation index.
- **Commit SHA**: ``7ed7579e91d299571706b54c067604462180ea31``
- **Verification**: Verified via `make docs-check` and git history verification. ✅

## Monorepo Shared Dependency Constraint Documentation (Finding #9)

- **Implementation Detail**: Documented Finding #9 as a deliberate, accepted monorepo dependency constraint in `docs/REPOSITORY_MAP.md` §5 and `AI_CONTEXT.md`. Clarified that `shared/infra` is resolved strictly via relative paths (`replace github.com/project/shared/infra => ../../shared/infra` in `services/*/go.mod`). Explicitly documented extraction guidance (if a service is ever copied into an external application, `shared/infra` must be copied alongside it) and the associated maintenance risk (future bug fixes or security hardening in `saas-core`'s `shared/infra` will not automatically propagate to copied instances, requiring manual operator re-syncing). Identified the long-term resolution trigger (publishing `shared/infra` as a standalone versioned module should 3+ independent applications depend on copied instances).
- **Commit SHA**: ``a35ca8670818a6d1c44b5bfd21ed211bd3f38c83``
- **Verification**: Verified via `git diff --stat` (0 code or go.mod files touched, documentation files only) and `make docs-check`. ✅

## ADR-0014 Unified Account Settings & Role Home Redesign Planning

- **Implementation Detail**: Created ADR-0014 (`docs/adr/0014-unified-account-settings-and-role-home-redesign.md`) documenting the planned frontend UX restructuring initiative. Registered 4 core decisions: (1) Unified Settings screen (Account Action Center) consolidating theme, language, support, and centralized logout, (2) Deferred Owner Configuration and My Account placeholders, (3) Customer home redesign with 4 category tiles (categories TBD) and search bar, (4) Interactive `flutter_map` location picker replacing manual lat/long text inputs, and (5) Employee backend capability audit as a prerequisite to screen redesign. Updated `docs/adr/README.md`, `docs/frontend/STATUS.md` (Phase 15 `[PLANNED, NOT STARTED]`), `docs/frontend/ARCHITECTURE.md`, and `AI_CONTEXT.md`.
- **Commit SHA**: ``c3e9a005c09fd089cc3ba97588eadb7cd6378b1a``
- **Verification**: Verified via documentation checks. ✅

## Complaint Routing Stage 7: Documentation

- **Implementation Detail**: Documented complaint routing design and atomic assignment decisions in DESIGN.md and AI_CONTEXT.md.
- **Commit SHA**: ``46849ac88483819acc6069944c5b69a6cbaa213b``
- **Verification**: Verified via review. ✅

## Application Map

- **Implementation Detail**: Created a comprehensive reference document (docs/APPLICATION_MAP.md) detailing ports, databases, actor lifecycles, and connection flows.
- **Commit SHA**: ``ed34020c6be346ba39bd0c1fafdd09e95e9b87b2``
- **Verification**: Verified via document generation. ✅

## Document Client-Submitted Coordinates Pricing Risk

- **Implementation Detail**: Documented the risk associated with client-submitted coordinates for distance-based pricing and escrow calculations in AI_CONTEXT.md.
- **Commit SHA**: ``c7189a85c31edfafd5fd6b8fdf993584f7e01197``
- **Verification**: Verified via review of AI_CONTEXT.md. ✅

## Documentation Audit Correction

- **Implementation Detail**: Fixed six mismatches between documentation and implementation (corrected `/auth/documents/view` path and added missing `/auth/kye/upload` in `APPLICATION_MAP.md`, updated location update throttle constant in map, added target architecture disclaimer and corrected `flutter_client_sse` version in `DESIGN.md`, and consolidated `GEMINI.md` to point to `CLAUDE.md` to prevent drift).
- **Commit SHA**: ``39099f89c4d6f1673d46690976cce1559eaec622``
- **Verification**: Verified via visual review and shared/infra validation test suite. ✅

## Self-Enforcing Auto-Documentation System

- **Implementation Detail**: Built a Go-based AST parser and code generator to automatically maintain the HTTP endpoint table in `APPLICATION_MAP.md` based on `RegisterRoutes` handlers. Added automated structural checks verifying that all Dart frontend files are listed in `STATUS.md` and dependency version quotes in `DESIGN.md` match `pubspec.yaml`. Configured Makefile targets (`make docs` and `make docs-check`) and wired them into the shared unit test suite.
- **Commit SHA**: ``5d6411b500d0e5f094d6b956f75dbcb74c821643``
- **Verification**: Verified via test suite (`TestDocgenFreshness`, `TestDocgenDriftCatching`, `TestDartFilesMentionedInStatus`, and `TestPubspecDependenciesInDesignDoc`). ✅

## DESIGN.md Link Alignment

- **Implementation Detail**: Fixed stale/drifted code line-number references in DESIGN.md for Go source handlers and helper functions to prevent documentation drift and align with actual locations.
- **Commit SHA**: ``ab02e2e8d127edd4ce58bcc888ee032d763315c0``
- **Verification**: Verified via visual review and checked that docgen/structural checks pass cleanly. ✅

## Audit Report Refresh (2026-07-19)

- **Implementation Detail**: Refreshed the codebase audit documentation in `docs/audit/shared-module-review.md` and `AUDIT_REPORT.md` to reflect gosec fixes (unchecked errors, server timeouts, local storage directory traversal checks), pre-push hooks, flaky test mitigations, and new features like username validation and point-in-time chat snapshots. Verified all known open items and open risks against HEAD.
- **Commit SHA**: ``3dae5df21adc6bd1ea9e2644990248c17d1aea5b``
- **Verification**: Verified that docgen tests and changelog SHA validation tests pass cleanly. ✅

## Pre-Push Hook Activation & Auto-Commit Policy Hardening

- **Implementation Detail**: Corrected invalid commit SHA in `bug-fixes.md` for Resend configuration validation to reference the actual commit (`7cd13c04e407ae527d8a641193d0cb37fc2db777`). Added `commit` and `push` Makefile targets with `ensure-hooks` as an explicit prerequisite. Updated `CLAUDE.md` auto-commit policy requiring `git config core.hooksPath .githooks` as an unconditional, idempotent first command before any `git add` to prevent unhooked commits on fresh clones.
- **Commit SHA**: ``51cf0a36ccadb1cb00903009c9bba8a6ae90304b``
## Endpoint Mapping Regeneration & Role Description Alignment

- **Implementation Detail**: Regenerated `docs/APPLICATION_MAP.md` via `make docs` to update the Git commit short SHA note (`78c35ac`) and updated `KnownEndpoints` in `shared/infra/docgen/generator.go` to accurately describe enforced caller roles across all `user-service` endpoints following the Gap 1 remediation (`resolveTokenWithRole`).
- **Commit SHA**: ``78c35ac5d9a766a05502f28d233eb45584d11884``
- **Verification**: Verified via `make docs-check` passing all freshness and drift-catching tests cleanly. ✅

## ADR-0005 Realtime Hub Horizontal Scaling Design

- **Implementation Detail**: Produced ADR-0005 (`docs/adr/0005-realtime-hub-horizontal-scaling.md`) defining the Redis Pub/Sub horizontal scaling design for `notification-service` and `chat-service`. Updated `AI_CONTEXT.md` architecture section.
- **Commit SHA**: ``09263f46220a89da4b93e4805283944c3f0d954a``
- **Verification**: Verified via `make docs-check` and `go test ./shared/infra/... -run TestChangelogCommitSHAs`. ✅

## ADR-0006 Negotiable Transport Pricing Model Design

- **Implementation Detail**: Produced ADR-0006 (`docs/adr/0006-negotiable-transport-pricing.md`) defining the negotiable pricing architecture, single-shot proposal rules, 5-minute timeout stages, owner vehicle/amenity governance, pre-selected employee assignment, and deferred escrow locking for the Transport/Rides category. Added index entry in `docs/adr/README.md`.
- **Commit SHA**: ``47edf8498d1d294dc00a04845f50fb17ae423fe1``
- **Verification**: Verified via `make docs-check` and `go test ./shared/infra/... -run TestChangelogCommitSHAs`. ✅

## ADR-0007 Delivery & Shipping GPS Trail Settlement Reconciliation Design

- **Implementation Detail**: Produced ADR-0007 (`docs/adr/0007-delivery-shipping-gps-reconciliation.md`) defining the two-phase GPS trail reconciliation architecture for Delivery and Shipping categories. Phase 0 hardens `UpdateJobLocation` to evaluate cumulative speed from job start alongside per-step speed checks (closing the slow-drip coordinate drift accumulation gap while inheriting single-instance in-memory throttle state). Phase 1 defines `CompleteJob` settlement reconciliation using cumulative Haversine waypoint distance with a guaranteed payout floor ($\max(LockedEscrowAmount, ActualAmount)$) and manual review flagging via `models.JobStatusEscrowReconciliationRequired`. Added index entry in `docs/adr/README.md`.
- **Commit SHA**: ``e0c3ab014b45c2eafffd70b33b2bffd7fb2fc270``
- **Verification**: Verified via `make docs-check` and `go test ./shared/infra/... -run TestChangelogCommitSHAs`. ✅

## ADR-0008 Live Employee Map Tracking Architecture & Provider Selection

- **Implementation Detail**: Produced ADR-0008 (`docs/adr/0008-live-employee-map-tracking.md`) defining the live employee map tracking architecture. Selected `flutter_map` with OpenStreetMap / Carto raster tiles to guarantee zero financial cost and avoid GCP billing account requirements. Reused `chat-service` WebSocket channels (`job:<job_id>` and `fleet:<owner_id>`) for real-time location streaming leveraging pre-existing `location_update` payload fields in `chat/hub.go`, paired with HTTP GET initial state hydration. Defined tenant-isolated authorization boundaries (owner fleet view vs single-job customer view) and established explicit non-goals (geocoding, routing/OSRM, place search). Added index entry in `docs/adr/README.md`.
- **Commit SHA**: ``c14e7e8e82b69715ffae7b5fca4d941d3410ae43``
- **Verification**: Verified via `make docs-check` and `go test ./shared/infra/... -run TestChangelogCommitSHAs`. ✅

## Flutter Client Backend Connectivity Developer Setup Guide (CONNECTING_TO_BACKEND.md)

- **Implementation Detail**: Created `frontend/CONNECTING_TO_BACKEND.md` detailing per-platform networking setups for Android Emulators (`10.0.2.2`), physical Android devices (`adb reverse tcp:8080 tcp:8080`), iOS Simulators (`localhost`), and physical iOS devices (`192.168.x.x`). Documented backend health checks (`/health`), `API_BASE_URL` resolution via `--dart-define`, dev-mode HTTPS certificate overrides (`DevHttpOverrides` and `bypassBadCertificate`), clean rebuild steps using exact Application ID / Bundle ID (`com.saascore.frontend`), real-time log streaming commands, and a troubleshooting matrix. Added cross-references in `README.md` and `frontend/README.md`.
- **Commit SHA**: ``c054907795e113e7d47edbd4776e6a52536032f1``
- **Verification**: Verified via `make docs-check` (all docgen freshness and structural drift tests passing). ✅

## AI_CONTEXT.md Orphaned Commit SHA Prose Formatting Mitigation

- **Implementation Detail**: Updated narrative text in `docs/changelog/bug-fixes.md` explaining the `AI_CONTEXT.md` orphaned commit SHA correction. Truncated the full 40-character hex string to short ref `05b5ca7...` to prevent global CI markdown SHA validation regex (`grep -oE '[0-9a-f]{40}'`) from matching historical reflog narratives as live commit citations.
- **Commit SHA**: ``3a032f138f47d0a9b140f12518e9ee59fe4ce266``
- **Verification**: Verified via whole-repository markdown SHA scan script (0 BLOCKED lines) and `make docs-check`. ✅

## Restored Full-Coverage Markdown Commit SHA Validation & Non-Citation Truncation Rule

- **Implementation Detail**: Superseded the citation-marker narrowing and two-tier warning pass by restoring strict repo-wide 40-character hex SHA scanning (blocking with exit 1 on any unresolvable 40-char SHA) in `.githooks/pre-push` and `.github/workflows/ci.yml`. This addresses the coverage gap where non-standard citation phrasing could bypass blocking checks. In addition, added rule #7 to `CLAUDE.md` requiring non-authoritative historical or orphaned commit references in prose to be written in truncated form (`05b5ca7...`).
- **Commit SHA**: ``c14bac58208173e914b376cf0bb8c89b4f90f433``
- **Verification**: Verified via repo-wide markdown SHA check (0 BLOCKED lines), fabricated hash regression test (BLOCKED, exit 1), and `make docs-check`. ✅

## End-to-End CI/CD Pipeline & Git Hooks Technical Reference (CI_CD_AND_HOOKS.md)

- **Implementation Detail**: Authored `docs/CI_CD_AND_HOOKS.md` detailing the mechanics, execution order, and verification rules of the local pre-push hook (`.githooks/pre-push`), GitHub Actions CI (`.github/workflows/ci.yml`), build-and-publish workflow (`.github/workflows/build-and-publish.yml`), two-repo deployment architecture (`omarmaarouf18/saas-core-deploy`), and known limitations (such as pre-push hook bypass on unconfigured fresh clones and GHCR package authentication). Updated `README.md` documentation index.
- **Commit SHA**: ``4b78b2c51ce7350952c8c6a684cb83821a64fb2b``
- **Verification**: Verified via `make docs-check` and `.githooks/pre-push` gate (100% pass). ✅

## Azure VM Production Deployment & Reverse Proxy Setup (DEPLOYMENT.md)

- **Implementation Detail**: Updated `docs/DEPLOYMENT.md` to reflect real production deployment on Azure VM with a custom domain using the two-repo pipeline model. Added Microsoft Azure cloud-specific provisioning section (`Standard_B2s_v2` SKU sizing, NSG inbound rules for SSH/HTTP/HTTPS/API Gateway, Azure Policy region assignment discovery), containerized Caddy Docker Compose sibling option (`docker-compose.caddy.yml`, `network_mode: host`), Custom Domain & DNS configuration notes (Vercel DNS panel distinction vs platform domain assignment, 1-2h propagation verification with `nslookup`/dnschecker.org), and a dedicated Troubleshooting section (stale container name conflicts, missing `--env-file .env`, `curl` (35) connection resets during `air` cold compilation).
- **Commit SHA**: ``43b2d35929350b5ca17fc897c73c363921a92480``
- **Verification**: Verified via `make docs-check` passing all freshness and drift-catching tests cleanly. ✅

## Four-Repository Ecosystem Onboarding Map & Production Troubleshooting Hardening

- **Implementation Detail**: Authored `docs/REPOSITORY_MAP.md` providing a comprehensive onboarding map of the 4-repo architecture (`omarmaarouf18/saas-core`, `omarmaarouf18/saas-core-deploy`, `omarmaarouf18/quick-delivery-mobile`, `omarmaarouf18/logiclinc`) and production VM target (`quickdelivery-vm`). Includes a Mermaid pipeline trigger flowchart, PAT secret scope security matrix (`DEPLOY_REPO_PAT`, `MOBILE_REPO_PAT`, `LOGICLINC_REPO_PAT`), explicit branch deployment rules (`main` vs `logic-exploitation`), and an operator triage runbook. Updated `docs/DEPLOYMENT.md` §10 troubleshooting (correcting §10.3 to reflect static Go binary runtime, adding §10.4 MongoDB `storedKey mismatch` password change resolution, and §10.5 orphaned `saas-caddy` realign procedure). Updated `README.md` documentation index.
- **Commit SHA**: ``fd751f5dc833511329360d6411265450781807b4``
- **Verification**: Verified via `make ci` gate and `make docs-check`. ✅

## Deferred Business Owner Configuration Backlog Scope

- **Implementation Detail**: Added documented, deferred Business Owner Configuration backlog entry in `AI_CONTEXT.md` under `### 3. Not Started Yet`, detailing future scope for custom negotiable base pricing per owner, business operating hours, service coverage geographic radius boundaries, and explicitly noting their absence in `services/user-service/internal/models/models.go` (`Service` and `Job` structs).
- **Commit SHA**: ``f25b8ef8d73920f5e18c36cdf4c4d53ef89ed016``
- **Verification**: Verified via `make docs-check` and `.githooks/pre-push` gate passing all freshness and commit SHA checks cleanly. ✅

## Comprehensive Repository Documentation Freshness Sweep

- **Implementation Detail**: Resolved all documentation drift identified in the whole-repository audit. Updated `AI_CONTEXT.md`, `docs/FRONTEND_INTEGRATION_SCOPE.md`, `docs/frontend/ARCHITECTURE.md`, and `docs/frontend/DESIGN_SYSTEM.md` to annotate removed administrative reviewer components (`KybKyeReviewScreen`, `DocumentViewerDialog`, reviewer provider methods) with `[ADR-0013 REMOVED]`/`[EXCLUDED PER ADR-0013]` notes. Realigned stale file path links in `FRONTEND_INTEGRATION_SCOPE.md` to point to valid screen files (`customer_jobs_screen.dart`, `forgot_password_screen.dart`, `api_client.dart`, `my_account_screen.dart`, `employee_screen.dart`, `create_ticket_dialog.dart`). Updated `docs/APPLICATION_MAP.md` header commit SHA. Annotated cross-repo deployment SHA `c0b3f6a` with `(saas-core-deploy)` across `AI_CONTEXT.md`, `docs/CI_CD_AND_HOOKS.md`, and `docs/RUNBOOK.md`.
- **Commit SHA**: ``4e82d984df1561f9facf51278660ff577bca6b37``
- **Verification**: Verified via `make docs`, `make docs-check`, `go test ./shared/infra/docgen/...`, and repo-wide markdown freshness audit script (0 remaining drift issues). ✅


## AI_CONTEXT.md Doc-Drift Correction: TestComplaintRoutingConcurrency Retry Loop Was Never Removed

- **Implementation Detail**: The prior session's entry claimed the 3-attempt retry loop (`for attempt := 0; attempt < 3; attempt++` + `time.Sleep(10 * time.Millisecond)`) in `TestComplaintRoutingConcurrency` (`services/chat-service/internal/handlers/chat_test.go`) had been removed. Direct verification against the branch found the loop **still present** at lines 390–398. Of the originally claimed changes, only two actually landed: the `SetMaxPoolSize(100)` revert (confirmed absent from `store/mongodb.go`) and the atomic-CAS audit comment on `CreateTicketAndAssign` (confirmed at `store/mongodb.go:272`). The entry has been rewritten to state what is actually true, with the retry-loop removal flagged as a follow-up decision instead of silently performed in a documentation pass.
- **Commit SHA**: ``94fe6e43987396fb609c62185bb254db953a2a3f``
- **Verification**: Literal greps on the current working tree: retry loop present (`chat_test.go:390: for attempt := 0; attempt < 3; attempt++`; sleep at line ~396); `grep SetMaxPoolSize store/mongodb.go` → no matches; CAS comment present (`store/mongodb.go:272`). ✅

## Documentation Freshness Audit — Full Repo Sweep (60 files)

**Date**: 2026-08-22
**Category**: Documentation
**Related Commit SHA**: ``0c232c8131095066db6968c42bb164cd81f67922``

- **Scope**: every markdown file in the repo (60 found via find), audited in an isolated detached worktree at origin/logic-exploitation (`94fb813`), then text-only corrections applied to `logic-exploitation`.
- **Evidence base**: 492 unique 40-hex SHA citations across all docs — **492/492 resolve**, zero orphans (post-rebase citation drift fully healed). `make docs-check` full gate PASS. Counts re-derived from filesystem: 29 screen files (28 production + debug component_library), 32 shared widgets, 11 providers, 12 golden baselines / 7 golden tests; suite 361/361.
- **Corrections applied (batch 1)**: changelog README index + AI_CONTEXT intro entry-count syncs (security 104→125, features 56→65, infra 49→54, bug-fixes 55→69, docs 34→35, refactoring 2→8); DESIGN_SYSTEM.md + root DESIGN.md widget count 27→32 with source-of-truth note; STATUS.md Phase-29 header flipped to COMPLETE (all sub-phases closed) and coverage Known-Gap annotated as superseded by A3-P3 (75.2%, 361 tests); audit/shared-module-review WS-token flag closed RESOLVED-BY-VERIFICATION (no URL/RawQuery logging in chat.go) while the hardcoded 7×24h refresh-window flag confirmed still open at 3 sites.
- **Verified-clean highlights**: UI_UX_ENTERPRISE_ROADMAP §Corrections internally consistent (disputed phases relabeled; undisputed rows stand on their own script evidence); GEMINI.md/IMPLEMENTATION.md correctly positioned as pointer/historical docs; ARCHITECTURE.md "28 active screens" defensible (excludes debug screen).
- **Cross-cutting pattern**: hand-typed entry counts and library sizes drift on every pass. Recommendation recorded: generate counts via script into a single source snippet.
- **Process incident (disclosed)**: batch-1 commit initially landed on parallel-session branch `q5-24-fixes` (primary checkout had been re-branched mid-flight). Recovered: cherry-picked onto `logic-exploitation` as ``0c232c8…`` and reset `q5-24-fixes` to its exact prior tip `fa904ab`. No history rewritten; nothing lost.

## Full Documentation Audit — Citation Correction, Index Completion & Map Note Refresh

- **Implementation Detail**: Repo-wide documentation audit (make docs-check + manual cross-checks beyond the automated gate's scope). Three defects found and fixed:
  - **Rule-8 citation mismatch** (`docs/changelog/new-features.md`): the "Stitch Unified UI Implementation — Batch E" entry cited `e83e1fbc4ebd3b7565ec792ce5d7a3c7ae081838`, which `git show --stat` proves is the **Batch D** commit ("Batch D owner portal and fleet management screens"). Re-pointed to `53ccd0678e0289e7d9559e14677254dd41863148` ("Batch E employee experience screens and final verification"). The Batch D entry's citation was verified correct and left untouched. Existence + feature-match re-verified for sampled citations across all 6 category files.
  - **STATUS.md File Tracking Index gaps**: 6 `.dart` files under `frontend/lib/` were unindexed — `core/update_gate.dart`, `widgets/form_screen_template.dart`, and the l10n group (`l10n/l10n.dart` + 3 generated `app_localizations*` outputs, annotated as gen-l10n products). Root cause: the automated structural drift check (`shared/infra/docgen/structural_drift_test.go`) only scans `screens/providers/models`, so `widgets/core/l10n` additions drift silently against the written "every .dart under frontend/lib" rule.
  - **APPLICATION_MAP.md staleness**: the "as of Git commit" note pointed at `7f06440` while HEAD had advanced ~20 backend/frontend commits. `make docs` regenerated it; endpoint table confirmed byte-identical (no routing/auth changes since the noted commit — note-only staleness).
- **Commit SHA**: ``122f2c2dcc51d6fa49b08a73af7b0ca199bd83b7``
- **Verification**: `make docs-check` pass (exit 0); DESIGN.md dependency constraints re-checked against `frontend/pubspec.yaml` (exact match); all 40-char SHAs resolve repo-wide (pre-push validator). Verified via local execution only. ✅

## ADR-0019 (Independent Solo Drivers) & ADR-0020 (Female-Only Ride Flag) — Proposed

- **Implementation Detail**: Authored two PROPOSED-status ADRs with phased B0–B3 (backend) / F1–F2 (frontend) roadmaps, each grounded in verified current contracts before writing: the owner-provisioning block (`auth.go` `UNAUTHORIZED_EMPLOYEE_PROVISION_BLOCKED` at missing `owner_id`), TrackJob employee tenant-binding validation, absence of any gender attribute in User/Service/Job models, and the no-auto-dispatch assignment model. ADR-0019 scopes an amendment to ADR-0001 via an explicit `independent=true` signup flag (tenant path byte-identical), self-ownership authorization branch (~6 sites), KYE-gated self-service service creation, COD-only phase 1. ADR-0020 defines `User.Gender` as sensitive PII with strict surface rules (derived `is_female_driver` boolean only), a transport-only `Job.FemaleOnlyRequested` flag enforced fail-closed with audit events, and no override path. Alternatives documented and rejected per-ADR.
- **Commit SHA**: ``0e2a2cb568953b572db9138acee04a8b44f96b8f``
- **Verification**: `make docs-check` pass; both ADRs registered in `docs/adr/README.md` index; AI_CONTEXT architecture notes updated with PROPOSED markers. Docs-only change — no application behavior modified. Verified via local execution only. ✅

## Backend Capabilities & Messaging Backlog Audit (5-Service Sweep)

- **Implementation Detail**: Completed a comprehensive ground-truth audit of all 64+ registered HTTP routes across all 5 Go microservices (`api-gateway`, `auth-service`, `user-service`, `chat-service`, `notification-service`) cross-referenced against the Flutter mobile app (`frontend/`) and the standalone Operations Console (`kyc-reviewer-console`). Documented findings, UI impact classifications (net-new screen vs existing screen addition vs orphan scaffolding), and a prioritized backlog in `docs/frontend/MESSAGING_BACKLOG.md`. Identified 5 capability gaps: (1) Support ticket conversation thread (`ticket:<ticketID>` channel WebSocket/history/sending in `ChatProvider` & dedicated conversation UI, P1); (2) Customer support ticket history and status list (missing customer-scoped `GET /chat/tickets/mine` endpoint + `CustomerTicketsScreen`, P1); (3) Orphan support agent resolution endpoint `POST /chat/tickets/resolve` and CLI `cmd/onboard-agent` (P3); (4) Courier availability manual toggle on `EmployeeJobsScreen` (P2); (5) User profile account standing/suspension metadata in `UserProfile` model and `MyAccountScreen` (P3). Bidirectional reverse audit verified 0 broken contracts.
- **Commit SHA**: ``99093aab7248685ab80c21133c070b9931659d2c``
- **Verification**: `make docs-counts` verified 404 total changelog entries (42 docs), `make docs-check` passed (exit 0) with zero drift, all route mappings verified against handler definitions in code. ✅

