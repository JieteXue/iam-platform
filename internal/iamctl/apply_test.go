package iamctl

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// fakeAPI implements Requester with just enough state for the applier.
type fakeAPI struct {
	platforms map[string]string // code -> id
	perms     map[string]map[string]string
	roles     map[string]map[string]string
	rolePerms map[string]map[string]string
	resources map[string]map[string]string
	groups    map[string]map[string]string
	members   map[string]map[string]bool
	bindings  map[string]bool
	owners    map[string]map[string]bool // platform id -> usernames
	users     map[string]string
	calls     []string
}

func newFakeAPI() *fakeAPI {
	return &fakeAPI{
		platforms: map[string]string{},
		perms:     map[string]map[string]string{},
		roles:     map[string]map[string]string{},
		rolePerms: map[string]map[string]string{},
		resources: map[string]map[string]string{},
		groups:    map[string]map[string]string{},
		members:   map[string]map[string]bool{},
		bindings:  map[string]bool{},
		owners:    map[string]map[string]bool{},
		users:     map[string]string{"alice": "u-alice", "bob": "u-bob"},
	}
}

func (f *fakeAPI) Execute(_ context.Context, cmd Command, params map[string]string, _ []string, rawBody string, _ bool) (Result, error) {
	f.calls = append(f.calls, cmd.ID)
	var body map[string]any
	if rawBody != "" {
		_ = json.Unmarshal([]byte(rawBody), &body)
	}
	reply := func(v any) (Result, error) {
		raw, _ := json.Marshal(v)
		return Result{Method: cmd.Method, Path: cmd.Path, Status: 200, Body: raw}, nil
	}
	items := func(m map[string]string) []idCode {
		out := make([]idCode, 0, len(m))
		for code, id := range m {
			out = append(out, idCode{ID: id, Code: code})
		}
		return out
	}
	switch cmd.ID {
	case "platform.list":
		out := make([]idCode, 0, len(f.platforms))
		for code, id := range f.platforms {
			out = append(out, idCode{ID: id, Code: code})
		}
		return reply(map[string]any{"items": out})
	case "platform.create":
		code := body["code"].(string)
		id := "p-" + code
		f.platforms[code] = id
		for _, raw := range body["owner_user_ids"].([]any) {
			for name, uid := range f.users {
				if uid == raw.(string) {
					if f.owners[id] == nil {
						f.owners[id] = map[string]bool{}
					}
					f.owners[id][name] = true
				}
			}
		}
		return reply(idCode{ID: id, Code: code})
	case "platform.owner.list":
		out := []map[string]any{}
		for name := range f.owners[params["id"]] {
			out = append(out, map[string]any{"user_id": f.users[name], "username": name})
		}
		return reply(map[string]any{"items": out})
	case "platform.owner.add":
		pid := params["id"]
		uid := body["user_id"].(string)
		if f.owners[pid] == nil {
			f.owners[pid] = map[string]bool{}
		}
		for name, id := range f.users {
			if id == uid {
				f.owners[pid][name] = true
			}
		}
		return reply(map[string]any{"user_id": uid})
	case "permission.list":
		return reply(map[string]any{"items": items(f.perms[params["id"]])})
	case "permission.create":
		pid := params["id"]
		if f.perms[pid] == nil {
			f.perms[pid] = map[string]string{}
		}
		code := body["code"].(string)
		id := pid + "/perm/" + code
		f.perms[pid][code] = id
		return reply(idCode{ID: id, Code: code})
	case "role.list":
		return reply(map[string]any{"items": items(f.roles[params["id"]])})
	case "role.create":
		pid := params["id"]
		if f.roles[pid] == nil {
			f.roles[pid] = map[string]string{}
		}
		code := body["code"].(string)
		id := pid + "/role/" + code
		f.roles[pid][code] = id
		return reply(idCode{ID: id, Code: code})
	case "role.permissions.get":
		perms := f.rolePerms[params["id"]]
		out := make([]idCode, 0, len(perms))
		for code, id := range perms {
			out = append(out, idCode{ID: id, Code: code})
		}
		return reply(map[string]any{"items": out})
	case "role.permissions.set":
		rid := params["id"]
		perms := map[string]string{}
		for _, raw := range body["permission_ids"].([]any) {
			id := raw.(string)
			perms[id[strings.LastIndex(id, "/")+1:]] = id
		}
		f.rolePerms[rid] = perms
		return reply(map[string]any{"items": []any{}})
	case "resource.list":
		return reply(map[string]any{"items": items(f.resources[params["id"]])})
	case "resource.create":
		pid := params["id"]
		if f.resources[pid] == nil {
			f.resources[pid] = map[string]string{}
		}
		code := body["code"].(string)
		id := pid + "/res/" + code
		f.resources[pid][code] = id
		return reply(idCode{ID: id, Code: code})
	case "group.list":
		return reply(map[string]any{"items": items(f.groups[params["platformId"]])})
	case "pa.group.create":
		pid := params["platformId"]
		if f.groups[pid] == nil {
			f.groups[pid] = map[string]string{}
		}
		code := body["code"].(string)
		id := pid + "/group/" + code
		f.groups[pid][code] = id
		f.members[id] = map[string]bool{}
		return reply(idCode{ID: id, Code: code})
	case "group.members.list":
		gid := params["groupId"]
		out := []map[string]any{}
		for name := range f.members[gid] {
			out = append(out, map[string]any{"username": name})
		}
		return reply(map[string]any{"items": out})
	case "pa.group.member.add":
		gid := params["groupId"]
		uid := body["user_id"].(string)
		if f.members[gid] == nil {
			f.members[gid] = map[string]bool{}
		}
		for name, id := range f.users {
			if id == uid {
				f.members[gid][name] = true
			}
		}
		return reply(map[string]any{"user_id": uid})
	case "user.search":
		q := ""
		if len(f.calls) > 0 {
			// username is passed as _q; the fake stores it via the query map
		}
		q = strings.TrimPrefix(cmd.Path, "")
		_ = q
		out := []map[string]any{}
		for name, id := range f.users {
			out = append(out, map[string]any{"id": id, "username": name})
		}
		return reply(map[string]any{"items": out})
	case "binding.list":
		out := []map[string]any{}
		for key := range f.bindings {
			parts := strings.SplitN(key, "|", 2)
			out = append(out, map[string]any{"group_id": parts[0], "role_id": parts[1], "status": "active"})
		}
		return reply(map[string]any{"items": out})
	case "pa.binding.create":
		gid := body["group_id"].(string)
		rid := body["role_id"].(string)
		f.bindings[gid+"|"+rid] = true
		return reply(map[string]any{"id": "b-1"})
	default:
		return Result{}, fmt.Errorf("fake: unhandled command %s", cmd.ID)
	}
}

