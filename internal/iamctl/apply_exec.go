package iamctl

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

func (a *Applier) ensureOwners(ctx context.Context, pid string, spec PlatformSpec, dryRun bool, steps *[]Step) error {
	raw, err := a.getRaw(ctx, "platform.owner.list", map[string]string{"id": pid})
	if err != nil {
		return err
	}
	var owners struct {
		Items []struct {
			UserID   string `json:"user_id"`
			Username string `json:"username"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &owners); err != nil {
		return err
	}
	haveUsername := map[string]bool{}
	for _, o := range owners.Items {
		haveUsername[strings.ToLower(o.Username)] = true
	}
	for _, name := range spec.Owners {
		if haveUsername[strings.ToLower(name)] {
			*steps = append(*steps, Step{Op: "ok", Kind: "owner", Ref: name})
			continue
		}
		uid, err := a.userID(ctx, name)
		if err != nil {
			return err
		}
		*steps = append(*steps, Step{Op: "create", Kind: "owner", Ref: name})
		if dryRun {
			continue
		}
		if _, err := a.do(ctx, "platform.owner.add", map[string]string{"id": pid}, map[string]any{"user_id": uid}); err != nil {
			return err
		}
	}
	return nil
}

func (a *Applier) ensurePermissions(ctx context.Context, pid string, spec PlatformSpec, dryRun bool, steps *[]Step) (map[string]string, error) {
	ids := map[string]string{}
	if pid != "" {
		existing, err := a.list(ctx, "permission.list", map[string]string{"id": pid})
		if err != nil {
			return ids, err
		}
		for _, p := range existing {
			ids[p.Code] = p.ID
		}
	}
	for _, perm := range spec.Permissions {
		if id, ok := ids[perm.Code]; ok {
			*steps = append(*steps, Step{Op: "ok", Kind: "permission", Ref: perm.Code})
			_ = id
			continue
		}
		*steps = append(*steps, Step{Op: "create", Kind: "permission", Ref: perm.Code})
		if dryRun {
			continue
		}
		res, err := a.do(ctx, "permission.create", map[string]string{"id": pid}, map[string]any{
			"code": perm.Code, "name": perm.Name, "resource_type": perm.ResourceType, "action": perm.Action,
		})
		if err != nil {
			return ids, err
		}
		var created idCode
		if err := json.Unmarshal(res.Body, &created); err != nil || created.ID == "" {
			return ids, fmt.Errorf("permission.create returned no id for %s", perm.Code)
		}
		ids[perm.Code] = created.ID
	}
	return ids, nil
}

func (a *Applier) ensureRoles(ctx context.Context, pid string, spec PlatformSpec, permissionIDs map[string]string, dryRun bool, steps *[]Step) (map[string]string, error) {
	ids := map[string]string{}
	if pid != "" {
		existing, err := a.list(ctx, "role.list", map[string]string{"id": pid})
		if err != nil {
			return ids, err
		}
		for _, r := range existing {
			ids[r.Code] = r.ID
		}
	}
	for _, role := range spec.Roles {
		roleID, exists := ids[role.Code]
		if !exists {
			*steps = append(*steps, Step{Op: "create", Kind: "role", Ref: role.Code,
				Detail: fmt.Sprintf("%d permission(s)", len(role.Permissions))})
			if !dryRun {
				res, err := a.do(ctx, "role.create", map[string]string{"id": pid}, map[string]any{"code": role.Code, "name": role.Name})
				if err != nil {
					return ids, err
				}
				var created idCode
				if err := json.Unmarshal(res.Body, &created); err != nil || created.ID == "" {
					return ids, fmt.Errorf("role.create returned no id for %s", role.Code)
				}
				roleID = created.ID
				ids[role.Code] = roleID
			}
		} else {
			*steps = append(*steps, Step{Op: "ok", Kind: "role", Ref: role.Code})
		}
		if len(role.Permissions) == 0 || roleID == "" || dryRun {
			continue
		}
		current, err := a.list(ctx, "role.permissions.get", map[string]string{"id": roleID})
		if err != nil {
			return ids, err
		}
		have := map[string]bool{}
		desired := make([]string, 0, len(current)+len(role.Permissions))
		for _, p := range current {
			have[p.Code] = true
			desired = append(desired, p.ID)
		}
		added := 0
		for _, code := range role.Permissions {
			if have[code] {
				continue
			}
			id, ok := permissionIDs[code]
			if !ok {
				return ids, fmt.Errorf("role %s: permission %s has no id (create it first)", role.Code, code)
			}
			desired = append(desired, id)
			added++
		}
		if added > 0 {
			*steps = append(*steps, Step{Op: "update", Kind: "role-permissions", Ref: role.Code,
				Detail: fmt.Sprintf("+%d permission(s)", added)})
			if _, err := a.do(ctx, "role.permissions.set", map[string]string{"id": roleID}, map[string]any{"permission_ids": desired}); err != nil {
				return ids, err
			}
		}
	}
	return ids, nil
}

func (a *Applier) ensureResources(ctx context.Context, pid string, spec PlatformSpec, dryRun bool, steps *[]Step) error {
	existing := map[string]bool{}
	if pid != "" {
		items, err := a.list(ctx, "resource.list", map[string]string{"id": pid})
		if err != nil {
			return err
		}
		for _, r := range items {
			existing[r.Code] = true
		}
	}
	for _, res := range spec.Resources {
		if existing[res.Code] {
			*steps = append(*steps, Step{Op: "ok", Kind: "resource", Ref: res.Code})
			continue
		}
		*steps = append(*steps, Step{Op: "create", Kind: "resource", Ref: res.Code})
		if dryRun {
			continue
		}
		if _, err := a.do(ctx, "resource.create", map[string]string{"id": pid}, map[string]any{
			"resource_type": res.ResourceType, "code": res.Code, "name": res.Name,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (a *Applier) ensureGroups(ctx context.Context, pid string, spec PlatformSpec, roleIDs map[string]string, dryRun bool, steps *[]Step) error {
	existing := map[string]idCode{}
	if pid != "" {
		items, err := a.list(ctx, "group.list", map[string]string{"platformId": pid, "_limit": "200"})
		if err != nil {
			return err
		}
		for _, g := range items {
			existing[g.Code] = g
		}
	}
	bindings, err := a.listBindings(ctx, pid)
	if err != nil && pid != "" {
		return err
	}

	for _, g := range spec.Groups {
		group, exists := existing[g.Code]
		if !exists {
			*steps = append(*steps, Step{Op: "create", Kind: "group", Ref: g.Code})
			if dryRun {
				continue
			}
			body := map[string]any{"code": g.Code, "name": g.Name}
			res, err := a.do(ctx, "pa.group.create", map[string]string{"platformId": pid}, body)
			if err != nil {
				return err
			}
			var created idCode
			if err := json.Unmarshal(res.Body, &created); err != nil || created.ID == "" {
				return fmt.Errorf("pa.group.create returned no id for %s", g.Code)
			}
			group = created
			existing[g.Code] = created
		} else {
			*steps = append(*steps, Step{Op: "ok", Kind: "group", Ref: g.Code})
		}

		// members
		if len(g.Members) > 0 {
			if dryRun && group.ID == "" {
				*steps = append(*steps, Step{Op: "create", Kind: "member", Ref: fmt.Sprintf("%d member(s) -> %s", len(g.Members), g.Code)})
			} else {
				have, err := a.memberUsernames(ctx, pid, group.ID)
				if err != nil {
					return err
				}
				for _, name := range g.Members {
					if have[strings.ToLower(name)] {
						*steps = append(*steps, Step{Op: "ok", Kind: "member", Ref: name + " -> " + g.Code})
						continue
					}
					uid, err := a.userID(ctx, name)
					if err != nil {
						return err
					}
					*steps = append(*steps, Step{Op: "create", Kind: "member", Ref: name + " -> " + g.Code})
					if dryRun {
						continue
					}
					if _, err := a.do(ctx, "pa.group.member.add", map[string]string{"platformId": pid, "groupId": group.ID}, map[string]any{"user_id": uid}); err != nil {
						return err
					}
				}
			}
		}

		// role bindings (GLOBAL scope)
		for _, roleCode := range g.Roles {
			roleID, ok := roleIDs[roleCode]
			if !ok {
				return fmt.Errorf("group %s: role %s has no id (create it first)", g.Code, roleCode)
			}
			if bindings[group.ID+"|"+roleID] {
				*steps = append(*steps, Step{Op: "ok", Kind: "binding", Ref: g.Code + " -> " + roleCode})
				continue
			}
			*steps = append(*steps, Step{Op: "create", Kind: "binding", Ref: g.Code + " -> " + roleCode})
			if dryRun {
				continue
			}
			if _, err := a.do(ctx, "pa.binding.create", map[string]string{"platformId": pid}, map[string]any{
				"group_id": group.ID, "role_id": roleID, "scope_type": "GLOBAL",
			}); err != nil {
				return err
			}
			bindings[group.ID+"|"+roleID] = true
		}
	}
	return nil
}

func (a *Applier) listBindings(ctx context.Context, pid string) (map[string]bool, error) {
	out := map[string]bool{}
	if pid == "" {
		return out, nil
	}
	raw, err := a.getRaw(ctx, "binding.list", map[string]string{"_platform_id": pid})
	if err != nil {
		return out, err
	}
	var resp struct {
		Items []struct {
			GroupID string `json:"group_id"`
			RoleID  string `json:"role_id"`
			Status  string `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return out, err
	}
	for _, b := range resp.Items {
		if b.Status == "active" {
			out[b.GroupID+"|"+b.RoleID] = true
		}
	}
	return out, nil
}

// userID resolves a username to the IAM user id (exact, case-insensitive).

func (a *Applier) list(ctx context.Context, id string, params map[string]string) ([]idCode, error) {
	raw, err := a.getRaw(ctx, id, params)
	if err != nil {
		return nil, err
	}
	var resp listResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("%s: decode: %w", id, err)
	}
	return resp.Items, nil
}

