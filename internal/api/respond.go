package api

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"

	"github.com/go-chi/chi/v5/middleware"

	"github.com/JieteXue/iam-platform/internal/platform/errs"
	"github.com/JieteXue/iam-platform/internal/store"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writePage is the canonical list response: items + total + the paging window.
func writePage(w http.ResponseWriter, items any, total, limit, offset int) {
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items, "total": total, "limit": limit, "offset": offset,
	})
}

// writeItems is the canonical collection response for non-paged lists.
func writeItems(w http.ResponseWriter, items any, total int) {
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": msg}})
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	// Classified errors carry their own status and code; unclassified ones keep
	// the historical store-sentinel mapping below.
	if e, ok := errs.As(err); ok {
		code := e.Code
		if code == "" {
			code = e.Kind.String()
		}
		switch e.Kind {
		case errs.Invalid:
			writeError(w, http.StatusUnprocessableEntity, code, messageOr(e, "invalid request"))
		case errs.NotFound:
			writeError(w, http.StatusNotFound, code, messageOr(e, "resource not found"))
		case errs.Conflict:
			writeError(w, http.StatusConflict, code, e.Error())
		case errs.Forbidden:
			writeError(w, http.StatusForbidden, code, e.Error())
		case errs.Unauthorized:
			writeError(w, http.StatusUnauthorized, code, e.Error())
		case errs.Unavailable:
			writeError(w, http.StatusServiceUnavailable, code, messageOr(e, "service unavailable"))
		default:
			log.Printf("api error %s %s req=%s: %v", r.Method, r.URL.Path, middleware.GetReqID(r.Context()), err)
			writeError(w, http.StatusInternalServerError, "internal_error", "internal server error")
		}
		return
	}
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "resource not found")
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, "conflict", err.Error())
	case errors.Is(err, store.ErrValidation):
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", err.Error())
	case errors.Is(err, store.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden", err.Error())
	default:
		log.Printf("api error %s %s req=%s: %v", r.Method, r.URL.Path, middleware.GetReqID(r.Context()), err)
		writeError(w, http.StatusInternalServerError, "internal_error", "internal server error")
	}
}

func messageOr(e *errs.Error, fallback string) string {
	if e.Message != "" {
		return e.Message
	}
	return fallback
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		return false
	}
	return true
}

// decodeOptionalJSON accepts an empty body (or none at all) and otherwise
// behaves like decodeJSON. Handlers that only read an optional note use it.
func decodeOptionalJSON(r *http.Request, dst any) bool {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if err := dec.Decode(dst); err != nil && !errors.Is(err, io.EOF) {
		return false
	}
	return true
}
