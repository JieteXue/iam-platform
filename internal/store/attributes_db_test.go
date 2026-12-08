package store

import (
	"context"
	"reflect"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/attributes"
	"github.com/JieteXue/iam-platform/internal/model"
)

func TestPlatformAttributesRequestCycle(t *testing.T) {
	ctx := context.Background()
	suffix := uuid.NewString()[:8]
	code := "attr-" + suffix
	owner, err := testStore.CreateUser(ctx, model.CreateUserInput{
		Username: "attruser-" + suffix, DisplayName: "Attr User",
		Email: "attr-" + suffix + "@example.edu", EmployeeID: "EMP" + suffix,
		EmailVerified: true,
	}, "test")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	t.Cleanup(func() {
		_, _ = testStore.pool.Exec(ctx, `DELETE FROM iam.iam_platform WHERE code=$1`, code)
		_, _ = testStore.pool.Exec(ctx, `DELETE FROM iam.iam_user WHERE id=$1`, owner.ID)
	})

	l1 := []string{"user_id", "username"}
	p, err := testStore.CreatePlatform(ctx, model.CreatePlatformInput{
		Code: code, Name: code, OwnerUserIDs: []uuid.UUID{owner.ID}, RequestedAttributes: &l1,
	}, "test")
	if err != nil {
		t.Fatalf("create platform: %v", err)
	}
	if !reflect.DeepEqual(p.RequestedAttributes, l1) {
		t.Fatalf("attributes = %v", p.RequestedAttributes)
	}

	next := []string{"user_id", "username", "display_name"}
	updated, err := testStore.SetPlatformAttributes(ctx, p.ID, &next, "test")
	if err != nil || !reflect.DeepEqual(updated.RequestedAttributes, next) {
		t.Fatalf("set attributes: %v %v", updated.RequestedAttributes, err)
	}

	proposed := []string{"user_id", "email", "employee_id"}
	req, err := testStore.CreatePlatformAttributesRequest(ctx, p.ID, proposed, owner.ID, "need it", "owner")
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	pending, pendingID, err := testStore.PendingAttributesRequest(ctx, p.ID)
	if err != nil || pendingID != req.ID || !reflect.DeepEqual(pending, attributes.Expand(proposed)) {
		t.Fatalf("pending = %v %v %v", pending, pendingID, err)
	}
	// The list is unchanged until approval.
	if got, _ := testStore.GetPlatform(ctx, p.ID); !reflect.DeepEqual(got.RequestedAttributes, next) {
		t.Fatalf("platform changed before approval: %v", got.RequestedAttributes)
	}
	approved, err := testStore.ApprovePlatformAttributesRequest(ctx, req.ID, nil, proposed, "ok", "admin")
	if err != nil {
		t.Fatalf("approve: %v", err)
	}
	if approved.Status != "approved" || approved.Kind != "platform_attributes" {
		t.Fatalf("status = %s kind = %s", approved.Status, approved.Kind)
	}
	got, _ := testStore.GetPlatform(ctx, p.ID)
	if !reflect.DeepEqual(got.RequestedAttributes, attributes.Expand(proposed)) {
		t.Fatalf("platform attributes = %v", got.RequestedAttributes)
	}
	if _, _, err := testStore.PendingAttributesRequest(ctx, p.ID); err == nil {
		t.Fatal("pending request should be gone after approval")
	}
}

func TestLegacyPlatformKeepsNilAttributes(t *testing.T) {
	ctx := context.Background()
	suffix := uuid.NewString()[:8]
	owner, err := testStore.CreateUser(ctx, model.CreateUserInput{
		Username: "legacy-" + suffix, DisplayName: "Legacy", Email: "legacy-" + suffix + "@example.edu",
		EmployeeID: "LEG" + suffix, EmailVerified: true,
	}, "test")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	code := "legacy-" + suffix
	t.Cleanup(func() {
		_, _ = testStore.pool.Exec(ctx, `DELETE FROM iam.iam_platform WHERE code=$1`, code)
		_, _ = testStore.pool.Exec(ctx, `DELETE FROM iam.iam_user WHERE id=$1`, owner.ID)
	})
	p, err := testStore.CreatePlatform(ctx, model.CreatePlatformInput{
		Code: code, Name: code, OwnerUserIDs: []uuid.UUID{owner.ID},
	}, "test")
	if err != nil {
		t.Fatalf("create platform: %v", err)
	}
	if p.RequestedAttributes != nil {
		t.Fatalf("legacy platform should have nil attributes, got %v", p.RequestedAttributes)
	}
}

func TestUpdatePendingAttributesRequest(t *testing.T) {
	ctx := context.Background()
	suffix := uuid.NewString()[:8]
	code := "attr2-" + suffix
	owner, err := testStore.CreateUser(ctx, model.CreateUserInput{
		Username: "attr2-" + suffix, DisplayName: "Attr Two", Email: "attr2-" + suffix + "@example.edu",
		EmployeeID: "AT2" + suffix, EmailVerified: true,
	}, "test")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	base := []string{"user_id", "username"}
	p, err := testStore.CreatePlatform(ctx, model.CreatePlatformInput{
		Code: code, Name: code, OwnerUserIDs: []uuid.UUID{owner.ID}, RequestedAttributes: &base,
	}, "test")
	if err != nil {
		t.Fatalf("create platform: %v", err)
	}
	t.Cleanup(func() {
		_ = testStore.Exec(ctx, `DELETE FROM iam.iam_platform WHERE code='`+code+`'`)
		_ = testStore.Exec(ctx, `DELETE FROM iam.iam_user WHERE id='`+owner.ID.String()+`'`)
	})
	req, err := testStore.CreatePlatformAttributesRequest(ctx, p.ID, []string{"user_id", "email"}, owner.ID, "first", "owner")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	// A second pending request for the same platform is a conflict.
	if _, err := testStore.CreatePlatformAttributesRequest(ctx, p.ID, []string{"user_id", "email"}, owner.ID, "again", "owner"); err == nil {
		t.Fatal("second pending attribute request should conflict")
	}
	updated, err := testStore.UpdatePlatformAttributesRequest(ctx, req.ID, []string{"user_id", "email", "employee_id"}, "second", "owner")
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if !reflect.DeepEqual(updated.RequestedAttributes, attributes.Expand([]string{"user_id", "email", "employee_id"})) {
		t.Fatalf("updated = %v", updated.RequestedAttributes)
	}
	if updated.Reason != "second" || updated.Status != "pending" {
		t.Fatalf("reason/status = %q/%q", updated.Reason, updated.Status)
	}
}
