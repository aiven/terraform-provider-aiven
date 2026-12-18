// Package terraform plugs Terraform into the protocore hub: it builds Plugin Framework resources and
// data sources from ResourceOptions and DataSourceOptions. Each resource operation lives in
// resource_<operation>.go.
package terraform

import (
	"context"
	"fmt"
	"slices"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/aiven/terraform-provider-aiven/internal/common"
	"github.com/aiven/terraform-provider-aiven/internal/plugin/errmsg"
	"github.com/aiven/terraform-provider-aiven/internal/plugin/providerdata"
	"github.com/aiven/terraform-provider-aiven/internal/plugin/util"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

// ResourceOptions is a Terraform resource: the tool-neutral Resource and the Terraform-only hooks.
// The identity fields are also the identity attributes for identity import (Terraform 1.12+).
type ResourceOptions struct {
	*protocore.Resource

	// Schema is the Terraform schema, Resource.Schema its neutral form.
	Schema func(ctx context.Context) schema.Schema

	// MutableIdentity disables Terraform's identity-change validation when identity attributes
	// may change in place (set by the generator from Update request-body membership).
	MutableIdentity bool

	// Returns an error on "plan" if the resource is marked for deletion and the `termination_protection` field is set to true.
	// There are two types of resources with a `termination_protection` field in our provider:
	// 1. API-level termination protection: defined in the API schema and prevents deletion through the API.
	// 2. Client-side termination protection: defined only in Terraform and prevents deletion in Terraform,
	//    but the resource can still be deleted via the Aiven Console, CLI, etc.
	//    These "virtual" fields should be deprecated and removed in the future.
	//    Instead, use the recommended "prevent_destroy":
	//    https://developer.hashicorp.com/terraform/tutorials/state/resource-lifecycle#prevent-resource-deletion
	TerminationProtection bool

	// ImportState overrides string-ID import for resources with legacy or nonstandard identifiers.
	ImportState func(context.Context, avngen.Client, resource.ImportStateRequest, *resource.ImportStateResponse)

	// ConfigValidators implements resource.ResourceWithConfigValidators.
	// https://developer.hashicorp.com/terraform/plugin/framework/resources/validate-configuration#configvalidators-method
	ConfigValidators func(ctx context.Context, client avngen.Client) []resource.ConfigValidator
}

// NewResource panics on invalid options: they are static, so `task generate` catches it when it loads the schema.
func NewResource(options ResourceOptions) resource.Resource {
	if options.Resource == nil || options.DataSource {
		panic(fmt.Sprintf("%s: a resource needs a protocore.Resource that isn't a DataSource", options.TypeName))
	}
	if err := options.Check(); err != nil {
		panic(err.Error())
	}
	return &resourceAdapter{hub: protocore.New(nil, nil), resource: options}
}

// NewLazyResource creates a lazy resource constructor.
// The provider.Provider.Resources requires a function that returns a resource.Resource.
func NewLazyResource(options ResourceOptions) func() resource.Resource {
	return func() resource.Resource {
		return NewResource(options)
	}
}

var (
	_ resource.Resource                     = (*resourceAdapter)(nil)
	_ resource.ResourceWithConfigure        = (*resourceAdapter)(nil)
	_ resource.ResourceWithImportState      = (*resourceAdapter)(nil)
	_ resource.ResourceWithIdentity         = (*resourceAdapter)(nil)
	_ resource.ResourceWithValidateConfig   = (*resourceAdapter)(nil)
	_ resource.ResourceWithConfigValidators = (*resourceAdapter)(nil)
	_ resource.ResourceWithModifyPlan       = (*resourceAdapter)(nil)
)

type resourceAdapter struct {
	// Until Configure, client is nil and hub has no client: Terraform may validate and plan before it.
	client   avngen.Client
	hub      *protocore.Hub
	resource ResourceOptions
}

func (a *resourceAdapter) Configure(
	_ context.Context,
	req resource.ConfigureRequest,
	rsp *resource.ConfigureResponse,
) {
	if req.ProviderData == nil {
		// TF calls Configure many times, it might not contain the provider data yet.
		return
	}

	p, diags := providerdata.FromRequest(req.ProviderData)
	if diags.HasError() {
		rsp.Diagnostics.Append(diags...)
		return
	}

	a.client = p.GetGenClient()
	a.hub = p.DockHub()
}

func (a *resourceAdapter) Metadata(
	_ context.Context,
	_ resource.MetadataRequest,
	rsp *resource.MetadataResponse,
) {
	rsp.TypeName = a.resource.TypeName
	rsp.ResourceBehavior.MutableIdentity = a.resource.MutableIdentity
}

func (a *resourceAdapter) Schema(
	ctx context.Context,
	_ resource.SchemaRequest,
	rsp *resource.SchemaResponse,
) {
	rsp.Schema = a.resource.Schema(ctx)
}

func (a *resourceAdapter) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, rsp *resource.IdentitySchemaResponse) {
	rsp.IdentitySchema = identityschema.Schema{
		Attributes: make(map[string]identityschema.Attribute, len(a.resource.IdentityFields)),
	}
	for _, name := range a.resource.IdentityFields {
		attr := identityschema.StringAttribute{RequiredForImport: true}
		if slices.Contains(a.resource.IdentityFieldsOptional, name) {
			attr = identityschema.StringAttribute{OptionalForImport: true}
		}
		rsp.IdentitySchema.Attributes[name] = attr
	}
}

