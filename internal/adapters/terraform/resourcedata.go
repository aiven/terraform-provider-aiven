package terraform

import (
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

// WithPlan decodes the Terraform plan into ResourceData.
func WithPlan(plan tfsdk.Plan) protocore.DataOpt {
	return func(d *protocore.Data) error {
		m, err := fromTFValue(d.Schema(), plan.Raw, d.PreservesPlanValues())
		if err != nil {
			return fmt.Errorf("failed to decode plan: %w", err)
		}
		return protocore.WithPlan(m)(d)
	}
}

// WithState decodes the Terraform state into ResourceData.
func WithState(state tfsdk.State) protocore.DataOpt {
	return func(d *protocore.Data) error {
		m, err := fromTFValue(d.Schema(), state.Raw, false)
		if err != nil {
			return fmt.Errorf("failed to decode state: %w", err)
		}
		return protocore.WithState(m)(d)
	}
}

// WithConfig decodes the Terraform config into ResourceData.
func WithConfig(config tfsdk.Config) protocore.DataOpt {
	return func(d *protocore.Data) error {
		m, err := fromTFValue(d.Schema(), config.Raw, false)
		if err != nil {
			return fmt.Errorf("failed to decode config: %w", err)
		}
		raw, err := fromTFValue(d.Schema(), config.Raw, true)
		if err != nil {
			return fmt.Errorf("failed to decode raw config: %w", err)
		}
		return protocore.WithConfig(m, raw)(d)
	}
}

// tfValue converts the current state to tftypes.Value to write it to the user's state.
func tfValue(d *protocore.Data) tftypes.Value {
	v, err := toTFValue(d.Schema(), d.Result())
	if err != nil {
		panic(fmt.Errorf("failed to convert state to tftypes.Value: %w", err))
	}
	return v
}
