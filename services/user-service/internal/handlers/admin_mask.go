package handlers

import (
	"strings"

	"github.com/project/shared/infra/reviewerauth"
	"github.com/project/user-service/internal/models"
)

// maskAccountDetails hides a payout destination (free text: an IBAN, a card
// or an InstaPay address), keeping the last four characters so two requests
// can be told apart. Up to eight characters are hidden entirely.
func maskAccountDetails(details string) string {
	runes := []rune(strings.TrimSpace(details))
	switch {
	case len(runes) == 0:
		return ""
	case len(runes) <= 8:
		return "••••"
	default:
		return "••••" + string(runes[len(runes)-4:])
	}
}

// maskedRecipient returns a copy of the recipient whose phone is masked. The
// stored job must not be modified, so the copy is what leaves the handler.
func maskedRecipient(recipient *models.JobRecipient) *models.JobRecipient {
	if recipient == nil {
		return nil
	}
	if recipient.Phone == "" {
		return recipient
	}

	masked := *recipient
	masked.Phone = reviewerauth.MaskPhone(recipient.Phone)
	return &masked
}
