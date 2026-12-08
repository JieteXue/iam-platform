package iamclient

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCheckWithClientCredentials(t *testing.T) {
	var tokenCalls, checkCalls int
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		tokenCalls++
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		if r.Form.Get("client_id") != "platform-a-api" || r.Form.Get("client_secret") != "secret" {
			t.Fatalf("unexpected form: %v", r.Form)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "token-1", "expires_in": 300})
	})
	mux.HandleFunc("/api/v1/authorization/check", func(w http.ResponseWriter, r *http.Request) {
		checkCalls++
		if got := r.Header.Get("Authorization"); got != "Bearer token-1" {
			t.Fatalf("unexpected authorization header: %q", got)
		}
		var req CheckRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		if req.UserID != "user-1" || req.Platform != "teaching" || req.Action != "course.view" {
			t.Fatalf("unexpected request: %+v", req)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"allowed": true, "decision_id": "d-1", "user_id": req.UserID,
			"platform": req.Platform, "action": req.Action, "reason": "ok", "policy_version": 3,
			"sources": []map[string]any{{"type": "GROUP", "binding_id": "b-1", "group_name": "研发人员", "role_code": "admin", "role_name": "管理员", "scope_type": "GLOBAL"}},
		})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	client, err := New(Config{
		BaseURL: srv.URL,
		TokenSource: &ClientCredentials{
			TokenURL: srv.URL + "/token", ClientID: "platform-a-api", ClientSecret: "secret", HTTPClient: srv.Client(),
		},
		HTTPClient: srv.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	d, err := client.Check(context.Background(), CheckRequest{
		UserID: "user-1", Platform: "teaching", Resource: Resource{}, Action: "course.view",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !d.Allowed || d.DecisionID != "d-1" || len(d.Sources) != 1 || d.Sources[0].GroupName != "研发人员" {
		t.Fatalf("unexpected decision: %+v", d)
	}
	if tokenCalls != 1 || checkCalls != 1 {
		t.Fatalf("unexpected call counts: token=%d check=%d", tokenCalls, checkCalls)
	}
	// The token must be cached.
	if _, err := client.Check(context.Background(), CheckRequest{UserID: "user-1", Platform: "teaching", Action: "course.view"}); err != nil {
		t.Fatal(err)
	}
	if tokenCalls != 1 || checkCalls != 2 {
		t.Fatalf("token was not cached: token=%d check=%d", tokenCalls, checkCalls)
	}
}

func TestAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":{"code":"forbidden","message":"client is not allowed"}}`))
	}))
	defer srv.Close()
	client, _ := New(Config{BaseURL: srv.URL, TokenSource: StaticToken("x"), HTTPClient: srv.Client()})
	_, err := client.Check(context.Background(), CheckRequest{UserID: "u", Platform: "p", Action: "a"})
	if err == nil || !strings.Contains(err.Error(), "forbidden") {
		t.Fatalf("expected API error, got %v", err)
	}
}

func TestCheckBatchLimit(t *testing.T) {
	client, _ := New(Config{BaseURL: "http://example.test"})
	if _, err := client.CheckBatch(context.Background(), make([]CheckRequest, 101)); err == nil {
		t.Fatal("expected batch size validation")
	}
}

func TestMetaDoesNotRequireToken(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/meta", func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "" {
			t.Fatalf("meta must be anonymous, got %q", got)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"service": "iam", "api_version": "v1", "authz_engine": "openfga",
			"limits": map[string]int{"check_batch_max": 100},
		})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	client, err := New(Config{BaseURL: srv.URL, HTTPClient: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	meta, err := client.Meta(context.Background())
	if err != nil {
		t.Fatalf("meta: %v", err)
	}
	if meta.APIVersion != "v1" || meta.Limits["check_batch_max"] != 100 {
		t.Fatalf("unexpected meta: %+v", meta)
	}
}
