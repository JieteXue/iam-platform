package api

import (
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/model"
)

// Platform administrators: exactly one 平台主管理员 (primary owner) appoints,
// removes and hands over the other 平台管理员.

// requirePrimaryOwner gates the actions only the primary owner may take.
func (s *Server) requirePrimaryOwner(w http.ResponseWriter, r *http.Request, platformID uuid.UUID) (model.User, bool) {
	user, ok := s.requireActiveCaller(w, r)
	if !ok {
		return model.User{}, false
	}
	if !tokenAllowsPlatform(authn.IdentityFrom(r.Context()), platformID) {
		writeError(w, http.StatusForbidden, "forbidden", "this token is limited to other platforms")
		return model.User{}, false
	}
	primary, err := s.store.IsPlatformPrimaryOwner(r.Context(), user.ID, platformID)
	if err != nil {
		s.fail(w, r, err)
		return model.User{}, false
	}
	if !primary {
		writeError(w, http.StatusForbidden, "forbidden",
			"only the platform's primary administrator can appoint or hand over administrators")
		return model.User{}, false
	}
	return user, true
}

func (s *Server) addPlatformAdmin(w http.ResponseWriter, r *http.Request) {
	platformID, ok := pathUUID(w, r, "platformId")
	if !ok {
		return
	}
	if _, ok := s.requirePrimaryOwner(w, r, platformID); !ok {
		return
	}
	var in struct {
		UserID uuid.UUID `json:"user_id"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.UserID == uuid.Nil {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "user_id is required")
		return
	}
	out, err := s.store.AddPlatformAdmin(r.Context(), platformID, in.UserID, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) removePlatformAdmin(w http.ResponseWriter, r *http.Request) {
	platformID, ok := pathUUID(w, r, "platformId")
	if !ok {
		return
	}
	userID, ok := pathUUID(w, r, "userId")
	if !ok {
		return
	}
	if _, ok := s.requirePrimaryOwner(w, r, platformID); !ok {
		return
	}
	if err := s.store.RemovePlatformAdmin(r.Context(), platformID, userID, authn.Actor(r.Context())); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// transferPrimaryOwner hands the primary role to another administrator.
func (s *Server) transferPrimaryOwner(w http.ResponseWriter, r *http.Request) {
	platformID, ok := pathUUID(w, r, "platformId")
	if !ok {
		return
	}
	user, ok := s.requirePrimaryOwner(w, r, platformID)
	if !ok {
		return
	}
	var in struct {
		UserID uuid.UUID `json:"user_id"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.UserID == uuid.Nil || in.UserID == user.ID {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "pick another administrator to hand the role to")
		return
	}
	out, err := s.store.TransferPlatformPrimaryOwner(r.Context(), platformID, user.ID, in.UserID, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// createPlatformAdminRequest handles "let me administer this platform" inside
// POST /me/platform-requests.
func (s *Server) createPlatformAdminRequest(w http.ResponseWriter, r *http.Request, user model.User, in model.CreatePlatformRequestInput) {
	code := strings.ToLower(strings.TrimSpace(in.PlatformCode))
	if code == "" {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "platform_code is required")
		return
	}
	platform, err := s.store.GetPlatformByCode(r.Context(), code)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out, err := s.store.CreatePlatformAdminRequest(r.Context(), platform.ID, in.Reason, user.ID, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

// listMyAdminRequests is the primary owner's inbox across their platforms.
func (s *Server) listMyAdminRequests(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireActiveCaller(w, r)
	if !ok {
		return
	}
	items, err := s.store.ListAdminRequestsForPrimaryOwner(r.Context(), user.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

func (s *Server) listPlatformAdminRequests(w http.ResponseWriter, r *http.Request) {
	platformID, ok := pathUUID(w, r, "platformId")
	if !ok {
		return
	}
	// The inbox belongs to the primary administrator (same gate as approve/reject).
	if !authn.IdentityFrom(r.Context()).GlobalAdmin {
		if _, ok := s.requirePrimaryOwner(w, r, platformID); !ok {
			return
		}
	}
	items, err := s.store.ListPlatformRequestsForTarget(r.Context(), platformID, r.URL.Query().Get("status"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

// approvePlatformAdminRequest grants the applicant the platform administrator
// role. Only the primary owner may decide, and only for their own platform.
func (s *Server) approvePlatformAdminRequest(w http.ResponseWriter, r *http.Request) {
	platformID, ok := pathUUID(w, r, "platformId")
	if !ok {
		return
	}
	requestID, ok := pathUUID(w, r, "requestId")
	if !ok {
		return
	}
	user, ok := s.requirePrimaryOwner(w, r, platformID)
	if !ok {
		return
	}
	req, err := s.store.GetPlatformRequest(r.Context(), requestID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if req.Kind != "platform_admin" || req.TargetPlatformID == nil || *req.TargetPlatformID != platformID {
		writeError(w, http.StatusNotFound, "not_found", "no such request for this platform")
		return
	}
	if req.Status != "pending" {
		writeError(w, http.StatusConflict, "conflict", "request has already been decided")
		return
	}
	actor := authn.Actor(r.Context())
	admin, err := s.store.AddPlatformAdmin(r.Context(), platformID, req.ApplicantUserID, actor)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out, err := s.store.ApprovePlatformRequest(r.Context(), requestID, &user.ID, platformID, "", "", actor)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"request": out, "admin": admin})
}

func (s *Server) rejectPlatformAdminRequest(w http.ResponseWriter, r *http.Request) {
	platformID, ok := pathUUID(w, r, "platformId")
	if !ok {
		return
	}
	requestID, ok := pathUUID(w, r, "requestId")
	if !ok {
		return
	}
	user, ok := s.requirePrimaryOwner(w, r, platformID)
	if !ok {
		return
	}
	var in struct {
		Note string `json:"note"`
	}
	if r.ContentLength != 0 && !decodeJSON(w, r, &in) {
		return
	}
	req, err := s.store.GetPlatformRequest(r.Context(), requestID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if req.Kind != "platform_admin" || req.TargetPlatformID == nil || *req.TargetPlatformID != platformID {
		writeError(w, http.StatusNotFound, "not_found", "no such request for this platform")
		return
	}
	out, err := s.store.RejectPlatformRequest(r.Context(), requestID, &user.ID, in.Note, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
