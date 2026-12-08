package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/config"
)

func TestReportWebVital(t *testing.T) {
	auth, err := authn.New(context.Background(), config.Config{AuthMode: "dev"})
	if err != nil {
		t.Fatal(err)
	}
	h := (&Server{auth: auth, registration: devPolicy()}).routes()
	do := func(body any) *httptest.ResponseRecorder {
		buf, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/public/vitals", bytes.NewReader(buf))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	if rec := do(map[string]any{"name": "LCP", "value": 1.2, "route": "/#/admin/users?x=1"}); rec.Code != http.StatusNoContent {
		t.Fatalf("valid vital: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(map[string]any{"name": "NOPE", "value": 1.2}); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown metric should be rejected, got %d", rec.Code)
	}
	if rec := do(map[string]any{"name": "CLS", "value": -1}); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("negative value should be rejected, got %d", rec.Code)
	}
}

func TestReportCSP(t *testing.T) {
	auth, err := authn.New(context.Background(), config.Config{AuthMode: "dev"})
	if err != nil {
		t.Fatal(err)
	}
	h := (&Server{auth: auth, registration: devPolicy()}).routes()
	body := []byte(`{"csp-report":{"document-uri":"https://iam.test/#/admin","effective-directive":"connect-src","blocked-uri":"https://example.org/x"}}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/public/csp-report", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/csp-report")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("csp report: %d %s", rec.Code, rec.Body.String())
	}
}
