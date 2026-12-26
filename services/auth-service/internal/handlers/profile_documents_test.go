package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/project/auth-service/internal/models"
	"github.com/project/shared/infra/jwtutil"
)

// The app shows each verification document as uploaded or needed from
// GET /auth/user (#16). It must learn that without getting the storage key.
func TestGetUser_ReportsUploadedDocumentsWithoutTheirKeys(t *testing.T) {
	a, s, cleanup := setupTestAuth(t)
	if a == nil {
		return
	}
	defer cleanup()

	owner := &models.User{
		ID: "owner-docs", Email: "owner-docs@example.com", Username: "owner_docs",
		Role: models.RoleOwner, TenantID: "owner-docs", IsActive: true, CreatedAt: time.Now(),
		IDFrontDoc:       "kyb/owner-docs/id_front.png",
		BusinessProofDoc: "kyb/owner-docs/business_proof.pdf",
	}
	if err := s.CreateUser(context.Background(), owner); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	token, err := jwtutil.GenerateToken(owner.ID, string(owner.Role), owner.TenantID, owner.Email)
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/auth/user", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	a.GetUser(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d (%s)", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "kyb/") {
		t.Errorf("the response shows a storage key: %s", rec.Body.String())
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got["id_front_doc"] != "uploaded.jpg" || got["business_proof_doc"] != "uploaded.pdf" {
		t.Errorf("uploaded documents = %v, %v", got["id_front_doc"], got["business_proof_doc"])
	}
	for _, field := range []string{"id_back_doc", "selfie_doc"} {
		if v, ok := got[field]; ok {
			t.Errorf("%s was never uploaded but is %v", field, v)
		}
	}
}
