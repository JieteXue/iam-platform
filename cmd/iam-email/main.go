// Command iam-email delivers queued transactional emails with retries.
package main

import (
	"context"
	"log"

	"github.com/JieteXue/iam-platform/internal/app"
)

func main() {
	ctx, stop := app.WithSignals(context.Background())
	defer stop()
	if err := app.RunEmailWorker(ctx); err != nil {
		log.Fatal(err)
	}
}
