package api

import (
	"net/http"
	"strings"

	"github.com/JieteXue/iam-platform/internal/authn"
)

// appVisibleToToken hides applications of platforms a scoped token may not
// touch (its own platform clients only).
func (s *Server) appVisibleToToken(r *http.Request, clientID string) bool {
	identity := authn.IdentityFrom(r.Context())
	if len(identity.TokenPlatforms) == 0 {
		return true
	}
	code, ok := strings.CutSuffix(clientID, "-web")
	if !ok {
		return false
	}
	platform, err := s.store.GetPlatformByCode(r.Context(), code)
	if err != nil {
		return false
	}
	return tokenAllowsPlatform(identity, platform.ID)
}

// clientLabel turns an OIDC client id into something a person recognises:
// "<platform>-web" becomes the platform's display name.
func clientLabel(r *http.Request, s *Server, clientID string) string {
	switch clientID {
	case "iam-admin-web", "iam-service":
		return "IAM console"
	case "account", "account-console":
		return "Account console"
	case "security-admin-console":
		return "Keycloak admin console"
	}
	// Sessions can carry the client's internal id (a UUID); resolve it once.
	if isUUID(clientID) && s.keycloak != nil {
		if resolved, err := s.keycloak.ClientID(r.Context(), clientID); err == nil && resolved != "" {
			clientID = resolved
			switch clientID {
			case "account", "account-console":
				return "Account console"
			case "iam-admin-web", "iam-service":
				return "IAM console"
			}
		} else {
			return "Unknown application"
		}
	}
	if code, ok := strings.CutSuffix(clientID, "-web"); ok {
		if platform, err := s.store.GetPlatformByCode(r.Context(), code); err == nil {
			if strings.TrimSpace(platform.Name) != "" {
				return platform.Name
			}
			return platform.Code
		}
		return code
	}
	return clientID
}

func isUUID(v string) bool {
	if len(v) != 36 {
		return false
	}
	for i, r := range v {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if r != '-' {
				return false
			}
			continue
		}
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return false
		}
	}
	return true
}

func containsString(list []string, value string) bool {
	for _, v := range list {
		if v == value {
			return true
		}
	}
	return false
}
