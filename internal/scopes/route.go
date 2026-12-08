package scopes

import "strings"

// ForRoute maps an (HTTP method, route pattern) to the scope it needs. It is the
// single source of truth shared by the API middleware and the CLI catalog, so
// an agent can see a command's required scope before calling it.
//
// ok=false means the route is not token-guarded (public OAuth callbacks).
func ForRoute(method, pattern string) (need string, ok bool) {
	read := method == "GET" || method == "HEAD"
	p := pattern
	switch {
	case strings.HasPrefix(p, "/api/v1/integrations/"):
		return "", false // per-platform grants are enforced by the handler
	case strings.HasPrefix(p, "/api/v1/github/repos"): // global star allow-list
		return adminScope(read), true
	case strings.HasPrefix(p, "/api/v1/github/"):
		if strings.HasSuffix(p, "/callback") {
			return "", false
		}
		return githubScope(read), true
	case strings.HasPrefix(p, "/api/v1/me/linked-identities"):
		return githubScope(read), true
	case p == "/api/v1/me/api-tokens" || strings.HasPrefix(p, "/api/v1/me/api-tokens/"):
		return tokensScope(read), true
	case p == "/api/v1/me/logout-all":
		return SessionsWrite, true
	case p == "/api/v1/me/sessions" || strings.HasPrefix(p, "/api/v1/me/sessions/"):
		return sessionsScope(read), true
	case p == "/api/v1/me/applications" || strings.HasPrefix(p, "/api/v1/me/applications/"):
		return sessionsScope(read), true
	case p == "/api/v1/me/activity":
		return SessionsRead, true
	// The filter-template catalog is readable by anyone; managing templates is
	// global-admin state, so only the exact GET maps to the self surface.
	case p == "/api/v1/group-filter-templates" && read:
		return ProfileRead, true
	case strings.HasPrefix(p, "/api/v1/me/"), p == "/api/v1/attributes":
		return profileScope(read), true
	case strings.HasPrefix(p, "/api/v1/platform-admin/"):
		return platformScope(read), true
	default:
		return adminScope(read), true
	}
}

func adminScope(read bool) string {
	if read {
		return AdminRead
	}
	return AdminWrite
}
func platformScope(read bool) string {
	if read {
		return PlatformRead
	}
	return PlatformWrite
}
func profileScope(read bool) string {
	if read {
		return ProfileRead
	}
	return ProfileWrite
}
func sessionsScope(read bool) string {
	if read {
		return SessionsRead
	}
	return SessionsWrite
}
func tokensScope(read bool) string {
	if read {
		return TokensRead
	}
	return TokensWrite
}
func githubScope(read bool) string {
	if read {
		return GitHubRead
	}
	return GitHubWrite
}