// begin returns the ResourceData and ctx with a warnings collector into diags.
// Each operation of the hub applies its own timeout.
func (a *resourceAdapter) begin(
	ctx context.Context,
	diags *diag.Diagnostics,
	opts ...protocore.DataOpt,
) (context.Context, *protocore.Data, error) {
	d, err := a.resource.NewData(append([]protocore.DataOpt{protocore.WithDeclaredOnly()}, opts...)...)
	if err != nil {
		return ctx, nil, fmt.Errorf("failed to create ResourceData: %w", err)
	}
	return withRequest(ctx, diags), d, nil
}

// withRequest returns ctx for one Terraform request: warnings go to diags, and reads include secrets
// unless common.IncludeSecretsEnv is false.
func withRequest(ctx context.Context, diags *diag.Diagnostics) context.Context {
	return protocore.WithSecrets(WithWarnings(ctx, diags), common.ReadSecrets())
}

func (a *resourceAdapter) ImportState(
	ctx context.Context,
	req resource.ImportStateRequest,
	rsp *resource.ImportStateResponse,
) {
	switch {
	case req.Identity != nil && !req.Identity.Raw.IsNull():
		for _, name := range a.resource.IdentityFields {
			var value types.String
			rsp.Diagnostics.Append(req.Identity.GetAttribute(ctx, path.Root(name), &value)...)
			rsp.Diagnostics.Append(rsp.State.SetAttribute(ctx, path.Root(name), value)...)
		}
	case a.resource.ImportState != nil:
		a.resource.ImportState(ctx, a.client, req, rsp)
	default:
		// Set only ID fields here; Terraform runs Read afterward to populate full state.
		values, err := protocore.SplitID(req.ID, a.resource.IdentityFields, a.resource.IdentityFieldsOptional)
		if err != nil {
			importPath := protocore.BuildResourceID(a.resource.IdentityFields...)
			rsp.Diagnostics.AddError(
				"Unexpected Read Identifier",
				fmt.Sprintf("Expected import identifier with format: %q. Got: %q", importPath, req.ID),
			)
			return
		}

		for i, v := range values {
			if v != "" {
				rsp.Diagnostics.Append(rsp.State.SetAttribute(ctx, path.Root(a.resource.IdentityFields[i]), v)...)
			}
		}
	}
	if !rsp.Diagnostics.HasError() {
		a.setIdentity(ctx, rsp.State, rsp.Identity, &rsp.Diagnostics)
	}
	if !rsp.Diagnostics.HasError() && rsp.Private != nil {
		rsp.Diagnostics.Append(rsp.Private.SetKey(ctx, importedKey, []byte("true"))...)
	}
}

