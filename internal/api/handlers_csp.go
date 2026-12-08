package api

import (
	"encoding/json"
	"log"
	"net/http"
	"net/url"

	"github.com/JieteXue/iam-platform/internal/metrics"
)

type cspReport struct {
	Report struct {
		DocumentURI        string `json:"document-uri"`
		ViolatedDirective  string `json:"violated-directive"`
		EffectiveDirective string `json:"effective-directive"`
		BlockedURI         string `json:"blocked-uri"`
	} `json:"csp-report"`
}

// reportCSP collects Content-Security-Policy Report-Only violations. It is
// public and best-effort: browsers expect a 204 and we never store raw reports.
func (s *Server) reportCSP(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var body cspReport
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	directive := body.Report.EffectiveDirective
	if directive == "" {
		directive = body.Report.ViolatedDirective
	}
	host := ""
	if u, err := url.Parse(body.Report.BlockedURI); err == nil {
		host = u.Host
	}
	metrics.ObserveCSPViolation(directive)
	log.Printf("csp report directive=%q blocked=%q host=%q document=%q", directive, body.Report.BlockedURI, host, body.Report.DocumentURI)
	w.WriteHeader(http.StatusNoContent)
}
