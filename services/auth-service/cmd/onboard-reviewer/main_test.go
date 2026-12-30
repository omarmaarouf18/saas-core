package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/project/auth-service/internal/models"
	"github.com/project/auth-service/internal/otpcrypto"
	"github.com/project/auth-service/internal/store"
	"github.com/project/auth-service/internal/testmongo"
	"github.com/project/auth-service/internal/totp"
	"github.com/project/shared/infra/reviewerauth"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func TestOnboardReviewerIntegration(t *testing.T) {
	mongoURI := testmongo.URI(t)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	dbName := fmt.Sprintf("auth_platform_onboard_test_%d", time.Now().UnixNano())
	mongoStore, err := store.NewMongoDB(ctx, mongoURI, dbName, nil)
	if err != nil {
		t.Fatalf("failed to open the test store: %v", err)
	}
	defer func() {
		_ = mongoStore.DropDatabase(context.Background())
		_ = mongoStore.Close(context.Background())
	}()

	reviewerID := "reviewer_test_duplicate"

	// 1. Seed a reviewer
	rev := &models.Reviewer{
		ID:    reviewerID,
		Name:  "Test Reviewer",
		Token: "test-token-456",
	}
	if err := mongoStore.AddReviewer(ctx, rev); err != nil {
		t.Fatalf("failed to add reviewer: %v", err)
	}

	// 2. Try to query it and verify it exists
	existingRev, err := mongoStore.GetReviewerByID(ctx, reviewerID)
	if err != nil {
		t.Fatalf("failed to fetch seeded reviewer: %v", err)
	}
	if existingRev.ID != reviewerID {
		t.Errorf("expected reviewer ID %s, got %s", reviewerID, existingRev.ID)
	}

	// 3. Check sparse unique token lookup
	revByToken, err := mongoStore.GetReviewerByToken(ctx, "test-token-456")
	if err != nil {
		t.Fatalf("failed to fetch reviewer by token: %v", err)
	}
	if revByToken.ID != reviewerID {
		t.Errorf("expected reviewer ID %s, got %s", reviewerID, revByToken.ID)
	}

	// 4. Test missing reviewer returns ErrNoDocuments
	_, err3 := mongoStore.GetReviewerByID(ctx, "non_existent_reviewer")
	if !errors.Is(err3, mongo.ErrNoDocuments) {
		t.Errorf("expected ErrNoDocuments for non-existent reviewer, got: %v", err3)
	}
}

// member answers the command the way someone at the terminal does: with the
// code of the key that the command just showed.
type member struct {
	t     *testing.T
	shown strings.Builder
	// answers are typed before the right code.
	answers []string
}

func (m *member) Read(p []byte) (int, error) {
	if len(m.answers) > 0 {
		answer := m.answers[0]
		m.answers = m.answers[1:]
		return copy(p, answer+"\n"), nil
	}
	code, err := totp.Code(m.after("type this key into the app: "), totp.Step(time.Now()))
	if err != nil {
		m.t.Errorf("no key was shown: %v", err)
	}
	return copy(p, code+"\n"), nil
}

// after returns the rest of the line that follows the last label.
func (m *member) after(label string) string {
	all := m.shown.String()
	i := strings.LastIndex(all, label)
	if i < 0 {
		return ""
	}
	line, _, _ := strings.Cut(all[i+len(label):], "\n")
	return line
}

func (m *member) terminal() terminal {
	return terminal{in: bufio.NewScanner(m), out: &m.shown}
}

func testStore(t *testing.T) *store.MongoDB {
	cipher, err := otpcrypto.NewCipher("", "local")
	if err != nil {
		t.Fatal(err)
	}
	s, err := store.NewMongoDB(t.Context(), testmongo.URI(t), fmt.Sprintf("auth_platform_onboard_test_%d", time.Now().UnixNano()), cipher)
	if err != nil {
		t.Fatalf("failed to open the test store: %v", err)
	}
	t.Cleanup(func() {
		_ = s.DropDatabase(context.Background())
		_ = s.Close(context.Background())
	})
	return s
}

