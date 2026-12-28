package handlers

import (
	"net/http"
	"strings"
	"time"

	"github.com/project/auth-service/internal/models"
	"github.com/project/shared/infra/handlerutil"
	"github.com/project/shared/infra/reviewerauth"
)

// maxAccountIDs is how many accounts GET /auth/accounts?ids= looks up at once.
const maxAccountIDs = 100

// splitIDs reads a comma-separated list, without repeats, up to maxAccountIDs.
func splitIDs(raw string) []string {
	var ids []string
	seen := map[string]bool{}
	for id := range strings.SplitSeq(raw, ",") {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		if len(ids) == maxAccountIDs {
			break
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids
}

func accountItem(u *models.User) models.AccountDirectoryItem {
	return models.AccountDirectoryItem{
		ID:               u.ID,
		Email:            u.Email,
		Username:         u.Username,
		Role:             u.Role,
		KYCStatus:        u.KYCStatus,
		KYEStatus:        u.KYEStatus,
		AccountStatus:    u.EffectiveAccountStatus(),
		IsActive:         u.IsActive,
		SuspensionReason: u.SuspensionReason,
		SuspendedAt:      u.SuspendedAt,
		ReactivatedAt:    u.ReactivatedAt,
		CreatedAt:        u.CreatedAt,
	}
}

// accountProfile is what GET /auth/accounts/{id} answers: everything
// auth-service keeps about a person, except secrets.
type accountProfile struct {
	models.AccountDirectoryItem

	// Phone is masked when Hidden has contact.view.
	Phone             string                `json:"phone,omitempty"`
	SavedAddresses    []models.SavedAddress `json:"saved_addresses,omitempty"`
	FrequentAddresses []string              `json:"frequent_addresses,omitempty"`

	EmailVerified    bool                          `json:"email_verified"`
	TwoFactorEnabled bool                          `json:"two_factor_enabled"`
	SignInMethods    []string                      `json:"sign_in_methods"`
	Devices          []accountDevice               `json:"devices"`
	DeleteAfter      *time.Time                    `json:"delete_after,omitempty"`
	Documents        []string                      `json:"documents"` // which ones were uploaded
	Review           *accountReview                `json:"review,omitempty"`
	Company          *models.AccountDirectoryItem  `json:"company,omitempty"` // an employee's owner
	People           []models.AccountDirectoryItem `json:"people,omitempty"`  // an owner's employees

	Hidden []reviewerauth.Permission `json:"hidden"`
}

type accountDevice struct {
	Platform  string    `json:"platform"`
	Locale    string    `json:"locale,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

// accountReview is the last decision on the account's documents.
type accountReview struct {
	ReviewerID      string    `json:"reviewer_id"`
	ReviewedAt      time.Time `json:"reviewed_at"`
	RejectionReason string    `json:"rejection_reason,omitempty"`
}

// GetAccountProfile handles GET /auth/accounts/{id}. The documents themselves
// come from GetUserDocuments, which signs and records them.
func (a *Auth) GetAccountProfile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use GET"})
		return
	}
	reviewer, ok := a.requireReviewer(w, r, reviewerauth.AccountsView)
	if !ok {
		return
	}

	ctx := r.Context()
	u, err := a.store.GetByID(ctx, strings.TrimSpace(r.PathValue("id")))
	if err != nil {
		writeStoreUnavailable(w, r, err)
		return
	}
	if u == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user not found"})
		return
	}

	id := reviewer.Identity()
	p := accountProfile{
		AccountDirectoryItem: accountItem(u),
		Phone:                reviewerauth.MaskPhone(u.Phone),
		EmailVerified:        u.OTPVerified,
		TwoFactorEnabled:     u.Is2FAEnabled(),
		SignInMethods:        u.WithSignInMethods().SignInMethods,
		Devices:              make([]accountDevice, 0, len(u.DeviceTokens)),
		DeleteAfter:          u.DeleteAfter,
		Documents:            uploadedDocuments(u),
		Hidden:               id.Hidden(reviewerauth.ContactView, reviewerauth.DocumentsView),
	}
	if id.Can(reviewerauth.ContactView) {
		p.Phone, p.SavedAddresses, p.FrequentAddresses = u.Phone, u.SavedAddresses, u.FrequentAddresses
	}
	for _, d := range u.DeviceTokens {
		p.Devices = append(p.Devices, accountDevice{Platform: d.Platform, Locale: d.Locale, UpdatedAt: d.UpdatedAt})
	}
	if u.ReviewerID != "" {
		p.Review = &accountReview{ReviewerID: u.ReviewerID, ReviewedAt: u.ReviewedAt, RejectionReason: u.RejectionReason}
	}

	switch u.Role {
	case models.RoleOwner:
		employees, err := a.store.GetEmployeesByOwner(ctx, u.ID)
		if err != nil {
			handlerutil.WriteSafeError(w, r, http.StatusInternalServerError, handlerutil.ErrCodeInternal, "failed to load the people of this account", err)
			return
		}
		p.People = make([]models.AccountDirectoryItem, 0, len(employees))
		for _, e := range employees {
			p.People = append(p.People, accountItem(e))
		}
	case models.RoleEmployee:
		ownerID := u.OwnerID
		if ownerID == "" {
			ownerID = u.TenantID
		}
		owner, err := a.store.GetByID(ctx, ownerID)
		if err != nil {
			writeStoreUnavailable(w, r, err)
			return
		}
		if owner != nil {
			item := accountItem(owner)
			p.Company = &item
		}
	}

	details := "full contact details"
	if !id.Can(reviewerauth.ContactView) {
		details = "masked contact details"
	}
	handlerutil.ShipSecurityEvent(ctx, "ACCOUNT_VIEWED", "auth-service", reviewer.ID, u.ID, details, handlerutil.GetClientIP(r))
	a.recordAdminAudit(r, reviewer.ID, auditAccountView, "user", u.ID, "", details)

	writeJSON(w, http.StatusOK, p)
}

// uploadedDocuments names the documents the account has, as the "type" values
// the upload routes take.
func uploadedDocuments(u *models.User) []string {
	names := []string{}
	for _, d := range []struct{ name, key string }{
		{"id_front", u.IDFrontDoc}, {"id_back", u.IDBackDoc}, {"selfie", u.SelfieDoc}, {"business_proof", u.BusinessProofDoc},
	} {
		if d.key != "" {
			names = append(names, d.name)
		}
	}
	return names
}
