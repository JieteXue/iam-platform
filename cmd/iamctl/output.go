package main

import (
	"encoding/json"
	"os"
	"strings"
)

// printData writes only the response body, compacted, so an agent does not pay
// for the {ok,command,result{method,path,status,body}} envelope.
func printData(raw []byte, keys []string) {
	out := raw
	if len(keys) > 0 {
		out = project(raw, keys)
	}
	// Re-encode compactly to drop server-side pretty whitespace.
	var v any
	if json.Unmarshal(out, &v) == nil {
		if compact, err := json.Marshal(v); err == nil {
			out = compact
		}
	}
	_, _ = os.Stdout.Write(out)
	if len(out) == 0 || out[len(out)-1] != '\n' {
		_, _ = os.Stdout.WriteString("\n")
	}
}

// project keeps only the requested keys. For a list envelope ({items:[...]}) or
// a bare array it projects each element; otherwise it projects the object.
func project(raw []byte, keys []string) []byte {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return raw
	}
	keep := func(obj map[string]any) map[string]any {
		out := make(map[string]any, len(keys))
		for _, k := range keys {
			if val, ok := obj[k]; ok {
				out[k] = val
			}
		}
		return out
	}
	switch typed := v.(type) {
	case []any:
		rows := make([]any, 0, len(typed))
		for _, e := range typed {
			if m, ok := e.(map[string]any); ok {
				rows = append(rows, keep(m))
			}
		}
		b, _ := json.Marshal(rows)
		return b
	case map[string]any:
		if items, ok := typed["items"].([]any); ok {
			rows := make([]any, 0, len(items))
			for _, e := range items {
				if m, ok := e.(map[string]any); ok {
					rows = append(rows, keep(m))
				}
			}
			typed["items"] = rows
			b, _ := json.Marshal(typed)
			return b
		}
		b, _ := json.Marshal(keep(typed))
		return b
	default:
		return raw
	}
}

func splitKeys(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
