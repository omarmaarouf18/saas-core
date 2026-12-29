package docgen

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Endpoint represents a parsed HTTP endpoint
type Endpoint struct {
	Method      string
	Path        string
	Service     string
	Permissions string
	Function    string
	Targets     string
	HandlerName string
}

// KnownEndpoints contains verified info for current endpoints
var KnownEndpoints = map[string]struct {
	Permissions string
	Function    string
	Targets     string
}{
	// api-gateway static routes
	"GET /health": {
		Permissions: "Public",
		Function:    "Public gateway health status.",
		Targets:     "None.",
	},
	"GET /health/internal": {
		Permissions: "`X-Internal-Token`",
		Function:    "Returns circuit breaker metrics.",
		Targets:     "Reads breaker memory.",
	},
	"GET /api/v1/admin/version-config": {
		Permissions: "`X-Admin-Token`",
		Function:    "Fetches current mobile client minimum and latest version enforcement configuration.",
		Targets:     "Reads platform_versions collection in gateway database.",
	},
	"PUT /api/v1/admin/version-config": {
		Permissions: "`X-Admin-Token`",
		Function:    "Updates mobile client minimum and latest version enforcement configuration.",
		Targets:     "Updates platform_versions collection in gateway database.",
	},
	"GET /admin/version": {
		Permissions: "Reviewer Token (level: admin) & `X-Internal-Token`",
		Function:    "Fetches mobile client version policy for reviewer console oversight (ADR-0023).",
		Targets:     "Reads platform_versions collection in gateway database.",
	},
	"PUT /admin/version": {
		Permissions: "Reviewer Token (level: admin) & `X-Internal-Token`",
		Function:    "Updates mobile client version policy from reviewer console with mandatory audit reason (ADR-0023).",
		Targets:     "Updates platform_versions collection in gateway database.",
	},
	"GET /": {
		Permissions: "Public",
		Function:    "Root index.",
		Targets:     "None.",
	},

	// auth-service
	"GET /health (auth-service)": {
		Permissions: "Public (Internal)",
		Function:    "Public service health status.",
		Targets:     "None.",
	},
	"GET / (auth-service)": {
		Permissions: "Public (Internal)",
		Function:    "Service version and status.",
		Targets:     "None.",
	},
	"POST /auth/signup": {
		Permissions: "Public (via Gateway)",
		Function:    "Registers a new tenant or user.",
		Targets:     "Writes `users` collection. Logs OTP code.",
	},
	"POST /auth/login": {
		Permissions: "Public (via Gateway)",
		Function:    "Logs in user, dispatches 2FA OTP.",
		Targets:     "Reads/writes `users` collection (OTP/attempts). Writes `audit_logs`.",
	},
	"POST /auth/verify-otp": {
		Permissions: "Public (via Gateway)",
		Function:    "Validates 2FA OTP, issues JWT.",
		Targets:     "Reads/writes `users` collection. Writes `audit_logs`.",
	},
	"POST /auth/refresh": {
		Permissions: "Public (via Gateway)",
		Function:    "Refreshes active JWT sessions.",
		Targets:     "None.",
	},
	"POST /auth/resend-otp": {
		Permissions: "Public",
		Function:    "ResendOTP handles resending a fresh OTP for unconfirmed accounts.",
		Targets:     "Reads `users` collection by email, updates `otp_code` and `otp_expires_at` fields.",
	},
	"POST /auth/forgot-password": {
		Permissions: "Public",
		Function:    "Dispatches password reset OTP code if account exists.",
		Targets:     "Reads `users` collection by email, updates `otp_code` and `otp_expires_at` fields.",
	},
	"POST /auth/reset-password": {
		Permissions: "Public",
		Function:    "Sets a new password presenting the single-use phase-2 reset token minted by verify-code (email alone is never sufficient).",
		Targets:     "Reads `users` collection by email, verifies token digest + expiry, updates `password` hash and clears token/OTP fields.",
	},
	"POST /auth/reset-password/verify-code": {
		Permissions: "Public",
		Function:    "VerifyResetCode validates a password-reset OTP code and mints a single-use phase-2 reset token (returned raw once; only its hash is stored). Issues no session.",
		Targets:     "Reads `users` collection by email, atomically consumes `otp_code`, sets `otp_verified` + `reset_token_hash`/`reset_token_expires_at`. Dual-keyed rate limiting on client IP + email.",
	},
	"POST /auth/logout": {
		Permissions: "Bearer JWT",
		Function:    "Logs out user, revokes JWT session and, when `restore_credential_id` is sent, the restore key of the device.",
		Targets:     "Writes token JTI to Redis denylist. Deletes from `restore_keys` collection.",
	},
	"POST /auth/restore-key/register/options": {
		Permissions: "Authenticated User JWT",
		Function:    "Returns the WebAuthn creation options for an Android restore key. 503 `restore_keys_disabled` while not configured.",
		Targets:     "Writes a single-use challenge to Redis (5 minutes).",
	},
	"POST /auth/restore-key/register": {
		Permissions: "Authenticated User JWT",
		Function:    "Stores the public half of the restore key that Android made. The newest 10 keys of a user are kept.",
		Targets:     "Takes the challenge from Redis. Writes `restore_keys` collection.",
	},
	"POST /auth/restore-key/login/options": {
		Permissions: "Public (via Gateway)",
		Function:    "Returns the WebAuthn request options for signing in with a restore key on a new device.",
		Targets:     "Writes a single-use challenge to Redis (5 minutes).",
	},
	"POST /auth/restore-key/login": {
		Permissions: "Public (via Gateway), signature of a restore key",
		Function:    "Signs the user in with a restore key, without password or 2FA code, and issues JWT. 401 `restore_key_invalid` when the key is unknown or revoked.",
		Targets:     "Takes the challenge from Redis. Reads `users`, updates `restore_keys` collection.",
	},
	"POST /auth/social/login": {
		Permissions: "Public (via Gateway), ID token of Google or Apple",
		Function:    "Signs in with Google or Apple, without password or 2FA code, and issues JWT. Otherwise answers with a ticket: `signup_required` for a new user, who becomes a customer or (`X-App-Client: console`) an owner, `code_required` when an existing account needs a mailed code before it is linked. 403 `social_no_account` for a stranger in the staff app. 503 `social_disabled` while not configured.",
		Targets:     "Reads `users`, may add to `users.social_identities`. Writes the used token and the ticket to Redis (15 minutes). Downstream: Google/Apple public keys, Apple `/auth/token`.",
	},
	"POST /auth/social/complete": {
		Permissions: "Public (via Gateway), ticket of `POST /auth/social/login`",
		Function:    "Finishes a first sign-in with Google or Apple: a new user sends a name and a phone number, an existing one the mailed code. Issues JWT.",
		Targets:     "Writes `users` collection. Reads and deletes the ticket in Redis.",
	},
	"POST /auth/employee/toggle": {
		Permissions: "Owner JWT (KYC Approved)",
		Function:    "Activates/deactivates employee account.",
		Targets:     "Reads `users` (owner/employee), updates `users`.",
	},
	"GET /auth/employees": {
		Permissions: "Owner JWT",
		Function:    "GetEmployees returns all employees registered under the caller's tenant owner account.",
		Targets:     "Reads `users` collection by `tenant_id`. Returns JSON array of `EmployeeResponse` (`ID`, `Username`, `Email`, `IsActive`, `CreatedAt`). Rate-limited per owner ID.",
	},
	"GET /auth/internal/overview-stats": {
		Permissions: "`X-Internal-Token`",
		Function:    "Returns counts for pending KYB/KYE, accounts created today/7d, and suspended accounts for admin console aggregation.",
		Targets:     "Reads `users` collection.",
	},
	"GET /auth/internal/user-by-phone": {
		Permissions: "`X-Internal-Token`",
		Function:    "Looks up user profile by exact phone number for internal service resolution.",
		Targets:     "Reads `users` collection.",
	},
	"GET /auth/audit-log": {
		Permissions: "Tenant Owner JWT",
		Function:    "Fetches tenant security audit logs, newest first. Optional `limit` (default 50, max 200) and `cursor` (`next_cursor` of the previous page); `has_more` tells whether older entries exist. Without both, returns up to 1000 entries (installed apps). Accepts requester_id (legacy) or requester_token (preferred).",
		Targets:     "Reads `audit_logs` collection.",
	},
	"POST /auth/kyb/upload": {
		Permissions: "Owner JWT",
		Function:    "Uploads KYB verification files (ID front/back, selfie, business proof).",
		Targets:     "Writes uploaded documents to local storage. Updates `users` collection.",
	},
	"POST /auth/kye/upload": {
		Permissions: "Employee JWT",
		Function:    "Uploads KYE verification files (ID front/back, selfie).",
		Targets:     "Writes uploaded documents to local storage. Updates `users` collection.",
	},
	"GET /auth/kyb-kye/pending": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Fetches pending KYB verification submissions (including username).",
		Targets:     "Reads `users` and `reviewers` collections.",
	},
	"POST /auth/kyb-kye/review": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Approves or rejects KYB submissions.",
		Targets:     "Updates `users` status. Writes `audit_logs` and `reviewers`.",
	},
	"GET /auth/documents/view": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Validates signed URL token and streams/serves the uploaded document file.",
		Targets:     "Streams file content.",
	},
	"GET /auth/reviewer/user-documents": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Retrieves fresh signed URLs for all KYC/KYE documents for a user with mandatory audit reason.",
		Targets:     "Reads `users` collection. Writes `audit_logs` (`DOCUMENT_VIEWED`, `USER_DOCUMENTS_RETRIEVED`).",
	},
	"POST /auth/reviewer/user-documents": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Retrieves fresh signed URLs for all KYC/KYE documents for a user with mandatory audit reason in POST body.",
		Targets:     "Reads `users` collection. Writes `audit_logs` (`DOCUMENT_VIEWED`, `USER_DOCUMENTS_RETRIEVED`).",
	},
	"GET /auth/kyb-kye/user-documents": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Alias for /auth/reviewer/user-documents; retrieves signed URLs for user KYC/KYE documents.",
		Targets:     "Reads `users` collection. Writes `audit_logs` (`DOCUMENT_VIEWED`, `USER_DOCUMENTS_RETRIEVED`).",
	},
	"POST /auth/kyb-kye/user-documents": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Alias for /auth/reviewer/user-documents; retrieves signed URLs for user KYC/KYE documents.",
		Targets:     "Reads `users` collection. Writes `audit_logs` (`DOCUMENT_VIEWED`, `USER_DOCUMENTS_RETRIEVED`).",
	},
	"GET /auth/accounts": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Searches and lists registered accounts with pagination, role and status filters (ADR-0022).",
		Targets:     "Reads `users` collection.",
	},
	"GET /auth/accounts/{id}": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Everything auth-service keeps about one account except secrets, with an owner's employees or an employee's owner. Contact details need `contact.view` (ADR-0033).",
		Targets:     "Reads `users`, writes `admin_audit`. Ships security audit event.",
	},
	"POST /auth/accounts/suspend": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Suspends a user account with mandatory reason, revoking active JWT sessions and dispatching notification (ADR-0022).",
		Targets:     "Updates `users` collection. Writes `audit_log`. Invalidates Redis JWT tokens.",
	},
	"POST /auth/accounts/{id}/suspend": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Suspends a user account with mandatory reason, revoking active JWT sessions and dispatching notification (ADR-0022).",
		Targets:     "Updates `users` collection. Writes `audit_log`. Invalidates Redis JWT tokens.",
	},
	"POST /auth/accounts/reactivate": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Reactivates a suspended user account with optional reason and dispatches notification (ADR-0022).",
		Targets:     "Updates `users` collection. Writes `audit_log`.",
	},
	"POST /auth/accounts/{id}/reactivate": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Reactivates a suspended user account with optional reason and dispatches notification (ADR-0022).",
		Targets:     "Updates `users` collection. Writes `audit_log`.",
	},
	"GET /auth/reviewer/verify": {
		Permissions: "Reviewer Token & `X-Internal-Token`",
		Function:    "Verifies reviewer credentials and returns reviewer identity for inter-service ops authentication (ADR-0023).",
		Targets:     "Reads `reviewers` collection.",
	},
	"POST /auth/internal/audience-lookup": {
		Permissions: "`X-Internal-Token`",
		Function:    "Resolves user IDs matching specified audience filters (user, role, tenant, everyone), filtering out suspended/inactive accounts.",
		Targets:     "Reads `users` collection.",
	},
	"GET /auth/user": {
		Permissions: "`X-Internal-Token` OR User JWT",
		Function:    "Resolves user profile (including username) and role details. Accepts id (legacy) or user_token (preferred).",
		Targets:     "Reads `users` collection.",
	},
	"PATCH /auth/user": {
		Permissions: "Authenticated User JWT",
		Function:    "Self-service profile update (username, phone, frequent_addresses, saved_addresses) with IDOR protection.",
		Targets:     "Updates `users` collection.",
	},
	"PUT /auth/user": {
		Permissions: "Authenticated User JWT",
		Function:    "Self-service profile update (username, phone, frequent_addresses, saved_addresses) with IDOR protection.",
		Targets:     "Updates `users` collection.",
	},
	"DELETE /auth/user": {
		Permissions: "Authenticated User JWT + current password or a fresh Google/Apple sign-in",
		Function:    "Closes the caller's account at once; it is erased after 30 days unless the user signs in again. An owner's staff accounts go with it. 409 `account_deletion_blocked` while there are open jobs or unsettled money.",
		Targets:     "Sets `users.delete_after`; revokes all sessions. Downstream: `POST /users/internal/account/close`. The hourly purge then deletes from `users`, `pending_email_changes` and the KYC/KYE files, calls the `account/erase` endpoints of `user-service`, `chat-service` and `notification-service`, and revokes the Apple sign-in at Apple.",
	},
	"GET /auth/user/public-profile": {
		Permissions: "User JWT",
		Function:    "Returns only non-sensitive, public profile fields (ID and username). Accepts id (legacy) or user_token (preferred), and requester_id (legacy) or requester_token (preferred).",
		Targets:     "Reads `users` collection.",
	},
	"POST /auth/device-token": {
		Permissions: "Authenticated User JWT",
		Function:    "Registers or updates client push notification device token.",
		Targets:     "Writes `users` collection (`device_tokens`).",
	},
	"DELETE /auth/device-token": {
		Permissions: "Authenticated User JWT",
		Function:    "Unregisters client push notification device token.",
		Targets:     "Updates `users` collection (`device_tokens`).",
	},
	"POST /auth/email-change/request": {
		Permissions: "Authenticated User JWT",
		Function:    "Initiates email change request, validates format and availability, and dispatches OTP to new email.",
		Targets:     "Writes `pending_email_changes` in `users` collection, dispatches OTP.",
	},
	"POST /auth/email-change/confirm": {
		Permissions: "Authenticated User JWT",
		Function:    "Verifies OTP and commits updated email address to user profile, issues new JWT.",
		Targets:     "Updates `users` collection, clears pending change, issues new JWT.",
	},
	"GET /auth/admin/audit": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Returns merged, paginated audit logs with actor, action, target, and date filtering (ADR-0023).",
		Targets:     "Reads `audit_log` collection.",
	},
	"GET /admin/audit": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Returns merged, paginated audit logs with actor, action, target, and date filtering (ADR-0023).",
		Targets:     "Reads `audit_log` collection.",
	},
	"GET /admin/approvals": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Lists approval requests, newest first: the caller's own, for managers also those from support, for admins all (ADR-0033).",
		Targets:     "Reads `approval_requests` collection.",
	},
	"POST /admin/approvals": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Support asks management for an action above their level. Takes a reason.",
		Targets:     "Writes `approval_requests` and `admin_audit` collections.",
	},
	"POST /admin/approvals/guard": {
		Permissions: "Reviewer Token (level: admin) & `X-Internal-Token`",
		Function:    "Called by the services with the admin's token before an action that takes two admins: allows it, or stores it as a request.",
		Targets:     "Writes `approval_requests` and `admin_audit` collections.",
	},
	"POST /admin/approvals/{id}/approve": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Marks a request from support as approved, after the manager carried the action out.",
		Targets:     "Updates `approval_requests`, writes `admin_audit`.",
	},
	"POST /admin/approvals/{id}/reject": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Rejects a request with a note for the requester.",
		Targets:     "Updates `approval_requests`, writes `admin_audit`.",
	},
	"POST /admin/approvals/{id}/cancel": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "The requester takes a request back.",
		Targets:     "Updates `approval_requests`, writes `admin_audit`.",
	},
	"GET /admin/staff": {
		Permissions: "Reviewer Token (level: manager) & (`X-Internal-Token` or the chat-service certificate)",
		Function:    "Lists the console staff who can sign in now with id, name and level, to choose who a ticket goes to.",
		Targets:     "Reads `reviewers` collection.",
	},
	"GET /admin/roles": {
		Permissions: "Reviewer Token (level: admin) & `X-Internal-Token`",
		Function:    "Lists the custom console roles with how many staff have each, and every permission with the level that has it (ADR-0033).",
		Targets:     "Reads `reviewer_roles` and `reviewers` collections.",
	},
	"POST /admin/roles": {
		Permissions: "Reviewer Token (level: admin) & `X-Internal-Token`",
		Function:    "Makes a custom console role of picked permissions, never critical ones. Takes a reason.",
		Targets:     "Writes `reviewer_roles` and `admin_audit` collections.",
	},
	"POST /admin/roles/{id}": {
		Permissions: "Reviewer Token (level: admin) & `X-Internal-Token`",
		Function:    "Changes the name and permissions of a custom console role. Takes a reason.",
		Targets:     "Updates `reviewer_roles`, writes `admin_audit`, publishes to `account:events`.",
	},
	"POST /admin/roles/{id}/delete": {
		Permissions: "Reviewer Token (level: admin) & `X-Internal-Token`",
		Function:    "Deletes a custom console role that nobody has. Takes a reason.",
		Targets:     "Deletes from `reviewer_roles`, writes `admin_audit`.",
	},
	"GET /admin/team": {
		Permissions: "Reviewer Token (level: admin) & `X-Internal-Token`",
		Function:    "Lists the console staff with their level, access and token expiry, never their tokens (ADR-0033).",
		Targets:     "Reads `reviewers` collection.",
	},
	"POST /admin/team": {
		Permissions: "Reviewer Token (level: admin) & `X-Internal-Token`",
		Function:    "Adds a support or manager staff member and returns their token and the QR code of their authenticator app once, never an admin (`onboard-reviewer` does that). Takes a reason.",
		Targets:     "Writes `reviewers` and `admin_audit` collections.",
	},
	"POST /admin/team/{id}/role": {
		Permissions: "Reviewer Token (level: admin) & `X-Internal-Token`",
		Function:    "Changes the level of another staff member, never to admin. Takes a reason.",
		Targets:     "Updates `reviewers`, writes `admin_audit`, publishes to `account:events`.",
	},
	"POST /admin/team/{id}/stop": {
		Permissions: "Reviewer Token (level: admin) & `X-Internal-Token`",
		Function:    "Ends the access of another staff member at once. Takes a reason.",
		Targets:     "Updates `reviewers`, writes `admin_audit`, publishes to `account:events`.",
	},
	"POST /admin/team/{id}/token": {
		Permissions: "Reviewer Token (level: admin) & `X-Internal-Token`",
		Function:    "Replaces a staff member's token and authenticator app secret, returns the new ones once and ends a stop. Refuses an admin's. Takes a reason.",
		Targets:     "Updates `reviewers`, writes `admin_audit`, publishes to `account:events`.",
	},
	"POST /admin/team/{id}/register": {
		Permissions: "Reviewer Token (level: admin) & `X-Internal-Token`",
		Function:    "Registers a staff member's authenticator app with a code that it shows, after which they can sign in. Refuses an admin's.",
		Targets:     "Updates `reviewers`, writes `admin_audit`.",
	},
	"GET /admin/login": {
		Permissions: "`X-Internal-Token`",
		Function:    "Tells the console's sign-in page whether anyone still has a token that works without a code (ADR-0033).",
		Targets:     "Reads `reviewers` collection.",
	},
	"POST /admin/login/code": {
		Permissions: "`X-Internal-Token`",
		Function:    "First step of console sign-in: takes the code of an authenticator app or a backup code and gives a ticket for 5 minutes. Limits wrong tries.",
		Targets:     "Updates `reviewers`, writes `console_logins`, counts tries in Redis.",
	},
	"POST /admin/login/token": {
		Permissions: "Reviewer Token & `X-Internal-Token`",
		Function:    "Second step of console sign-in: takes the ticket and the token of the same person and gives a session of at most 12 hours.",
		Targets:     "Updates `console_logins` and `reviewers`.",
	},
	"POST /admin/logout": {
		Permissions: "`X-Internal-Token`",
		Function:    "Ends the console session in `X-Reviewer-Token`.",
		Targets:     "Deletes from `console_logins`.",
	},

	// chat-service
	"GET /health (chat-service)": {
		Permissions: "Public (Internal)",
		Function:    "Service health status.",
		Targets:     "None.",
	},
	"GET / (chat-service)": {
		Permissions: "Public (Internal)",
		Function:    "Service status and runtime info.",
		Targets:     "None.",
	},
	"GET /chat/ws": {
		Permissions: "User JWT OR Agent Token",
		Function:    "WebSocket connection upgrade path.",
		Targets:     "Reads `support_agents` (for agent tokens). Downstream: calls `auth-service/auth/user`.",
	},
	"GET /chat/history": {
		Permissions: "Channel Member JWT",
		Function:    "Retrieves channel chat history (containing sender_username point-in-time snapshot).",
		Targets:     "Reads `chat_messages` collection. Downstream: calls `user-service/users/jobs/get`.",
	},
	"POST /chat/internal/broadcast-location": {
		Permissions: "`X-Internal-Token`",
		Function:    "Broadcasts driver location event.",
		Targets:     "None.",
	},
	"POST /chat/internal/account/erase": {
		Permissions: "`X-Internal-Token`",
		Function:    "Deletes the messages, support tickets and attachments of deleted accounts (step of the account purge in `auth-service`).",
		Targets:     "Deletes from `messages`, `complaint_tickets` and the attachment files.",
	},
	"GET /chat/internal/overview-stats": {
		Permissions: "`X-Internal-Token`",
		Function:    "Returns counts for open and assigned tickets for admin console aggregation.",
		Targets:     "Reads `complaint_tickets` collection.",
	},
	"POST /chat/tickets": {
		Permissions: "User JWT",
		Function:    "Submits complaint ticket in pending status for reviewer pickup.",
		Targets:     "Writes `complaint_tickets` collection.",
	},
	"POST /chat/admin/tickets/accept": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Atomically assigns a pending ticket to a reviewer (CAS) and dispatches customer notification.",
		Targets:     "CAS updates `complaint_tickets` and dispatches notification via notification-service.",
	},
	"POST /admin/tickets/accept": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Atomically assigns a pending ticket to a reviewer (CAS) and dispatches customer notification.",
		Targets:     "CAS updates `complaint_tickets` and dispatches notification via notification-service.",
	},
	"GET /chat/admin/tickets": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Lists all support tickets globally for ops console oversight (ADR-0023).",
		Targets:     "Reads `complaint_tickets` collection. Paginated.",
	},
	"GET /admin/tickets": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Lists all support tickets globally for ops console oversight (ADR-0023).",
		Targets:     "Reads `complaint_tickets` collection. Paginated.",
	},
	"POST /chat/admin/tickets/resolve": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Resolves support ticket globally with mandatory resolution note (ADR-0023).",
		Targets:     "CAS updates `complaint_tickets` and releases assigned agent.",
	},
	"POST /admin/tickets/resolve": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Resolves support ticket globally with mandatory resolution note (ADR-0023).",
		Targets:     "CAS updates `complaint_tickets` and releases assigned agent.",
	},
	"POST /chat/admin/tickets/transfer": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Gives an open ticket to an active staff member. Takes a reason.",
		Targets:     "CAS updates `complaint_tickets`, writes `admin_audit`, publishes to `account:events`, notifies the customer.",
	},
	"POST /admin/tickets/transfer": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Gives an open ticket to an active staff member. Takes a reason.",
		Targets:     "CAS updates `complaint_tickets`, writes `admin_audit`, publishes to `account:events`, notifies the customer.",
	},
	"POST /chat/tickets/{id}/attachment": {
		Permissions: "Ticket Participant JWT OR Reviewer Token",
		Function:    "Uploads and encrypts file attachment for support ticket chat (JPEG, PNG, PDF up to 10MB).",
		Targets:     "Writes encrypted attachment to local storage. Persists message in `chat_messages`. Broadcasts to WebSocket channel.",
	},
	"POST /tickets/{id}/attachment": {
		Permissions: "Ticket Participant JWT OR Reviewer Token",
		Function:    "Alias for /chat/tickets/{id}/attachment; uploads file attachment for support ticket chat.",
		Targets:     "Writes encrypted attachment to local storage. Persists message in `chat_messages`. Broadcasts to WebSocket channel.",
	},
	"POST /chat/tickets/attachment": {
		Permissions: "Ticket Participant JWT OR Reviewer Token",
		Function:    "Uploads and encrypts file attachment for support ticket chat with ticket_id form field.",
		Targets:     "Writes encrypted attachment to local storage. Persists message in `chat_messages`. Broadcasts to WebSocket channel.",
	},
	"POST /tickets/attachment": {
		Permissions: "Ticket Participant JWT OR Reviewer Token",
		Function:    "Alias for /chat/tickets/attachment; uploads file attachment for support ticket chat.",
		Targets:     "Writes encrypted attachment to local storage. Persists message in `chat_messages`. Broadcasts to WebSocket channel.",
	},
	"GET /chat/attachments/view": {
		Permissions: "Signed URL Token with live ticket participant access",
		Function:    "Validates signed token claims and re-verifies live ticket access before streaming decrypted attachment.",
		Targets:     "Reads `complaint_tickets` collection. Streams decrypted file content.",
	},
	"GET /attachments/view": {
		Permissions: "Signed URL Token with live ticket participant access",
		Function:    "Alias for /chat/attachments/view; streams decrypted attachment file.",
		Targets:     "Reads `complaint_tickets` collection. Streams decrypted file content.",
	},

	// notification-service
	"GET /health (notification-service)": {
		Permissions: "Public (Internal)",
		Function:    "Returns SSE hub client active stats.",
		Targets:     "Reads SSE Hub client statistics.",
	},
	"GET / (notification-service)": {
		Permissions: "Public (Internal)",
		Function:    "Service details and status.",
		Targets:     "None.",
	},
	"GET /notifications/stream": {
		Permissions: "User JWT",
		Function:    "Opens SSE channel for alerts.",
		Targets:     "Downstream: calls `auth-service/auth/user`.",
	},
	"POST /notifications/send": {
		Permissions: "`X-Internal-Token`",
		Function:    "Sends a targeted popup alert.",
		Targets:     "Dispatches message to SSE client.",
	},
	"POST /notifications/broadcast/job-alert": {
		Permissions: "`X-Internal-Token`",
		Function:    "Broadcasts job alert to employees.",
		Targets:     "Dispatches message to SSE clients.",
	},
	"GET /notifications/history": {
		Permissions: "User JWT",
		Function:    "Returns the authenticated user's persisted notifications, paginated.",
		Targets:     "Reads `notifications` collection.",
	},
	"POST /notifications/internal/account/erase": {
		Permissions: "`X-Internal-Token`",
		Function:    "Deletes the notifications of deleted accounts (step of the account purge in `auth-service`).",
		Targets:     "Deletes from and updates `notifications`; clears contacts in `admin_notification_sends`.",
	},
	"GET /notifications/internal/by-job": {
		Permissions: "`X-Internal-Token`",
		Function:    "Returns notifications sent for a given job ID.",
		Targets:     "Reads `notifications` collection.",
	},
	"POST /notifications/{id}/read": {
		Permissions: "User JWT",
		Function:    "Marks a single notification as read for the authenticated user.",
		Targets:     "Updates `notifications` collection.",
	},
	"POST /notifications/read-all": {
		Permissions: "User JWT",
		Function:    "Marks all notifications as read for the authenticated user.",
		Targets:     "Updates `notifications` collection.",
	},
	"DELETE /notifications/{id}": {
		Permissions: "User JWT",
		Function:    "Deletes a single notification for the authenticated user.",
		Targets:     "Deletes from `notifications` collection.",
	},
	"DELETE /notifications": {
		Permissions: "User JWT",
		Function:    "Clears all notifications for the authenticated user.",
		Targets:     "Deletes from `notifications` collection.",
	},
	"POST /admin/notifications/send": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Dispatches broadcast or targeted admin announcement to users with safety validations, confirmation check, and FCM push fan-out.",
		Targets:     "Writes `admin_notification_sends`, `notifications` collections, broadcasts via SSE and pushes via FCM.",
	},
	"POST /notifications/admin/send": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Dispatches broadcast or targeted admin announcement to users with safety validations, confirmation check, and FCM push fan-out.",
		Targets:     "Writes `admin_notification_sends`, `notifications` collections, broadcasts via SSE and pushes via FCM.",
	},
	"GET /admin/notifications/sends": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Lists admin notification send jobs with progress counters and status.",
		Targets:     "Reads `admin_notification_sends` collection.",
	},
	"GET /notifications/admin/sends": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Lists admin notification send jobs with progress counters and status.",
		Targets:     "Reads `admin_notification_sends` collection.",
	},
	"GET /admin/notifications/sends/{id}": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Retrieves details of a specific admin notification send job.",
		Targets:     "Reads `admin_notification_sends` collection.",
	},
	"GET /notifications/admin/sends/{id}": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Retrieves details of a specific admin notification send job.",
		Targets:     "Reads `admin_notification_sends` collection.",
	},

	// user-service
	"GET /health (user-service)": {
		Permissions: "Public (Internal)",
		Function:    "Service health status.",
		Targets:     "None.",
	},
	"GET / (user-service)": {
		Permissions: "Public (Internal)",
		Function:    "Service status and details.",
		Targets:     "None.",
	},
	"GET /users/services": {
		Permissions: "Public",
		Function:    "Spatial search on services directory.",
		Targets:     "Reads `services` collection.",
	},
	"POST /users/services": {
		Permissions: "Owner JWT (KYC Approved)",
		Function:    "Inserts service listing.",
		Targets:     "Downstream: calls `auth-service/auth/user`. Writes `services` collection.",
	},
	"PUT /users/services": {
		Permissions: "Owner JWT (KYC Approved)",
		Function:    "Updates an existing service listing (photo, address, working hours, coverage radius, prices, category).",
		Targets:     "Downstream: calls `auth-service/auth/user`. Updates `services` collection.",
	},
	"PATCH /users/services": {
		Permissions: "Owner JWT (KYC Approved)",
		Function:    "Updates an existing service listing (photo, address, working hours, coverage radius, prices, category).",
		Targets:     "Downstream: calls `auth-service/auth/user`. Updates `services` collection.",
	},
	"POST /users/services/update": {
		Permissions: "Owner JWT (KYC Approved)",
		Function:    "Updates an existing service listing (photo, address, working hours, coverage radius, prices, category).",
		Targets:     "Downstream: calls `auth-service/auth/user`. Updates `services` collection.",
	},
	"PUT /users/services/update": {
		Permissions: "Owner JWT (KYC Approved)",
		Function:    "Updates an existing service listing (photo, address, working hours, coverage radius, prices, category).",
		Targets:     "Downstream: calls `auth-service/auth/user`. Updates `services` collection.",
	},
	"PATCH /users/services/update": {
		Permissions: "Owner JWT (KYC Approved)",
		Function:    "Updates an existing service listing (photo, address, working hours, coverage radius, prices, category).",
		Targets:     "Downstream: calls `auth-service/auth/user`. Updates `services` collection.",
	},
	"POST /users/jobs/track": {
		Permissions: "Owner/Employee JWT (legacy tracking) OR Customer JWT + service_id (owner resolved server-side; supports optional employee pre-assignment)",
		Function:    "Books job with coordinate validation. Accepts user_id (legacy) or user_token (preferred), owner_id (legacy) or owner_token (preferred), and employee_id (legacy) or employee_token (preferred).",
		Targets:     "Downstream: calls `auth-service/auth/user`. Writes `jobs`.",
	},
	"GET /users/jobs/get": {
		Permissions: "`X-Internal-Token` OR Owner, Employee, User, or Customer JWT",
		Function:    "Resolves detailed job configuration (single job by ID) or lists jobs. Accepts id (legacy) or user_token (preferred), requester_id (legacy) or requester_token (preferred), and employee_id (legacy) or employee_token (preferred).",
		Targets:     "Reads `jobs` collection. Enforces IDOR protection: if `employee_id` query param is provided, it must match the employee identity strictly resolved from the JWT token.",
	},
	"POST /users/jobs/complete": {
		Permissions: "Owner or Employee JWT",
		Function:    "Completes active job, processes fees. Accepts requester_id (legacy) or requester_token (preferred) in body or query.",
		Targets:     "Updates `jobs`, writes `wallets`, writes `ledger`.",
	},
	"POST /users/jobs/cancel": {
		Permissions: "Owner or Customer JWT (employee role removed per ADR-0027)",
		Function:    "Cancels an active job and processes escrow refunds. Accepts requester_id (legacy) or requester_token (preferred).",
		Targets:     "Updates `jobs` collection. Updates `wallets` and `ledger` collections.",
	},
	"GET /users/wallet": {
		Permissions: "Owner JWT",
		Function:    "Fetches active balance details. Accepts tenant_id (legacy) or tenant_token (preferred).",
		Targets:     "Reads `wallets` collection.",
	},
	"POST /users/wallet/deposit": {
		Permissions: "Owner JWT",
		Function:    "Loads funds up to maximum limits. Accepts tenant_id (legacy) or tenant_token (preferred).",
		Targets:     "Updates `wallets` collection.",
	},
	"POST /users/wallet/payout/request": {
		Permissions: "Owner JWT",
		Function:    "Processes a tenant owner withdrawal request for electronic wallet balance.",
		Targets:     "Reads `wallets` collection, writes `payout_requests` collection.",
	},
	"GET /users/wallet/payout/requests": {
		Permissions: "Owner JWT",
		Function:    "Retrieves historical payout requests for authenticated tenant owner.",
		Targets:     "Reads `payout_requests` collection.",
	},
	"GET /users/ledger": {
		Permissions: "Owner JWT",
		Function:    "Lists financial ledger records. Accepts tenant_id (legacy) or tenant_token (preferred).",
		Targets:     "Reads `ledger` collection.",
	},
	"GET /users/platform/config": {
		Permissions: "Public",
		Function:    "Returns the client configuration (`digital_payments_enabled`).",
		Targets:     "None (server configuration).",
	},
	"POST /users/subscription": {
		Permissions: "Owner JWT (KYC Approved)",
		Function:    "Subscribes/renews SaaS tier. Accepts tenant_id (legacy) or tenant_token (preferred), and requester_id (legacy) or requester_token (preferred).",
		Targets:     "Updates `subscriptions`, writes `wallets`, writes `ledger`.",
	},
	"POST /users/internal/account/close": {
		Permissions: "`X-Internal-Token`",
		Function:    "Takes the services and couriers of an account off the market while its deletion is pending, or puts the services back. 409 with the blockers when the deletion is not possible.",
		Targets:     "Reads `jobs`, `wallets`, `payout_requests`. Updates `services.owner_closed`, deletes from `employee_locations`.",
	},
	"POST /users/internal/account/erase": {
		Permissions: "`X-Internal-Token`",
		Function:    "Erases the personal data of deleted accounts, or answers 409 with the blockers (step of the account purge in `auth-service`).",
		Targets:     "Reads `jobs`, `wallets`, `payout_requests`. Deletes `services` and their photos, `employee_locations`, received `ratings`; strips personal fields from `jobs`, given `ratings` and `payout_requests`.",
	},
	"GET /users/subscription/internal": {
		Permissions: "`X-Internal-Token`",
		Function:    "InternalSubscriptionCheck allows internal services (e.g., auth-service) to verify tenant active subscription tier.",
		Targets:     "Reads `subscriptions` collection in `user_db`.",
	},
	"POST /users/jobs/rate": {
		Permissions: "Owner, Employee, User, or Customer JWT",
		Function:    "Submits a double-blind rating. Accepts rated_by (legacy) or rated_by_token (preferred), and rated_user (legacy) or rated_user_token (preferred).",
		Targets:     "Writes `ratings`, updates `jobs`.",
	},
	"GET /users/ratings": {
		Permissions: "Owner, Employee, User, or Customer JWT",
		Function:    "Returns ratings count and average. Accepts user_id (legacy) or user_token (preferred).",
		Targets:     "Reads `ratings` collection.",
	},
	"POST /users/jobs/location/update": {
		Permissions: "Employee or Owner JWT",
		Function:    "Updates driver coordinates. Accepts requester_id (legacy) or requester_token (preferred).",
		Targets:     "Reads `jobs`, updates `jobs`. Downstream: calls `chat-service/chat/internal/broadcast-location`.",
	},
	"GET /users/jobs/owner": {
		Permissions: "Owner JWT",
		Function:    "Lists all jobs owned by the authenticated tenant owner (DTO: OwnerJobResponse). Supports optional owner_id parameter matching for IDOR validation.",
		Targets:     "Reads `jobs` collection. Rate-limited per owner identity (30 req/min).",
	},
	"GET /users/jobs/mine": {
		Permissions: "Customer JWT",
		Function:    "Lists all jobs booked by the authenticated customer (DTO: CustomerJobResponse). Supports optional user_id parameter matching for IDOR validation.",
		Targets:     "Reads `jobs` collection. Rate-limited per customer identity (30 req/min).",
	},
	"GET /users/jobs/reconciliation-queue": {
		Permissions: "Owner JWT",
		Function:    "Lists all jobs in escrow_reconciliation_required status for the authenticated tenant owner.",
		Targets:     "Reads `jobs` collection. Scoped to authenticated owner ID with IDOR validation and rate-limiting (30 req/min).",
	},
	"POST /users/jobs/reconciliation-resolve": {
		Permissions: "Owner JWT",
		Function:    "Resolves job in escrow_reconciliation_required status ('release_to_employee' or 'refund_to_customer').",
		Targets:     "Updates `jobs` status and reconciliation fields, writes `wallets` and `ledger`, ships security audit event.",
	},
	"GET /users/admin/reconciliation/queue": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Lists all jobs in escrow_reconciliation_required status globally across all tenants for ops console oversight (ADR-0023).",
		Targets:     "Reads `jobs` collection. Paginated.",
	},
	"GET /admin/reconciliation/queue": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Lists all jobs in escrow_reconciliation_required status globally across all tenants for ops console oversight (ADR-0023).",
		Targets:     "Reads `jobs` collection. Paginated.",
	},
	"POST /users/admin/reconciliation/resolve": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Resolves disputed job in escrow_reconciliation_required status globally via ops reviewer override with mandatory reason (ADR-0023).",
		Targets:     "CAS status transition on `jobs`, financial settlement/refund, ships security audit event and dispatches notifications.",
	},
	"POST /admin/reconciliation/resolve": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Resolves disputed job in escrow_reconciliation_required status globally via ops reviewer override with mandatory reason (ADR-0023).",
		Targets:     "CAS status transition on `jobs`, financial settlement/refund, ships security audit event and dispatches notifications.",
	},
	"GET /users/admin/subscriptions": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Lists subscriptions globally with optional status/search filters and pagination for ops console oversight (ADR-0023).",
		Targets:     "Reads `subscriptions` collection. Paginated.",
	},
	"GET /admin/subscriptions": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Lists subscriptions globally with optional status/search filters and pagination for ops console oversight (ADR-0023).",
		Targets:     "Reads `subscriptions` collection. Paginated.",
	},
	"GET /admin/subscriptions/queue": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Returns pending_payment subscriptions oldest first with tenant details and owner contact (ADR-0023).",
		Targets:     "Reads `subscriptions` collection. Paginated.",
	},
	"GET /users/admin/subscriptions/queue": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Returns pending_payment subscriptions oldest first with tenant details and owner contact (ADR-0023).",
		Targets:     "Reads `subscriptions` collection. Paginated.",
	},
	"POST /users/admin/subscriptions/activate": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Activates tenant subscription to PlanPaid with configurable duration and mandatory reason (ADR-0023).",
		Targets:     "CAS status transition on `subscriptions` collection, ships security audit event.",
	},
	"POST /admin/subscriptions/activate": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Activates tenant subscription to PlanPaid with configurable duration and mandatory reason (ADR-0023).",
		Targets:     "CAS status transition on `subscriptions` collection, ships security audit event.",
	},
	"POST /users/admin/subscriptions/revoke": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Revokes tenant subscription to PlanCancelled with mandatory reason (ADR-0023).",
		Targets:     "CAS status transition on `subscriptions` collection, ships security audit event.",
	},
	"POST /admin/subscriptions/revoke": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Revokes tenant subscription to PlanCancelled with mandatory reason (ADR-0023).",
		Targets:     "CAS status transition on `subscriptions` collection, ships security audit event.",
	},
	"GET /users/admin/payouts": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Lists payout requests across all tenants with optional status filter and pagination for ops console oversight.",
		Targets:     "Reads `payout_requests` collection. Paginated.",
	},
	"GET /admin/payouts": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Lists payout requests across all tenants with optional status filter and pagination for ops console oversight.",
		Targets:     "Reads `payout_requests` collection. Paginated.",
	},
	"POST /users/admin/payouts/reject": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Rejects a requested payout with mandatory reason, restores wallet balance, and writes compensation ledger entry.",
		Targets:     "CAS status transition on `payout_requests`, updates `wallets`, writes `ledger`, ships security audit event.",
	},
	"POST /admin/payouts/reject": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Rejects a requested payout with mandatory reason, restores wallet balance, and writes compensation ledger entry.",
		Targets:     "CAS status transition on `payout_requests`, updates `wallets`, writes `ledger`, ships security audit event.",
	},
	"POST /users/admin/payouts/reveal-account": {
		Permissions: "Reviewer Token (level: admin) & `X-Internal-Token`",
		Function:    "Returns the unmasked account details of one payout request with mandatory reason.",
		Targets:     "Reads `payout_requests` collection, writes `admin_audit`, ships security audit event.",
	},
	"POST /users/admin/jobs/{id}/reveal-phones": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Returns the unmasked customer, courier and recipient phones of one job with mandatory reason.",
		Targets:     "Reads `jobs` collection, calls `auth-service`, writes `admin_audit`, ships security audit event.",
	},
	"POST /admin/payouts/reveal-account": {
		Permissions: "Reviewer Token (level: admin) & `X-Internal-Token`",
		Function:    "Returns the unmasked account details of one payout request with mandatory reason.",
		Targets:     "Reads `payout_requests` collection, writes `admin_audit`, ships security audit event.",
	},
	"POST /admin/jobs/{id}/reveal-phones": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Returns the unmasked customer, courier and recipient phones of one job with mandatory reason.",
		Targets:     "Reads `jobs` collection, calls `auth-service`, writes `admin_audit`, ships security audit event.",
	},
	"GET /users/admin/overview": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Alias for /admin/overview; returns aggregated platform overview metrics for admin console.",
		Targets:     "Reads `subscriptions` and `jobs` collections, calls `auth-service` and `chat-service` internal overview endpoints. Ships security audit event.",
	},
	"GET /admin/overview": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Returns aggregated metrics across user-service (subscriptions, GPS disputes, stuck COD jobs, jobs today) and calls auth/chat services with resilient fallbacks.",
		Targets:     "Reads `subscriptions` and `jobs` collections, calls `auth-service` and `chat-service` internal overview endpoints. Ships security audit event.",
	},
	"GET /users/admin/overview/trends": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Alias for /admin/overview/trends; compares the last seven days with the seven before.",
		Targets:     "Reads `jobs` and `subscriptions` collections, calls `auth-service` and `chat-service` internal overview endpoints.",
	},
	"GET /admin/overview/trends": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Compares the last seven days with the seven before: jobs, delivery time, delivered value (managers), accounts, tickets, and the jobs of each day.",
		Targets:     "Reads `jobs` and `subscriptions` collections, calls `auth-service` and `chat-service` internal overview endpoints.",
	},
	"GET /users/admin/jobs": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Alias for /admin/jobs; paginated job lookup with filters by id, phone, actor, status, and date range.",
		Targets:     "Queries `jobs` collection, resolves phones via `auth-service`.",
	},
	"GET /admin/jobs": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Paginated job lookup with filters by id, phone, customer/owner/courier id, status, and date range.",
		Targets:     "Queries `jobs` collection, resolves phones via `auth-service`.",
	},
	"GET /users/admin/jobs/{id}": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Alias for /admin/jobs/{id}; full v2 job detail view (phones masked for support), status history, price, ratings, reconciliation flags, and notifications.",
		Targets:     "Reads `jobs` and `ratings` collections, calls `auth-service` and `notification-service`. Ships security audit event.",
	},
	"GET /admin/jobs/{id}": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Full v2 job detail view (phones masked for support), status history, price, ratings, reconciliation flags, and notifications.",
		Targets:     "Reads `jobs` and `ratings` collections, calls `auth-service` and `notification-service`. Ships security audit event.",
	},
	"POST /users/admin/jobs/cancel": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Alias for /admin/jobs/cancel; cancels a non-terminal job on behalf of admin with mandatory reason, CAS transition, escrow refund, and party notifications.",
		Targets:     "CAS update on `jobs`, refunds `wallets` escrow if funded, releases courier locks, ships security audit event.",
	},
	"POST /admin/jobs/cancel": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Cancels a non-terminal job on behalf of admin with mandatory reason, CAS transition, escrow refund, and party notifications.",
		Targets:     "CAS update on `jobs`, refunds `wallets` escrow if funded, releases courier locks, ships security audit event.",
	},
	"POST /users/admin/jobs/{id}/cancel": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Alias for /admin/jobs/{id}/cancel; cancels a non-terminal job by ID on behalf of admin with mandatory reason.",
		Targets:     "CAS update on `jobs`, refunds `wallets` escrow if funded, releases courier locks, ships security audit event.",
	},
	"POST /admin/jobs/{id}/cancel": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Cancels a non-terminal job by ID on behalf of admin with mandatory reason, CAS transition, escrow refund, and party notifications.",
		Targets:     "CAS update on `jobs`, refunds `wallets` escrow if funded, releases courier locks, ships security audit event.",
	},
	"POST /users/admin/jobs/complete-stuck-cod": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Alias for /admin/jobs/complete-stuck-cod; marks a stuck COD job completed using the FIX-COD-RECON path.",
		Targets:     "CAS update on `jobs`, calculates cash, flags distance_review with source repair, releases courier lock, ships security audit event.",
	},
	"POST /admin/jobs/complete-stuck-cod": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Marks a stuck COD job completed using the FIX-COD-RECON path with mandatory reason, CAS transition, cash calculation, and party notifications.",
		Targets:     "CAS update on `jobs`, calculates cash, flags distance_review with source repair, releases courier lock, ships security audit event.",
	},
	"POST /users/admin/jobs/{id}/complete-stuck-cod": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Alias for /admin/jobs/{id}/complete-stuck-cod; marks a stuck COD job by ID completed using the FIX-COD-RECON path.",
		Targets:     "CAS update on `jobs`, calculates cash, flags distance_review with source repair, releases courier lock, ships security audit event.",
	},
	"POST /admin/jobs/{id}/complete-stuck-cod": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Marks a stuck COD job by ID completed using the FIX-COD-RECON path with mandatory reason, CAS transition, cash calculation, and party notifications.",
		Targets:     "CAS update on `jobs`, calculates cash, flags distance_review with source repair, releases courier lock, ships security audit event.",
	},
	"GET /users/admin/services": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Alias for /admin/services; lists marketplace services for reviewer moderation with search and status filters.",
		Targets:     "Reads `services` collection. Ships security audit event.",
	},
	"GET /admin/services": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Lists marketplace services for reviewer moderation with filters by tenant, name, has_photo, and hidden status.",
		Targets:     "Reads `services` collection. Ships security audit event.",
	},
	"GET /users/admin/services/{id}": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Alias for /admin/services/{id}; one service with its job counts and its owner's subscription.",
		Targets:     "Reads `services`, `jobs` and `subscriptions`. Ships security audit event.",
	},
	"GET /admin/services/{id}": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "One service with its job counts and its owner's subscription.",
		Targets:     "Reads `services`, `jobs` and `subscriptions`. Ships security audit event.",
	},
	"GET /users/admin/services/{id}/photo": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Alias for /admin/services/{id}/photo; the photo of one service.",
		Targets:     "Reads `services` and the photo from object storage.",
	},
	"GET /admin/services/{id}/photo": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "The photo of one service, for a reviewer who has no app token.",
		Targets:     "Reads `services` and the photo from object storage.",
	},
	"GET /users/admin/accounts/{id}": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Alias for /admin/accounts/{id}; jobs, ratings, services, subscription, wallet and masked payout requests of one account; money needs `money.view` (ADR-0033).",
		Targets:     "Reads `jobs`, `ratings`, `services`, `subscriptions`, `wallets` and `payout_requests`. Ships security audit event.",
	},
	"GET /admin/accounts/{id}": {
		Permissions: "Reviewer Token (level: support) & `X-Internal-Token`",
		Function:    "Jobs, ratings, services, subscription, wallet and masked payout requests of one account; money needs `money.view` (ADR-0033).",
		Targets:     "Reads `jobs`, `ratings`, `services`, `subscriptions`, `wallets` and `payout_requests`. Ships security audit event.",
	},
	"POST /users/admin/services/hide": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Alias for /admin/services/hide; hides a service from marketplace with mandatory reason and notifies owner.",
		Targets:     "Updates `services` collection, ships security audit event, dispatches notification to tenant owner.",
	},
	"POST /admin/services/hide": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Hides a service from the public marketplace with mandatory reason, CAS update, and notifies owner.",
		Targets:     "Updates `services` collection, ships security audit event, dispatches notification to tenant owner.",
	},
	"POST /users/admin/services/{id}/hide": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Alias for /admin/services/{id}/hide; hides a service by ID with mandatory reason and notifies owner.",
		Targets:     "Updates `services` collection, ships security audit event, dispatches notification to tenant owner.",
	},
	"POST /admin/services/{id}/hide": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Hides a service by ID from the public marketplace with mandatory reason, CAS update, and notifies owner.",
		Targets:     "Updates `services` collection, ships security audit event, dispatches notification to tenant owner.",
	},
	"POST /users/admin/services/unhide": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Alias for /admin/services/unhide; restores a hidden service to the marketplace with mandatory reason.",
		Targets:     "Updates `services` collection, ships security audit event, dispatches notification to tenant owner.",
	},
	"POST /admin/services/unhide": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Restores a hidden service to the marketplace with mandatory reason, CAS update, and notifies owner.",
		Targets:     "Updates `services` collection, ships security audit event, dispatches notification to tenant owner.",
	},
	"POST /users/admin/services/{id}/unhide": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Alias for /admin/services/{id}/unhide; restores a hidden service by ID to the marketplace.",
		Targets:     "Updates `services` collection, ships security audit event, dispatches notification to tenant owner.",
	},
	"POST /admin/services/{id}/unhide": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Restores a hidden service by ID to the marketplace with mandatory reason, CAS update, and notifies owner.",
		Targets:     "Updates `services` collection, ships security audit event, dispatches notification to tenant owner.",
	},
	"POST /users/admin/services/photo/remove": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Alias for /admin/services/photo/remove; deletes stored photo object via existing delete path and clears photo_url.",
		Targets:     "Deletes storage object, updates `services` collection, ships security audit event, notifies owner.",
	},
	"POST /admin/services/photo/remove": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Deletes a service's stored photo object via the existing delete path, clears photo_url, and notifies owner.",
		Targets:     "Deletes storage object, updates `services` collection, ships security audit event, notifies owner.",
	},
	"POST /users/admin/services/{id}/photo/remove": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Alias for /admin/services/{id}/photo/remove; deletes stored photo object by service ID.",
		Targets:     "Deletes storage object, updates `services` collection, ships security audit event, notifies owner.",
	},
	"POST /admin/services/{id}/photo/remove": {
		Permissions: "Reviewer Token (level: manager) & `X-Internal-Token`",
		Function:    "Deletes stored photo object by service ID via existing delete path, clears photo_url, and notifies owner.",
		Targets:     "Deletes storage object, updates `services` collection, ships security audit event, notifies owner.",
	},
	"POST /users/employee/location": {
		Permissions: "Employee JWT",
		Function:    "Updates employee standalone availability GPS coordinates and heartbeat for proximity-based cascade dispatch.",
		Targets:     "Updates `employee_locations` collection and Redis geo cache.",
	},
	"GET /users/employees/available": {
		Permissions: "Owner, Customer, or Employee JWT / Internal Service Token",
		Function:    "GetAvailableEmployees returns active, available employee location records for a tenant updated within the freshness window.",
		Targets:     "Queries `employee_locations` collection by `tenant_id` and freshness threshold.",
	},

	"POST /users/jobs/propose-price": {
		Permissions: "Customer or Employee JWT",
		Function:    "ProposePrice proposes a custom price for a negotiable transport job.",
		Targets:     "Reads services and jobs, updates proposed_price, proposed_by, proposal_expires_at, and job status.",
	},
	"POST /users/jobs/respond-price": {
		Permissions: "Customer or Employee JWT",
		Function:    "RespondPrice accepts or declines a price proposal for a transport job.",
		Targets:     "Updates jobs agreed_price, status (active or cancelled), and cancellation_reason.",
	},
	"POST /users/jobs/request-cancellation": {
		Permissions: "Employee JWT (assigned employee only)",
		Function:    "RequestCancellation submits an employee cancellation request for owner approval; job status is unchanged.",
		Targets:     "Updates `jobs` cancellation_request_* fields. Dispatches owner notification.",
	},
	"POST /users/jobs/respond-cancellation": {
		Permissions: "Owner JWT (job owner only)",
		Function:    "RespondCancellation accepts (cancels via the shared CancelJob implementation) or declines a pending employee cancellation request.",
		Targets:     "Updates `jobs` collection (CAS on pending), `wallets`/`ledger` on accept, dispatches employee notification.",
	},
	"POST /users/employee/jobs/{id}/accept": {
		Permissions: "Employee JWT",
		Function:    "Accepts an active dispatch offer, calculates final distance pricing from courier location, and activates job.",
		Targets:     "Updates `jobs` collection, updates `wallets` (for escrow locking), dispatches notification.",
	},
	"POST /users/employee/jobs/{id}/decline": {
		Permissions: "Employee JWT",
		Function:    "Declines an active dispatch offer and advances the cascade immediately to the next courier.",
		Targets:     "Updates `jobs` collection, queries `employee_locations`, dispatches next offer notification.",
	},
	"POST /users/employee/jobs/accept": {
		Permissions: "Employee JWT",
		Function:    "Accepts an active dispatch offer, calculates final distance pricing from courier location, and activates job.",
		Targets:     "Updates `jobs` collection, updates `wallets` (for escrow locking), dispatches notification.",
	},
	"POST /users/employee/jobs/decline": {
		Permissions: "Employee JWT",
		Function:    "Declines an active dispatch offer and advances the cascade immediately to the next courier.",
		Targets:     "Updates `jobs` collection, queries `employee_locations`, dispatches next offer notification.",
	},
	"GET /chat/tickets/mine": {
		Permissions: "User JWT",
		Function:    "Lists support tickets submitted by the authenticated customer, sorted newest first.",
		Targets:     "Queries `complaint_tickets` collection by `customer_id`. Paginated.",
	},
	"GET /tickets/mine": {
		Permissions: "User JWT",
		Function:    "Lists support tickets submitted by the authenticated customer, sorted newest first.",
		Targets:     "Queries `complaint_tickets` collection by `customer_id`. Paginated.",
	},
	"POST /auth/internal/device-token/unregister": {
		Permissions: "`X-Internal-Token`",
		Function:    "Removes a push device token that FCM reports as stale from every user that holds it. Idempotent. Called by `notification-service`.",
		Targets:     "Updates `users.device_tokens`.",
	},
	"GET /chat/internal/admin-audit": {
		Permissions: "`X-Internal-Token`",
		Function:    "Returns this service's admin audit records with the matching total to `auth-service`, which merges them into `GET /admin/audit`. Filters: actor_id, action, target_id, from, to (RFC 3339), limit (1-1000, default 100).",
		Targets:     "Reads `admin_audit` collection.",
	},
	"GET /notifications/internal/admin-audit": {
		Permissions: "`X-Internal-Token`",
		Function:    "Returns this service's admin audit records with the matching total to `auth-service`, which merges them into `GET /admin/audit`. Filters: actor_id, action, target_id, from, to (RFC 3339), limit (1-1000, default 100).",
		Targets:     "Reads `admin_audit` collection.",
	},
	"GET /users/internal/admin-audit": {
		Permissions: "`X-Internal-Token`",
		Function:    "Returns this service's admin audit records with the matching total to `auth-service`, which merges them into `GET /admin/audit`. Filters: actor_id, action, target_id, from, to (RFC 3339), limit (1-1000, default 100).",
		Targets:     "Reads `admin_audit` collection.",
	},
	"GET /users/geo/autocomplete": {
		Permissions: "User JWT",
		Function:    "Returns up to 5 Egypt-biased address suggestions for `q` (3-100 characters). Limited to 30 requests per user per minute.",
		Targets:     "Downstream: Google Places API (New). Rate-limit counter in Redis.",
	},
	"GET /users/geo/place": {
		Permissions: "User JWT",
		Function:    "Resolves coordinates and address details for a Google `place_id` and closes the autocomplete session. Limited to 20 requests per user per minute.",
		Targets:     "Downstream: Google Places API (New). Rate-limit counter in Redis.",
	},
	"GET /users/geo/reverse": {
		Permissions: "User JWT",
		Function:    "Resolves a readable address and area from `lat` and `lng`. Limited to 30 requests per user per minute.",
		Targets:     "Downstream: Google Geocoding API. Rate-limit counter in Redis.",
	},
	"POST /users/jobs/pickup": {
		Permissions: "Employee JWT (assigned courier only)",
		Function:    "Confirms the physical pickup of an active job that is heading to pickup, and takes a new ETA for the remaining leg (ADR-0028 §2.9).",
		Targets:     "CAS update on `jobs` (`sub_status`, ETA, status history). Dispatches customer notification.",
	},
	"POST /users/jobs/quote": {
		Permissions: "Customer JWT",
		Function:    "Returns the fare, distance and duration of a trip before booking, by road distance or a straight-line estimate. Nothing is stored. Limited to 20 requests per user per minute.",
		Targets:     "Reads `services` collection and the tenant's subscription state. Downstream: Google Routes API. Rate-limit counter in Redis.",
	},
	"GET /users/services/photo": {
		Permissions: "User JWT (any role)",
		Function:    "Streams a service photo by `key` or service `id`, with an ETag for revalidation.",
		Targets:     "Reads `services` collection and the stored photo object.",
	},
	"POST /users/services/photo": {
		Permissions: "Owner JWT (KYC Approved, paid tier)",
		Function:    "Uploads a JPEG or PNG service photo of up to 5 MB, for an existing service of the owner or before the service is created.",
		Targets:     "Downstream: calls `auth-service/auth/user`. Writes the photo object; for an existing service updates `services.photo_url` and deletes the old object.",
	},
	"GET /users/services/": {
		Permissions: "`/{id}`: Public; `/{id}/photo`: User JWT (any role)",
		Function:    "`/{id}` returns one service; `/{id}/photo` streams its photo, with an ETag for revalidation.",
		Targets:     "Reads `services` collection and, for `/{id}/photo`, the stored photo object.",
	},
	"POST /users/services/": {
		Permissions: "Owner JWT (KYC Approved, paid tier)",
		Function:    "`/{id}/photo` uploads a JPEG or PNG photo of up to 5 MB for the owner's service.",
		Targets:     "Downstream: calls `auth-service/auth/user`. Writes the photo object, updates `services.photo_url` and deletes the old object.",
	},
}

