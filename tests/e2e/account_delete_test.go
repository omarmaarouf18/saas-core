package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// accountDeletePasswordHash is the bcrypt hash of "Password123!".
const accountDeletePasswordHash = "$2a$10$YiMu7lRPp2KwlUHwQHy5T.nJ/JTFSMQpLUvX0QUpDwVBicui9wvfK"

// TestE2E_AccountDelete deletes a customer account through the gateway
// (issue #61) and brings it back by signing in. The erase itself runs 30 days
// later, so only the unit tests of the services cover it.
func TestE2E_AccountDelete(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	cfg := LoadConfig()
	db, err := ConnectStagingDB(ctx, cfg.MongoURI)
	if err != nil {
		t.Fatalf("connect to staging DB: %v", err)
	}
	defer db.Close(ctx)

	ts := time.Now().UnixNano()
	custID := fmt.Sprintf("cust_delete_%d", ts)
	custEmail := custID + "@staging.local"
	ownerID := fmt.Sprintf("owner_delete_%d", ts)
	jobID := fmt.Sprintf("job_delete_%d", ts)

	users := db.client.Database("staging_auth_db").Collection("users")
	jobs := db.client.Database("staging_user_db").Collection("jobs")
	defer func() {
		db.CleanupTestEntities(ctx, []string{ownerID}, []string{custID})
		_ = FlushAllAuthRateLimits(ctx, cfg.RedisURI)
	}()
	_ = FlushAllAuthRateLimits(ctx, cfg.RedisURI)

	if err := db.SeedCustomer(ctx, "", custID, custEmail); err != nil {
		t.Fatalf("seed customer: %v", err)
	}
	if _, err := users.UpdateOne(ctx, bson.M{"_id": custID}, bson.M{"$set": bson.M{"password": accountDeletePasswordHash, "two_factor_enabled": false}}); err != nil {
		t.Fatalf("seed password: %v", err)
	}
	if err := db.SeedJob(ctx, bson.M{
		"_id":           jobID,
		"tenant_id":     ownerID,
		"owner_id":      ownerID,
		"user_id":       custID,
		"status":        "pending",
		"customer_name": "Delete Me",
		"location":      bson.M{"latitude": 30.044412, "longitude": 31.235712, "address": "12 Tahrir Square"},
		"created_at":    time.Now().UTC(),
	}); err != nil {
		t.Fatalf("seed job: %v", err)
	}
	token, err := cfg.GenerateJWT(custID, "user", "", custEmail)
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}
	userURL := cfg.GatewayURL + "/api/v1/auth/user"
	deleteAccount := func(password string) (int, []byte) {
		t.Helper()
		resp, body, err := DoJSONRequest(ctx, http.MethodDelete, userURL, token, map[string]string{"password": password})
		if err != nil {
			t.Fatalf("DELETE /auth/user: %v", err)
		}
		return resp.StatusCode, body
	}

	if code, body := deleteAccount("WrongPassword999!"); code != http.StatusUnauthorized {
		t.Fatalf("wrong password: expected 401, got %d: %s", code, body)
	}

	code, body := deleteAccount("Password123!")
	if code != http.StatusConflict {
		t.Fatalf("open job: expected 409, got %d: %s", code, body)
	}
	var blocked struct {
		Error    string `json:"error"`
		Blockers []struct {
			Code string `json:"code"`
		} `json:"blockers"`
	}
	if err := json.Unmarshal(body, &blocked); err != nil || blocked.Error != "account_deletion_blocked" ||
		len(blocked.Blockers) != 1 || blocked.Blockers[0].Code != "open_jobs" {
		t.Fatalf("open job: unexpected body (err=%v): %s", err, body)
	}
	if resp, body, err := GetJSON(ctx, userURL, token); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("a refused deletion must keep the session (err=%v): %s", err, body)
	}

	if _, err := jobs.UpdateOne(ctx, bson.M{"_id": jobID}, bson.M{"$set": bson.M{"status": "cancelled"}}); err != nil {
		t.Fatalf("close job: %v", err)
	}
	if code, body := deleteAccount("Password123!"); code != http.StatusOK {
		t.Fatalf("delete: expected 200, got %d: %s", code, body)
	}

	if resp, _, err := GetJSON(ctx, userURL, token); err != nil || resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("the old session must stop working (err=%v)", err)
	}
	var closed struct {
		DeleteAfter time.Time `bson:"delete_after"`
	}
	if err := users.FindOne(ctx, bson.M{"_id": custID}).Decode(&closed); err != nil || time.Until(closed.DeleteAfter) < 29*24*time.Hour {
		t.Fatalf("the account must be kept for 30 days: delete_after=%s err=%v", closed.DeleteAfter, err)
	}

	// A token of the same second as the revocation is not accepted.
	time.Sleep(1100 * time.Millisecond)
	resp, body, err := PostJSON(ctx, cfg.GatewayURL+"/api/v1/auth/login", "", map[string]string{"email": custEmail, "password": "Password123!"})
	var login struct {
		Token    string `json:"token"`
		Restored bool   `json:"account_restored"`
	}
	if err != nil || resp.StatusCode != http.StatusOK || json.Unmarshal(body, &login) != nil || !login.Restored {
		t.Fatalf("signing in must restore the account (err=%v): %s", err, body)
	}
	if resp, body, err := GetJSON(ctx, userURL, login.Token); err != nil || resp.StatusCode != http.StatusOK {
		t.Errorf("the restored account does not work (err=%v): %s", err, body)
	}
}