func access(t *testing.T, s *store.MongoDB, id string) string {
	t.Helper()
	rev, err := s.GetReviewerByID(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return rev.Access(time.Now())
}

func TestOnboard(t *testing.T) {
	s := testStore(t)

	// A wrong code is asked for again, and an admin gets backup codes.
	boss := &member{t: t, answers: []string{"000000x"}}
	if err := onboard(s, "boss", "Omar", reviewerauth.RoleAdmin, boss.terminal()); err != nil {
		t.Fatal(err)
	}
	out := boss.shown.String()
	if !strings.Contains(out, "Wrong or too old") || strings.Count(out, "\n  ") < 8 || access(t, s, "boss") != models.ReviewerActive {
		t.Errorf("onboarding an admin, %s:\n%s", access(t, s, "boss"), out)
	}
	rev, err := s.GetReviewerByToken(t.Context(), boss.after("Generated Reviewer Token: "))
	if err != nil || rev.ID != "boss" || len(rev.BackupCodes) != 8 {
		t.Errorf("the token that was shown: %+v %v", rev, err)
	}

	// Without the code nobody signs in, until --register.
	sara := &member{t: t, answers: []string{""}}
	if err := onboard(s, "sara", "Sara", reviewerauth.RoleSupport, sara.terminal()); err != nil {
		t.Fatal(err)
	}
	if got := access(t, s, "sara"); got != models.ReviewerUnregistered {
		t.Errorf("before registering: %s", got)
	}
	if err := newBackupCodes(s, "sara", &sara.shown); err == nil {
		t.Error("backup codes before the app is registered")
	}
	if err := registerApp(s, "sara", sara.terminal()); err != nil {
		t.Fatal(err)
	}
	if got := access(t, s, "sara"); got != models.ReviewerActive {
		t.Errorf("after registering: %s", got)
	}
	if strings.Contains(sara.shown.String(), "Backup codes") {
		t.Error("someone other than an admin got backup codes")
	}
	if err := registerApp(s, "sara", sara.terminal()); err == nil {
		t.Error("registering twice succeeded")
	}

	// Promoting her must not leave an admin with a token that the console
	// has shown.
	before := sara.after("Generated Reviewer Token: ")
	if err := changeRole(s, "sara", reviewerauth.RoleAdmin, sara.terminal()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetReviewerByToken(t.Context(), before); !errors.Is(err, mongo.ErrNoDocuments) {
		t.Errorf("the token from before still matches: %v", err)
	}
	if got := access(t, s, "sara"); got != models.ReviewerActive {
		t.Errorf("after the promotion: %s", got)
	}
}

func TestChangeRoleAndPrint(t *testing.T) {
	s := testStore(t)
	ctx := t.Context()

	// Stored before levels and sign-in codes existed.
	if err := s.AddReviewer(ctx, &models.Reviewer{ID: "rev", Name: "Sara", Token: "raw-token-value"}); err != nil {
		t.Fatal(err)
	}
	list := func(want string) {
		t.Helper()
		var out strings.Builder
		if err := printReviewers(ctx, s, &out); err != nil {
			t.Fatal(err)
		}
		if out.String() != want {
			t.Errorf("list = %q, want %q", out.String(), want)
		}
	}
	list("support\trev\tSara\tunregistered\tno app\tlast sign-in never\n")

	m := &member{t: t}
	if err := changeRole(s, "rev", reviewerauth.RoleAdmin, m.terminal()); err != nil {
		t.Fatal(err)
	}
	if want := "Reviewer \"rev\": admin, was support\n"; !strings.HasPrefix(m.shown.String(), want) {
		t.Errorf("output = %q, want prefix %q", m.shown.String(), want)
	}
	if _, err := s.GetReviewerByToken(ctx, "raw-token-value"); !errors.Is(err, mongo.ErrNoDocuments) {
		t.Errorf("the old token still matches: %v", err)
	}
	afterPromo := m.after("Generated Reviewer Token: ")
	rev, err := s.GetReviewerByToken(ctx, afterPromo)
	if err != nil || rev.Role != reviewerauth.RoleAdmin || rev.Access(time.Now()) != models.ReviewerActive {
		t.Errorf("after the change: %+v, %v", rev, err)
	}
	list("admin\trev\tSara\tactive\tcode\tlast sign-in never\n")

	// Renewing prints a new token, retires the old one and ends a stop.
	if _, err := s.StopReviewer(ctx, "rev", "boss", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := renew(s, "rev", m.terminal()); err != nil {
		t.Fatal(err)
	}
	rev, err = s.GetReviewerByToken(ctx, m.after("Generated Reviewer Token: "))
	if err != nil || rev.ID != "rev" || rev.Access(time.Now()) != models.ReviewerActive {
		t.Errorf("renewed reviewer: %+v %v", rev, err)
	}
	if _, err := s.GetReviewerByToken(ctx, afterPromo); !errors.Is(err, mongo.ErrNoDocuments) {
		t.Errorf("the old token still matches: %v", err)
	}
	list("admin\trev\tSara\tactive\tcode\tlast sign-in never\n")

	for name, err := range map[string]error{
		"renewing":     renew(s, "nobody", m.terminal()),
		"changing":     changeRole(s, "nobody", reviewerauth.RoleAdmin, m.terminal()),
		"registering":  registerApp(s, "nobody", m.terminal()),
		"backup codes": newBackupCodes(s, "nobody", &m.shown),
	} {
		if err == nil {
			t.Errorf("%s a missing reviewer succeeded", name)
		}
	}
}
