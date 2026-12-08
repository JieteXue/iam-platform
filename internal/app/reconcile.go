package app

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/JieteXue/iam-platform/internal/openfga"
	"github.com/JieteXue/iam-platform/internal/reconcile"
)

// RunReconcile verifies IAM's authorization projection in OpenFGA and repairs
// it when repair is set.
func RunReconcile(ctx context.Context, repair bool) error {
	storeID := os.Getenv("OPENFGA_STORE_ID")
	modelID := os.Getenv("OPENFGA_MODEL_ID")
	if storeID == "" || modelID == "" {
		return fmt.Errorf("OPENFGA_STORE_ID and OPENFGA_MODEL_ID are required")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	rt, err := Load(ctx)
	if err != nil {
		return err
	}
	defer rt.Store.Close()

	exported, err := rt.Store.ExportTuples(ctx)
	if err != nil {
		return fmt.Errorf("export tuples: %w", err)
	}
	expected := make([]openfga.Tuple, 0, len(exported))
	for _, tuple := range exported {
		expected = append(expected, openfga.Tuple{User: tuple.User, Relation: tuple.Relation, Object: tuple.Object})
	}
	client := openfga.New(rt.Config.OpenFGAAPIURL, storeID, modelID, nil)
	missing, err := reconcile.Verify(ctx, client, expected)
	if err != nil {
		return fmt.Errorf("reconcile: %w", err)
	}
	log.Printf("expected=%d missing=%d", len(expected), len(missing))
	for _, tuple := range missing {
		log.Printf("missing: %s#%s@%s", tuple.Object, tuple.Relation, tuple.User)
	}
	if len(missing) == 0 {
		return nil
	}
	if !repair {
		return fmt.Errorf("projection is incomplete; pass -repair to write missing tuples")
	}
	if err := client.Write(ctx, missing, nil); err != nil {
		return fmt.Errorf("repair: %w", err)
	}
	log.Printf("repaired %d tuples", len(missing))
	return nil
}
