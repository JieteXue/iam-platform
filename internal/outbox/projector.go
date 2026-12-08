// Package outbox turns IAM outbox events into OpenFGA tuple changes.
package outbox

import (
	"context"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/openfga"
	"github.com/JieteXue/iam-platform/internal/store"
)

type Change struct {
	Writes  []openfga.Tuple
	Deletes []openfga.Tuple
}

type Store interface {
	LoadGroupBindingProjection(ctx context.Context, bindingID uuid.UUID) (store.BindingProjection, error)
	LoadUserBindingProjection(ctx context.Context, bindingID uuid.UUID) (store.BindingProjection, error)
}

type Projector struct {
	store Store
}

func NewProjector(st Store) *Projector {
	return &Projector{store: st}
}

// Project maps one outbox event to OpenFGA writes/deletes.
// handled=false means the event is not relevant to the relation projection.
func (p *Projector) Project(ctx context.Context, event model.OutboxEvent) (Change, bool, error) {
	switch event.EventType {
	case "GROUP_MEMBER_ADDED", "GROUP_MEMBER_REMOVED":
		groupID, ok1 := payloadUUID(event.Payload, "group_id")
		userID, ok2 := payloadUUID(event.Payload, "user_id")
		if !ok1 || !ok2 {
			return Change{}, true, nil
		}
		tuple := openfga.Tuple{
			User:     "user:" + userID.String(),
			Relation: "member",
			Object:   "group:" + groupID.String(),
		}
		if event.EventType == "GROUP_MEMBER_ADDED" {
			return Change{Writes: []openfga.Tuple{tuple}}, true, nil
		}
		return Change{Deletes: []openfga.Tuple{tuple}}, true, nil

	case "GROUP_ROLE_BOUND", "GROUP_ROLE_REVOKED":
		bindingID, ok := payloadUUID(event.Payload, "binding_id")
		if !ok {
			return Change{}, true, nil
		}
		proj, err := p.store.LoadGroupBindingProjection(ctx, bindingID)
		if err == store.ErrNotFound {
			// The binding was hard-deleted or never existed; nothing to project.
			return Change{}, true, nil
		}
		if err != nil {
			return Change{}, true, err
		}
		return roleChange(event.EventType, proj), true, nil

	case "USER_ROLE_BOUND", "USER_ROLE_REVOKED":
		bindingID, ok := payloadUUID(event.Payload, "binding_id")
		if !ok {
			return Change{}, true, nil
		}
		proj, err := p.store.LoadUserBindingProjection(ctx, bindingID)
		if err == store.ErrNotFound {
			return Change{}, true, nil
		}
		if err != nil {
			return Change{}, true, err
		}
		return roleChange(event.EventType, proj), true, nil

	case "GROUP_PARENT_SET", "GROUP_PARENT_REMOVED":
		groupID, ok1 := payloadUUID(event.Payload, "group_id")
		parentID, ok2 := payloadUUID(event.Payload, "parent_group_id")
		if !ok1 || !ok2 {
			return Change{}, true, nil
		}
		tuple := openfga.Tuple{
			User:     "group:" + groupID.String() + "#member",
			Relation: "member",
			Object:   "group:" + parentID.String(),
		}
		if event.EventType == "GROUP_PARENT_SET" {
			return Change{Writes: []openfga.Tuple{tuple}}, true, nil
		}
		return Change{Deletes: []openfga.Tuple{tuple}}, true, nil

	case "GROUP_INCLUSION_SET", "GROUP_INCLUSION_FROZEN", "GROUP_INCLUSION_RESUMED", "GROUP_INCLUSION_REMOVED":
		target, ok1 := payloadUUID(event.Payload, "target_group_id")
		source, ok2 := payloadUUID(event.Payload, "source_group_id")
		if !ok1 || !ok2 {
			return Change{}, true, nil
		}
		edge := openfga.Tuple{
			User:     "group:" + source.String() + "#member",
			Relation: "member",
			Object:   "group:" + target.String(),
		}
		memberTuples := func() []openfga.Tuple {
			ids := payloadUUIDs(event.Payload, "user_ids")
			out := make([]openfga.Tuple, 0, len(ids))
			for _, id := range ids {
				out = append(out, openfga.Tuple{
					User:     "user:" + id.String(),
					Relation: "member",
					Object:   "group:" + target.String(),
				})
			}
			return out
		}
		switch event.EventType {
		case "GROUP_INCLUSION_SET":
			return Change{Writes: []openfga.Tuple{edge}}, true, nil
		case "GROUP_INCLUSION_FROZEN":
			return Change{Writes: memberTuples(), Deletes: []openfga.Tuple{edge}}, true, nil
		case "GROUP_INCLUSION_RESUMED":
			return Change{Writes: []openfga.Tuple{edge}, Deletes: memberTuples()}, true, nil
		default: // REMOVED
			return Change{Deletes: append([]openfga.Tuple{edge}, memberTuples()...)}, true, nil
		}

	case "GROUP_STATUS_CHANGED", "ROLE_STATUS_CHANGED", "PLATFORM_STATUS_CHANGED",
		"PERMISSION_STATUS_CHANGED", "RESOURCE_STATUS_CHANGED":
		// Status is enforced by the SQL prefilter in authorization checks; the
		// relation projection itself does not carry status, so nothing to write.
		return Change{}, true, nil

	case "USER_CREATED", "USER_UPDATED", "USER_DISABLED", "IDENTITY_BOUND",
		"PLATFORM_CREATED", "GROUP_CREATED", "GROUP_UPDATED", "GROUP_DELETED",
		"ROLE_CREATED", "PERMISSION_CREATED", "ROLE_PERMISSIONS_SET", "RESOURCE_CREATED",
		"ORGANIZATION_UPDATED", "ORGANIZATION_RELATION_CREATED", "ORGANIZATION_RELATION_DELETED",
		"ORGANIZATION_POLICY_SET":
		return Change{}, true, nil
	}
	return Change{}, false, nil
}

