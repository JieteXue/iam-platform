// Package groups owns the rules around group records that are independent of
// HTTP and SQL: canonicalising input, enforcing the GLOBAL/PLATFORM split and
// (later) the membership policy. Handlers stay parsing + authorization.
package groups

import (
	"strings"

	"github.com/google/uuid"

	"github.com/JieteXue/iam-platform/internal/model"
	"github.com/JieteXue/iam-platform/internal/platform/errs"
)

// NormalizeCreate trims and validates a create request in place. It returns a
// classified error so the API layer maps it to 422 without re-implementing the
// rules.
func NormalizeCreate(in *model.CreateGroupInput) error {
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	in.GroupType = strings.ToUpper(strings.TrimSpace(in.GroupType))
	if in.Code == "" || in.Name == "" || in.GroupType == "" {
		return errs.New(errs.Invalid, "validation_failed", "code, name and group_type are required")
	}
	switch in.GroupType {
	case "GLOBAL":
		in.PlatformID = nil
	case "PLATFORM":
		if in.PlatformID == nil {
			return errs.New(errs.Invalid, "validation_failed", "PLATFORM group requires platform_id")
		}
	default:
		return errs.New(errs.Invalid, "validation_failed", "group_type must be GLOBAL or PLATFORM")
	}
	return nil
}

// NormalizePlatformCreate is NormalizeCreate for the platform-admin surface,
// where the type and owner come from the URL rather than the body.
func NormalizePlatformCreate(in *model.CreateGroupInput, platformID *uuid.UUID) error {
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	if in.Code == "" || in.Name == "" {
		return errs.New(errs.Invalid, "validation_failed", "code and name are required")
	}
	in.GroupType = "PLATFORM"
	in.PlatformID = platformID
	return nil
}
