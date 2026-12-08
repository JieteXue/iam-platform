package api

import "github.com/go-chi/chi/v5"

// serviceRoutes is for trusted business clients (realm role iam-service) and is
// additionally limited by the OIDC_CLIENT_PLATFORMS allowlist.
func (s *Server) serviceRoutes(r chi.Router) {
	r.Post("/identity/resolve", s.resolveIdentity)
	r.Post("/authorization/check", s.check)
	r.Post("/authorization/check-batch", s.checkBatch)
	r.Get("/users/{id}/effective-roles", s.effectiveRoles)
	r.Get("/users/{id}/effective-permissions", s.effectivePermissions)
	r.Get("/users/{id}/authorization-sources", s.authorizationSources)
}
