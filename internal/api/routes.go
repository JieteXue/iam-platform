package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/JieteXue/iam-platform/internal/metrics"
)

// routes wires the HTTP surface. Each audience lives in its own file:
//
//	routes_admin.go           /api/v1/**                     global administrator (iam-admin)
//	routes_self.go            /api/v1/me/**, /public/**      any authenticated user + anonymous previews
//	routes_platform_admin.go  /api/v1/platform-admin/**      platform super administrator
//	routes_service.go         /api/v1/authorization/**, ...  service clients (iam-service)
func (s *Server) routes() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(otelhttp.NewMiddleware("iam.http"))
	r.Use(metrics.Middleware)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(30 * time.Second))
	r.Use(cors(s.origins))
	// PostgreSQL cannot store or compare NUL bytes; a query string like ?q=%00
	// used to reach ILIKE and bubble up as a 500. Drop them at the edge of the
	// request instead of guarding every LIKE in the store.
	r.Use(stripNulQuery)

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Get("/readyz", func(w http.ResponseWriter, req *http.Request) {
		if err := s.store.Ping(req.Context()); err != nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "database is not ready")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})
	r.Get("/metrics", metrics.Handler().ServeHTTP)

	r.Route("/api/v1", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			r.Use(s.auth.RequireAdmin)
			r.Use(s.requireTokenScope)
			r.Use(s.requireLiveSession)
			r.Use(s.recordSessionDevice)
			s.adminRoutes(r)
		})
		r.Group(func(r chi.Router) {
			r.Use(s.auth.RequireAuthenticated)
			r.Use(s.requireTokenScope)
			r.Use(s.requireLiveSession)
			r.Use(s.recordSessionDevice)
			s.selfRoutes(r)
		})
		s.publicRoutes(r)
		r.Group(func(r chi.Router) {
			r.Use(s.auth.RequireService)
			s.serviceRoutes(r)
		})
	})

	return r
}

// stripNulQuery removes NUL bytes from every query value and re-encodes the
// raw query, so no handler can forward them to the database.
func stripNulQuery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		values := r.URL.Query()
		changed := false
		for key, list := range values {
			for i, v := range list {
				if strings.ContainsRune(v, 0) {
					list[i] = strings.ReplaceAll(v, "\x00", "")
					changed = true
				}
			}
			values[key] = list
		}
		if changed {
			r.URL.RawQuery = values.Encode()
		}
		next.ServeHTTP(w, r)
	})
}
