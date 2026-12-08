// Package iamctl turns the administrator command catalog into a small, safe CLI
// for automated operators.
package iamctl

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

//go:embed catalog.json
var embeddedCatalog []byte

// Command is one entry of the catalog.
type Command struct {
	ID       string         `json:"id"`
	Audience string         `json:"audience"` // global | platform | org | service
	Method   string         `json:"method"`
	Path     string         `json:"path"`
	Body     map[string]any `json:"body,omitempty"`
	Expect   []int          `json:"expect,omitempty"`
	Verify   string         `json:"verify,omitempty"`
	Note     string         `json:"note,omitempty"`
}

// Catalog is the machine-readable admin command list.
type Catalog struct {
	Version     int       `json:"version"`
	Description string    `json:"description"`
	Commands    []Command `json:"commands"`
}

// Load reads the catalog from path, or the embedded copy when path is empty.
func Load(path string) (*Catalog, error) {
	raw := embeddedCatalog
	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read catalog: %w", err)
		}
		raw = data
	}
	var c Catalog
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, fmt.Errorf("parse catalog: %w", err)
	}
	if err := c.validate(); err != nil {
		return nil, err
	}
	return &c, nil
}

func (c *Catalog) validate() error {
	seen := map[string]bool{}
	for _, cmd := range c.Commands {
		if cmd.ID == "" || cmd.Method == "" || cmd.Path == "" || cmd.Audience == "" {
			return fmt.Errorf("catalog: command with missing id/method/path/audience: %+v", cmd)
		}
		if seen[cmd.ID] {
			return fmt.Errorf("catalog: duplicate command id %q", cmd.ID)
		}
		seen[cmd.ID] = true
	}
	return nil
}

// Get finds a command by id.
func (c *Catalog) Get(id string) (Command, error) {
	for _, cmd := range c.Commands {
		if cmd.ID == id {
			return cmd, nil
		}
	}
	return Command{}, fmt.Errorf("unknown command %q (try `iamctl commands`)", id)
}

// Filter returns commands of one audience ("" = all), sorted by id.
func (c *Catalog) Filter(audience string) []Command {
	out := make([]Command, 0, len(c.Commands))
	for _, cmd := range c.Commands {
		if audience == "" || strings.EqualFold(cmd.Audience, audience) {
			out = append(out, cmd)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Audiences lists the distinct audiences in catalog order.
func (c *Catalog) Audiences() []string {
	seen := map[string]bool{}
	out := make([]string, 0, 4)
	for _, cmd := range c.Commands {
		if !seen[cmd.Audience] {
			seen[cmd.Audience] = true
			out = append(out, cmd.Audience)
		}
	}
	return out
}
