// Package main implements a standalone CLI tool to onboard console staff and
// set their level: support, manager or admin (ADR-0033).
//
// Whoever gets a token gets the QR code of an authenticator app with it. The
// command shows both once and then asks for the code that the app shows, which
// registers it. Run it with a terminal (docker exec -it).
//
// Usage, with MONGO_URI and OTP_AES_KEY set. The production image ships it as
// /bin/onboard-reviewer:
//
//	onboard-reviewer --id=reviewer_sara --name="Sara" --role=support
//	onboard-reviewer --set-role --id=reviewer_sara --role=manager
//	onboard-reviewer --renew-token --id=reviewer_sara
//	onboard-reviewer --register --id=reviewer_sara
//	onboard-reviewer --backup-codes --id=reviewer_sara
//	onboard-reviewer --list
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"time"

	"github.com/project/auth-service/internal/enroll"
	"github.com/project/auth-service/internal/models"
	"github.com/project/auth-service/internal/otpcrypto"
	"github.com/project/auth-service/internal/store"
	"github.com/project/shared/infra/reviewerauth"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func main() {
	var reviewerID string
	var reviewerName string
	var roleName string
	var setRole, renewToken, register, backupCodes, list, yesFlag bool

	flag.StringVar(&reviewerID, "id", "", "The unique identifier of the reviewer (required)")
	flag.StringVar(&reviewerName, "name", "", "The display name of the reviewer (required)")
	flag.StringVar(&roleName, "role", "", "The staff level: support, manager or admin (required)")
	flag.BoolVar(&setRole, "set-role", false, "Change the level of an existing reviewer instead of adding one")
	flag.BoolVar(&renewToken, "renew-token", false, "Give an existing reviewer a new token and QR code, which also ends a stop. The way back in when no admin can sign in, or a phone is lost")
	flag.BoolVar(&register, "register", false, "Register the authenticator app of a reviewer who scanned their QR code")
	flag.BoolVar(&backupCodes, "backup-codes", false, "Give a reviewer new backup codes, for when their phone is not at hand. The old ones stop working")
	flag.BoolVar(&list, "list", false, "Print every reviewer with their level and exit")
	flag.BoolVar(&yesFlag, "yes", false, "Confirm and bypass the interactive prompt")
	flag.Parse()

	var role reviewerauth.Role
	if !list {
		if reviewerID == "" {
			flag.Usage()
			log.Fatal("Error: --id flag is required")
		}
		existing := renewToken || register || backupCodes
		if reviewerName == "" && !setRole && !existing {
			flag.Usage()
			log.Fatal("Error: --name flag is required")
		}
		if !existing {
			var err error
			if role, err = reviewerauth.ParseRole(roleName); err != nil {
				flag.Usage()
				log.Fatalf("Error: --role: %v", err)
			}
		}
	}

	mongoURI := os.Getenv("MONGO_URI")
	if mongoURI == "" {
		mongoURI = "mongodb://localhost:27017"
	}
	dbName := os.Getenv("AUTH_MONGO_DATABASE")
	if dbName == "" {
		dbName = os.Getenv("MONGO_INITDB_DATABASE")
	}
	if dbName == "" {
		dbName = "auth_db"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// The auth-service reads the app secrets with this key. Without it they
	// would be stored with a key that nobody has.
	if os.Getenv("OTP_AES_KEY") == "" {
		log.Fatal("Error: OTP_AES_KEY is not set. Run this inside the auth-service container")
	}
	cipher, err := otpcrypto.NewCipher(os.Getenv("OTP_AES_KEY"), os.Getenv("APP_ENV"))
	if err != nil {
		log.Fatalf("Error: %v", err)
	}
	mongoStore, err := store.NewMongoDB(ctx, mongoURI, dbName, cipher)
	if err != nil {
		log.Fatalf("Error: Failed to connect to MongoDB: %v", err)
	}
	defer func() {
		_ = mongoStore.Close(context.Background())
	}()

	if list {
		if err := printReviewers(ctx, mongoStore, os.Stdout); err != nil {
			log.Fatalf("Error: %v", err)
		}
		return
	}

	term := terminal{in: bufio.NewScanner(os.Stdin), out: os.Stdout}
	var command func() error
	switch {
	case setRole:
		command = func() error { return changeRole(mongoStore, reviewerID, role, term) }
	case renewToken:
		command = func() error { return renew(mongoStore, reviewerID, term) }
	case register:
		command = func() error { return registerApp(mongoStore, reviewerID, term) }
	case backupCodes:
		command = func() error { return newBackupCodes(mongoStore, reviewerID, os.Stdout) }
	}
	if command != nil {
		if err := command(); err != nil {
			log.Fatalf("Error: %v", err)
		}
		return
	}

	// Safety check: check if reviewer already exists
	existingRev, err := mongoStore.GetReviewerByID(ctx, reviewerID)
	if err == nil && existingRev != nil {
		log.Fatalf("Error: Reviewer with ID %q already exists", reviewerID)
	} else if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		log.Fatalf("Error: Failed to check for existing reviewer: %v", err)
	}

	// Interactive confirmation if --yes is not set
	if !yesFlag {
		fmt.Printf("Are you sure you want to onboard reviewer %q (%s) as %s? (y/N): ", reviewerID, reviewerName, role)
		answer, _ := term.readLine()
		response := strings.ToLower(answer)
		if response != "y" && response != "yes" {
			fmt.Println("Aborted.")
			return
		}
	}

	if err := onboard(mongoStore, reviewerID, reviewerName, role, term); err != nil {
		log.Fatalf("Error: %v", err)
	}
}

