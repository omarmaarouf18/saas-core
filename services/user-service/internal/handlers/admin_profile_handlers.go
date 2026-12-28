package handlers

import (
	"context"
	"net/http"
	"strings"

	"github.com/project/shared/infra/handlerutil"
	"github.com/project/shared/infra/reviewerauth"
	"github.com/project/user-service/internal/models"
	"github.com/project/user-service/internal/store"
)

// The console shows an account or a service as one page. auth-service has who
// the person is and who they work with; these two endpoints have what they do.

// adminActivityLimit bounds the ratings, payouts and services on one page.
const adminActivityLimit = 20

type adminJobCounts struct {
	Total    int64            `json:"total"`
	ByStatus map[string]int64 `json:"by_status"`
}

type adminRatings struct {
	Average float64          `json:"average"`
	Count   int64            `json:"count"`
	Recent  []*models.Rating `json:"recent"`
}

type adminAccountActivity struct {
	UserID string `json:"user_id"`
	// Jobs is keyed by the person's part in them: customer, courier, owner.
	Jobs         map[string]adminJobCounts `json:"jobs,omitzero"`
	Ratings      adminRatings              `json:"ratings"`
	Services     []models.Service          `json:"services,omitzero"`
	ServiceCount int64                     `json:"service_count"`
	Subscription *models.Subscription      `json:"subscription,omitempty"`

	Wallet  *models.WalletResponse  `json:"wallet,omitempty"`
	Payouts []*models.PayoutRequest `json:"payouts,omitempty"`

	Hidden []reviewerauth.Permission `json:"hidden"`
}

type adminServiceDetail struct {
	Service      models.Service       `json:"service"`
	Jobs         *adminJobCounts      `json:"jobs,omitempty"`
	Subscription *models.Subscription `json:"subscription,omitempty"` // the owner's

	Hidden []reviewerauth.Permission `json:"hidden"`
}

func (u *UserService) adminJobCounts(ctx context.Context, party store.JobParty, id string) (adminJobCounts, error) {
	byStatus, err := u.store.CountJobsByStatus(ctx, party, id)
	counts := adminJobCounts{ByStatus: byStatus}
	for _, n := range byStatus {
		counts.Total += n
	}
	return counts, err
}

// AdminAccountActivity handles GET /admin/accounts/{id}: the jobs, ratings,
// services, subscription and money of one account. An id without any of them
// gets an empty answer; whether the account exists is auth-service's to say.
func (u *UserService) AdminAccountActivity(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	reviewer, ok := u.requireReviewer(w, r, reviewerauth.AccountsView)
	if !ok {
		return
	}
	ctx := r.Context()
	id := strings.TrimSpace(r.PathValue("id"))
	activity, err := u.accountActivity(ctx, id, reviewer)
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to load the account's activity", err)
		return
	}
	handlerutil.ShipSecurityEvent(ctx, "ADMIN_ACCOUNT_ACTIVITY_VIEWED", "user-service", reviewer.ID, id, "viewed account activity", handlerutil.GetClientIP(r))
	writeJSON(w, http.StatusOK, activity)
}

