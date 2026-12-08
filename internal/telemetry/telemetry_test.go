package telemetry

import (
	"context"
	"testing"
)

func TestSetupNoop(t *testing.T) {
	shutdown, err := Setup(context.Background(), "iam-test", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
}
