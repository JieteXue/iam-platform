// Field/operator rules for a member-filter tree. Checking the shape here keeps
// the HTTP layer to parsing and scope enforcement.
package groups

import (
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/platform/errs"
)

var filterFields = map[string]map[string]bool{
	"username":     textOps(true),
	"display_name": textOps(true),
	"email":        textOps(true),
	"employee_id":  withExtra(textOps(true), "between"),
	"status":       {"equals": true, "not_equals": true},
	"created_at":   {"before": true, "after": true, "between": true},
	"in_group":     {"is": true, "is_not": true},
	"in_platform":  {"is": true, "is_not": true},
	"has_role":     {"is": true, "is_not": true},
}

func textOps(withEmpty bool) map[string]bool {
	ops := map[string]bool{
		"contains": true, "not_contains": true, "equals": true, "not_equals": true,
		"starts_with": true, "ends_with": true, "in": true, "not_in": true,
	}
	if withEmpty {
		ops["is_empty"] = true
		ops["is_not_empty"] = true
	}
	return ops
}

func withExtra(base map[string]bool, extra ...string) map[string]bool {
	for _, e := range extra {
		base[e] = true
	}
	return base
}

const (
	maxFilterDepth = 6
	maxFilterRules = 60
)

// ValidateFilter checks a rule tree before it is stored or previewed. An
// empty/NULL value and a legacy flat filter are accepted as-is; only the tree
// form is validated. platformScope, when set, rejects an in_platform rule that
// points elsewhere.
func ValidateFilter(raw json.RawMessage, platformScope *uuid.UUID) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var node any
	if err := json.Unmarshal(raw, &node); err != nil {
		return invalid("filter is not valid JSON")
	}
	obj, ok := node.(map[string]any)
	if !ok {
		return invalid("filter must be an object")
	}
	if _, isTree := obj["rules"]; !isTree {
		return nil // legacy flat filter: accepted as-is
	}
	count := 0
	return validateNode(obj, 1, &count, platformScope)
}

func invalid(msg string) error { return errs.New(errs.Invalid, "validation_failed", msg) }

func validateNode(node map[string]any, depth int, count *int, scope *uuid.UUID) error {
	if depth > maxFilterDepth {
		return invalid(fmt.Sprintf("filter is nested too deeply (max %d)", maxFilterDepth))
	}
	if rulesAny, ok := node["rules"]; ok {
		rules, ok := rulesAny.([]any)
		if !ok {
			return invalid("filter group rules must be a list")
		}
		if comb, _ := node["combinator"].(string); comb != "" && comb != "and" && comb != "or" {
			return invalid(fmt.Sprintf("unknown combinator %q", comb))
		}
		for _, r := range rules {
			child, ok := r.(map[string]any)
			if !ok {
				return invalid("each filter rule must be an object")
			}
			if err := validateNode(child, depth+1, count, scope); err != nil {
				return err
			}
		}
		return nil
	}
	*count = *count + 1
	if *count > maxFilterRules {
		return invalid(fmt.Sprintf("filter has too many rules (max %d)", maxFilterRules))
	}
	field, _ := node["field"].(string)
	op, _ := node["operator"].(string)
	ops, ok := filterFields[field]
	if !ok {
		return invalid(fmt.Sprintf("unknown filter field %q", field))
	}
	if !ops[op] {
		return invalid(fmt.Sprintf("operator %q is not valid for %s", op, field))
	}
	switch field {
	case "in_group", "in_platform", "has_role":
		val, _ := node["value"].(string)
		id, err := uuid.Parse(val)
		if err != nil {
			return invalid(fmt.Sprintf("%s needs a valid id", field))
		}
		if field == "in_platform" && scope != nil && id != *scope {
			return outOfScope()
		}
	case "created_at":
		if _, ok := node["value"].(string); !ok {
			return invalid("created_at needs a date")
		}
	}
	return nil
}

func outOfScope() error {
	return errs.New(errs.Forbidden, "forbidden", "platform filter is outside your platform")
}
