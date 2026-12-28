package handlers

import (
	"testing"

	"github.com/project/user-service/internal/models"
)

func TestMaskedRecipient_KeepsTheStoredRecipientUntouched(t *testing.T) {
	recipient := &models.JobRecipient{Name: "R", Phone: "+201055554444", Notes: "call on arrival"}

	masked := maskedRecipient(recipient)
	if masked == nil {
		t.Fatal("expected a masked recipient")
	}
	if masked == recipient {
		t.Fatal("expected a copy, not the stored recipient")
	}
	if masked.Phone != "+20•••••••444" {
		t.Errorf("expected the masked phone %q, got %q", "+20•••••••444", masked.Phone)
	}
	if masked.Name != recipient.Name || masked.Notes != recipient.Notes {
		t.Errorf("expected the other recipient fields to be kept, got %+v", masked)
	}
	if recipient.Phone != "+201055554444" {
		t.Errorf("the stored recipient was modified: %q", recipient.Phone)
	}
}

func TestMaskedRecipient_HandlesTheEmptyCases(t *testing.T) {
	if got := maskedRecipient(nil); got != nil {
		t.Errorf("expected nil for a missing recipient, got %+v", got)
	}

	withoutPhone := &models.JobRecipient{Name: "R"}
	if got := maskedRecipient(withoutPhone); got == nil || got.Phone != "" {
		t.Errorf("expected the recipient without a phone to be kept, got %+v", got)
	}
}
