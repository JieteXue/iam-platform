package errs

import (
	"errors"
	"fmt"
	"testing"
)

func TestWrapKeepsKindAndCause(t *testing.T) {
	base := errors.New("row is locked")
	err := Wrap(base, Conflict, "row_locked", "try again")
	if err == nil {
		t.Fatal("wrap of a non-nil error returned nil")
	}
	if kind, ok := KindOf(err); !ok || kind != Conflict {
		t.Fatalf("kind = %v (%v)", kind, ok)
	}
	if !errors.Is(err, base) {
		t.Fatal("cause is not reachable through errors.Is")
	}
	if got := err.Error(); got != "try again: row is locked" {
		t.Fatalf("message = %q", got)
	}
}

func TestWrapNilIsNil(t *testing.T) {
	if err := Wrap(nil, NotFound, "", ""); err != nil {
		t.Fatalf("want nil, got %v", err)
	}
}

func TestNestedKindSurvives(t *testing.T) {
	inner := New(Forbidden, "forbidden", "not yours")
	outer := fmt.Errorf("handler: %w", inner)
	if kind, ok := KindOf(outer); !ok || kind != Forbidden {
		t.Fatalf("kind = %v (%v)", kind, ok)
	}
	if e, ok := As(outer); !ok || e.Code != "forbidden" {
		t.Fatalf("code = %+v", e)
	}
}

func TestCodesAndNames(t *testing.T) {
	for _, tc := range []struct {
		kind Kind
		name string
	}{{Invalid, "invalid"}, {NotFound, "not_found"}, {Conflict, "conflict"}, {Forbidden, "forbidden"}, {Unauthorized, "unauthorized"}, {Unavailable, "unavailable"}, {Other, "internal"}} {
		if tc.kind.String() != tc.name {
			t.Fatalf("%v.String() = %q", tc.kind, tc.kind.String())
		}
	}
}
