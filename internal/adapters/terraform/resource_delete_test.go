package terraform

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func TestResourceAdapter_deleteState(t *testing.T) {
	const fastRetryDelay = time.Microsecond

	// fastAdapter builds a *resourceAdapter wired for fast tests, with the delete poller enabled.
	// Callers layer Desired on top via a.resource.DeleteState and provide the per-test delete/read
	// closures.
	fastAdapter := func(
		del func(ctx context.Context, client avngen.Client, rd protocore.ResourceData) error,
		read func(ctx context.Context, client avngen.Client, rd protocore.ResourceData) error,
	) *resourceAdapter {
		return &resourceAdapter{
			resource: ResourceOptions{
				Delete: del,
				Read:   read,
				DeleteState: &DeleteStateOptions{
					retryDelay: fastRetryDelay,
				},
			},
		}
	}

	statusSchema := &protocore.Schema{
		Type: protocore.SchemaTypeObject,
		Properties: map[string]*protocore.Schema{
			"status": {Type: protocore.SchemaTypeString},
		},
	}

	warning := func(summary string) diag.Diagnostic {
		return diag.NewWarningDiagnostic(summary, "detail")
	}

	t.Run("deletes once and completes when read reports the resource gone", func(t *testing.T) {
		t.Parallel()

		deletes, reads := 0, 0
		a := fastAdapter(
			func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
				deletes++
				return nil
			},
			func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
				reads++
				return avngen.Error{Status: http.StatusNotFound}
			},
		)
		a.resource.DeleteState.Attribute = "status"
		a.resource.DeleteState.Desired = []string{"DELETED"}

		require.NoError(t, a.deleteState(t.Context(), nil))
		require.Equal(t, 1, deletes)
		require.Equal(t, 1, reads)
	})

	t.Run("terminal delete failure stops before read without retrying", func(t *testing.T) {
		t.Parallel()

		deletes, reads := 0, 0
		deleteError := fmt.Errorf("unresolved peering region: %w", protocore.ErrDeleteStateFailed)
		a := fastAdapter(
			func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
				deletes++
				return deleteError
			},
			func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
				reads++
				return protocore.ErrNotFound
			},
		)

		err := a.deleteState(t.Context(), nil)
		require.ErrorIs(t, err, protocore.ErrDeleteStateFailed)
		require.Equal(t, deleteError, err)
		require.Equal(t, 1, deletes)
		require.Zero(t, reads, "Read must not resolve a different object after Delete rejected its key")
	})

	t.Run("polls read until the desired state is reached", func(t *testing.T) {
		t.Parallel()

		rd, err := protocore.NewData(statusSchema, nil, protocore.WithState(map[string]any{"status": "DELETING"}))
		require.NoError(t, err)

		deletes, reads := 0, 0
		a := fastAdapter(
			func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
				deletes++
				return nil
			},
			func(_ context.Context, _ avngen.Client, rd protocore.ResourceData) error {
				reads++
				if reads >= 3 {
					require.NoError(t, rd.Set("status", "DELETED"))
				}
				return nil
			},
		)
		a.resource.DeleteState.Attribute = "status"
		a.resource.DeleteState.Desired = []string{"DELETED"}

		require.NoError(t, a.deleteState(t.Context(), rd))
		require.Equal(t, 3, reads)
		require.Equal(t, 1, deletes, "delete must be issued once after it succeeds; only read polls after")
	})

	t.Run("completes when the attribute matches any desired value", func(t *testing.T) {
		t.Parallel()

		rd, err := protocore.NewData(statusSchema, nil, protocore.WithState(map[string]any{"status": "DELETING"}))
		require.NoError(t, err)

		a := fastAdapter(
			func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error { return nil },
			func(_ context.Context, _ avngen.Client, rd protocore.ResourceData) error {
				return rd.Set("status", "DELETED_BY_PEER")
			},
		)
		a.resource.DeleteState.Attribute = "status"
		a.resource.DeleteState.Desired = []string{"DELETED", "DELETED_BY_PEER"}

		require.NoError(t, a.deleteState(t.Context(), rd))
	})

	t.Run("not-found-only polls read until the resource is gone", func(t *testing.T) {
		t.Parallel()

		reads := 0
		a := fastAdapter(
			func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error { return nil },
			func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
				reads++
				if reads >= 3 {
					return avngen.Error{Status: http.StatusNotFound}
				}
				return nil // Still present; no attribute conditions, so keep polling until 404.
			},
		)
		// fastAdapter has no Desired conditions, so a 404 is the only terminal.

		require.NoError(t, a.deleteState(t.Context(), nil))
		require.Equal(t, 3, reads)
	})

	t.Run("re-issues delete every attempt, ignoring its error, until the desired state", func(t *testing.T) {
		t.Parallel()

		rd, err := protocore.NewData(statusSchema, nil, protocore.WithState(map[string]any{"status": "DELETING"}))
		require.NoError(t, err)

		deletes := 0
		a := fastAdapter(
			func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
				deletes++
				// Delete keeps failing with a conflict; the error is ignored and Delete is re-issued.
				return avngen.Error{Status: http.StatusConflict, Message: "still in use"}
			},
			func(_ context.Context, _ avngen.Client, rd protocore.ResourceData) error {
				if deletes >= 3 {
					return rd.Set("status", "DELETED")
				}
				return nil
			},
		)
		a.resource.DeleteState.Attribute = "status"
		a.resource.DeleteState.Desired = []string{"DELETED"}

		require.NoError(t, a.deleteState(t.Context(), rd))
		require.Equal(t, 3, deletes, "delete must be re-issued on every attempt, its error ignored")
	})

	t.Run("ignores delete errors and completes once read reports the resource gone", func(t *testing.T) {
		t.Parallel()

		deletes, reads := 0, 0
		a := fastAdapter(
			func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
				deletes++
				return avngen.Error{Status: http.StatusForbidden, Message: "forbidden"}
			},
			func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
				reads++
				if reads >= 2 {
					return avngen.Error{Status: http.StatusNotFound}
				}
				return nil
			},
		)
		// No Desired conditions, so a 404 is the only terminal.

		require.NoError(t, a.deleteState(t.Context(), nil))
		require.Equal(t, 2, deletes, "delete errors are ignored and delete is re-issued each attempt")
	})

	t.Run("stops re-issuing delete once it succeeds after earlier conflicts", func(t *testing.T) {
		t.Parallel()

		rd, err := protocore.NewData(statusSchema, nil, protocore.WithState(map[string]any{"status": "DELETING"}))
		require.NoError(t, err)

		deletes := 0
		a := fastAdapter(
			func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
				deletes++
				if deletes < 3 {
					// Conflicts while dependents detach; retried until it goes through.
					return avngen.Error{Status: http.StatusConflict, Message: "still in use"}
				}
				return nil // Third call succeeds; Delete must not be issued again.
			},
			func(_ context.Context, _ avngen.Client, rd protocore.ResourceData) error {
				// Terminal state is reached only after Delete has succeeded.
				if deletes >= 3 {
					return rd.Set("status", "DELETED")
				}
				return nil
			},
		)
		a.resource.DeleteState.Attribute = "status"
		a.resource.DeleteState.Desired = []string{"DELETED"}

		require.NoError(t, a.deleteState(t.Context(), rd))
		require.Equal(t, 3, deletes, "delete is re-issued only until it succeeds, then read polls alone")
	})

	t.Run("clears the delete error once delete succeeds", func(t *testing.T) {
		t.Parallel()

		deletes := 0
		a := fastAdapter(
			func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
				deletes++
				if deletes == 1 {
					return avngen.Error{Status: http.StatusConflict, Message: "still in use"}
				}
				return nil // Succeeds from the second call onward.
			},
			func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
				return nil // Resource never disappears, so the poll runs until the deadline.
			},
		)
		// No Desired conditions, so the only terminal is a 404 that never comes.

		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()

		err := a.deleteState(ctx, nil)

		// Delete succeeded after the first conflict, so the stale conflict must not be surfaced:
		// only the context deadline remains.
		require.ErrorIs(t, err, context.DeadlineExceeded)
		var apiErr avngen.Error
		require.NotErrorAs(t, err, &apiErr, "delete error must be cleared once delete succeeds")
	})

	t.Run("retries until the context deadline when the desired state is never reached", func(t *testing.T) {
		t.Parallel()

		rd, err := protocore.NewData(statusSchema, nil, protocore.WithState(map[string]any{"status": "DELETING"}))
		require.NoError(t, err)

		reads := 0
		a := fastAdapter(
			func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error { return nil },
			func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
				reads++
				return nil // Never transitions to DELETED, so the poll runs until ctx is cancelled.
			},
		)
		a.resource.DeleteState.Attribute = "status"
		a.resource.DeleteState.Desired = []string{"DELETED"}

		// The fixed retry delay is fastRetryDelay (1µs), so a 300ms window comfortably allows many
		// polls before the deadline.
		ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
		defer cancel()

		err = a.deleteState(ctx, rd)
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.Greater(t, reads, 1, "must keep polling until the deadline rather than giving up early")
	})

	t.Run("surfaces the last delete error when the poll times out", func(t *testing.T) {
		t.Parallel()

		a := fastAdapter(
			func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
				return avngen.Error{Status: http.StatusConflict, Message: "still in use"}
			},
			func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
				return nil // Resource stays present, so the delete conflict keeps recurring until timeout.
			},
		)
		// No Desired conditions, so the only terminal is a 404 that never comes.

		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()

		err := a.deleteState(ctx, nil)

		// Both the context deadline and the underlying delete conflict must be inspectable, so the
		// user sees why the delete never completed rather than only a bare context deadline.
		require.ErrorIs(t, err, context.DeadlineExceeded)
		var apiErr avngen.Error
		require.ErrorAs(t, err, &apiErr)
		require.Equal(t, http.StatusConflict, apiErr.Status)
	})

	t.Run("does not retry on a non-retryable read error", func(t *testing.T) {
		t.Parallel()

		boom := errors.New("boom")
		reads := 0
		a := fastAdapter(
			func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error { return nil },
			func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
				reads++
				return boom
			},
		)
		a.resource.DeleteState.Attribute = "status"
		a.resource.DeleteState.Desired = []string{"DELETED"}

		err := a.deleteState(t.Context(), nil)
		require.ErrorIs(t, err, boom)
		require.Equal(t, 1, reads, "non-retryable errors must not trigger retries")
	})

	t.Run("keeps outer warnings and merges only last try warnings", func(t *testing.T) {
		var target diag.Diagnostics

		outerCtx := WithWarnings(t.Context(), &target)
		protocore.AddWarning(outerCtx, "outer-1", "detail")

		rd, err := protocore.NewData(statusSchema, nil, protocore.WithState(map[string]any{"status": "DELETING"}))
		require.NoError(t, err)

		warningsByTry := [][]diag.Diagnostic{
			{warning("try-1")},
			{warning("try-2")},
		}

		reads := 0
		a := &resourceAdapter{
			resource: ResourceOptions{
				Delete: func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error { return nil },
				Read: func(ctx context.Context, _ avngen.Client, rd protocore.ResourceData) error {
					reads++
					for _, w := range warningsByTry[reads-1] {
						protocore.AddWarning(ctx, w.Summary(), w.Detail())
					}
					if reads >= 2 {
						return rd.Set("status", "DELETED")
					}
					return nil
				},
				DeleteState: &DeleteStateOptions{
					Attribute:  "status",
					Desired:    []string{"DELETED"},
					retryDelay: fastRetryDelay,
				},
			},
		}

		err = a.deleteState(outerCtx, rd)

		require.NoError(t, err)
		require.Equal(t, 2, reads)
		require.True(t, target.Contains(warning("outer-1")))
		require.True(t, target.Contains(warning("try-2")))
		require.False(t, target.Contains(warning("try-1")))
	})
}

