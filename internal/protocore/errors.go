package protocore

import (
	"context"
	"errors"
	"net/http"
	"strings"

	avngen "github.com/aiven/go-client-codegen"
)

// Design notes.
//
// API errors. The API reports outcomes as HTTP statuses and messages, e.g., 409 "already exists",
// which can change. The operations don't read statuses: they call helpers named in ProtoCore terms,
// e.g., isConflict, and only this file reads statuses and messages. So every assumption about API
// errors is reviewed in one place, which the adapter-api-errors semgrep rule enforces.
//
// Sentinel errors. Views, the per-resource Create, Read, Update, Delete and RefreshStateCheck,
// return only an error, but some must tell the hub more than "failed":
//   - ErrRefreshStateDesired: not ready yet, keep polling.
//   - ErrRefreshStateFailed, ErrDeleteStateFailed: stop now, don't retry.
//   - ErrNoChanges: nothing to update, keep the state.
//
// A sentinel carries that message through the error: the view wraps it with %w to add details, and
// the hub finds it with errors.Is. Each sentinel is checked only in the operation it belongs to;
// anywhere else it's a plain error. The sentinels stop at the hub: its methods return results, e.g.
// Update's changed = false for ErrNoChanges.

var (
	ErrNotFound = errors.New("not found")
	ErrMultiple = errors.New("multiple found")

	// ErrNoChanges tells that the update has nothing to send, see ResourceData.Expand.
	ErrNoChanges = errors.New("the update has no changes")

	// ErrRefreshStateDesired tells the refresh to poll again: the resource isn't ready yet.
	// Read and RefreshStateCheck return it, wrapped with the reason:
	//
	//	return fmt.Errorf("%w: password is not available yet", protocore.ErrRefreshStateDesired)
	ErrRefreshStateDesired = errors.New("resource is not in the desired state")

	// ErrRefreshStateFailed indicates a refresh attribute reached a configured terminal failure value.
	// Read and RefreshStateCheck return it to stop the refresh.
	ErrRefreshStateFailed = errors.New("resource reached a failed state")

	// ErrDeleteStateFailed stops deletion immediately, without polling Read or retrying Delete.
	ErrDeleteStateFailed = errors.New("resource deletion cannot continue")

	// ErrConflict is returned by Create when the resource exists, see AlreadyExistsConflict.
	ErrConflict = errors.New("already exists")

	// ErrInvalid is returned by Validate and Update when the input breaks a schema rule, see Schema.Check.
	ErrInvalid = errors.New("invalid input")
)

// Kind tells what went wrong, so each tool can name the next step in its own terms.
type Kind int

const (
	KindOther Kind = iota
	KindNotFound
	KindMultiple
	KindConflict
	KindServicePoweredOff
	KindRefreshFailed // the API applied Create or Update, but the resource isn't ready
	KindTimeout
	KindCanceled // the tool canceled the context, e.g. on Ctrl-C
	KindInvalid  // the input breaks a schema rule
)

// Error is what every operation of the hub returns. Its message is the cause's, so tools that
// print it unchanged keep their wording; Kind, ID and Fields are for the next step.
type Error struct {
	Kind     Kind
	TypeName string
	// ID is empty when the resource has none yet.
	ID string
	// Fields are the set identity fields, e.g. {"project": "p", "topic_name": "orders"}.
	Fields map[string]string
	Err    error
}

func (e *Error) Error() string { return e.Err.Error() }
func (e *Error) Unwrap() error { return e.Err }

func kindOf(err error) Kind {
	switch {
	// A timeout or cancel wraps the last attempt's error, e.g. a 404, so they go first.
	case errors.Is(err, context.DeadlineExceeded):
		return KindTimeout
	case errors.Is(err, context.Canceled):
		return KindCanceled
	case errors.Is(err, ErrInvalid):
		return KindInvalid
	case errors.Is(err, ErrConflict):
		return KindConflict
	case errors.Is(err, ErrServicePoweredOff):
		return KindServicePoweredOff
	case errors.Is(err, ErrMultiple):
		return KindMultiple
	case IsNotFound(err):
		return KindNotFound
	}
	return KindOther
}

// IsNotFound reports whether err is a "not found" error: either the local
// ErrNotFound sentinel or an upstream avngen 404.
func IsNotFound(err error) bool {
	return errors.Is(err, ErrNotFound) || avngen.IsNotFound(err)
}

func isConflict(err error) bool {
	return isAivenError(err, http.StatusConflict)
}

// IsAlreadyExists reports a 409 for a resource that exists. Messages vary in case, e.g. "Already exists".
func IsAlreadyExists(err error) bool {
	var e avngen.Error
	return errors.As(err, &e) &&
		e.Status == http.StatusConflict &&
		strings.Contains(strings.ToLower(e.Message), "already exists")
}

// IsForbidden reports an avngen 403.
func IsForbidden(err error) bool {
	return isAivenError(err, http.StatusForbidden)
}

func isAivenError(err error, status int) bool {
	var e avngen.Error
	return errors.As(err, &e) && e.Status == status
}
