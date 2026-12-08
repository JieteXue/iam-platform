// Package reconcile verifies that IAM's expected relations exist in OpenFGA.
package reconcile

import (
	"context"

	"github.com/JieteXue/iam-platform/internal/openfga"
)

// Verify checks every expected tuple with OpenFGA Check and returns missing ones.
func Verify(ctx context.Context, client *openfga.Client, expected []openfga.Tuple) ([]openfga.Tuple, error) {
	missing := make([]openfga.Tuple, 0)
	for _, tuple := range expected {
		ok, err := client.Check(ctx, tuple.User, tuple.Relation, tuple.Object)
		if err != nil {
			return nil, err
		}
		if !ok {
			missing = append(missing, tuple)
		}
	}
	return missing, nil
}
