// Package terraform builds Plugin Framework resources and data sources from ResourceOptions and
// DataSourceOptions. Each resource operation lives in resource_<operation>.go, and the post-Create
// and post-Update refresh in resource_refresh.go. poll.go has the loop that the refresh shares with
// the delete poller. errors.go reads API errors and defines which sentinel errors each hook may return.
package terraform

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"time"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/aiven/terraform-provider-aiven/internal/plugin/errmsg"
	"github.com/aiven/terraform-provider-aiven/internal/plugin/providerdata"
	"github.com/aiven/terraform-provider-aiven/internal/plugin/util"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
	"github.com/aiven/terraform-provider-aiven/internal/schemautil"
)

// RefreshStateOptions configures the Read after Create and Update, see ResourceOptions.RefreshState.
type RefreshStateOptions struct {
	// Attribute is the Terraform attribute to check after Read.
	Attribute string
	// Desired contains successful attribute values. A match against any value succeeds.
	Desired []string
	// Failed contains terminal failure attribute values. A match against any value fails refresh immediately.
	Failed []string

	// Delay is waited out before the first Read, to let the backend catch up.
	Delay time.Duration

	// Check validates the freshly read state after Read succeeds, for conditions that Attribute,
	// Desired and Failed can't express.
	// ErrRefreshStateFailed terminates refresh immediately. Any other non-nil error means the
	// backend hasn't converged yet: it is wrapped in ErrRefreshStateDesired and retried with the
	// same delay as transient Read errors.
	// Runs only during the post-Create/Update refresh, never during plain Read, import,
	// or datasource reads.
	Check func(d ResourceData) error

	// retryDelay is the fixed delay between Read attempts. Zero falls back to
	// defaultRefreshStateRetryDelay. Unexported: for tests in the adapter package only.
	retryDelay time.Duration
}

type ResourceOptions struct {
	// TypeName is the name of resource,
	// for instance, "aiven_organization_address"
	TypeName       string
	Schema         func(ctx context.Context) schema.Schema
	SchemaInternal *protocore.Schema

	// Indicates whether the resource is in beta.
	// Requires the `PROVIDER_AIVEN_ENABLE_BETA` environment variable to be set.
	Beta bool

	// IdentityFields build the string ID and are the identity attributes for identity
	// import (Terraform 1.12+). Example: ["project_id", "instance_name"] == "project-123/instance-456"
	IdentityFields []string

	// IdentityFieldsOptional are the trailing IdentityFields not required for identity import.
	// Unset ones are left out of the string ID: "foo/bar" instead of "foo/bar/baz".
	IdentityFieldsOptional []string

	// MutableIdentity disables Terraform's identity-change validation when identity attributes
	// may change in place (set by the generator from Update request-body membership).
	MutableIdentity bool

	// RefreshState enables Read after Create and Update when non-nil. 404/403 are retried until
	// the resource exists. Empty options then complete; otherwise Attribute must reach one
	// of its Desired values, and any Failed value terminates refresh with an error.
	RefreshState *RefreshStateOptions

	// DeleteState, when non-nil, enables the delete poller: after issuing Delete, the adapter polls
	// Read until the resource reaches its terminal state. See DeleteStateOptions and deleteState.
	DeleteState *DeleteStateOptions

	// RemoveMissing removes the resource from the state if it's missing (i.e., if Read() returns an IsNotFound error).
	// This is useful for resources that Aiven may automatically delete,
	// such as users or databases when a service has been turned off and then on again.
	// Instead of forcing users to manually clean up the state, Terraform will plan to "create" the resource again.
	RemoveMissing bool

	// AlreadyExists is `alreadyExists`: what Create does when the resource exists.
	// Requires non-nil RefreshState for any mode but AlreadyExistsFail.
	AlreadyExists AlreadyExists

	// Conflict is read by AlreadyExistsConflict, which requires it.
	Conflict *ConflictOptions

	// Returns an error on "plan" if the resource is marked for deletion and the `termination_protection` field is set to true.
	// There are two types of resources with a `termination_protection` field in our provider:
	// 1. API-level termination protection: defined in the API schema and prevents deletion through the API.
	// 2. Client-side termination protection: defined only in Terraform and prevents deletion in Terraform,
	//    but the resource can still be deleted via the Aiven Console, CLI, etc.
	//    These "virtual" fields should be deprecated and removed in the future.
	//    Instead, use the recommended "prevent_destroy":
	//    https://developer.hashicorp.com/terraform/tutorials/state/resource-lifecycle#prevent-resource-deletion
	TerminationProtection bool

	// CRUD operations.
	// Each CRUD operation should return diag.Diagnostics (rather than taking it as an argument)
	// This design allows internal retry logic for operations that can fail transiently.
	// NOTE: Create and Update must NOT invoke Read themselves; set RefreshState to trigger a post-operation Read.
	// NOTE2: Delete ignores 404 errors since resources may already be deleted after client retries.
	// NOTE3: Update returns ErrNoChanges when there is nothing to send, see ResourceData.Expand.
	// The state keeps its values then, without RefreshState.

	Create func(ctx context.Context, client avngen.Client, d ResourceData) error
	Update func(ctx context.Context, client avngen.Client, d ResourceData) error
	Delete func(ctx context.Context, client avngen.Client, d ResourceData) error
	Read   func(ctx context.Context, client avngen.Client, d ResourceData) error

	// ImportState overrides string-ID import for resources with legacy or nonstandard identifiers.
	ImportState func(context.Context, avngen.Client, resource.ImportStateRequest, *resource.ImportStateResponse)

	// ModifyPlan implements resource.ResourceWithModifyPlan.
	// https://developer.hashicorp.com/terraform/plugin/framework/resources/plan-modification#resource-plan-modification
	ModifyPlan func(ctx context.Context, client avngen.Client, d ResourceData) error

	// ValidateConfig implements resource.ResourceWithValidateConfig.
	// https://developer.hashicorp.com/terraform/plugin/framework/resources/validate-configuration#validateconfig-method
	ValidateConfig func(ctx context.Context, client avngen.Client, d ResourceData) error

	// ConfigValidators implements resource.ResourceWithConfigValidators.
	// https://developer.hashicorp.com/terraform/plugin/framework/resources/validate-configuration#configvalidators-method
	ConfigValidators func(ctx context.Context, client avngen.Client) []resource.ConfigValidator

	// RequireServiceReady, when non-empty, calls schemautil.CheckServiceReady with
	// these accepted service types before Create/Read/Update. Delete is not gated.
	// Read then retries 404s a few times, see retryNotFound.
	// Requires `project` and `service_name` string attributes in the schema.
	RequireServiceReady []string
}