// HandlerFuncInfo parses a file's AST to gather functions and their comments
type HandlerFuncInfo struct {
	Name string
	Body *ast.BlockStmt
	Doc  string
}

// ParseHandlers parses Go files in the handler directory and extracts functions
func ParseHandlers(dirPath string) (map[string]HandlerFuncInfo, error) {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, dirPath, func(fi os.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, parser.ParseComments)
	if err != nil {
		return nil, err
	}

	handlers := make(map[string]HandlerFuncInfo)
	for _, pkg := range pkgs {
		for _, file := range pkg.Files {
			for _, decl := range file.Decls {
				funcDecl, ok := decl.(*ast.FuncDecl)
				if !ok {
					continue
				}
				name := funcDecl.Name.Name
				var docText string
				if funcDecl.Doc != nil {
					docText = funcDecl.Doc.Text()
				}
				handlers[name] = HandlerFuncInfo{
					Name: name,
					Body: funcDecl.Body,
					Doc:  docText,
				}
			}
		}
	}
	return handlers, nil
}

// GenerateEndpointsList parses the RegisterRoutes functions and extracts endpoint definitions
func GenerateEndpointsList(repoRoot string) ([]Endpoint, error) {
	var endpoints []Endpoint

	// Add api-gateway static endpoints
	endpoints = append(endpoints, Endpoint{Method: "GET", Path: "/health", Service: "api-gateway", Permissions: "Public", Function: "Public gateway health status.", Targets: "None.", HandlerName: "GatewayHealth"})
	endpoints = append(endpoints, Endpoint{Method: "GET", Path: "/health/internal", Service: "api-gateway", Permissions: "`X-Internal-Token`", Function: "Returns circuit breaker metrics.", Targets: "Reads breaker memory.", HandlerName: "GatewayInternalHealth"})
	endpoints = append(endpoints, Endpoint{Method: "GET", Path: "/api/v1/admin/version-config", Service: "api-gateway", Permissions: "`X-Admin-Token`", Function: "Fetches current mobile client minimum and latest version enforcement configuration.", Targets: "Reads platform_versions collection in gateway database.", HandlerName: "GetVersionConfig"})
	endpoints = append(endpoints, Endpoint{Method: "PUT", Path: "/api/v1/admin/version-config", Service: "api-gateway", Permissions: "`X-Admin-Token`", Function: "Updates mobile client minimum and latest version enforcement configuration.", Targets: "Updates platform_versions collection in gateway database.", HandlerName: "UpdateVersionConfig"})
	endpoints = append(endpoints, Endpoint{Method: "GET", Path: "/admin/version", Service: "api-gateway", Permissions: "Reviewer Token (level: admin) & `X-Internal-Token`", Function: "Fetches mobile client version policy for reviewer console oversight (ADR-0023).", Targets: "Reads platform_versions collection in gateway database.", HandlerName: "GetReviewerVersionConfig"})
	endpoints = append(endpoints, Endpoint{Method: "PUT", Path: "/admin/version", Service: "api-gateway", Permissions: "Reviewer Token (level: admin) & `X-Internal-Token`", Function: "Updates mobile client version policy from reviewer console with mandatory audit reason (ADR-0023).", Targets: "Updates platform_versions collection in gateway database.", HandlerName: "UpdateReviewerVersionConfig"})
	endpoints = append(endpoints, Endpoint{Method: "GET", Path: "/", Service: "api-gateway", Permissions: "Public", Function: "Root index.", Targets: "None.", HandlerName: "GatewayIndex"})

	services := []struct {
		Name     string
		FilePath string
		Handlers string
	}{
		{"auth-service", "services/auth-service/internal/handlers/auth.go", "services/auth-service/internal/handlers"},
		{"chat-service", "services/chat-service/internal/handlers/chat.go", "services/chat-service/internal/handlers"},
		{"notification-service", "services/notification-service/internal/handlers/handlers.go", "services/notification-service/internal/handlers"},
		{"user-service", "services/user-service/internal/handlers/handlers.go", "services/user-service/internal/handlers"},
	}

	for _, s := range services {
		fullPath := filepath.Join(repoRoot, s.FilePath)
		handlersDir := filepath.Join(repoRoot, s.Handlers)

		// Parse the handlers package to find doc comments and bodies
		funcMap, err := ParseHandlers(handlersDir)
		if err != nil {
			return nil, fmt.Errorf("failed to parse handler files in %s: %w", handlersDir, err)
		}

		fset := token.NewFileSet()
		node, err := parser.ParseFile(fset, fullPath, nil, parser.ParseComments)
		if err != nil {
			return nil, fmt.Errorf("failed to parse file %s: %w", s.FilePath, err)
		}

		// Find RegisterRoutes function
		var regFunc *ast.FuncDecl
		for _, decl := range node.Decls {
			f, ok := decl.(*ast.FuncDecl)
			if ok && f.Name.Name == "RegisterRoutes" {
				regFunc = f
				break
			}
		}

		if regFunc == nil {
			return nil, fmt.Errorf("RegisterRoutes function not found in %s", s.FilePath)
		}

		// Traverse RegisterRoutes body to find HandleFunc calls
		ast.Inspect(regFunc.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}

			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "HandleFunc" {
				return true
			}

			// Must have at least 2 args: path and handler
			if len(call.Args) < 2 {
				return true
			}

			// 1. Get Path (arg 0)
			pathLit, ok := call.Args[0].(*ast.BasicLit)
			if !ok || pathLit.Kind != token.STRING {
				return true
			}
			pathVal := strings.Trim(pathLit.Value, "\"")

			// 2. Get Handler Info (arg 1)
			handlerArg := call.Args[1]

			// Case A: inline function (like /users/services)
			if funcLit, ok := handlerArg.(*ast.FuncLit); ok {
				// Let's inspect the switch/ifs inside the inline function to get ListServices/CreateService
				ast.Inspect(funcLit.Body, func(sub ast.Node) bool {
					caseClause, ok := sub.(*ast.CaseClause)
					if !ok {
						return true
					}
					// Check for http.MethodXXX in List
					for _, expr := range caseClause.List {
						selExpr, ok := expr.(*ast.SelectorExpr)
						if !ok {
							continue
						}
						var method string
						switch selExpr.Sel.Name {
						case "MethodGet":
							method = "GET"
						case "MethodPost":
							method = "POST"
						case "MethodPut":
							method = "PUT"
						case "MethodPatch":
							method = "PATCH"
						case "MethodDelete":
							method = "DELETE"
						}
						if method == "" {
							continue
						}

						// Look for the call inside body
						for _, stmt := range caseClause.Body {
							exprStmt, ok := stmt.(*ast.ExprStmt)
							if !ok {
								continue
							}
							subCall, ok := exprStmt.X.(*ast.CallExpr)
							if !ok {
								continue
							}
							subSel, ok := subCall.Fun.(*ast.SelectorExpr)
							if !ok {
								continue
							}
							handlerName := subSel.Sel.Name

							ep := makeEndpoint(method, pathVal, s.Name, handlerName, funcMap)
							endpoints = append(endpoints, ep)
						}
					}
					return true
				})
				return true
			}

			// Case B: selector expression (like a.Signup, c.HandleWebSocket)
			if selExpr, ok := handlerArg.(*ast.SelectorExpr); ok {
				handlerName := selExpr.Sel.Name

				// Let's also search for `/health` and `/` routes and append service name if ambiguity exists
				lookupPath := pathVal
				if pathVal == "/health" || pathVal == "/" {
					lookupPath = fmt.Sprintf("%s (%s)", pathVal, s.Name)
				}

				// Infer method from handler function name prefix by default, then override if known
				method := "GET"
				if strings.HasPrefix(handlerName, "Create") || strings.HasPrefix(handlerName, "Upload") || strings.HasPrefix(handlerName, "Post") || strings.HasPrefix(handlerName, "Signup") || strings.HasPrefix(handlerName, "Login") || strings.HasPrefix(handlerName, "Verify") || strings.HasPrefix(handlerName, "Refresh") || strings.HasPrefix(handlerName, "Toggle") || strings.HasPrefix(handlerName, "Simulate") || strings.HasPrefix(handlerName, "Rate") || strings.HasPrefix(handlerName, "WalletDeposit") || strings.HasPrefix(handlerName, "Subscription") || strings.HasPrefix(handlerName, "Broadcast") || strings.HasPrefix(handlerName, "Send") || strings.HasPrefix(handlerName, "HandleResolveTicket") || strings.HasPrefix(handlerName, "Mark") {
					method = "POST"
				}

				// Check actual code for method override if checks exist inside the body
				if m := guardedMethod(handlerName, funcMap); m != "" {
					method = m
				}

				ep := makeEndpoint(method, lookupPath, s.Name, handlerName, funcMap)
				endpoints = append(endpoints, ep)
				return true
			}

			return true
		})
	}

	return endpoints, nil
}

