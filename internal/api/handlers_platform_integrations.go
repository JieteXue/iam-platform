package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/webhook"
)

// --- platform administrator: register the agent API ------------------------

func (s *Server) getPlatformIntegration(w http.ResponseWriter, r *http.Request) {
	platformID, ok := pathUUID(w, r, "platformId")
	if !ok {
		return
	}
	integ, err := s.store.GetPlatformIntegration(r.Context(), platformID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, integ)
}

func (s *Server) putPlatformIntegration(w http.ResponseWriter, r *http.Request) {
	platformID, ok := pathUUID(w, r, "platformId")
	if !ok {
		return
	}
	platform, err := s.store.GetPlatform(r.Context(), platformID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var in struct {
		BaseURL      string                        `json:"base_url"`
		Audience     string                        `json:"audience"`
		Status       string                        `json:"status"`
		Capabilities model.IntegrationCapabilities `json:"capabilities"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	base, err := normalizeBaseURL(in.BaseURL)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", err.Error())
		return
	}
	caps, err := normalizeCapabilities(in.Capabilities)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", err.Error())
		return
	}
	audience := strings.TrimSpace(in.Audience)
	if audience == "" {
		audience = platform.Code + "-web"
	}
	status := strings.TrimSpace(in.Status)
	if status == "" {
		status = "active"
	}
	if status != "active" && status != "disabled" {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "status must be active or disabled")
		return
	}
	out, err := s.store.UpsertPlatformIntegration(r.Context(), model.PlatformIntegration{
		PlatformID: platformID, BaseURL: base, Audience: audience, Capabilities: caps, Status: status,
	}, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) testPlatformIntegration(w http.ResponseWriter, r *http.Request) {
	platformID, ok := pathUUID(w, r, "platformId")
	if !ok {
		return
	}
	integ, err := s.store.GetPlatformIntegration(r.Context(), platformID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if s.keycloak == nil {
		writeError(w, http.StatusBadGateway, "integration_exchange_failed", "Keycloak is not configured")
		return
	}
	identity := authn.IdentityFrom(r.Context())
	subject := identity.Subject
	if subject == "" {
		user, ok := s.requireActiveCaller(w, r)
		if !ok {
			return
		}
		if issuer, sub, err := s.store.PrimaryIdentity(r.Context(), user.ID); err == nil {
			_, subject = issuer, sub
		}
	}
	token, _, err := s.keycloak.ExchangeUserToken(r.Context(), subject, integ.Audience)
	if err != nil {
		writeError(w, http.StatusBadGateway, "integration_exchange_failed", err.Error())
		return
	}
	target := integ.BaseURL + "/iam/v1/profile"
	req, _ := http.NewRequestWithContext(r.Context(), http.MethodGet, target, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-IAM-Platform", integ.PlatformCode)
	resp, err := webhook.GuardedClient(15 * time.Second).Do(req)
	if err != nil {
		writeError(w, http.StatusBadGateway, "integration_unreachable", err.Error())
		return
	}
	defer resp.Body.Close()
	writeJSON(w, http.StatusOK, map[string]any{"ok": resp.StatusCode == http.StatusOK, "status": resp.StatusCode})
}

// --- self: list integrations + proxy invoke --------------------------------

func (s *Server) listMyIntegrations(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListActiveIntegrations(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]map[string]any, 0, len(items))
	for _, it := range items {
		out = append(out, map[string]any{
			"platform_id":   it.PlatformID,
			"platform_code": it.PlatformCode,
			"platform_name": it.PlatformName,
			"actions":       it.Capabilities.ActionIDs(),
		})
	}
	writeItems(w, out, len(out))
}

func (s *Server) invokePlatformIntegration(w http.ResponseWriter, r *http.Request) {
	identity := authn.IdentityFrom(r.Context())
	// The agent API is a personal-token feature: browser sessions cannot carry
	// the per-platform grants a call is authorized against.
	if identity.TokenID == "" {
		writeError(w, http.StatusForbidden, "pat_required", "use a personal access token to call platform APIs")
		return
	}
	tokenID, err := uuid.Parse(identity.TokenID)
	if err != nil {
		writeError(w, http.StatusForbidden, "pat_required", "invalid token identity")
		return
	}
	code := strings.TrimSpace(chi.URLParam(r, "platformCode"))
	integ, err := s.store.GetPlatformIntegrationByCode(r.Context(), code)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if integ.Status != "active" {
		writeError(w, http.StatusNotFound, "integration_not_found", "this platform's API integration is disabled")
		return
	}
	var in struct {
		Action string            `json:"action"`
		ID     string            `json:"id"`
		Query  map[string]string `json:"query"`
		Data   json.RawMessage   `json:"data"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	action := strings.TrimSpace(in.Action)
	if !integ.Capabilities.Supports(action) {
		writeError(w, http.StatusUnprocessableEntity, "unsupported_action", "this platform does not implement "+action)
		return
	}
	grants, err := s.store.APITokenGrants(r.Context(), tokenID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !grantAllows(grants, integ.PlatformID, action) {
		writeError(w, http.StatusForbidden, "insufficient_grant", "this token was not granted "+action+" on "+code)
		return
	}
	subject := identity.Subject
	if subject == "" {
		writeError(w, http.StatusForbidden, "forbidden", "the token has no bound identity")
		return
	}
	if s.keycloak == nil {
		writeError(w, http.StatusBadGateway, "integration_exchange_failed", "Keycloak is not configured")
		return
	}
	audience := integ.Audience
	if audience == "" {
		audience = integ.PlatformCode + "-web"
	}
	userToken, _, err := s.keycloak.ExchangeUserToken(r.Context(), subject, audience)
	if err != nil {
		writeError(w, http.StatusBadGateway, "integration_exchange_failed", err.Error())
		return
	}

	method, target, body, err := upstreamRequest(integ.BaseURL, action, in.ID, in.Query, in.Data)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", err.Error())
		return
	}
	if err := webhook.GuardOutbound(r.Context(), target); err != nil {
		writeError(w, http.StatusBadGateway, "integration_unreachable", "platform address is not reachable from IAM")
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), method, target, body)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", err.Error())
		return
	}
	req.Header.Set("Authorization", "Bearer "+userToken)
	req.Header.Set("X-IAM-Platform", integ.PlatformCode)
	req.Header.Set("X-IAM-Action", action)
	req.Header.Set("X-IAM-Subject", subject)
	req.Header.Set("X-IAM-Username", identity.Username)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := webhook.GuardedClient(15 * time.Second).Do(req)
	if err != nil {
		_ = s.store.RecordAudit(r.Context(), identity.Username, "INTEGRATION_INVOKED", "PLATFORM", integ.PlatformID,
			map[string]any{"action": action, "status": 0, "error": "unreachable"})
		writeError(w, http.StatusBadGateway, "integration_unreachable", err.Error())
		return
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	_ = s.store.RecordAudit(r.Context(), identity.Username, "INTEGRATION_INVOKED", "PLATFORM", integ.PlatformID,
		map[string]any{"action": action, "status": resp.StatusCode})
	var upstream any
	if json.Valid(raw) {
		upstream = json.RawMessage(raw)
	} else {
		upstream = string(raw)
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": resp.StatusCode, "body": upstream})
}

func grantAllows(grants []model.IntegrationGrant, platformID uuid.UUID, action string) bool {
	for _, g := range grants {
		if g.PlatformID == platformID && g.Allows(action) {
			return true
		}
	}
	return false
}

// normalizeBaseURL requires https and strips a trailing slash.
func normalizeBaseURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" {
		return "", errString("base_url must be an absolute https URL")
	}
	u.RawQuery, u.Fragment = "", ""
	return strings.TrimRight(u.String(), "/"), nil
}

