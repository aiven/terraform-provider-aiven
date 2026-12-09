package terraform

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func TestRetryNotFound(t *testing.T) {
	t.Parallel()

	notFound := avngen.Error{Status: http.StatusNotFound}
	tests := []struct {
		name         string
		errs         []error
		wantErr      error
		wantAttempts int
	}{
		{name: "succeeds first try", errs: []error{nil}, wantAttempts: 1},
		{name: "succeeds after 404s", errs: []error{notFound, protocore.ErrNotFound, nil}, wantAttempts: 3},
		{name: "gives up after retries", errs: []error{notFound, notFound, notFound, nil}, wantErr: notFound, wantAttempts: 3},
		{name: "does not retry other errors", errs: []error{protocore.ErrMultiple, nil}, wantErr: protocore.ErrMultiple, wantAttempts: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			attempts := 0
			read := retryNotFound(func(context.Context, avngen.Client, protocore.ResourceData) error {
				attempts++
				return tt.errs[attempts-1]
			}, time.Microsecond)

			err := read(t.Context(), nil, nil)
			if tt.wantErr == nil {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, tt.wantErr)
			}
			require.Equal(t, tt.wantAttempts, attempts)
		})
	}
}

func TestRetryNotFoundTimeout(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond)
	defer cancel()

	notFound := avngen.Error{Status: http.StatusNotFound}
	read := retryNotFound(func(context.Context, avngen.Client, protocore.ResourceData) error {
		return notFound
	}, time.Hour)

	err := read(ctx, nil, nil)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.True(t, protocore.IsNotFound(err), "reports the 404: %v", err)
}

func TestResourceAdapterReadKeepsStateWhenCanceled(t *testing.T) {
	t.Parallel()

	schema := conflictResourceSchema()
	raw, err := toTFValue(schema, map[string]any{"id": "p1/db", "project": "p1", "name": "db"})
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	a := &resourceAdapter{resource: ResourceOptions{
		SchemaInternal: schema,
		RemoveMissing:  true,
		Read: func(context.Context, avngen.Client, protocore.ResourceData) error {
			cancel()
			return fmt.Errorf("%w: %w", context.Canceled, avngen.Error{Status: http.StatusNotFound})
		},
	}}
	rsp := resource.ReadResponse{State: tfsdk.State{Raw: raw}}
	a.Read(ctx, resource.ReadRequest{State: tfsdk.State{Raw: raw}}, &rsp)

	require.True(t, rsp.Diagnostics.HasError())
	require.False(t, rsp.State.Raw.IsNull(), "a canceled Read must not remove the resource")
}
