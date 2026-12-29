# Quick Delivery — Complete Application Map

> [!NOTE]
> The endpoint table in Section 2 is generated from the code by `make docs`, and `make docs-check` fails when it is out of
> date. The rest of this document is hand-written: update it in the same commit as a change to what it describes.

---

## Connection Diagram

The following diagram visualizes the trust boundary and inter-service connections across the application. App traffic enters through the API Gateway, which proxies to the internal services over mTLS. In production, Caddy terminates public TLS in front of the gateway and of the staff console.

```mermaid
flowchart TD
    subgraph External Client Boundary [Internet / External Network]
        ClientApp["Browser / Mobile Client"]
    end

    subgraph Internal Network [Secure Private Network - mTLS Required]
        Gateway["api-gateway (Port: 8080)"]
        AuthService["auth-service (Port: 3002)"]
        ChatService["chat-service (Port: 3001)"]
        NotifService["notification-service (Port: 3004)"]
        UserService["user-service (Port: 3003)"]
        ReviewerApp["kyc-reviewer-console (Port: 8090 - ADR-0021 / ADR-0022 / ADR-0023)"]
        SharedInfra["shared/infra (Compile-Time Only)"]
    end

    %% External Connections
    ClientApp -- "External HTTPS (TLS)" --> Gateway

    %% Proxy Routes
    Gateway -- "Forwarded HTTPS (mTLS)" --> AuthService
    Gateway -- "Forwarded HTTPS (mTLS)" --> UserService
    Gateway -- "Forwarded HTTPS / WS (mTLS)" --> ChatService
    Gateway -- "Forwarded HTTPS / SSE (mTLS)" --> NotifService

    %% Inter-service HTTP Calls
    ChatService -- "GET /auth/user (mTLS)" --> AuthService
    ChatService -- "GET /users/jobs/get (mTLS)" --> UserService
    NotifService -- "GET /auth/user (mTLS)" --> AuthService
    UserService -- "GET /auth/user (mTLS)" --> AuthService
    UserService -- "POST /chat/internal/broadcast-location (mTLS)" --> ChatService
    UserService -- "POST /notifications/send & broadcast (mTLS)" --> NotifService
    AuthService -- "POST /notifications/send (mTLS)" --> NotifService
    AuthService -- "Account erase & admin audit (mTLS)" --> UserService
    AuthService -- "Account erase & admin audit (mTLS)" --> ChatService
    AuthService -- "Account erase & admin audit (mTLS)" --> NotifService
    AuthService -- "Admin audit (mTLS)" --> Gateway
    ChatService -- "POST /notifications/send (mTLS)" --> NotifService
    ReviewerApp -- "Forwarded mTLS / KYC Reviews & Accounts" --> AuthService
    ReviewerApp -- "Forwarded mTLS / Disputes & Subscriptions" --> UserService
    ReviewerApp -- "Forwarded mTLS / Support Tickets" --> ChatService
    ReviewerApp -- "Forwarded mTLS / Announcements" --> NotifService
    ReviewerApp -- "Forwarded mTLS / App Versions" --> Gateway

    %% Styling and Legend
    style ClientApp fill:#f9f,stroke:#333,stroke-width:2px
    style Gateway fill:#bbf,stroke:#333,stroke-width:2px
    style SharedInfra fill:#eee,stroke:#999,stroke-dasharray: 5 5

    classDef default fill:#fff,stroke:#333,stroke-width:1px;
```

---

## Section 1: Service Inventory

The platform is comprised of **5 microservices** and **1 compile-time shared package**. Below is the detailed inventory of each component, its database ownership, port mappings, and HTTP routing policies.

### 1. `api-gateway` (Port: `8080`)
* **Core Responsibility**: The reverse proxy and routing edge for all app traffic. Serves HTTPS (behind Caddy in production), enforces edge rate limiting via Redis, enforces minimum client version gating (`VersionGate` middleware), rewrites request paths, and strips unsafe incoming headers.
* **Database & Collections**: MongoDB (`gateway_db`: `platform_versions` for the ADR-0018 client version gate, and `admin_audit`; in-memory fallback in local/test mode). Maintains edge rate limit buckets inside Redis.
* **Security & TLS Policy**: 
  * Inbound: Serves public traffic over HTTPS (`http.ListenAndServeTLS` using `EXTERNAL_TLS_CERT_PATH` and `EXTERNAL_TLS_KEY_PATH`).
  * Outbound: Calls downstream services using mTLS (`tlsutil.LoadClientTLSConfig`).
* **Header Handling**: 
  * Strips/deletes incoming `X-Internal-Token` headers from callers.
  * Overwrites `X-Forwarded-For` with the caller’s remote address, unless the caller is a trusted proxy (`TRUSTED_PROXY_IPS`), whose value is kept.
  * Injects `X-Gateway-Secret` to authenticate gateway-proxied requests.
* **Outbound HTTP Calls**:
  * `auth-service`: Matches prefix `/api/v1/auth/` and forwards to `https://auth-service:3002`.
  * `user-service`: Matches prefix `/api/v1/users/` and forwards to `https://user-service:3003`.
  * `chat-service`: Matches prefix `/api/v1/chat/` and forwards to `https://chat-service:3001`.
  * `notification-service`: Matches prefix `/api/v1/notifications/` and forwards to `https://notification-service:3004`.

### 2. `auth-service` (Port: `3002`)
* **Core Responsibility**: Manages user profiles, credentials, 2FA OTP codes, employee activations, session verification, and audit logs.
* **Database & Collections**: MongoDB (`auth_db`):
  * `users`: Stores emails, role types, hashed passwords (bcrypt), KYC states, suspension states, and OTP secrets.
  * `audit_log`: Records simulated employee actions, reviewer suspensions/reactivations, and administrative tasks.
  * `reviewers`: Console staff, with their level, the hash of their token and the encrypted secret of their authenticator app (ADR-0033).
  * `console_logins`: Open console sessions, and the tickets between the two sign-in steps, as hashes. MongoDB deletes them when they are over.
  * `pending_signups`, `pending_email_changes`: Signups and email changes that wait for their code.
  * `restore_keys`: Keys that restore a sign-in on a new Android phone.
  * `service_state`: One document that remembers that Redis had its revocation marker (`jwt:store_generation`).
  * `admin_audit`: Console actions. The other services keep a collection of the same name.
* **Security & TLS Policy**: Internal mTLS-only server.
* **Inbound HTTP calls**:
  * `api-gateway` (public routes).
  * `kyc-reviewer-console` (calls `/auth/kyb-kye/*`, `/auth/accounts*`, `/auth/reviewer/verify`, `/auth/documents/view`).
  * `chat-service` (calls `/auth/user` to authenticate WebSockets).
  * `notification-service` (calls `/auth/user` to authenticate SSE streams).
  * `user-service` (calls `/auth/user` to verify KYC status).
* **Outbound HTTP calls**:
  * `notification-service`: `/notifications/send` for KYC/KYB/KYE review and account suspension/reactivation notifications (ADR-0021/ADR-0022).
  * `user-service`, `chat-service`, `notification-service`: `/users|chat|notifications/internal/account/erase` when a closed account is erased, and `/users|chat|notifications/internal/admin-audit` for the merged audit log (also `/admin/internal/audit` on `api-gateway`).
  * Resend (email codes), and Google and Apple when social sign-in is configured.

### 3. `chat-service` (Port: `3001`)
* **Core Responsibility**: Real-time communication server. Production runs its weft port instead (repository `omarmaarouf18/weft`, same API and database). Hosts WebSockets for active chat channels (segregated per job/ticket), manages location broadcasts, and coordinates support agent ticket assignments and ops ticket resolution.
* **Database & Collections**: MongoDB (the database named by `MONGO_INITDB_DATABASE`; `saas_platform` in production):
  * `messages`: Stores message history for channels.
  * `complaint_tickets`: Stores complaint ticket states, resolution notes, and assigned agents.
  * `support_agents`: Support agents from before the console, and their session tokens.
  * `admin_audit`: Console actions on tickets.
* **Internal Handler Architecture (`internal/handlers/`)**:
  * `chat.go`: Service routes registration, WebSocket upgrade, channel authorization, and consumer ticket submission.
  * `admin_tickets.go`: Reviewer ticket oversight, acceptance and CAS ticket resolution (`AdminListTickets`, `AdminAcceptTicket`, `AdminResolveTicket` per ADR-0023 Module B).
  * `admin_ticket_transfer.go`: Moving a ticket to another staff member (`AdminTransferTicket`).
  * `admin_audit.go`, `account_erase.go`: Internal audit list, and erasing a deleted account's chat data.
* **Security & TLS Policy**: Serves mTLS HTTPS API routes and upgrades client WebSocket connections.
* **Inbound HTTP calls**:
  * `api-gateway` (public routes).
  * `kyc-reviewer-console` (calls `/admin/tickets` and its `accept`, `resolve` and `transfer`).
  * `user-service` (calls `/chat/internal/broadcast-location`).
* **Outbound HTTP calls**:
  * `auth-service`: Queries `/auth/user?id=<user_id>` to authenticate WebSocket connections, and `/auth/reviewer/verify` to verify reviewer tokens.
  * `user-service`: Queries `GET /users/jobs/get?id=<job_id>` to resolve job owner, employee, and customer relationships for channel access control.

### 4. `notification-service` (Port: `3004`)
* **Core Responsibility**: Real-time client alerts and durable in-app notifications hub. Streams real-time popups and tenant-wide job alerts to connected web/mobile clients via Server-Sent Events (SSE), persists durable MongoDB-backed notification history with 30-day TTL retention, maintains per-recipient read and dismiss tracking across single-recipient and role-broadcast notifications (isolated per recipient rather than a single shared flag), and exposes 5 authenticated REST endpoints for history, read marking, and deletion (`GET /notifications/history`, `POST /notifications/{id}/read`, `POST /notifications/read-all`, `DELETE /notifications/{id}`, `DELETE /notifications`).
* **Database & Collections**: MongoDB (`notification_db`):
  * `notifications`: Stores persisted notification documents with compound indexes on `(tenant_id, user_id, timestamp desc)` and `(tenant_id, roles, timestamp desc)`, a 30-day TTL expiration index on `created_at` (`expireAfterSeconds = 2592000`), and per-recipient tracking arrays (`read_by`, `dismissed_by`). SSE connections are held in-memory within the active Hub.
  * `admin_notification_sends`: Announcements sent from the console.
  * `admin_audit`: Console actions.
* **Security & TLS Policy**: Serves mTLS HTTPS API routes and maintains SSE streams.
* **Inbound HTTP calls**:
  * `api-gateway` (public `/notifications/stream` routes and REST endpoints).
  * `user-service` (invokes `/notifications/broadcast/job-alert` internally).
  * `auth-service` (invokes `/notifications/send` internally for KYC/KYB/KYE review outcome notifications per ADR-0021).
  * `chat-service` (invokes `/notifications/send` for ticket updates).
  * `kyc-reviewer-console` (calls `/admin/notifications*` to send announcements).
