package iamctl

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

func deferredSteps(spec PlatformSpec) []Step {
	out := make([]Step, 0, 4)
	if n := len(spec.Permissions); n > 0 {
		out = append(out, Step{Op: "create", Kind: "permission", Ref: fmt.Sprintf("%d permissions", n), Detail: "after platform creation"})
	}
	if n := len(spec.Roles); n > 0 {
		out = append(out, Step{Op: "create", Kind: "role", Ref: fmt.Sprintf("%d roles", n), Detail: "after platform creation"})
	}
	if n := len(spec.Resources); n > 0 {
		out = append(out, Step{Op: "create", Kind: "resource", Ref: fmt.Sprintf("%d resources", n), Detail: "after platform creation"})
	}
	if n := len(spec.Groups); n > 0 {
		out = append(out, Step{Op: "create", Kind: "group", Ref: fmt.Sprintf("%d groups", n), Detail: "after platform creation"})
	}
	return out
}

func (a *Applier) applyPlatform(ctx context.Context, spec PlatformSpec, dryRun bool) ([]Step, error) {
	var steps []Step
	platforms, err := a.list(ctx, "platform.list", nil)
	if err != nil {
		// Platform administrators may not read the global platform list; they
		// see their own platforms through /me/platforms instead.
		var statusErr *StatusError
		if errors.As(err, &statusErr) && (statusErr.Status == http.StatusForbidden || statusErr.Status == http.StatusUnauthorized) {
			platforms, err = a.list(ctx, "me.platforms", nil)
		}
		if err != nil {
			return steps, err
		}
	}
	var pid string
	for _, p := range platforms {
		if p.Code == spec.Code {
			pid = p.ID
		}
	}

	if pid == "" {
		if len(spec.Owners) == 0 {
			return steps, fmt.Errorf("platform %s: owners are required to create it", spec.Code)
		}
		ownerID, err := a.userID(ctx, spec.Owners[0])
		if err != nil {
			return steps, err
		}
		steps = append(steps, Step{Op: "create", Kind: "platform", Ref: spec.Code,
			Detail: "name=" + spec.Name + " owner=" + spec.Owners[0]})
		if dryRun {
			steps = append(steps, deferredSteps(spec)...)
			return steps, nil
		}
		res, err := a.do(ctx, "platform.create", nil, map[string]any{
			"code": spec.Code, "name": spec.Name, "owner_user_ids": []string{ownerID},
		})
		if err != nil {
			return steps, err
		}
		var created struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(res.Body, &created); err != nil || created.ID == "" {
			return steps, fmt.Errorf("platform.create returned no id")
		}
		pid = created.ID
	} else {
		steps = append(steps, Step{Op: "ok", Kind: "platform", Ref: spec.Code})
		if err := a.ensureOwners(ctx, pid, spec, dryRun, &steps); err != nil {
			return steps, err
		}
	}

	permissionIDs, err := a.ensurePermissions(ctx, pid, spec, dryRun, &steps)
	if err != nil {
		return steps, err
	}
	roleIDs, err := a.ensureRoles(ctx, pid, spec, permissionIDs, dryRun, &steps)
	if err != nil {
		return steps, err
	}
	if err := a.ensureResources(ctx, pid, spec, dryRun, &steps); err != nil {
		return steps, err
	}
	if err := a.ensureGroups(ctx, pid, spec, roleIDs, dryRun, &steps); err != nil {
		return steps, err
	}
	return steps, nil
}

// userID resolves a username to the IAM user id (exact, case-insensitive).
func (a *Applier) userID(ctx context.Context, username string) (string, error) {
	raw, err := a.getRaw(ctx, "user.search", map[string]string{"_q": username, "_limit": "50"})
	if err != nil {
		return "", err
	}
	var resp struct {
		Items []struct {
			ID       string `json:"id"`
			Username string `json:"username"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return "", err
	}
	for _, u := range resp.Items {
		if strings.EqualFold(u.Username, username) {
			return u.ID, nil
		}
	}
	return "", fmt.Errorf("user %q not found", username)
}
