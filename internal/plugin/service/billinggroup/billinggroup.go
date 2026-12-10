package billinggroup

import (
	"context"
	"errors"
	"fmt"

	avngen "github.com/aiven/go-client-codegen"

	"github.com/aiven/terraform-provider-aiven/internal/plugin/modifiers"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func readModifier(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	// SDK provider stored the ID only in the "id" field, not "billing_group_id"
	// we need to fall back to id for backward compatibility
	if d.Get("billing_group_id") == "" {
		if d.ID() == "" {
			return fmt.Errorf("missing billing group ID: neither billing_group_id nor id is set in state")
		}

		err := d.Set("billing_group_id", d.ID())
		if err != nil {
			return err
		}
	}
	return nil
}

var errReadOnly = errors.New(
	"aiven_billing_group can't be created or updated: use aiven_organization_billing_group instead",
)

func createView(context.Context, avngen.Client, protocore.ResourceData) error {
	return errReadOnly
}

func updateView(context.Context, avngen.Client, protocore.ResourceData) error {
	return errReadOnly
}

func ExpandEmails(path string) protocore.MapModifier {
	return func(d protocore.ResourceData, dto map[string]any) error {
		v, ok := d.GetOk(path)
		if !ok {
			return nil
		}

		list := v.([]any)
		for i, email := range list {
			list[i] = map[string]any{"email": email.(string)}
		}

		dto[path] = list
		return nil
	}
}

func flattenModifier(context.Context, avngen.Client) protocore.MapModifier {
	return modifiers.ComposeMapModifiers(
		flattenCardID,
		FlattenEmails("billing_contact_emails"),
		FlattenEmails("billing_emails"),
	)
}

func FlattenEmails(path string) protocore.MapModifier {
	return func(d protocore.ResourceData, dto map[string]any) error {
		v, ok := dto[path]
		if !ok {
			return nil
		}

		list := v.([]any)
		for i, item := range list {
			list[i] = item.(map[string]any)["email"].(string)
		}

		dto[path] = list
		return nil
	}
}

// flattenCardID
// Converts empty string to null for backward compatibility.
// SDK provider stored card_id="" in state, but Plugin Framework treats "" and null differently
// without this normalization, TF would detect a drift
func flattenCardID(d protocore.ResourceData, dto map[string]any) error {
	if d.Get("card_id").(string) == "" {
		return d.Set("card_id", nil)
	}
	return nil
}
