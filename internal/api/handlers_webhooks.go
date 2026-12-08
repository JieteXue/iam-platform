package api

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/authn"
	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/webhook"
)

func (s *Server) listWebhooks(w http.ResponseWriter, r *http.Request) {
	platformID, err := queryUUID(r, "platform_id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "platform_id must be a UUID")
		return
	}
	items, err := s.store.ListWebhooks(r.Context(), platformID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

func (s *Server) createWebhook(w http.ResponseWriter, r *http.Request) {
	var in model.CreateWebhookInput
	if !decodeJSON(w, r, &in) {
		return
	}
	s.writeWebhookCreated(w, r, in)
}

func (s *Server) writeWebhookCreated(w http.ResponseWriter, r *http.Request, in model.CreateWebhookInput) {
	out, secret, err := s.store.CreateWebhook(r.Context(), in, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"webhook": out, "secret": secret})
}

func (s *Server) getWebhook(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	w2, _, err := s.store.GetWebhook(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, w2)
}

func (s *Server) updateWebhook(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	s.applyWebhookUpdate(w, r, id)
}

func (s *Server) applyWebhookUpdate(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	var in model.UpdateWebhookInput
	if !decodeJSON(w, r, &in) {
		return
	}
	out, err := s.store.UpdateWebhook(r.Context(), id, in, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) deleteWebhook(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	s.removeWebhook(w, r, id)
}

func (s *Server) removeWebhook(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	if err := s.store.DeleteWebhook(r.Context(), id, authn.Actor(r.Context())); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) rotateWebhookSecret(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	s.rotateSecretFor(w, r, id)
}

func (s *Server) rotateSecretFor(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	secret, err := s.store.RotateWebhookSecret(r.Context(), id, authn.Actor(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "secret": secret})
}

// testWebhook sends a WEBHOOK_TEST envelope synchronously and reports the result.
func (s *Server) testWebhook(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	sendWebhookTest(w, r, s, id)
}

func (s *Server) listWebhookDeliveries(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	limit, _ := pagination(r)
	items, err := s.store.ListWebhookDeliveries(r.Context(), id, r.URL.Query().Get("status"), limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

func (s *Server) retryWebhookDelivery(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	deliveryID, ok := pathInt64(w, r, "deliveryId")
	if !ok {
		return
	}
	s.retryDelivery(w, r, id, deliveryID)
}

func (s *Server) retryDelivery(w http.ResponseWriter, r *http.Request, webhookID uuid.UUID, deliveryID int64) {
	if err := s.store.RetryWebhookDelivery(r.Context(), webhookID, deliveryID); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": deliveryID, "status": "pending"})
}

func (s *Server) webhookEvents(w http.ResponseWriter, r *http.Request) {
	items := webhook.EventTypes
	writeItems(w, items, len(items))
}

// --- platform-scoped variants ---------------------------------------------

// platformWebhook loads a webhook and verifies it belongs to the path platform.
func (s *Server) platformWebhook(w http.ResponseWriter, r *http.Request) (model.Webhook, string, bool) {
	id, ok := pathUUID(w, r, "webhookId")
	if !ok {
		return model.Webhook{}, "", false
	}
	w2, secret, err := s.store.GetWebhook(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return model.Webhook{}, "", false
	}
	pid := platformIDFromPath(r)
	if w2.PlatformID == nil || *w2.PlatformID != pid {
		writeError(w, http.StatusForbidden, "forbidden", "webhook does not belong to this platform")
		return model.Webhook{}, "", false
	}
	return w2, secret, true
}

func (s *Server) platformListWebhooks(w http.ResponseWriter, r *http.Request) {
	pid := platformIDFromPath(r)
	items, err := s.store.ListWebhooks(r.Context(), &pid)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

func (s *Server) platformCreateWebhook(w http.ResponseWriter, r *http.Request) {
	var in model.CreateWebhookInput
	if !decodeJSON(w, r, &in) {
		return
	}
	pid := platformIDFromPath(r)
	in.PlatformID = &pid
	s.writeWebhookCreated(w, r, in)
}

func (s *Server) platformGetWebhook(w http.ResponseWriter, r *http.Request) {
	w2, _, ok := s.platformWebhook(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, w2)
}

func (s *Server) platformUpdateWebhook(w http.ResponseWriter, r *http.Request) {
	w2, _, ok := s.platformWebhook(w, r)
	if !ok {
		return
	}
	s.applyWebhookUpdate(w, r, w2.ID)
}

func (s *Server) platformDeleteWebhook(w http.ResponseWriter, r *http.Request) {
	w2, _, ok := s.platformWebhook(w, r)
	if !ok {
		return
	}
	s.removeWebhook(w, r, w2.ID)
}

func (s *Server) platformRotateWebhookSecret(w http.ResponseWriter, r *http.Request) {
	w2, _, ok := s.platformWebhook(w, r)
	if !ok {
		return
	}
	s.rotateSecretFor(w, r, w2.ID)
}

// platformTestWebhook reuses the admin handler after the ownership check.
func (s *Server) platformTestWebhook(w http.ResponseWriter, r *http.Request) {
	w2, _, ok := s.platformWebhook(w, r)
	if !ok {
		return
	}
	id := w2.ID
	sendWebhookTest(w, r, s, id)
}

func (s *Server) platformRetryWebhookDelivery(w http.ResponseWriter, r *http.Request) {
	w2, _, ok := s.platformWebhook(w, r)
	if !ok {
		return
	}
	deliveryID, ok := pathInt64(w, r, "deliveryId")
	if !ok {
		return
	}
	s.retryDelivery(w, r, w2.ID, deliveryID)
}

func (s *Server) platformListWebhookDeliveries(w http.ResponseWriter, r *http.Request) {
	w2, _, ok := s.platformWebhook(w, r)
	if !ok {
		return
	}
	limit, _ := pagination(r)
	items, err := s.store.ListWebhookDeliveries(r.Context(), w2.ID, r.URL.Query().Get("status"), limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeItems(w, items, len(items))
}

// sendWebhookTest lets both handlers share the test logic.
func sendWebhookTest(w http.ResponseWriter, r *http.Request, s *Server, id uuid.UUID) {
	w2, secret, err := s.store.GetWebhook(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	env := webhook.Envelope{
		ID:         uuid.NewString(),
		Type:       "WEBHOOK_TEST",
		OccurredAt: time.Now().UTC(),
		Aggregate:  webhook.Aggregate{Type: "WEBHOOK", ID: w2.ID.String()},
		Data:       map[string]any{"message": "test delivery from IAM"},
	}
	if w2.PlatformID != nil {
		pid := w2.PlatformID.String()
		env.PlatformID = &pid
	}
	res, sendErr := webhook.NewClient(10*time.Second).Send(r.Context(), w2.URL, secret, env)
	out := map[string]any{"ok": sendErr == nil, "status": res.Status, "duration_ms": res.Duration.Milliseconds()}
	if sendErr != nil {
		out["error"] = sendErr.Error()
	}
	writeJSON(w, http.StatusOK, out)
}
