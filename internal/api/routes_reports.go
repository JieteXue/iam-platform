package api

import "github.com/go-chi/chi/v5"

// reportRoutes mounts the global compliance reports inside the admin audience
// (mounted by api.go). The caller must already be behind RequireAdmin.
func (s *Server) reportRoutes(r chi.Router) {
	r.Get("/reports/access-review", s.accessReview)
}

// platformReportRoutes mounts the platform-scoped compliance reports. It is
// called from platformAdminRoutes, i.e. inside /platform-admin/{platformId}
// behind requirePlatformAdmin, so the caller is a platform super administrator
// (or a global administrator).
func (s *Server) platformReportRoutes(r chi.Router) {
	r.Get("/reports/access-review", s.platformAccessReview)
}
