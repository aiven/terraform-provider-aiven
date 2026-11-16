package schemautil

import (
	"context"

	"github.com/aiven/aiven-go-client/v2"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

// ResourceStateOrResourceDiff either *schema.ResourceState or *schema.ResourceDiff
type ResourceStateOrResourceDiff interface {
	GetRawConfig() cty.Value
	GetOk(key string) (any, bool)
	Get(key string) any
}

// NormalizeOrganizationID is a helper function that returns the ID to use for the API call.
// If the ID is an organization ID, it will be converted to an account ID via the API.
// If the ID is an account ID, it will be returned as is, without performing any API calls.
func NormalizeOrganizationID(ctx context.Context, client *aiven.Client, id string) (string, error) {
	if protocore.IsOrganizationID(id) {
		r, err := client.Organization.Get(ctx, id)
		if err != nil {
			return "", err
		}

		id = r.AccountID
	}

	return id, nil
}

// StringToDiagWarning is a function that converts a string to a diag warning.
func StringToDiagWarning(msg string) diag.Diagnostics {
	return diag.Diagnostics{{
		Severity: diag.Warning,
		Summary:  msg,
	}}
}

// ErrorToDiagWarning is a function that converts an error to a diag warning.
func ErrorToDiagWarning(err error) diag.Diagnostics {
	return StringToDiagWarning(err.Error())
}
