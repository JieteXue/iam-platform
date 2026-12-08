package groups

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/platform/errs"
)

func raw(s string) json.RawMessage { return json.RawMessage(s) }

func TestValidateFilterAcceptsEmptyAndLegacy(t *testing.T) {
	for _, in := range []string{"", "null", `{"field":"username","operator":"contains","value":"a"}`} {
		if err := ValidateFilter(raw(in), nil); err != nil {
			t.Fatalf("%q rejected: %v", in, err)
		}
	}
}

func TestValidateFilterTree(t *testing.T) {
	good := `{"combinator":"and","rules":[{"field":"username","operator":"starts_with","value":"20"},{"rules":[{"field":"email","operator":"ends_with","value":"@example.edu"}]}]}`
	if err := ValidateFilter(raw(good), nil); err != nil {
		t.Fatalf("good tree rejected: %v", err)
	}
	cases := map[string]string{
		"not json":        `{`,
		"not an object":   `[]`,
		"unknown field":   `{"rules":[{"field":"nope","operator":"equals","value":"x"}]}`,
		"bad operator":    `{"rules":[{"field":"status","operator":"contains","value":"x"}]}`,
		"bad combinator":  `{"combinator":"xor","rules":[]}`,
		"rules not list":  `{"rules":{}}`,
		"rule not object": `{"rules":["x"]}`,
		"bad id":          `{"rules":[{"field":"in_group","operator":"is","value":"nope"}]}`,
		"bad date":        `{"rules":[{"field":"created_at","operator":"after","value":1}]}`,
	}
	for name, in := range cases {
		err := ValidateFilter(raw(in), nil)
		if err == nil {
			t.Fatalf("%s: accepted %s", name, in)
		}
		if kind, ok := errs.KindOf(err); !ok || kind != errs.Invalid {
			t.Fatalf("%s: kind = %v (%v)", name, kind, ok)
		}
	}
}

func TestValidateFilterScope(t *testing.T) {
	pid := uuid.New()
	other := uuid.New()
	inside := `{"rules":[{"field":"in_platform","operator":"is","value":"` + pid.String() + `"}]}`
	if err := ValidateFilter(raw(inside), &pid); err != nil {
		t.Fatalf("same platform rejected: %v", err)
	}
	outside := `{"rules":[{"field":"in_platform","operator":"is","value":"` + other.String() + `"}]}`
	err := ValidateFilter(raw(outside), &pid)
	if err == nil {
		t.Fatal("foreign platform accepted")
	}
	if kind, _ := errs.KindOf(err); kind != errs.Forbidden {
		t.Fatalf("kind = %v", kind)
	}
}

func TestValidateFilterLimits(t *testing.T) {
	deep := `{"rules":[{"rules":[{"rules":[{"rules":[{"rules":[{"rules":[{"field":"username","operator":"is_empty"}]}]}]}]}]}]}`
	if err := ValidateFilter(raw(deep), nil); err == nil || !strings.Contains(err.Error(), "nested too deeply") {
		t.Fatalf("depth limit not enforced: %v", err)
	}
}
