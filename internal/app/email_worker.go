package app

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/JieteXue/iam-platform/internal/metrics"
	"github.com/JieteXue/iam-platform/internal/notify"
	"github.com/JieteXue/iam-platform/internal/store"
)

// emailBackoff is the retry schedule for a queued message; the last entry is
// reused until EMAIL_MAX_ATTEMPTS is exhausted.
var emailBackoff = []time.Duration{30 * time.Second, 2 * time.Minute, 10 * time.Minute, 30 * time.Minute, 2 * time.Hour}

// RunEmailWorker drains iam_email_job until ctx is cancelled. Delivery is
// at-least-once: a job is only marked sent after SMTP accepted the message.
func RunEmailWorker(ctx context.Context) error {
	interval := 5 * time.Second
	batch := 20
	maxAttempts := 5
	var cfgStore *store.Store
	rt, err := Load(ctx)
	if err != nil {
		return err
	}
	defer rt.Store.Close()
	if rt.Config.EmailWorkerInterval > 0 {
		interval = rt.Config.EmailWorkerInterval
	}
	if rt.Config.EmailWorkerBatch > 0 {
		batch = rt.Config.EmailWorkerBatch
	}
	if rt.Config.EmailMaxAttempts > 0 {
		maxAttempts = rt.Config.EmailMaxAttempts
	}
	cfgStore = rt.Store

	// The worker increments the delivery counters, so it has to expose them
	// itself; the API only exports the DB-derived queue gauge.
	go serveEmailMetrics(ctx, rt.Config.EmailMetricsAddr)

	log.Printf("iam-email started (interval=%s batch=%d max_attempts=%d)", interval, batch, maxAttempts)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		emailPass(ctx, rt, cfgStore, batch, maxAttempts)
		select {
		case <-ctx.Done():
			log.Printf("iam-email stopped")
			return nil
		case <-ticker.C:
		}
	}
}

func serveEmailMetrics(ctx context.Context, addr string) {
	if addr == "" {
		return
	}
	mux := http.NewServeMux()
	mux.Handle("/metrics", metrics.Handler())
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Printf("email worker: metrics listener: %v", err)
	}
}

func emailPass(ctx context.Context, rt *Runtime, st *store.Store, batch, maxAttempts int) {
	jobs, err := st.ClaimEmailJobs(ctx, batch)
	if err != nil {
		log.Printf("email worker: claim: %v", err)
		return
	}
	for _, job := range jobs {
		sender := EmailSenderFor(ctx, st, rt.Config, job.PlatformID)
		sendCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		sendErr := sender.Send(sendCtx, notify.Message{To: job.To, Subject: job.Subject, Text: job.Body, Kind: job.Kind})
		cancel()
		if sendErr == nil {
			if err := st.MarkEmailJobSent(ctx, job.ID); err != nil {
				log.Printf("email worker: mark sent %s: %v", job.ID, err)
			}
			metrics.ObserveEmailAttempt("sent")
			metrics.ObserveEmailSent(job.Kind)
			_ = st.RecordAudit(ctx, "system:iam-email", "EMAIL_SENT", "EMAIL_JOB", job.ID,
				map[string]any{"kind": job.Kind, "attempts": job.Attempts})
			continue
		}
		retryIn := emailBackoff[len(emailBackoff)-1]
		if job.Attempts-1 < len(emailBackoff)-1 {
			retryIn = emailBackoff[job.Attempts-1]
		}
		if err := st.MarkEmailJobFailed(ctx, job.ID, sendErr.Error(), retryIn, maxAttempts); err != nil {
			log.Printf("email worker: mark failed %s: %v", job.ID, err)
		}
		if job.Attempts >= maxAttempts {
			metrics.ObserveEmailAttempt("failed")
			_ = st.RecordAudit(ctx, "system:iam-email", "EMAIL_FAILED", "EMAIL_JOB", job.ID,
				map[string]any{"kind": job.Kind, "attempts": job.Attempts, "error": sendErr.Error()})
		} else {
			metrics.ObserveEmailAttempt("retry")
		}
		log.Printf("email worker: %s attempt %d/%d failed: %v (retry in %s)", job.ID, job.Attempts, maxAttempts, sendErr, retryIn)
	}
}
