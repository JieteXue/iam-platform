package groups

import (
	"errors"

	"github.com/JieteXue/iam-platform/internal/platform/errs"
)

// ErrUserInactive marks "the person cannot join because the account is not
// active". It carries no message so the API keeps answering the historical
// "validation failed" text.
var ErrUserInactive = errors.New("user is not active")

// AddDecision tells the caller whether to insert a direct membership row.
type AddDecision struct {
	// Direct is false when the person is already a member through an included
	// group: inserting a row would make them look removable from this group.
	Direct bool
}

// DecideMemberAdd applies the preconditions for adding one person to a group.
func DecideMemberAdd(userStatus, groupStatus string, alreadyDirect, inherited bool) (AddDecision, error) {
	if userStatus != "active" {
		return AddDecision{}, ErrUserInactive
	}
	switch groupStatus {
	case "deleted":
		return AddDecision{}, errs.New(errs.NotFound, "", "group not found")
	case "active":
	default:
		return AddDecision{}, errs.New(errs.Invalid, "", "group is not active")
	}
	if !alreadyDirect && inherited {
		return AddDecision{Direct: false}, nil
	}
	return AddDecision{Direct: true}, nil
}