// guardedMethod returns the HTTP method a handler checks r.Method against, or
// "" when it checks none. A handler that leaves the check to a helper of the
// same package (one it passes r to) gets the method that helper checks.
func guardedMethod(handlerName string, funcMap map[string]HandlerFuncInfo) string {
	info, found := funcMap[handlerName]
	if !found || info.Body == nil {
		return ""
	}
	if m := methodCheckedIn(info.Body); m != "" {
		return m
	}
	method := ""
	ast.Inspect(info.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || method != "" {
			return method == ""
		}
		passesRequest := false
		for _, arg := range call.Args {
			if id, ok := arg.(*ast.Ident); ok && id.Name == "r" {
				passesRequest = true
			}
		}
		if !passesRequest {
			return true
		}
		var name string
		switch fun := call.Fun.(type) {
		case *ast.Ident:
			name = fun.Name
		case *ast.SelectorExpr:
			name = fun.Sel.Name
		}
		if helper, ok := funcMap[name]; ok && helper.Body != nil {
			method = methodCheckedIn(helper.Body)
		}
		return method == ""
	})
	return method
}

// methodCheckedIn returns the method of the last r.Method == or !=
// http.MethodXXX comparison in body, or "" when there is none.
func methodCheckedIn(body *ast.BlockStmt) string {
	method := ""
	ast.Inspect(body, func(n ast.Node) bool {
		binExpr, ok := n.(*ast.BinaryExpr)
		if !ok || (binExpr.Op != token.NEQ && binExpr.Op != token.EQL) {
			return true
		}
		left, ok := binExpr.X.(*ast.SelectorExpr)
		if !ok || left.Sel.Name != "Method" {
			return true
		}
		if right, ok := binExpr.Y.(*ast.SelectorExpr); ok && strings.HasPrefix(right.Sel.Name, "Method") {
			method = strings.ToUpper(strings.TrimPrefix(right.Sel.Name, "Method"))
		}
		return true
	})
	return method
}

