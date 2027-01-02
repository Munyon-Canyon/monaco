package errs

import (
	"errors"
	"net/http"
	"slices"
)

type Code string

const (
	InvalidInput         Code = "InvalidInput"
	Unauthorized         Code = "Unauthorized"
	Forbidden            Code = "Forbidden"
	NotFound             Code = "NotFound"
	Conflict             Code = "Conflict"
	IdempotencyKeyReused Code = "IdempotencyKeyReused"
	RateLimited          Code = "RateLimited"
	Unavailable          Code = "Unavailable"
	Internal             Code = "Internal"
)

type Error struct {
	Class Code
	Code  Code
	msg   string
	cause error
}

func New(class Code, msg string) error {
	return &Error{Class: class, Code: class, msg: msg}
}

func NewCode(class, code Code, msg string) error {
	return &Error{Class: class, Code: code, msg: msg}
}

func Wrap(err error, msg string) error {
	if err == nil {
		return nil
	}
	return &Error{Class: ClassOf(err), Code: CodeOf(err), msg: msg, cause: err}
}

func WrapCode(err error, class, code Code, msg string) error {
	return &Error{Class: class, Code: code, msg: msg, cause: err}
}

func (e *Error) Error() string {
	text := string(e.Code) + ": " + e.msg
	if e.cause != nil {
		text += ": " + e.cause.Error()
	}
	return text
}

func (e *Error) Unwrap() error { return e.cause }

func CodeOf(err error) Code {
	if e, ok := errors.AsType[*Error](err); ok {
		return e.Code
	}
	return Internal
}

func ClassOf(err error) Code {
	if e, ok := errors.AsType[*Error](err); ok {
		return e.Class
	}
	return Internal
}

func IsRetryable(err error) bool {
	return slices.Contains([]Code{Unavailable, RateLimited, Internal}, ClassOf(err))
}

func HTTPStatus(err error) int {
	switch ClassOf(err) {
	case InvalidInput:
		return http.StatusBadRequest
	case Unauthorized:
		return http.StatusUnauthorized
	case Forbidden:
		return http.StatusForbidden
	case NotFound:
		return http.StatusNotFound
	case Conflict:
		return http.StatusConflict
	case IdempotencyKeyReused:
		return http.StatusUnprocessableEntity
	case RateLimited:
		return http.StatusTooManyRequests
	case Unavailable:
		return http.StatusServiceUnavailable
	case Internal:
		return http.StatusInternalServerError
	}
	return http.StatusInternalServerError
}
