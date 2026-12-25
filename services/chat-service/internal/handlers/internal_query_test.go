package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/project/shared/infra/resilience"
)

// #31: the job ID comes from the channel name the client sends, so it must
// reach user-service as one id value. A participant of job-1 must not get in
// through a made-up channel such as "job:job-1&x=1", whose name differs from
// the real one but used to resolve to the same job.
func TestCanAccessChannel_JobIDIsOneQueryValue(t *testing.T) {
	var gotQuery map[string][]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query()
		if r.URL.Query().Get("id") != "job-1" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"user_id": "customer-1"})
	}))
	defer srv.Close()

	c := &Chat{
		userServiceURL: srv.URL,
		userClient:     resilience.NewClient(http.DefaultClient, "user-test", 2, time.Second),
	}

	if allowed, err := c.canAccessChannel("customer-1", "job:job-1"); err != nil || !allowed {
		t.Fatalf("real channel: got allowed=%v err=%v, want true", allowed, err)
	}

	for _, jobID := range []string{"job-1&x=1", "job-1#x", "job-1&id=job-2", "job+1", "job%2D1", "job 1"} {
		gotQuery = nil
		if allowed, _ := c.canAccessChannel("customer-1", "job:"+jobID); allowed {
			t.Errorf("channel %q: access allowed", "job:"+jobID)
		}
		if len(gotQuery) != 1 || len(gotQuery["id"]) != 1 || gotQuery["id"][0] != jobID {
			t.Errorf("job ID %q reached user-service as %v", jobID, gotQuery)
		}
	}
}
