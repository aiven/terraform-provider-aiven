package organizationalunit

import (
	"context"

	avngen "github.com/aiven/go-client-codegen"

	"github.com/aiven/terraform-provider-aiven/internal/plugin/modifiers"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
	"github.com/aiven/terraform-provider-aiven/internal/schemautil"
)

func expandModifier(ctx context.Context, client avngen.Client) protocore.MapModifier {
	return modifiers.ComposeMapModifiers(
		expandParentID(ctx, client),
	)
}

func flattenModifier(ctx context.Context, client avngen.Client) protocore.MapModifier {
	return modifiers.ComposeMapModifiers(
		flattenParentID,
	)
}

// expandParentID if parent_account_id is an OrganizationID, converts it to AccountID for the API request.parent_account_id field.
func expandParentID(ctx context.Context, client avngen.Client) protocore.MapModifier {
	return func(d protocore.ResourceData, dto map[string]any) error {
		pID := d.Get("parent_id").(string)
		if pID == "" {
			return nil
		}

		parentID, err := schemautil.ConvertOrganizationToAccountID(ctx, pID, client)
		if err != nil {
			return err
		}
		dto["parent_id"] = parentID
		return nil
	}
}

// flattenParentID preserves parent_account_id format in the state: either OrganizationID or AccountID.
func flattenParentID(d protocore.ResourceData, dto map[string]any) error {
	if p := d.Get("parent_id").(string); p != "" {
		dto["parent_id"] = p
		return nil
	}
	return nil
}
