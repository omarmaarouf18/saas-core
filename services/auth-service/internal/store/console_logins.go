package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/project/auth-service/internal/models"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// Console sign-in has two steps. A right code gives a ticket for the second
// one, the reviewer's token, which gives a session. Both are random values
// that are stored as digests, in console_logins.

const (
	loginTicket  = "ticket"
	loginSession = "session"
)

type consoleLogin struct {
	ID   string `bson:"_id"` // digest of the ticket or session
	Kind string `bson:"kind"`
	// ReviewerIDs are whose code it was. Two people's apps can show the same
	// code at the same moment; the token then decides.
	ReviewerIDs []string `bson:"reviewer_ids"`
	Tries       int      `bson:"tries"`
	// Credential is the digest of the token a session was opened with. A new
	// token ends the session.
	Credential string    `bson:"credential,omitempty"`
	ExpiresAt  time.Time `bson:"expires_at"`
}

func (s *MongoDB) ensureConsoleLoginIndexes(ctx context.Context) error {
	if _, err := s.consoleLogins.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "expires_at", Value: 1}},
		Options: options.Index().SetExpireAfterSeconds(0),
	}); err != nil {
		return fmt.Errorf("console_logins expires_at index: %w", err)
	}
	return nil
}

func (s *MongoDB) encryptAppSecret(secret string) (string, error) {
	if s.cipher == nil {
		return "", errors.New("store: no key to encrypt the app secret with")
	}
	encrypted, err := s.cipher.Encrypt(secret)
	if err != nil {
		return "", fmt.Errorf("store: encrypt app secret: %w", err)
	}
	return encrypted, nil
}

// AppSecret returns the readable secret of the reviewer's authenticator app.
func (s *MongoDB) AppSecret(rev *models.Reviewer) (string, error) {
	if s.cipher == nil {
		return "", errors.New("store: no key to decrypt the app secret with")
	}
	secret, err := s.cipher.Decrypt(rev.AppSecret)
	if err != nil {
		return "", fmt.Errorf("store: decrypt app secret of %q: %w", rev.ID, err)
	}
	return secret, nil
}

// RegisterApp records that the reviewer's app showed the code of the period
// step. It reports false when rev is out of date: the app is registered
// already, or a new QR code was made meanwhile.
func (s *MongoDB) RegisterApp(ctx context.Context, rev *models.Reviewer, step int64, now time.Time) (bool, error) {
	res, err := s.reviewers.UpdateOne(ctx,
		bson.M{"_id": rev.ID, "app_secret": rev.AppSecret, "app_registered_at": nil},
		bson.M{"$set": bson.M{"app_registered_at": now, "app_last_step": step}})
	if err != nil {
		return false, fmt.Errorf("store: register app: %w", err)
	}
	return res.ModifiedCount > 0, nil
}

// UseAppCode marks the code of the period step as used. It reports false when
// it, or a later one, was used before.
func (s *MongoDB) UseAppCode(ctx context.Context, rev *models.Reviewer, step int64) (bool, error) {
	res, err := s.reviewers.UpdateOne(ctx,
		bson.M{"_id": rev.ID, "app_secret": rev.AppSecret, "app_last_step": bson.M{"$lt": step}},
		bson.M{"$set": bson.M{"app_last_step": step}})
	if err != nil {
		return false, fmt.Errorf("store: use app code: %w", err)
	}
	return res.ModifiedCount > 0, nil
}

// SetBackupCodes replaces the reviewer's backup codes. It returns
// mongo.ErrNoDocuments when no such reviewer has a registered app.
func (s *MongoDB) SetBackupCodes(ctx context.Context, id string, codes []string) error {
	digests := make([]string, len(codes))
	for i, code := range codes {
		digests[i] = hashToken(code)
	}
	res, err := s.reviewers.UpdateOne(ctx,
		bson.M{"_id": id, "app_registered_at": bson.M{"$ne": nil}},
		bson.M{"$set": bson.M{"backup_codes": digests}})
	if err != nil {
		return fmt.Errorf("store: set backup codes: %w", err)
	}
	if res.MatchedCount == 0 {
		return mongo.ErrNoDocuments
	}
	return nil
}

