package scim

// This file decodes SCIM PATCH payloads into the small update structs the
// user and group services consume, and holds the shared attribute decoders.

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/google/uuid"
)

// userPatch accumulates the operations of a User PATCH request.
type userPatch struct {
	displayName *string
	email       *string
	active      *bool
}

func (p *userPatch) merge(o userPatch) {
	if o.displayName != nil {
		p.displayName = o.displayName
	}
	if o.email != nil {
		p.email = o.email
	}
	if o.active != nil {
		p.active = o.active
	}
}

func decodeUserOp(op PatchOperation, patch *userPatch) error {
	verb := strings.ToLower(strings.TrimSpace(op.Op))
	path := normalizePath(op.Path)
	switch verb {
	case "replace":
		switch path {
		case "":
			return decodeUserObject(op.Value, patch)
		case "active":
			b, err := decodeBool(op.Value)
			if err != nil {
				return err
			}
			patch.active = &b
		case "displayname":
			v, err := decodeString(op.Value)
			if err != nil {
				return err
			}
			patch.displayName = &v
		case "emails", "emails.value":
			v, err := decodeEmailValue(op.Value)
			if err != nil {
				return err
			}
			patch.email = &v
		case "name.givenname", "name.familyname", "name.formatted":
			// Accepted and ignored: IAM keeps a single display name.
			return nil
		default:
			return InvalidPath("unsupported path " + path + " on /Users")
		}
	case "add", "remove":
		return BadRequestf("%s is not supported on /Users; use replace (/active, /displayName, /emails)", verb)
	default:
		return BadRequestf("unsupported PATCH op %q", op.Op)
	}
	return nil
}

func decodeUserObject(raw json.RawMessage, patch *userPatch) error {
	var partial struct {
		Active      *bool   `json:"active"`
		DisplayName *string `json:"displayName"`
		Emails      []Email `json:"emails"`
	}
	if err := decodeJSONValue(raw, &partial); err != nil {
		return err
	}
	if partial.Active != nil {
		patch.active = partial.Active
	}
	if partial.DisplayName != nil {
		patch.displayName = partial.DisplayName
	}
	if e := firstEmail(partial.Emails); e != "" {
		patch.email = &e
	}
	return nil
}

// groupPatch accumulates the operations of a Group PATCH request.
type groupPatch struct {
	displayName    *string
	replaceMembers []string // nil means "no replace"
	addMembers     []string
	removeMembers  []string
}

func decodeGroupOp(op PatchOperation, patch *groupPatch) error {
	verb := strings.ToLower(strings.TrimSpace(op.Op))
	rawPath := strings.TrimSpace(op.Path)
	path := normalizePath(rawPath)
	switch verb {
	case "replace":
		switch path {
		case "":
			var partial struct {
				DisplayName *string  `json:"displayName"`
				Members     []Member `json:"members"`
			}
			if err := decodeJSONValue(op.Value, &partial); err != nil {
				return err
			}
			if partial.DisplayName != nil {
				patch.displayName = partial.DisplayName
			}
			if partial.Members != nil {
				ids, err := normalizeMemberIDs(memberIDs(partial.Members))
				if err != nil {
					return err
				}
				patch.replaceMembers = ids
			}
			return nil
		case "displayname":
			v, err := decodeString(op.Value)
			if err != nil {
				return err
			}
			patch.displayName = &v
			return nil
		case "members":
			ids, err := decodeMemberIDs(op.Value)
			if err != nil {
				return err
			}
			ids, err = normalizeMemberIDs(ids)
			if err != nil {
				return err
			}
			patch.replaceMembers = ids
			return nil
		default:
			return InvalidPath("unsupported path " + path + " on /Groups")
		}
	case "add":
		if path != "members" {
			return InvalidPath("add supports only path members on /Groups")
		}
		ids, err := decodeMemberIDs(op.Value)
		if err != nil {
			return err
		}
		patch.addMembers = append(patch.addMembers, ids...)
		return nil
	case "remove":
		if path != "members" {
			return InvalidPath("remove supports only path members on /Groups")
		}
		if len(bytes.TrimSpace(op.Value)) > 0 && string(bytes.TrimSpace(op.Value)) != "null" {
			ids, err := decodeMemberIDs(op.Value)
			if err != nil {
				return err
			}
			patch.removeMembers = append(patch.removeMembers, ids...)
			return nil
		}
		// Path-form removal: members[value eq "user-id"]
		id, ok := memberFilterID(rawPath)
		if !ok {
			return InvalidValue("remove /members requires a value list or a members[value eq \"id\"] path")
		}
		patch.removeMembers = append(patch.removeMembers, id)
		return nil
	default:
		return BadRequestf("unsupported PATCH op %q", op.Op)
	}
}

