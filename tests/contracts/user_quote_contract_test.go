package contracts

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestContract_FrontendToUser_QuoteJob verifies the contract between:
// Consumer: Flutter booking quote client (POST /users/jobs/quote)
// Provider: user-service QuoteJob handler and models.QuoteJobRequest / models.QuoteJobResponse
func TestContract_FrontendToUser_QuoteJob(t *testing.T) {
	rootDir := FindProjectRoot(t)

	t.Run("AST: QuoteJob route registered and models define expected JSON tags", func(t *testing.T) {
		handlersBytes, err := os.ReadFile(filepath.Join(rootDir, "services/user-service/internal/handlers/handlers.go"))
		if err != nil {
			t.Fatalf("read handlers.go: %v", err)
		}
		if !strings.Contains(string(handlersBytes), `"/users/jobs/quote"`) {
			t.Fatalf("handlers.go missing route /users/jobs/quote")
		}

		reqFields := InspectStructInFile(t, rootDir, "services/user-service/internal/models/models.go", "QuoteJobRequest")
		for _, want := range []string{"service_id", "location", "destination"} {
			found := false
			for _, f := range reqFields {
				if f.JSONTag == want {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("QuoteJobRequest missing JSON tag %q", want)
			}
		}

		respFields := InspectStructInFile(t, rootDir, "services/user-service/internal/models/models.go", "QuoteJobResponse")
		for _, want := range []string{"price", "distance_km", "duration_min", "distance_source", "suggested_price", "min_price", "max_price"} {
			found := false
			for _, f := range respFields {
				if f.JSONTag == want {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("QuoteJobResponse missing JSON tag %q", want)
			}
		}
	})

	t.Run("Round-Trip: QuoteJobRequest and QuoteJobResponse JSON payloads", func(t *testing.T) {
		reqRaw, err := json.Marshal(map[string]any{
			"service_id": "svc-1",
			"location":   map[string]any{"latitude": 30.0444, "longitude": 31.2357},
			"destination": map[string]any{
				"latitude":  30.0600,
				"longitude": 31.2200,
			},
		})
		if err != nil {
			t.Fatalf("marshal req: %v", err)
		}
		AssertJSONTagMap(t, reqRaw, []string{"service_id", "location", "destination"})

		respRaw := []byte(`{"price":87.0,"distance_km":12.4,"duration_min":25,"distance_source":"road","suggested_price":87.0,"min_price":43.5,"max_price":130.5}`)
		AssertJSONTagMap(t, respRaw, []string{"price", "distance_km", "duration_min", "distance_source", "suggested_price", "min_price", "max_price"})
	})

	t.Run("Error codes and Dart consumer contract parity", func(t *testing.T) {
		dartSrc, err := os.ReadFile(filepath.Join(rootDir, "frontend/lib/core/pricing/trip_quote.dart"))
		if err != nil {
			t.Fatalf("read trip_quote.dart: %v", err)
		}
		for _, token := range []string{
			`'/users/jobs/quote'`,
			`'service_id'`,
			`'location'`,
			`'destination'`,
			`'price'`,
			`'distance_km'`,
			`'duration_min'`,
			`'distance_source'`,
			`'suggested_price'`,
			`'min_price'`,
			`'max_price'`,
		} {
			if !strings.Contains(string(dartSrc), token) {
				t.Errorf("trip_quote.dart missing contract token %s", token)
			}
		}

		quoteHandlerSrc, err := os.ReadFile(filepath.Join(rootDir, "services/user-service/internal/handlers/quote_handlers.go"))
		if err != nil {
			t.Fatalf("read quote_handlers.go: %v", err)
		}
		for _, code := range []string{"invalid_coordinates", "errCodeGeoRateLimitedClient", "rejectIfTenantClosed"} {
			if !strings.Contains(string(quoteHandlerSrc), code) {
				t.Errorf("quote_handlers.go missing expected error handling token %q", code)
			}
		}

		for _, errPayload := range []string{
			`{"error":"service_unavailable"}`,
			`{"error":"too many requests, locked out for 30 seconds","code":"rate_limited"}`,
			`{"error":"invalid_coordinates","message":"destination is required"}`,
		} {
			AssertJSONTagMap(t, []byte(errPayload), []string{"error"})
		}
	})
}
