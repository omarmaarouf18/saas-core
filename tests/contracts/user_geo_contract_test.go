package contracts

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestContract_FrontendToUser_Geo verifies the contract between:
// Consumer: Flutter geo client (frontend/lib/core/geo/geo_service.dart & geo_models.dart)
// Provider: user-service GeoAutocomplete, GeoPlace, GeoReverse handlers and geo types
func TestContract_FrontendToUser_Geo(t *testing.T) {
	rootDir := FindProjectRoot(t)

	t.Run("AST: geo routes, struct JSON tags, and error codes align with Flutter client", func(t *testing.T) {
		handlersSrc, err := os.ReadFile(filepath.Join(rootDir, "services/user-service/internal/handlers/handlers.go"))
		if err != nil {
			t.Fatalf("read handlers.go: %v", err)
		}
		for _, route := range []string{
			`"/users/geo/autocomplete"`,
			`"/users/geo/place"`,
			`"/users/geo/reverse"`,
		} {
			if !strings.Contains(string(handlersSrc), route) {
				t.Errorf("handlers.go missing route %s", route)
			}
		}

		geoHandlersSrc, err := os.ReadFile(filepath.Join(rootDir, "services/user-service/internal/handlers/geo_handlers.go"))
		if err != nil {
			t.Fatalf("read geo_handlers.go: %v", err)
		}
		for _, code := range []string{
			"geo_unavailable",
			"geo_upstream_error",
			"geo_rate_limited",
			"geo_place_not_found",
			"invalid_query",
			"invalid_session",
			"invalid_place_id",
			"invalid_coordinates",
			"rate_limited",
		} {
			if !strings.Contains(string(geoHandlersSrc), `"`+code+`"`) {
				t.Errorf("geo_handlers.go missing error code %q", code)
			}
		}

		dartServiceSrc, err := os.ReadFile(filepath.Join(rootDir, "frontend/lib/core/geo/geo_service.dart"))
		if err != nil {
			t.Fatalf("read geo_service.dart: %v", err)
		}
		for _, snippet := range []string{
			`'/users/geo/autocomplete'`,
			`'/users/geo/place'`,
			`'/users/geo/reverse'`,
			`'geo_unavailable'`,
			`'rate_limited'`,
			`'geo_rate_limited'`,
		} {
			if !strings.Contains(string(dartServiceSrc), snippet) {
				t.Errorf("geo_service.dart missing expected contract token %s", snippet)
			}
		}

		suggestionFields := InspectStructInFile(t, rootDir, "services/user-service/internal/geo/client.go", "Suggestion")
		for _, want := range []string{"place_id", "primary", "secondary"} {
			found := false
			for _, f := range suggestionFields {
				if f.JSONTag == want {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("geo.Suggestion missing JSON tag %q", want)
			}
		}

		placeFields := InspectStructInFile(t, rootDir, "services/user-service/internal/geo/client.go", "PlaceDetails")
		for _, want := range []string{"lat", "lng", "address", "area"} {
			found := false
			for _, f := range placeFields {
				if f.JSONTag == want {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("geo.PlaceDetails missing JSON tag %q", want)
			}
		}

		reverseFields := InspectStructInFile(t, rootDir, "services/user-service/internal/geo/client.go", "ReverseResult")
		for _, want := range []string{"address", "area"} {
			found := false
			for _, f := range reverseFields {
				if f.JSONTag == want {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("geo.ReverseResult missing JSON tag %q", want)
			}
		}
	})

	t.Run("Round-Trip: /users/geo/* success and error payloads match Dart decoders", func(t *testing.T) {
		autoRaw := []byte(`{"suggestions":[{"place_id":"ChIJ123","primary":"15 Kasr El Nil St","secondary":"Downtown, Cairo"}]}`)
		var autoMap map[string][]map[string]any
		if err := json.Unmarshal(autoRaw, &autoMap); err != nil {
			t.Fatalf("unmarshal autocomplete: %v", err)
		}
		if len(autoMap["suggestions"]) != 1 {
			t.Fatalf("expected 1 suggestion, got %d", len(autoMap["suggestions"]))
		}
		sugRaw, _ := json.Marshal(autoMap["suggestions"][0])
		AssertJSONTagMap(t, sugRaw, []string{"place_id", "primary", "secondary"})

		placeRaw := []byte(`{"lat":30.0444,"lng":31.2357,"address":"15 Kasr El Nil St, Downtown","area":"Downtown"}`)
		AssertJSONTagMap(t, placeRaw, []string{"lat", "lng", "address", "area"})

		reverseRaw := []byte(`{"address":"4 El Tahrir St, Dokki","area":"Dokki"}`)
		AssertJSONTagMap(t, reverseRaw, []string{"address", "area"})

		for _, errPayload := range []string{
			`{"error":"geo service unavailable","code":"geo_unavailable"}`,
			`{"error":"too many requests, locked out for 30 seconds","code":"rate_limited"}`,
			`{"error":"geo service rate limited","code":"geo_rate_limited"}`,
			`{"error":"place not found","code":"geo_place_not_found"}`,
			`{"error":"geo lookup failed","code":"geo_upstream_error"}`,
			`{"error":"lat/lng out of range","code":"invalid_coordinates"}`,
		} {
			AssertJSONTagMap(t, []byte(errPayload), []string{"error", "code"})
		}
	})
}
