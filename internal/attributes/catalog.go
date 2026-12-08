// Package attributes is the single source of truth for the user attributes a
// platform may ask IAM to share. Every entry declares what the data is
// (Category), who may grant it (Level), the token claim and the /me/profile
// field. Adding an attribute means adding one entry here plus the Keycloak
// mapper name convention iam-attr-<claim>; see docs/operations/attributes.md.
package attributes

import (
	"fmt"
	"sort"
	"strings"
)

// Level decides who can grant an attribute.
type Level string

const (
	// L1 basic: the platform's primary administrator grants it immediately.
	L1 Level = "L1"
	// L2 standard: a global IAM administrator approves.
	L2 Level = "L2"
	// L3 sensitive: a global IAM administrator approves with a written reason.
	L3 Level = "L3"
	// L4 never shared as an attribute (tokens, passwords, sessions...).
	L4 Level = "L4"
)

// Category groups attributes for the console and the public catalog.
type Category struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	NameEn string `json:"name_en"`
}

// Attribute describes one shareable user attribute.
type Attribute struct {
	Key          string `json:"key"`
	Name         string `json:"name"`
	Category     string `json:"category"`
	Level        Level  `json:"level"`
	Claim        string `json:"claim,omitempty"`
	APIPath      string `json:"api_path,omitempty"`
	Description  string `json:"description"`
	Since        string `json:"since"`
	DeprecatedAt string `json:"deprecated_at,omitempty"`
}

var categories = []Category{
	{Key: "basic", Name: "基础信息", NameEn: "Basic"},
	{Key: "contact", Name: "联系方式", NameEn: "Contact"},
	{Key: "profile", Name: "个人资料", NameEn: "Profile"},
	{Key: "third_party", Name: "第三方平台", NameEn: "Third party"},
}

var catalog = []Attribute{
	{Key: "user_id", Name: "用户 ID", Category: "basic", Level: L1, APIPath: "user.id",
		Description: "IAM 内部用户 UUID，跨平台稳定不变", Since: "v6"},
	{Key: "username", Name: "用户名", Category: "basic", Level: L1, Claim: "preferred_username", APIPath: "user.username",
		Description: "登录名，保留大小写，按大小写不敏感匹配", Since: "v6"},
	{Key: "display_name", Name: "显示名", Category: "basic", Level: L1, Claim: "name", APIPath: "user.display_name",
		Description: "中文名优先，其次姓名组合", Since: "v6"},
	{Key: "email", Name: "邮箱", Category: "contact", Level: L2, Claim: "email", APIPath: "user.email",
		Description: "校园邮箱，注册时已验证", Since: "v6"},
	{Key: "email_verified", Name: "邮箱已验证", Category: "contact", Level: L2, Claim: "email_verified", APIPath: "user.email_verified",
		Description: "邮箱验证状态，勾选 email 时自动带上", Since: "v6"},
	{Key: "first_name", Name: "名", Category: "profile", Level: L2, Claim: "given_name", APIPath: "profile.first_name",
		Description: "名（Keycloak firstName）", Since: "v6"},
	{Key: "last_name", Name: "姓", Category: "profile", Level: L2, Claim: "family_name", APIPath: "profile.last_name",
		Description: "姓（Keycloak lastName）", Since: "v6"},
	{Key: "github_login", Name: "GitHub 登录名", Category: "third_party", Level: L2, Claim: "githubLogin", APIPath: "user.github_login",
		Description: "已绑定的 GitHub 登录名，未绑定则不下发", Since: "v6"},
	{Key: "chinese_name", Name: "中文名", Category: "profile", Level: L3, Claim: "chineseName", APIPath: "profile.chinese_name",
		Description: "中文姓名，身份敏感", Since: "v6"},
	{Key: "employee_id", Name: "学工号", Category: "profile", Level: L3, Claim: "employeeId", APIPath: "user.employee_id",
		Description: "学生/教职工编号，身份敏感", Since: "v6"},
}

