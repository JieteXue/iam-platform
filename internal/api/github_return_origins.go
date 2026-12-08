package api

import (
	"context"
	"log"
	"net/url"
	"strings"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/authn"
)

// GitHub Connect redirects the browser back to the embedding platform after
// the OAuth round-trip. Those origins used to be configurable only with the
// server-side GITHUB_RETURN_ORIGINS env, so every new platform or domain
// needed an IAM restart. The caller's platform already registers its origins
// for OIDC sign-in (web_origins, plus the login/logout callbacks); reusing
// them keeps one trust boundary and makes Connect self-service.

// callerPlatforms returns the platforms the caller represents. A browser
// session names its platform in the OIDC client (azp = "<code>-web"); a
// personal access token names it in its platform scope; a machine token gets
// its scope from the OIDC client mapping. All end up as one platform ID here.
func (s *Server) callerPlatforms(ctx context.Context) []uuid.UUID {
	identity := authn.IdentityFrom(ctx)
	seen := map[uuid.UUID]struct{}{}
	out := make([]uuid.UUID, 0, len(identity.TokenPlatforms)+1)
	add := func(id uuid.UUID) {
		if id == uuid.Nil {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	for _, raw := range identity.TokenPlatforms {
		if id, err := uuid.Parse(strings.TrimSpace(raw)); err == nil {
			add(id)
		}
	}
	// A platform-scoped token is authoritative; only fall back to the OIDC
	// client when the token does not name a platform.
	if len(out) == 0 && s.store != nil {
		if code, ok := platformCodeFromClient(identity.Azp, s.publicLoginClientID); ok {
			if p, err := s.store.GetPlatformByCode(ctx, code); err == nil {
				add(p.ID)
			}
		}
	}
	return out
}

// platformCodeFromClient maps "<code>-web" to the platform code. The IAM
// portal's own login client is not a platform.
func platformCodeFromClient(azp, publicClientID string) (string, bool) {
	azp = strings.TrimSpace(azp)
	if azp == "" || (publicClientID != "" && azp == publicClientID) {
		return "", false
	}
	if !strings.HasSuffix(azp, "-web") {
		return "", false
	}
	code := strings.TrimSuffix(azp, "-web")
	return code, code != ""
}

// platformOIDCOrigins reads the origins already registered on the platform's
// login client. web_origins is the canonical list, but redirect and
// post-logout URIs are equally platform-registered, so they are included to
// cover clients configured before web_origins was maintained.
func (s *Server) platformOIDCOrigins(ctx context.Context, platformID uuid.UUID) []string {
	if s.keycloak == nil || s.store == nil {
		return nil
	}
	platform, err := s.store.GetPlatform(ctx, platformID)
	if err != nil {
		return nil
	}
	wc, found, err := s.keycloak.GetWebClient(ctx, platform.Code+"-web")
	if err != nil {
		// Connect must not fail because the admin API blipped; the IAM origin
		// and GITHUB_RETURN_ORIGINS still apply.
		log.Printf("github: read oidc origins for %s: %v", platform.Code, err)
		return nil
	}
	if !found {
		return nil
	}
	raw := make([]string, 0, len(wc.WebOrigins)+len(wc.RedirectURIs)+len(wc.PostLogoutURIs))
	raw = append(raw, wc.WebOrigins...)
	raw = append(raw, wc.RedirectURIs...)
	raw = append(raw, wc.PostLogoutURIs...)
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		if o := originOf(v); o != "" {
			out = append(out, o)
		}
	}
	return out
}

// returnOriginSchemeOK requires HTTPS outside local development. This keeps a
// registered http:// origin from leaking an OAuth return over plaintext.
func returnOriginSchemeOK(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	if strings.EqualFold(u.Scheme, "https") {
		return true
	}
	switch strings.ToLower(u.Hostname()) {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return false
}
