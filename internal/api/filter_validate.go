package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/groups"
	"github.com/JieteXue/iam-platform/internal/platform/errs"
)

var errFilterForbidden = errors.New("platform filter is outside your platform")

func (s *Server) filterError(w http.ResponseWriter, err error) {
	if kind, ok := errs.KindOf(err); ok && kind == errs.Forbidden {
		writeError(w, http.StatusForbidden, "forbidden", err.Error())
		return
	}
	if errors.Is(err, errFilterForbidden) {
		writeError(w, http.StatusForbidden, "forbidden", err.Error())
		return
	}
	writeError(w, http.StatusUnprocessableEntity, "validation_failed", err.Error())
}

// scopedFilter applies the shape check and then, for a platform administrator,
// proves every id the filter references is inside that platform (or a public
// global group). Without this a platform filter could enumerate another
// platform's members through a legacy field or an in_group rule.
func (s *Server) scopedFilter(r *http.Request, raw json.RawMessage, platformScope *uuid.UUID) error {
	if err := groups.ValidateFilter(raw, platformScope); err != nil {
		return err
	}
	if platformScope == nil || len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if !filterHasConstraint(raw) {
		// An empty filter means "everyone", which is a platform-scoped directory
		// dump: require at least one constraint.
		return fmt.Errorf("a platform filter needs at least one rule")
	}
	refs, err := filterReferences(raw)
	if err != nil {
		return err
	}
	ctx := r.Context()
	if refs.platformID != nil && *refs.platformID != *platformScope {
		return errFilterForbidden
	}
	if refs.roleID != nil {
		role, err := s.store.GetRole(ctx, *refs.roleID)
		if err != nil || role.PlatformID != *platformScope {
			return errFilterForbidden
		}
	}
	for _, groupID := range refs.groupIDs {
		ok, err := s.store.GroupVisibleInScope(ctx, groupID, *platformScope)
		if err != nil {
			return err
		}
		if !ok {
			return errFilterForbidden
		}
	}
	return nil
}

// filterHasConstraint reports whether the filter actually narrows the
// directory. Empty legacy objects and empty rule trees would otherwise match
// every active account, which a platform administrator must not be able to
// request. Fields the SQL evaluator ignores do not count as constraints.
func filterHasConstraint(raw json.RawMessage) bool {
	if len(raw) == 0 || string(raw) == "null" {
		return false
	}
	var root any
	if err := json.Unmarshal(raw, &root); err != nil {
		return false
	}
	obj, ok := root.(map[string]any)
	if !ok {
		return false
	}
	if _, isTree := obj["rules"]; !isTree {
		for _, key := range []string{"q", "employee_id_prefix", "employee_id_from", "employee_id_to", "source_group_id", "platform_id"} {
			if v, _ := obj[key].(string); strings.TrimSpace(v) != "" {
				return true
			}
		}
		return false
	}
	return filterTreeHasLeaf(obj)
}

func filterTreeHasLeaf(node map[string]any) bool {
	rulesAny, isTree := node["rules"]
	if !isTree {
		return true // a leaf rule
	}
	rules, ok := rulesAny.([]any)
	if !ok {
		return false
	}
	for _, r := range rules {
		child, ok := r.(map[string]any)
		if !ok {
			continue
		}
		if filterTreeHasLeaf(child) {
			return true
		}
	}
	return false
}

type filterRefs struct {
	platformID *uuid.UUID
	roleID     *uuid.UUID
	groupIDs   []uuid.UUID
}

func (f filterRefs) empty() bool {
	return f.platformID == nil && f.roleID == nil && len(f.groupIDs) == 0
}

// filterReferences collects ids from both filter shapes.
func filterReferences(raw json.RawMessage) (filterRefs, error) {
	var refs filterRefs
	if len(raw) == 0 || string(raw) == "null" {
		return refs, nil
	}
	var root any
	if err := json.Unmarshal(raw, &root); err != nil {
		return refs, fmt.Errorf("filter is not valid JSON")
	}
	obj, ok := root.(map[string]any)
	if !ok {
		return refs, fmt.Errorf("filter must be an object")
	}
	if _, isTree := obj["rules"]; !isTree {
		// Legacy flat filter.
		for key, target := range map[string]**uuid.UUID{
			"platform_id": &refs.platformID,
		} {
			if v, _ := obj[key].(string); v != "" {
				id, err := uuid.Parse(v)
				if err != nil {
					return refs, fmt.Errorf("%s needs a valid id", key)
				}
				*target = &id
			}
		}
		if v, _ := obj["source_group_id"].(string); v != "" {
			id, err := uuid.Parse(v)
			if err != nil {
				return refs, fmt.Errorf("source_group_id needs a valid id")
			}
			refs.groupIDs = append(refs.groupIDs, id)
		}
		return refs, nil
	}
	var walk func(node map[string]any) error
	walk = func(node map[string]any) error {
		rules, ok := node["rules"].([]any)
		if !ok {
			return nil
		}
		for _, r := range rules {
			child, ok := r.(map[string]any)
			if !ok {
				continue
			}
			if _, nested := child["rules"]; nested {
				if err := walk(child); err != nil {
					return err
				}
				continue
			}
			field, _ := child["field"].(string)
			val, _ := child["value"].(string)
			if val == "" {
				continue
			}
			id, err := uuid.Parse(val)
			if err != nil {
				continue // shape validation reports this
			}
			switch field {
			case "platform_id":
				refs.platformID = &id
			case "in_group":
				refs.groupIDs = append(refs.groupIDs, id)
			case "has_role":
				refs.roleID = &id
			}
		}
		return nil
	}
	if err := walk(obj); err != nil {
		return refs, err
	}
	return refs, nil
}
