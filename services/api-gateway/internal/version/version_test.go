package version

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// allowedTestDownloadURL is a policy-compliant (SEC-02) download URL used by
// store tests that only need a value the validator accepts.
const allowedTestDownloadURL = "https://github.com/omarmaarouf18/quick-delivery-mobile/releases/latest/download/app-release.apk"

func TestValidateDownloadURL(t *testing.T) {
	valid := []string{
		allowedTestDownloadURL,
		"https://github.com/owner/repo/releases/download/v1/app.apk",
		"https://play.google.com/store/apps/details?id=com.project.quickdelivery",
		"https://GITHUB.COM/owner/repo/releases/download/v1/app.apk",
	}
	for _, u := range valid {
		if err := ValidateDownloadURL(u); err != nil {
			t.Errorf("ValidateDownloadURL(%q) = %v, want nil", u, err)
		}
	}

	invalid := []string{
		"",
		"http://github.com/owner/repo/releases/download/v1/app.apk",
		"https://evil.example.com/app.apk",
		"https://github.com.evil.example.com/app.apk",
		"https://notgithub.com/owner/repo/app.apk",
		"https://play.google.com.evil.example.com/app",
		"ftp://github.com/app.apk",
		"https:///no-host",
	}
	for _, u := range invalid {
		if err := ValidateDownloadURL(u); err == nil {
			t.Errorf("ValidateDownloadURL(%q) = nil, want error", u)
		}
	}
}

func TestPlatformVersions_DownloadURLFor(t *testing.T) {
	const (
		wantCustomer  = "https://github.com/omarmaarouf18/quick-delivery-mobile/releases/latest/download/waddify.apk"
		wantConsole   = "https://github.com/omarmaarouf18/quick-delivery-mobile/releases/latest/download/waddify-console.apk"
		wantEmployees = "https://github.com/omarmaarouf18/quick-delivery-mobile/releases/latest/download/waddify-employees.apk"
		wantRelease   = "https://github.com/omarmaarouf18/quick-delivery-mobile/releases/latest"
		customPlayURL = "https://play.google.com/store/apps/details?id=app.waddify"
	)

	tests := []struct {
		name        string
		downloadURL string
		client      string
		want        string
	}{
		{name: "customer with default", downloadURL: allowedTestDownloadURL, client: "customer", want: wantCustomer},
		{name: "console with default", downloadURL: allowedTestDownloadURL, client: "console", want: wantConsole},
		{name: "employees with default", downloadURL: allowedTestDownloadURL, client: "employees", want: wantEmployees},
		{name: "empty client with legacy default gets release page", downloadURL: allowedTestDownloadURL, client: "", want: wantRelease},
		{name: "unknown client with legacy default gets release page", downloadURL: allowedTestDownloadURL, client: "other", want: wantRelease},
		{name: "empty client with custom URL keeps custom URL", downloadURL: customPlayURL, client: "", want: customPlayURL},
		{name: "unknown client with custom URL keeps custom URL", downloadURL: customPlayURL, client: "legacy", want: customPlayURL},
		{name: "customer with custom URL still gets customer APK", downloadURL: customPlayURL, client: "customer", want: wantCustomer},
		{name: "console with custom URL still gets console APK", downloadURL: customPlayURL, client: "console", want: wantConsole},
		{name: "employees with custom URL still gets employees APK", downloadURL: customPlayURL, client: "employees", want: wantEmployees},
		{name: "empty client with empty URL returns empty", downloadURL: "", client: "", want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := PlatformVersions{DownloadURL: tc.downloadURL}
			if got := cfg.DownloadURLFor(tc.client); got != tc.want {
				t.Errorf("DownloadURLFor(%q) with DownloadURL=%q = %q, want %q", tc.client, tc.downloadURL, got, tc.want)
			}
		})
	}
}

