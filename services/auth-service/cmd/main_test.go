package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/project/shared/infra/jwtutil"
	"github.com/redis/go-redis/v9"
)

func TestSelectOTPDispatcher(t *testing.T) {
	t.Run("local environments without key fail fast", func(t *testing.T) {
		for _, env := range []string{"local", "dev", "development"} {
			d, err := selectOTPDispatcher(env, "", "")
			if err == nil {
				t.Fatalf("env %q: expected fail-fast error when RESEND_API_KEY is unset, got nil", env)
			}
			if d != nil {
				t.Errorf("env %q: expected nil dispatcher on error, got %v", env, d.Name())
			}
			if !strings.Contains(err.Error(), "RESEND_API_KEY") {
				t.Errorf("env %q: error should mention RESEND_API_KEY, got: %v", env, err)
			}
		}
	})

	t.Run("production with Resend key uses ResendDispatcher", func(t *testing.T) {
		d, err := selectOTPDispatcher("production", "re_test_key", "otp@example.com")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if d.Name() != "Resend" {
			t.Errorf("expected Resend dispatcher, got %q", d.Name())
		}
	})

	t.Run("production without key fails fast", func(t *testing.T) {
		d, err := selectOTPDispatcher("production", "", "")
		if err == nil {
			t.Fatal("expected fail-fast error when RESEND_API_KEY is unset in production")
		}
		if d != nil {
			t.Errorf("expected nil dispatcher on error, got %v", d.Name())
		}
		if !strings.Contains(err.Error(), "RESEND_API_KEY") {
			t.Errorf("error should mention RESEND_API_KEY, got: %v", err)
		}
	})

	t.Run("arbitrary non-local environment without key fails fast", func(t *testing.T) {
		if _, err := selectOTPDispatcher("staging", "", ""); err == nil {
			t.Fatal("expected fail-fast error for non-local env without RESEND_API_KEY")
		}
	})
}

type fakeMemory struct{ known bool }

func (f *fakeMemory) RevocationMarkerKnown(context.Context) (bool, error) { return f.known, nil }
func (f *fakeMemory) RememberRevocationMarker(context.Context) error {
	f.known = true
	return nil
}

// TestInitRevocationMarker walks through deployments of the auth service: the
// first one with the marker keeps everyone signed in, a restart too, and a
// restart on a Redis that lost its data signs everyone out.
func TestInitRevocationMarker(t *testing.T) {
	jwtutil.Init("super-secret-key-that-is-at-least-thirty-two-bytes-long")
	mr := miniredis.RunT(t)
	mem := &fakeMemory{}
	start := func() {
		t.Helper()
		rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
		t.Cleanup(func() { _ = rdb.Close() })
		jwtutil.SetRedisClient(rdb)
		if err := initRevocationMarker(context.Background(), mem); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { jwtutil.SetRedisClient(nil) })

	token, err := jwtutil.GenerateToken("u1", "customer", "", "u1@example.com")
	if err != nil {
		t.Fatal(err)
	}
	for _, when := range []string{"first deployment", "restart"} {
		start()
		if _, err := jwtutil.ValidateToken(token); err != nil {
			t.Fatalf("%s: an existing session was refused: %v", when, err)
		}
	}
	mr.FlushAll()
	start()
	if _, err := jwtutil.ValidateToken(token); err == nil || errors.Is(err, jwtutil.ErrExpiredToken) {
		t.Fatalf("after Redis lost its data: err = %v, want the token refused", err)
	}
}
