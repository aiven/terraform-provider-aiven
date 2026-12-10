package terraform

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func (a *resourceAdapter) Delete(
	ctx context.Context,
	req resource.DeleteRequest,
	rsp *resource.DeleteResponse,
) {
	if a.resource.Delete == nil {
		// Some resources might not have a Delete operation
		return
	}

	diags := &rsp.Diagnostics
	ctx, d, cancel, err := a.begin(
		ctx,
		diags,
		timeoutDelete,
		WithState(req.State),
		WithPrivate(rsp.Private),
	)
	if err != nil {
		diags.AddError("failed to delete resource", err.Error())
		return
	}
	defer cancel()

	// The Aiven client might receive 5xx errors from the backend, causing it to retry the delete operation.
	// However, the resource may have already been deleted, in which case a 404 error can be safely ignored.
	//
	// When the delete poller is enabled (DeleteState is set), deleteState owns the Delete call and polls
	// Read until the resource is gone or reaches its terminal state.
	if a.resource.DeleteState != nil {
		err = a.deleteState(ctx, d)
	} else {
		err = a.resource.Delete(ctx, a.client, d)
	}
	if err != nil && (errors.Is(err, ErrDeleteStateFailed) || !protocore.IsNotFound(err)) {
		diags.AddError("failed to delete resource", err.Error())
		return
	}
	if a.resource.AlreadyExists == AlreadyExistsConflict {
		releaseConflict(a.resource.TypeName, a.resource.Conflict, d)
	}
}

// DeleteStateOptions configures the delete poller. When non-nil, Delete runs deleteState:
// Delete is issued until it succeeds once, then Read is polled until 404 or a Desired value.
// See deleteState.
type DeleteStateOptions struct {
	// Attribute is the Terraform attribute to check after Delete. Required when Desired is non-empty.
	Attribute string
	// Desired contains successful terminal attribute values. A match against any value completes
	// the delete. Empty means there are no attribute conditions, so the poll completes only once
	// the resource is gone (404).
	Desired []string

	// retryDelay is the fixed delay between attempts. Zero falls back to defaultDeleteStateRetryDelay.
	// Unexported: intended for tests inside the adapter package only.
	retryDelay time.Duration
}

// ErrDeleteStateFailed stops deletion immediately, without polling Read or retrying Delete.
var ErrDeleteStateFailed = errors.New("resource deletion cannot continue")

// errDeleteStateDesired indicates the delete poller's terminal state was not yet reached after a Read.
var errDeleteStateDesired = errors.New("resource has not reached the desired deleted state")

// defaultDeleteStateRetryDelay is the fixed delay between attempts when DeleteStateOptions.retryDelay
// is zero.
const defaultDeleteStateRetryDelay = time.Second * 5

// deleteState deletes the resource and polls until the API reports it gone (404), or Attribute
// matches any DeleteStateOptions.Desired value, or ctx (the delete timeout) ends.
//
// Delete is issued until it succeeds once, then each attempt only reads. While Delete errors
// (404 = already gone, 409 = dependents still detaching) it is re-issued and the Read decides:
// a 404 completes the delete, any other Read error fails it. A timeout reports the last Delete error.
// ErrDeleteStateFailed from Delete stops deletion before Read.
func (a *resourceAdapter) deleteState(ctx context.Context, rd ResourceData) error {
	opts := a.resource.DeleteState
	deleted := false
	return poll(ctx, cmp.Or(opts.retryDelay, defaultDeleteStateRetryDelay), func(ctx context.Context) (pollResult, error) {
		var deleteErr error
		if !deleted {
			deleteErr = a.resource.Delete(ctx, a.client, rd)
			if errors.Is(deleteErr, ErrDeleteStateFailed) {
				return pollFail, deleteErr
			}
			deleted = deleteErr == nil
			if !deleted {
				tflog.Debug(ctx, fmt.Sprintf("Delete of %q returned an error (will poll): %s", a.resource.TypeName, deleteErr))
			}
		}

		err := a.resource.Read(ctx, a.client, rd)
		switch {
		case protocore.IsNotFound(err):
			return pollDone, nil
		case err != nil:
			return pollFail, err
		}

		if len(opts.Desired) == 0 {
			return pollRetry, errors.Join(
				fmt.Errorf("%w: waiting for the resource to be gone", errDeleteStateDesired),
				deleteErr,
			)
		}
		value, ok := rd.GetOk(opts.Attribute)
		if ok && slices.ContainsFunc(opts.Desired, func(desired string) bool { return Equal(value, desired) }) {
			return pollDone, nil
		}
		return pollRetry, errors.Join(
			fmt.Errorf(
				"%w: expected %q to be one of `%v`, got `%v`",
				errDeleteStateDesired,
				opts.Attribute,
				opts.Desired,
				value,
			),
			deleteErr,
		)
	})
}