* **Outbound HTTP calls**:
  * `auth-service`: Queries `/auth/user?id=<user_id>` to verify connecting SSE client tokens and to read users' FCM device tokens; `POST /auth/internal/device-token/unregister` (`X-Internal-Token`) removes a token FCM reports as stale from every user that holds it.
  * Google (only with an FCM service-account key): the key's `token_uri` (`oauth2.googleapis.com/token`) for an OAuth2 access token, then FCM HTTP v1 `fcm.googleapis.com/v1/projects/<project>/messages:send` (see "FCM push payload" below).

### 5. `user-service` (Port: `3003`)
* **Core Responsibility**: Manages the marketplace services directory (with spatial queries), active job lifecycles, wallets, ledgers, subscriptions, and provider ratings.
* **Database & Collections**: MongoDB (`user_db`):
  * `services`: Stores list of provider service listings with `2dsphere` coordinates.
  * `jobs`: Stores active jobs, statuses, tracking coordinates, and transaction references.
  * `wallets`: Stores tenant e-wallet balances (`total_balance`, `withdrawable_balance`).
  * `transaction_ledger`: Stores accounting journal entries for auditability.
  * `subscriptions`: Stores tenant subscription statuses and plans.
  * `payout_requests`: Owner payout requests.
  * `ratings`: One rating per job and rater.
  * `job_routes`, `employee_locations`: The planned route of a job, and each courier's last position.
  * `admin_audit`: Console actions.
* **Internal Handler Architecture (`internal/handlers/`)**:
  * `handlers.go`: Service receiver struct (`UserService`), constructor (`NewUserService`), route registration (`RegisterRoutes`), and cross-domain shared utility helpers (`resolveClaims`, `resolveTokenWithRole`, `writeJSON`, `generateID`, `haversineKm`, `checkKYC`, `verifyEmployeeAssignment`, `requireTier`).
  * `services_handlers.go`: Service catalogue management and platform configuration (`ListServices`, `CreateService`, `UpdateService`, `GetPlatformConfig`).
  * `jobs_handlers.go`: Booking, its input validation and escrow lock (`TrackJob`).
  * `jobs_read_handlers.go`: Job detail and lists, and the per-role DTO helpers (`GetJob`, `GetOwnerJobs`, `GetCustomerJobs`).
  * `jobs_dispatch_handlers.go`: Cascade dispatch, offer acceptance/decline and pickup (`AcceptJobOffer`, `DeclineJobOffer`, `PickupJob`).
  * `jobs_location_handlers.go`: Live job and courier location, available couriers (`UpdateJobLocation`, `UpdateEmployeeLocation`, `GetAvailableEmployees`).
  * `jobs_negotiation_handlers.go`: Price negotiation (`ProposePrice`, `RespondPrice`).
  * `jobs_settlement_handlers.go`: Completion and escrow settlement (`CompleteJob`).
  * `jobs_cancellation_handlers.go`: Cancellation and courier cancellation requests (`CancelJob`, `RequestCancellation`, `RespondCancellation`).
  * `jobs_notifications.go`: Job notifications sent to notification-service.
  * `wallet_handlers.go`: Tenant balance, ledger audit trails, deposit bypass, and payout requests (`GetWallet`, `WalletDeposit`, `GetLedger`, `RequestPayout`, `GetPayoutRequests`).
  * `subscription_handlers.go`: Tenant subscription tier status and upgrade requests (`Subscription`).
  * `admin_subscription_handlers.go`: Reviewer subscription oversight, manual activation, and revocation (`AdminListSubscriptions`, `AdminActivateSubscription`, `AdminRevokeSubscription` per ADR-0023 Module A).
  * `ratings_handlers.go`: Blind rating submissions and aggregated score lookups (`RateJob`, `GetRatings`).
  * `reconciliation_handlers.go`: Disputed escrow reconciliation queue and resolution (`GetReconciliationQueue`, `ResolveReconciliation`, `AdminListReconciliationQueue`, `AdminResolveReconciliation` per ADR-0023 Module 1.1).
  * `quote_handlers.go`, `trip_pricing.go`, `job_route.go`: Trip quote, distance pricing and the stored route.
  * `geo_handlers.go`: Address search, place details and pin-to-address.
  * `owner_standing.go`: Whether the owner may take bookings.
  * `admin_overview_handlers.go`, `admin_jobs_handlers.go`, `admin_services_handlers.go`, `admin_payout_handlers.go`, `admin_mask.go`, `admin_audit.go`: Console overview, jobs, services and payouts, masking of personal data, and the audit log.
  * `account_erase_handlers.go`, `client_errors.go`, `app_version.go`, `notify_l10n.go`: Erasing a deleted account, app error reports, app version checks, and notification parameters.
* **Security & TLS Policy**: Internal mTLS-only server.
* **Inbound HTTP calls**:
  * `api-gateway` (public routes).
  * `kyc-reviewer-console` (calls `/admin/overview`, `/admin/jobs*`, `/admin/services*`, `/admin/payouts*`, `/admin/reconciliation/*` and `/admin/subscriptions*`).
  * `chat-service` (queries `/users/jobs/get?id=<job_id>`).
* **Outbound HTTP calls**:
  * `auth-service`: Queries `/auth/user?id=<owner_id>` to verify owner KYC status, and `/auth/reviewer/verify` to verify reviewer tokens.
  * `chat-service`: Calls `POST /chat/internal/broadcast-location` to publish live driver coordinates, and `/chat/internal/overview-stats` for the console overview.
  * `notification-service`: Dispatches real-time courier acceptance and cascade exhaustion alerts via `POST /notifications/send`, and broadcasts tenant job notifications via `POST /notifications/broadcast/job-alert`.
  * Google Places and Routes, when `GOOGLE_MAPS_SERVER_KEY` is set (ADR-0032).

### 6. `shared/infra` (Compile-time dependency)
* **Core Responsibility**: Consolidates common code dependencies (saving duplicate lines in monorepo).
* **Libraries**:
  * `jwtutil`: Validates/generates signed JWT credentials.
  * `ratelimit`: Redis-backed sliding-window rate limiters.
  * `resilience`: Circuit breakers (`gobreaker`) and retries.
  * `tlsutil`: Configures internal mTLS handshakes.
  * `handlerutil`: Ships structured logs and security events.
  * `reviewerauth`: Console staff levels.
  * `storage`: Encrypted file storage with signed URLs.
  * `passwordpolicy`, `redact`: Password rules, and hiding personal data in logs.

---

## Section 2: Complete Endpoint Table

All HTTP endpoints registered across the services are listed below, cross-referenced with their actual routing definitions.

> [!NOTE]
> **Request Parameter Naming Compatibility**: To address naming clarity issues where request fields expected signed JWT tokens rather than raw database IDs, the Go backend supports newer `_token` aliases alongside legacy parameter names (preferring `_token` if both are present).
> 
> | Legacy Field Name | New Preferred Alias | Affected Endpoints |
> |---|---|---|
> | `user_id` / `id` | `user_token` | GET /auth/user, GET /auth/user/public-profile, POST /users/jobs/track, GET /users/ratings |
> | `owner_id` | `owner_token` | POST /users/services, POST /users/jobs/track |
> | `employee_id` | `employee_token` | POST /users/jobs/track, GET /users/jobs/get |
> | `requester_id` | `requester_token` | GET /auth/audit-log, GET /auth/user/public-profile, GET /users/jobs/get, POST /users/jobs/complete, POST /users/jobs/cancel, POST /users/subscription, POST /users/jobs/location/update |
> | `tenant_id` | `tenant_token` | GET /users/wallet, POST /users/wallet/deposit, GET /users/ledger, GET /users/subscription, POST /users/subscription |
> | `rated_by` / `rated_user` | `rated_by_token` / `rated_user_token` | POST /users/jobs/rate |

