package outbox

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/openfga"
	"github.com/JieteXue/iam-platform/internal/store"
)

type fakeStore struct {
	group store.BindingProjection
	user  store.BindingProjection
	err   error
}

func (f fakeStore) LoadGroupBindingProjection(context.Context, uuid.UUID) (store.BindingProjection, error) {
	return f.group, f.err
}

func (f fakeStore) LoadUserBindingProjection(context.Context, uuid.UUID) (store.BindingProjection, error) {
	return f.user, f.err
}

func testEvent(eventType string, payload map[string]any) model.OutboxEvent {
	return model.OutboxEvent{ID: 1, EventType: eventType, Payload: payload}
}

func TestGroupMemberAddRemove(t *testing.T) {
	groupID := uuid.MustParse("b1111111-1111-4111-8111-111111111111")
	userID := uuid.MustParse("a1111111-1111-4111-8111-111111111111")
	p := NewProjector(fakeStore{})

	add, handled, err := p.Project(context.Background(), testEvent("GROUP_MEMBER_ADDED", map[string]any{
		"group_id": groupID.String(), "user_id": userID.String(),
	}))
	if err != nil || !handled {
		t.Fatalf("add: handled=%v err=%v", handled, err)
	}
	want := openfga.Tuple{User: "user:" + userID.String(), Relation: "member", Object: "group:" + groupID.String()}
	if len(add.Writes) != 1 || add.Writes[0] != want {
		t.Fatalf("unexpected add: %+v", add)
	}

	remove, handled, err := p.Project(context.Background(), testEvent("GROUP_MEMBER_REMOVED", map[string]any{
		"group_id": groupID.String(), "user_id": userID.String(),
	}))
	if err != nil || !handled {
		t.Fatalf("remove: handled=%v err=%v", handled, err)
	}
	if len(remove.Deletes) != 1 || remove.Deletes[0] != want {
		t.Fatalf("unexpected remove: %+v", remove)
	}
}

func TestGroupRoleBindingProjection(t *testing.T) {
	groupID := uuid.MustParse("b2222222-2222-4222-8222-222222222222")
	scopeID := uuid.MustParse("e1111111-1111-4111-8111-111111111111")
	bindingID := uuid.MustParse("f1111111-1111-4111-8111-111111111113")
	p := NewProjector(fakeStore{group: store.BindingProjection{
		SubjectType: "GROUP", SubjectID: groupID,
		PlatformCode: "project", RoleCode: "project_admin",
		ScopeType: "PROJECT", ScopeID: &scopeID,
	}})
	event := testEvent("GROUP_ROLE_BOUND", map[string]any{"binding_id": bindingID.String()})
	change, handled, err := p.Project(context.Background(), event)
	if err != nil || !handled {
		t.Fatalf("handled=%v err=%v", handled, err)
	}
	roleObject := "role:" + store.RoleObjectKey("project", "project_admin", "PROJECT", &scopeID)
	if len(change.Writes) != 2 {
		t.Fatalf("expected assignee + platform tuples, got %+v", change.Writes)
	}
	if change.Writes[0].User != "group:"+groupID.String()+"#member" || change.Writes[0].Relation != "assignee" || change.Writes[0].Object != roleObject {
		t.Fatalf("unexpected assignee tuple: %+v", change.Writes[0])
	}
	if change.Writes[1].User != "platform:project" || change.Writes[1].Relation != "platform" || change.Writes[1].Object != roleObject {
		t.Fatalf("unexpected platform tuple: %+v", change.Writes[1])
	}

	event.EventType = "GROUP_ROLE_REVOKED"
	change, _, err = p.Project(context.Background(), event)
	if err != nil {
		t.Fatal(err)
	}
	if len(change.Deletes) != 1 || change.Deletes[0].Relation != "assignee" {
		t.Fatalf("unexpected revoke: %+v", change)
	}
}

func TestUserRoleBindingProjection(t *testing.T) {
	userID := uuid.MustParse("a3333333-3333-4333-8333-333333333333")
	bindingID := uuid.MustParse("f2222222-2222-4222-8222-222222222221")
	p := NewProjector(fakeStore{user: store.BindingProjection{
		SubjectType: "USER", SubjectID: userID,
		PlatformCode: "teaching", RoleCode: "teacher", ScopeType: "GLOBAL",
	}})
	change, handled, err := p.Project(context.Background(), testEvent("USER_ROLE_BOUND", map[string]any{"binding_id": bindingID.String()}))
	if err != nil || !handled {
		t.Fatalf("handled=%v err=%v", handled, err)
	}
	if len(change.Writes) != 2 || change.Writes[0].User != "user:"+userID.String() || change.Writes[0].Object != "role:teaching_teacher" {
		t.Fatalf("unexpected user binding: %+v", change)
	}
}

func TestUnknownEvent(t *testing.T) {
	p := NewProjector(fakeStore{})
	_, handled, err := p.Project(context.Background(), testEvent("SOMETHING_ELSE", nil))
	if err != nil || handled {
		t.Fatalf("expected unhandled event, handled=%v err=%v", handled, err)
	}
}

func TestMissingBindingIsNoop(t *testing.T) {
	p := NewProjector(fakeStore{err: store.ErrNotFound})
	change, handled, err := p.Project(context.Background(), testEvent("USER_ROLE_REVOKED", map[string]any{
		"binding_id": uuid.NewString(),
	}))
	if err != nil || !handled || len(change.Writes)+len(change.Deletes) != 0 {
		t.Fatalf("unexpected result: %+v handled=%v err=%v", change, handled, err)
	}
}

func TestGroupInclusionProjection(t *testing.T) {
	target := "b1111111-1111-4111-8111-111111111111"
	source := "b2222222-2222-4222-8222-222222222222"
	user := "a1111111-1111-4111-8111-111111111111"
	p := NewProjector(fakeStore{})
	payload := map[string]any{"target_group_id": target, "source_group_id": source, "user_ids": []any{user}}

	live, handled, err := p.Project(context.Background(), testEvent("GROUP_INCLUSION_SET", payload))
	if err != nil || !handled || len(live.Writes) != 1 || live.Writes[0].User != "group:"+source+"#member" {
		t.Fatalf("live: %+v %v", live, err)
	}
	frozen, handled, err := p.Project(context.Background(), testEvent("GROUP_INCLUSION_FROZEN", payload))
	if err != nil || !handled || len(frozen.Writes) != 1 || frozen.Writes[0].User != "user:"+user {
		t.Fatalf("frozen: %+v %v", frozen, err)
	}
	if len(frozen.Deletes) != 1 || frozen.Deletes[0].User != "group:"+source+"#member" {
		t.Fatalf("frozen should drop the live edge: %+v", frozen)
	}
	resumed, _, err := p.Project(context.Background(), testEvent("GROUP_INCLUSION_RESUMED", payload))
	if err != nil || len(resumed.Writes) != 1 || len(resumed.Deletes) != 1 {
		t.Fatalf("resumed: %+v %v", resumed, err)
	}
	removed, _, err := p.Project(context.Background(), testEvent("GROUP_INCLUSION_REMOVED", payload))
	if err != nil || len(removed.Deletes) != 2 {
		t.Fatalf("removed: %+v %v", removed, err)
	}
}