func (a *Applier) getRaw(ctx context.Context, id string, params map[string]string) (json.RawMessage, error) {
	cmd, err := a.Cat.Get(id)
	if err != nil {
		return nil, err
	}
	pathParams, query := splitQueryParams(params)
	if query != "" {
		cmd.Path += "?" + query
	}
	res, err := a.API.Execute(ctx, cmd, pathParams, nil, "", true)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", id, err)
	}
	return res.Body, nil
}

func (a *Applier) do(ctx context.Context, id string, params map[string]string, body any) (Result, error) {
	cmd, err := a.Cat.Get(id)
	if err != nil {
		return Result{}, err
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return Result{}, err
	}
	return a.API.Execute(ctx, cmd, params, nil, string(raw), true)
}

// splitQueryParams moves "_name" entries into a query string, e.g.
// {"platformId": pid, "_limit": "200"} -> path params + "limit=200".

// splitQueryParams moves "_name" entries into a query string, e.g.
// {"platformId": pid, "_limit": "200"} -> path params + "limit=200".
func splitQueryParams(params map[string]string) (map[string]string, string) {
	pathParams := make(map[string]string, len(params))
	query := make([]string, 0, 2)
	for k, v := range params {
		if strings.HasPrefix(k, "_") {
			query = append(query, strings.TrimPrefix(k, "_")+"="+url.QueryEscape(v))
			continue
		}
		pathParams[k] = v
	}
	return pathParams, strings.Join(query, "&")
}

// memberUsernames reads a group roster and returns lower-cased usernames.

// memberUsernames reads a group roster and returns lower-cased usernames.
func (a *Applier) memberUsernames(ctx context.Context, pid, groupID string) (map[string]bool, error) {
	raw, err := a.getRaw(ctx, "group.members.list", map[string]string{
		"platformId": pid, "groupId": groupID, "_limit": "200",
	})
	if err != nil {
		return nil, err
	}
	var resp struct {
		Items []struct {
			Username string `json:"username"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(resp.Items))
	for _, m := range resp.Items {
		out[strings.ToLower(m.Username)] = true
	}
	return out, nil
}