<!-- GENERATED:ENDPOINTS:START -->
| Method + Path | Owning Service | Caller Permissions | Core Functionality | Read / Write Target & Downstream Actions |
| :--- | :--- | :--- | :--- | :--- |
| **`GET /`** | `api-gateway` | Public | Root index. | None. |
| **`GET /admin/version`** | `api-gateway` | Reviewer Token (level: admin) & `X-Internal-Token` | Fetches mobile client version policy for reviewer console oversight (ADR-0023). | Reads platform_versions collection in gateway database. |
| **`PUT /admin/version`** | `api-gateway` | Reviewer Token (level: admin) & `X-Internal-Token` | Updates mobile client version policy from reviewer console with mandatory audit reason (ADR-0023). | Updates platform_versions collection in gateway database. |
| **`GET /api/v1/admin/version-config`** | `api-gateway` | `X-Admin-Token` | Fetches current mobile client minimum and latest version enforcement configuration. | Reads platform_versions collection in gateway database. |
| **`PUT /api/v1/admin/version-config`** | `api-gateway` | `X-Admin-Token` | Updates mobile client minimum and latest version enforcement configuration. | Updates platform_versions collection in gateway database. |
| **`GET /health`** | `api-gateway` | Public | Public gateway health status. | None. |
| **`GET /health/internal`** | `api-gateway` | `X-Internal-Token` | Returns circuit breaker metrics. | Reads breaker memory. |
| **`GET /admin/audit`** | `auth-service` | Reviewer Token (level: support) & `X-Internal-Token` | Returns merged, paginated audit logs with actor, action, target, and date filtering (ADR-0023). | Reads `audit_log` collection. |
| **`GET /auth/accounts`** | `auth-service` | Reviewer Token (level: support) & `X-Internal-Token` | Searches and lists registered accounts with pagination, role and status filters (ADR-0022). | Reads `users` collection. |
| **`POST /auth/accounts/reactivate`** | `auth-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Reactivates a suspended user account with optional reason and dispatches notification (ADR-0022). | Updates `users` collection. Writes `audit_log`. |
| **`POST /auth/accounts/suspend`** | `auth-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Suspends a user account with mandatory reason, revoking active JWT sessions and dispatching notification (ADR-0022). | Updates `users` collection. Writes `audit_log`. Invalidates Redis JWT tokens. |
| **`GET /auth/accounts/{id}`** | `auth-service` | Reviewer Token (level: support) & `X-Internal-Token` | Everything auth-service keeps about one account except secrets, with an owner's employees or an employee's owner. Contact details need `contact.view` (ADR-0033). | Reads `users`, writes `admin_audit`. Ships security audit event. |
| **`POST /auth/accounts/{id}/reactivate`** | `auth-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Reactivates a suspended user account with optional reason and dispatches notification (ADR-0022). | Updates `users` collection. Writes `audit_log`. |
| **`POST /auth/accounts/{id}/suspend`** | `auth-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Suspends a user account with mandatory reason, revoking active JWT sessions and dispatching notification (ADR-0022). | Updates `users` collection. Writes `audit_log`. Invalidates Redis JWT tokens. |
| **`GET /auth/admin/audit`** | `auth-service` | Reviewer Token (level: support) & `X-Internal-Token` | Returns merged, paginated audit logs with actor, action, target, and date filtering (ADR-0023). | Reads `audit_log` collection. |
| **`GET /auth/audit-log`** | `auth-service` | Tenant Owner JWT | Fetches tenant security audit logs, newest first. Optional `limit` (default 50, max 200) and `cursor` (`next_cursor` of the previous page); `has_more` tells whether older entries exist. Without both, returns up to 1000 entries (installed apps). Accepts requester_id (legacy) or requester_token (preferred). | Reads `audit_logs` collection. |
| **`DELETE /auth/device-token`** | `auth-service` | Authenticated User JWT | Unregisters client push notification device token. | Updates `users` collection (`device_tokens`). |
| **`GET /auth/documents/view`** | `auth-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Validates signed URL token and streams/serves the uploaded document file. | Streams file content. |
| **`POST /auth/email-change/confirm`** | `auth-service` | Authenticated User JWT | Verifies OTP and commits updated email address to user profile, issues new JWT. | Updates `users` collection, clears pending change, issues new JWT. |
| **`POST /auth/email-change/request`** | `auth-service` | Authenticated User JWT | Initiates email change request, validates format and availability, and dispatches OTP to new email. | Writes `pending_email_changes` in `users` collection, dispatches OTP. |
| **`POST /auth/employee/toggle`** | `auth-service` | Owner JWT (KYC Approved) | Activates/deactivates employee account. | Reads `users` (owner/employee), updates `users`. |
| **`GET /auth/employees`** | `auth-service` | Owner JWT | GetEmployees returns all employees registered under the caller's tenant owner account. | Reads `users` collection by `tenant_id`. Returns JSON array of `EmployeeResponse` (`ID`, `Username`, `Email`, `IsActive`, `CreatedAt`). Rate-limited per owner ID. |
| **`POST /auth/forgot-password`** | `auth-service` | Public | Dispatches password reset OTP code if account exists. | Reads `users` collection by email, updates `otp_code` and `otp_expires_at` fields. |
| **`POST /auth/internal/audience-lookup`** | `auth-service` | `X-Internal-Token` | Resolves user IDs matching specified audience filters (user, role, tenant, everyone), filtering out suspended/inactive accounts. | Reads `users` collection. |
| **`POST /auth/internal/device-token/unregister`** | `auth-service` | `X-Internal-Token` | Removes a push device token that FCM reports as stale from every user that holds it. Idempotent. Called by `notification-service`. | Updates `users.device_tokens`. |
| **`GET /auth/internal/overview-stats`** | `auth-service` | `X-Internal-Token` | Returns counts for pending KYB/KYE, accounts created today/7d, and suspended accounts for admin console aggregation. | Reads `users` collection. |
| **`GET /auth/internal/user-by-phone`** | `auth-service` | `X-Internal-Token` | Looks up user profile by exact phone number for internal service resolution. | Reads `users` collection. |
| **`GET /auth/kyb-kye/pending`** | `auth-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Fetches pending KYB verification submissions (including username). | Reads `users` and `reviewers` collections. |
| **`POST /auth/kyb-kye/review`** | `auth-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Approves or rejects KYB submissions. | Updates `users` status. Writes `audit_logs` and `reviewers`. |
| **`POST /auth/kyb-kye/user-documents`** | `auth-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Alias for /auth/reviewer/user-documents; retrieves signed URLs for user KYC/KYE documents. | Reads `users` collection. Writes `audit_logs` (`DOCUMENT_VIEWED`, `USER_DOCUMENTS_RETRIEVED`). |
| **`POST /auth/kyb/upload`** | `auth-service` | Owner JWT | Uploads KYB verification files (ID front/back, selfie, business proof). | Writes uploaded documents to local storage. Updates `users` collection. |
| **`POST /auth/kye/upload`** | `auth-service` | Employee JWT | Uploads KYE verification files (ID front/back, selfie). | Writes uploaded documents to local storage. Updates `users` collection. |
| **`POST /auth/login`** | `auth-service` | Public (via Gateway) | Logs in user, dispatches 2FA OTP. | Reads/writes `users` collection (OTP/attempts). Writes `audit_logs`. |
| **`POST /auth/logout`** | `auth-service` | Bearer JWT | Logs out user, revokes JWT session and, when `restore_credential_id` is sent, the restore key of the device. | Writes token JTI to Redis denylist. Deletes from `restore_keys` collection. |
| **`POST /auth/refresh`** | `auth-service` | Public (via Gateway) | Refreshes active JWT sessions. | None. |
| **`POST /auth/resend-otp`** | `auth-service` | Public | ResendOTP handles resending a fresh OTP for unconfirmed accounts. | Reads `users` collection by email, updates `otp_code` and `otp_expires_at` fields. |
| **`POST /auth/reset-password`** | `auth-service` | Public | Sets a new password presenting the single-use phase-2 reset token minted by verify-code (email alone is never sufficient). | Reads `users` collection by email, verifies token digest + expiry, updates `password` hash and clears token/OTP fields. |
| **`POST /auth/reset-password/verify-code`** | `auth-service` | Public | VerifyResetCode validates a password-reset OTP code and mints a single-use phase-2 reset token (returned raw once; only its hash is stored). Issues no session. | Reads `users` collection by email, atomically consumes `otp_code`, sets `otp_verified` + `reset_token_hash`/`reset_token_expires_at`. Dual-keyed rate limiting on client IP + email. |
| **`POST /auth/restore-key/login`** | `auth-service` | Public (via Gateway), signature of a restore key | Signs the user in with a restore key, without password or 2FA code, and issues JWT. 401 `restore_key_invalid` when the key is unknown or revoked. | Takes the challenge from Redis. Reads `users`, updates `restore_keys` collection. |
| **`POST /auth/restore-key/login/options`** | `auth-service` | Public (via Gateway) | Returns the WebAuthn request options for signing in with a restore key on a new device. | Writes a single-use challenge to Redis (5 minutes). |
| **`POST /auth/restore-key/register`** | `auth-service` | Authenticated User JWT | Stores the public half of the restore key that Android made. The newest 10 keys of a user are kept. | Takes the challenge from Redis. Writes `restore_keys` collection. |
| **`POST /auth/restore-key/register/options`** | `auth-service` | Authenticated User JWT | Returns the WebAuthn creation options for an Android restore key. 503 `restore_keys_disabled` while not configured. | Writes a single-use challenge to Redis (5 minutes). |
| **`POST /auth/reviewer/user-documents`** | `auth-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Retrieves fresh signed URLs for all KYC/KYE documents for a user with mandatory audit reason in POST body. | Reads `users` collection. Writes `audit_logs` (`DOCUMENT_VIEWED`, `USER_DOCUMENTS_RETRIEVED`). |
| **`GET /auth/reviewer/verify`** | `auth-service` | Reviewer Token & `X-Internal-Token` | Verifies reviewer credentials and returns reviewer identity for inter-service ops authentication (ADR-0023). | Reads `reviewers` collection. |
| **`POST /auth/signup`** | `auth-service` | Public (via Gateway) | Registers a new tenant or user. | Writes `users` collection. Logs OTP code. |
| **`POST /auth/social/complete`** | `auth-service` | Public (via Gateway), ticket of `POST /auth/social/login` | Finishes a first sign-in with Google or Apple: a new user sends a name and a phone number, an existing one the mailed code. Issues JWT. | Writes `users` collection. Reads and deletes the ticket in Redis. |
| **`POST /auth/social/login`** | `auth-service` | Public (via Gateway), ID token of Google or Apple | Signs in with Google or Apple, without password or 2FA code, and issues JWT. Otherwise answers with a ticket: `signup_required` for a new user, who becomes a customer or (`X-App-Client: console`) an owner, `code_required` when an existing account needs a mailed code before it is linked. 403 `social_no_account` for a stranger in the staff app. 503 `social_disabled` while not configured. | Reads `users`, may add to `users.social_identities`. Writes the used token and the ticket to Redis (15 minutes). Downstream: Google/Apple public keys, Apple `/auth/token`. |
| **`DELETE /auth/user`** | `auth-service` | Authenticated User JWT + current password or a fresh Google/Apple sign-in | Closes the caller's account at once; it is erased after 30 days unless the user signs in again. An owner's staff accounts go with it. 409 `account_deletion_blocked` while there are open jobs or unsettled money. | Sets `users.delete_after`; revokes all sessions. Downstream: `POST /users/internal/account/close`. The hourly purge then deletes from `users`, `pending_email_changes` and the KYC/KYE files, calls the `account/erase` endpoints of `user-service`, `chat-service` and `notification-service`, and revokes the Apple sign-in at Apple. |
| **`GET /auth/user`** | `auth-service` | `X-Internal-Token` OR User JWT | Resolves user profile (including username) and role details. Accepts id (legacy) or user_token (preferred). | Reads `users` collection. |
| **`PATCH /auth/user`** | `auth-service` | Authenticated User JWT | Self-service profile update (username, phone, frequent_addresses, saved_addresses) with IDOR protection. | Updates `users` collection. |
| **`PUT /auth/user`** | `auth-service` | Authenticated User JWT | Self-service profile update (username, phone, frequent_addresses, saved_addresses) with IDOR protection. | Updates `users` collection. |
| **`GET /auth/user/public-profile`** | `auth-service` | User JWT | Returns only non-sensitive, public profile fields (ID and username). Accepts id (legacy) or user_token (preferred), and requester_id (legacy) or requester_token (preferred). | Reads `users` collection. |
| **`POST /auth/verify-otp`** | `auth-service` | Public (via Gateway) | Validates 2FA OTP, issues JWT. | Reads/writes `users` collection. Writes `audit_logs`. |
| **`GET GET /admin/approvals`** | `auth-service` | Reviewer Token (level: support) & `X-Internal-Token` | Lists approval requests, newest first: the caller's own, for managers also those from support, for admins all (ADR-0033). | Reads `approval_requests` collection. |
| **`GET GET /admin/login`** | `auth-service` | `X-Internal-Token` | Tells the console's sign-in page whether anyone still has a token that works without a code (ADR-0033). | Reads `reviewers` collection. |
| **`GET GET /admin/roles`** | `auth-service` | Reviewer Token (level: admin) & `X-Internal-Token` | Lists the custom console roles with how many staff have each, and every permission with the level that has it (ADR-0033). | Reads `reviewer_roles` and `reviewers` collections. |
| **`GET GET /admin/staff`** | `auth-service` | Reviewer Token (level: manager) & (`X-Internal-Token` or the chat-service certificate) | Lists the console staff who can sign in now with id, name and level, to choose who a ticket goes to. | Reads `reviewers` collection. |
| **`GET GET /admin/team`** | `auth-service` | Reviewer Token (level: admin) & `X-Internal-Token` | Lists the console staff with their level, access and token expiry, never their tokens (ADR-0033). | Reads `reviewers` collection. |
| **`GET POST /admin/approvals`** | `auth-service` | Reviewer Token (level: support) & `X-Internal-Token` | Support asks management for an action above their level. Takes a reason. | Writes `approval_requests` and `admin_audit` collections. |
| **`GET POST /admin/approvals/guard`** | `auth-service` | Reviewer Token (level: admin) & `X-Internal-Token` | Called by the services with the admin's token before an action that takes two admins: allows it, or stores it as a request. | Writes `approval_requests` and `admin_audit` collections. |
| **`GET POST /admin/approvals/{id}/approve`** | `auth-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Marks a request from support as approved, after the manager carried the action out. | Updates `approval_requests`, writes `admin_audit`. |
| **`GET POST /admin/approvals/{id}/cancel`** | `auth-service` | Reviewer Token (level: support) & `X-Internal-Token` | The requester takes a request back. | Updates `approval_requests`, writes `admin_audit`. |
| **`GET POST /admin/approvals/{id}/reject`** | `auth-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Rejects a request with a note for the requester. | Updates `approval_requests`, writes `admin_audit`. |
| **`GET POST /admin/login/code`** | `auth-service` | `X-Internal-Token` | First step of console sign-in: takes the code of an authenticator app or a backup code and gives a ticket for 5 minutes. Limits wrong tries. | Updates `reviewers`, writes `console_logins`, counts tries in Redis. |
| **`GET POST /admin/login/token`** | `auth-service` | Reviewer Token & `X-Internal-Token` | Second step of console sign-in: takes the ticket and the token of the same person and gives a session of at most 12 hours. | Updates `console_logins` and `reviewers`. |
| **`GET POST /admin/logout`** | `auth-service` | `X-Internal-Token` | Ends the console session in `X-Reviewer-Token`. | Deletes from `console_logins`. |
| **`GET POST /admin/roles`** | `auth-service` | Reviewer Token (level: admin) & `X-Internal-Token` | Makes a custom console role of picked permissions, never critical ones. Takes a reason. | Writes `reviewer_roles` and `admin_audit` collections. |
| **`GET POST /admin/roles/{id}`** | `auth-service` | Reviewer Token (level: admin) & `X-Internal-Token` | Changes the name and permissions of a custom console role. Takes a reason. | Updates `reviewer_roles`, writes `admin_audit`, publishes to `account:events`. |
| **`GET POST /admin/roles/{id}/delete`** | `auth-service` | Reviewer Token (level: admin) & `X-Internal-Token` | Deletes a custom console role that nobody has. Takes a reason. | Deletes from `reviewer_roles`, writes `admin_audit`. |
| **`GET POST /admin/team`** | `auth-service` | Reviewer Token (level: admin) & `X-Internal-Token` | Adds a support or manager staff member and returns their token and the QR code of their authenticator app once, never an admin (`onboard-reviewer` does that). Takes a reason. | Writes `reviewers` and `admin_audit` collections. |
| **`GET POST /admin/team/{id}/register`** | `auth-service` | Reviewer Token (level: admin) & `X-Internal-Token` | Registers a staff member's authenticator app with a code that it shows, after which they can sign in. Refuses an admin's. | Updates `reviewers`, writes `admin_audit`. |
| **`GET POST /admin/team/{id}/role`** | `auth-service` | Reviewer Token (level: admin) & `X-Internal-Token` | Changes the level of another staff member, never to admin. Takes a reason. | Updates `reviewers`, writes `admin_audit`, publishes to `account:events`. |
| **`GET POST /admin/team/{id}/stop`** | `auth-service` | Reviewer Token (level: admin) & `X-Internal-Token` | Ends the access of another staff member at once. Takes a reason. | Updates `reviewers`, writes `admin_audit`, publishes to `account:events`. |
| **`GET POST /admin/team/{id}/token`** | `auth-service` | Reviewer Token (level: admin) & `X-Internal-Token` | Replaces a staff member's token and authenticator app secret, returns the new ones once and ends a stop. Refuses an admin's. Takes a reason. | Updates `reviewers`, writes `admin_audit`, publishes to `account:events`. |
| **`GET /admin/tickets`** | `chat-service` | Reviewer Token (level: support) & `X-Internal-Token` | Lists all support tickets globally for ops console oversight (ADR-0023). | Reads `complaint_tickets` collection. Paginated. |
| **`POST /admin/tickets/accept`** | `chat-service` | Reviewer Token (level: support) & `X-Internal-Token` | Atomically assigns a pending ticket to a reviewer (CAS) and dispatches customer notification. | CAS updates `complaint_tickets` and dispatches notification via notification-service. |
| **`POST /admin/tickets/resolve`** | `chat-service` | Reviewer Token (level: support) & `X-Internal-Token` | Resolves support ticket globally with mandatory resolution note (ADR-0023). | CAS updates `complaint_tickets` and releases assigned agent. |
| **`POST /admin/tickets/transfer`** | `chat-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Gives an open ticket to an active staff member. Takes a reason. | CAS updates `complaint_tickets`, writes `admin_audit`, publishes to `account:events`, notifies the customer. |
| **`GET /attachments/view`** | `chat-service` | Signed URL Token with live ticket participant access | Alias for /chat/attachments/view; streams decrypted attachment file. | Reads `complaint_tickets` collection. Streams decrypted file content. |
| **`GET /chat/admin/tickets`** | `chat-service` | Reviewer Token (level: support) & `X-Internal-Token` | Lists all support tickets globally for ops console oversight (ADR-0023). | Reads `complaint_tickets` collection. Paginated. |
| **`POST /chat/admin/tickets/accept`** | `chat-service` | Reviewer Token (level: support) & `X-Internal-Token` | Atomically assigns a pending ticket to a reviewer (CAS) and dispatches customer notification. | CAS updates `complaint_tickets` and dispatches notification via notification-service. |
| **`POST /chat/admin/tickets/resolve`** | `chat-service` | Reviewer Token (level: support) & `X-Internal-Token` | Resolves support ticket globally with mandatory resolution note (ADR-0023). | CAS updates `complaint_tickets` and releases assigned agent. |
| **`POST /chat/admin/tickets/transfer`** | `chat-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Gives an open ticket to an active staff member. Takes a reason. | CAS updates `complaint_tickets`, writes `admin_audit`, publishes to `account:events`, notifies the customer. |
| **`GET /chat/attachments/view`** | `chat-service` | Signed URL Token with live ticket participant access | Validates signed token claims and re-verifies live ticket access before streaming decrypted attachment. | Reads `complaint_tickets` collection. Streams decrypted file content. |
| **`GET /chat/history`** | `chat-service` | Channel Member JWT | Retrieves channel chat history (containing sender_username point-in-time snapshot). | Reads `chat_messages` collection. Downstream: calls `user-service/users/jobs/get`. |
| **`POST /chat/internal/account/erase`** | `chat-service` | `X-Internal-Token` | Deletes the messages, support tickets and attachments of deleted accounts (step of the account purge in `auth-service`). | Deletes from `messages`, `complaint_tickets` and the attachment files. |
| **`GET /chat/internal/admin-audit`** | `chat-service` | `X-Internal-Token` | Returns this service's admin audit records with the matching total to `auth-service`, which merges them into `GET /admin/audit`. Filters: actor_id, action, target_id, from, to (RFC 3339), limit (1-1000, default 100). | Reads `admin_audit` collection. |
| **`POST /chat/internal/broadcast-location`** | `chat-service` | `X-Internal-Token` | Broadcasts driver location event. | None. |
| **`GET /chat/internal/overview-stats`** | `chat-service` | `X-Internal-Token` | Returns counts for open and assigned tickets for admin console aggregation. | Reads `complaint_tickets` collection. |
| **`POST /chat/tickets`** | `chat-service` | User JWT | Submits complaint ticket in pending status for reviewer pickup. | Writes `complaint_tickets` collection. |
| **`POST /chat/tickets/attachment`** | `chat-service` | Ticket Participant JWT OR Reviewer Token | Uploads and encrypts file attachment for support ticket chat with ticket_id form field. | Writes encrypted attachment to local storage. Persists message in `chat_messages`. Broadcasts to WebSocket channel. |
| **`GET /chat/tickets/mine`** | `chat-service` | User JWT | Lists support tickets submitted by the authenticated customer, sorted newest first. | Queries `complaint_tickets` collection by `customer_id`. Paginated. |
| **`POST /chat/tickets/{id}/attachment`** | `chat-service` | Ticket Participant JWT OR Reviewer Token | Uploads and encrypts file attachment for support ticket chat (JPEG, PNG, PDF up to 10MB). | Writes encrypted attachment to local storage. Persists message in `chat_messages`. Broadcasts to WebSocket channel. |
| **`GET /chat/ws`** | `chat-service` | User JWT OR Agent Token | WebSocket connection upgrade path. | Reads `support_agents` (for agent tokens). Downstream: calls `auth-service/auth/user`. |
| **`POST /tickets/attachment`** | `chat-service` | Ticket Participant JWT OR Reviewer Token | Alias for /chat/tickets/attachment; uploads file attachment for support ticket chat. | Writes encrypted attachment to local storage. Persists message in `chat_messages`. Broadcasts to WebSocket channel. |
| **`GET /tickets/mine`** | `chat-service` | User JWT | Lists support tickets submitted by the authenticated customer, sorted newest first. | Queries `complaint_tickets` collection by `customer_id`. Paginated. |
| **`POST /tickets/{id}/attachment`** | `chat-service` | Ticket Participant JWT OR Reviewer Token | Alias for /chat/tickets/{id}/attachment; uploads file attachment for support ticket chat. | Writes encrypted attachment to local storage. Persists message in `chat_messages`. Broadcasts to WebSocket channel. |
| **`POST /admin/notifications/send`** | `notification-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Dispatches broadcast or targeted admin announcement to users with safety validations, confirmation check, and FCM push fan-out. | Writes `admin_notification_sends`, `notifications` collections, broadcasts via SSE and pushes via FCM. |
| **`GET /admin/notifications/sends`** | `notification-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Lists admin notification send jobs with progress counters and status. | Reads `admin_notification_sends` collection. |
| **`GET /admin/notifications/sends/{id}`** | `notification-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Retrieves details of a specific admin notification send job. | Reads `admin_notification_sends` collection. |
| **`POST /notifications/admin/send`** | `notification-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Dispatches broadcast or targeted admin announcement to users with safety validations, confirmation check, and FCM push fan-out. | Writes `admin_notification_sends`, `notifications` collections, broadcasts via SSE and pushes via FCM. |
| **`GET /notifications/admin/sends`** | `notification-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Lists admin notification send jobs with progress counters and status. | Reads `admin_notification_sends` collection. |
| **`GET /notifications/admin/sends/{id}`** | `notification-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Retrieves details of a specific admin notification send job. | Reads `admin_notification_sends` collection. |
| **`POST /notifications/broadcast/job-alert`** | `notification-service` | `X-Internal-Token` | Broadcasts job alert to employees. | Dispatches message to SSE clients. |
| **`GET /notifications/history`** | `notification-service` | User JWT | Returns the authenticated user's persisted notifications, paginated. | Reads `notifications` collection. |
| **`POST /notifications/internal/account/erase`** | `notification-service` | `X-Internal-Token` | Deletes the notifications of deleted accounts (step of the account purge in `auth-service`). | Deletes from and updates `notifications`; clears contacts in `admin_notification_sends`. |
| **`GET /notifications/internal/admin-audit`** | `notification-service` | `X-Internal-Token` | Returns this service's admin audit records with the matching total to `auth-service`, which merges them into `GET /admin/audit`. Filters: actor_id, action, target_id, from, to (RFC 3339), limit (1-1000, default 100). | Reads `admin_audit` collection. |
| **`GET /notifications/internal/by-job`** | `notification-service` | `X-Internal-Token` | Returns notifications sent for a given job ID. | Reads `notifications` collection. |
| **`POST /notifications/read-all`** | `notification-service` | User JWT | Marks all notifications as read for the authenticated user. | Updates `notifications` collection. |
| **`POST /notifications/send`** | `notification-service` | `X-Internal-Token` | Sends a targeted popup alert. | Dispatches message to SSE client. |
| **`GET /notifications/stream`** | `notification-service` | User JWT | Opens SSE channel for alerts. | Downstream: calls `auth-service/auth/user`. |
| **`DELETE /notifications/{id}`** | `notification-service` | User JWT | Deletes a single notification for the authenticated user. | Deletes from `notifications` collection. |
| **`POST /notifications/{id}/read`** | `notification-service` | User JWT | Marks a single notification as read for the authenticated user. | Updates `notifications` collection. |
| **`GET /admin/accounts/{id}`** | `user-service` | Reviewer Token (level: support) & `X-Internal-Token` | Jobs, ratings, services, subscription, wallet and masked payout requests of one account; money needs `money.view` (ADR-0033). | Reads `jobs`, `ratings`, `services`, `subscriptions`, `wallets` and `payout_requests`. Ships security audit event. |
| **`GET /admin/jobs`** | `user-service` | Reviewer Token (level: support) & `X-Internal-Token` | Paginated job lookup with filters by id, phone, customer/owner/courier id, status, and date range. | Queries `jobs` collection, resolves phones via `auth-service`. |
| **`POST /admin/jobs/cancel`** | `user-service` | Reviewer Token (level: support) & `X-Internal-Token` | Cancels a non-terminal job on behalf of admin with mandatory reason, CAS transition, escrow refund, and party notifications. | CAS update on `jobs`, refunds `wallets` escrow if funded, releases courier locks, ships security audit event. |
| **`POST /admin/jobs/complete-stuck-cod`** | `user-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Marks a stuck COD job completed using the FIX-COD-RECON path with mandatory reason, CAS transition, cash calculation, and party notifications. | CAS update on `jobs`, calculates cash, flags distance_review with source repair, releases courier lock, ships security audit event. |
| **`GET /admin/jobs/{id}`** | `user-service` | Reviewer Token (level: support) & `X-Internal-Token` | Full v2 job detail view (phones masked for support), status history, price, ratings, reconciliation flags, and notifications. | Reads `jobs` and `ratings` collections, calls `auth-service` and `notification-service`. Ships security audit event. |
| **`POST /admin/jobs/{id}/cancel`** | `user-service` | Reviewer Token (level: support) & `X-Internal-Token` | Cancels a non-terminal job by ID on behalf of admin with mandatory reason, CAS transition, escrow refund, and party notifications. | CAS update on `jobs`, refunds `wallets` escrow if funded, releases courier locks, ships security audit event. |
| **`POST /admin/jobs/{id}/complete-stuck-cod`** | `user-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Marks a stuck COD job by ID completed using the FIX-COD-RECON path with mandatory reason, CAS transition, cash calculation, and party notifications. | CAS update on `jobs`, calculates cash, flags distance_review with source repair, releases courier lock, ships security audit event. |
| **`POST /admin/jobs/{id}/reveal-phones`** | `user-service` | Reviewer Token (level: support) & `X-Internal-Token` | Returns the unmasked customer, courier and recipient phones of one job with mandatory reason. | Reads `jobs` collection, calls `auth-service`, writes `admin_audit`, ships security audit event. |
| **`GET /admin/overview`** | `user-service` | Reviewer Token (level: support) & `X-Internal-Token` | Returns aggregated metrics across user-service (subscriptions, GPS disputes, stuck COD jobs, jobs today) and calls auth/chat services with resilient fallbacks. | Reads `subscriptions` and `jobs` collections, calls `auth-service` and `chat-service` internal overview endpoints. Ships security audit event. |
| **`GET /admin/payouts`** | `user-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Lists payout requests across all tenants with optional status filter and pagination for ops console oversight. | Reads `payout_requests` collection. Paginated. |
| **`POST /admin/payouts/reject`** | `user-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Rejects a requested payout with mandatory reason, restores wallet balance, and writes compensation ledger entry. | CAS status transition on `payout_requests`, updates `wallets`, writes `ledger`, ships security audit event. |
| **`POST /admin/payouts/reveal-account`** | `user-service` | Reviewer Token (level: admin) & `X-Internal-Token` | Returns the unmasked account details of one payout request with mandatory reason. | Reads `payout_requests` collection, writes `admin_audit`, ships security audit event. |
| **`GET /admin/reconciliation/queue`** | `user-service` | Reviewer Token (level: support) & `X-Internal-Token` | Lists all jobs in escrow_reconciliation_required status globally across all tenants for ops console oversight (ADR-0023). | Reads `jobs` collection. Paginated. |
| **`POST /admin/reconciliation/resolve`** | `user-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Resolves disputed job in escrow_reconciliation_required status globally via ops reviewer override with mandatory reason (ADR-0023). | CAS status transition on `jobs`, financial settlement/refund, ships security audit event and dispatches notifications. |
| **`GET /admin/services`** | `user-service` | Reviewer Token (level: support) & `X-Internal-Token` | Lists marketplace services for reviewer moderation with filters by tenant, name, has_photo, and hidden status. | Reads `services` collection. Ships security audit event. |
| **`POST /admin/services/hide`** | `user-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Hides a service from the public marketplace with mandatory reason, CAS update, and notifies owner. | Updates `services` collection, ships security audit event, dispatches notification to tenant owner. |
| **`POST /admin/services/photo/remove`** | `user-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Deletes a service's stored photo object via the existing delete path, clears photo_url, and notifies owner. | Deletes storage object, updates `services` collection, ships security audit event, notifies owner. |
| **`POST /admin/services/unhide`** | `user-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Restores a hidden service to the marketplace with mandatory reason, CAS update, and notifies owner. | Updates `services` collection, ships security audit event, dispatches notification to tenant owner. |
| **`GET /admin/services/{id}`** | `user-service` | Reviewer Token (level: support) & `X-Internal-Token` | One service with its job counts and its owner's subscription. | Reads `services`, `jobs` and `subscriptions`. Ships security audit event. |
| **`POST /admin/services/{id}/hide`** | `user-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Hides a service by ID from the public marketplace with mandatory reason, CAS update, and notifies owner. | Updates `services` collection, ships security audit event, dispatches notification to tenant owner. |
| **`GET /admin/services/{id}/photo`** | `user-service` | Reviewer Token (level: support) & `X-Internal-Token` | The photo of one service, for a reviewer who has no app token. | Reads `services` and the photo from object storage. |
| **`POST /admin/services/{id}/photo/remove`** | `user-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Deletes stored photo object by service ID via existing delete path, clears photo_url, and notifies owner. | Deletes storage object, updates `services` collection, ships security audit event, notifies owner. |
| **`POST /admin/services/{id}/unhide`** | `user-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Restores a hidden service by ID to the marketplace with mandatory reason, CAS update, and notifies owner. | Updates `services` collection, ships security audit event, dispatches notification to tenant owner. |
| **`GET /admin/subscriptions`** | `user-service` | Reviewer Token (level: support) & `X-Internal-Token` | Lists subscriptions globally with optional status/search filters and pagination for ops console oversight (ADR-0023). | Reads `subscriptions` collection. Paginated. |
| **`POST /admin/subscriptions/activate`** | `user-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Activates tenant subscription to PlanPaid with configurable duration and mandatory reason (ADR-0023). | CAS status transition on `subscriptions` collection, ships security audit event. |
| **`GET /admin/subscriptions/queue`** | `user-service` | Reviewer Token (level: support) & `X-Internal-Token` | Returns pending_payment subscriptions oldest first with tenant details and owner contact (ADR-0023). | Reads `subscriptions` collection. Paginated. |
| **`POST /admin/subscriptions/revoke`** | `user-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Revokes tenant subscription to PlanCancelled with mandatory reason (ADR-0023). | CAS status transition on `subscriptions` collection, ships security audit event. |
| **`GET /users/admin/accounts/{id}`** | `user-service` | Reviewer Token (level: support) & `X-Internal-Token` | Alias for /admin/accounts/{id}; jobs, ratings, services, subscription, wallet and masked payout requests of one account; money needs `money.view` (ADR-0033). | Reads `jobs`, `ratings`, `services`, `subscriptions`, `wallets` and `payout_requests`. Ships security audit event. |
| **`GET /users/admin/jobs`** | `user-service` | Reviewer Token (level: support) & `X-Internal-Token` | Alias for /admin/jobs; paginated job lookup with filters by id, phone, actor, status, and date range. | Queries `jobs` collection, resolves phones via `auth-service`. |
| **`POST /users/admin/jobs/cancel`** | `user-service` | Reviewer Token (level: support) & `X-Internal-Token` | Alias for /admin/jobs/cancel; cancels a non-terminal job on behalf of admin with mandatory reason, CAS transition, escrow refund, and party notifications. | CAS update on `jobs`, refunds `wallets` escrow if funded, releases courier locks, ships security audit event. |
| **`POST /users/admin/jobs/complete-stuck-cod`** | `user-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Alias for /admin/jobs/complete-stuck-cod; marks a stuck COD job completed using the FIX-COD-RECON path. | CAS update on `jobs`, calculates cash, flags distance_review with source repair, releases courier lock, ships security audit event. |
| **`GET /users/admin/jobs/{id}`** | `user-service` | Reviewer Token (level: support) & `X-Internal-Token` | Alias for /admin/jobs/{id}; full v2 job detail view (phones masked for support), status history, price, ratings, reconciliation flags, and notifications. | Reads `jobs` and `ratings` collections, calls `auth-service` and `notification-service`. Ships security audit event. |
| **`POST /users/admin/jobs/{id}/cancel`** | `user-service` | Reviewer Token (level: support) & `X-Internal-Token` | Alias for /admin/jobs/{id}/cancel; cancels a non-terminal job by ID on behalf of admin with mandatory reason. | CAS update on `jobs`, refunds `wallets` escrow if funded, releases courier locks, ships security audit event. |
| **`POST /users/admin/jobs/{id}/complete-stuck-cod`** | `user-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Alias for /admin/jobs/{id}/complete-stuck-cod; marks a stuck COD job by ID completed using the FIX-COD-RECON path. | CAS update on `jobs`, calculates cash, flags distance_review with source repair, releases courier lock, ships security audit event. |
| **`POST /users/admin/jobs/{id}/reveal-phones`** | `user-service` | Reviewer Token (level: support) & `X-Internal-Token` | Returns the unmasked customer, courier and recipient phones of one job with mandatory reason. | Reads `jobs` collection, calls `auth-service`, writes `admin_audit`, ships security audit event. |
| **`GET /users/admin/overview`** | `user-service` | Reviewer Token (level: support) & `X-Internal-Token` | Alias for /admin/overview; returns aggregated platform overview metrics for admin console. | Reads `subscriptions` and `jobs` collections, calls `auth-service` and `chat-service` internal overview endpoints. Ships security audit event. |
| **`GET /users/admin/payouts`** | `user-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Lists payout requests across all tenants with optional status filter and pagination for ops console oversight. | Reads `payout_requests` collection. Paginated. |
| **`POST /users/admin/payouts/reject`** | `user-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Rejects a requested payout with mandatory reason, restores wallet balance, and writes compensation ledger entry. | CAS status transition on `payout_requests`, updates `wallets`, writes `ledger`, ships security audit event. |
| **`POST /users/admin/payouts/reveal-account`** | `user-service` | Reviewer Token (level: admin) & `X-Internal-Token` | Returns the unmasked account details of one payout request with mandatory reason. | Reads `payout_requests` collection, writes `admin_audit`, ships security audit event. |
| **`GET /users/admin/reconciliation/queue`** | `user-service` | Reviewer Token (level: support) & `X-Internal-Token` | Lists all jobs in escrow_reconciliation_required status globally across all tenants for ops console oversight (ADR-0023). | Reads `jobs` collection. Paginated. |
| **`POST /users/admin/reconciliation/resolve`** | `user-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Resolves disputed job in escrow_reconciliation_required status globally via ops reviewer override with mandatory reason (ADR-0023). | CAS status transition on `jobs`, financial settlement/refund, ships security audit event and dispatches notifications. |
| **`GET /users/admin/services`** | `user-service` | Reviewer Token (level: support) & `X-Internal-Token` | Alias for /admin/services; lists marketplace services for reviewer moderation with search and status filters. | Reads `services` collection. Ships security audit event. |
| **`POST /users/admin/services/hide`** | `user-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Alias for /admin/services/hide; hides a service from marketplace with mandatory reason and notifies owner. | Updates `services` collection, ships security audit event, dispatches notification to tenant owner. |
| **`POST /users/admin/services/photo/remove`** | `user-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Alias for /admin/services/photo/remove; deletes stored photo object via existing delete path and clears photo_url. | Deletes storage object, updates `services` collection, ships security audit event, notifies owner. |
| **`POST /users/admin/services/unhide`** | `user-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Alias for /admin/services/unhide; restores a hidden service to the marketplace with mandatory reason. | Updates `services` collection, ships security audit event, dispatches notification to tenant owner. |
| **`GET /users/admin/services/{id}`** | `user-service` | Reviewer Token (level: support) & `X-Internal-Token` | Alias for /admin/services/{id}; one service with its job counts and its owner's subscription. | Reads `services`, `jobs` and `subscriptions`. Ships security audit event. |
| **`POST /users/admin/services/{id}/hide`** | `user-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Alias for /admin/services/{id}/hide; hides a service by ID with mandatory reason and notifies owner. | Updates `services` collection, ships security audit event, dispatches notification to tenant owner. |
| **`GET /users/admin/services/{id}/photo`** | `user-service` | Reviewer Token (level: support) & `X-Internal-Token` | Alias for /admin/services/{id}/photo; the photo of one service. | Reads `services` and the photo from object storage. |
| **`POST /users/admin/services/{id}/photo/remove`** | `user-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Alias for /admin/services/{id}/photo/remove; deletes stored photo object by service ID. | Deletes storage object, updates `services` collection, ships security audit event, notifies owner. |
| **`POST /users/admin/services/{id}/unhide`** | `user-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Alias for /admin/services/{id}/unhide; restores a hidden service by ID to the marketplace. | Updates `services` collection, ships security audit event, dispatches notification to tenant owner. |
| **`GET /users/admin/subscriptions`** | `user-service` | Reviewer Token (level: support) & `X-Internal-Token` | Lists subscriptions globally with optional status/search filters and pagination for ops console oversight (ADR-0023). | Reads `subscriptions` collection. Paginated. |
| **`POST /users/admin/subscriptions/activate`** | `user-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Activates tenant subscription to PlanPaid with configurable duration and mandatory reason (ADR-0023). | CAS status transition on `subscriptions` collection, ships security audit event. |
| **`GET /users/admin/subscriptions/queue`** | `user-service` | Reviewer Token (level: support) & `X-Internal-Token` | Returns pending_payment subscriptions oldest first with tenant details and owner contact (ADR-0023). | Reads `subscriptions` collection. Paginated. |
| **`POST /users/admin/subscriptions/revoke`** | `user-service` | Reviewer Token (level: manager) & `X-Internal-Token` | Revokes tenant subscription to PlanCancelled with mandatory reason (ADR-0023). | CAS status transition on `subscriptions` collection, ships security audit event. |
| **`POST /users/employee/jobs/accept`** | `user-service` | Employee JWT | Accepts an active dispatch offer, calculates final distance pricing from courier location, and activates job. | Updates `jobs` collection, updates `wallets` (for escrow locking), dispatches notification. |
| **`POST /users/employee/jobs/decline`** | `user-service` | Employee JWT | Declines an active dispatch offer and advances the cascade immediately to the next courier. | Updates `jobs` collection, queries `employee_locations`, dispatches next offer notification. |
| **`POST /users/employee/jobs/{id}/accept`** | `user-service` | Employee JWT | Accepts an active dispatch offer, calculates final distance pricing from courier location, and activates job. | Updates `jobs` collection, updates `wallets` (for escrow locking), dispatches notification. |
| **`POST /users/employee/jobs/{id}/decline`** | `user-service` | Employee JWT | Declines an active dispatch offer and advances the cascade immediately to the next courier. | Updates `jobs` collection, queries `employee_locations`, dispatches next offer notification. |
| **`POST /users/employee/location`** | `user-service` | Employee JWT | Updates employee standalone availability GPS coordinates and heartbeat for proximity-based cascade dispatch. | Updates `employee_locations` collection and Redis geo cache. |
| **`GET /users/employees/available`** | `user-service` | Owner, Customer, or Employee JWT / Internal Service Token | GetAvailableEmployees returns active, available employee location records for a tenant updated within the freshness window. | Queries `employee_locations` collection by `tenant_id` and freshness threshold. |
| **`GET /users/geo/autocomplete`** | `user-service` | User JWT | Returns up to 5 Egypt-biased address suggestions for `q` (3-100 characters). Limited to 30 requests per user per minute. | Downstream: Google Places API (New). Rate-limit counter in Redis. |
| **`GET /users/geo/place`** | `user-service` | User JWT | Resolves coordinates and address details for a Google `place_id` and closes the autocomplete session. Limited to 20 requests per user per minute. | Downstream: Google Places API (New). Rate-limit counter in Redis. |
| **`GET /users/geo/reverse`** | `user-service` | User JWT | Resolves a readable address and area from `lat` and `lng`. Limited to 30 requests per user per minute. | Downstream: Google Geocoding API. Rate-limit counter in Redis. |
| **`POST /users/internal/account/close`** | `user-service` | `X-Internal-Token` | Takes the services and couriers of an account off the market while its deletion is pending, or puts the services back. 409 with the blockers when the deletion is not possible. | Reads `jobs`, `wallets`, `payout_requests`. Updates `services.owner_closed`, deletes from `employee_locations`. |
| **`POST /users/internal/account/erase`** | `user-service` | `X-Internal-Token` | Erases the personal data of deleted accounts, or answers 409 with the blockers (step of the account purge in `auth-service`). | Reads `jobs`, `wallets`, `payout_requests`. Deletes `services` and their photos, `employee_locations`, received `ratings`; strips personal fields from `jobs`, given `ratings` and `payout_requests`. |
| **`GET /users/internal/admin-audit`** | `user-service` | `X-Internal-Token` | Returns this service's admin audit records with the matching total to `auth-service`, which merges them into `GET /admin/audit`. Filters: actor_id, action, target_id, from, to (RFC 3339), limit (1-1000, default 100). | Reads `admin_audit` collection. |
| **`POST /users/jobs/cancel`** | `user-service` | Owner or Customer JWT (employee role removed per ADR-0027) | Cancels an active job and processes escrow refunds. Accepts requester_id (legacy) or requester_token (preferred). | Updates `jobs` collection. Updates `wallets` and `ledger` collections. |
| **`POST /users/jobs/complete`** | `user-service` | Owner or Employee JWT | Completes active job, processes fees. Accepts requester_id (legacy) or requester_token (preferred) in body or query. | Updates `jobs`, writes `wallets`, writes `ledger`. |
| **`GET /users/jobs/get`** | `user-service` | `X-Internal-Token` OR Owner, Employee, User, or Customer JWT | Resolves detailed job configuration (single job by ID) or lists jobs. Accepts id (legacy) or user_token (preferred), requester_id (legacy) or requester_token (preferred), and employee_id (legacy) or employee_token (preferred). | Reads `jobs` collection. Enforces IDOR protection: if `employee_id` query param is provided, it must match the employee identity strictly resolved from the JWT token. |
| **`POST /users/jobs/location/update`** | `user-service` | Employee or Owner JWT | Updates driver coordinates. Accepts requester_id (legacy) or requester_token (preferred). | Reads `jobs`, updates `jobs`. Downstream: calls `chat-service/chat/internal/broadcast-location`. |
| **`GET /users/jobs/mine`** | `user-service` | Customer JWT | Lists all jobs booked by the authenticated customer (DTO: CustomerJobResponse). Supports optional user_id parameter matching for IDOR validation. | Reads `jobs` collection. Rate-limited per customer identity (30 req/min). |
| **`GET /users/jobs/owner`** | `user-service` | Owner JWT | Lists all jobs owned by the authenticated tenant owner (DTO: OwnerJobResponse). Supports optional owner_id parameter matching for IDOR validation. | Reads `jobs` collection. Rate-limited per owner identity (30 req/min). |
| **`POST /users/jobs/pickup`** | `user-service` | Employee JWT (assigned courier only) | Confirms the physical pickup of an active job that is heading to pickup, and takes a new ETA for the remaining leg (ADR-0028 §2.9). | CAS update on `jobs` (`sub_status`, ETA, status history). Dispatches customer notification. |
| **`POST /users/jobs/propose-price`** | `user-service` | Customer or Employee JWT | ProposePrice proposes a custom price for a negotiable transport job. | Reads services and jobs, updates proposed_price, proposed_by, proposal_expires_at, and job status. |
| **`POST /users/jobs/quote`** | `user-service` | Customer JWT | Returns the fare, distance and duration of a trip before booking, by road distance or a straight-line estimate. Nothing is stored. Limited to 20 requests per user per minute. | Reads `services` collection and the tenant's subscription state. Downstream: Google Routes API. Rate-limit counter in Redis. |
| **`POST /users/jobs/rate`** | `user-service` | Owner, Employee, User, or Customer JWT | Submits a double-blind rating. Accepts rated_by (legacy) or rated_by_token (preferred), and rated_user (legacy) or rated_user_token (preferred). | Writes `ratings`, updates `jobs`. |
| **`GET /users/jobs/reconciliation-queue`** | `user-service` | Owner JWT | Lists all jobs in escrow_reconciliation_required status for the authenticated tenant owner. | Reads `jobs` collection. Scoped to authenticated owner ID with IDOR validation and rate-limiting (30 req/min). |
| **`POST /users/jobs/reconciliation-resolve`** | `user-service` | Owner JWT | Resolves job in escrow_reconciliation_required status ('release_to_employee' or 'refund_to_customer'). | Updates `jobs` status and reconciliation fields, writes `wallets` and `ledger`, ships security audit event. |
| **`POST /users/jobs/request-cancellation`** | `user-service` | Employee JWT (assigned employee only) | RequestCancellation submits an employee cancellation request for owner approval; job status is unchanged. | Updates `jobs` cancellation_request_* fields. Dispatches owner notification. |
| **`POST /users/jobs/respond-cancellation`** | `user-service` | Owner JWT (job owner only) | RespondCancellation accepts (cancels via the shared CancelJob implementation) or declines a pending employee cancellation request. | Updates `jobs` collection (CAS on pending), `wallets`/`ledger` on accept, dispatches employee notification. |
| **`POST /users/jobs/respond-price`** | `user-service` | Customer or Employee JWT | RespondPrice accepts or declines a price proposal for a transport job. | Updates jobs agreed_price, status (active or cancelled), and cancellation_reason. |
| **`POST /users/jobs/track`** | `user-service` | Owner/Employee JWT (legacy tracking) OR Customer JWT + service_id (owner resolved server-side; supports optional employee pre-assignment) | Books job with coordinate validation. Accepts user_id (legacy) or user_token (preferred), owner_id (legacy) or owner_token (preferred), and employee_id (legacy) or employee_token (preferred). | Downstream: calls `auth-service/auth/user`. Writes `jobs`. |
| **`GET /users/ledger`** | `user-service` | Owner JWT | Lists financial ledger records. Accepts tenant_id (legacy) or tenant_token (preferred). | Reads `ledger` collection. |
| **`GET /users/platform/config`** | `user-service` | Public | Returns the client configuration (`digital_payments_enabled`). | None (server configuration). |
| **`GET /users/ratings`** | `user-service` | Owner, Employee, User, or Customer JWT | Returns ratings count and average. Accepts user_id (legacy) or user_token (preferred). | Reads `ratings` collection. |
| **`GET /users/services`** | `user-service` | Public | Spatial search on services directory. | Reads `services` collection. |
| **`PATCH /users/services`** | `user-service` | Owner JWT (KYC Approved) | Updates an existing service listing (photo, address, working hours, coverage radius, prices, category). | Downstream: calls `auth-service/auth/user`. Updates `services` collection. |
| **`POST /users/services`** | `user-service` | Owner JWT (KYC Approved) | Inserts service listing. | Downstream: calls `auth-service/auth/user`. Writes `services` collection. |
| **`PUT /users/services`** | `user-service` | Owner JWT (KYC Approved) | Updates an existing service listing (photo, address, working hours, coverage radius, prices, category). | Downstream: calls `auth-service/auth/user`. Updates `services` collection. |
| **`GET /users/services/`** | `user-service` | `/{id}`: Public; `/{id}/photo`: User JWT (any role) | `/{id}` returns one service; `/{id}/photo` streams its photo, with an ETag for revalidation. | Reads `services` collection and, for `/{id}/photo`, the stored photo object. |
| **`POST /users/services/`** | `user-service` | Owner JWT (KYC Approved, paid tier) | `/{id}/photo` uploads a JPEG or PNG photo of up to 5 MB for the owner's service. | Downstream: calls `auth-service/auth/user`. Writes the photo object, updates `services.photo_url` and deletes the old object. |
| **`GET /users/services/photo`** | `user-service` | User JWT (any role) | Streams a service photo by `key` or service `id`, with an ETag for revalidation. | Reads `services` collection and the stored photo object. |
| **`POST /users/services/photo`** | `user-service` | Owner JWT (KYC Approved, paid tier) | Uploads a JPEG or PNG service photo of up to 5 MB, for an existing service of the owner or before the service is created. | Downstream: calls `auth-service/auth/user`. Writes the photo object; for an existing service updates `services.photo_url` and deletes the old object. |
| **`PATCH /users/services/update`** | `user-service` | Owner JWT (KYC Approved) | Updates an existing service listing (photo, address, working hours, coverage radius, prices, category). | Downstream: calls `auth-service/auth/user`. Updates `services` collection. |
| **`POST /users/services/update`** | `user-service` | Owner JWT (KYC Approved) | Updates an existing service listing (photo, address, working hours, coverage radius, prices, category). | Downstream: calls `auth-service/auth/user`. Updates `services` collection. |
| **`PUT /users/services/update`** | `user-service` | Owner JWT (KYC Approved) | Updates an existing service listing (photo, address, working hours, coverage radius, prices, category). | Downstream: calls `auth-service/auth/user`. Updates `services` collection. |
| **`POST /users/subscription`** | `user-service` | Owner JWT (KYC Approved) | Subscribes/renews SaaS tier. Accepts tenant_id (legacy) or tenant_token (preferred), and requester_id (legacy) or requester_token (preferred). | Updates `subscriptions`, writes `wallets`, writes `ledger`. |
| **`GET /users/subscription/internal`** | `user-service` | `X-Internal-Token` | InternalSubscriptionCheck allows internal services (e.g., auth-service) to verify tenant active subscription tier. | Reads `subscriptions` collection in `user_db`. |
| **`GET /users/wallet`** | `user-service` | Owner JWT | Fetches active balance details. Accepts tenant_id (legacy) or tenant_token (preferred). | Reads `wallets` collection. |
| **`POST /users/wallet/deposit`** | `user-service` | Owner JWT | Loads funds up to maximum limits. Accepts tenant_id (legacy) or tenant_token (preferred). | Updates `wallets` collection. |
| **`POST /users/wallet/payout/request`** | `user-service` | Owner JWT | Processes a tenant owner withdrawal request for electronic wallet balance. | Reads `wallets` collection, writes `payout_requests` collection. |
| **`GET /users/wallet/payout/requests`** | `user-service` | Owner JWT | Retrieves historical payout requests for authenticated tenant owner. | Reads `payout_requests` collection. |
| **`GET GET /admin/overview/trends`** | `user-service` | Reviewer Token (level: support) & `X-Internal-Token` | Compares the last seven days with the seven before: jobs, delivery time, delivered value (managers), accounts, tickets, and the jobs of each day. | Reads `jobs` and `subscriptions` collections, calls `auth-service` and `chat-service` internal overview endpoints. |
| **`GET GET /users/admin/overview/trends`** | `user-service` | Reviewer Token (level: support) & `X-Internal-Token` | Alias for /admin/overview/trends; compares the last seven days with the seven before. | Reads `jobs` and `subscriptions` collections, calls `auth-service` and `chat-service` internal overview endpoints. |
<!-- GENERATED:ENDPOINTS:END -->

