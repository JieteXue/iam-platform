package groups

import (
	"testing"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/platform/errs"
)

func TestNormalizeCreate(t *testing.T) {
	pid := uuid.New()
	ok := []struct {
		name string
		in   model.CreateGroupInput
	}{
		{"global trims and uppercases", model.CreateGroupInput{Code: "  team  ", Name: " Team ", GroupType: " global ", PlatformID: &pid}},
		{"platform keeps owner", model.CreateGroupInput{Code: "t", Name: "T", GroupType: "PLATFORM", PlatformID: &pid}},
	}
	for _, tc := range ok {
		in := tc.in
		if err := NormalizeCreate(&in); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if in.Code != "team" && in.Code != "t" {
			t.Fatalf("%s: code = %q", tc.name, in.Code)
		}
		if in.GroupType != "GLOBAL" && in.GroupType != "PLATFORM" {
			t.Fatalf("%s: type = %q", tc.name, in.GroupType)
		}
	}
	global := model.CreateGroupInput{Code: "g", Name: "G", GroupType: "GLOBAL", PlatformID: &pid}
	if err := NormalizeCreate(&global); err != nil || global.PlatformID != nil {
		t.Fatalf("GLOBAL must drop platform: %+v err=%v", global, err)
	}

	bad := []model.CreateGroupInput{
		{Name: "x", GroupType: "GLOBAL"},
		{Code: "c", GroupType: "GLOBAL"},
		{Code: "c", Name: "n"},
		{Code: "c", Name: "n", GroupType: "PLATFORM"},
		{Code: "c", Name: "n", GroupType: "TEAM", PlatformID: &pid},
	}
	for _, in := range bad {
		err := NormalizeCreate(&in)
		if err == nil {
			t.Fatalf("accepted %+v", in)
		}
		if kind, ok := errs.KindOf(err); !ok || kind != errs.Invalid {
			t.Fatalf("kind = %v (%v) for %+v", kind, ok, in)
		}
	}
}

func TestNormalizePlatformCreate(t *testing.T) {
	pid := uuid.New()
	in := model.CreateGroupInput{Code: "  readers ", Name: " Readers "}
	if err := NormalizePlatformCreate(&in, &pid); err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if in.Code != "readers" || in.Name != "Readers" || in.GroupType != "PLATFORM" || in.PlatformID != &pid {
		t.Fatalf("normalized = %+v", in)
	}
	missing := model.CreateGroupInput{Code: "x"}
	if err := NormalizePlatformCreate(&missing, &pid); err == nil {
		t.Fatal("name is required")
	}
}