func setupTestVersionMongo(t *testing.T) (*mongo.Client, string, func()) {
	mongoURI := os.Getenv("MONGO_URI")
	if mongoURI == "" {
		mongoURI = "mongodb://root:devpassword123@localhost:27017/saas_platform?authSource=admin"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	client, err := mongo.Connect(options.Client().ApplyURI(mongoURI))
	if err != nil {
		t.Skipf("skipping MongoDB version tests: %v", err)
		return nil, "", nil
	}

	if err := client.Ping(ctx, nil); err != nil {
		_ = client.Disconnect(ctx)
		t.Skipf("skipping MongoDB version tests: ping failed: %v", err)
		return nil, "", nil
	}

	dbName := fmt.Sprintf("saas_version_test_%d", time.Now().UnixNano())
	cleanup := func() {
		cleanupCtx, cCancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cCancel()
		_ = client.Database(dbName).Drop(cleanupCtx)
		_ = client.Disconnect(cleanupCtx)
	}

	return client, dbName, cleanup
}

func TestVersionStore_InMemoryRevisionIncrement(t *testing.T) {
	store := NewStore(nil, "")

	cfg1, err := store.GetConfig(context.Background())
	if err != nil {
		t.Fatalf("GetConfig failed: %v", err)
	}
	if cfg1.Revision != 0 {
		t.Fatalf("expected initial revision 0, got %d", cfg1.Revision)
	}

	updated, err := store.UpdateConfig(context.Background(), PlatformVersions{
		LatestVersion:           "1.2.0",
		MinimumSupportedVersion: "1.1.0",
		DownloadURL:             allowedTestDownloadURL,
	})
	if err != nil {
		t.Fatalf("UpdateConfig failed: %v", err)
	}
	if updated.Revision != 1 {
		t.Fatalf("expected revision 1, got %d", updated.Revision)
	}

	cfg2, err := store.GetConfig(context.Background())
	if err != nil {
		t.Fatalf("GetConfig failed: %v", err)
	}
	if cfg2.Revision != 1 || cfg2.LatestVersion != "1.2.0" {
		t.Fatalf("expected cached revision 1 and version 1.2.0, got revision %d version %s", cfg2.Revision, cfg2.LatestVersion)
	}
}

func TestVersionStore_MongoDB_PersistBeforeCacheAndRevision(t *testing.T) {
	client, dbName, cleanup := setupTestVersionMongo(t)
	if client == nil {
		return
	}
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	store := NewStore(client, dbName)

	// First update
	v1, err := store.UpdateConfig(ctx, PlatformVersions{
		LatestVersion:           "2.0.0",
		MinimumSupportedVersion: "1.5.0",
		DownloadURL:             allowedTestDownloadURL,
	})
	if err != nil {
		t.Fatalf("UpdateConfig 1 failed: %v", err)
	}
	if v1.Revision != 1 {
		t.Fatalf("expected revision 1 after first update, got %d", v1.Revision)
	}

	// Second update increments revision monotonically
	v2, err := store.UpdateConfig(ctx, PlatformVersions{
		LatestVersion:           "2.1.0",
		MinimumSupportedVersion: "2.0.0",
		DownloadURL:             allowedTestDownloadURL,
	})
	if err != nil {
		t.Fatalf("UpdateConfig 2 failed: %v", err)
	}
	if v2.Revision != 2 {
		t.Fatalf("expected revision 2 after second update, got %d", v2.Revision)
	}

	// Persist failure: pass cancelled context.
	// In-memory cache must NOT be corrupted with failed update values.
	cancelledCtx, cancelNow := context.WithCancel(context.Background())
	cancelNow()

	_, err = store.UpdateConfig(cancelledCtx, PlatformVersions{
		LatestVersion:           "3.0.0",
		MinimumSupportedVersion: "3.0.0",
		DownloadURL:             allowedTestDownloadURL,
	})
	if err == nil {
		t.Fatalf("expected UpdateConfig to fail with cancelled context, got nil")
	}

	// Cache must still hold v2 ("2.1.0" with Revision 2)
	cached, err := store.GetConfig(ctx)
	if err != nil {
		t.Fatalf("GetConfig failed: %v", err)
	}
	if cached.LatestVersion != "2.1.0" || cached.Revision != 2 {
		t.Fatalf("in-memory cache was corrupted after failed persist! got version %s, revision %d", cached.LatestVersion, cached.Revision)
	}
}