### Contract notes: job events, stable codes, service photos (BE-GAPS-FIX)

Hand-written (the table above is generated). Details and the corrected USER-AUTH-BE claims: ADR-0028, Implementation Notes.

* **Job notification events** (`POST /notifications/send` from user-service; SSE `GET /notifications/stream`, `GET /notifications/history`, FCM data). `type` is the stable event; every notification about one job carries `job_id` and `event_type` (same value as `type`, derived by notification-service, so older history items have it too). Notifications without a job carry no `event_type`.

  | `type` | Sent when | Recipient |
  | :--- | :--- | :--- |
  | `job_booked` | `POST /users/jobs/track` creates the job (any initial status) | owner |
  | `job_offer` | cascade offers the job to a courier | that courier |
  | `job_alert` | booking pre-assigned to a courier (`/notifications/broadcast/job-alert`) | that courier (history: tenant roles) |
  | `job_accepted` | courier accepts | customer |
  | `job_picked_up` | `POST /users/jobs/pickup` (this is the on-the-way state: there is no separate in-transit step and no `job_in_transit`) | customer |
  | `job_delivered` | `POST /users/jobs/complete` succeeds (COD or escrow) | customer |
  | `job_cancelled` | the job is cancelled by the owner, an approved courier cancellation request, or the system (escrow lock failure); not when the customer cancels it themselves | customer |
  | `job_unavailable` | no courier available | customer |
  | `cancellation_requested`, `cancellation_request_expired`, `cancellation_resolved`, `dispute_resolved` | ADR-0027 / reconciliation | owner / courier / parties |