func makeEndpoint(method, path, service, handlerName string, funcMap map[string]HandlerFuncInfo) Endpoint {
	// Look up in known endpoints map
	lookupKey := path
	if !strings.Contains(lookupKey, " /") {
		lookupKey = fmt.Sprintf("%s %s", method, path)
	}

	info, exists := KnownEndpoints[lookupKey]
	if exists {
		// Clean up displayed path (remove suffix like `(auth-service)`)
		cleanPath := path
		if idx := strings.Index(cleanPath, " ("); idx != -1 {
			cleanPath = cleanPath[:idx]
		}
		return Endpoint{
			Method:      method,
			Path:        cleanPath,
			Service:     service,
			Permissions: info.Permissions,
			Function:    info.Function,
			Targets:     info.Targets,
			HandlerName: handlerName,
		}
	}

	// Dynamic fallback using AST analysis on the handler function
	permissions := "<!-- TODO: verify manually -->"
	function := "<!-- TODO: verify manually -->"
	targets := "<!-- TODO: verify manually -->"

	if hInfo, found := funcMap[handlerName]; found {
		// Use doc comment for function
		if hInfo.Doc != "" {
			lines := strings.Split(hInfo.Doc, "\n")
			for _, line := range lines {
				line = strings.TrimSpace(line)
				if line == "" || strings.HasPrefix(line, "Accepts:") || strings.HasPrefix(line, "Roles:") {
					continue
				}
				if function == "<!-- TODO: verify manually -->" {
					function = line
				}
			}
		}

		// Analyze body AST for authentication checks
		if hInfo.Body != nil {
			var hasInternalToken, hasReviewerToken, hasJWT, hasEmployee, hasOwner, hasKYCApproved bool
			ast.Inspect(hInfo.Body, func(sub ast.Node) bool {
				call, ok := sub.(*ast.CallExpr)
				if !ok {
					// Check header Get values
					if sel, ok := sub.(*ast.SelectorExpr); ok {
						if sel.Sel.Name == "RoleEmployee" {
							hasEmployee = true
						} else if sel.Sel.Name == "RoleOwner" {
							hasOwner = true
						}
					}
					// Check for "X-Internal-Token" literal
					if lit, ok := sub.(*ast.BasicLit); ok && lit.Kind == token.STRING {
						if lit.Value == `"X-Internal-Token"` {
							hasInternalToken = true
						} else if lit.Value == `"X-Reviewer-Token"` {
							hasReviewerToken = true
						}
					}
					return true
				}
				funSel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					if id, ok := call.Fun.(*ast.Ident); ok {
						if id.Name == "resolveToken" || id.Name == "resolveRequester" {
							hasJWT = true
						}
					}
					return true
				}
				switch funSel.Sel.Name {
				case "authenticateUser":
					hasJWT = true
				case "authenticateHeader":
					hasJWT = true
				case "authenticateReviewer":
					hasReviewerToken = true
					hasInternalToken = true
				case "ValidateToken":
					hasJWT = true
				case "verifyEmployeeAssignment":
					hasJWT = true
				case "verifyEmployee":
					hasEmployee = true
				}
				return true
			})

			// Check role/permissions combinations
			if hasReviewerToken && hasInternalToken {
				permissions = "Reviewer Token & `X-Internal-Token`"
			} else if hasInternalToken && hasJWT {
				permissions = "`X-Internal-Token` OR User JWT"
			} else if hasInternalToken {
				permissions = "`X-Internal-Token`"
			} else if hasJWT {
				if hasEmployee {
					permissions = "Employee JWT"
				} else if hasOwner {
					if hasKYCApproved {
						permissions = "Owner JWT (KYC Approved)"
					} else {
						permissions = "Owner JWT"
					}
				} else {
					permissions = "User JWT"
				}
			} else {
				permissions = "Public"
			}
		}
	}

	return Endpoint{
		Method:      method,
		Path:        path,
		Service:     service,
		Permissions: permissions,
		Function:    function,
		Targets:     targets,
		HandlerName: handlerName,
	}
}