func testManifest() Manifest {
	return Manifest{Platforms: []PlatformSpec{{
		Code: "teaching", Name: "教学平台", Owners: []string{"alice"},
		Permissions: []PermissionSpec{{Code: "course.read", Name: "查看课程"}},
		Roles:       []RoleSpec{{Code: "teacher", Name: "教师", Permissions: []string{"course.read"}}},
		Resources:   []ResourceSpec{{ResourceType: "project", Code: "p1", Name: "项目一"}},
		Groups:      []GroupSpec{{Code: "teachers", Name: "教师组", Members: []string{"alice", "bob"}, Roles: []string{"teacher"}}},
	}}}
}

func TestApplyIsIdempotent(t *testing.T) {
	cat, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	api := newFakeAPI()
	applier := &Applier{API: api, Cat: cat}

	steps, err := applier.Apply(context.Background(), testManifest(), false)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	creates := 0
	for _, s := range steps {
		if s.Op == "create" {
			creates++
		}
	}
	if creates < 6 {
		t.Fatalf("expected several creates, got %+v", steps)
	}
	if got := api.bindings["p-teaching/group/teachers|p-teaching/role/teacher"]; !got {
		t.Fatalf("binding not created: %+v", api.bindings)
	}
	if !api.members["p-teaching/group/teachers"]["alice"] || !api.members["p-teaching/group/teachers"]["bob"] {
		t.Fatalf("members not added: %+v", api.members)
	}

	before := len(api.calls)
	steps, err = applier.Apply(context.Background(), testManifest(), false)
	if err != nil {
		t.Fatalf("re-apply: %v", err)
	}
	for _, s := range steps {
		if s.Op != "ok" {
			t.Fatalf("second apply should be a no-op, got %+v", steps)
		}
	}
	// Only reads on the second pass.
	for _, call := range api.calls[before:] {
		switch call {
		case "platform.create", "permission.create", "role.create", "role.permissions.set",
			"resource.create", "pa.group.create", "pa.group.member.add", "pa.binding.create", "platform.owner.add":
			t.Fatalf("second apply performed a write: %s", call)
		}
	}
}

func TestApplyDryRunWritesNothing(t *testing.T) {
	cat, _ := Load("")
	api := newFakeAPI()
	applier := &Applier{API: api, Cat: cat}
	if _, err := applier.Apply(context.Background(), testManifest(), true); err != nil {
		t.Fatalf("dry run: %v", err)
	}
	if len(api.platforms) != 0 || len(api.perms) != 0 || len(api.groups) != 0 {
		t.Fatalf("dry run created state: %+v", api)
	}
}
