package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/project/shared/infra/handlerutil"
	"github.com/project/shared/infra/resilience"
	"github.com/project/shared/infra/reviewerauth"
	"github.com/project/user-service/internal/store"
)

// AdminTrendsResponse is the answer of GET /admin/overview/trends: the last
// seven days beside the seven before them. A part that the reviewer has no
// permission for is left out, and one whose service did not answer is
// "unavailable".
type AdminTrendsResponse struct {
	Jobs           *JobTrends                `json:"jobs,omitempty"`
	DeliveredValue *Comparison               `json:"delivered_value,omitempty"`
	TopOwners      []store.OwnerDeliveries   `json:"top_owners,omitempty"`
	Subscriptions  *store.SubscriptionCounts `json:"subscriptions,omitempty"`
	Accounts       any                       `json:"accounts,omitempty"`
	Tickets        any                       `json:"tickets,omitempty"`
}

// JobTrends are the jobs of both periods and of each day.
type JobTrends struct {
	Week   *store.JobPeriod `json:"week"`
	Before *store.JobPeriod `json:"before"`
	Daily  []store.JobDay   `json:"daily"`
}

// Comparison is one figure in both periods.
type Comparison struct {
	Week   float64 `json:"week"`
	Before float64 `json:"before"`
}

// The figures of auth-service and chat-service that this answer carries.
var (
	accountTrendKeys = []string{"new_accounts_7d", "new_accounts_prev_7d", "customers", "owners", "owners_verified", "employees", "employees_verified"}
	ticketTrendKeys  = []string{"tickets_7d", "tickets_prev_7d", "resolved_7d", "resolved_prev_7d", "resolve_minutes_7d", "resolve_minutes_prev_7d", "oldest_waiting_minutes"}
)

// AdminTrends handles GET /admin/overview/trends & GET /users/admin/overview/trends.
func (u *UserService) AdminTrends(w http.ResponseWriter, r *http.Request) {
	reviewer, ok := u.requireReviewer(w, r, reviewerauth.SignedIn)
	if !ok {
		return
	}
	ctx := r.Context()

	var answer AdminTrendsResponse
	var wg sync.WaitGroup
	if reviewer.Can(reviewerauth.AccountsView) {
		wg.Go(func() {
			answer.Accounts = trendFigures(internalStats(ctx, u.authClient, u.authServiceURL, "/auth/internal/overview-stats", u.internalServiceToken), accountTrendKeys)
		})
	}
	if reviewer.Can(reviewerauth.TicketsView) {
		wg.Go(func() {
			answer.Tickets = trendFigures(internalStats(ctx, u.chatClient, u.chatServiceURL, "/chat/internal/overview-stats", u.internalServiceToken), ticketTrendKeys)
		})
	}
	err := u.fillJobTrends(ctx, reviewer, &answer)
	wg.Wait()
	if err != nil {
		handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to get overview trends", err)
		return
	}
	writeJSON(w, http.StatusOK, answer)
}

func (u *UserService) fillJobTrends(ctx context.Context, reviewer *reviewerauth.Identity, answer *AdminTrendsResponse) error {
	now := time.Now().UTC()
	weekAgo, twoWeeksAgo := now.AddDate(0, 0, -7), now.AddDate(0, 0, -14)

	if reviewer.Can(reviewerauth.SubscriptionsView) {
		counts, err := u.store.CountSubscriptions(ctx, now)
		if err != nil {
			return err
		}
		answer.Subscriptions = counts
	}
	if !reviewer.Can(reviewerauth.JobsView) {
		return nil
	}
	week, err := u.store.JobPeriodStats(ctx, weekAgo, now)
	if err != nil {
		return err
	}
	before, err := u.store.JobPeriodStats(ctx, twoWeeksAgo, weekAgo)
	if err != nil {
		return err
	}
	daily, err := u.store.JobsPerDay(ctx, twoWeeksAgo)
	if err != nil {
		return err
	}
	answer.Jobs = &JobTrends{Week: week, Before: before, Daily: daily}
	if reviewer.Can(reviewerauth.MoneyView) {
		answer.DeliveredValue = &Comparison{Week: week.Value, Before: before.Value}
	}
	if reviewer.Can(reviewerauth.AccountsView) {
		if answer.TopOwners, err = u.store.TopOwners(ctx, weekAgo, 5); err != nil {
			return err
		}
	}
	return nil
}

// trendFigures picks the figures named by keys. A service from before the
// trends sends none of them.
func trendFigures(stats map[string]int64, keys []string) any {
	figures := map[string]int64{}
	for _, key := range keys {
		if n, ok := stats[key]; ok {
			figures[key] = n
		}
	}
	if _, ok := figures[keys[1]]; !ok {
		return "unavailable"
	}
	return figures
}

// internalStats asks another service for its counts. It returns nil when that
// fails or takes longer than two seconds.
func internalStats(ctx context.Context, client *resilience.ResilienceClient, baseURL, path, token string) map[string]int64 {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(baseURL, "/")+path, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("X-Internal-Token", token)
	do := http.DefaultClient.Do
	if client != nil {
		do = client.Do
	}
	resp, err := do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	var stats map[string]int64
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&stats) != nil {
		return nil
	}
	return stats
}