func (a *resourceAdapter) setIdentity(ctx context.Context, state tfsdk.State, identity *tfsdk.ResourceIdentity, diags *diag.Diagnostics) {
	if identity == nil || state.Raw.IsNull() {
		return
	}
	// Also preserve identity when Create succeeded but its readiness check failed:
	// the checkpointed state still represents a remote object that needs cleanup.
	for _, name := range a.resource.IdentityFields {
		var value types.String
		diags.Append(state.GetAttribute(ctx, path.Root(name), &value)...)
		diags.Append(identity.SetAttribute(ctx, path.Root(name), value)...)
	}
}

func (a *resourceAdapter) ConfigValidators(ctx context.Context) []resource.ConfigValidator {
	if a.resource.ConfigValidators == nil {
		return nil
	}
	return a.resource.ConfigValidators(ctx, a.client)
}

func (a *resourceAdapter) ValidateConfig(
	ctx context.Context,
	req resource.ValidateConfigRequest,
	rsp *resource.ValidateConfigResponse,
) {
	if a.resource.Beta && !util.IsBeta() {
		rsp.Diagnostics.AddError(
			"Beta Resource Not Enabled",
			fmt.Sprintf("The `%s` resource is in beta. Set the `%s` environment variable to enable.", a.resource.TypeName, util.AivenEnableBeta),
		)
		return
	}

	if a.resource.ValidateConfig == nil {
		return
	}

	if a.client == nil {
		// By some reason ValidateConfig is called several times.
		// The first call goes before resourceAdapter.Configure, hence the client is nil.
		return
	}

	diags := &rsp.Diagnostics
	// Some resources might run API calls to validate the configuration.
	ctx, d, err := a.begin(
		ctx,
		diags,
		WithConfig(req.Config),
	)
	if err != nil {
		diags.AddError("failed to validate config", err.Error())
		return
	}

	err = a.hub.Validate(ctx, a.resource.Resource, d)
	if err != nil {
		diags.AddError("failed to validate config", err.Error())
		return
	}
}

func (a *resourceAdapter) ModifyPlan(
	ctx context.Context,
	req resource.ModifyPlanRequest,
	rsp *resource.ModifyPlanResponse,
) {
	if req.Plan.Raw.IsNull() {
		// Checks if termination protection is enabled for this resource
		if a.resource.TerminationProtection {
			// req.Plan.Raw.IsNull() means "marked for deletion":
			// https://developer.hashicorp.com/terraform/plugin/framework/resources/plan-modification#resource-destroy-plan-diagnostics
			enabled := false
			rsp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("termination_protection"), &enabled)...)
			if rsp.Diagnostics.HasError() {
				return
			}

			if enabled {
				rsp.Diagnostics.AddError(
					errmsg.SummaryErrorDeletingResource,
					fmt.Sprintf("The resource `%s` has termination protection enabled and cannot be deleted.", a.resource.TypeName),
				)
			}
		}

		// There is no plan to modify if the resource is marked for deletion
		return
	}

	if a.resource.ModifyPlan == nil {
		return
	}

	diags := &rsp.Diagnostics
	ctx, d, err := a.begin(
		withPrivate(ctx, rsp.Private),
		diags,
		protocore.WithPreservePlanValues(),
		WithPlan(req.Plan),
		WithState(req.State),
		WithConfig(req.Config),
	)
	if err != nil {
		diags.AddError("failed to modify plan", err.Error())
		return
	}

	if err := a.hub.ModifyPlan(ctx, a.resource.Resource, d); err != nil {
		diags.AddError("failed to modify plan", err.Error())
		return
	}

	for _, key := range d.RequiresReplaceKeys() {
		rsp.RequiresReplace = append(rsp.RequiresReplace, path.Root(key))
	}

	rsp.Plan.Raw = tfValue(d)
}
