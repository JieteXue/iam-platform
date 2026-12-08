package api

import (
	"log"
	"net/http"
	"net/url"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/attributes"
	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/keycloak"
	"github.com/JieteXue/iam-platform/internal/model"
)

// A platform's sign-in settings live in Keycloak, on the <code>-web client.
// Any platform administrator may read them; only the platform's primary
// administrator (or a global administrator) may change them, because the login
// callback decides where an authorization code can be delivered.

func (s *Server) platformOIDCClientID(w http.ResponseWriter, r *http.Request) (model.User, string, bool) {
	var user model.User
	// Global administrators and machine tokens may read or change a client
	// without an IAM profile of their own.
	if !authn.IdentityFrom(r.Context()).GlobalAdmin {
		var ok bool
		user, ok = s.requireActiveCaller(w, r)
		if !ok {
			return model.User{}, "", false
		}
	}
	platformID, ok := pathUUID(w, r, "platformId")
	if !ok {
		return model.User{}, "", false
	}
	if !tokenAllowsPlatform(authn.IdentityFrom(r.Context()), platformID) {
		writeError(w, http.StatusForbidden, "forbidden", "this token is limited to other platforms")
		return model.User{}, "", false
	}
	platform, err := s.store.GetPlatform(r.Context(), platformID)
	if err != nil {
		s.fail(w, r, err)
		return model.User{}, "", false
	}
	return user, platform.Code + "-web", true
}

// requireOIDCWrite gates changes to the login client: the platform's primary
// administrator, or a global administrator.
func (s *Server) requireOIDCWrite(w http.ResponseWriter, r *http.Request, platformID uuid.UUID) bool {
	identity := authn.IdentityFrom(r.Context())
	if !tokenAllowsPlatform(identity, platformID) {
		writeError(w, http.StatusForbidden, "forbidden", "this token is limited to other platforms")
		return false
	}
	if identity.GlobalAdmin {
		return true
	}
	user, ok := s.requireActiveCaller(w, r)
	if !ok {
		return false
	}
	primary, err := s.store.IsPlatformPrimaryOwner(r.Context(), user.ID, platformID)
	if err != nil {
		s.fail(w, r, err)
		return false
	}
	if !primary {
		writeError(w, http.StatusForbidden, "forbidden",
			"only the platform's primary administrator can change sign-in settings")
		return false
	}
	return true
}

