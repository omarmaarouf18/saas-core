package handlers

import (
	"net/http"
	"sync"

	"github.com/project/shared/infra/handlerutil"
	"github.com/project/shared/infra/reviewerauth"
)

// AdminOverviewResponse is the aggregated JSON response for GET /admin/overview.
// A number that the reviewer has no permission for is left out.
type AdminOverviewResponse struct {
	PendingKYBKYE               any            `json:"pending_kyb_kye,omitempty"`
	PendingPaymentSubscriptions *int64         `json:"pending_payment_subscriptions,omitempty"`
	OpenTickets                 any            `json:"open_tickets,omitempty"`
	AssignedTickets             any            `json:"assigned_tickets,omitempty"`
	GPSDisputes                 *int64         `json:"gps_disputes,omitempty"`
	StuckCODJobs                *int64         `json:"stuck_cod_jobs,omitempty"`
	JobsToday                   map[string]int `json:"jobs_today,omitzero"`
	NewAccountsToday            any            `json:"new_accounts_today,omitempty"`
	NewAccounts7d               any            `json:"new_accounts_7d,omitempty"`
	SuspendedAccounts           any            `json:"suspended_accounts,omitempty"`
}

// AdminOverview handles GET /admin/overview & GET /users/admin/overview.
// Aggregates user-service data (pending subscriptions, GPS disputes, stuck COD jobs, jobs today)
// with auth-service and chat-service internal statistics using resilient timeouts and "unavailable" fallbacks.
func (u *UserService) AdminOverview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	reviewer, ok := u.requireReviewer(w, r, reviewerauth.SignedIn)
	if !ok {
		return
	}

	ctx := r.Context()

	// 1. Fetch user-service local metrics
	pendingSubs, gpsDisputes, stuckCODJobs, jobsToday, err := u.store.GetOverviewStats(ctx)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to get overview stats", err)
		return
	}

	// 2. Fetch auth-service and chat-service metrics concurrently with timeouts
	var (
		pendingKYC        any = "unavailable"
		newAccountsToday  any = "unavailable"
		newAccounts7d     any = "unavailable"
		suspendedAccounts any = "unavailable"
		openTickets       any = "unavailable"
		assignedTickets   any = "unavailable"
	)

	authBase, chatBase := u.authServiceURL, u.chatServiceURL
	if authBase == "" {
		authBase = "http://localhost:3002"
	}
	if chatBase == "" {
		chatBase = "http://localhost:3003"
	}
	var wg sync.WaitGroup
	wg.Go(func() {
		if stats := internalStats(ctx, u.authClient, authBase, "/auth/internal/overview-stats", u.internalServiceToken); stats != nil {
			pendingKYC, newAccountsToday = stats["pending_kyb_kye"], stats["new_accounts_today"]
			newAccounts7d, suspendedAccounts = stats["new_accounts_7d"], stats["suspended_accounts"]
		}
	})
	wg.Go(func() {
		if stats := internalStats(ctx, u.chatClient, chatBase, "/chat/internal/overview-stats", u.internalServiceToken); stats != nil {
			openTickets, assignedTickets = stats["open_tickets"], stats["assigned_tickets"]
		}
	})
	wg.Wait()

	handlerutil.ShipSecurityEvent(ctx, "ADMIN_OVERVIEW_VIEWED", "user-service", reviewer.ID, "", "viewed admin overview statistics", handlerutil.GetClientIP(r))

	var overview AdminOverviewResponse
	if reviewer.Can(reviewerauth.AccountsView) || reviewer.Can(reviewerauth.DocumentsView) {
		overview.PendingKYBKYE = pendingKYC
	}
	if reviewer.Can(reviewerauth.AccountsView) {
		overview.NewAccountsToday, overview.NewAccounts7d, overview.SuspendedAccounts = newAccountsToday, newAccounts7d, suspendedAccounts
	}
	if reviewer.Can(reviewerauth.SubscriptionsView) {
		overview.PendingPaymentSubscriptions = &pendingSubs
	}
	if reviewer.Can(reviewerauth.TicketsView) {
		overview.OpenTickets, overview.AssignedTickets = openTickets, assignedTickets
	}
	if reviewer.Can(reviewerauth.DisputesView) {
		overview.GPSDisputes, overview.StuckCODJobs = &gpsDisputes, &stuckCODJobs
	}
	if reviewer.Can(reviewerauth.JobsView) {
		overview.JobsToday = jobsToday
	}
	writeJSON(w, http.StatusOK, overview)
}
