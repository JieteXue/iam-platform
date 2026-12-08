package iamctl

import (
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// Manifest is a declarative description of platform configuration. It is the
// Casdoor "init data" idea adapted to IAM: keep platform/roles/permissions/
// groups in Git and apply them idempotently.
type Manifest struct {
	Platforms []PlatformSpec `yaml:"platforms" json:"platforms"`
}

type PlatformSpec struct {
	Code        string           `yaml:"code" json:"code"`
	Name        string           `yaml:"name" json:"name"`
	Owners      []string         `yaml:"owners" json:"owners"` // usernames
	Permissions []PermissionSpec `yaml:"permissions" json:"permissions"`
	Roles       []RoleSpec       `yaml:"roles" json:"roles"`
	Resources   []ResourceSpec   `yaml:"resources" json:"resources"`
	Groups      []GroupSpec      `yaml:"groups" json:"groups"`
}

type PermissionSpec struct {
	Code         string `yaml:"code" json:"code"`
	Name         string `yaml:"name" json:"name"`
	ResourceType string `yaml:"resource_type" json:"resource_type"`
	Action       string `yaml:"action" json:"action"`
}

type RoleSpec struct {
	Code        string   `yaml:"code" json:"code"`
	Name        string   `yaml:"name" json:"name"`
	Permissions []string `yaml:"permissions" json:"permissions"` // permission codes
}

type ResourceSpec struct {
	ResourceType string `yaml:"resource_type" json:"resource_type"`
	Code         string `yaml:"code" json:"code"`
	Name         string `yaml:"name" json:"name"`
}

type GroupSpec struct {
	Code    string   `yaml:"code" json:"code"`
	Name    string   `yaml:"name" json:"name"`
	Members []string `yaml:"members" json:"members"` // usernames
	Roles   []string `yaml:"roles" json:"roles"`     // role codes bound at GLOBAL scope
}

// LoadManifest reads YAML or JSON from path.
func LoadManifest(path string) (Manifest, error) {
	var m Manifest
	data, err := os.ReadFile(path)
	if err != nil {
		return m, fmt.Errorf("read manifest: %w", err)
	}
	if err := yaml.Unmarshal(data, &m); err != nil {
		return m, fmt.Errorf("parse manifest: %w", err)
	}
	if err := m.validate(); err != nil {
		return m, err
	}
	return m, nil
}

func (m Manifest) validate() error {
	if len(m.Platforms) == 0 {
		return fmt.Errorf("manifest: at least one platform is required")
	}
	seen := map[string]bool{}
	for _, p := range m.Platforms {
		if strings.TrimSpace(p.Code) == "" || strings.TrimSpace(p.Name) == "" {
			return fmt.Errorf("manifest: platform code and name are required")
		}
		if seen[p.Code] {
			return fmt.Errorf("manifest: duplicate platform %q", p.Code)
		}
		seen[p.Code] = true
		perms := map[string]bool{}
		for _, perm := range p.Permissions {
			if perm.Code == "" || perm.Name == "" {
				return fmt.Errorf("manifest: platform %s: permission code and name are required", p.Code)
			}
			if perms[perm.Code] {
				return fmt.Errorf("manifest: platform %s: duplicate permission %q", p.Code, perm.Code)
			}
			perms[perm.Code] = true
		}
		roles := map[string]bool{}
		for _, r := range p.Roles {
			if r.Code == "" || r.Name == "" {
				return fmt.Errorf("manifest: platform %s: role code and name are required", p.Code)
			}
			if roles[r.Code] {
				return fmt.Errorf("manifest: platform %s: duplicate role %q", p.Code, r.Code)
			}
			roles[r.Code] = true
		}
		for _, g := range p.Groups {
			if g.Code == "" || g.Name == "" {
				return fmt.Errorf("manifest: platform %s: group code and name are required", p.Code)
			}
			for _, r := range g.Roles {
				if !roles[r] {
					return fmt.Errorf("manifest: platform %s: group %s references undefined role %q", p.Code, g.Code, r)
				}
			}
		}
		for _, r := range p.Roles {
			for _, perm := range r.Permissions {
				if !perms[perm] {
					return fmt.Errorf("manifest: platform %s: role %s references undefined permission %q", p.Code, r.Code, perm)
				}
			}
		}
	}
	return nil
}
