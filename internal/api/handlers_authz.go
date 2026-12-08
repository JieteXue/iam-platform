package api

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/metrics"
	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/store"
)

func (s *Server) check(w http.ResponseWriter, r *http.Request) {
	var in model.CheckRequest
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Platform == "" || in.Action == "" || (in.UserID == uuid.Nil && (in.Issuer == "" || in.Subject == "")) {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed",
			"platform and action are required, plus either user_id or issuer+subject")
		return
	}
	in = s.resolveCheckUser(r, in)
	if !s.allowPlatform(w, r, in.Platform) {
		return
	}
	decision, err := s.decide(r.Context(), in)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "authorization_unavailable", "authorization engine unavailable; access denied")
		return
	}
	metrics.IncAuthorization(decision.Allowed)
	writeJSON(w, http.StatusOK, decision)
}

// batchCheckConcurrency bounds parallel engine calls per batch request.
const batchCheckConcurrency = 8

func (s *Server) checkBatch(w http.ResponseWriter, r *http.Request) {
	var in model.CheckBatchRequest
	if !decodeJSON(w, r, &in) {
		return
	}
	if len(in.Checks) == 0 {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "checks must not be empty")
		return
	}
	if len(in.Checks) > 100 {
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "at most 100 checks per request")
		return
	}
	// Validate everything before doing any work so a bad row cannot produce a
	// half-answered batch.
	for i, c := range in.Checks {
		if c.Platform == "" || c.Action == "" || (c.UserID == uuid.Nil && (c.Issuer == "" || c.Subject == "")) {
			writeError(w, http.StatusUnprocessableEntity, "validation_failed",
				"each check requires platform, action and either user_id or issuer+subject")
			return
		}
		if !s.allowPlatform(w, r, c.Platform) {
			return
		}
		in.Checks[i] = s.resolveCheckUser(r, c)
	}

	// Run checks with bounded parallelism; results keep the request order.
	items := make([]model.Decision, len(in.Checks))
	sem := make(chan struct{}, batchCheckConcurrency)
	var wg sync.WaitGroup
	var failed atomic.Bool
	for i, c := range in.Checks {
		wg.Add(1)
		go func(i int, c model.CheckRequest) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			d, err := s.decide(r.Context(), c)
			if err != nil {
				failed.Store(true)
				return
			}
			items[i] = d
			metrics.IncAuthorization(d.Allowed)
		}(i, c)
	}
	wg.Wait()
	if failed.Load() {
		writeError(w, http.StatusServiceUnavailable, "authorization_unavailable", "authorization engine unavailable; access denied")
		return
	}
	writeItems(w, items, len(items))
}

func auditFilterFrom(r *http.Request) (store.AuditFilter, error) {
	q := r.URL.Query()
	f := store.AuditFilter{Q: q.Get("q"), Action: q.Get("action"), Actor: q.Get("actor")}
	// Canonicalise a UUID so an operator typing an upper-case id still matches
	// the text stored in detail.platform_id. Non-UUID strings (typos, injection
	// probes) stay verbatim and continue to match nothing.
	if raw := strings.TrimSpace(q.Get("platform_id")); raw != "" {
		if id, err := uuid.Parse(raw); err == nil {
			f.PlatformID = id.String()
		} else {
			f.PlatformID = raw
		}
	}
	if raw := strings.TrimSpace(q.Get("from")); raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return f, err
		}
		f.From = &t
	}
	if raw := strings.TrimSpace(q.Get("to")); raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return f, err
		}
		f.To = &t
	}
	return f, nil
}

// queryIsSane rejects a query string that Go cannot parse: URL.Query() silently
// drops *every* parameter in that case, which would turn a filtered audit view
// into an unfiltered one.
func queryIsSane(w http.ResponseWriter, r *http.Request) bool {
	if _, err := url.ParseQuery(r.URL.RawQuery); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_query", "the query string is malformed")
		return false
	}
	return true
}

func (s *Server) listAuditLogs(w http.ResponseWriter, r *http.Request) {
	if !queryIsSane(w, r) {
		return
	}
	filter, err := auditFilterFrom(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_query", "from/to must be RFC3339 timestamps")
		return
	}
	limit, offset := pagination(r)
	items, total, err := s.store.ListAuditLogsPage(r.Context(), filter, limit, offset)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writePage(w, items, total, limit, offset)
}

// listPlatformAudit is the platform administrator's own trail: the same
// filters as the global view, but the platform is pinned to the path so it can
// never widen. Without it a platform owner cannot see who changed a role.
func (s *Server) listPlatformAudit(w http.ResponseWriter, r *http.Request) {
	platformID := platformIDFromPath(r)
	if !queryIsSane(w, r) {
		return
	}
	filter, err := auditFilterFrom(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_query", "from/to must be RFC3339 timestamps")
		return
	}
	filter.PlatformID = platformID.String()
	limit, offset := pagination(r)
	items, total, err := s.store.ListAuditLogsPage(r.Context(), filter, limit, offset)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writePage(w, items, total, limit, offset)
}

func (s *Server) listOutboxEvents(w http.ResponseWriter, r *http.Request) {
	limit, _ := pagination(r)
	items, err := s.store.ListOutboxEvents(r.Context(), limit, r.URL.Query().Get("status"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

func (s *Server) retryOutboxEvent(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "outbox event id must be an integer")
		return
	}
	if err := s.store.RetryOutboxEvent(r.Context(), id); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": "pending"})
}

// resolveCheckUser maps (issuer, subject) to an IAM user when user_id is absent.
// Unknown identities stay unresolved and are denied by the engine.
func (s *Server) resolveCheckUser(r *http.Request, in model.CheckRequest) model.CheckRequest {
	if in.UserID != uuid.Nil || in.Issuer == "" || in.Subject == "" {
		return in
	}
	if u, err := s.store.GetUserByIdentity(r.Context(), in.Issuer, in.Subject); err == nil {
		in.UserID = u.ID
	}
	return in
}

// listUserMemberships is the admin view of "which platforms and roles does this
// account hold" — same shape as /me/memberships, for another user.
func (s *Server) listUserMemberships(w http.ResponseWriter, r *http.Request) {
	userID, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	if _, err := s.store.GetUser(r.Context(), userID); err != nil {
		s.fail(w, r, err)
		return
	}
	rows, err := s.store.UserPlatformRoles(r.Context(), userID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user_id": userID, "items": rows, "total": len(rows)})
}
