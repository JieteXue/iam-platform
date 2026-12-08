package store

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
)

// Codes end up in permission keys and OpenFGA object names, so the write path
// must reject anything outside ^[a-z0-9][a-z0-9._-]{0,63}$ before it is stored.
func TestCodeFormatValidation(t *testing.T) {
	ctx := context.Background()
	owner, err := testStore.CreateUser(ctx, model.CreateUserInput{Username: "codefmt-" + uuid.NewString()[:8], DisplayName: "codefmt"}, "test")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	platform, err := testStore.CreatePlatform(ctx, model.CreatePlatformInput{
		Code: "codefmt-" + uuid.NewString()[:8], Name: "codefmt", OwnerUserIDs: []uuid.UUID{owner.ID},
	}, "test")
	if err != nil {
		t.Fatalf("create platform: %v", err)
	}

	valid := []string{"project_admin", "teaching_ops", "a", "a.b-c_1", strings.Repeat("a", 64)}
	invalid := []struct{ name, code string }{
		{"empty", ""},
		{"space", " "},
		{"inner space", "admin role"},
		{"uppercase", "Super_Admin"},
		{"semicolon", "'; DROP TABLE iam.iam_role; --"},
		{"chinese", "管理员"},
		{"leading dash", "-admin"},
		{"leading dot", ".admin"},
		{"64 chars + 1", strings.Repeat("a", 65)},
		{"invalid utf8", "adm\xffin"},
		{"replacement rune", "adm\uFFFD"},
	}

	kinds := []struct {
		name  string
		table string
		// try returns the store error for a code and whether a row now exists.
		try func(code string) (error, bool)
	}{
		{
			name:  "role",
			table: "iam.iam_role",
			try: func(code string) (error, bool) {
				_, err := testStore.CreateRole(ctx, platform.ID, model.CreateRoleInput{Code: code, Name: "n"}, "test")
				return err, rowExists(t, `SELECT EXISTS(SELECT 1 FROM iam.iam_role WHERE platform_id=$1 AND code=$2)`, platform.ID, code)
			},
		},
		{
			name:  "permission",
			table: "iam.iam_permission",
			try: func(code string) (error, bool) {
				_, err := testStore.CreatePermission(ctx, platform.ID, model.CreatePermissionInput{Code: code, Name: "n", ResourceType: "dataset", Action: "read"}, "test")
				return err, rowExists(t, `SELECT EXISTS(SELECT 1 FROM iam.iam_permission WHERE platform_id=$1 AND code=$2)`, platform.ID, code)
			},
		},
		{
			name:  "resource",
			table: "iam.iam_resource",
			try: func(code string) (error, bool) {
				_, err := testStore.CreateResource(ctx, platform.ID, model.CreateResourceInput{Code: code, Name: "n", ResourceType: "dataset"}, "test")
				return err, rowExists(t, `SELECT EXISTS(SELECT 1 FROM iam.iam_resource WHERE platform_id=$1 AND code=$2)`, platform.ID, code)
			},
		},
		{
			name:  "group",
			table: "iam.iam_group",
			try: func(code string) (error, bool) {
				_, err := testStore.CreateGroup(ctx, model.CreateGroupInput{Code: code, Name: "n", GroupType: "GLOBAL"}, "test")
				return err, rowExists(t, `SELECT EXISTS(SELECT 1 FROM iam.iam_group WHERE code=$1)`, code)
			},
		},
	}

	for _, kind := range kinds {
		t.Run(kind.name, func(t *testing.T) {
			if kind.name == "role" {
				// The seeded super_admin role keeps its code: it must clear the
				// format check and only fail on the platform uniqueness rule.
				fresh, err := testStore.CreatePlatform(ctx, model.CreatePlatformInput{
					Code: "codefmt-" + uuid.NewString()[:8], Name: "codefmt", OwnerUserIDs: []uuid.UUID{owner.ID},
				}, "test")
				if err != nil {
					t.Fatalf("create platform: %v", err)
				}
				if _, err := testStore.CreateRole(ctx, fresh.ID, model.CreateRoleInput{Code: "super_admin", Name: "dup"}, "test"); !errors.Is(err, ErrConflict) {
					t.Fatalf("seeded super_admin code must pass format validation, got %v", err)
				}
			}
			for _, code := range valid {
				if err, _ := kind.try(code); err != nil {
					t.Fatalf("valid code %q rejected: %v", code, err)
				}
			}
			for _, tc := range invalid {
				before := countRows(t, `SELECT count(*) FROM `+kind.table)
				err, stored := kind.try(tc.code)
				if !errors.Is(err, ErrValidation) {
					t.Fatalf("%s: code %q (%s) returned %v, want ErrValidation", kind.name, tc.code, tc.name, err)
				}
				if strings.Contains(err.Error(), "code must be") == false {
					t.Fatalf("%s: error message should name the field: %v", kind.name, err)
				}
				if stored {
					t.Fatalf("%s: rejected code %q (%s) was persisted", kind.name, tc.code, tc.name)
				}
				if after := countRows(t, `SELECT count(*) FROM `+kind.table); after != before {
					t.Fatalf("%s: rejected code %q (%s) changed row count %d -> %d", kind.name, tc.code, tc.name, before, after)
				}
			}
		})
	}
}

func countRows(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := testStore.pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

func rowExists(t *testing.T, query string, args ...any) bool {
	t.Helper()
	var ok bool
	if err := testStore.pool.QueryRow(context.Background(), query, args...).Scan(&ok); err != nil {
		// Invalid UTF-8 is rejected by the driver itself; nothing was stored.
		return false
	}
	return ok
}
