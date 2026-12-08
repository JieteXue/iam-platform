package app

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/JieteXue/iam-platform/internal/store"
	"github.com/JieteXue/iam-platform/internal/webhook"
)

// RunWebhook turns outbox events into webhook deliveries until ctx is cancelled.
func RunWebhook(ctx context.Context) error {
	interval := webhookEnvDuration("WEBHOOK_POLL_INTERVAL", 5*time.Second)
	batch := webhookEnvInt("WEBHOOK_BATCH", 100)
	concurrency := webhookEnvInt("WEBHOOK_CONCURRENCY", 4)
	timeout := webhookEnvDuration("WEBHOOK_TIMEOUT", 10*time.Second)

	rt, err := Load(ctx)
	if err != nil {
		return err
	}
	defer rt.Store.Close()
	st := rt.Store

	client := webhook.NewClient(timeout)
	log.Printf("iam-webhook started (interval=%s batch=%d concurrency=%d)", interval, batch, concurrency)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		webhookPass(ctx, st, client, batch, concurrency)
		select {
		case <-ctx.Done():
			log.Printf("iam-webhook stopped")
			return nil
		case <-ticker.C:
		}
	}
}

func webhookPass(ctx context.Context, st *store.Store, client *webhook.Client, batch, concurrency int) {
	inserted, _, err := st.EnqueueWebhookDeliveries(ctx, batch)
	if err != nil {
		log.Printf("enqueue: %v", err)
		return
	}
	if inserted > 0 {
		log.Printf("enqueued %d delivery(ies)", inserted)
	}

	jobs, err := st.ClaimWebhookDeliveries(ctx, concurrency*4)
	if err != nil {
		log.Printf("claim: %v", err)
		return
	}
	if len(jobs) == 0 {
		return
	}

	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	for _, job := range jobs {
		wg.Add(1)
		go func(job store.WebhookJob) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			webhookDeliver(ctx, st, client, job)
		}(job)
	}
	wg.Wait()
}

func webhookDeliver(ctx context.Context, st *store.Store, client *webhook.Client, job store.WebhookJob) {
	var env webhook.Envelope
	env.ID = strconv.FormatInt(job.EventID, 10)
	env.Type = job.EventType
	env.OccurredAt = time.Now().UTC()
	env.Data = map[string]any{}
	if err := decodeWebhookPayload(job.Payload, &env); err != nil {
		_ = st.CompleteWebhookDelivery(ctx, job, false, 0, "invalid payload: "+err.Error(), 0)
		log.Printf("delivery %d: bad payload: %v", job.DeliveryID, err)
		return
	}

	sendCtx, cancel := context.WithTimeout(ctx, client.Timeout)
	defer cancel()
	res, err := client.Send(sendCtx, job.URL, job.Secret, env)
	if err != nil {
		_ = st.CompleteWebhookDelivery(ctx, job, false, res.Status, err.Error(), 0)
		log.Printf("delivery %d (%s -> %s) attempt %d failed: %v", job.DeliveryID, job.EventType, job.URL, job.Attempts+1, err)
		return
	}
	_ = st.CompleteWebhookDelivery(ctx, job, true, res.Status, "", 0)
	log.Printf("delivery %d (%s -> %s) ok in %s", job.DeliveryID, job.EventType, job.URL, res.Duration.Round(time.Millisecond))
}

func decodeWebhookPayload(raw []byte, env *webhook.Envelope) error {
	var doc struct {
		ID         string            `json:"id"`
		Type       string            `json:"type"`
		OccurredAt time.Time         `json:"occurred_at"`
		PlatformID *string           `json:"platform_id"`
		Aggregate  webhook.Aggregate `json:"aggregate"`
		Data       map[string]any    `json:"data"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return err
	}
	env.ID = doc.ID
	env.Type = doc.Type
	env.OccurredAt = doc.OccurredAt
	env.PlatformID = doc.PlatformID
	env.Aggregate = doc.Aggregate
	env.Data = doc.Data
	return nil
}

func webhookEnvInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return def
}

func webhookEnvDuration(key string, def time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			return d
		}
	}
	return def
}
