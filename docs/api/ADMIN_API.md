# Admin & Reviewer Operations API Reference

This specification defines the HTTP API contract exposed by `saas-core` for the KYC Reviewer Console (`kyc-reviewer-console`), companion mobile apps, and edge infrastructure. It serves as the authoritative contract for **CONSOLE-V2** and related administrative tooling.

---

## 1. Edge Security & Authentication Architecture

### 1.1 Edge Gate (Caddy `basic_auth`)
The console frontend and edge ingress at `kyc.logiclinkeg.tech` enforce HTTP Basic Authentication at the Caddy edge layer before any traffic reaches internal services:
- **Environment Variables**:
  - `KYC_CONSOLE_BASIC_AUTH_USER`: Username for the edge gate.
  - `KYC_CONSOLE_BASIC_AUTH_HASH`: Bcrypt password hash generated using `caddy hash-password`.
- **Fail-Closed Behavior**: If `KYC_CONSOLE_BASIC_AUTH_HASH` or `KYC_CONSOLE_BASIC_AUTH_USER` is empty or unset, Caddy responds with `503 Service Unavailable` and the body `Console basic auth is not configured`.
- **Security Headers** (set by Caddy on every `kyc.logiclinkeg.tech` response, `infrastructure/deploy/Caddyfile`):
  - `Strict-Transport-Security: max-age=31536000; includeSubDomains; preload`
  - `Content-Security-Policy: frame-ancestors 'none';`
  - `X-Frame-Options: DENY`
  - Caddy does not add `X-Content-Type-Options`; the console sets its own response headers.
- **Container Pinning**: Compose services pin `${KYC_CONSOLE_IMAGE_TAG}` with no `latest` fallback; compose preflight fails if unset.

