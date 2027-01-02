package errs_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/monaco/monaco/apps/backend/internal/platform/errs"
)

func TestWrappingKeepsTheModuleCodeAndItsClass(t *testing.T) {
	t.Parallel()
	cause := errors.New("socket closed")
	err := errs.WrapCode(cause, errs.Conflict, "SwapNotRetryable", "retry")
	err = fmt.Errorf("outer: %w", errs.Wrap(err, "trade"))

	if errs.CodeOf(err) != "SwapNotRetryable" || errs.ClassOf(err) != errs.Conflict {
		t.Fatalf("code %s class %s", errs.CodeOf(err), errs.ClassOf(err))
	}
	if !errors.Is(err, cause) {
		t.Fatal("the cause is lost")
	}
	if errs.HTTPStatus(err) != 409 || errs.IsRetryable(err) {
		t.Fatalf("status %d retryable %v", errs.HTTPStatus(err), errs.IsRetryable(err))
	}
}

func TestAnUnknownErrorIsRetriedAndHiddenBehindA500(t *testing.T) {
	t.Parallel()
	err := errors.New("connection reset")
	if errs.HTTPStatus(err) != 500 || !errs.IsRetryable(err) {
		t.Fatalf("status %d retryable %v", errs.HTTPStatus(err), errs.IsRetryable(err))
	}
}
