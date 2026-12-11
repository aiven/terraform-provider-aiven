package protocore

import (
	"context"
	"fmt"
	"strings"

	"github.com/aiven/go-client-codegen/handler/organization"
)

// IsOrganizationID is a helper function that returns true if the string is an organization ID.
func IsOrganizationID(s string) bool {
	return strings.HasPrefix(s, "org")
}

// organizationGetter helper type to shrinks the avngen.Client interface size.
type organizationGetter interface {
	OrganizationGet(ctx context.Context, id string) (*organization.OrganizationGetOut, error)
}

// ConvertOrganizationToAccountID transforms provided ID to an account ID via API call if it is an organization ID.
func ConvertOrganizationToAccountID(ctx context.Context, id string, client organizationGetter) (string, error) {
	if IsOrganizationID(id) {
		resp, err := client.OrganizationGet(ctx, id)
		if err != nil {
			return "", fmt.Errorf("error converting organization ID %q to account ID: %w", id, err)
		}

		return resp.AccountId, nil
	}

	return id, nil
}
