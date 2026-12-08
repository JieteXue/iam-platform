package main

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/JieteXue/iam-platform/internal/iamctl"
)

type namedRef struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

// autoPlatform returns the single platform the caller administers, so an agent
// managing one platform does not have to repeat --platform.
func autoPlatform(ctx context.Context, client *iamctl.Client) (string, error) {
	var page struct {
		Items []namedRef `json:"items"`
	}
	if err := client.GetJSON(ctx, "/api/v1/me/platforms", &page); err != nil {
		return "", fmt.Errorf("list your platforms: %w", err)
	}
	switch len(page.Items) {
	case 0:
		return "", fmt.Errorf("you administer no platforms")
	case 1:
		return page.Items[0].ID, nil
	default:
		codes := make([]string, 0, len(page.Items))
		for _, p := range page.Items {
			codes = append(codes, p.Code)
		}
		return "", fmt.Errorf("you administer several platforms (%s); pass --platform <code>", strings.Join(codes, ", "))
	}
}

func matchRef(items []namedRef, ref string) string {
	for _, it := range items {
		if it.ID == ref || strings.EqualFold(it.Code, ref) || strings.EqualFold(it.Name, ref) {
			return it.ID
		}
	}
	return ""
}

// resolveGroup turns a group code/name/id into its UUID within the platform.
func resolveGroup(ctx context.Context, client *iamctl.Client, platformID, ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	var page struct {
		Items []namedRef `json:"items"`
	}
	path := "/api/v1/platform-admin/" + platformID + "/groups?limit=50&q=" + url.QueryEscape(ref)
	if err := client.GetJSON(ctx, path, &page); err != nil {
		return "", fmt.Errorf("list groups: %w", err)
	}
	if id := matchRef(page.Items, ref); id != "" {
		return id, nil
	}
	return "", fmt.Errorf("group %q not found in this platform", ref)
}

type userRef struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Email    string `json:"email"`
	Name     string `json:"display_name"`
}

// resolveUser turns a username/email/id into a user UUID within the platform.
func resolveUser(ctx context.Context, client *iamctl.Client, platformID, ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	var page struct {
		Items []userRef `json:"items"`
	}
	path := "/api/v1/platform-admin/" + platformID + "/users?limit=50&q=" + url.QueryEscape(ref)
	if err := client.GetJSON(ctx, path, &page); err != nil {
		return "", fmt.Errorf("search users: %w", err)
	}
	for _, u := range page.Items {
		if u.ID == ref || strings.EqualFold(u.Username, ref) || strings.EqualFold(u.Email, ref) {
			return u.ID, nil
		}
	}
	return "", fmt.Errorf("user %q not found in this platform", ref)
}
