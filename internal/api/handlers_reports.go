package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/store"
)

// accessReviewColumns is the CSV header and the column order of the report.
// Keep it in sync with store.AccessReviewRow.
var accessReviewColumns = []string{
	"platform_code", "platform_name", "role_code", "role_name",
	"user_id", "username", "display_name", "email",
	"source_type", "group_code", "group_name",
	"scope_type", "scope_id", "binding_id", "valid_until",
	"last_login_at", "user_status", "role_status",
}

// accessReview serves the global quarterly access review report. A platform_id
// query parameter narrows it to one platform.
func (s *Server) accessReview(w http.ResponseWriter, r *http.Request) {
	platformID, err := queryUUID(r, "platform_id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "platform_id must be a UUID")
		return
	}
	s.respondAccessReview(w, r, platformID)
}

// platformAccessReview serves the same report pinned to the platform in the
// path; the platform_id query parameter is ignored here.
func (s *Server) platformAccessReview(w http.ResponseWriter, r *http.Request) {
	platformID := platformIDFromPath(r)
	s.respondAccessReview(w, r, &platformID)
}

func (s *Server) respondAccessReview(w http.ResponseWriter, r *http.Request, platformID *uuid.UUID) {
	query := r.URL.Query()

	includeDisabled := false
	if raw := strings.TrimSpace(query.Get("include_disabled")); raw != "" {
		v, err := strconv.ParseBool(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_query", "include_disabled must be a boolean")
			return
		}
		includeDisabled = v
	}

	format := strings.ToLower(strings.TrimSpace(query.Get("format")))
	if format == "" {
		format = "json"
	}
	if format != "json" && format != "csv" {
		writeError(w, http.StatusBadRequest, "invalid_query", "format must be json or csv")
		return
	}

	items, err := s.store.AccessReview(r.Context(), platformID, includeDisabled)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	if format == "csv" {
		writeAccessReviewCSV(w, items)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":        items,
		"total":        len(items),
		"generated_at": time.Now().UTC(),
	})
}

func writeAccessReviewCSV(w http.ResponseWriter, items []store.AccessReviewRow) {
	cw := startCSV(w, "access-review-"+time.Now().Format("20060102-150405")+".csv")
	defer cw.Flush()
	_ = cw.Write(accessReviewColumns)
	for _, row := range items {
		scopeID := ""
		if row.ScopeID != nil {
			scopeID = row.ScopeID.String()
		}
		_ = cw.Write([]string{
			csvSafe(row.PlatformCode), csvSafe(row.PlatformName), csvSafe(row.RoleCode), csvSafe(row.RoleName),
			row.UserID.String(), csvSafe(row.Username), csvSafe(row.DisplayName), csvSafe(row.Email),
			csvSafe(row.SourceType), csvSafe(row.GroupCode), csvSafe(row.GroupName),
			csvSafe(row.ScopeType), scopeID, row.BindingID.String(), csvPtrTime(row.ValidUntil),
			csvPtrTime(row.LastLoginAt), row.UserStatus, row.RoleStatus,
		})
	}
}