* **FCM push payload** (PUSH-BE). Every notification that reaches a user with registered device tokens is also sent as an FCM HTTP v1 message:

  | Field | Value |
  | :--- | :--- |
  | `notification.title` / `notification.body` | the template text in the device token's language (PUSH-L10N, below), else the notification's title and body |
  | `data.type` | the stable event (table above); always present |
  | `data.job_id`, `data.event_type` | job notifications only (strings; `event_type` = `type`) |
  | `data.id`, `data.tenant_id` | the notification ID and tenant |
  | `android.priority` | `HIGH` |
  | `android.notification.channel_id` | `qd_default`: the app must create an Android notification channel with this id |

  All `data` values are strings. A token FCM answers `UNREGISTERED` / `NOT_FOUND` for, or `INVALID_ARGUMENT` naming the token, is unregistered from the user; `429`/`5xx` are retried at most twice with backoff. Through an internal relay (`FCM_ENDPOINT_URL`) the message has no `android` block and no OAuth token.
* **Push language** (PUSH-L10N). Backward compatible: every new field is optional.
  * `POST /auth/device-token` takes `locale`: `"ar"` or `"en"` (`ar_EG`, `en-US` and any case are normalized; anything else is `400 {"error": "invalid locale: must be one of ar, en"}`). It is stored on that token only (`device_tokens[].locale`), so one user can have an Arabic phone and an English tablet. A registration without `locale` (1.x / 2.0.0 builds without PUSH-L10N) stores none, and removes one stored earlier for that token. The internal `GET /auth/user` returns it per token (no key when absent).
  * `POST /notifications/send` takes `params`: a string map of named template values (at most 16, else `400`). `variant` picks a variant of the type's text and is never shown; money values are plain decimals (`"1250.50"`).
  * Push text: for each token, notification-service renders the template of `type` (+ `variant`) in the token's locale with `params` (`services/notification-service/internal/templates/templates.go`, one table, the source of truth). The sender's `title` / `body` are pushed instead when the token has no locale, the type or variant has no template, or a parameter it needs is missing or blank. Money is `EGP 1,250.50` / `1,250.50 ج.م` (Western digits, thousands separator, no decimals for whole amounts), never `$`.
  * The stored notification keeps `params`; `GET /notifications/history` items and SSE events add `params` (when sent) and `texts: {"ar": {"title", "body"}, "en": {"title", "body"}}` (when the template renders). `title` / `body` stay the sender's English text.

  | `type` (`:variant`) | `params` | Sender |
  | :--- | :--- | :--- |
  | `job_accepted`, `job_accepted:negotiable` | `fare` (money) | user-service |
  | `job_cancelled`, `job_cancelled:escrow_failed` | none | user-service |
  | `job_unavailable`, `job_picked_up`, `job_delivered`, `job_booked`, `job_offer`, `cancellation_request_expired` | none | user-service |
  | `cancellation_requested` | `reason` | user-service |
  | `cancellation_resolved:accept`, `cancellation_resolved:decline` | none | user-service |
  | `dispute_resolved:customer_release`, `:customer_refund`, `:provider_release`, `:provider_refund` | none | user-service |
  | `job_alert` | `service_name` | notification-service (`/notifications/broadcast/job-alert`) |
  | `kyc_approved`, `account_reactivated` | none | auth-service |
  | `kyc_rejected`, `account_suspended` | `reason` | auth-service |
  | `ticket_resolved` | `ticket_id`, `note` | chat-service |
  | `ticket_assigned`, `ticket_assigned:anonymous` | `ticket_id`, `agent_name` (not with `anonymous`) | chat-service |

  No payout notification is sent today, so there is no payout template.