func (u *UserService) accountActivity(ctx context.Context, id string, reviewer *reviewerauth.Identity) (*adminAccountActivity, error) {
	a := &adminAccountActivity{
		UserID: id,
		Hidden: reviewer.Hidden(reviewerauth.JobsView, reviewerauth.ServicesView, reviewerauth.SubscriptionsView, reviewerauth.MoneyView),
	}
	var err error
	if reviewer.Can(reviewerauth.JobsView) {
		a.Jobs = map[string]adminJobCounts{}
		for name, party := range map[string]store.JobParty{
			"customer": store.JobsOfCustomer, "courier": store.JobsOfCourier, "owner": store.JobsOfOwner,
		} {
			counts, err := u.adminJobCounts(ctx, party, id)
			if err != nil {
				return nil, err
			}
			if counts.Total > 0 {
				a.Jobs[name] = counts
			}
		}
	}
	if reviewer.Can(reviewerauth.ServicesView) {
		if a.Services, a.ServiceCount, err = u.store.AdminListServices(ctx, id, "", nil, nil, 1, adminActivityLimit); err != nil {
			return nil, err
		}
	}
	if reviewer.Can(reviewerauth.SubscriptionsView) {
		if a.Subscription, err = u.store.GetSubscription(ctx, id); err != nil {
			return nil, err
		}
	}
	if a.Ratings.Average, a.Ratings.Count, err = u.store.RatingAverage(ctx, id); err != nil {
		return nil, err
	}
	if a.Ratings.Recent, err = u.store.GetRatingsForUser(ctx, id, adminActivityLimit, 0); err != nil {
		return nil, err
	}
	if a.Ratings.Recent == nil {
		a.Ratings.Recent = []*models.Rating{}
	}

	if !reviewer.Can(reviewerauth.MoneyView) {
		return a, nil
	}
	if wallet := u.store.GetWallet(ctx, id); wallet != nil {
		a.Wallet = &models.WalletResponse{
			TotalBalance: wallet.TotalBalance, EscrowBalance: wallet.EscrowBalance,
			WithdrawableBalance: wallet.WithdrawableBalance, UpdatedAt: wallet.UpdatedAt,
		}
	}
	if a.Payouts, err = u.store.GetPayoutRequests(ctx, id); err != nil {
		return nil, err
	}
	if len(a.Payouts) > adminActivityLimit {
		a.Payouts = a.Payouts[:adminActivityLimit]
	}
	// The full account is only in AdminRevealPayoutAccount, for every level.
	for _, p := range a.Payouts {
		p.AccountDetails = maskAccountDetails(p.AccountDetails)
	}
	return a, nil
}

// AdminServiceDetail handles GET /admin/services/{id}: everything a service
// has, the jobs booked on it and its owner's subscription. The people who work
// in it are its owner's (GET /auth/accounts/{tenant_id}).
func (u *UserService) AdminServiceDetail(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	reviewer, ok := u.requireReviewer(w, r, reviewerauth.ServicesView)
	if !ok {
		return
	}
	ctx := r.Context()
	service := u.store.GetServiceByID(ctx, strings.TrimSpace(r.PathValue("id")))
	if service == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "service not found"})
		return
	}
	detail := adminServiceDetail{Service: *service, Hidden: reviewer.Hidden(reviewerauth.JobsView, reviewerauth.SubscriptionsView)}
	if reviewer.Can(reviewerauth.JobsView) {
		jobs, err := u.adminJobCounts(ctx, store.JobsOfService, service.ID)
		if err != nil {
			handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to load the service's jobs", err)
			return
		}
		detail.Jobs = &jobs
	}
	if reviewer.Can(reviewerauth.SubscriptionsView) {
		subscription, err := u.store.GetSubscription(ctx, service.TenantID)
		if err != nil {
			handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to load the owner's subscription", err)
			return
		}
		detail.Subscription = subscription
	}
	handlerutil.ShipSecurityEvent(ctx, "ADMIN_SERVICE_VIEWED", "user-service", reviewer.ID, service.TenantID, "viewed service "+service.ID, handlerutil.GetClientIP(r))
	writeJSON(w, http.StatusOK, detail)
}

// AdminServicePhoto handles GET /admin/services/{id}/photo: the photo itself.
// GET /users/services/{id}/photo takes an app user's token, which the console
// does not have.
func (u *UserService) AdminServicePhoto(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if _, ok := u.requireReviewer(w, r, reviewerauth.ServicesView); !ok {
		return
	}
	service := u.store.GetServiceByID(r.Context(), strings.TrimSpace(r.PathValue("id")))
	if service == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "service not found"})
		return
	}
	u.writeServicePhoto(w, r, service.PhotoURL)
}
