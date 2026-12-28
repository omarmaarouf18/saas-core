// Package main implements a standalone CLI tool to onboard console staff and
// set their level: support, manager or admin (ADR-0033).
//
// Usage, with MONGO_URI set. The production image ships it as
// /bin/onboard-reviewer:
//
//	onboard-reviewer --id=reviewer_sara --name="Sara" --role=support
//	onboard-reviewer --set-role --id=reviewer_sara --role=manager
//	onboard-reviewer --renew-token --id=reviewer_sara
//	onboard-reviewer --list
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"time"

	"github.com/project/auth-service/internal/models"
	"github.com/project/auth-service/internal/store"
	"github.com/project/shared/infra/jwtutil"
	"github.com/project/shared/infra/reviewerauth"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func main() {
	var reviewerID string
	var reviewerName string
	var roleName string
	var setRole, renewToken, list, yesFlag bool

	flag.StringVar(&reviewerID, "id", "", "The unique identifier of the reviewer (required)")
	flag.StringVar(&reviewerName, "name", "", "The display name of the reviewer (required)")
	flag.StringVar(&roleName, "role", "", "The staff level: support, manager or admin (required)")
	flag.BoolVar(&setRole, "set-role", false, "Change the level of an existing reviewer instead of adding one")
	flag.BoolVar(&renewToken, "renew-token", false, "Give an existing reviewer a new token, which also ends a stop. The way back in when no admin can sign in")
	flag.BoolVar(&list, "list", false, "Print every reviewer with their level and exit")
	flag.BoolVar(&yesFlag, "yes", false, "Confirm and bypass the interactive prompt")
	flag.Parse()

	var role reviewerauth.Role
	if !list {
		if reviewerID == "" {
			flag.Usage()
			log.Fatal("Error: --id flag is required")
		}
		if reviewerName == "" && !setRole && !renewToken {
			flag.Usage()
			log.Fatal("Error: --name flag is required")
		}
		if !renewToken {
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

	mongoStore, err := store.NewMongoDB(ctx, mongoURI, dbName, nil)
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

	if setRole {
		if err := changeRole(ctx, mongoStore, reviewerID, role, os.Stdout); err != nil {
			log.Fatalf("Error: %v", err)
		}
		return
	}

	if renewToken {
		if err := renew(ctx, mongoStore, reviewerID, os.Stdout); err != nil {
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
		var response string
		_, _ = fmt.Scanln(&response)
		response = strings.ToLower(strings.TrimSpace(response))
		if response != "y" && response != "yes" {
			fmt.Println("Aborted.")
			return
		}
	}

	// Generate cryptographically secure token using consolidated jwtutil helper
	token, err := jwtutil.GenerateSecureToken()
	if err != nil {
		log.Fatalf("Error: Failed to generate secure token: %v", err)
	}

	// Insert new reviewer
	now := time.Now().UTC()
	rev := &models.Reviewer{
		ID:            reviewerID,
		Token:         token,
		Name:          reviewerName,
		Role:          role,
		CreatedAt:     &now,
		CreatedBy:     "onboard-reviewer",
		TokenIssuedAt: &now,
	}

	if err := mongoStore.AddReviewer(ctx, rev); err != nil {
		log.Fatalf("Error: Failed to onboard reviewer: %v", err)
	}

	// Print the token EXACTLY ONCE to stdout
	fmt.Printf("\nSuccessfully onboarded reviewer %q as %s!\n", reviewerID, role)
	if err := printToken(os.Stdout, token); err != nil {
		log.Fatalf("Error: %v", err)
	}
}

func printToken(out io.Writer, token string) error {
	const line = "----------------------------------------------------------------------"
	_, err := fmt.Fprintf(out, "%s\nGenerated Reviewer Token: %s\n%s\n"+
		"WARNING: This token is displayed ONLY ONCE. Copy it now.\n"+
		"It works for %d days. If it is lost, renew it with --renew-token or from the console.\n",
		line, token, line, int(models.ReviewerTokenTTL.Hours()/24))
	return err
}

// renew replaces the token of an existing reviewer and ends a stop.
func renew(ctx context.Context, s *store.MongoDB, id string, out io.Writer) error {
	token, err := jwtutil.GenerateSecureToken()
	if err != nil {
		return fmt.Errorf("generate token: %w", err)
	}
	err = s.RenewReviewerToken(ctx, id, token, time.Now().UTC())
	if errors.Is(err, mongo.ErrNoDocuments) {
		return fmt.Errorf("no reviewer with ID %q", id)
	}
	if err != nil {
		return fmt.Errorf("renew the token of %q: %w", id, err)
	}
	return printToken(out, token)
}

// changeRole sets the level of an existing reviewer. Their token keeps
// working and the new level applies to their next request.
func changeRole(ctx context.Context, s *store.MongoDB, id string, role reviewerauth.Role, out io.Writer) error {
	rev, err := s.GetReviewerByID(ctx, id)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return fmt.Errorf("no reviewer with ID %q", id)
	}
	if err != nil {
		return fmt.Errorf("read reviewer %q: %w", id, err)
	}
	if err := s.SetReviewerRole(ctx, id, role, ""); err != nil {
		return fmt.Errorf("set the level of %q: %w", id, err)
	}
	_, err = fmt.Fprintf(out, "Reviewer %q: %s, was %s\n", id, role, rev.Role.Normalize())
	return err
}

// printReviewers lists the console staff, never their tokens.
func printReviewers(ctx context.Context, s *store.MongoDB, out io.Writer) error {
	reviewers, err := s.ListReviewers(ctx)
	if err != nil {
		return err
	}
	for _, rev := range reviewers {
		if _, err := fmt.Fprintf(out, "%s\t%s\t%s\t%s\n", rev.Role.Normalize(), rev.ID, rev.Name, rev.Access(time.Now())); err != nil {
			return err
		}
	}
	return nil
}