// reserved documents attributes that must never be shared.
var reserved = []Attribute{
	{Key: "github_access_token", Category: "third_party", Level: L4, Description: "GitHub 写权限令牌，只在 IAM 服务端使用"},
	{Key: "password", Category: "basic", Level: L4, Description: "口令散列，永不下发"},
	{Key: "session_devices", Category: "basic", Level: L4, Description: "登录会话与设备信息"},
}

// All returns the shareable catalog in declaration order.
func All() []Attribute { return append([]Attribute(nil), catalog...) }

// Categories returns the category list in display order.
func Categories() []Category { return append([]Category(nil), categories...) }

// Lookup finds a shareable attribute by key (deprecated entries included).
func Lookup(key string) (Attribute, bool) {
	key = strings.TrimSpace(key)
	for _, a := range catalog {
		if a.Key == key {
			return a, true
		}
	}
	return Attribute{}, false
}

// Reserved reports whether a key is explicitly marked never-shareable.
func Reserved(key string) (Attribute, bool) {
	for _, a := range reserved {
		if a.Key == strings.TrimSpace(key) {
			return a, true
		}
	}
	return Attribute{}, false
}

// Validate rejects unknown keys and L4 entries.
func Validate(keys []string) error {
	for _, key := range keys {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		if a, ok := Reserved(key); ok {
			return fmt.Errorf("attribute %q is never shared (level %s)", key, a.Level)
		}
		a, ok := Lookup(key)
		if !ok {
			return fmt.Errorf("unknown attribute %q", key)
		}
		if a.Level == L4 {
			return fmt.Errorf("attribute %q can never be shared", key)
		}
		if a.DeprecatedAt != "" {
			return fmt.Errorf("attribute %q is deprecated", key)
		}
	}
	return nil
}

// Expand dedupes, drops deprecated keys, applies implied attributes (email =>
// email_verified) and returns the result in catalog order.
func Expand(keys []string) []string {
	want := map[string]bool{}
	for _, key := range keys {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		if a, ok := Lookup(key); ok && a.DeprecatedAt == "" {
			want[a.Key] = true
		}
	}
	if want["email"] {
		want["email_verified"] = true
	}
	out := make([]string, 0, len(want))
	for _, a := range catalog {
		if want[a.Key] {
			out = append(out, a.Key)
		}
	}
	return out
}

// DefaultBundle is preselected for a new platform: identity plus a way to
// reach the user. Anything more has to be asked for.
func DefaultBundle() []string {
	return Expand([]string{"user_id", "username", "display_name", "email"})
}

// RequiresApproval reports whether granting keys needs a global administrator.
func RequiresApproval(keys []string) bool {
	for _, key := range Expand(keys) {
		if a, ok := Lookup(key); ok && (a.Level == L2 || a.Level == L3) {
			return true
		}
	}
	return false
}

// Sensitive returns the L3 keys present in the set.
func Sensitive(keys []string) []string {
	out := make([]string, 0)
	for _, key := range Expand(keys) {
		if a, ok := Lookup(key); ok && a.Level == L3 {
			out = append(out, key)
		}
	}
	return out
}

// Group is one category with its attributes, for the console and public docs.
type Group struct {
	Category
	Attributes []Attribute `json:"attributes"`
}

// Grouped returns the catalog split by category.
func Grouped() []Group {
	out := make([]Group, 0, len(categories))
	for _, c := range categories {
		g := Group{Category: c}
		for _, a := range catalog {
			if a.Category == c.Key && a.DeprecatedAt == "" {
				g.Attributes = append(g.Attributes, a)
			}
		}
		if len(g.Attributes) > 0 {
			out = append(out, g)
		}
	}
	return out
}

// Claims returns the token claims for the granted set.
func Claims(keys []string) []string {
	out := make([]string, 0, len(keys))
	for _, key := range Expand(keys) {
		if a, ok := Lookup(key); ok && a.Claim != "" {
			out = append(out, a.Claim)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