// GenerateMarkdownTable builds the table string
func GenerateMarkdownTable(endpoints []Endpoint) string {
	// Sort by Service, then Path, then Method
	sort.Slice(endpoints, func(i, j int) bool {
		if endpoints[i].Service != endpoints[j].Service {
			return endpoints[i].Service < endpoints[j].Service
		}
		if endpoints[i].Path != endpoints[j].Path {
			return endpoints[i].Path < endpoints[j].Path
		}
		return endpoints[i].Method < endpoints[j].Method
	})

	var sb strings.Builder
	sb.WriteString("| Method + Path | Owning Service | Caller Permissions | Core Functionality | Read / Write Target & Downstream Actions |\n")
	sb.WriteString("| :--- | :--- | :--- | :--- | :--- |\n")
	for _, ep := range endpoints {
		sb.WriteString(fmt.Sprintf("| **`%s %s`** | `%s` | %s | %s | %s |\n", ep.Method, ep.Path, ep.Service, ep.Permissions, ep.Function, ep.Targets))
	}
	return sb.String()
}

// UpdateApplicationMap replaces the generated block and Git SHA in docs/APPLICATION_MAP.md
func UpdateApplicationMap(repoRoot string, checkOnly bool) (bool, string, error) {
	mapPath := filepath.Join(repoRoot, "docs", "APPLICATION_MAP.md")
	// #nosec G304 //nolint:gosec -- mapPath is a fixed path within repository root, not user-controlled
	contentBytes, err := os.ReadFile(mapPath)
	if err != nil {
		return false, "", fmt.Errorf("failed to read %s: %w", mapPath, err)
	}
	content := string(contentBytes)

	// Generate the endpoint list and markdown table
	endpoints, err := GenerateEndpointsList(repoRoot)
	if err != nil {
		return false, "", fmt.Errorf("failed to generate endpoints list: %w", err)
	}
	newTable := GenerateMarkdownTable(endpoints)

	// Replace the table block between markers
	startMarker := "<!-- GENERATED:ENDPOINTS:START -->"
	endMarker := "<!-- GENERATED:ENDPOINTS:END -->"

	startIdx := strings.Index(content, startMarker)
	endIdx := strings.Index(content, endMarker)
	if startIdx == -1 || endIdx == -1 || startIdx >= endIdx {
		return false, "", fmt.Errorf("could not find GENERATED:ENDPOINTS markers in %s", mapPath)
	}

	beforeBlock := content[:startIdx+len(startMarker)]
	afterBlock := content[endIdx:]

	// Construct new content with new table
	updatedContent := beforeBlock + "\n" + newTable + afterBlock

	// Retrieve current HEAD short SHA
	cmd := exec.Command("git", "rev-parse", "--short", "HEAD")
	cmd.Dir = repoRoot
	shaBytes, err := cmd.Output()
	var currentSHA string
	if err == nil {
		currentSHA = strings.TrimSpace(string(shaBytes))
	} else {
		// Fallback to searching the existing short SHA in the document
		shaRegex := regexp.MustCompile(`as of Git commit: \*\*` + "`" + `([0-9a-f]{7})` + "`" + `\*\*`)
		matches := shaRegex.FindStringSubmatch(content)
		if len(matches) > 1 {
			currentSHA = matches[1]
		} else {
			currentSHA = "unknown"
		}
	}

	// Update the short SHA note at the top
	shaRegex := regexp.MustCompile(`as of Git commit: \*\*` + "`" + `[0-9a-f]{7}` + "`" + `\*\*`)
	updatedContent = shaRegex.ReplaceAllString(updatedContent, fmt.Sprintf("as of Git commit: **`%s`**", currentSHA))

	// When checking only (dry-run/test), normalize the SHA line before
	// comparing so the freshness test catches real endpoint-table drift
	// without false-positives from the inherently-circular commit SHA stamp.
	if checkOnly {
		shaStripRe := regexp.MustCompile(`as of Git commit: \*\*` + "`" + `[0-9a-f]{7}` + "`" + `\*\*`)
		placeholder := "as of Git commit: **`XXXXXXX`**"
		if shaStripRe.ReplaceAllString(content, placeholder) == shaStripRe.ReplaceAllString(updatedContent, placeholder) {
			return false, content, nil
		}
	} else if content == updatedContent {
		return false, content, nil
	}

	if !checkOnly {
		// #nosec G703 G306 //nolint:gosec -- mapPath is a fixed path within repo, and 0644 permission is correct for public documentation
		err = os.WriteFile(mapPath, []byte(updatedContent), 0644)
		if err != nil {
			return false, "", fmt.Errorf("failed to write updated application map: %w", err)
		}
	}

	return true, updatedContent, nil
}