### 1.2 Reviewer Authentication Contract
All administrative endpoints require two authentication headers:
1. `X-Internal-Token`: Pre-shared service secret matching `INTERNAL_SERVICE_TOKEN`. The gateway strips it from every client request, so reviewer endpoints are only reachable on the internal network (the console calls each service directly over mTLS).
2. `X-Reviewer-Token`: the session that console sign-in gave ([section 1.5](#15-console-sign-in)). A reviewer token from before sign-in codes also works here by itself, until it is renewed or its 90 days are over.

**Verification Flow**:
Downstream services authenticate requests via `auth-service` at `GET /auth/reviewer/verify`:
- Checks `X-Internal-Token` and `X-Reviewer-Token`.
- Returns HTTP 200 with reviewer metadata (`{"id": "...", "name": "...", "role": "support|manager|admin|custom", "role_name": "...", "permissions": ["jobs.view", ...], "token_expires_at": "..."}`).
- Rejects a bad internal token, a missing or invalid reviewer token with `401 Unauthorized` (`{"error": "unauthorized"}`), and with `401` and a `code`, not counted as a failed attempt: a token past its 90 days (`reviewer_token_expired`), a stopped reviewer (`reviewer_stopped`), a reviewer whose authenticator app is not registered (`app_not_registered`), the token alone of someone who has an app (`code_required`), a session that is over (`session_ended`; for calls relayed by chat-service this one is counted, under the client's `chat:` key), and a locked-out key (section 1.3) with `429 Too Many Requests` (`{"error": "too many failed reviewer login attempts. Please try again in N seconds."}`).
- The calling services (user, chat, notification, gateway) answer `401` with their own plain `{"error": ...}` body when verification fails.

**Staff levels** ([ADR-0033](../adr/0033-console-staff-levels.md)): every reviewer is `support`, `manager` or `admin`, and each level can do everything the ones below it can. "level: X" under Permissions is the lowest level an endpoint accepts. The owning service enforces it: a lower level gets `403` and a `REVIEWER_ACTION_DENIED` security event:
```json
{"error": "insufficient_role", "code": "insufficient_role", "required_role": "manager", "required_permission": "accounts.stop", "message": "this action needs the manager level"}
```
A reviewer stored without a level, or with an unknown one, counts as `support`. Admins manage staff through [`/admin/team`](#14-console-team). No endpoint gives admin access: only `onboard-reviewer`, shipped in the auth-service image and run on the server, adds or renews an admin.

**Permissions**: what each level sees and does is one table, `rules` in `shared/infra/reviewerauth/permission.go`; [`GET /admin/roles`](#get-adminroles) returns it. Every endpoint takes one permission of it, and `permissions` in the verify answer lists those of the reviewer.

**Custom roles**: a reviewer whose `role` is `custom` can do only what an admin picked for their role (`role_name`). They get `403 insufficient_role` for everything else, and for every critical permission even if it is stored in the role.

An answer that leaves something out for lack of a permission names that permission in `hidden`.

### 1.3 Rate Limiting Architecture
`authenticateReviewer` in auth-service (used by `/auth/reviewer/verify` and every reviewer endpoint) counts failed attempts on three keys:
- **Per client IP**: 3 failures lock the key for 5 minutes. The key is the `X-Console-Client-IP` header **only** when the request also carries a valid `X-Internal-Token` and the value parses as an IP; otherwise it is the TCP peer (`RemoteAddr`). `X-Forwarded-For` and `X-Real-IP` are never used for this key: rotating them used to reset the budget.
- **Per token hash prefix** (`tok_prefix:` + first 16 hex chars of SHA-256 of the presented token): 3 failures lock that prefix for 5 minutes, whatever IP the attempts come from.
- **Global ceiling**: 20 failures across all keys lock reviewer authentication for everyone for 5 minutes.
- **Calls relayed by the chat service** (`GET /auth/reviewer/verify` with a verified `chat-service` mTLS certificate): anyone can send a made-up token to the public chat routes, so these failures are counted per end client under a separate key (`chat:` + the `X-Console-Client-IP` value, or `RemoteAddr` when the header is absent) and never count toward the global ceiling. They cannot lock the console, and a lock covers only the client that caused it. A global lock caused elsewhere still applies to them.

The console must set `X-Console-Client-IP` to the reviewer's browser IP (as seen by the console behind Caddy). Until it does, every console request keys on the console container IP, so the per-IP budget is shared by all reviewers (the token-prefix and global limits are unaffected). The gateway's reviewer version handler (section 11) applies the same rule: it forwards `X-Console-Client-IP` from the console after its own internal token check, or the peer IP, and never forwards a client `X-Forwarded-For`. So do user-service, chat-service and notification-service, except that they send no IP when the console did not (`shared/infra/reviewerauth`).

Console sign-in has limits of its own, see [section 1.5](#15-console-sign-in).

### 1.4 Mutation Contract & Safety
- **Mandatory Reason**: every mutation below except ticket accept takes a body field `reason` (1-1000 characters after trimming). user-service answers `400` with `{"error": "reason is required"}` or `{"error": "reason cannot exceed 1000 characters"}`; the gateway with `{"error": "reason is required (1-1000 characters)"}`; notification-service with `code: invalid_reason`.
- **Error bodies**: user-service, chat-service and the gateway answer `{"error": "<message>"}` without a `code`; notification-service adds `code` and `message`; `WriteSafeError` paths add `code` and `request_id`.
- **Compare-And-Swap (CAS)**: state changes are conditional updates on the current status. A job or record in the wrong state answers `409 Conflict` with the store error as `error`.
- **Audit**: every mutation and unmasked view writes an `admin_audit` record in the owning service (section 10) and still emits its `ShipSecurityEvent`.
- **PII Protection**: `GET /admin/jobs/{id}` returns customer, courier and recipient phones unmasked to managers and admins and masked to support, who read them through `POST /admin/jobs/{id}/reveal-phones` with a reason (`job.phone_reveal`). Payout account details are masked for everyone and revealed only to an admin through `POST /admin/payouts/reveal-account` (`payout.account_reveal`); `GET /admin/jobs` returns the recipient phone **masked** (country code and last three digits only, e.g. `+20•••••••222`; audited as `job.search` when a page contains any). Other reviewer listings do not return phones, except the subscription queue's owner contact.

### 1.5 Console Sign-in
Two steps, both called by the console's own server with `X-Internal-Token` (ADR-0033, section 8). The gateway does not route them. Answers carry `Cache-Control: no-store`.

- **`GET /admin/login`**: `{"token_only": bool}`: whether someone still has a working token from before sign-in codes. While it is `true` the sign-in page offers to use the token alone.
- **`POST /admin/login/code`** `{"code": "..."}`: a code of any registered authenticator app, or a backup code. Nobody says who they are. **Response `200 OK`**: `{"ticket": "...", "expires_in": 300}`. Each code works once.
- **`POST /admin/login/token`** `{"ticket": "..."}` with the reviewer token in `X-Reviewer-Token`: the token must belong to the owner of the code. **Response `200 OK`**: `{"token": "cs_...", "expires_in": 43200}`, a session for `X-Reviewer-Token`. Without a ticket only a token from before sign-in codes is taken.
- **`POST /admin/logout`** ends the session in `X-Reviewer-Token`: `{"status": "signed_out"}`, also when it was over already.

A session lasts 12 hours at most. It ends at once when its holder is stopped or gets a new token.

| Status and `code` | Meaning |
| :--- | :--- |
| `401 wrong_code`, `401 wrong_token` | with `attempts_left`. A token of someone else gets the same answer as a made-up one |
| `401 code_expired` | the ticket is unknown, used or older than 5 minutes |
| `401 code_used_up` | fifth wrong token for this ticket |
| `401 code_required` | a token alone, from someone who has an app |
| `401 app_not_registered`, `reviewer_token_expired`, `reviewer_stopped` | the right token, whose holder may not sign in |
| `429 locked` | with `retry_after` in seconds, and `Retry-After` |

**Limits on wrong codes**: 5 in 15 minutes for each browser that has signed in before (`X-Console-Device`, which the console sends only after checking its own signature on it), or for each IP address otherwise (IPv6: each /64). All browsers that never signed in share 20 an hour; backup codes are not under that limit. When Redis is down, codes are refused. A token without a ticket is under the limits of section 1.3.

**Logs**: each wrong step writes `[CONSOLE-LOGIN] wrong code|token from "..."` and a `CONSOLE_LOGIN_FAILED` security event. `CONSOLE_SIGNED_IN` and `CONSOLE_BACKUP_CODE_USED` record the successful ones.

---

## 2. Overview

### `GET /admin/overview`
Aggregates operational counts. user-service computes its own figures and asks auth-service (`/auth/internal/overview-stats`) and chat-service (`/chat/internal/overview-stats`) for theirs, each with a 2 second timeout. A figure from a service that fails or times out is the string `"unavailable"` instead of a number; the response is still `200`.

- **Service**: `user-service` (also `GET /users/admin/overview`)
- **Permissions**: Reviewer Token (level: support) & `X-Internal-Token`
- **Query Parameters**: None

**Response `200 OK`**:
```json
{
  "pending_kyb_kye": 14,
  "pending_payment_subscriptions": 3,
  "open_tickets": 5,
  "assigned_tickets": 2,
  "gps_disputes": 2,
  "stuck_cod_jobs": 1,
  "jobs_today": {
    "pending_dispatch": 5,
    "active": 12,
    "completed": 45,
    "cancelled": 2
  },
  "new_accounts_today": 18,
  "new_accounts_7d": 114,
  "suspended_accounts": "unavailable"
}
```
`pending_kyb_kye`, `new_accounts_today`, `new_accounts_7d` and `suspended_accounts` come from auth-service, `open_tickets` and `assigned_tickets` from chat-service. `jobs_today` counts today's jobs by `status`.

A custom role gets only the numbers of what it can see: accounts (`accounts.view`; `documents.view` also gives `pending_kyb_kye`), subscriptions, tickets, disputes and jobs. The others are left out.

**Audit**: `ShipSecurityEvent` `ADMIN_OVERVIEW_VIEWED` only (no `admin_audit` record; counts only).

### `GET /admin/overview/trends`
Compares the last seven days (`week`) with the seven before (`before`), so that the console can show rates and changes instead of bare counts.

- **Service**: `user-service` (also `GET /users/admin/overview/trends`)
- **Permissions**: Reviewer Token (level: support) & `X-Internal-Token`
- **Query Parameters**: None

**Response `200 OK`**:
```json
{
  "jobs": {
    "week": {"total": 412, "delivered": 371, "cancelled": 22, "cash": 298, "customers": 187, "owners": 24, "delivery_minutes": 41.5},
    "before": {"total": 380, "delivered": 331, "cancelled": 31, "cash": 285, "customers": 171, "owners": 22, "delivery_minutes": 46.2},
    "daily": [{"date": "2026-12-13", "total": 51, "delivered": 47, "cancelled": 3}]
  },
  "delivered_value": {"week": 31240.5, "before": 27810},
  "top_owners": [{"owner_id": "usr-1", "delivered": 88}],
  "subscriptions": {"paid": 19, "ending_7d": 3},
  "accounts": {"new_accounts_7d": 114, "new_accounts_prev_7d": 96, "customers": 2210, "owners": 41, "owners_verified": 33, "employees": 120, "employees_verified": 97},
  "tickets": {"tickets_7d": 44, "tickets_prev_7d": 51, "resolved_7d": 40, "resolved_prev_7d": 49, "resolve_minutes_7d": 95, "resolve_minutes_prev_7d": 130, "oldest_waiting_minutes": 210}
}
```
- A job counts in the period it was booked in, whatever happened later. `daily` goes by the calendar day in Egypt and skips days without a job; its first day is not whole.
- `delivery_minutes` is the average from booking to delivery. It is left out when nothing was delivered, and so are `resolve_minutes_*` and `oldest_waiting_minutes` when there is no such ticket.
- `delivered_value` is what customers paid for the delivered jobs. It needs `money.view` (managers).
- A part the reviewer has no permission for is left out: `jobs` (`jobs.view`), `top_owners` (`jobs.view` and `accounts.view`), `subscriptions`, `accounts`, `tickets`.
- `accounts` or `tickets` is `"unavailable"` when that service fails, or is older than this endpoint.

---

## 3. Jobs Lookup & Mutations

### `GET /admin/jobs`
Searches jobs across tenants, newest first.

- **Service**: `user-service` (also `GET /users/admin/jobs`)
- **Permissions**: Reviewer Token (level: support) & `X-Internal-Token`
- **Query Parameters** (all optional, combined with AND):
  - `job_id` (aliases `id`, `search`): Exact job ID.
  - `customer_id` (alias `user_id`), `owner_id` (alias `tenant_id`), `courier_id` (alias `employee_id`), `service_id`.
  - `phone`: Exact match on the customer's phone (looked up in auth-service) or the recipient phone.
  - `status`: A job status: `pending`, `pending_dispatch`, `unavailable`, `awaiting_price_response`, `active`, `completed`, `cancelled`, `escrow_reconciliation_required`. Courier progress (`heading_to_pickup`, `picked_up`) is in `sub_status`, not `status`.
  - `from` (alias `start_date`), `to` (alias `end_date`): RFC 3339 or `YYYY-MM-DD`, on `created_at`.
  - `page` (default 1), `limit` (default 20, 1-100; other values fall back to 20).

**Response `200 OK`**:
```json
{
  "jobs": [
    {
      "id": "job-98712",
      "status": "active",
      "sub_status": "picked_up",
      "owner_id": "tenant-xyz",
      "user_id": "usr-101",
      "employee_id": "usr-202",
      "service_id": "svc-555",
      "location": {"latitude": 30.0444, "longitude": 31.2357, "address": "..."},
      "destination": {"latitude": 30.0500, "longitude": 31.2400, "address": "..."},
      "payment_method": "cod",
      "suggested_price": 85.5,
      "customer_name": "Mona",
      "recipient": {"name": "Mona Recipient", "phone": "+20•••••••222"},
      "created_at": "2026-10-29T08:15:00Z",
      "updated_at": "2026-10-29T08:35:12Z"
    }
  ],
  "total": 1,
  "page": 1,
  "limit": 20
}
```
Optional fields (`sub_status`, `employee_id`, `agreed_price`, `actual_cash_amount`, `locked_escrow_amount`, `customer_name`, `recipient`, `package_details`, `distance_review`, `cash_review`) are omitted when empty. `cash_review` (`expected_amount`, `recorded_amount`, `flagged_at`) marks a cash order whose reported cash is not its price; the job detail returns it in `reconciliation_flags`.

The `recipient.phone` in the list is masked: the first three characters (the country code, e.g. `+20`) and the last three digits stay readable, everything in between is replaced by `•`. The unmasked phone is only returned by `GET /admin/jobs/{id}`. The `phone` query parameter still matches the stored phone exactly (the lookup happens server-side).

**Audit**: `ShipSecurityEvent` `ADMIN_JOBS_LISTED`, plus an `admin_audit` `job.search` record when the page returns any recipient phone (masked).

---

### `GET /admin/jobs/{id}`
Returns the complete V2 job model including full status history, customer, courier and recipient phones (unmasked for `manager` and `admin`; masked for `support`, with `phones_masked: true`), address text, reconciliation flags, and recent notifications.

- **Service**: `user-service`
- **Permissions**: Reviewer Token (level: support) & `X-Internal-Token`
- **Audit**: `admin_audit` record `job.view` (target `job`) and `ShipSecurityEvent` `ADMIN_JOB_VIEWED`. Every call is recorded; `details` says whether the phones were masked.
- **Response fields** (`AdminJobDetailResponse`): `id`, `status`, `sub_status`, `status_history`, `location`, `destination`, `current_location`, `waypoints`, `recipient`, `package_details` (and `package`), `price` (object), `suggested_price`, `agreed_price`, `actual_cash_amount`, `locked_escrow_amount`, `payment_method`, `tenant`, `owner_id`, `courier`, `employee_id`, `courier_phone`, `customer_id`, `user_id`, `customer_name`, `customer_phone`, `phones_masked`, `ratings`, `reconciliation_flags`, `notifications` (recent notifications for the job from notification-service), `created_at`, `updated_at`. The example below is abridged.

**Response `200 OK`**:
```json
{
  "id": "job-98712",
  "status": "active",
  "sub_status": "picked_up",
  "status_history": [
    {"status": "pending_dispatch", "at": "2026-10-29T08:15:00Z", "actor_role": "customer"},
    {"status": "active", "sub_status": "heading_to_pickup", "at": "2026-10-29T08:18:22Z", "actor_role": "employee"},
    {"status": "active", "sub_status": "picked_up", "at": "2026-10-29T08:30:10Z", "actor_role": "employee"}
  ],
  "location": {"latitude": 29.9602, "longitude": 31.2569, "address": "15 Nile Corniche, Maadi, Cairo"},
  "destination": {"latitude": 30.0385, "longitude": 31.2118, "address": "44 El-Tahrir St, Dokki, Giza"},
  "recipient": {"name": "Nour Mahmoud", "phone": "+201123456789"},
  "package_details": {"size": "small", "notes": "Laptop charger"},
  "price": {
    "suggested_price": 85.5,
    "agreed_price": null,
    "actual_cash_amount": null,
    "locked_escrow_amount": 0,
    "payment_method": "cod"
  },
  "suggested_price": 85.5,
  "payment_method": "cod",
  "tenant": "tenant-xyz",
  "owner_id": "tenant-xyz",
  "courier": "usr-202",
  "employee_id": "usr-202",
  "courier_phone": "+201098765432",
  "customer_id": "usr-101",
  "user_id": "usr-101",
  "customer_name": "Ahmed Mansour",
  "customer_phone": "+201012345678",
  "phones_masked": false,
  "ratings": [],
  "reconciliation_flags": {},
  "notifications": [
    {
      "id": "notif-1",
      "type": "job_accepted",
      "title": "Courier Assigned",
      "body": "...",
      "user_id": "usr-101",
      "timestamp": "2026-10-29T08:18:22Z"
    }
  ],
  "created_at": "2026-10-29T08:15:00Z",
  "updated_at": "2026-10-29T08:30:10Z"
}
```

---

### `POST /admin/jobs/{id}/reveal-phones`
Returns the unmasked phones of one job.

- **Service**: `user-service` (also `POST /users/admin/jobs/{id}/reveal-phones`)
- **Permissions**: Reviewer Token (level: support) & `X-Internal-Token`
- **Request Body**: `{"reason": "..."}` (1-1000 characters)
- **Response `200 OK`**: `job_id`, `customer_phone`, and `courier_phone` / `recipient_phone` when the job has them.
- **Audit**: `admin_audit` `job.phone_reveal` (with the reason) and `ShipSecurityEvent` `ADMIN_JOB_PHONES_REVEALED`.
- **Errors**: `400` without a valid reason, `404` for an unknown job.

---

### `POST /admin/jobs/{id}/cancel`
Cancels a job on behalf of support. Releases courier locks, clears any pending cancellation request, appends a `status_history` entry (`actor_role: admin`) and notifies the parties. A wallet-paid job (not `cod`, not `pending_dispatch`) with locked escrow has the escrow refunded to the tenant's withdrawable balance.

- **Service**: `user-service` (also `POST /users/admin/jobs/{id}/cancel`)
- **Permissions**: Reviewer Token (level: support) & `X-Internal-Token`
- **Support** can cancel only a job no courier has taken; otherwise `403 insufficient_role`. The check is part of the update, so a courier accepting at the same moment wins.
- **Cancellable statuses**: `pending`, `pending_dispatch`, `awaiting_price_response`, `active`, `escrow_reconciliation_required`. `completed` and `cancelled` answer `409` (`job already in terminal state`); `unavailable` answers `409` (`job state conflict during update`).
- **Request Body** (`job_id` in the body is accepted instead of the path; price or address fields are rejected with `400 editing prices or addresses is not allowed`):
```json
{
  "reason": "Customer called support: duplicate order created accidentally"
}
```

**Response `200 OK`**:
```json
{
  "success": true,
  "message": "job cancelled successfully",
  "job_id": "job-98712",
  "status": "cancelled"
}
```

**Audit**: `admin_audit` `job.cancel` (target `job`, with the reason) and `ShipSecurityEvent` `ADMIN_JOB_CANCELLED`.
**Errors** (`{"error": ...}`):
- `400`: `reason is required`, `reason cannot exceed 1000 characters`, `job_id is required`, `invalid request body`.
- `404`: `job not found`.
- `409`: the job is not in a cancellable status (see above).

---

### `POST /admin/jobs/{id}/complete-stuck-cod`
Completes one COD job stuck in `escrow_reconciliation_required` (for example the courier's phone died after the cash handover) through the same repair path as the FIX-COD-RECON sweep, records the cash amount and releases the courier lock.

- **Service**: `user-service` (also `POST /users/admin/jobs/{id}/complete-stuck-cod`)
- **Permissions**: Reviewer Token (level: manager) & `X-Internal-Token`
- **Preconditions**: `payment_method` is `cod`, `status` is `escrow_reconciliation_required`, and no escrow is locked. Anything else answers `409` (`job is not a stuck COD reconciliation job`).
- **Request Body**:
```json
{
  "reason": "Verified with both recipient and courier via phone that cash was collected."
}
```

**Response `200 OK`**:
```json
{
  "success": true,
  "message": "stuck COD job completed successfully",
  "job_id": "job-98712",
  "status": "completed",
  "actual_cash_amount": 85.5
}
```

**Audit**: `admin_audit` `job.complete_stuck_cod` and `ShipSecurityEvent` `ADMIN_JOB_COMPLETED_STUCK_COD`.
**Errors** (`{"error": ...}`): `400` reason/body errors as for cancel; `404` `job not found`; `409` precondition not met or concurrent change.

---

## 4. Services Marketplace Moderation

### `GET /admin/services`
Lists business services with filters for tenant, moderation status, and photo presence.

- **Service**: `user-service`
- **Permissions**: Reviewer Token (level: support) & `X-Internal-Token`
- **Query Parameters**:
  - `tenant_id` (alias `tenant`): Filter by tenant.
  - `name`: Search on the service name.
  - `has_photo` (`true` / `false`): Filter by presence of a photo.
  - `hidden` (`true` / `false`): Filter by moderation status.
  - `page` (default 1), `limit` (default 20).

**Response `200 OK`**:
```json
{
  "services": [
    {
      "id": "svc-555",
      "tenant_id": "tenant-fast-courier",
      "name": "Express Same-Day Delivery",
      "photo_url": "https://storage.logiclinkeg.tech/services/svc-555.jpg",
      "is_hidden": true,
      "hidden_reason": "Prohibited items listed in description",
      "hidden_by": "rev-sarah-1",
      "hidden_notice": "hidden by support: Prohibited items listed in description"
    }
  ],
  "total": 1,
  "page": 1,
  "limit": 20
}
```

---

### `GET /admin/services/{id}`
One service with everything it has, for its page.

- **Service**: `user-service` (also `GET /users/admin/services/{id}`)
- **Permissions**: Reviewer Token (level: support) & `X-Internal-Token`
- **Response `200 OK`**: `{"service": service, "jobs": {"total": 12, "by_status": {"completed": 9}}, "subscription": the owner's, "hidden": []}`. `jobs` takes `jobs.view`, `subscription` takes `subscriptions.view`.
- **Errors**: `404` `service not found`.
- The people who work in it are its owner's: `GET /auth/accounts/{tenant_id}`. Its jobs: `GET /admin/jobs?service_id=`.
- **Audit**: `ShipSecurityEvent` `ADMIN_SERVICE_VIEWED` only.

---

### `GET /admin/services/{id}/photo`
The photo itself. `photo_url` in the answers above is its storage key, and `GET /users/services/{id}/photo` takes an app user's token.

- **Service**: `user-service` (also `GET /users/admin/services/{id}/photo`)
- **Permissions**: Reviewer Token (level: support) & `X-Internal-Token`
- **Response `200 OK`**: `image/jpeg` or `image/png`, with an `ETag`.
- **Errors**: `404` when the service or its photo is missing, `503` `photo_storage_unavailable`.

---

### `POST /admin/services/{id}/hide`
Hides an offensive, non-compliant, or misleading service listing from the public marketplace. Owner receives notification with reason.

- **Service**: `user-service`
- **Permissions**: Reviewer Token (level: manager) & `X-Internal-Token`
- **Request Body**:
```json
{
  "reason": "Prohibited items listed in description"
}
```

**Response `200 OK`**:
```json
{
  "success": true,
  "service_id": "svc-555",
  "is_hidden": true,
  "hidden_reason": "Prohibited items listed in description",
  "hidden_notice": "hidden by support: Prohibited items listed in description",
  "message": "service hidden successfully"
}
```
**Audit**: `admin_audit` `service.hide` and `ShipSecurityEvent` `ADMIN_SERVICE_HIDDEN`. Hidden services are left out of the public marketplace listing.
**Errors** (`{"error": ...}`): `400` `service_id is required` / reason errors; `404` `service not found`.

---

### `POST /admin/services/{id}/unhide`
Restores a previously hidden service listing to the marketplace.

- **Service**: `user-service`
- **Permissions**: Reviewer Token (level: manager) & `X-Internal-Token`
- **Request Body**:
```json
{
  "reason": "Merchant updated description to comply with terms"
}
```

**Response `200 OK`**:
```json
{
  "success": true,
  "service_id": "svc-555",
  "is_hidden": false,
  "message": "service unhidden successfully"
}
```
**Audit**: `admin_audit` `service.unhide` and `ShipSecurityEvent` `ADMIN_SERVICE_UNHIDDEN`.

---

### `POST /admin/services/{id}/photo/remove`
Removes an inappropriate or copyright-infringing service photo. Physically deletes the object from object storage and updates the service record.

- **Service**: `user-service`
- **Permissions**: Reviewer Token (level: manager) & `X-Internal-Token`
- **Request Body**:
```json
{
  "reason": "Inappropriate or copyrighted promotional image"
}
```

**Response `200 OK`**:
```json
{
  "success": true,
  "service_id": "svc-555",
  "message": "service photo removed successfully"
}
```
**Audit**: `admin_audit` `service.photo_remove` and `ShipSecurityEvent` `ADMIN_SERVICE_PHOTO_REMOVED`.
**Errors** (`{"error": ...}`): `400` `service has no photo to remove` / reason errors; `404` `service not found`.

---

## 5. Subscriptions Queue & Management

### `GET /admin/subscriptions/queue`
Retrieves pending subscription upgrade requests awaiting manual verification of offline bank transfer or cash collection (oldest first).

- **Service**: `user-service`
- **Permissions**: Reviewer Token (level: support) & `X-Internal-Token`
- **Query Parameters**:
  - `page` (int, default: 1): Page number.
  - `limit` (int, default: 20): Results per page.

**Response `200 OK`**:
```json
{
  "queue": [
    {
      "id": "sub-771",
      "subscription_id": "sub-771",
      "tenant_id": "tenant-cairo-express",
      "tenant_name": "Cairo Express Logistics",
      "requested_plan": "paid",
      "requested_at": "2026-10-28T14:30:00Z",
      "owner_contact": {
        "username": "mkamel",
        "name": "Moustafa Kamel",
        "company_name": "Cairo Express Logistics",
        "email": "moustafa@cairoexpress.com",
        "phone": "+201001122334"
      },
      "tier": "pending_payment",
      "status": "pending_payment",
      "started_at": "2026-10-28T14:30:00Z"
    }
  ],
  "subscriptions": ["... same items as queue ..."],
  "total": 1,
  "page": 1,
  "limit": 20
}
```

---

### `POST /admin/subscriptions/activate`
Activates a `pending_payment` subscription upon verifying offline payment receipt.

- **Service**: `user-service`
- **Permissions**: Reviewer Token (level: manager) & `X-Internal-Token`
- **Request Body** (`tenant_id` or `subscription_id`, optional `duration_days`, default 30, and `reason`, 1-1000 characters):
```json
{
  "tenant_id": "tenant-cairo-express",
  "duration_days": 30,
  "reason": "Bank transfer receipt #TRX-998812 verified via CIB account"
}
```

**Response `200 OK`**:
```json
{
  "message": "subscription activated successfully",
  "subscription": {
    "id": "sub-771",
    "tenant_id": "tenant-cairo-express",
    "tier": "paid",
    "started_at": "2026-10-29T09:00:00Z",
    "expires_at": "2026-11-28T09:00:00Z",
    "reason": "Bank transfer receipt #TRX-998812 verified via CIB account",
    "activated_by": "rev-sarah-1",
    "updated_at": "2026-10-29T09:00:00Z"
  }
}
```
**Audit**: `admin_audit` `subscription.activate` (with the reason) and `ShipSecurityEvent` `ADMIN_SUBSCRIPTION_ACTIVATED`.

---

### `POST /admin/subscriptions/revoke`
Revokes or cancels a subscription with an operator justification.

- **Service**: `user-service`
- **Permissions**: Reviewer Token (level: manager) & `X-Internal-Token`
- **Request Body**:
```json
{
  "tenant_id": "tenant-cairo-express",
  "reason": "Merchant requested downgrade to free tier"
}
```

**Response `200 OK`**:
```json
{
  "message": "subscription revoked successfully",
  "subscription": {
    "id": "sub-771",
    "tenant_id": "tenant-cairo-express",
    "tier": "cancelled",
    "started_at": "2026-10-29T09:00:00Z",
    "reason": "Merchant requested downgrade to free tier",
    "revoked_by": "rev-sarah-1",
    "updated_at": "2026-10-30T10:00:00Z"
  }
}
```
**Audit**: `admin_audit` `subscription.revoke` and `ShipSecurityEvent` `ADMIN_SUBSCRIPTION_REVOKED`.

---

## 6. Reconciliation Queue & Actions

### `GET /admin/reconciliation/queue`
Retrieves jobs flagged for GPS discrepancy, delivery dispute, or stuck COD. Returns enriched fields required by reviewer consoles: courier `employee_id`, `category`, and human-readable `pickup_address` / `dropoff_address`.

- **Service**: `user-service`
- **Permissions**: Reviewer Token (level: support) & `X-Internal-Token`
- **Response `200 OK`**:
```json
{
  "disputes": [
    {
      "id": "job-10928",
      "tenant_id": "tenant-xyz",
      "owner_id": "tenant-xyz",
      "employee_id": "EMP-401",
      "customer_id": "usr-101",
      "service_id": "svc-555",
      "category": "delivery",
      "pickup_address": "Building 12, Smart Village, Giza",
      "dropoff_address": "Villa 4, Palm Hills, 6th of October",
      "status": "escrow_reconciliation_required",
      "payment_method": "cod",
      "created_at": "2026-10-29T06:40:00Z",
      "updated_at": "2026-10-29T07:20:00Z"
    }
  ],
  "total": 1,
  "page": 1,
  "limit": 20
}
```

---

### `POST /admin/reconciliation/resolve`
Resolves an active delivery reconciliation dispute.

- **Service**: `user-service`
- **Permissions**: Reviewer Token (level: manager) & `X-Internal-Token`
- **Request Body**:
```json
{
  "job_id": "job-10928",
  "decision": "release_to_employee",
  "reason": "Courier parked at gate due to compound security restrictions."
}
```

`decision` is `release_to_employee` or `refund_to_customer`; `reason` is required (1-1000 characters).

**Response `200 OK`**:
```json
{
  "message": "dispute resolved successfully",
  "job_id": "job-10928",
  "status": "completed",
  "decision": "release_to_employee",
  "reconciliation_note": "..."
}
```
**Audit**: `admin_audit` `reconciliation.resolve` and `ShipSecurityEvent` `ADMIN_ESCROW_RECONCILIATION_RESOLVED`.

---

## 7. Payouts Management

### `GET /admin/payouts`
Lists the payout requests of business owners.

- **Service**: `user-service`
- **Permissions**: Reviewer Token (level: manager) & `X-Internal-Token`
- `account_details` is masked for every level: `••••` and the last four characters (`••••` alone up to eight characters).

---

### `POST /admin/payouts/reveal-account`
Returns the full account details of one payout request.

- **Service**: `user-service` (also `POST /users/admin/payouts/reveal-account`)
- **Permissions**: Reviewer Token (level: admin) & `X-Internal-Token`
- **Request Body**: `{"payout_id": "...", "reason": "..."}` (reason 1-1000 characters)
- **Response `200 OK`**: `payout_id`, `payout_method`, `account_details`.
- **Audit**: `admin_audit` `payout.account_reveal` (with the reason) and `ShipSecurityEvent` `ADMIN_PAYOUT_ACCOUNT_REVEALED`.
- **Errors**: `400` without a valid reason, `404` for an unknown payout.

---

### `POST /admin/payouts/reject`
Rejects a requested payout with mandatory operator reason.

- **Service**: `user-service`
- **Permissions**: Reviewer Token (level: manager) & `X-Internal-Token`
- **Request Body**:
```json
{
  "payout_id": "pay-881",
  "reason": "Discrepancy detected in pending COD settlements"
}
```

**Response `200 OK`**:
```json
{
  "message": "payout request rejected",
  "payout_id": "pay-881"
}
```
**Audit**: `admin_audit` `payout.reject` and `ShipSecurityEvent` `ADMIN_PAYOUT_REJECTED`.

---

## 8. Tickets & Dispute Management

### `GET /admin/tickets`
Lists user complaints and tickets with status and queue filters.

- **Service**: `chat-service`
- **Permissions**: Reviewer Token (level: support) & `X-Internal-Token`

---

### `POST /admin/tickets/accept`
Assigns the calling reviewer to handle a complaint ticket.

- **Service**: `chat-service`
- **Permissions**: Reviewer Token (level: support) & `X-Internal-Token`
- **Request Body**:
```json
{
  "ticket_id": "tkt-0042"
}
```
- **Audit**: `admin_audit` `ticket.accept` and `ShipSecurityEvent` `ADMIN_TICKET_ACCEPTED`.

---

### `POST /admin/tickets/resolve`
Resolves a complaint ticket with resolution notes and closes the chat thread.

- **Service**: `chat-service`
- **Permissions**: Reviewer Token (level: support) & `X-Internal-Token`
- **Request Body**:
```json
{
  "ticket_id": "tkt-0042",
  "resolution_note": "Refund processed to client wallet."
}
```
`resolution_note` is required (1-1000 characters); it is posted in the ticket chat, sent to the customer and stored as the audit `reason`.
- **Support** can resolve only a ticket assigned to them (accept it first); otherwise `403 insufficient_role`.
- **Audit**: `admin_audit` `ticket.resolve` and `ShipSecurityEvent` `ADMIN_TICKET_RESOLVED`.

---

### `POST /admin/tickets/transfer`
Gives an open ticket, accepted or not, to a staff member. The caller may choose themselves.

- **Service**: `chat-service`
- **Path**: `/admin/tickets/transfer` or `/chat/admin/tickets/transfer`
- **Permissions**: Reviewer Token (level: manager) & `X-Internal-Token`
- **Request Body**: `ticket_id`, `assignee_id` (from `GET /admin/staff`), `reason` (1-1000 characters).
- **Response `200 OK`**: `{"message", "ticket", "assignee": {"id", "name", "role"}, "customer_notified"}`.
- **Errors** (`{"error": code, "code": code, "message": "..."}`): `400 invalid_ticket`, `invalid_reason`, `invalid_assignee`; `404 not_found`; `409 already_resolved`, `same_assignee`; `503` when auth-service cannot confirm the assignee.
- The customer gets a system message in the ticket chat and the same notification as for an accepted ticket. The reason is only in the audit log.
- The previous assignee's open chats are closed; reconnecting to this ticket is refused.
- **Audit**: `admin_audit` `ticket.transfer` and `ShipSecurityEvent` `ADMIN_TICKET_TRANSFERRED`.

---

### 8.1 Ticket Context Hygiene
Ticket creation validates `context_id` against strict format requirements:
- Allowed: empty string, or alphanumeric characters, hyphens, and underscores up to 64 characters (e.g. `order-1234`, `job_98712`).
- Payloads containing HTML, script tags, or oversized strings reject with:
  `400 Bad Request` (`{"error": "invalid_context_id", "code": "invalid_context_id", "message": "context_id must be empty or a valid identifier format (up to 64 alphanumeric characters, dashes, and underscores)"}`).

### 8.2 WebSocket Token Security
Reviewer WebSocket upgrades (`/chat/ws`) accept credentials without exposing tokens in URL query strings:
- **Subprotocol**: `Sec-WebSocket-Protocol: kyc-console-auth, <reviewer-token>` (Recommended for console clients).
- **Header**: `Authorization: Bearer <reviewer-token>` or `X-Reviewer-Token: <reviewer-token>`.
- **Query Parameter**: `?token=<token>` remains available for backwards compatibility with legacy clients but is marked deprecated.

---

## 9. Accounts & KYB/KYE Document Review

### `GET /auth/accounts`
Lists registered accounts with filters for role (`user`, `owner`, `employee`), status (`active`, `suspended`), and keyword search.

- **Service**: `auth-service`
- **Permissions**: Reviewer Token (level: support) & `X-Internal-Token`
- `ids=a,b,c` (at most 100) returns just these accounts and ignores the filters; ids that do not exist are left out. The console names people with it.

---

### `GET /auth/accounts/{id}`
Everything auth-service keeps about one account, except secrets: the directory fields, `phone`, `saved_addresses`, `frequent_addresses`, `email_verified`, `two_factor_enabled`, `sign_in_methods`, `devices` (platform, language, last seen; never the push token), `delete_after`, `documents` (the names of those uploaded: `id_front`, `id_back`, `selfie`, `business_proof`), `review` (who decided last, when, and the rejection reason), and `hidden`.

- **Service**: `auth-service`
- **Permissions**: Reviewer Token (level: support) & `X-Internal-Token`
- **Links**: an owner has `people`, their employees; an employee has `company`, their owner. Both are directory items with a `role`.
- Without `contact.view` the phone is masked and the addresses are left out. The document pictures come from `/auth/reviewer/user-documents`, which takes `documents.view` and records the opening.
- **Errors**: `404` `user not found`.
- **Audit**: `account.view`, `ACCOUNT_VIEWED`.

---

### `GET /admin/accounts/{id}`
What the account does: `jobs` by its part in them (`customer`, `courier`, `owner`, each `{"total", "by_status"}`), `ratings` (`average`, `count`, the latest 20), `services` (the first 20) and `service_count`, `subscription`, `wallet`, `payouts` (the latest 20, accounts masked for every level), and `hidden`.

- **Service**: `user-service` (also `GET /users/admin/accounts/{id}`)
- **Permissions**: Reviewer Token (level: support) & `X-Internal-Token`. `jobs`, `services` and `subscription` take their own view permission; `wallet` and `payouts` take `money.view`.
- An id that does not exist gets an empty answer.
- **Audit**: `ShipSecurityEvent` `ADMIN_ACCOUNT_ACTIVITY_VIEWED` only.

---

### `POST /auth/accounts/suspend`
Suspends an account, terminating active JWT sessions and dispatching push/in-app alert.

- **Service**: `auth-service`
- **Permissions**: Reviewer Token (level: manager) & `X-Internal-Token`
- **Request Body**:
```json
{
  "user_id": "usr-101",
  "reason": "Repeated non-delivery complaints and uncollected COD balances."
}
```

**Audit**: `admin_audit` `account.suspend` and `ShipSecurityEvent` `ACCOUNT_SUSPENDED` (the employee `audit_log` entry `ACCOUNT_SUSPENDED` is still written too).

---

### `POST /auth/accounts/reactivate`
Reactivates a suspended account.

- **Service**: `auth-service`
- **Permissions**: Reviewer Token (level: manager) & `X-Internal-Token`
- **Request Body**:
```json
{
  "user_id": "usr-101",
  "reason": "Account owner provided proof of identity and settled pending balance."
}
```

**Audit**: `admin_audit` `account.reactivate` and `ShipSecurityEvent` `ACCOUNT_REACTIVATED` (plus the employee `audit_log` entry).

---

### `POST /auth/reviewer/user-documents`
Retrieves pre-signed secure URLs to inspect encrypted KYB/KYE identity documents. The audit reason is provided via the POST JSON body to prevent URL leakage in proxy access logs (GET with query params remains supported during transition).

- **Service**: `auth-service`
- **Permissions**: Reviewer Token (level: manager) & `X-Internal-Token`
- **Request Body**:
```json
{
  "user_id": "usr-101",
  "reason": "Reviewing commercial register and national ID for KYB tier 2 verification"
}
```

**Response `200 OK`**:
```json
{
  "user_id": "usr-101",
  "email": "owner@example.com",
  "username": "owner101",
  "role": "owner",
  "kyc_status": "pending_super_admin_approval",
  "id_front_url": "<signed short-lived URL for GET /auth/documents/view>",
  "id_back_url": "<signed short-lived URL for GET /auth/documents/view>",
  "selfie_url": "<signed short-lived URL for GET /auth/documents/view>",
  "business_proof_url": "<signed short-lived URL for GET /auth/documents/view>"
}
```
URLs are signed and short-lived; a document that cannot be signed is reported in `document_errors` instead.

**Audit**: `admin_audit` `user_documents.view` (with the reason), `ShipSecurityEvent` `USER_DOCUMENTS_RETRIEVED` and one `DOCUMENT_VIEWED` per signed document. Opening a signed URL (`GET /auth/documents/view`) writes `document.view`.

---

## 10. Audit Log Viewer

### 10.1 Where records are stored
Every reviewer mutation and every unmasked view writes one record to the **owning service's own** `admin_audit` collection (no service reads another service's database). The record is written after the action succeeded; if the write fails the action is not undone, and the service logs the failure and ships an `ADMIN_AUDIT_WRITE_FAILED` security event. The existing `ShipSecurityEvent` calls are unchanged and still go to the log stream.

| Field | Meaning |
| :--- | :--- |
| `id` | Random record id. |
| `source` | Owning service: `auth-service`, `user-service`, `chat-service`, `notification-service`, `api-gateway`. |
| `actor_id` | Reviewer id returned by `/auth/reviewer/verify`. |
| `action` | One of the action names below. |
| `target_type`, `target_id` | The entity acted on (`job`, `service`, `subscription`, `payout`, `ticket`, `notification_send`, `version_policy`, `user`, `document`, `reviewer`). |
| `reason` | The reviewer's reason, when the endpoint takes one. |
| `details` | Short extra context (e.g. `decision=refund_to_customer`, `tenant=...`). |
| `request_id` | The caller's `X-Request-ID` when it matches `[A-Za-z0-9._-]{1,64}`, else a generated id. |
| `created_at` | UTC time the record was written. |

**Action names** (one scheme: `<resource>.<verb>`, lower snake case):

| Action | Service | Written by |
| :--- | :--- | :--- |
| `job.search` | user-service | `GET /admin/jobs` when the page returns at least one recipient phone (masked; `details` lists those job ids) |
| `job.view` | user-service | `GET /admin/jobs/{id}` |
| `job.phone_reveal` | user-service | `POST /admin/jobs/{id}/reveal-phones` |
| `job.cancel` | user-service | `POST /admin/jobs/{id}/cancel` |
| `job.complete_stuck_cod` | user-service | `POST /admin/jobs/{id}/complete-stuck-cod` |
| `service.hide` | user-service | `POST /admin/services/{id}/hide` |
| `service.unhide` | user-service | `POST /admin/services/{id}/unhide` |
| `service.photo_remove` | user-service | `POST /admin/services/{id}/photo/remove` |
| `subscription.activate` | user-service | `POST /admin/subscriptions/activate` |
| `subscription.revoke` | user-service | `POST /admin/subscriptions/revoke` |
| `payout.reject` | user-service | `POST /admin/payouts/reject` |
| `payout.account_reveal` | user-service | `POST /admin/payouts/reveal-account` |
| `reconciliation.resolve` | user-service | `POST /admin/reconciliation/resolve` |
| `ticket.accept` | chat-service | `POST /admin/tickets/accept` |
| `ticket.resolve` | chat-service | `POST /admin/tickets/resolve` |
| `ticket.transfer` | chat-service | `POST /admin/tickets/transfer` |
| `notification.send` | notification-service | `POST /admin/notifications/send` (real and test sends; dry runs write nothing) |
| `version.update` | api-gateway | `PUT`/`POST /admin/version` |
| `kyc.review` | auth-service | `POST /auth/kyb-kye/review` |
| `account.suspend` | auth-service | `POST /auth/accounts/suspend` |
| `account.reactivate` | auth-service | `POST /auth/accounts/reactivate` |
| `account.view` | auth-service | `GET /auth/accounts/{id}` |
| `user_documents.view` | auth-service | `POST`/`GET /auth/reviewer/user-documents` |
| `document.view` | auth-service | `GET /auth/documents/view` |
| `team.add` | auth-service | `POST /admin/team` |
| `team.role_change` | auth-service | `POST /admin/team/{id}/role` |
| `team.stop` | auth-service | `POST /admin/team/{id}/stop` |
| `team.token_renew` | auth-service | `POST /admin/team/{id}/token` |
| `team.app_register` | auth-service | `POST /admin/team/{id}/register` |
| `role.add` | auth-service | `POST /admin/roles` |
| `role.change` | auth-service | `POST /admin/roles/{id}` |
| `role.delete` | auth-service | `POST /admin/roles/{id}/delete` |
| `approval.request` | auth-service | `POST /admin/approvals`, or an admin action that takes two admins |
| `approval.approve` | auth-service | `POST /admin/approvals/{id}/approve`, or the second admin's action |
| `approval.reject` | auth-service | `POST /admin/approvals/{id}/reject` |
| `approval.cancel` | auth-service | `POST /admin/approvals/{id}/cancel` |

Records written before this change are not migrated: earlier KYC reviews and suspensions remain in auth-service's employee `audit_log` (served by `/auth/audit-log`) and in the security event log stream.

### 10.2 Per-service source endpoints (internal)
`GET /users/internal/admin-audit`, `GET /chat/internal/admin-audit`, `GET /notifications/internal/admin-audit` and the gateway's `GET /admin/internal/audit` (which, like `/admin/version`, also requires an internal-CA client certificate) return `{"entries": [...], "total": N}` for one service. They require `X-Internal-Token` only (auth-service has already authenticated the reviewer) and accept `actor_id` (repeatable: any of them), `action`, `target_id`, `from`, `to` (RFC 3339) and `limit` (1-1000, default 100). Only auth-service calls them.

### `GET /admin/audit`
Merges the records of all five services, newest first (`created_at`, then `id`).

- **Service**: `auth-service` (also `GET /auth/admin/audit`)
- **Permissions**: Reviewer Token (level: support) & `X-Internal-Token`
- **Scope**: `support` and custom roles see only their own records, `manager` also those of support and custom roles (by their current level), `admin` everyone's. Filtering by an actor outside the scope answers `403 insufficient_role`.
- **Query Parameters**:
  - `actor_id` (string; aliases `actor`, `reviewer_id`, `employee_id`): Filter by reviewer id.
  - `action` (string): Exact action name from the table above.
  - `target_id` (string; aliases `target`, `user_id`, `tenant_id`): Filter by target id.
  - `from` / `start_date`, `to` / `end_date` (RFC 3339 or `YYYY-MM-DD`), or `date` (`YYYY-MM-DD`, that whole UTC day).
  - `page` (int, default 1) and `limit` (int, default 20, max 100). `page * limit` must be at most 1000, else `400`.
- **Fan-out**: auth-service reads its own collection and calls the four internal endpoints in parallel, each with a 3 second timeout, asking each for its newest `page * limit` matches. A source that errors, answers non-200 or times out is reported as `"unavailable"` in `sources`; the response is still `200` with the other sources' records, and `total` counts only the sources that answered.

**Response `200 OK`**:
```json
{
  "entries": [
    {
      "id": "6f1c2a9e0b7d4c3a8e5f1b2c",
      "source": "user-service",
      "actor_id": "rev-sarah-1",
      "action": "job.cancel",
      "target_type": "job",
      "target_id": "job-8812",
      "reason": "Courier vehicle broke down",
      "details": "owner=tenant-55",
      "request_id": "c0ffee12ab34",
      "created_at": "2026-10-29T08:30:15Z"
    }
  ],
  "total": 1,
  "page": 1,
  "limit": 20,
  "sources": {
    "auth-service": "ok",
    "user-service": "ok",
    "chat-service": "ok",
    "notification-service": "unavailable",
    "api-gateway": "ok"
  }
}
```

---

## 11. Platform Version Policy

### `GET /admin/version`
Returns the active minimum supported version, latest release version, and download URL enforced by `api-gateway`. Data is persisted in MongoDB (`gateway_db.platform_versions`). `download_url` reaches only old apps that send no `X-App-Client`: the three current apps always get the link of their own APK (`DownloadURLFor`, ADR-0018).

- **Service**: `api-gateway`
- **Permissions**: Reviewer Token (level: admin) & `X-Internal-Token`
- **Reachability**: internal network only, enforced three ways. (1) The gateway answers `403` (`internal client certificate required`) unless the TLS connection presented a client certificate signed by the internal CA (`TLS_CA_PATH`); the console and auth-service present theirs, the edge Caddy hop and internet clients do not. (2) The production edge answers `404` for `/admin`, `/admin/*` and `/api/v1/admin/*` on `api.logiclinkeg.tech` (staging blocks `/admin`, `/admin/*`). (3) There is no `/api/v1/admin/version` alias: the gateway's own mux handlers do not go through the proxy's `X-Internal-Token` strip. The console calls `${GATEWAY_INTERNAL_URL}/admin/version` (`https://api-gateway:${API_GATEWAY_PORT}` on saas-net, SNI `api-gateway`, which gets the gateway's internal certificate).
- **Response `200 OK`**:
```json
{
  "id": "global",
  "latest_version": "1.5.2",
  "minimum_supported_version": "1.4.0",
  "enforce_minimum_version": false,
  "download_url": "https://github.com/omarmaarouf18/quick-delivery-mobile/releases/latest/download/app-release.apk",
  "revision": 7,
  "updated_at": "2026-10-29T08:30:15Z"
}
```

---

### `PUT /admin/version` (also `POST`)
Updates the mobile client version policy. `reason` is required (1-1000 characters). Fields left empty keep their current value; `enforce_minimum_version` is changed only when present. Turning enforcement on, or raising the minimum while it is on, waits for [a second admin](#15-approval-requests). Both versions must be semver; `download_url` must be an `https` URL on `github.com` or `play.google.com` (SEC-02).

- **Service**: `api-gateway`
- **Permissions**: Reviewer Token (level: admin) & `X-Internal-Token`
- **Request Body**:
```json
{
  "minimum_supported_version": "1.5.0",
  "latest_version": "1.5.2",
  "download_url": "https://github.com/omarmaarouf18/quick-delivery-mobile/releases/latest/download/app-release.apk",
  "reason": "Deprecating API v1 endpoints; requiring security patch in v1.5.0"
}
```

**Response `200 OK`**:
```json
{
  "message": "version configuration updated successfully",
  "config": {
    "id": "global",
    "latest_version": "1.5.2",
    "minimum_supported_version": "1.5.0",
    "enforce_minimum_version": false,
    "download_url": "https://github.com/omarmaarouf18/quick-delivery-mobile/releases/latest/download/app-release.apk",
    "revision": 8,
    "updated_at": "2026-10-29T09:00:00Z"
  }
}
```

**Audit**: `admin_audit` `version.update` (target `version_policy` / `global`, in `gateway_db.admin_audit`) and `ShipSecurityEvent` `ADMIN_VERSION_CONFIG_CHANGED`.
**Errors** (`{"error": ...}`):
- `400`: `reason is required (1-1000 characters)`, `invalid JSON body`, `invalid download_url: ...`, `invalid latest_version: ...` / `invalid minimum_supported_version: ...`.
- `401`: missing/invalid internal or reviewer token; `429` when auth-service rate-limits the reviewer.
- `403`: no internal client certificate (see Reachability).
- `503`: the MongoDB write failed; nothing was saved (section 11.1).

*(Note: Legacy script automation endpoint `PUT /api/v1/admin/version-config` authenticated via `X-Admin-Token` remains active).*

### 11.1 Storage and failure behaviour
- With `MONGO_URI` set, the gateway connects to MongoDB, pings it and seeds `platform_versions` at startup. If any of that fails it **refuses to start** (`[GATEWAY] FATAL: refusing to start: version store unavailable ...`), except with `APP_ENV=local` or `APP_ENV=test`, where it logs a loud `WARNING ... falling back to IN-MEMORY stores` and keeps running in memory (version changes and gateway admin audit records are then lost on restart). Without `MONGO_URI` both stores are in memory.
- A version update whose MongoDB write fails answers `503` (`code: service_unavailable`) on both `PUT /admin/version` and `PUT /api/v1/admin/version-config`. The new policy is not cached, so the gateway never reports or serves an unsaved change.

---

## 12. Admin Announcements & Broadcast Notifications

### `POST /admin/notifications/send`
Dispatches administrative announcements to users across in-app message lists and Firebase Cloud Messaging (FCM) push notifications.

- **Service**: `notification-service`
- **Permissions**: Reviewer Token (level: manager) & `X-Internal-Token`
- **Audience**: a manager can send to one `user` or `tenant`. `role` and `everyone` need `admin`, dry runs included; a send with `test_user_id` reaches one user and stays open to managers.
- **Rate Limit**: 5 sends per hour per reviewer.
- **Request Body Schema**:
```json
{
  "reason": "Emergency platform maintenance notification",
  "audience": {
    "kind": "role",
    "role": "customers"
  },
  "title": {
    "en": "Scheduled System Maintenance",
    "ar": "صيانة مجدولة للنظام"
  },
  "body": {
    "en": "Our services will undergo scheduled maintenance tonight at 2:00 AM.",
    "ar": "ستخضع خدماتنا لصيانة مجدولة الليلة في تمام الساعة 2:00 صباحاً."
  },
  "deep_link": "/plan",
  "dry_run": false,
  "confirm_audience_size": 0,
  "test_user_id": "",
  "idempotency_key": "announce-20261029-01"
}
```

**Fields**:
- `reason` (string, required): 1–1000 characters.
- `audience` (object, required):
  - `kind`: `"user"` (single user), `"role"` (`"customers"`, `"owners"`, `"couriers"`), `"tenant"` (tenant owner + couriers), or `"everyone"`.
  - `user_id` / `email` / `phone`: Required when `kind == "user"`.
  - `role`: Required when `kind == "role"`.
  - `tenant_id`: Required when `kind == "tenant"`.
- `title` (object, required): Both `en` and `ar` strings required (max 120 chars each).
- `body` (object, required): Both `en` and `ar` strings required (max 1000 chars each).
- `deep_link` (string, optional): Internal mobile app navigation route. Free external URLs are rejected. Allowed route prefixes:
  - `/orders/{id}` or `/jobs/{id}`
  - `/plan`
  - `/verification` or `/kyc`
  - `/tickets/{id}`
- `dry_run` (bool, default `false`): When `true`, resolves audience size without creating a send job or dispatching messages.
- `confirm_audience_size` (int, optional): When `kind == "everyone"` or resolved audience size is $\ge 1,000$, this field is mandatory and must match the exact resolved count.
- `approval_id` (string, optional): The other admin's request this send approves. A send to `everyone` waits for [a second admin](#15-approval-requests); dry runs and test sends do not.
- `test_user_id` (string, optional): "Send test to me" mode. Dispatches the notification solely to the specified user ID to preview formatting before full broadcast.
- `idempotency_key` (string, optional): Deduplicates accidental double-clicks. Replays return the existing job.

**Response `202 Accepted`** (Queued for background fan-out):
```json
{
  "job_id": "send-1793255745373574323",
  "status": "queued",
  "audience_size": 450,
  "message": "admin notification queued for delivery"
}
```

**Response `200 OK`** (Dry Run):
```json
{
  "dry_run": true,
  "audience_size": 450,
  "audience": {
    "kind": "role",
    "role": "customers"
  }
}
```

**Response `200 OK`** (idempotent replay: an earlier send used the same `idempotency_key`): `{"job_id", "status", "audience_size", "message": "idempotent replay of existing send job", "send": {...}}`. No new send and no new audit record.

**Audit**: real and test sends write `admin_audit` `notification.send` (target `notification_send` / `job_id`, with the reason and `audience=<kind> size=<n> test=<bool>` in `details`) and `ShipSecurityEvent` `ADMIN_NOTIFICATION_SENT`. Dry runs write neither.

**Error Codes**:
- `invalid_reason` (`400`): Reason missing or >1000 characters.
- `invalid_title` (`400`): Missing or oversized Arabic or English title.
- `invalid_body` (`400`): Missing or oversized Arabic or English body.
- `invalid_deep_link` (`400`): Deep link does not match allowed internal routes.
- `invalid_audience` (`400`): `audience.kind` is not `user`, `role`, `tenant` or `everyone`.
- `confirmation_required` (`400`): `confirm_audience_size` missing or does not match audience total (not required for test sends).
- `rate_limit_exceeded` (`429`): Operator exceeded 5 sends/hour budget.

---

### `GET /admin/notifications/sends`
Lists previous administrative notification send jobs with status and delivery counters.

- **Service**: `notification-service`
- **Permissions**: Reviewer Token (level: manager) & `X-Internal-Token`
- **Query Parameters**:
  - `page` (int, default: 1): Page number.
  - `limit` (int, default: 20): Results per page.

**Response `200 OK`**:
```json
{
  "sends": [
    {
      "id": "send-1793255745373574323",
      "created_at": "2026-10-29T09:35:45Z",
      "reviewer_id": "rev-sarah-1",
      "reason": "Emergency platform maintenance notification",
      "audience": {
        "kind": "role",
        "role": "customers"
      },
      "audience_size": 450,
      "status": "completed",
      "sent_count": 450,
      "failed_count": 0,
      "is_test_send": false,
      "deep_link": "/plan"
    }
  ],
  "total": 1,
  "page": 1,
  "limit": 20
}
```

---

### `GET /admin/notifications/sends/{id}`
Returns the granular delivery status and counters of an individual send job.

- **Service**: `notification-service`
- **Permissions**: Reviewer Token (level: manager) & `X-Internal-Token`

---

## 13. Mobile Companion App Contract (`admin_announcement`)

This section specifies the frontend contract for the Flutter client application to consume notifications produced by the admin announcements system.

### 13.1 Notification Item Model
Admin announcements are delivered with:
- `type`: `"admin_announcement"`
- `event_type`: `"admin_announcement"`
- `params`:
  - `title_en`: English title
  - `body_en`: English message body
  - `title_ar`: Arabic title
  - `body_ar`: Arabic message body
  - `deep_link`: Optional internal route string (e.g. `"/plan"`, `"/orders/ord-123"`)

### 13.2 Visual & Rendering Requirements
1. **Iconography**:
   - The notification list item MUST display a dedicated megaphone / broadcast announcement badge (e.g. `Icons.campaign_outlined` or `Icons.announcement_outlined`) distinct from transactional job alerts.
2. **Localization**:
   - The app must read the device's active locale.
   - For `ar` or `ar_EG`, render `params["title_ar"]` and `params["body_ar"]` with RTL alignment.
   - For any other locale, render `params["title_en"]` and `params["body_en"]`.
3. **Deep Link Navigation**:
   - When tapped, if `params["deep_link"]` is present:
     - `/plan` $\rightarrow$ Navigates to Subscription Plans page.
     - `/verification` $\rightarrow$ Navigates to KYC / Business Verification submission screen.
     - `/orders/{id}` or `/jobs/{id}` $\rightarrow$ Opens Order Details screen for `{id}`.
     - `/tickets/{id}` $\rightarrow$ Opens Support Ticket chat screen for `{id}`.
   - If `deep_link` is absent or empty, tapping marks the notification as read and expands or displays the full announcement text in a bottom sheet dialog.

---

## 14. Console Team

Admins add console staff, change their level, stop them and renew their tokens (ADR-0033). auth-service owns the data and checks every request against it, so a change applies to the member's next request.

- **Service**: `auth-service`
- **Permissions**: Reviewer Token (level: admin) & `X-Internal-Token`
- **Authenticator app**: a new token comes with the secret of an authenticator app. The member scans it and sends the code that the app shows; the admin enters it (`/register`), and only then can the member sign in.
- **Tokens** work for 90 days from `token_issued_at`. A token from before this rule starts its 90 days at its first use. The response that creates a token is the only place it ever appears.
- **Admin access is given on the server only**: adding an admin, promoting to `admin`, and renewing the token or registering the app of any admin, one's own included, answer `403 admin_server_only`, whoever asks and whatever was approved. `onboard-reviewer` does these.
- **One admin always remains**: admins cannot stop themselves or change their own level (`409 own_account`), and a change that would still leave no working admin is undone (`409 last_admin`).
- A level change, a stop and a renewal also close the member's open chats.
- **Errors** are `{"error": code, "code": code, "message": "..."}`.

### `GET /admin/staff`
`{"staff": [{"id", "name", "role"}]}`: the staff who can sign in now and answer tickets, ordered by id, for choosing who a ticket goes to. **Permissions**: level manager. chat-service calls it with the caller's token and may present its certificate instead of `X-Internal-Token`.

### `GET /admin/team`
`{"team": [member], "total": N}`, ordered by id. A member has `id`, `name`, `role`, `access` (`active`, `expired`, `unregistered` or `stopped`), `app` (`registered`; `waiting` for its first code; `none` for a token from before sign-in codes) and, when known, `last_sign_in_at`, `custom_role_id` and `role_name` (custom roles), `created_at`, `created_by`, `token_issued_at`, `token_expires_at`, `stopped_at`, `stopped_by`.

### `POST /admin/team`
- **Request Body**: `id` (3 to 40 lowercase letters, digits, `-` or `_`), `name` (1-80 characters), `role` (`support`, `manager` or `custom` with `custom_role_id`), `reason` (1-1000 characters).
- **Response `201 Created`**: `{"member": member, "token": "...", "app_key": "...", "app_qr": "data:image/png;base64,..."}`. `app_qr` is the QR code to scan, `app_key` the same secret for typing in. `Cache-Control: no-store`.
- **Errors**: `400 invalid_id`, `invalid_name`, `invalid_role`, `invalid_reason`; `403 admin_server_only`; `404 role_not_found`; `409 id_taken`.
- **Audit**: `team.add`, `REVIEWER_ADDED`.

### `POST /admin/team/{id}/role`
- **Request Body**: `role` (`support`, `manager` or `custom` with `custom_role_id`), `reason`. **Response `200 OK`**: `{"member": member}`.
- **Errors**: `400 invalid_role`, `invalid_reason`; `403 admin_server_only`; `404 not_found`, `role_not_found`; `409 same_level`, `own_account`, `last_admin`.
- **Audit**: `team.role_change`, `REVIEWER_ROLE_CHANGED`.

### `POST /admin/team/{id}/stop`
- **Request Body**: `reason`. **Response `200 OK`**: `{"member": member}`.
- **Errors**: `400 invalid_reason`; `404 not_found`; `409 already_stopped`, `own_account`, `last_admin`.
- **Audit**: `team.stop`, `REVIEWER_STOPPED`.

### `POST /admin/team/{id}/token`
Replaces the token and the app secret; the old token, app and sessions stop working. For a stopped member this ends the stop. Not for admins.
- **Request Body**: `reason`. **Response `200 OK`**: as for `POST /admin/team`.
- **Errors**: `400 invalid_reason`; `403 admin_server_only`; `404 not_found`.
- **Audit**: `team.token_renew`, `REVIEWER_TOKEN_RENEWED`.

### `POST /admin/team/{id}/register`
Registers the member's authenticator app with a code that it shows. A code may be up to about a minute old, because the member has to send it.
- **Request Body**: `code` (6 digits). No `reason`: it completes a change that had one. **Response `200 OK`**: `{"member": member}`.
- **Errors**: `403 admin_server_only`; `404 not_found`; `409 nothing_to_register`; `422 wrong_code`; `429 locked` with `retry_after` in seconds after 5 wrong codes for the member in 15 minutes.
- **Audit**: `team.app_register`, `REVIEWER_APP_REGISTERED`.

### `GET /admin/roles`
`{"roles": [role], "permissions": [rule]}`. A role has `id`, `name`, `permissions`, `members` (how many staff have it), `created_at`, `created_by`, `updated_at`, `updated_by`. A rule is `{"permission": "jobs.cancel", "level": "support", "critical": false, "needs": ["jobs.view"]}`: the lowest level that has it, whether it is kept out of every custom role, and what it is useless without.

### `POST /admin/roles` and `POST /admin/roles/{id}`
Make a role, or replace its name and permissions. A change applies to the next request of everyone who has the role.
- **Request Body**: `name` (1-60 characters), `permissions` (at least one), `reason`.
- **Response** `201 Created` / `200 OK`: `{"role": role}`.
- **Errors**: `400 invalid_name`, `invalid_reason`, `invalid_permissions` (none, unknown, repeated, critical, or without one it needs: nothing is added silently); `404 role_not_found`; `409 name_taken`.
- **Audit**: `role.add`, `role.change`, with the permissions before and after.

### `POST /admin/roles/{id}/delete`
- **Request Body**: `reason`. **Response `200 OK`**: `{"deleted": id}`.
- **Errors**: `400 invalid_reason`; `404 role_not_found`; `409 role_in_use`.
- **Audit**: `role.delete`.

---

## 15. Approval Requests

A request is a console action that waits for someone else (ADR-0033). It expires after 7 days. auth-service stores requests in `approval_requests`.

A request has `id`, `action` (the audit name), `target_type`, `target_id`, `params` (object), `reason`, `level` (the lowest level that may decide: `manager` or `admin`), `requester_id`, `requester_name`, `status` (`pending`, `approved`, `rejected`, `cancelled` or `expired`), `created_at`, `expires_at` and, once decided, `decided_by`, `decision_note`, `decided_at`.

- **Permissions**: `X-Internal-Token` and a Reviewer Token of the level given with each endpoint.
- **Errors** are `{"error": code, "code": code, "message": "..."}`.

### 15.1 Support asks management
A manager approves by carrying the action out through its own endpoint, with their own token, and then marking the request approved. Approving grants the requester nothing.

### `GET /admin/approvals`
**Level**: support. **Query**: `status`, `page`, `limit` (default 20, at most 100). **Response**: `{"approvals": [request], "total": N, "page": 1, "limit": 20}`, newest first. Everyone sees their own requests, managers also those at level `manager`, admins all.

### `POST /admin/approvals`
**Level**: support (custom roles: `approvals.request`). Managers and admins get `409 not_needed`.
- **Request Body**: `action`, `target_id`, `params` (object, at most 16 KiB: the body the action's endpoint takes), `reason` (1-1000 characters).
- **Actions**: `account.suspend`, `account.reactivate`, `job.cancel`, `job.complete_stuck_cod`, `reconciliation.resolve`, `service.hide`, `service.unhide`, `service.photo_remove`, `subscription.activate`, `subscription.revoke`, `ticket.transfer`.
- **Response `201 Created`**: `{"approval": request}`.
- **Errors**: `400 invalid_action`, `invalid_target`, `invalid_params`, `invalid_reason`; `409 not_needed`, `already_requested`.

### `POST /admin/approvals/{id}/approve` and `POST /admin/approvals/{id}/reject`
**Level**: manager, or admin when the request's `level` is `admin`.
- **Request Body**: `note` (mandatory when rejecting, 1-1000 characters). **Response `200 OK`**: `{"approval": request}`.
- **Errors**: `400 invalid_reason`; `404 not_found`; `409 own_request`, `not_pending`, `needs_execution` (a request between admins is approved only by carrying out the action).

### `POST /admin/approvals/{id}/cancel`
**Level**: support, the requester only. **Errors**: `404 not_found`; `409 not_pending`.

### 15.2 Two admins
These wait for a second admin: a notification to `everyone` and forcing an app version. While only one admin can sign in, they need no approval.

1. The first call does nothing and answers `409 approval_required` with `request_id`. Repeating it returns the same request.
2. Another admin calls the same endpoint with the same values (`params` of the request) and `approval_id`. This uses the request up.

An `approval_id` that is unknown, used, expired, the caller's own or for other values answers `409 approval_invalid`. If the action itself then fails, it needs a new request.

### `POST /admin/approvals/guard`
**Level**: admin. Internal: the services call it with the admin's token (`reviewerauth.RequireSecondAdmin`) right before such an action. Answers `{"allowed": bool, "waiting_id": "..."}`. A service that cannot reach it refuses the action with `503`.
