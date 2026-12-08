// Command iam-reconcile verifies IAM's authorization projection in OpenFGA.
package main

import (
	"context"
	"flag"
	"log"

	"github.com/JieteXue/iam-platform/internal/app"
)

func main() {
	repair := flag.Bool("repair", false, "write missing tuples to OpenFGA")
	flag.Parse()

	if err := app.RunReconcile(context.Background(), *repair); err != nil {
		log.Fatal(err)
	}
}
