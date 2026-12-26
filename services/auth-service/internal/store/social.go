package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/project/auth-service/internal/models"
)

// The unique fields a new social account can collide on.
var (
	ErrEmailTaken    = errors.New("store: email already registered")
	ErrUsernameTaken = errors.New("store: username already taken")
	ErrPhoneTaken    = errors.New("store: phone already registered")
	// ErrIdentityTaken: the Google or Apple account is linked to another user.
	ErrIdentityTaken = errors.New("store: social identity already linked")
)

const (
	socialKeyIndex = "social_identity_key"
	emailCIIndex   = "email_case_insensitive"
)

var caseInsensitive = options.Collation{Locale: "en", Strength: 2}

func (s *MongoDB) ensureSocialIndexes(ctx context.Context) error {
	if _, err := s.users.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "social_identities.key", Value: 1}},
			Options: options.Index().SetName(socialKeyIndex).SetUnique(true).SetSparse(true),
		},
		// Not unique: accounts whose addresses differ only in case may exist.
		{
			Keys:    bson.D{{Key: "email", Value: 1}},
			Options: options.Index().SetName(emailCIIndex).SetCollation(&caseInsensitive),
		},
	}); err != nil {
		return fmt.Errorf("users social indexes: %w", err)
	}
	return nil
}

func (s *MongoDB) findUser(ctx context.Context, filter bson.M, opts ...options.Lister[options.FindOneOptions]) (*models.User, error) {
	var user models.User
	err := s.users.FindOne(ctx, filter, opts...).Decode(&user)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("store: find user: %w", err)
	}
	return &user, nil
}

// GetBySocialIdentity returns the user the identity is linked to, or nil.
func (s *MongoDB) GetBySocialIdentity(ctx context.Context, key string) (*models.User, error) {
	return s.findUser(ctx, bson.M{"social_identities.key": key})
}

// FindByEmailFold returns the user with this address in any letter case,
// preferring the exact one, or nil. Unlike GetByEmail it reports a failed
// lookup, so that one never looks like a free address.
func (s *MongoDB) FindByEmailFold(ctx context.Context, email string) (*models.User, error) {
	if user, err := s.findUser(ctx, bson.M{"email": email}); user != nil || err != nil {
		return user, err
	}
	return s.findUser(ctx, bson.M{"email": email}, options.FindOne().SetCollation(&caseInsensitive))
}

// CreateSocialUser stores a new user and names the field that is taken.
func (s *MongoDB) CreateSocialUser(ctx context.Context, user *models.User) error {
	_, err := s.users.InsertOne(ctx, user)
	if err == nil {
		return nil
	}
	if !mongo.IsDuplicateKeyError(err) {
		return fmt.Errorf("store: insert user: %w", err)
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "index: "+socialKeyIndex):
		return ErrIdentityTaken
	case strings.Contains(msg, "index: username_"):
		return ErrUsernameTaken
	case strings.Contains(msg, "index: phone_"):
		return ErrPhoneTaken
	case strings.Contains(msg, "index: email_"):
		return ErrEmailTaken
	}
	return fmt.Errorf("store: insert user: %w", err)
}

// LinkSocialIdentity adds the identity to the user.
func (s *MongoDB) LinkSocialIdentity(ctx context.Context, userID string, identity models.SocialIdentity) error {
	res, err := s.users.UpdateOne(ctx,
		bson.M{"_id": userID, "social_identities.key": bson.M{"$ne": identity.Key}},
		bson.M{"$push": bson.M{"social_identities": identity}})
	if mongo.IsDuplicateKeyError(err) {
		return ErrIdentityTaken
	}
	if err != nil {
		return fmt.Errorf("store: link social identity: %w", err)
	}
	if res.MatchedCount == 0 {
		return ErrIdentityTaken // linked meanwhile by a parallel request
	}
	return nil
}

// Seal encrypts a secret for storage with the key that protects the codes.
func (s *MongoDB) Seal(secret string) (string, error) { return s.cipher.Encrypt(secret) }

// Open reverses Seal.
func (s *MongoDB) Open(sealed string) (string, error) { return s.cipher.Decrypt(sealed) }
