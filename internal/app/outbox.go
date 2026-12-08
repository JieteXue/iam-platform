package app

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/JieteXue/iam-platform/internal/openfga"
	"github.com/JieteXue/iam-platform/internal/outbox"
	"github.com/JieteXue/iam-platform/internal/store"
)

// RunOutbox projects IAM authorization changes into OpenFGA until ctx is
// cancelled. With once it processes a single batch and returns.
func RunOutbox(ctx context.Context, once bool) error {
	apiURL := envStr("OPENFGA_API_URL", "http://127.0.0.1:18082")
	storeID := os.Getenv("OPENFGA_STORE_ID")
	modelID := os.Getenv("OPENFGA_MODEL_ID")
	if storeID == "" || modelID == "" {
		return fmt.Errorf("OPENFGA_STORE_ID and OPENFGA_MODEL_ID are required")
	}
	batch := envIntOr("OUTBOX_BATCH", 20)
	interval := envDurationOr("OUTBOX_POLL_INTERVAL", 2*time.Second)

	rt, err := Load(ctx)
	if err != nil {
		return err
	}
	defer rt.Store.Close()
	st := rt.Store
	if err := st.Migrate(ctx); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	client := openfga.New(apiURL, storeID, modelID, nil)
	projector := outbox.NewProjector(st)
	log.Printf("iam-outbox started: api=%s store=%s model=%s batch=%d interval=%s", apiURL, storeID, modelID, batch, interval)

	for {
		processed, err := outboxPass(ctx, st, projector, client, batch)
		if err != nil {
			log.Printf("outbox batch error: %v", err)
		}
		if once {
			return nil
		}
		if processed == 0 {
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(interval):
			}
		}
	}
}

func outboxPass(ctx context.Context, st *store.Store, projector *outbox.Projector, client *openfga.Client, batch int) (int, error) {
	events, err := st.ClaimOutboxEvents(ctx, batch)
	if err != nil {
		return 0, err
	}
	for _, event := range events {
		change, handled, err := projector.Project(ctx, event)
		if err != nil {
			_ = st.MarkOutboxFailed(ctx, event.ID, err)
			log.Printf("event %d %s projection failed: %v", event.ID, event.EventType, err)
			continue
		}
		if !handled {
			_ = st.MarkOutboxDone(ctx, event.ID)
			continue
		}
		if len(change.Writes) > 0 || len(change.Deletes) > 0 {
			if err := client.Write(ctx, change.Writes, change.Deletes); err != nil {
				_ = st.MarkOutboxFailed(ctx, event.ID, err)
				log.Printf("event %d %s openfga write failed: %v", event.ID, event.EventType, err)
				continue
			}
		}
		if err := st.MarkOutboxDone(ctx, event.ID); err != nil {
			log.Printf("event %d mark done failed: %v", event.ID, err)
		}
	}
	return len(events), nil
}

// envStr returns the environment value or def when it is unset/empty.
func envStr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// envIntOr returns a positive integer from the environment or def.
func envIntOr(key string, def int) int {
	v, err := strconv.Atoi(os.Getenv(key))
	if err != nil || v <= 0 {
		return def
	}
	return v
}

// envDurationOr returns a positive duration from the environment or def.
func envDurationOr(key string, def time.Duration) time.Duration {
	v, err := time.ParseDuration(os.Getenv(key))
	if err != nil || v <= 0 {
		return def
	}
	return v
}
