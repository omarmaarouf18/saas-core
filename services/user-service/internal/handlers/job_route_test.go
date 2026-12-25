package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/project/shared/infra/jwtutil"
	"github.com/project/user-service/internal/geo"
	"github.com/project/user-service/internal/models"
)

// Google's documented example line and the points it decodes to.
const testPolyline = "_p~iF~ps|U_ulLnnqC_mqNvxq`@"

var testRoutePoints = []models.RoutePoint{{38.5, -120.2}, {40.7, -120.95}, {43.252, -126.453}}

func TestPriceTrip_RoutePoints(t *testing.T) {
	svc := &models.Service{Category: "delivery", TenantBasePrice: 10, TenantPricePerKM: 2}
	from := models.Location{Latitude: 30.04, Longitude: 31.23}
	to := models.Location{Latitude: 30.06, Longitude: 31.22}

	for name, tc := range map[string]struct {
		polyline string
		want     []models.RoutePoint
	}{
		"line":          {testPolyline, testRoutePoints},
		"no line":       {"", nil},
		"broken line":   {"_p~iF", nil},
		"single point":  {"_p~iF~ps|U", nil},
		"not our bytes": {"\u0637\u0631\u064a\u0642", nil},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_ = json.NewEncoder(w).Encode(map[string]any{"routes": []map[string]any{{
					"distanceMeters": 5000, "duration": "600s",
					"polyline": map[string]any{"encodedPolyline": tc.polyline},
				}}})
			}))
			defer srv.Close()
			client := geo.NewClient(geo.Config{APIKey: "k", RoutesBaseURL: srv.URL})

			tp := priceTripWithGeo(context.Background(), client, svc, from, to)
			if tp.Price != 20 || tp.DistanceSource != models.DistanceSourceRoad {
				t.Errorf("price = %v (%s), want 20 (road): the line must not touch the price", tp.Price, tp.DistanceSource)
			}
			if !reflect.DeepEqual(tp.RoutePoints, tc.want) {
				t.Errorf("RoutePoints = %v, want %v", tp.RoutePoints, tc.want)
			}
		})
	}

	if tp := priceTripWithGeo(context.Background(), geo.NewClient(geo.Config{}), svc, from, to); tp.RoutePoints != nil {
		t.Errorf("RoutePoints without a key = %v, want none", tp.RoutePoints)
	}
}

