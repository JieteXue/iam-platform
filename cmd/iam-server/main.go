// Command iam-server runs the IAM HTTP API.
package main

import (
	"context"
	"log"

	"github.com/JieteXue/iam-platform/internal/app"
)

func main() {
	ctx, stop := app.WithSignals(context.Background())
	defer stop()

	if err := app.RunServer(ctx); err != nil {
		log.Fatal(err)
	}
}