* **`POST /users/jobs/pickup`**: losing the pickup race (the job left `heading_to_pickup` between the read and the update) is `409 {"error": "job state changed during pickup", "message": ..., "code": "job_state_changed"}`. Other pickup codes: `job_id_required`, `unauthorized`, `role_mismatch`, `job_not_found`, `job_not_active`, `access_denied`, `already_picked_up`.
* **`POST /users/jobs/track`**: recipient, package and address text fields are optional (ADR-0028 §2.1, §2.2, §2.7). Field codes: `address_too_long`, `address_note_too_long`, `recipient_name_too_long`, `recipient_phone_invalid`, `recipient_notes_too_long`, `package_size_invalid`, `package_notes_too_long`. No `*_required` code is sent.
* **Database outage**: reads of the account (by id), the subscription, the marketplace list and the wallet ledger answer `503` with `"code": "service_unavailable"` when the database does not answer. Reads of a job, a single service, the wallet balance, and an account by email or username still report an outage as not found (CODE-AUDIT-1).
* **Service photo storage unavailable**: `POST /users/services/photo` (and `/{id}/photo`) and `GET /users/services/photo` answer `503 {"error": "photo storage unavailable", "code": "photo_storage_unavailable"}` when storage was never initialized or a write fails.
* **Service photo caching** (PUSH-BE): `GET /users/services/{id}/photo` (and `?key=`) answers `ETag: "<photo_version>"`, `Cache-Control: private, max-age=300`, and `304` with no body on a matching `If-None-Match`. Service JSON (single service and the priced list) and the upload response carry `photo_version` (16 hex characters derived from the storage key, absent without a photo); it changes on every new upload, so the app can request `.../photo?v=<photo_version>` to bypass its cache.
* **`photo_url` from app builds below 2.0.0** (PUSH-BE): when `X-App-Version` is below `2.0.0`, a `photo_url` that is not an upload key (a device path or URL) is ignored instead of `400 invalid_photo_url`: create stores no photo, update leaves `photo_url` unchanged and saves the other fields. A value under `services/` (another tenant's key) or containing `..` is always `400`. 2.0.0+ builds and requests without a parseable `X-App-Version` keep the `400`.
* **Service photo removal**: `PUT /users/services` with `photo_url: ""` clears the field and deletes the stored object; replacing the photo (another `photo_url`, or an upload under a different key) deletes the old object. Only keys under `services/<service id>/` or `services/<owner id>/` are deleted, and only by the owning tenant.
* **Saved addresses** (`PUT` / `PATCH /auth/user`): `label` is required (non-empty after trimming, 400 `label is required for saved address`) and at most 100 runes.

### Standalone Operations (CLI Tool)
* **`onboard-reviewer` CLI** (`services/auth-service/cmd/onboard-reviewer/main.go`):
  * **Caller Permissions**: Standard Linux CLI execution with MongoDB credentials. Not exposed as an HTTP endpoint.
  * **Core Functionality**: Adds console staff with a level (`--id`, `--name`, `--role=support|manager|admin`), changes a level (`--set-role`), renews a token (`--renew-token`) and lists staff (`--list`). The token is printed once. Day to day, an admin does this from the console's team page (ADR-0033); the CLI is for the first admin and for getting back in.
  * **Read/Write**: Writes `reviewers` collection.

---

## Section 3: Actor-Centric Flows

Below are the step-by-step transaction lifecycles for each user role on the platform, illustrating the sequence of backend requests.

### 1. Tenant Owner Flow (Setup & Directory Listing)
1. **Signup**: Caller triggers `POST /auth/signup` with role `"owner"`.
   * *Status*: Account created but flag `is_confirmed = false`.
   * *Email code*: Sent by email through Resend. Only local environments return it as `dev_otp` in the JSON response.
2. **OTP Verification**: Caller triggers `POST /auth/verify-otp` with the OTP code.
   * *Status*: Account is verified (`is_confirmed = true`), returning a signed JWT token.
3. **KYC Approval**: Owner KYC status default is `"pending_super_admin_approval"`. 
   * *Verification*: The owner uploads documents, and a manager or admin approves or rejects them in the staff console (`POST /auth/kyb-kye/review`).
4. **Create Service Listing**: Owner triggers `POST /users/services` with their JWT token.
   * *Validation*: `user-service` calls `auth-service/auth/user` internally to check if the owner's KYC status is `"approved"`. Writes listing to `services`.
5. **Purchase Subscription**: Owner triggers `POST /users/subscription` with JWT to register for a SaaS plan.
   * *Activation*: The paid tier is stored as `pending_payment` (202). Staff activate it in the console after checking the payment (`POST /admin/subscriptions/activate`). No wallet money moves.

### 2. Job Lifecycle Flow (Owner & Employee & Customer)
1. **Job Booking**: Tenant Owner (legacy tracking) OR Customer (marketplace booking) calls `POST /users/jobs/track` with JWT.
   * *Owner Resolution*: If booked by a customer without an owner token, the backend securely loads the service record from the database by its `service_id` and resolves the owner ID server-side (`svc.TenantID`) to prevent owner-ID spoofing. If an owner token is explicitly provided (owner/employee-initiated tracking), the backend validates the token and cross-checks that the owner matches the service's tenant, rejecting mismatches with a `403 Forbidden` error.
   * *Employee Pre-Assignment*: If an `employee_id` is supplied to pre-assign an employee, the backend validates that the employee is active, holds the employee role, and belongs to the resolved owner's tenant. Distance pricing is calculated, escrow is locked, and status is set to `"active"`.
   * *Cascade Initialization*: When booked without a pre-assigned employee, the job is initialized with status `"pending_dispatch"`. Distance computation, fare pricing, and escrow locking are deferred until courier acceptance. The backend ranks fresh available tenant couriers by Haversine proximity and offers the job to the nearest courier (`current_offered_employee_id`, `offer_expires_at = now + 60s`).
   * *Validation*: Checks that the resolved Owner KYC status is `"approved"`.
   * *Constraint*: The endpoint rejects any payment method other than `"cod"` (Cash on Delivery) in non-local environments.
   * *Alerting*: It broadcasts a job alert to tenant employees via `POST /notifications/broadcast/job-alert`.
2. **Sequential Accept/Decline Cascade & Deferred Pricing**:
   * *Offer Window*: The offered courier has a 60-second countdown to accept (`POST /users/employee/jobs/{id}/accept`) or decline (`POST /users/employee/jobs/{id}/decline`).
   * *Cascade Progression*: If the courier declines or the 60-second timer expires, the cascade automatically advances the offer to the next-nearest available courier.
   * *Exhaustion Fallback*: If all couriers decline or none are available, the job transitions to `"unavailable"`. The customer is notified asynchronously via `POST /notifications/send` and sees a busy state with a "Retry Booking" CTA on their status screen.
   * *Acceptance-Before-Pricing*: When a courier accepts, the backend verifies they are not already busy (rejecting with 409 `courier_busy` if on an active job) and their GPS location is fresh (rejecting with 409 `location_stale` if >5m). Final distance pricing is calculated using the accepting courier's actual coordinates, escrow is locked in the wallet, and the job transitions to `"active"` (or `"awaiting_price_response"` for negotiable transport services). An asynchronous notification (`POST /notifications/send`) is sent to the customer with the confirmed fare.
   * *Pre-Dispatch Cancellation*: Customers can cancel during `"pending_dispatch"` without escrow penalty, immediately clearing the offer and halting the cascade.
3. **Location Updates (Driver tracking)**: While driving, the Employee client triggers `POST /users/jobs/location/update` with their Employee JWT.
   * *Validation*: `user-service` verifies the Owner's subscription tier is active and enforces a **3-second minimum** between requests.
   * *Action*: Coordinates are saved to MongoDB and broadcasted via `POST /chat/internal/broadcast-location` (mTLS) to the `chat-service` WebSocket hub.
4. **Job Completion**: The Owner or Employee triggers `POST /users/jobs/complete` confirming cash collection.
   * *Settlement (ADR-0017)*: The whole amount belongs to the owner. Settles escrow/COD and records journal entries to `transaction_ledger` and `wallets`.
5. **Rating**: Customer triggers `POST /users/jobs/rate`. Checks that job status is `"completed"` and limits users to **one rating per job** (enforced by a compound unique index in MongoDB).

### 3. Customer Service Flow (User & Console Staff)
1. **Ticket Creation**: User triggers `POST /chat/tickets` with JWT. The ticket is stored as `"pending"`.
2. **Pickup**: A staff member accepts it in the console (`POST /admin/tickets/accept`). The assignment is atomic, so two people cannot take the same ticket. A manager can move it to someone else (`POST /admin/tickets/transfer`).
3. **Conversation**: The user connects to `/chat/ws` on channel `"ticket:<ticket_id>"`, which is open only to the ticket's customer and its assigned staff member.
4. **Resolution**: Staff trigger `POST /admin/tickets/resolve` with a required note. The customer gets a `ticket_resolved` notification.

---

## Section 4: Data Flow for Sensitive Operations

Detailed execution paths for transactions requiring absolute auditing integrity:

### 1. Wallet & COD Fee Handling
```
[Owner/Employee Client] 
         │
         ▼
POST /users/jobs/complete  ──► (Validates JWT, Checks payment_method == "cod")
          │
          ▼
[user-service] ──────────────► (Status-only logging, 0% platform fee per ADR-0017)
          │
          ▼
[user-service Store] ────────► CompleteCODJob()
          │
          └──► Logs cash collection event without wallet balance mutation
```

### 2. KYC / KYB Gating
```
[Client Request]
         │ (e.g. POST /users/services)
         ▼
   [user-service]
         │
         ▼ (GET /auth/user?id=<owner_id> with X-Internal-Token)
   [auth-service]
         │
         ▼ (Reads 'users' collection in MongoDB)
   [auth-service] ───────────► Returns KYCStatus ("approved" | "pending_super_admin_approval")
         │
         ▼
   [user-service]
         │
         ├──► If KYCStatus == "approved" ──────────────────► Allow execution (write to MongoDB)
         └──► If KYCStatus == "pending_super_admin_approval" ► Block with 403 Forbidden
```

### 3. Double-Blind Rating System
```
[Client Request] (POST /users/jobs/rate)
         │
         ▼
   [user-service] ───────────► (Validates JWT tokens for RatedBy and RatedUser)
         │
         ▼
   [user-service] ───────────► (Checks Job collection: JobStatus == "completed")
         │
         ▼
   [user-service] ───────────► (Enforces Rating Authorization: RatedBy and RatedUser 
         │                      must map to Job's OwnerID and EmployeeID)
         ▼
   [user-service Store] ─────► CreateRating()
         │
         ▼ (Writes to MongoDB 'ratings' collection)
   [MongoDB Index] ──────────► Compound unique index {job_id: 1, rated_by: 1}
         │
         ├──► Success ───────► Return 201 Created
         └──► Duplicate ─────► Catch WriteError 11000, abort & return 409 Conflict
```
