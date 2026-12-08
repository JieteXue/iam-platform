package reconcile

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/JieteXue/iam-platform/internal/openfga"
)

func TestVerifyReportsMissing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			TupleKey openfga.Tuple `json:"tuple_key"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		_ = json.NewEncoder(w).Encode(map[string]any{"allowed": body.TupleKey.Object != "role:missing"})
	}))
	defer srv.Close()

	client := openfga.New(srv.URL, "s", "m", srv.Client())
	expected := []openfga.Tuple{
		{User: "user:u", Relation: "assignee", Object: "role:present"},
		{User: "user:u", Relation: "assignee", Object: "role:missing"},
	}
	missing, err := Verify(context.Background(), client, expected)
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != 1 || missing[0].Object != "role:missing" {
		t.Fatalf("unexpected missing: %+v", missing)
	}
}

// TestVerifyIsIdempotentAndPropagatesErrors: running the check twice must yield
// the same answer (reconcile is a read-only probe), and a transport error must
// surface instead of being reported as "everything is fine".
func TestVerifyIsIdempotentAndPropagatesErrors(t *testing.T) {
	var status int32 = http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if status != http.StatusOK {
			w.WriteHeader(int(status))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"allowed": true})
	}))
	defer srv.Close()
	client := openfga.New(srv.URL, "s", "m", srv.Client())
	expected := []openfga.Tuple{
		{User: "user:u", Relation: "assignee", Object: "role:a"},
		{User: "group:g", Relation: "assignee", Object: "role:b"},
	}
	for i := 0; i < 2; i++ {
		missing, err := Verify(context.Background(), client, expected)
		if err != nil || len(missing) != 0 {
			t.Fatalf("run %d: missing=%v err=%v", i, missing, err)
		}
	}
	status = http.StatusServiceUnavailable
	if _, err := Verify(context.Background(), client, expected); err == nil {
		t.Fatal("a transport failure must be returned, not swallowed")
	}
}