// terminal is where the command shows secrets and reads codes.
type terminal struct {
	in  *bufio.Scanner
	out io.Writer
}

func (t terminal) readLine() (string, bool) {
	if !t.in.Scan() {
		return "", false
	}
	return strings.TrimSpace(t.in.Text()), true
}

// withStore runs one database step. The command waits for a person between the
// steps, so each has a time limit of its own.
func withStore(step func(ctx context.Context) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return step(ctx)
}

func onboard(s *store.MongoDB, id, name string, role reviewerauth.Role, term terminal) error {
	creds, err := enroll.New(id)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if err := withStore(func(ctx context.Context) error {
		return s.AddReviewer(ctx, &models.Reviewer{
			ID:            id,
			Token:         creds.Token,
			AppSecret:     creds.Secret,
			Name:          name,
			Role:          role,
			CreatedAt:     &now,
			CreatedBy:     "onboard-reviewer",
			TokenIssuedAt: &now,
		})
	}); err != nil {
		return fmt.Errorf("onboard %q: %w", id, err)
	}
	if _, err := fmt.Fprintf(term.out, "\nSuccessfully onboarded reviewer %q as %s!\n", id, role); err != nil {
		return err
	}
	return handOver(s, creds, term)
}

// handOver shows new credentials, exactly once, and registers the app.
func handOver(s *store.MongoDB, creds enroll.Credentials, term terminal) error {
	code, err := creds.QR()
	if err != nil {
		return err
	}
	const line = "----------------------------------------------------------------------"
	if _, err := fmt.Fprintf(term.out, "%s\nGenerated Reviewer Token: %s\n%s\n"+
		"Scan this with an authenticator app:\n\n%s\n"+
		"Or type this key into the app: %s\n%s\n"+
		"WARNING: The token and the QR code are displayed ONLY ONCE. The token works\n"+
		"for %d days. If either is lost, make both again with --renew-token.\n\n",
		line, creds.Token, line, code.Terminal(), creds.Secret, line, int(models.ReviewerTokenTTL.Hours()/24)); err != nil {
		return err
	}
	return registerApp(s, creds.ID, term)
}

