package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/authn"
)

func pathUUID(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "path parameter "+name+" must be a UUID")
		return uuid.Nil, false
	}
	return id, true
}

// allowPlatform enforces the service client's platform allowlist.
func (s *Server) allowPlatform(w http.ResponseWriter, r *http.Request, platform string) bool {
	all, set := authn.AllowedPlatforms(r.Context())
	if all {
		return true
	}
	if platform == "" || !set[platform] {
		writeError(w, http.StatusForbidden, "forbidden", "this client is not allowed to query platform "+platform)
		return false
	}
	return true
}

// platformPathUUID reads the platform id from either the admin route ("id")
// or the platform-scoped route ("platformId").
func platformPathUUID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	name := "platformId"
	if chi.URLParam(r, name) == "" {
		name = "id"
	}
	return pathUUID(w, r, name)
}

func queryUUID(r *http.Request, name string) (*uuid.UUID, error) {
	raw := strings.TrimSpace(r.URL.Query().Get(name))
	if raw == "" {
		return nil, nil
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return nil, err
	}
	return &id, nil
}

func pagination(r *http.Request) (int, int) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

// pathInt64 parses an integer path parameter (e.g. delivery ids).
func pathInt64(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	raw := chi.URLParam(r, name)
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "path parameter "+name+" must be an integer")
		return 0, false
	}
	return v, true
}

// chiURL returns a raw path parameter (used for opaque values such as join codes).
func chiURL(r *http.Request, name string) string { return chi.URLParam(r, name) }