// AlreadyExists is what Create does when the resource exists.
type AlreadyExists int

const (
	// AlreadyExistsFail fails Create on a 409 Conflict.
	AlreadyExistsFail AlreadyExists = iota

	// AlreadyExistsAdopt is for an idempotent Create, e.g. a one-shot provisioning action: any 409
	// adopts the existing entity, and a failed Create or post-Create refresh leaves no state, so the
	// next apply adopts it too instead of replacing a tainted resource.
	// NOTE: This does NOT work for resources whose ID is returned only in the Create response
	// (e.g. server-assigned IDs), because on conflict there is no response to read the ID from and
	// the subsequent Read has nothing to look up.
	AlreadyExistsAdopt

	// AlreadyExistsConflict fails Create with ErrConflict if the resource exists, and Delete
	// releases its keys, see ConflictOptions. A 409 "already exists" from Create then comes from the
	// client retrying a Create the API applied, so it counts as created; other 409s fail.
	AlreadyExistsConflict

	// AlreadyExistsUpsert is for a Create the API applies to an existing entity, e.g. a schema
	// registration: its 409s fail, and a failed Create or post-Create refresh leaves no state, so a
	// replacement of the tainted resource can't delete the entity's history.
	AlreadyExistsUpsert
)

// NewResource panics on invalid options: they are static, so `task generate` catches it when it loads the schema.
func NewResource(options ResourceOptions) resource.Resource {
	if options.Create == nil || options.Read == nil {
		panic(fmt.Sprintf("%s: Create and Read are required", options.TypeName))
	}
	if options.DeleteState != nil && options.Delete == nil {
		panic(fmt.Sprintf("%s: DeleteState requires Delete", options.TypeName))
	}
	if c := options.RefreshState; c != nil && (c.Attribute != "" || c.Desired != nil || c.Failed != nil) {
		if len(c.Desired) == 0 {
			panic(fmt.Sprintf("%s: refresh state condition for %q has no desired values", options.TypeName, c.Attribute))
		}
		if c.Attribute == "" {
			panic(fmt.Sprintf("%s: refresh state condition has no attribute", options.TypeName))
		}
	}
	if c := options.DeleteState; c != nil && len(c.Desired) > 0 && c.Attribute == "" {
		panic(fmt.Sprintf("%s: delete state condition has no attribute", options.TypeName))
	}
	if (options.AlreadyExists == AlreadyExistsConflict) != (options.Conflict != nil) {
		panic(fmt.Sprintf("%s: Conflict is set if and only if AlreadyExists is AlreadyExistsConflict", options.TypeName))
	}
	if options.RefreshState == nil {
		if options.AlreadyExists != AlreadyExistsFail {
			panic(fmt.Sprintf("%s: AlreadyExists requires RefreshState", options.TypeName))
		}
	}
	return &resourceAdapter{
		resource: options,
	}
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
	client   avngen.Client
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

// begin returns the ResourceData and ctx with the operation timeout and a warnings collector into diags.
func (a *resourceAdapter) begin(
	ctx context.Context,
	diags *diag.Diagnostics,
	timeout timeoutType,
	opts ...ResourceDataOpt,
) (context.Context, ResourceData, func(), error) {
	opts = append([]ResourceDataOpt{WithIdentityFieldsOptional(a.resource.IdentityFieldsOptional)}, opts...)
	d, err := NewResourceData(a.resource.SchemaInternal, a.resource.IdentityFields, opts...)
	if err != nil {
		return ctx, nil, nil, fmt.Errorf("failed to create ResourceData: %w", err)
	}

	ctx, cancel, err := withTimeout(ctx, d, timeout)
	if err != nil {
		return ctx, nil, nil, fmt.Errorf("failed to read timeouts block: %w", err)
	}

	return WithWarnings(ctx, diags), d, cancel, nil
}

// checkServiceReady runs schemautil.CheckServiceReady for RequireServiceReady resources.
func (a *resourceAdapter) checkServiceReady(ctx context.Context, d ResourceData) error {
	if len(a.resource.RequireServiceReady) == 0 {
		return nil
	}
	return schemautil.CheckServiceReady(
		ctx,
		a.client,
		d.Get("project").(string),
		d.Get("service_name").(string),
		a.resource.RequireServiceReady...,
	)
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
		values, err := splitID(req.ID, a.resource.IdentityFields, a.resource.IdentityFieldsOptional)
		if err != nil {
			importPath := schemautil.BuildResourceID(a.resource.IdentityFields...)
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
	ctx, d, cancel, err := a.begin(
		ctx,
		diags,
		timeoutRead,
		WithConfig(req.Config),
	)
	if err != nil {
		diags.AddError("failed to validate config", err.Error())
		return
	}
	defer cancel()

	err = a.resource.ValidateConfig(ctx, a.client, d)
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
	ctx, d, cancel, err := a.begin(
		ctx,
		diags,
		timeoutRead,
		WithPreservePlanValues(),
		WithPlan(req.Plan),
		WithState(req.State),
		WithConfig(req.Config),
		WithPrivate(rsp.Private),
	)
	if err != nil {
		diags.AddError("failed to modify plan", err.Error())
		return
	}
	defer cancel()

	err = a.resource.ModifyPlan(ctx, a.client, d)
	if err != nil {
		diags.AddError("failed to modify plan", err.Error())
		return
	}

	for _, key := range d.requiresReplaceKeys() {
		rsp.RequiresReplace = append(rsp.RequiresReplace, path.Root(key))
	}

	rsp.Plan.Raw = d.tfValue()
}

func MustParseDuration(s string) time.Duration {
	d, err := time.ParseDuration(s)
	if err != nil {
		panic(fmt.Errorf("failed to parse duration: %w", err))
	}
	return d
}

// Equal compares two values for equality, dereferencing pointers as needed.
// Can compare an enum value with its string representation.
func Equal(a, b any) bool {
	return fmt.Sprint(deref(a)) == fmt.Sprint(deref(b))
}

func deref(a any) any {
	if a == nil {
		return nil
	}
	v := reflect.ValueOf(a)
	if v.Kind() == reflect.Ptr && !v.IsNil() {
		return v.Elem().Interface()
	}
	return a
}

// FindOne returns the single element of list for which pred(index) is true. Returns
// ErrNotFound when no element matches; on multiple matches it returns a zero T and an
// error wrapping ErrMultiple with the total count.
func FindOne[T any](list []T, pred func(int) bool) (T, error) {
	var (
		zero  T
		index int
		count int
	)
	for i := range list {
		if !pred(i) {
			continue
		}
		if count == 0 {
			index = i
		}
		count++
	}
	switch count {
	case 0:
		return zero, protocore.ErrNotFound
	case 1:
		return list[index], nil
	default:
		return zero, fmt.Errorf("%w: %d", protocore.ErrMultiple, count)
	}
}