// registerApp asks for the code that the reviewer's app shows until it is
// right. An empty line leaves it for later.
func registerApp(s *store.MongoDB, id string, term terminal) error {
	var rev *models.Reviewer
	if err := withStore(func(ctx context.Context) (err error) {
		rev, err = findReviewer(ctx, s, id)
		return err
	}); err != nil {
		return err
	}
	switch {
	case rev.AppSecret == "":
		return fmt.Errorf("%q has no QR code yet, make one with --renew-token", id)
	case rev.AppRegisteredAt != nil:
		return fmt.Errorf("the app of %q is already registered", id)
	}
	for {
		if _, err := fmt.Fprint(term.out, "Code that the app shows (empty to do it later): "); err != nil {
			return err
		}
		code, ok := term.readLine()
		if !ok || code == "" {
			_, err := fmt.Fprintf(term.out, "\nNot registered yet: %q cannot sign in until you run --register --id=%s\n", id, id)
			return err
		}
		var registered bool
		if err := withStore(func(ctx context.Context) (err error) {
			registered, err = enroll.Register(ctx, s, rev, code, time.Now().UTC())
			return err
		}); err != nil {
			return err
		}
		if registered {
			break
		}
		if _, err := fmt.Fprintln(term.out, "Wrong or too old. Take the code that the app shows now."); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(term.out, "Registered. %q can sign in now.\n", id); err != nil {
		return err
	}
	// Nobody in the console can help an admin who has no phone at hand.
	if rev.Role == reviewerauth.RoleAdmin {
		return newBackupCodes(s, id, term.out)
	}
	return nil
}

// newBackupCodes replaces the reviewer's backup codes and shows them once.
func newBackupCodes(s *store.MongoDB, id string, out io.Writer) error {
	codes, err := enroll.NewBackupCodes(8)
	if err != nil {
		return err
	}
	err = withStore(func(ctx context.Context) error { return s.SetBackupCodes(ctx, id, codes) })
	if errors.Is(err, mongo.ErrNoDocuments) {
		return fmt.Errorf("no reviewer with ID %q and a registered app", id)
	}
	if err != nil {
		return fmt.Errorf("set the backup codes of %q: %w", id, err)
	}
	if _, err := fmt.Fprintln(out, "\nBackup codes. Each signs in once instead of the app's code.\n"+
		"Keep them away from the phone. They are displayed ONLY ONCE:"); err != nil {
		return err
	}
	for _, code := range codes {
		if _, err := fmt.Fprintln(out, "  "+enroll.ShowBackupCode(code)); err != nil {
			return err
		}
	}
	return nil
}

func findReviewer(ctx context.Context, s *store.MongoDB, id string) (*models.Reviewer, error) {
	rev, err := s.GetReviewerByID(ctx, id)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, fmt.Errorf("no reviewer with ID %q", id)
	}
	if err != nil {
		return nil, fmt.Errorf("read reviewer %q: %w", id, err)
	}
	return rev, nil
}

// renew replaces the token and QR code of an existing reviewer and ends a stop.
func renew(s *store.MongoDB, id string, term terminal) error {
	creds, err := enroll.New(id)
	if err != nil {
		return err
	}
	err = withStore(func(ctx context.Context) error {
		return s.RenewReviewerToken(ctx, id, creds.Token, creds.Secret, time.Now().UTC())
	})
	if errors.Is(err, mongo.ErrNoDocuments) {
		return fmt.Errorf("no reviewer with ID %q", id)
	}
	if err != nil {
		return fmt.Errorf("renew the token of %q: %w", id, err)
	}
	return handOver(s, creds, term)
}

// changeRole sets the level of an existing reviewer. Their token keeps
// working and the new level applies to their next request, except for a new
// admin: a token that was shown in the console must not become an admin's, so
// they get a new one here.
func changeRole(s *store.MongoDB, id string, role reviewerauth.Role, term terminal) error {
	var was reviewerauth.Role
	var fromBefore bool
	if err := withStore(func(ctx context.Context) error {
		rev, err := findReviewer(ctx, s, id)
		if err != nil {
			return err
		}
		was, fromBefore = rev.Role.Normalize(), rev.AppSecret == ""
		if err := s.SetReviewerRole(ctx, id, role, ""); err != nil {
			return fmt.Errorf("set the level of %q: %w", id, err)
		}
		return nil
	}); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(term.out, "Reviewer %q: %s, was %s\n", id, role, was); err != nil {
		return err
	}
	// A token from before sign-in codes keeps working until it is renewed.
	if role != reviewerauth.RoleAdmin || was == reviewerauth.RoleAdmin || fromBefore {
		return nil
	}
	return renew(s, id, term)
}

// printReviewers lists the console staff, never their tokens.
func printReviewers(ctx context.Context, s *store.MongoDB, out io.Writer) error {
	reviewers, err := s.ListReviewers(ctx)
	if err != nil {
		return err
	}
	for _, rev := range reviewers {
		app := "code"
		if rev.AppSecret == "" {
			app = "token only"
		}
		lastSignIn := "never"
		if rev.LastSignInAt != nil {
			lastSignIn = rev.LastSignInAt.Format(time.DateOnly)
		}
		if _, err := fmt.Fprintf(out, "%s\t%s\t%s\t%s\t%s\tlast sign-in %s\n", rev.Role.Normalize(), rev.ID, rev.Name, rev.Access(time.Now()), app, lastSignIn); err != nil {
			return err
		}
	}
	return nil
}
