package store

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/project/user-service/internal/models"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// seedTenants stores n services, one per tenant. Every fifth tenant's
// subscription has expired and every seventh has none, so both are closed.
func seedTenants(t testing.TB, s *MongoDB, n int) (open map[string]bool) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()
	open = make(map[string]bool)
	services := make([]any, 0, n)
	subs := make([]any, 0, n)
	for i := range n {
		tenant := fmt.Sprintf("tenant-%03d", i)
		services = append(services, models.Service{ID: "svc-" + tenant, TenantID: tenant, Name: tenant, Category: "delivery", Location: models.GeoJSONPoint{Type: "Point", Coordinates: []float64{31.2, 30}}})
		if i%7 == 0 {
			continue
		}
		expires := now.Add(24 * time.Hour)
		if i%5 == 0 {
			expires = now.Add(-24 * time.Hour)
		} else {
			open[tenant] = true
		}
		subs = append(subs, bson.M{
			"_id": "sub-" + tenant, "tenant_id": tenant, "tier": "paid", "started_at": now.Add(-48 * time.Hour), "expires_at": expires,
		})
	}
	if _, err := s.services.InsertMany(ctx, services); err != nil {
		t.Fatalf("seed services: %v", err)
	}
	if _, err := s.subscriptions.InsertMany(ctx, subs); err != nil {
		t.Fatalf("seed subscriptions: %v", err)
	}
	return open
}

func TestListServicesOpenOnly_ManyTenants(t *testing.T) {
	s := beErrStore(t)
	open := seedTenants(t, s, 60)
	got, err := s.ListServicesOpenOnly(context.Background(), "", false, 0, 0, 0, 200, 0)
	if err != nil {
		t.Fatalf("ListServicesOpenOnly: %v", err)
	}
	if len(got) != len(open) {
		t.Errorf("listed %d services, want %d", len(got), len(open))
	}
	for _, svc := range got {
		if !open[svc.TenantID] {
			t.Errorf("the service of closed tenant %s is listed", svc.TenantID)
		}
	}
}

func BenchmarkListServicesOpenOnly(b *testing.B) {
	s := beErrStore(b)
	seedTenants(b, s, 200)
	for _, page := range []int64{50, 200} {
		b.Run(fmt.Sprintf("page=%d", page), func(b *testing.B) {
			for b.Loop() {
				if _, err := s.ListServicesOpenOnly(context.Background(), "", false, 0, 0, 0, page, 0); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
