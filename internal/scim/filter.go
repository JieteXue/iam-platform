package scim

import (
	"strconv"
	"strings"
)

// Filter is the supported SCIM filter subset: `attribute eq "value"`.
//
// Only equality is supported, and only against the attributes listed in
// allowedAttributes. Comparison is case-insensitive on both the attribute name
// and the value (SCIM 2.0 defaults for userName and displayName).
type Filter struct {
	// Attribute is the canonical attribute name (userName, emails.value,
	// displayName).
	Attribute string
	// Value is the unquoted comparison value.
	Value string
}

// Attribute names understood by the parser, keyed by their lower-case spelling.
var filterAttributes = map[string]string{
	"username":     "userName",
	"emails.value": "emails.value",
	"displayname":  "displayName",
}

// userFilterAttributes are valid on /Users.
var userFilterAttributes = map[string]bool{"userName": true, "emails.value": true}

// groupFilterAttributes are valid on /Groups.
var groupFilterAttributes = map[string]bool{"displayName": true}

// ParseFilter parses the raw `filter` query parameter. An empty value yields a
// nil filter (list everything). Unsupported operators or attributes produce a
// SCIM invalidFilter error.
func ParseFilter(raw string) (*Filter, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	lower := strings.ToLower(raw)
	idx := strings.Index(lower, " eq ")
	if idx <= 0 {
		return nil, InvalidFilter("only the `eq` operator is supported, e.g. userName eq \"alice\"")
	}
	attr := strings.ToLower(strings.TrimSpace(raw[:idx]))
	value := strings.TrimSpace(raw[idx+4:])
	if value == "" {
		return nil, InvalidFilter("filter value must not be empty")
	}
	canonical, ok := filterAttributes[attr]
	if !ok {
		return nil, InvalidFilter("filter attribute must be one of userName, emails.value, displayName")
	}
	decoded, err := unquoteValue(value)
	if err != nil {
		return nil, InvalidFilter("filter value must be a quoted string")
	}
	return &Filter{Attribute: canonical, Value: decoded}, nil
}

// unquoteValue strips SCIM string quoting. Unquoted values are accepted for
// leniency (some hand-written clients omit the quotes).
func unquoteValue(v string) (string, error) {
	v = strings.TrimSpace(v)
	if strings.HasPrefix(v, `"`) {
		s, err := strconv.Unquote(v)
		if err != nil {
			return "", err
		}
		return s, nil
	}
	if strings.HasPrefix(v, "'") && strings.HasSuffix(v, "'") && len(v) >= 2 {
		return v[1 : len(v)-1], nil
	}
	return v, nil
}

// ValidForUsers reports whether the filter applies to the User resource.
func (f *Filter) ValidForUsers() bool {
	return f != nil && userFilterAttributes[f.Attribute]
}

// ValidForGroups reports whether the filter applies to the Group resource.
func (f *Filter) ValidForGroups() bool {
	return f != nil && groupFilterAttributes[f.Attribute]
}

// MatchesUser reports whether an IAM user record satisfies the filter.
func (f *Filter) MatchesUser(userName, email string) bool {
	switch f.Attribute {
	case "userName":
		return strings.EqualFold(userName, f.Value)
	case "emails.value":
		return email != "" && strings.EqualFold(email, f.Value)
	default:
		return false
	}
}

// MatchesGroup reports whether a group display name satisfies the filter.
func (f *Filter) MatchesGroup(displayName string) bool {
	return f.Attribute == "displayName" && strings.EqualFold(displayName, f.Value)
}