func (s *Server) getPlatformOIDC(w http.ResponseWriter, r *http.Request) {
	_, clientID, ok := s.platformOIDCClientID(w, r)
	if !ok {
		return
	}
	platform, err := s.store.GetPlatform(r.Context(), platformIDFromPath(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if s.keycloak == nil {
		writeError(w, http.StatusServiceUnavailable, "keycloak_unavailable", "the Keycloak admin API is not configured")
		return
	}
	wc, found, err := s.keycloak.GetWebClient(r.Context(), clientID)
	if err != nil {
		s.keycloakFailure(w, r, err)
		return
	}
	out := map[string]any{
		"client_id":        clientID,
		"exists":           found,
		"issuer":           s.oidcIssuer,
		"redirect_uris":    []string{},
		"post_logout_uris": []string{},
		"web_origins":      []string{},
		"client_secret":    "",
	}
	if found {
		out["redirect_uris"] = wc.RedirectURIs
		out["post_logout_uris"] = wc.PostLogoutURIs
		out["web_origins"] = wc.WebOrigins
		out["client_secret"] = wc.Secret
	}
	// Attributes: null means legacy (full profile, client scopes untouched).
	var attrs any
	if platform.RequestedAttributes != nil {
		attrs = platform.RequestedAttributes
	}
	out["attributes"] = attrs
	out["claims"] = attributes.Claims(platform.RequestedAttributes)
	out["pending_attributes"] = s.pendingAttributes(r, platform.ID)
	out["scope"] = attributeScope(platform.RequestedAttributes)
	out["catalog"] = attributeCatalog()
	out["tiers"] = map[string]string{
		"L1": "self-service", "L2": "IAM approval", "L3": "IAM approval + reason",
	}
	writeJSON(w, http.StatusOK, out)
}

// setPlatformOIDC replaces the callback/logout allowlists (and creates the
// client if the platform never had one).
func (s *Server) setPlatformOIDC(w http.ResponseWriter, r *http.Request) {
	_, clientID, ok := s.platformOIDCClientID(w, r)
	if !ok {
		return
	}
	if !s.requireOIDCWrite(w, r, platformIDFromPath(r)) {
		return
	}
	if s.keycloak == nil {
		writeError(w, http.StatusServiceUnavailable, "keycloak_unavailable", "the Keycloak admin API is not configured")
		return
	}
	var in struct {
		RedirectURIs   []string  `json:"redirect_uris"`
		PostLogoutURIs []string  `json:"post_logout_uris"`
		Attributes     *[]string `json:"attributes"`
		Reason         string    `json:"reason"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	redirects := cleanURLList(in.RedirectURIs)
	logouts := cleanURLList(in.PostLogoutURIs)
	if len(redirects) == 0 {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed",
			"at least one login callback (redirect_uri) is required")
		return
	}
	origins := make([]string, 0, len(redirects)+len(logouts))
	for _, raw := range append(append([]string{}, redirects...), logouts...) {
		if parsed, err := url.Parse(raw); err == nil && parsed.Scheme != "" && parsed.Host != "" {
			origins = append(origins, parsed.Scheme+"://"+parsed.Host)
		}
	}
	secret, _, err := s.keycloak.EnsureWebClient(r.Context(), keycloak.WebClientSpec{
		ClientID:       clientID,
		RedirectURIs:   redirects,
		WebOrigins:     dedupeStrings(origins),
		PostLogoutURIs: logouts,
	})
	if err != nil {
		s.keycloakFailure(w, r, err)
		return
	}

	out := map[string]any{
		"client_id":        clientID,
		"redirect_uris":    redirects,
		"post_logout_uris": logouts,
		"client_secret":    secret,
		"issuer":           s.oidcIssuer,
		"applied":          true,
		"pending":          false,
	}
	if in.Attributes == nil {
		writeJSON(w, http.StatusOK, out)
		return
	}
	proposed := attributes.Expand(*in.Attributes)
	if err := attributes.Validate(proposed); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", err.Error())
		return
	}
	platform, err := s.store.GetPlatform(r.Context(), platformIDFromPath(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	// Narrowing (or an L1-only addition) is self-service; widening into an
	// L2/L3 field, or a legacy platform's first declared list, needs approval.
	pendingAttrs, pendingID, pendingErr := s.store.PendingAttributesRequest(r.Context(), platform.ID)
	hasPending := pendingErr == nil
	if hasPending && !attributeChangeNeedsApproval(pendingAttrs, proposed) {
		// The owner narrowed the list so it no longer needs review: withdraw the
		// pending request and apply it now.
		if _, err := s.store.RejectPlatformRequest(r.Context(), pendingID, s.reviewerID(r), "superseded", authn.Actor(r.Context())); err != nil {
			s.fail(w, r, err)
			return
		}
		hasPending = false
	}
	if hasPending {
		req, err := s.store.UpdatePlatformAttributesRequest(r.Context(), pendingID, proposed, in.Reason, authn.Actor(r.Context()))
		if err != nil {
			s.fail(w, r, err)
			return
		}
		out["applied"] = false
		out["pending"] = true
		out["request_id"] = req.ID
		out["request"] = req
		writeJSON(w, http.StatusAccepted, out)
		return
	}
	if attributeChangeNeedsApproval(platform.RequestedAttributes, proposed) {
		// A machine token has no IAM profile; attribute it to the platform's
		// primary owner so the request still has a real requester.
		applicant := s.callerUserID(r)
		if applicant == uuid.Nil && platform.PrimaryOwnerID != nil {
			applicant = *platform.PrimaryOwnerID
		}
		if applicant == uuid.Nil {
			writeError(w, http.StatusUnprocessableEntity, "validation_failed",
				"only a signed-in person can request a field change")
			return
		}
		req, err := s.store.CreatePlatformAttributesRequest(r.Context(), platform.ID, proposed,
			applicant, in.Reason, authn.Actor(r.Context()))
		if err != nil {
			s.fail(w, r, err)
			return
		}
		out["applied"] = false
		out["pending"] = true
		out["request_id"] = req.ID
		out["request"] = req
		writeJSON(w, http.StatusAccepted, out)
		return
	}
	updated, err := s.store.SetPlatformAttributes(r.Context(), platform.ID, &proposed, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.syncAttributeMappers(r, clientID, updated.RequestedAttributes); err != nil {
		s.keycloakFailure(w, r, err)
		return
	}
	out["attributes"] = updated.RequestedAttributes
	out["claims"] = attributes.Claims(updated.RequestedAttributes)
	out["scope"] = attributeScope(updated.RequestedAttributes)
	writeJSON(w, http.StatusOK, out)
}

// rotatePlatformOIDCSecret issues a new client secret; the old one stops working.
func (s *Server) rotatePlatformOIDCSecret(w http.ResponseWriter, r *http.Request) {
	_, clientID, ok := s.platformOIDCClientID(w, r)
	if !ok {
		return
	}
	if !s.requireOIDCWrite(w, r, platformIDFromPath(r)) {
		return
	}
	if s.keycloak == nil {
		writeError(w, http.StatusServiceUnavailable, "keycloak_unavailable", "the Keycloak admin API is not configured")
		return
	}
	secret, err := s.keycloak.RotateClientSecret(r.Context(), clientID)
	if err != nil {
		s.keycloakFailure(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"client_id": clientID, "client_secret": secret})
}

// keycloakFailure logs the upstream detail and returns a generic message: the
// raw error can carry the admin URL, realm name and response body.
func (s *Server) keycloakFailure(w http.ResponseWriter, r *http.Request, err error) {
	log.Printf("keycloak admin error %s %s: %v", r.Method, r.URL.Path, err)
	writeError(w, http.StatusBadGateway, "keycloak_unavailable", "the Keycloak admin API request failed")
}
