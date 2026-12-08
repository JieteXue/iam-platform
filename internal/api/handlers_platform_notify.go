package api

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/notify"
	"github.com/JieteXue/iam-platform/internal/store"
)

// The platform administrator surface mirrors the global one, but every row is
// pinned to the platform in the path. A global provider (platform_id NULL) is
// visible for reference and stays read-only here: only a global administrator
// may change the shared default.

func (s *Server) platformListNotifyProviders(w http.ResponseWriter, r *http.Request) {
	pid := platformIDFromPath(r)
	items, err := s.store.ListNotifyProviders(r.Context(), &pid)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

func (s *Server) platformCreateNotifyProvider(w http.ResponseWriter, r *http.Request) {
	var in store.CreateNotifyProviderInput
	if !decodeJSON(w, r, &in) {
		return
	}
	// The path decides ownership; a platform_id supplied in the body is ignored
	// so an administrator cannot plant a row on another platform.
	pid := platformIDFromPath(r)
	in.PlatformID = &pid
	out, err := s.store.CreateNotifyProvider(r.Context(), in, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out.View())
}

// platformNotifyProvider loads a provider and enforces ownership. When
// writable is true, a global provider is rejected with 403; another platform's
// provider is always 404 so its existence is not disclosed.
func (s *Server) platformNotifyProvider(w http.ResponseWriter, r *http.Request, writable bool) (store.NotifyProvider, bool) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return store.NotifyProvider{}, false
	}
	p, err := s.store.GetNotifyProvider(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return store.NotifyProvider{}, false
	}
	if p.PlatformID == nil {
		if writable {
			writeError(w, http.StatusForbidden, "forbidden", "global notification providers are managed by a global administrator")
			return store.NotifyProvider{}, false
		}
		return p, true
	}
	if *p.PlatformID != platformIDFromPath(r) {
		writeError(w, http.StatusNotFound, "not_found", "resource not found")
		return store.NotifyProvider{}, false
	}
	return p, true
}

func (s *Server) platformGetNotifyProvider(w http.ResponseWriter, r *http.Request) {
	p, ok := s.platformNotifyProvider(w, r, false)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, p.View())
}

func (s *Server) platformUpdateNotifyProvider(w http.ResponseWriter, r *http.Request) {
	p, ok := s.platformNotifyProvider(w, r, true)
	if !ok {
		return
	}
	var in store.UpdateNotifyProviderInput
	if !decodeJSON(w, r, &in) {
		return
	}
	out, err := s.store.UpdateNotifyProvider(r.Context(), p.ID, in, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out.View())
}

func (s *Server) platformDeleteNotifyProvider(w http.ResponseWriter, r *http.Request) {
	p, ok := s.platformNotifyProvider(w, r, true)
	if !ok {
		return
	}
	if err := s.store.DeleteNotifyProvider(r.Context(), p.ID, authn.Actor(r.Context())); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) platformTestNotifyProvider(w http.ResponseWriter, r *http.Request) {
	p, ok := s.platformNotifyProvider(w, r, true)
	if !ok {
		return
	}
	s.sendNotifyProviderTest(w, r, p)
}

// sendNotifyProviderTest delivers one synchronous probe message and reports the
// outcome in-band (HTTP 200 + ok=false) so operators see it next to the form.
// Failures are reduced to a coarse code: the raw SMTP error carries the dial
// address, banner host names and sometimes the credential.
func (s *Server) sendNotifyProviderTest(w http.ResponseWriter, r *http.Request, p store.NotifyProvider) {
	var in notifyProviderTestInput
	if !decodeJSON(w, r, &in) {
		return
	}
	to, err := mail.ParseAddress(strings.TrimSpace(in.To))
	if err != nil || to == nil || to.Address == "" {
		s.fail(w, r, fmt.Errorf("%w: to must be a valid email address", store.ErrValidation))
		return
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	sender := notify.NewSMTP(store.NotifyProviderSMTPAddr(p), p.Config.Username, p.Config.Password, p.Config.From, p.Config.TLS)
	sender.Timeout = 10 * time.Second
	sendErr := sender.Send(ctx, notify.Message{
		To:      to.Address,
		Subject: "IAM notification provider test",
		Text: "This is a test message from IAM.\n\n" +
			"If you received it, the notification provider is configured correctly.\n",
	})
	elapsed := time.Since(start).Milliseconds()
	if sendErr != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": false, "error": classifyNotifyProviderError(sendErr), "duration_ms": elapsed,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "duration_ms": elapsed})
}

// classifyNotifyProviderError maps an SMTP failure to a stable, non-sensitive
// code. It never includes host, port, banner text or credentials.
func classifyNotifyProviderError(err error) string {
	if err == nil {
		return ""
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "timeout"
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "deadline exceeded"):
		return "timeout"
	case strings.Contains(msg, "authentication") || strings.Contains(msg, "auth failed") ||
		strings.Contains(msg, "535 ") || strings.Contains(msg, "invalid credentials"):
		return "auth_failed"
	case strings.Contains(msg, "x509") || strings.Contains(msg, "certificate") || strings.Contains(msg, "tls"):
		return "tls_failed"
	case strings.Contains(msg, "dial") || strings.Contains(msg, "connection refused") ||
		strings.Contains(msg, "connect:") || strings.Contains(msg, "no such host") ||
		strings.Contains(msg, "network is unreachable"):
		return "dial_failed"
	default:
		return "send_failed"
	}
}
