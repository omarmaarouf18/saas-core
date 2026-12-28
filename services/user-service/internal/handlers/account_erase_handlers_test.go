package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/project/shared/infra/jwtutil"
	"github.com/project/shared/infra/storage"
	"github.com/project/user-service/internal/models"
)

func TestEraseAccountHandler(t *testing.T) {
	svc, s, cleanup := setupTestUserService(t)
	if svc == nil {
		return
	}
	defer cleanup()
	ctx := context.Background()
	mux := http.NewServeMux()
	svc.RegisterRoutes(mux)

	call := func(method, token, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/users/internal/account/erase", strings.NewReader(body))
		req.Header.Set("X-Internal-Token", token)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	const tok = "test-internal-token"
	stor, err := storage.NewLocalStorageWithPath(t.TempDir(), "/api/v1", "/users/services/photo", "secret", "", "test")
	if err != nil {
		t.Fatal(err)
	}
	svc.SetStorage(stor)

	for name, tc := range map[string]struct {
		method, token, body string
		want                int
	}{
		"wrong method": {"GET", tok, "", 405},
		"no token":     {"POST", "", `{"user_ids":["a"]}`, 401},
		"wrong token":  {"POST", "nope", `{"user_ids":["a"]}`, 401},
		"bad json":     {"POST", tok, `{`, 400},
		"no ids":       {"POST", tok, `{}`, 400},
		"empty id":     {"POST", tok, `{"user_ids":["a",""]}`, 400},
	} {
		if rec := call(tc.method, tc.token, tc.body); rec.Code != tc.want {
			t.Errorf("%s: %d, want %d (%s)", name, rec.Code, tc.want, rec.Body)
		}
	}

	photoKey := "services/svc-1/photo_abc.jpg"
	if err := svc.storage.Upload(ctx, photoKey, strings.NewReader("img"), "image/jpeg"); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateService(ctx, &models.Service{ID: "svc-1", TenantID: "own", PhotoURL: photoKey, Location: models.GeoJSONPoint{Type: "Point", Coordinates: []float64{31, 30}}}); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateJob(ctx, &models.Job{ID: "j", OwnerID: "own", UserID: "cust", Status: models.JobStatusActive}); err != nil {
		t.Fatal(err)
	}

	// An open job refuses the erase and nothing is touched.
	rec := call("POST", tok, `{"user_ids":["own"]}`)
	if rec.Code != http.StatusConflict || strings.TrimSpace(rec.Body.String()) != `{"error":"account_deletion_blocked","blockers":[{"code":"open_jobs","count":1}]}` {
		t.Fatalf("open job: %d %s", rec.Code, rec.Body)
	}
	if s.GetServiceByID(ctx, "svc-1") == nil {
		t.Fatal("a refused erase deleted the service")
	}

	if err := s.UpdateJobStatus(ctx, "j", models.JobStatusCompleted); err != nil {
		t.Fatal(err)
	}
	if rec = call("POST", tok, `{"user_ids":["own"]}`); rec.Code != http.StatusOK {
		t.Fatalf("erase: %d %s", rec.Code, rec.Body)
	}
	if s.GetServiceByID(ctx, "svc-1") != nil {
		t.Error("the service is still there")
	}
	if f, err := svc.storage.OpenFile(photoKey); err == nil {
		f.Close()
		t.Error("the service photo is still there")
	}
}

func TestCloseAccountHandler(t *testing.T) {
	svc, s, cleanup := setupTestUserService(t)
	if svc == nil {
		return
	}
	defer cleanup()
	ctx := context.Background()
	mux := http.NewServeMux()
	svc.RegisterRoutes(mux)
	call := func(token, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/users/internal/account/close", strings.NewReader(body))
		req.Header.Set("X-Internal-Token", token)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	const tok = "test-internal-token"
	const closeOwn, openOwn = `{"user_ids":["own"],"closed":true}`, `{"user_ids":["own"],"closed":false}`

	if rec := call("nope", closeOwn); rec.Code != http.StatusUnauthorized {
		t.Errorf("wrong token: %d", rec.Code)
	}
	if rec := call(tok, `{"user_ids":["own"]}`); rec.Code != http.StatusBadRequest {
		t.Errorf("without closed: %d, want 400", rec.Code)
	}

	for id, tenant := range map[string]string{"svc-own": "own", "svc-other": "other"} {
		if err := s.CreateService(ctx, &models.Service{ID: id, TenantID: tenant, Latitude: 30, Longitude: 31, Location: models.GeoJSONPoint{Type: "Point", Coordinates: []float64{31, 30}}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.CreateJob(ctx, &models.Job{ID: "j", OwnerID: "own", UserID: "cust", Status: models.JobStatusActive}); err != nil {
		t.Fatal(err)
	}
	// visible: what the marketplace shows, listed and by ID.
	visible := func(id string) bool {
		t.Helper()
		listed := map[bool]bool{}
		for _, near := range []bool{false, true} {
			for _, sv := range must(s.ListServices(ctx, "", near, 30, 31, 10, 200, 0)) {
				if sv.ID == id {
					listed[near] = true
				}
			}
		}
		byPath, byQuery := httptest.NewRecorder(), httptest.NewRecorder()
		mux.ServeHTTP(byPath, httptest.NewRequest("GET", "/users/services/"+id, nil))
		mux.ServeHTTP(byQuery, httptest.NewRequest("GET", "/users/services?id="+id, nil))
		all := []bool{listed[false], listed[true], byPath.Code == 200, byQuery.Code == 200}
		for _, v := range all[1:] {
			if v != all[0] {
				t.Errorf("%s: list, nearby, path and query disagree: %v", id, all)
			}
		}
		return all[0]
	}

	if rec := call(tok, closeOwn); rec.Code != http.StatusConflict || !visible("svc-own") {
		t.Fatalf("open job: %d %s", rec.Code, rec.Body)
	}
	if err := s.UpdateJobStatus(ctx, "j", models.JobStatusCompleted); err != nil {
		t.Fatal(err)
	}
	if rec := call(tok, closeOwn); rec.Code != http.StatusOK || visible("svc-own") {
		t.Errorf("close: %d %s", rec.Code, rec.Body)
	}
	if !visible("svc-other") {
		t.Error("another owner's service was closed")
	}
	quote := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/users/jobs/quote", strings.NewReader(`{"service_id":"svc-own","location":{"latitude":30,"longitude":31},"destination":{"latitude":30.1,"longitude":31.1}}`))
	cust, err := jwtutil.GenerateToken("cust", "user", "", "cust@example.com", []string{"pwd"})
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+cust)
	mux.ServeHTTP(quote, req)
	if quote.Code != http.StatusBadRequest || !strings.Contains(quote.Body.String(), "service not found") {
		t.Errorf("quote on a closed service: %d %s", quote.Code, quote.Body)
	}
	if rec := call(tok, openOwn); rec.Code != http.StatusOK || !visible("svc-own") {
		t.Errorf("reopen: %d %s", rec.Code, rec.Body)
	}
}
