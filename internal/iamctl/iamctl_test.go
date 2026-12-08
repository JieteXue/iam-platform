package iamctl

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestEmbeddedCatalog(t *testing.T) {
	cat, err := Load("")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(cat.Commands) < 50 {
		t.Fatalf("catalog too small: %d", len(cat.Commands))
	}
	audiences := map[string]bool{}
	for _, a := range cat.Audiences() {
		audiences[a] = true
	}
	for _, want := range []string{"global", "platform", "service"} {
		if !audiences[want] {
			t.Fatalf("missing audience %q in %v", want, cat.Audiences())
		}
	}
	if _, err := cat.Get("pa.group.member.add"); err != nil {
		t.Fatalf("expected platform command: %v", err)
	}
	if _, err := cat.Get("nope"); err == nil {
		t.Fatal("unknown command should fail")
	}
	if len(cat.Filter("platform")) == 0 {
		t.Fatal("platform filter returned nothing")
	}
}

func TestResolvePathAndSets(t *testing.T) {
	path, err := ResolvePath("/api/v1/platform-admin/{platformId}/groups/{groupId}/members", map[string]string{
		"platformId": "p1", "groupId": "g1",
	})
	if err != nil || path != "/api/v1/platform-admin/p1/groups/g1/members" {
		t.Fatalf("resolve: %q %v", path, err)
	}
	if _, err := ResolvePath("/a/{x}/{y}", map[string]string{"x": "1"}); err == nil || !strings.Contains(err.Error(), "y") {
		t.Fatalf("expected missing param error, got %v", err)
	}

	body, err := ApplySets(map[string]any{"scope": map[string]any{"type": "GLOBAL"}, "n": 1}, []string{
		"scope.type=RESOURCE", "scope.id=r-1", "flag=true", "count=3", "name=abc",
	})
	if err != nil {
		t.Fatalf("sets: %v", err)
	}
	scope := body["scope"].(map[string]any)
	if scope["type"] != "RESOURCE" || scope["id"] != "r-1" {
		t.Fatalf("nested set failed: %+v", scope)
	}
	if body["flag"] != true || body["count"] != float64(3) || body["name"] != "abc" {
		t.Fatalf("value parsing failed: %+v", body)
	}

	left := UnresolvedPlaceholders(map[string]any{"owner_user_ids": []any{"<user-id>"}, "ok": "done"})
	if len(left) != 1 || left[0] != "owner_user_ids[0]" {
		t.Fatalf("placeholder detection: %v", left)
	}
}

func TestIsDestructive(t *testing.T) {
	cases := map[string]bool{
		"DELETE":                                   true,
		"POST /api/v1/groups/{id}/disable":         true,
		"POST /api/v1/groups/{id}/enable":          false,
		"POST /api/v1/users/{id}/logout":           true,
		"POST /api/v1/webhooks/{id}/rotate-secret": true,
		"GET": false,
	}
	for k, want := range cases {
		var cmd Command
		if strings.Contains(k, " ") {
			parts := strings.SplitN(k, " ", 2)
			cmd = Command{Method: parts[0], Path: parts[1]}
		} else {
			cmd = Command{Method: k, Path: "/x"}
		}
		if got := IsDestructive(cmd); got != want {
			t.Fatalf("%s: want %v got %v", k, want, got)
		}
	}
}

func TestExecuteSuccessAndStatusError(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		if r.Header.Get("Authorization") != "Bearer t1" {
			t.Errorf("missing token: %q", r.Header.Get("Authorization"))
		}
		switch r.URL.Path {
		case "/api/v1/groups/g1/members":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["user_id"] != "u1" {
				t.Errorf("unexpected body: %+v", body)
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"user_id":"u1"}`))
		case "/api/v1/forbidden":
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":{"code":"forbidden","message":"nope"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, StaticToken("t1"))
	cmd := Command{
		ID: "group.member.add", Audience: "global", Method: "POST",
		Path: "/api/v1/groups/{id}/members",
		Body: map[string]any{"user_id": "<user-id>"}, Expect: []int{200},
	}
	res, err := client.Execute(context.Background(), cmd, map[string]string{"id": "g1"}, []string{"user_id=u1"}, "", false)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if res.Status != 200 || !strings.Contains(string(res.Body), "u1") {
		t.Fatalf("unexpected result: %+v", res)
	}

	// Placeholders must be rejected unless explicitly allowed.
	if _, err := client.Execute(context.Background(), cmd, map[string]string{"id": "g1"}, nil, "", false); err == nil {
		t.Fatal("expected placeholder error")
	}

	_, err = client.Execute(context.Background(), Command{Method: "GET", Path: "/api/v1/forbidden", Expect: []int{200}}, nil, nil, "", false)
	statusErr, ok := err.(*StatusError)
	if !ok || statusErr.Status != 403 || statusErr.Code != "forbidden" {
		t.Fatalf("expected status error, got %#v", err)
	}
}

func TestClientCredentialsCachesToken(t *testing.T) {
	var tokenCalls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			atomic.AddInt32(&tokenCalls, 1)
			_, _ = w.Write([]byte(`{"access_token":"abc","expires_in":300}`))
		case "/api/v1/meta":
			if r.Header.Get("Authorization") != "Bearer abc" {
				t.Errorf("token not applied")
			}
			_, _ = w.Write([]byte(`{"api_version":"v1"}`))
		}
	}))
	defer srv.Close()

	creds := &ClientCredentials{TokenURL: srv.URL + "/token", ClientID: "id", ClientSecret: "s"}
	client := NewClient(srv.URL, creds)
	cmd := Command{Method: "GET", Path: "/api/v1/meta", Expect: []int{200}}
	for i := 0; i < 2; i++ {
		if _, err := client.Execute(context.Background(), cmd, nil, nil, "", false); err != nil {
			t.Fatalf("execute: %v", err)
		}
	}
	if got := atomic.LoadInt32(&tokenCalls); got != 1 {
		t.Fatalf("expected token caching, got %d calls", got)
	}
}
