package access

import (
	"strings"
	"testing"

	"github.com/JieteXue/iam-platform/internal/platform/errs"
)

func TestValidateCode(t *testing.T) {
	good := []string{"a", "calendar.edit", "role-1", "res_2", strings.Repeat("a", 64)}
	for _, c := range good {
		if err := ValidateCode("role code", c); err != nil {
			t.Fatalf("%q rejected: %v", c, err)
		}
	}
	bad := []string{"", "Upper", "with space", "-lead", "a/b", strings.Repeat("a", 65), "\xff"}
	for _, c := range bad {
		err := ValidateCode("role code", c)
		if err == nil {
			t.Fatalf("%q accepted", c)
		}
		if kind, ok := errs.KindOf(err); !ok || kind != errs.Invalid {
			t.Fatalf("%q: kind = %v (%v)", c, kind, ok)
		}
		if !strings.Contains(err.Error(), "role code") {
			t.Fatalf("%q: message lost the field: %v", c, err)
		}
	}
}
