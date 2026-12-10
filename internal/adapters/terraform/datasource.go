package terraform

import (
	"context"
	"fmt"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"

	"github.com/aiven/terraform-provider-aiven/internal/plugin/providerdata"
	"github.com/aiven/terraform-provider-aiven/internal/plugin/util"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

// DataSourceOptions is a Terraform data source: the tool-neutral Resource, with DataSource set,
// and the Terraform-only hooks.
type DataSourceOptions struct {
	*protocore.Resource

	// Schema is the Terraform schema, Resource.Schema its neutral form.
	Schema func(ctx context.Context) schema.Schema

	// ConfigValidators implements datasource.DataSourceWithConfigValidators.
	// https://developer.hashicorp.com/terraform/plugin/framework/data-sources/validate-configuration#configvalidators-method
	ConfigValidators func(ctx context.Context, client avngen.Client) []datasource.ConfigValidator
}

func NewDataSource(options DataSourceOptions) datasource.DataSource {
	if options.Resource == nil || !options.DataSource {
		panic(fmt.Sprintf("%s: a data source needs a protocore.Resource with DataSource set", options.TypeName))
	}
	if err := options.Check(); err != nil {
		panic(err.Error())
	}
	return &datasourceAdapter{hub: protocore.New(nil, nil), datasource: options}
}

// NewLazyDataSource creates a lazy data source constructor.
// The provider.Provider.DataSources requires a function that returns a datasource.DataSource.
func NewLazyDataSource(options DataSourceOptions) func() datasource.DataSource {
	return func() datasource.DataSource {
		return NewDataSource(options)
	}
}

var (
	_ datasource.DataSource                     = (*datasourceAdapter)(nil)
	_ datasource.DataSourceWithConfigure        = (*datasourceAdapter)(nil)
	_ datasource.DataSourceWithValidateConfig   = (*datasourceAdapter)(nil)
	_ datasource.DataSourceWithConfigValidators = (*datasourceAdapter)(nil)
)

type datasourceAdapter struct {
	// Until Configure, client is nil and hub has no client: Terraform may validate before it.
	client     avngen.Client
	hub        *protocore.Hub
	datasource DataSourceOptions
}

func (a *datasourceAdapter) Configure(
	_ context.Context,
	req datasource.ConfigureRequest,
	rsp *datasource.ConfigureResponse,
) {
	if req.ProviderData == nil {
		// DF calls Configure many times, it might not contain the provider data yet.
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

func (a *datasourceAdapter) Metadata(
	_ context.Context,
	_ datasource.MetadataRequest,
	rsp *datasource.MetadataResponse,
) {
	rsp.TypeName = a.datasource.TypeName
}

func (a *datasourceAdapter) Schema(
	ctx context.Context,
	_ datasource.SchemaRequest,
	rsp *datasource.SchemaResponse,
) {
	rsp.Schema = a.datasource.Schema(ctx)
}

func (a *datasourceAdapter) Read(
	ctx context.Context,
	req datasource.ReadRequest,
	rsp *datasource.ReadResponse,
) {
	diags := &rsp.Diagnostics

	d, err := a.newResourceData(req.Config)
	if err != nil {
		diags.AddError("failed to create ResourceData", err.Error())
		return
	}

	ctx = WithWarnings(ctx, diags)
	_, err = a.hub.Read(ctx, a.datasource.Resource, d)
	if err != nil {
		diags.AddError("failed to read datasource", err.Error())
		return
	}

	rsp.State.Raw = tfValue(d)
}

func (a *datasourceAdapter) ValidateConfig(ctx context.Context, req datasource.ValidateConfigRequest, rsp *datasource.ValidateConfigResponse) {
	if a.datasource.Beta && !util.IsBeta() {
		rsp.Diagnostics.AddError(
			"Beta DataSource Not Enabled",
			fmt.Sprintf("The `%s` datasource is in beta. Set the `%s=true` environment variable to enable.", a.datasource.TypeName, util.AivenEnableBeta),
		)
		return
	}

	if a.datasource.ValidateConfig == nil {
		return
	}

	d, err := a.newResourceData(req.Config)
	if err != nil {
		rsp.Diagnostics.AddError("failed to create ResourceData", err.Error())
		return
	}

	diags := &rsp.Diagnostics
	// Some datasources might run API calls to validate the configuration.
	ctx = WithWarnings(ctx, diags)

	err = a.hub.Validate(ctx, a.datasource.Resource, d)
	if err != nil {
		diags.AddError("failed to validate config", err.Error())
		return
	}
}

func (a *datasourceAdapter) ConfigValidators(ctx context.Context) []datasource.ConfigValidator {
	if a.datasource.ConfigValidators == nil {
		return nil
	}
	return a.datasource.ConfigValidators(ctx, a.client)
}

func (a *datasourceAdapter) newResourceData(config tfsdk.Config) (*protocore.Data, error) {
	return a.datasource.NewData(WithConfig(config))
}
