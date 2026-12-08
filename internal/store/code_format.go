package store

import (
	"fmt"

	"github.com/JieteXue/iam-platform/internal/access"
	"github.com/JieteXue/iam-platform/internal/platform/errs"
)

// validateCode keeps the store's sentinel error while the rule lives in the
// access package (shared with tooling that validates before a round trip).
func validateCode(field, code string) error {
	if err := access.ValidateCode(field, code); err != nil {
		if kind, _ := errs.KindOf(err); kind == errs.Invalid {
			return fmt.Errorf("%w: %s", ErrValidation, err.Error())
		}
		return err
	}
	return nil
}