// Books a job without a courier and follows the line from the pricing call to
// the customer and the couriers.
func TestJobRoute_BookingToMap(t *testing.T) {
	for name, tc := range map[string]struct {
		apiKey string
		want   []models.RoutePoint
	}{
		"with a Google key":    {"test-routes-key", testRoutePoints},
		"without a Google key": {"", nil},
	} {
		t.Run(name, func(t *testing.T) {
			u, s, _, cleanup := setupDispatchTestHarness(t)
			if u == nil {
				return
			}
			defer cleanup()

			var googleCalls atomic.Int32
			google := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				googleCalls.Add(1)
				_ = json.NewEncoder(w).Encode(map[string]any{"routes": []map[string]any{{
					"distanceMeters": 29400, "duration": "2100s",
					"polyline": map[string]any{"encodedPolyline": testPolyline},
				}}})
			}))
			defer google.Close()
			u.SetGeoClient(geo.NewClient(geo.Config{APIKey: tc.apiKey, RoutesBaseURL: google.URL}))

			ctx := context.Background()
			const (
				ownerID = "tenant-route"
				custID  = "cust-route"
				empID   = "emp-one-under-tenant-route"
				otherID = "emp-two-under-tenant-route"
			)
			if err := s.UpsertSubscription(ctx, &models.Subscription{TenantID: ownerID, Tier: models.PlanPaid, ExpiresAt: time.Now().UTC().Add(24 * time.Hour)}); err != nil {
				t.Fatal(err)
			}
			mustCreateService(t, s, ctx, &models.Service{ID: "svc-route", TenantID: ownerID, Name: "Delivery", Category: "delivery", TenantBasePrice: 20, TenantPricePerKM: 5, Latitude: 30, Longitude: 31})
			if err := s.UpsertEmployeeLocation(ctx, &models.EmployeeLocation{TenantID: ownerID, EmployeeID: empID, Latitude: 30.01, Longitude: 31, UpdatedAt: time.Now().UTC()}); err != nil {
				t.Fatal(err)
			}
			token := func(id, role string) string {
				tok, err := jwtutil.GenerateToken(id, role, ownerID, id+"@test.com")
				if err != nil {
					t.Fatal(err)
				}
				return tok
			}
			getJob := func(query, tok string) *httptest.ResponseRecorder {
				req := httptest.NewRequest(http.MethodGet, "/users/jobs/get"+query, nil)
				req.Header.Set("Authorization", "Bearer "+tok)
				rec := httptest.NewRecorder()
				u.GetJob(rec, req)
				return rec
			}
			var jobID string
			expectRoute := func(who, tok string, want []models.RoutePoint) {
				t.Helper()
				rec := getJob("?id="+jobID, tok)
				var got struct {
					RoutePoints []models.RoutePoint `json:"route_points"`
				}
				if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
					t.Fatalf("%s: GET job = %d %s (%v)", who, rec.Code, rec.Body.String(), err)
				}
				if !reflect.DeepEqual(got.RoutePoints, want) {
					t.Errorf("%s: route_points = %v, want %v", who, got.RoutePoints, want)
				}
				if want == nil && strings.Contains(rec.Body.String(), "route_points") {
					t.Errorf("%s: route_points must be left out when there is no route", who)
				}
			}

			body, _ := json.Marshal(map[string]any{
				"service_id": "svc-route", "user_id": token(custID, "user"), "payment_method": "cod",
				"location":    models.Location{Latitude: 30, Longitude: 31},
				"destination": models.Location{Latitude: 30.08, Longitude: 31.28},
			})
			rec := httptest.NewRecorder()
			u.TrackJob(rec, httptest.NewRequest(http.MethodPost, "/users/jobs/track", bytes.NewReader(body)))
			var booked struct {
				Job models.Job `json:"job"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &booked); err != nil || rec.Code != http.StatusCreated {
				t.Fatalf("TrackJob = %d %s", rec.Code, rec.Body.String())
			}
			jobID = booked.Job.ID

			expectRoute("customer, offer pending", token(custID, "user"), tc.want)
			expectRoute("offered courier", token(empID, "employee"), tc.want)
			if rec := getJob("?id="+jobID, token(otherID, "employee")); rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), "route_points") {
				t.Errorf("another courier: %d %s, want 403 without a route", rec.Code, rec.Body.String())
			}
			if rec := getJob("", token(empID, "employee")); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "route_points") {
				t.Errorf("courier job list = %d %s, want no route in lists", rec.Code, rec.Body.String())
			}

			acceptReq := httptest.NewRequest(http.MethodPost, "/users/employee/jobs/"+jobID+"/accept", strings.NewReader(`{"job_id":"`+jobID+`"}`))
			acceptReq.Header.Set("Authorization", "Bearer "+token(empID, "employee"))
			rec = httptest.NewRecorder()
			u.AcceptJobOffer(rec, acceptReq)
			if rec.Code != http.StatusOK {
				t.Fatalf("AcceptJobOffer = %d %s", rec.Code, rec.Body.String())
			}
			before := googleCalls.Load()
			expectRoute("customer, active", token(custID, "user"), tc.want)
			expectRoute("assigned courier", token(empID, "employee"), tc.want)
			if got := googleCalls.Load(); got != before {
				t.Errorf("reading the route called Google %d times, want 0", got-before)
			}
			// One pricing call at booking and one at acceptance, as before.
			if want := int32(2); tc.apiKey != "" && before != want {
				t.Errorf("Google calls = %d, want %d", before, want)
			}

			if err := s.UpdateJobStatus(ctx, jobID, models.JobStatusCompleted, models.JobStatusHistoryEntry{Status: models.JobStatusCompleted, At: time.Now().UTC(), ActorRole: models.ActorRoleSystem}); err != nil {
				t.Fatal(err)
			}
			expectRoute("assigned courier, finished job", token(empID, "employee"), nil)
		})
	}
}
