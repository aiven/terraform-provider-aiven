package terraform

import (
	"context"
	"errors"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/diag"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

// importedKey marks an import for its first read, see protocore.WithImported.
// ImportState sets it, and Terraform always reads an imported resource before saving it, even with -refresh=false.
// That read removes the key, so it never reaches the state; a failed read fails the import, which saves nothing.
// The framework marks imports the same way, but its key is internal.
const importedKey = "imported"

// Framework's private state type is internal, so depend only on its public methods.
type frameworkPrivateState interface {
	GetKey(context.Context, string) ([]byte, diag.Diagnostics)
	SetKey(context.Context, string, []byte) diag.Diagnostics
}

// withPrivate uses the response's private state. A nil one isn't stored: the interface would be non-nil.
func withPrivate[T interface {
	comparable
	frameworkPrivateState
}](ctx context.Context, private T) context.Context {
	var zero T
	if private == zero {
		return ctx
	}
	return protocore.WithPrivateState(ctx, frameworkPrivate{private})
}

type frameworkPrivate struct{ private frameworkPrivateState }

func (p frameworkPrivate) GetKey(ctx context.Context, key string) ([]byte, error) {
	value, diags := p.private.GetKey(ctx, key)
	return value, diagsError(diags)
}

func (p frameworkPrivate) SetKey(ctx context.Context, key string, value []byte) error {
	return diagsError(p.private.SetKey(ctx, key, value))
}

func diagsError(diags diag.Diagnostics) error {
	var result error
	for _, diagnostic := range diags.Errors() {
		result = errors.Join(result, fmt.Errorf("%s: %s", diagnostic.Summary(), diagnostic.Detail()))
	}
	return result
}