// normalizePath lower-cases a PATCH path and strips the leading slash and
// emails[type eq "work"].value style qualifiers.
func normalizePath(p string) string {
	p = strings.ToLower(strings.TrimSpace(p))
	p = strings.TrimPrefix(p, "/")
	if strings.HasPrefix(p, "emails[") && strings.HasSuffix(p, ".value") {
		return "emails.value"
	}
	if strings.HasPrefix(p, "members[") {
		return "members"
	}
	return p
}

// memberFilterID extracts the user id from members[value eq "id"].
func memberFilterID(raw string) (string, bool) {
	p := strings.TrimSpace(raw)
	open := strings.Index(p, "[")
	closeIdx := strings.LastIndex(p, "]")
	if open < 0 || closeIdx < open {
		return "", false
	}
	expr := strings.ToLower(strings.TrimSpace(p[open+1 : closeIdx]))
	eq := strings.Index(expr, " eq ")
	if eq < 0 || strings.TrimSpace(expr[:eq]) != "value" {
		return "", false
	}
	v, err := unquoteValue(strings.TrimSpace(p[open+1+eq+4 : closeIdx]))
	if err != nil || strings.TrimSpace(v) == "" {
		return "", false
	}
	return v, true
}

func decodeJSONValue(raw json.RawMessage, dst any) error {
	if len(bytes.TrimSpace(raw)) == 0 {
		return InvalidValue("operation value is required")
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return InvalidValue("operation value does not match the target attribute type")
	}
	return nil
}

func decodeString(raw json.RawMessage) (string, error) {
	var s string
	if err := decodeJSONValue(raw, &s); err != nil {
		return "", err
	}
	return s, nil
}

func decodeBool(raw json.RawMessage) (bool, error) {
	var b bool
	if err := decodeJSONValue(raw, &b); err == nil {
		return b, nil
	}
	var s string
	if err := decodeJSONValue(raw, &s); err == nil {
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "true":
			return true, nil
		case "false":
			return false, nil
		}
	}
	return false, InvalidValue("active must be a boolean")
}

func decodeEmailValue(raw json.RawMessage) (string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return "", InvalidValue("emails value is required")
	}
	switch trimmed[0] {
	case '"':
		return decodeString(raw)
	case '[':
		var emails []Email
		if err := decodeJSONValue(raw, &emails); err != nil {
			return "", err
		}
		return firstEmail(emails), nil
	case '{':
		var e Email
		if err := decodeJSONValue(raw, &e); err != nil {
			return "", err
		}
		return strings.TrimSpace(e.Value), nil
	}
	return "", InvalidValue("emails value must be a string, an object or a list of objects")
}

func decodeMemberIDs(raw json.RawMessage) ([]string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, InvalidValue("members value is required")
	}
	switch trimmed[0] {
	case '"':
		s, err := decodeString(raw)
		if err != nil {
			return nil, err
		}
		return []string{s}, nil
	case '[':
		var members []Member
		if err := decodeJSONValue(raw, &members); err == nil {
			return memberIDs(members), nil
		}
		var ids []string
		if err := decodeJSONValue(raw, &ids); err != nil {
			return nil, InvalidValue("members must be a list of {\"value\":\"<user id>\"} objects")
		}
		return ids, nil
	case '{':
		var m Member
		if err := decodeJSONValue(raw, &m); err != nil {
			return nil, err
		}
		return []string{m.Value}, nil
	}
	return nil, InvalidValue("members value must be an id or a list of members")
}

func memberIDs(members []Member) []string {
	ids := make([]string, 0, len(members))
	for _, m := range members {
		ids = append(ids, m.Value)
	}
	return ids
}

// normalizeMemberIDs trims, deduplicates and rejects empty ids.
func normalizeMemberIDs(ids []string) ([]string, error) {
	seen := make(map[string]bool, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			return nil, InvalidValue("member value must not be empty")
		}
		// IAM ids are UUIDs; normalise the spelling so de-duplication and
		// set comparisons are case-insensitive.
		if u, err := uuid.Parse(id); err == nil {
			id = u.String()
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out, nil
}
