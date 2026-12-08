package api

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/attributes"
	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/keycloak"
	"github.com/JieteXue/iam-platform/internal/model"
)

var platformCodePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,38}[a-z0-9]$`)

// createMyPlatformRequest is the applicant's side: anyone signed in with an
// active account may ask for a new platform and becomes its owner on approval.
func (s *Server) createMyPlatformRequest(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireActiveCaller(w, r)
	if !ok {
		return
	}
	var in model.CreatePlatformRequestInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.Kind) == "platform_admin" || strings.TrimSpace(in.PlatformCode) != "" {
		s.createPlatformAdminRequest(w, r, user, in)
		return
	}
	in.Code = strings.ToLower(strings.TrimSpace(in.Code))
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "name is required")
		return
	}
	if !platformCodePattern.MatchString(in.Code) {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed",
			"code must be 2-40 lowercase letters, digits or dashes, starting and ending with a letter or digit")
		return
	}
	in.RedirectURIs = cleanURLList(in.RedirectURIs)
	in.PostLogoutURIs = cleanURLList(in.PostLogoutURIs)
	// The shared basics are always granted; an applicant only chooses extras
	// (today just GitHub info), so union the two instead of replacing.
	in.RequestedAttributes = attributes.Expand(append(attributes.DefaultBundle(), in.RequestedAttributes...))
	if err := attributes.Validate(in.RequestedAttributes); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", err.Error())
		return
	}
	if len(in.RedirectURIs) == 0 {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed",
			"at least one login callback (redirect_uri) is required, e.g. https://example.org/oidc/callback")
		return
	}
	out, err := s.store.CreatePlatformRequest(r.Context(), in, user.ID, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Server) listMyPlatformRequests(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireActiveCaller(w, r)
	if !ok {
		return
	}
	items, err := s.store.ListPlatformRequests(r.Context(), r.URL.Query().Get("status"), "", &user.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

// listPlatformRequests is the reviewer's queue (global administrators only).
func (s *Server) listPlatformRequests(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	if status == "" {
		status = "pending"
	}
	// The queue holds new platforms and attribute changes. "Let me administer
	// an existing one" goes to that platform's primary owner instead.
	var items []model.PlatformRequest
	var err error
	if kind := r.URL.Query().Get("kind"); kind != "" {
		items, err = s.store.ListPlatformRequests(r.Context(), status, kind, nil)
	} else {
		var first, second []model.PlatformRequest
		first, err = s.store.ListPlatformRequests(r.Context(), status, "platform", nil)
		if err == nil {
			second, err = s.store.ListPlatformRequests(r.Context(), status, "platform_attributes", nil)
		}
		items = append(first, second...)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

// approvePlatformRequest does everything the applicant asked for in one step:
// the platform, its super_admin role, the applicant as owner, and the OIDC
// client whose secret the platform team needs. A second approval is refused.
func (s *Server) approvePlatformRequest(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	req, err := s.store.GetPlatformRequest(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if req.Status != "pending" {
		writeError(w, http.StatusConflict, "conflict", "request has already been decided")
		return
	}
	if req.Kind == "platform_attributes" {
		s.approvePlatformAttributes(w, r, req)
		return
	}
	// The reviewer may edit the field list while approving a new platform.
	var in struct {
		RequestedAttributes []string `json:"requested_attributes"`
	}
	if r.ContentLength != 0 && !decodeJSON(w, r, &in) {
		return
	}
	requested := req.RequestedAttributes
	if len(in.RequestedAttributes) > 0 {
		requested = in.RequestedAttributes
	}
	// Basics are always included, even for a request created before this rule,
	// so login (username/email) keeps working on the new client.
	requested = attributes.Expand(append(attributes.DefaultBundle(), requested...))
	if err := attributes.Validate(requested); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", err.Error())
		return
	}
	actor := authn.Actor(r.Context())

	// The OIDC client first: it is idempotent, so a retry after a failed
	// platform insert simply refreshes the same client.
	clientID := req.Code + "-web"
	secret := ""
	if s.keycloak != nil {
		var origins []string
		for _, u := range append(append([]string{}, req.RedirectURIs...), req.PostLogoutURIs...) {
			if parsed, err := url.Parse(u); err == nil && parsed.Scheme != "" && parsed.Host != "" {
				origins = append(origins, parsed.Scheme+"://"+parsed.Host)
			}
		}
		secret, _, err = s.keycloak.EnsureWebClient(r.Context(), keycloak.WebClientSpec{
			ClientID:       clientID,
			RedirectURIs:   req.RedirectURIs,
			WebOrigins:     dedupeStrings(origins),
			PostLogoutURIs: req.PostLogoutURIs,
		})
		if err != nil {
			writeError(w, http.StatusBadGateway, "keycloak_unavailable",
				"could not create the OIDC client: "+err.Error())
			return
		}
	}

	platform, err := s.store.CreatePlatform(r.Context(), model.CreatePlatformInput{
		Code:                req.Code,
		Name:                req.Name,
		OwnerUserIDs:        []uuid.UUID{req.ApplicantUserID},
		RequestedAttributes: &requested,
	}, actor)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.syncAttributeMappers(r, clientID, requested); err != nil {
		writeError(w, http.StatusBadGateway, "keycloak_unavailable",
			"platform created but its token mappers could not be written: "+err.Error())
		return
	}
	out, err := s.store.ApprovePlatformRequest(r.Context(), id, s.reviewerID(r), platform.ID, clientID, secret, actor)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"request":            out,
		"platform":           platform,
		"oidc_client_id":     clientID,
		"oidc_client_secret": secret,
		"issuer":             s.oidcIssuer,
	})
}

// approvePlatformAttributes applies a (possibly edited) attribute change. The
// reviewer must give a reason when the list touches a sensitive field.
func (s *Server) approvePlatformAttributes(w http.ResponseWriter, r *http.Request, req model.PlatformRequest) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	var in struct {
		RequestedAttributes []string `json:"requested_attributes"`
		Note                string   `json:"note"`
	}
	if r.ContentLength != 0 && !decodeJSON(w, r, &in) {
		return
	}
	final := req.RequestedAttributes
	if len(in.RequestedAttributes) > 0 {
		final = attributes.Expand(in.RequestedAttributes)
	}
	if err := attributes.Validate(final); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", err.Error())
		return
	}
	if len(attributes.Sensitive(final)) > 0 && strings.TrimSpace(in.Note) == "" {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed",
			"a reason is required when granting Chinese name or student/staff id")
		return
	}
	out, err := s.store.ApprovePlatformAttributesRequest(r.Context(), id, s.reviewerID(r), final, in.Note,
		authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if req.TargetPlatformID != nil {
		code := req.Code
		if err := s.syncAttributeMappers(r, code+"-web", final); err != nil {
			writeError(w, http.StatusBadGateway, "keycloak_unavailable",
				"attributes saved but Keycloak mappers could not be updated: "+err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) rejectPlatformRequest(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	var in struct {
		Note string `json:"note"`
	}
	if r.ContentLength != 0 && !decodeJSON(w, r, &in) {
		return
	}
	out, err := s.store.RejectPlatformRequest(r.Context(), id, s.reviewerID(r), in.Note, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// reviewerID identifies the person deciding a request. Admin routes are already
// gated by the iam-admin realm role; the IAM row is best effort so a decision is
// still recorded when the reviewer has no profile yet (e.g. break-glass admins).
func (s *Server) reviewerID(r *http.Request) *uuid.UUID {
	if res, err := s.provisionCaller(r); err == nil && res.User.ID != uuid.Nil {
		id := res.User.ID
		return &id
	}
	if ident := authn.IdentityFrom(r.Context()); strings.TrimSpace(ident.Username) != "" {
		if u, err := s.store.FindUserByUsername(r.Context(), ident.Username); err == nil {
			return &u.ID
		}
	}
	return nil
}

func dedupeStrings(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, v := range in {
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

func cleanURLList(in []string) []string {
	out := make([]string, 0, len(in))
	for _, raw := range in {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		parsed, err := url.Parse(raw)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" {
			continue
		}
		out = append(out, raw)
	}
	return out
}