func roleChange(eventType string, p store.BindingProjection) Change {
	key := store.RoleObjectKey(p.PlatformCode, p.RoleCode, p.ScopeType, p.ScopeID)
	roleObject := "role:" + key
	subject := "user:" + p.SubjectID.String()
	if p.SubjectType == "GROUP" {
		subject = "group:" + p.SubjectID.String() + "#member"
	}
	assignee := openfga.Tuple{User: subject, Relation: "assignee", Object: roleObject}
	platform := openfga.Tuple{User: "platform:" + p.PlatformCode, Relation: "platform", Object: roleObject}
	if eventType == "GROUP_ROLE_BOUND" || eventType == "USER_ROLE_BOUND" {
		return Change{Writes: []openfga.Tuple{assignee, platform}}
	}
	return Change{Deletes: []openfga.Tuple{assignee}}
}

func payloadUUIDPtr(payload map[string]any, key string) *uuid.UUID {
	value, ok := payload[key]
	if !ok || value == nil {
		return nil
	}
	s, ok := value.(string)
	if !ok || s == "" {
		return nil
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return nil
	}
	return &id
}

func payloadUUIDs(payload map[string]any, key string) []uuid.UUID {
	raw, ok := payload[key]
	if !ok || raw == nil {
		return nil
	}
	list, ok := raw.([]any)
	if !ok {
		return nil
	}
	out := make([]uuid.UUID, 0, len(list))
	for _, item := range list {
		s, ok := item.(string)
		if !ok {
			continue
		}
		if id, err := uuid.Parse(s); err == nil {
			out = append(out, id)
		}
	}
	return out
}

func payloadUUID(payload map[string]any, key string) (uuid.UUID, bool) {
	value, ok := payload[key]
	if !ok {
		return uuid.Nil, false
	}
	s, ok := value.(string)
	if !ok {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil, false
	}
	return id, true
}
