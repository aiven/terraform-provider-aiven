package protocore

import (
	"errors"
	"net/http"

	avngen "github.com/aiven/go-client-codegen"
)

// Design notes.
//
// API errors. The API reports outcomes as HTTP statuses and messages, e.g., 409 "already exists",
// which can change. The operations don't read statuses: they call helpers named in adapter terms,
// e.g., IsConflict, and only this file reads statuses and messages. So every assumption about API
// errors is reviewed in one place, which the adapter-api-errors semgrep rule enforces.
//
// Sentinel errors. Views, the per-resource Create, Read, Update, Delete and RefreshState.Check,
// return only an error, but some must tell the adapter more than "failed":
//   - ErrRefreshStateDesired: not ready yet, keep polling.
//   - ErrRefreshStateFailed, ErrDeleteStateFailed: stop now, don't retry.
//   - ErrNoChanges: nothing to update, keep the state.
//
// A sentinel carries that message through the error: the view wraps it with %w to add details, and
// the adapter finds it with errors.Is. A view returning a status instead would change the signature
// of every generated and hand-written view. Each sentinel is checked only in the operation it
// belongs to; anywhere else it's a plain error.

var (
	ErrNotFound = errors.New("not found")
	ErrMultiple = errors.New("multiple found")

	// ErrNoChanges tells that the update has nothing to send, see ResourceData.Expand.
	ErrNoChanges = errors.New("the update has no changes")

	// ErrRefreshStateDesired indicates a refresh attribute did not match any configured desired value.
	// Read and RefreshStateOptions.Check return it to keep the refresh polling.
	ErrRefreshStateDesired = errors.New("resource is not in the desired state")

	// ErrRefreshStateFailed indicates a refresh attribute reached a configured terminal failure value.
	// Read and RefreshStateOptions.Check return it to stop the refresh.
	ErrRefreshStateFailed = errors.New("resource reached a failed state")

	// ErrDeleteStateFailed stops deletion immediately, without polling Read or retrying Delete.
	ErrDeleteStateFailed = errors.New("resource deletion cannot continue")
)

// IsNotFound reports whether err is a "not found" error: either the local
// ErrNotFound sentinel or an upstream avngen 404.
func IsNotFound(err error) bool {
	return errors.Is(err, ErrNotFound) || avngen.IsNotFound(err)
}

func IsConflict(err error) bool {
	return isAivenError(err, http.StatusConflict)
}

// IsAlreadyExists reports a 409 for a resource that exists.
func IsAlreadyExists(err error) bool {
	return avngen.IsAlreadyExists(err)
}

func IsForbidden(err error) bool {
	return isAivenError(err, http.StatusForbidden)
}

func isAivenError(err error, status int) bool {
	var e avngen.Error
	return errors.As(err, &e) && e.Status == status
}
