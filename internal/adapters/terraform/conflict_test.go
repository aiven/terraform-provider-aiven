package terraform_test

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/adapters/terraform"
	"github.com/aiven/terraform-provider-aiven/internal/plugin"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

// notFoundDoer answers every request as the API does for a missing resource.
type notFoundDoer struct{}

func (notFoundDoer) Do(req *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusNotFound,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(strings.NewReader(`{"message": "Not found", "errors": []}`)),
		Request:    req,
	}, nil
}

// A Create with Conflict reads the resource first by identity. A Read that answers a missing
// resource with anything but not found fails every create with a false conflict.
func TestConflictReadReportsNotFound(t *testing.T) {
	client, err := avngen.NewClient(
		avngen.TokenOpt("token"),
		avngen.HostOpt("http://api.invalid"),
		avngen.DoerOpt(notFoundDoer{}),
	)
	require.NoError(t, err)

	resources := plugin.Resources()
	names := slices.Sorted(func(yield func(string) bool) {
		for name := range resources {
			if !yield(name) {
				return
			}
		}
	})
	tested := 0
	for _, name := range names {
		r := terraform.ProtoCoreResource(resources[name]())
		if r.AlreadyExists != protocore.AlreadyExistsConflict {
			continue
		}
		tested++
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			state := make(map[string]any, len(r.IdentityFields))
			for _, field := range r.IdentityFields {
				switch r.Schema.Properties[field].Type {
				case protocore.SchemaTypeInt:
					state[field] = 1
				default:
					state[field] = "missing"
				}
			}
			d, err := r.NewData(protocore.WithState(state))
			require.NoError(t, err)
			require.NoError(t, protocore.SetIDFromFields(d, r.IdentityFields, r.IdentityFieldsOptional))

			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			err = r.Read(ctx, client, d)
			require.True(t, protocore.IsNotFound(err), "Read returned %v", err)
		})
	}
	require.NotZero(t, tested)
}
