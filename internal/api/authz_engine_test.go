package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/metrics"
	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/openfga"
)

func fakeFGAServer(t *testing.T, allowed bool, fail bool) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{"code":"unavailable"}`))
			return
		}
		if !strings.HasSuffix(r.URL.Path, "/check") {
			t.Fatalf("unexpected OpenFGA path: %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"allowed": allowed})
	}))
}

func testDecision() model.Decision {
	return model.Decision{
		Allowed: true, UserID: uuid.MustParse("a1111111-1111-4111-8111-111111111111"),
		Platform: "teaching", Action: "user.manage", Reason: "sql allow",
		Sources: []model.PermissionSource{{Type: "GROUP", RoleCode: "admin", ScopeType: "GLOBAL"}},
	}
}

func TestShadowModeKeepsSQLDecision(t *testing.T) {
	srv := fakeFGAServer(t, false, false)
	defer srv.Close()
	s := &Server{authzEngine: "shadow", openfga: openfga.New(srv.URL, "s", "m", srv.Client())}
	got, err := s.applyAuthzEngine(context.Background(), testDecision())
	if err != nil {
		t.Fatal(err)
	}
	if !got.Allowed {
		t.Fatal("shadow mode must keep the SQL decision")
	}
	out := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(out, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if !strings.Contains(out.Body.String(), "iam_authz_shadow_mismatch_total") {
		t.Fatal("shadow mismatch metric missing")
	}
}

func TestOpenFGAModeRequiresProjection(t *testing.T) {
	for _, tc := range []struct {
		name    string
		allowed bool
		fail    bool
		want    bool
		wantErr bool
	}{
		{name: "projection allows", allowed: true, want: true},
		{name: "projection denies", allowed: false, want: false},
		{name: "projection error", fail: true, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := fakeFGAServer(t, tc.allowed, tc.fail)
			defer srv.Close()
			s := &Server{authzEngine: "openfga", openfga: openfga.New(srv.URL, "s", "m", srv.Client())}
			got, err := s.applyAuthzEngine(context.Background(), testDecision())
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Allowed != tc.want {
				t.Fatalf("allowed=%v want=%v", got.Allowed, tc.want)
			}
		})
	}
}
