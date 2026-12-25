// Package testmongo picks the MongoDB address for auth-service integration
// tests, so every suite treats a missing or unreachable database the same way.
// Only _test.go files import it.
package testmongo

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// localURIs are tried in order when MONGO_URI is unset: a MongoDB without
// authentication, then the documented local dev stack credentials.
var localURIs = []string{
	"mongodb://localhost:27017",
	"mongodb://root:devpassword123@localhost:27017/?authSource=admin",
}

// probeTimeout bounds the check of one address.
const probeTimeout = 2 * time.Second

// resolved runs the check once per test binary, so a missing database costs one
// timeout instead of one per test.
var resolved = sync.OnceValues(func() (string, error) {
	return resolve(os.Getenv("MONGO_URI"), localURIs)
})

// URI returns a MongoDB address the test can use.
//
// With MONGO_URI set, that address must work: the test fails if it does not,
// so CI and the local gate cannot pass by skipping. With MONGO_URI unset, the
// local dev addresses are tried and the test is skipped only if none works.
func URI(t testing.TB) string {
	t.Helper()
	uri, err := resolved()
	if err != nil {
		if os.Getenv("MONGO_URI") != "" {
			t.Fatalf("MONGO_URI is set but MongoDB is not usable: %v", err)
		}
		t.Skipf("Skipping MongoDB integration test: no usable local MongoDB: %v", err)
	}
	return uri
}

// resolve returns explicit if it is set and usable, otherwise the first usable
// fallback. An explicit address never falls back.
func resolve(explicit string, fallbacks []string) (string, error) {
	candidates := fallbacks
	if explicit != "" {
		candidates = []string{explicit}
	}
	var failures []string
	for i, uri := range candidates {
		err := probe(uri)
		if err == nil {
			return uri, nil
		}
		// Addresses may hold credentials, so name them by position only.
		failures = append(failures, fmt.Sprintf("candidate %d: %v", i+1, err))
	}
	return "", fmt.Errorf("%s", strings.Join(failures, "; "))
}

// probe checks that uri accepts commands. A ping is not enough: a MongoDB with
// authentication answers it for clients that sent no credentials.
func probe(uri string) error {
	client, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	defer func() { _ = client.Disconnect(context.Background()) }()
	_, err = client.ListDatabaseNames(ctx, bson.D{})
	return err
}
