package cache

import (
	"context"
	"errors"
	"testing"
	"time"
)

// TestNoopIncrUnsupported pins the capability contract: the no-op store
// cannot count, so the rate limiter must fall back to its local bucket.
func TestNoopIncrUnsupported(t *testing.T) {
	if _, err := (Noop{}).Incr(context.Background(), "k", time.Minute); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("Noop.Incr err = %v, want ErrUnsupported", err)
	}
}