func TestResourceAdapterDeleteReleasesConflictName(t *testing.T) {
	t.Parallel()

	schema := conflictResourceSchema()
	statePlan := map[string]any{"project": "p1", "name": "db1", "id": "p1/db1"}
	raw, err := toTFValue(schema, statePlan)
	require.NoError(t, err)

	createPlan := map[string]any{"project": "p1", "name": "db1"}
	createRaw, err := toTFValue(schema, createPlan)
	require.NoError(t, err)

	a := &resourceAdapter{
		resource: ResourceOptions{
			TypeName:       "aiven_test_conflict_delete",
			SchemaInternal: schema,
			IdentityFields: []string{"project", "name"},
			AlreadyExists:  AlreadyExistsConflict,
			Conflict: &ConflictOptions{
				Parent: []string{"project"},
				Keys:   []string{"name"},
				Load: func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) (func(protocore.ResourceData) bool, error) {
					return func(protocore.ResourceData) bool { return false }, nil
				},
			},
			Create: func(_ context.Context, _ avngen.Client, d protocore.ResourceData) error {
				return d.SetID("p1", "db1")
			},
			Delete: func(_ context.Context, _ avngen.Client, _ protocore.ResourceData) error {
				return nil
			},
		},
	}

	createReq := resource.CreateRequest{
		Plan:   tfsdk.Plan{Raw: createRaw},
		Config: tfsdk.Config{Raw: createRaw},
	}
	createRsp := resource.CreateResponse{State: tfsdk.State{Raw: tftypes.NewValue(createRaw.Type(), nil)}}
	a.Create(t.Context(), createReq, &createRsp)
	require.False(t, createRsp.Diagnostics.HasError())

	conflictReq := resource.CreateRequest{
		Plan:   tfsdk.Plan{Raw: createRaw},
		Config: tfsdk.Config{Raw: createRaw},
	}
	conflictRsp := resource.CreateResponse{State: tfsdk.State{Raw: tftypes.NewValue(createRaw.Type(), nil)}}
	a.Create(t.Context(), conflictReq, &conflictRsp)
	require.True(t, conflictRsp.Diagnostics.HasError())

	deleteReq := resource.DeleteRequest{State: tfsdk.State{Raw: raw}}
	deleteRsp := resource.DeleteResponse{}
	a.Delete(t.Context(), deleteReq, &deleteRsp)
	require.False(t, deleteRsp.Diagnostics.HasError())

	reclaimRsp := resource.CreateResponse{State: tfsdk.State{Raw: tftypes.NewValue(createRaw.Type(), nil)}}
	a.Create(t.Context(), conflictReq, &reclaimRsp)
	require.False(t, reclaimRsp.Diagnostics.HasError())
}
