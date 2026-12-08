package iamctl

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var pathParam = regexp.MustCompile(`\{([^}]+)\}`)

// PathParams lists the {name} placeholders of a catalog path.
func PathParams(path string) []string {
	matches := pathParam.FindAllStringSubmatch(path, -1)
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		out = append(out, m[1])
	}
	return out
}

// ResolvePath substitutes {name} placeholders from params.
func ResolvePath(path string, params map[string]string) (string, error) {
	var missing []string
	resolved := pathParam.ReplaceAllStringFunc(path, func(m string) string {
		name := strings.TrimSuffix(strings.TrimPrefix(m, "{"), "}")
		if v, ok := params[name]; ok && strings.TrimSpace(v) != "" {
			return v
		}
		missing = append(missing, name)
		return m
	})
	if len(missing) > 0 {
		return "", fmt.Errorf("missing path parameter(s): %s", strings.Join(missing, ", "))
	}
	return resolved, nil
}

// ApplySets applies dot-notation assignments (a.b=value) to a body map.
// Values are parsed as JSON when possible, otherwise kept as strings.
func ApplySets(body map[string]any, sets []string) (map[string]any, error) {
	out := deepCopyMap(body)
	if out == nil {
		out = map[string]any{}
	}
	for _, raw := range sets {
		key, value, ok := strings.Cut(raw, "=")
		if !ok || strings.TrimSpace(key) == "" {
			return nil, fmt.Errorf("invalid --set %q, want key=value (dot path allowed)", raw)
		}
		var parsed any = value
		if json.Valid([]byte(value)) {
			_ = json.Unmarshal([]byte(value), &parsed)
		}
		if err := setPath(out, strings.Split(strings.TrimSpace(key), "."), parsed); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func setPath(m map[string]any, parts []string, value any) error {
	key := parts[0]
	if len(parts) == 1 {
		m[key] = value
		return nil
	}
	child, ok := m[key].(map[string]any)
	if !ok {
		child = map[string]any{}
		m[key] = child
	}
	return setPath(child, parts[1:], value)
}

// UnresolvedPlaceholders reports body values still containing "<...>" markers.
func UnresolvedPlaceholders(body map[string]any) []string {
	var out []string
	var walk func(prefix string, v any)
	walk = func(prefix string, v any) {
		switch t := v.(type) {
		case map[string]any:
			for k, child := range t {
				walk(prefix+"."+k, child)
			}
		case []any:
			for i, child := range t {
				walk(prefix+"["+strconv.Itoa(i)+"]", child)
			}
		case string:
			if strings.HasPrefix(t, "<") && strings.HasSuffix(t, ">") {
				out = append(out, strings.TrimPrefix(prefix, "."))
			}
		}
	}
	walk("", body)
	return out
}

func deepCopyMap(in map[string]any) map[string]any {
	if in == nil {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = deepCopyValue(v)
	}
	return out
}

func deepCopyValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		return deepCopyMap(t)
	case []any:
		out := make([]any, len(t))
		for i, item := range t {
			out[i] = deepCopyValue(item)
		}
		return out
	default:
		return v
	}
}

// IsDestructive reports whether a command needs explicit confirmation.
func IsDestructive(cmd Command) bool {
	upper := strings.ToUpper(strings.TrimSpace(cmd.Method))
	if upper == "DELETE" {
		return true
	}
	for _, suffix := range []string{"/disable", "/logout", "/logout-all", "/rotate-secret"} {
		if strings.HasSuffix(cmd.Path, suffix) {
			return true
		}
	}
	return false
}
