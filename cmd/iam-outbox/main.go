// Command iam-outbox projects IAM authorization changes into OpenFGA.
//
// It is intentionally decoupled from the online authorization path: if OpenFGA
// is unavailable, IAM keeps serving from PostgreSQL and the outbox retries.
package main

import (
	"context"
	"flag"
	"log"

	"github.com/JieteXue/iam-platform/internal/app"
)

func main() {
	once := flag.Bool("once", false, "process one batch and exit")
	flag.Parse()

	ctx, stop := app.WithSignals(context.Background())
	defer stop()

	if err := app.RunOutbox(ctx, *once); err != nil {
		log.Fatal(err)
	}
}
