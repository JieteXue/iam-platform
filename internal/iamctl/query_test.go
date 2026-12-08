package iamctl

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// --query must reach the server URL-encoded, so filtered/paginated reads work
// from the CLI exactly as they do in the console.
func TestExecuteQueryAppendsQueryString(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		_, _ = w.Write([]byte(`{"items":[]}`))
	}))
	defer srv.Close()

	c := NewClient(srv.URL, StaticToken("iam_pat_test"))
	cmd := Command{Method: http.MethodGet, Path: "/api/v1/users", Expect: []int{200}}
	if _, err := c.ExecuteQuery(context.Background(), cmd, nil, nil, "", false, map[string]string{"q": "ada lovelace", "limit": "20"}); err != nil {
		t.Fatalf("execute: %v", err)
	}
	// url.Values.Encode sorts keys and encodes spaces as '+'.
	if gotQuery != "limit=20&q=ada+lovelace" {
		t.Fatalf("unexpected query %q", gotQuery)
	}
}

func TestExecuteWithoutQueryUnchanged(t *testing.T) {
	var hadRaw string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hadRaw = r.URL.RawQuery
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	c := NewClient(srv.URL, StaticToken("iam_pat_test"))
	if _, err := c.Execute(context.Background(), Command{Method: http.MethodGet, Path: "/api/v1/meta", Expect: []int{200}}, nil, nil, "", false); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if hadRaw != "" {
		t.Fatalf("no query expected, got %q", hadRaw)
	}
}