// UseBackupCode uses up a backup code and returns whose it was, or nil when
// there is no such code. A stopped reviewer's do not work.
func (s *MongoDB) UseBackupCode(ctx context.Context, code string) (*models.Reviewer, error) {
	digest := hashToken(code)
	var rev models.Reviewer
	err := s.reviewers.FindOneAndUpdate(ctx,
		bson.M{"backup_codes": digest, "stopped_at": nil, "app_registered_at": bson.M{"$ne": nil}},
		bson.M{"$pull": bson.M{"backup_codes": digest}}).Decode(&rev)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("store: use backup code: %w", err)
	}
	return &rev, nil
}

// AddLoginTicket stores the ticket that a right code gave.
func (s *MongoDB) AddLoginTicket(ctx context.Context, ticket string, reviewerIDs []string, expiresAt time.Time) error {
	_, err := s.consoleLogins.InsertOne(ctx, consoleLogin{
		ID: hashToken(ticket), Kind: loginTicket, ReviewerIDs: reviewerIDs, ExpiresAt: expiresAt,
	})
	if err != nil {
		return fmt.Errorf("store: add login ticket: %w", err)
	}
	return nil
}

// TryLoginTicket counts one try with the ticket and returns whose code opened
// it and how many tries it had. It returns no IDs when the ticket is unknown,
// expired, or out of tries. The count comes first, so tries sent at the same
// moment cannot exceed the limit.
func (s *MongoDB) TryLoginTicket(ctx context.Context, ticket string, maxTries int, now time.Time) ([]string, int, error) {
	var login consoleLogin
	err := s.consoleLogins.FindOneAndUpdate(ctx,
		bson.M{"_id": hashToken(ticket), "kind": loginTicket, "expires_at": bson.M{"$gt": now}, "tries": bson.M{"$lt": maxTries}},
		bson.M{"$inc": bson.M{"tries": 1}},
		options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&login)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, fmt.Errorf("store: try login ticket: %w", err)
	}
	return login.ReviewerIDs, login.Tries, nil
}

// DeleteLogin ends a ticket or a session. It reports whether there was one.
func (s *MongoDB) DeleteLogin(ctx context.Context, value string) (bool, error) {
	res, err := s.consoleLogins.DeleteOne(ctx, bson.M{"_id": hashToken(value)})
	if err != nil {
		return false, fmt.Errorf("store: delete console login: %w", err)
	}
	return res.DeletedCount > 0, nil
}

// OpenSession stores a session of rev and dates their sign-in.
func (s *MongoDB) OpenSession(ctx context.Context, session string, rev *models.Reviewer, now, expiresAt time.Time) error {
	_, err := s.consoleLogins.InsertOne(ctx, consoleLogin{
		ID: hashToken(session), Kind: loginSession, ReviewerIDs: []string{rev.ID}, Credential: rev.Token, ExpiresAt: expiresAt,
	})
	if err != nil {
		return fmt.Errorf("store: open session: %w", err)
	}
	if _, err := s.reviewers.UpdateOne(ctx, bson.M{"_id": rev.ID}, bson.M{"$set": bson.M{"last_sign_in_at": now}}); err != nil {
		return fmt.Errorf("store: date sign-in: %w", err)
	}
	return nil
}

// GetReviewerBySession returns whose session it is, or mongo.ErrNoDocuments
// when it is unknown, over, or was opened with a token that was replaced.
func (s *MongoDB) GetReviewerBySession(ctx context.Context, session string, now time.Time) (*models.Reviewer, error) {
	var login consoleLogin
	if err := s.consoleLogins.FindOne(ctx, bson.M{"_id": hashToken(session), "kind": loginSession, "expires_at": bson.M{"$gt": now}}).Decode(&login); err != nil {
		return nil, err
	}
	var rev models.Reviewer
	err := s.reviewers.FindOne(ctx, bson.M{"_id": login.ReviewerIDs[0], "token": login.Credential}).Decode(&rev)
	if err != nil {
		return nil, err
	}
	return &rev, nil
}
