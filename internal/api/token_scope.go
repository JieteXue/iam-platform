package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/scopes"
)

// requireTokenScope enforces a personal access token's fine-grained scopes.
// Browser sessions and machine clients carry no TokenID and pass straight
// through; a legacy token (scope "*") also passes. The required scope is
// derived from the matched route pattern by scopes.ForRoute.
func (s *Server) requireTokenScope(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := authn.IdentityFrom(r.Context())
		if id.TokenID == "" || scopes.IsFull(id.Scopes) {
			next.ServeHTTP(w, r)
			return
		}
		need, ok := scopes.ForRoute(r.Method, chi.RouteContext(r.Context()).RoutePattern())
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		if !scopes.Has(id.Scopes, need) {
			writeError(w, http.StatusForbidden, "insufficient_scope",
				"this token is missing the "+need+" scope")
			return
		}
		next.ServeHTTP(w, r)
	})
}
