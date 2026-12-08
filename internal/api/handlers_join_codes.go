package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/metrics"
	"github.com/JieteXue/iam-platform/internal/notify"
	"github.com/JieteXue/iam-platform/internal/store"
)

func (s *Server) createJoinCode(w http.ResponseWriter, r *http.Request) {
	var in store.CreateJoinCodeInput
	if !decodeJSON(w, r, &in) {
		return
	}
	out, err := s.store.CreateJoinCode(r.Context(), platformIDFromPath(r), in, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"join_code": out, "hint": "/activate?code=" + out.Code})
}

func (s *Server) listJoinCodes(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListJoinCodes(r.Context(), platformIDFromPath(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

func (s *Server) disableJoinCode(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "joinCodeId")
	if !ok {
		return
	}
	// The id is only meaningful inside the platform in the path: another
	// platform's join code must answer 404, not be disabled across tenants.
	jc, err := s.store.GetJoinCode(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if jc.PlatformID != platformIDFromPath(r) {
		writeError(w, http.StatusNotFound, "not_found", "resource not found")
		return
	}
	if err := s.store.DisableJoinCode(r.Context(), id, authn.Actor(r.Context())); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listJoinRegistrations(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListJoinRegistrations(r.Context(), platformIDFromPath(r), strings.TrimSpace(r.URL.Query().Get("status")))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

func (s *Server) approveJoinRegistration(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "registrationId")
	if !ok {
		return
	}
	pid := platformIDFromPath(r)
	out, err := s.store.ApproveJoinRegistration(r.Context(), pid, id, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	resp := map[string]any{"registration": out}
	if platform, perr := s.store.GetPlatform(r.Context(), pid); perr == nil {
		msg := notify.JoinRegistrationApprovedEmail(platform.Name, s.loginURL())
		for key, value := range s.emailResult(r.Context(), &pid, out.Email, msg, "JOIN_REGISTRATION", out.ID) {
			resp[key] = value
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) rejectJoinRegistration(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "registrationId")
	if !ok {
		return
	}
	pid := platformIDFromPath(r)
	var in struct {
		Note string `json:"note"`
	}
	_ = decodeOptionalJSON(r, &in)
	registration, regErr := s.store.GetJoinRegistration(r.Context(), pid, id)
	if err := s.store.RejectJoinRegistration(r.Context(), pid, id, authn.Actor(r.Context())); err != nil {
		s.fail(w, r, err)
		return
	}
	resp := map[string]any{}
	if regErr == nil {
		if platform, perr := s.store.GetPlatform(r.Context(), pid); perr == nil {
			msg := notify.JoinRegistrationRejectedEmail(platform.Name, in.Note)
			for key, value := range s.emailResult(r.Context(), &pid, registration.Email, msg, "JOIN_REGISTRATION", registration.ID) {
				resp[key] = value
			}
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

// --- public activation channel ---------------------------------------------

// joinCodeNotFound is the single response for every unusable join code:
// unknown, disabled, expired and exhausted look identical so an anonymous
// prober cannot confirm that a guessed code was once real.
const joinCodeNotFoundMessage = "join code not found"

func (s *Server) joinCodeNotFound(w http.ResponseWriter) {
	writeError(w, http.StatusNotFound, "not_found", joinCodeNotFoundMessage)
}

func (s *Server) publicJoinCodeInfo(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimSpace(chiURL(r, "code"))
	jc, err := s.store.GetJoinCodeByCode(r.Context(), code)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			metrics.ObservePublicProbe("join_codes", "error")
		} else {
			metrics.ObservePublicProbe("join_codes", "not_found")
		}
		s.joinCodeNotFound(w)
		return
	}
	if jc.ExpiresAt != nil && time.Now().After(*jc.ExpiresAt) {
		metrics.ObservePublicProbe("join_codes", "not_found")
		s.joinCodeNotFound(w)
		return
	}
	if jc.MaxUses > 0 && jc.UsedCount >= jc.MaxUses {
		metrics.ObservePublicProbe("join_codes", "not_found")
		s.joinCodeNotFound(w)
		return
	}
	platform, err := s.store.GetPlatform(r.Context(), jc.PlatformID)
	if err != nil {
		metrics.ObservePublicProbe("join_codes", "error")
		s.joinCodeNotFound(w)
		return
	}
	metrics.ObservePublicProbe("join_codes", "found")
	remaining := -1
	if jc.MaxUses > 0 {
		remaining = jc.MaxUses - jc.UsedCount
		if remaining < 0 {
			remaining = 0
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"valid": true, "code": jc.Code, "name": jc.Name,
		"platform":         map[string]string{"code": platform.Code, "name": platform.Name},
		"require_approval": jc.RequireApproval,
		"remaining_uses":   remaining,
		"expires_at":       jc.ExpiresAt,
		"registration_url": s.registrationURL(),
		"login_url":        s.loginURL(),
	})
}

type joinRegisterRequest struct {
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
}

func (s *Server) publicJoinRegister(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimSpace(chiURL(r, "code"))
	var in joinRegisterRequest
	if !decodeJSON(w, r, &in) {
		return
	}
	jc, reg, err := s.store.RegisterWithJoinCode(r.Context(), code, in.Email, in.DisplayName)
	if err != nil {
		// A known-but-unusable code must answer exactly like an unknown one;
		// 403 vs 404 would confirm the code exists.
		if errors.Is(err, store.ErrForbidden) || errors.Is(err, store.ErrNotFound) {
			metrics.ObservePublicProbe("join_register", "not_found")
			s.joinCodeNotFound(w)
			return
		}
		metrics.ObservePublicProbe("join_register", "error")
		s.fail(w, r, err)
		return
	}
	metrics.ObservePublicProbe("join_register", "found")
	next := "login"
	message := "Sign in or create an account with this email; the first login completes activation automatically."
	if jc.RequireApproval {
		next = "wait_approval"
		message = "Sign in or create an account with this email; a platform administrator has to approve the activation."
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"registration":     reg,
		"next":             next,
		"message":          message,
		"registration_url": s.registrationURL(),
		"login_url":        s.loginURL(),
		"require_approval": jc.RequireApproval,
	})
}

// registrationURL points at the portal's registration entry. The portal starts
// the OIDC flow itself (the client requires PKCE, which a bare Keycloak
// /registrations link cannot satisfy).
func (s *Server) registrationURL() string {
	if s.publicBaseURL == "" {
		return ""
	}
	return s.publicBaseURL + "/#/login?register=1"
}

func splitIssuer(issuer string) (string, string) {
	issuer = strings.TrimRight(strings.TrimSpace(issuer), "/")
	idx := strings.Index(issuer, "/realms/")
	if idx < 0 {
		return "", ""
	}
	return issuer[:idx], issuer[idx+len("/realms/"):]
}
