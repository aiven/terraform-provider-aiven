package kafka

import (
	"context"
	"fmt"

	avngen "github.com/aiven/go-client-codegen"

	"github.com/aiven/terraform-provider-aiven/internal/plugin/modifiers"
	"github.com/aiven/terraform-provider-aiven/internal/plugin/util/serviceutil"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

type operation = func(context.Context, avngen.Client, protocore.ResourceData) error

var svc = serviceutil.Service{Type: "kafka"}

var (
	expandModifier = svc.ExpandModifier
	modifyPlan     = svc.ModifyPlan
)

func init() {
	svc.Wrap(Resource, DataSource)
	Resource.Create = deleteDefaultACLs(Resource.Create)
}

// deleteDefaultACLs deletes the ACLs a new service has when default_acl = false, i.e., a wildcard Kafka ACL and Schema Registry ones.
func deleteDefaultACLs(create operation) operation {
	return func(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
		if err := create(ctx, client, d); err != nil || d.Get("default_acl").(bool) {
			return err
		}

		project, name := d.Get("project").(string), d.Get("service_name").(string)
		if _, err := client.ServiceKafkaAclDelete(ctx, project, name, "default"); err != nil && !avngen.IsNotFound(err) {
			return fmt.Errorf("cannot delete default wildcard kafka acl: %w", err)
		}

		for _, id := range []string{"default-sr-admin-config", "default-sr-admin-subject"} {
			_, err := client.ServiceSchemaRegistryAclDelete(ctx, project, name, id)
			if err != nil && !avngen.IsNotFound(err) {
				return fmt.Errorf("cannot delete `%s` kafka ACL for Schema Registry: %w", id, err)
			}
		}
		return nil
	}
}

// flattenModifier sets default_acl, which isn't in the API, for an imported service.
func flattenModifier(ctx context.Context, client avngen.Client) protocore.MapModifier {
	return modifiers.ComposeMapModifiers(svc.FlattenModifier(ctx, client), func(d protocore.ResourceData, dto map[string]any) error {
		if _, ok := d.GetOk("default_acl"); !ok {
			dto["default_acl"] = true
		}
		return nil
	})
}
