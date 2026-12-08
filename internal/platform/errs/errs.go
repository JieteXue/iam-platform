// Package errs gives every layer one vocabulary for "what went wrong" without
// importing net/http: handlers translate a Kind into a status code, services and
// stores classify their failures, and the wire envelope stays unchanged.
package errs

import (
	"errors"
	"fmt"
)

// Kind is the coarse category of a failure. The HTTP layer maps it to a status
// code; everything above the wire keeps using the same values.
type Kind uint8

const (
	Other Kind = iota
	Invalid
	NotFound
	Conflict
	Forbidden
	Unauthorized
	Unavailable
)

func (k Kind) String() string {
	switch k {
	case Invalid:
		return "invalid"
	case NotFound:
		return "not_found"
	case Conflict:
		return "conflict"
	case Forbidden:
		return "forbidden"
	case Unauthorized:
		return "unauthorized"
	case Unavailable:
		return "unavailable"
	default:
		return "internal"
	}
}

// Error carries the kind, the stable wire code and a human-readable message.
// Code defaults to the kind's name when left empty.
type Error struct {
	Kind    Kind
	Code    string
	Message string
	Err     error
}

func (e *Error) Error() string {
	switch {
	case e.Message != "" && e.Err != nil:
		return e.Message + ": " + e.Err.Error()
	case e.Message != "":
		return e.Message
	case e.Err != nil:
		return e.Err.Error()
	default:
		return e.Kind.String()
	}
}

func (e *Error) Unwrap() error { return e.Err }

// New builds a classified error with no cause.
func New(kind Kind, code, message string) *Error {
	return &Error{Kind: kind, Code: code, Message: message}
}

// Wrap classifies an existing error. A nil err returns nil so callers can write
// `return errs.Wrap(err, ...)` unconditionally.
func Wrap(err error, kind Kind, code, message string) *Error {
	if err == nil {
		return nil
	}
	return &Error{Kind: kind, Code: code, Message: message, Err: err}
}

// As returns the first *Error in the chain.
func As(err error) (*Error, bool) {
	var target *Error
	if errors.As(err, &target) {
		return target, true
	}
	return nil, false
}

// KindOf reports the classified kind, if any.
func KindOf(err error) (Kind, bool) {
	if e, ok := As(err); ok {
		return e.Kind, true
	}
	return Other, false
}

// Errorf is sugar for New with a formatted message.
func Errorf(kind Kind, code, format string, args ...any) *Error {
	return New(kind, code, fmt.Sprintf(format, args...))
}