// normalizeCapabilities validates and de-duplicates the declared actions.
func normalizeCapabilities(c model.IntegrationCapabilities) (model.IntegrationCapabilities, error) {
	seenTypes := map[string]bool{}
	out := model.IntegrationCapabilities{Profile: c.Profile, Resources: []model.IntegrationResource{}}
	for _, r := range c.Resources {
		t := strings.TrimSpace(r.Type)
		if t == "" || strings.ContainsAny(t, "/{} ") {
			return out, errString("resource type must be a simple token (letters, digits, dashes, underscores)")
		}
		if seenTypes[t] {
			return out, errString("duplicate resource type " + t)
		}
		seenTypes[t] = true
		verbs := []string{}
		seen := map[string]bool{}
		for _, v := range r.Verbs {
			v = strings.TrimSpace(v)
			if !model.ValidVerb(v) {
				return out, errString("unknown verb " + v + " (want list/get/create/update/delete)")
			}
			if !seen[v] {
				seen[v] = true
				verbs = append(verbs, v)
			}
		}
		if len(verbs) == 0 {
			return out, errString("resource " + t + " needs at least one verb")
		}
		out.Resources = append(out.Resources, model.IntegrationResource{Type: t, Verbs: verbs})
	}
	return out, nil
}

func upstreamRequest(baseURL, action, id string, query map[string]string, data json.RawMessage) (string, string, io.Reader, error) {
	if action == "profile.read" {
		return http.MethodGet, baseURL + "/iam/v1/profile", nil, nil
	}
	resourceType, verb, ok := model.SplitAction(action)
	if !ok {
		return "", "", nil, errString("invalid action " + action)
	}
	base := baseURL + "/iam/v1/" + url.PathEscape(resourceType)
	switch verb {
	case "list":
		u := base
		if len(query) > 0 {
			vals := url.Values{}
			for k, v := range query {
				vals.Set(k, v)
			}
			u += "?" + vals.Encode()
		}
		return http.MethodGet, u, nil, nil
	case "get":
		if strings.TrimSpace(id) == "" {
			return "", "", nil, errString("action " + action + " needs an id")
		}
		return http.MethodGet, base + "/" + url.PathEscape(id), nil, nil
	case "create":
		return http.MethodPost, base, bodyReader(data), nil
	case "update":
		if strings.TrimSpace(id) == "" {
			return "", "", nil, errString("action " + action + " needs an id")
		}
		return http.MethodPatch, base + "/" + url.PathEscape(id), bodyReader(data), nil
	case "delete":
		if strings.TrimSpace(id) == "" {
			return "", "", nil, errString("action " + action + " needs an id")
		}
		return http.MethodDelete, base + "/" + url.PathEscape(id), nil, nil
	default:
		return "", "", nil, errString("unsupported verb " + verb)
	}
}

