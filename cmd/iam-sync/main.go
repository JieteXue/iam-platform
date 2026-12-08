// Command iam-sync rebuilds the OpenFGA relation projection from IAM PostgreSQL.
//
// By default it prints the tuples (dry run). Pass -write to send them to OpenFGA.
package main

import (
	"context"
	"flag"
	"log"

	"github.com/JieteXue/iam-platform/internal/app"
)

func main() {
	write := flag.Bool("write", false, "write tuples to OpenFGA instead of printing them")
	flag.Parse()

	if err := app.RunSync(context.Background(), *write); err != nil {
		log.Fatal(err)
	}
}
