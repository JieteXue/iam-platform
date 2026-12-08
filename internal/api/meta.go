package api

import (
	"net/http"
	"runtime/debug"
	"time"
)

// APIVersion is the path version of the HTTP surface.
const APIVersion = "v1"

// meta lets business platforms verify connectivity, limits and capabilities
// without any credentials.
func (s *Server) meta(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"service":           "iam",
		"api_version":       APIVersion,
		"server_version":    buildVersion(),
		"authz_engine":      s.authzEngine,
		"registration_mode": s.registration.Mode,
		"capabilities": []string{
			"authorization.check",
			"authorization.check-batch",
			"users.effective-roles",
			"users.effective-permissions",
			"users.authorization-sources",
			"self-service",
			"platform-admin",
			"invitations",
			"join-codes",
		},
		"limits": map[string]int{
			"check_batch_max":              100,
			"import_rows_max":              2000,
			"roster_rows_max":              10000,
			"page_size_max":                200,
			"invitation_default_ttl_hours": 168,
		},
		"time": time.Now().UTC(),
	})
}

func buildVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "dev"
}
