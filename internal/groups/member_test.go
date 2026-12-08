package groups

import (
	"errors"
	"testing"

	"github.com/JieteXue/iam-platform/internal/platform/errs"
)

func TestDecideMemberAdd(t *testing.T) {
	if _, err := DecideMemberAdd("pending", "active", false, false); !errors.Is(err, ErrUserInactive) {
		t.Fatalf("pending user: %v", err)
	}
	if _, err := DecideMemberAdd("active", "deleted", false, false); func() bool {
		k, ok := errs.KindOf(err)
		return !ok || k != errs.NotFound
	}() {
		t.Fatalf("deleted group: %v", err)
	}
	err := DecideMemberAddErr("active", "archived", false, false)
	if kind, ok := errs.KindOf(err); !ok || kind != errs.Invalid {
		t.Fatalf("inactive group: %v", err)
	}
	d, err := DecideMemberAdd("active", "active", false, true)
	if err != nil || d.Direct {
		t.Fatalf("inherited member: %+v %v", d, err)
	}
	d, err = DecideMemberAdd("active", "active", true, true)
	if err != nil || !d.Direct {
		t.Fatalf("direct row wins: %+v %v", d, err)
	}
	d, err = DecideMemberAdd("active", "active", false, false)
	if err != nil || !d.Direct {
		t.Fatalf("fresh member: %+v %v", d, err)
	}
}

func DecideMemberAddErr(userStatus, groupStatus string, direct, inherited bool) error {
	_, err := DecideMemberAdd(userStatus, groupStatus, direct, inherited)
	return err
}
