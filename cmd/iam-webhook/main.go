// Command iam-webhook turns outbox events into webhook deliveries and posts them
// to subscriber endpoints with HMAC signatures and retries.
package main

import (
	"context"
	"log"

	"github.com/JieteXue/iam-platform/internal/app"
)

func main() {
	ctx, stop := app.WithSignals(context.Background())
	defer stop()

	if err := app.RunWebhook(ctx); err != nil {
		log.Fatal(err)
	}
}
