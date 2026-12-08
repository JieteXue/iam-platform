// Command iam-attr-sync rewrites the platform clients' attribute mappers so the
// Keycloak side matches the catalog and the platforms' declared attributes.
// It is idempotent and safe to run on every deploy.
//
//	sudo env $(cat /etc/iam/iam.env) /opt/iam/bin/iam-attr-sync --dry-run
package main

import (
	"context"
	"flag"
	"log"

	"github.com/JieteXue/iam-platform/internal/app"
)

func main() {
	dryRun := flag.Bool("dry-run", false, "print what would change without calling Keycloak")
	flag.Parse()

	if err := app.RunAttrSync(context.Background(), *dryRun); err != nil {
		log.Fatal(err)
	}
}
