package terraform

import (
	"context"
	"time"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/hashicorp/terraform-plugin-framework/resource"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func (a *resourceAdapter) Read(
	ctx context.Context,
	req resource.ReadRequest,
	rsp *resource.ReadResponse,
) {
	defer func() {
		state := rsp.State
		if rsp.State.Raw.IsNull() {
			// Framework still validates identity when Read removes a missing object.
			state = req.State
		}
		a.setIdentity(ctx, state, rsp.Identity, &rsp.Diagnostics)
	}()

	diags := &rsp.Diagnostics
	ctx, d, cancel, err := a.begin(
		withPrivate(ctx, rsp.Private),
		diags,
		timeoutRead,
		WithState(req.State),
	)
	if err != nil {
		diags.AddError("failed to read resource", err.Error())
		return
	}
	defer cancel()

	if err := a.checkServiceReady(ctx, d); err != nil {
		diags.AddError("failed to read resource", err.Error())
		return
	}
	read := a.resource.Read
	if len(a.resource.RequireServiceReady) > 0 {
		read = retryNotFound(read, readNotFoundRetryDelay)
	}

	// When RemoveMissing is enabled, we remove the resource from the state if it's missing.
	// See ResourceOptions.RemoveMissing for more details.
	err = read(ctx, a.client, d)
	// A canceled retry still wraps the last 404, but the resource may just not be visible yet.
	if a.resource.RemoveMissing && protocore.IsNotFound(err) && ctx.Err() == nil {
		// Ignores all the other diagnostics and removes the resource from the state.
		rsp.State.RemoveResource(ctx)
		return
	}

	if err != nil {
		diags.AddError("failed to read resource", err.Error())
		return
	}

	rsp.State.Raw = tfValue(d)
}

const (
	readNotFoundRetries    = 2
	readNotFoundRetryDelay = 5 * time.Second
)

// retryNotFound retries read on 404 for RequireServiceReady resources: right after
// creation, the API may not return them yet due to eventual consistency.
func retryNotFound(
	read func(ctx context.Context, client avngen.Client, d protocore.ResourceData) error,
	delay time.Duration,
) func(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	return func(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
		retries := readNotFoundRetries
		return poll(ctx, delay, func(ctx context.Context) (pollResult, error) {
			err := read(ctx, client, d)
			switch {
			case err == nil:
				return pollDone, nil
			case protocore.IsNotFound(err) && retries > 0:
				retries--
				return pollRetry, err
			}
			return pollFail, err
		})
	}
}
