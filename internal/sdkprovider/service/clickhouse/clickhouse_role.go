package clickhouse

import (
	"context"
	"fmt"

	"github.com/aiven/aiven-go-client/v2"
	avngen "github.com/aiven/go-client-codegen"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"

	"github.com/aiven/terraform-provider-aiven/internal/common"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
	"github.com/aiven/terraform-provider-aiven/internal/schemautil"
	"github.com/aiven/terraform-provider-aiven/internal/schemautil/userconfig"
)

var aivenClickhouseRoleSchema = map[string]*schema.Schema{
	"project":      schemautil.CommonSchemaProjectReference,
	"service_name": schemautil.CommonSchemaServiceNameReference,

	"role": {
		Type:        schema.TypeString,
		Required:    true,
		ForceNew:    true,
		Description: userconfig.Desc("The name of role.").ForceNew().Build(),
	},
}

func ResourceClickhouseRole() *schema.Resource {
	return &schema.Resource{
		Description: "Creates and manages ClickHouse roles.\n\n" +
			"A token with the `read_only` permission can run `terraform plan`. Creating and deleting run SQL queries, which require " +
			"`service:data:write` with `service:secrets:read` or `service:users:write`, or a project role such as `developer`.",
		CreateContext: resourceClickhouseRoleCreate,
		ReadContext:   common.WithGenClient(resourceClickhouseRoleRead),
		DeleteContext: resourceClickhouseRoleDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Timeouts: schemautil.DefaultResourceTimeouts(),

		Schema: aivenClickhouseRoleSchema,
	}
}

func resourceClickhouseRoleCreate(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	client := m.(*aiven.Client)

	projectName := d.Get("project").(string)
	serviceName := d.Get("service_name").(string)
	roleName := d.Get("role").(string)

	if err := CreateRole(ctx, client, projectName, serviceName, roleName); err != nil {
		return diag.FromErr(err)
	}

	d.SetId(protocore.BuildResourceID(projectName, serviceName, roleName))

	return common.WithGenClient(resourceClickhouseRoleRead)(ctx, d, m)
}

func resourceClickhouseRoleRead(ctx context.Context, d *schema.ResourceData, client avngen.Client) error {
	projectName, serviceName, roleName, err := schemautil.SplitResourceID3(d.Id())
	if err != nil {
		return err
	}

	exists, err := RoleExists(ctx, client, projectName, serviceName, roleName)
	if err != nil {
		return schemautil.ResourceReadHandleNotFound(err, d)
	}
	if !exists {
		if d.IsNewResource() {
			return fmt.Errorf("role %q not found", roleName)
		}
		d.SetId("")
		return nil
	}

	if err := d.Set("project", projectName); err != nil {
		return err
	}
	if err := d.Set("service_name", serviceName); err != nil {
		return err
	}
	return d.Set("role", roleName)
}

func resourceClickhouseRoleDelete(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	client := m.(*aiven.Client)

	projectName, serviceName, roleName, err := schemautil.SplitResourceID3(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}

	if err := DropRole(ctx, client, projectName, serviceName, roleName); err != nil {
		return diag.FromErr(err)
	}
	return nil
}
