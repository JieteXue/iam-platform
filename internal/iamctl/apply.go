package iamctl

import (
	"context"
)

// Requester executes catalog commands (implemented by *Client).
type Requester interface {
	Execute(ctx context.Context, cmd Command, params map[string]string, sets []string, rawBody string, allowPlaceholders bool) (Result, error)
}

// Step is one planned or executed change.

// Step is one planned or executed change.
type Step struct {
	Op     string `json:"op"`   // create | update | ok | skip
	Kind   string `json:"kind"` // platform | owner | permission | role | ...
	Ref    string `json:"ref"`
	Detail string `json:"detail,omitempty"`
}

// Applier applies a manifest idempotently through the command catalog.

// Applier applies a manifest idempotently through the command catalog.
type Applier struct {
	API Requester
	Cat *Catalog
}

type idCode struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

type listResponse struct {
	Items []idCode `json:"items"`
}

// Apply walks the manifest, creating what is missing. With dryRun it performs
// only reads and reports what would change.

// Apply walks the manifest, creating what is missing. With dryRun it performs
// only reads and reports what would change.
func (a *Applier) Apply(ctx context.Context, m Manifest, dryRun bool) ([]Step, error) {
	var steps []Step
	for _, spec := range m.Platforms {
		s, err := a.applyPlatform(ctx, spec, dryRun)
		steps = append(steps, s...)
		if err != nil {
			return steps, err
		}
	}
	return steps, nil
}