func bodyReader(data json.RawMessage) io.Reader {
	if len(bytes.TrimSpace(data)) == 0 || string(bytes.TrimSpace(data)) == "null" {
		return nil
	}
	return bytes.NewReader(data)
}

// errString is a tiny error type so handlers can reuse validation messages.
type errString string

func (e errString) Error() string { return string(e) }

// normalizeTokenGrants validates a token's requested platform-API grants: each
// platform must have an active integration, each action must be implemented by
// it, and a child token may never exceed its parent's grants.
func (s *Server) normalizeTokenGrants(r *http.Request, req []model.IntegrationGrant, caller authn.Identity) ([]model.IntegrationGrant, error) {
	out := make([]model.IntegrationGrant, 0, len(req))
	seen := map[uuid.UUID]bool{}
	for _, g := range req {
		if g.PlatformID == uuid.Nil {
			return nil, errString("integration grant needs a platform_id")
		}
		if seen[g.PlatformID] {
			return nil, errString("duplicate integration grant for one platform")
		}
		seen[g.PlatformID] = true
		integ, err := s.store.GetPlatformIntegration(r.Context(), g.PlatformID)
		if err != nil {
			return nil, errString("no integration registered for that platform")
		}
		if integ.Status != "active" {
			return nil, errString("that platform's integration is disabled")
		}
		actions := []string{}
		seenAction := map[string]bool{}
		for _, a := range g.Actions {
			a = strings.TrimSpace(a)
			if a == "" {
				continue
			}
			if a != "*" && !integ.Capabilities.Supports(a) {
				return nil, errString("platform " + integ.PlatformCode + " does not implement " + a)
			}
			if !seenAction[a] {
				seenAction[a] = true
				actions = append(actions, a)
			}
		}
		if len(actions) == 0 {
			return nil, errString("integration grant for " + integ.PlatformCode + " selects no actions")
		}
		if caller.TokenID != "" {
			parent, err := s.store.APITokenGrants(r.Context(), mustUUID(caller.TokenID))
			if err != nil || !grantsCover(parent, g.PlatformID, actions) {
				return nil, errString("a personal token cannot grant platform API actions it does not hold")
			}
		}
		out = append(out, model.IntegrationGrant{PlatformID: g.PlatformID, Actions: actions})
	}
	return out, nil
}

func grantsCover(parent []model.IntegrationGrant, platformID uuid.UUID, actions []string) bool {
	var g *model.IntegrationGrant
	for i := range parent {
		if parent[i].PlatformID == platformID {
			g = &parent[i]
			break
		}
	}
	if g == nil {
		return false
	}
	for _, a := range actions {
		if !g.Allows(a) {
			return false
		}
	}
	return true
}

func mustUUID(s string) uuid.UUID { id, _ := uuid.Parse(s); return id }
