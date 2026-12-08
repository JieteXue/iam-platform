package api

import (
	"math"
	"net/http"
	"strings"

	"github.com/JieteXue/iam-platform/internal/metrics"
)

var vitalNames = map[string]bool{"LCP": true, "CLS": true, "INP": true, "TTFB": true, "FCP": true}

// reportWebVital accepts a browser Web Vitals sample. It is public, small and
// best-effort: invalid payloads are rejected, nothing is stored.
func (s *Server) reportWebVital(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name  string  `json:"name"`
		Value float64 `json:"value"`
		Route string  `json:"route"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	name := strings.ToUpper(strings.TrimSpace(in.Name))
	if !vitalNames[name] {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "unknown web vital")
		return
	}
	if math.IsNaN(in.Value) || math.IsInf(in.Value, 0) || in.Value < 0 || in.Value > 1000 {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "value out of range")
		return
	}
	metrics.ObserveWebVital(name, normalizeVitalRoute(in.Route), in.Value)
	w.WriteHeader(http.StatusNoContent)
}

// adminViews are the console views the portal can report. Anything else is
// folded into /admin/other: the route is a Prometheus label, so an
// unauthenticated client must not be able to invent new series.
var adminViews = map[string]bool{
	"overview": true, "users": true, "groups": true, "global-groups": true,
	"platforms": true, "templates": true, "audit": true, "requests": true,
	"applications": true, "tokens": true, "security": true, "sessions": true,
	"docs": true,
}

// normalizeVitalRoute maps "#/admin/platforms/<uuid>" to "/admin/platforms/:id"
// and folds unknown or malformed input into a small fixed set.
func normalizeVitalRoute(raw string) string {
	route := strings.TrimSpace(raw)
	if i := strings.IndexByte(route, '?'); i >= 0 {
		route = route[:i]
	}
	route = strings.ReplaceAll(route, "#", "")
	segs := strings.Split(strings.Trim(route, "/"), "/")
	if len(segs) == 0 || segs[0] == "" {
		return "/"
	}
	switch segs[0] {
	case "login", "account", "docs":
		return "/" + segs[0]
	case "admin":
		if len(segs) < 2 || !adminViews[segs[1]] {
			return "/admin/other"
		}
		view := segs[1]
		if view == "platforms" && len(segs) > 2 && segs[2] != "" {
			return "/admin/platforms/:id"
		}
		return "/admin/" + view
	}
	return "other"
}
