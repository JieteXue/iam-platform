// Command iam-seed loads the demo dataset into an already migrated database.
package main

import (
	"context"
	"log"

	"github.com/JieteXue/iam-platform/database"
	"github.com/JieteXue/iam-platform/internal/config"
	"github.com/JieteXue/iam-platform/internal/store"
)

func main() {
	cfg := config.Load()
	ctx := context.Background()
	st, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		log.Fatalf("migrate: %v", err)
	}
	body, err := database.Seed.ReadFile("seed/0001_demo.sql")
	if err != nil {
		log.Fatalf("read seed: %v", err)
	}
	if err := st.Exec(ctx, string(body)); err != nil {
		log.Fatalf("seed: %v", err)
	}
	log.Printf("demo data loaded")
}
