// Package kafkaschemaconfiguration implements the aiven_kafka_schema_configuration resource and data source.
package kafkaschemaconfiguration

import (
	"context"
	"errors"
	"fmt"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/kafkaschemaregistry"

	"github.com/aiven/terraform-provider-aiven/internal/plugin/adapter"
)

var errRegistryDisabled = errors.New("schema registry is disabled")

func init() {
	ResourceOptions.Update = putCompatibilityLevel
}

// registryEnabled reads the service, not the cached readiness check: the registry may have been
// enabled earlier in the same apply.
func registryEnabled(ctx context.Context, client avngen.Client, d adapter.ResourceData) (bool, error) {
	svc, err := client.ServiceGet(ctx, d.Get("project").(string), d.Get("service_name").(string))
	if err != nil {
		return false, err
	}
	return svc.UserConfig["schema_registry"] == true, nil
}

func createView(ctx context.Context, client avngen.Client, d adapter.ResourceData) error {
	// Without a level, Create skips the PUT. Check here before Read starts polling a disabled registry.
	enabled, err := registryEnabled(ctx, client, d)
	if err != nil {
		return err
	}
	if !enabled {
		return errRegistryDisabled
	}
	if d.Get("compatibility_level") != "" {
		return putCompatibilityLevel(ctx, client, d)
	}
	return d.SetID(
		d.Get("project").(string),
		d.Get("service_name").(string),
	)
}

func readView(ctx context.Context, client avngen.Client, d adapter.ResourceData) error {
	// PUT confirms the level on the primary. A GET during the same apply can read a lagging replica.
	if d.HasPlan() && d.Get("compatibility_level") != "" {
		return nil
	}

	project := d.Get("project").(string)
	serviceName := d.Get("service_name").(string)

	enabled, err := registryEnabled(ctx, client, d)
	if err != nil {
		return err
	}
	if !enabled {
		return fmt.Errorf("%w: %w", adapter.ErrNotFound, errRegistryDisabled)
	}

	level, err := client.ServiceSchemaRegistryGlobalConfigGet(ctx, project, serviceName)
	if err != nil {
		return err
	}

	if err := d.Set("project", project); err != nil {
		return err
	}
	if err := d.Set("service_name", serviceName); err != nil {
		return err
	}
	if err := d.Set("compatibility_level", string(level)); err != nil {
		return err
	}
	return d.SetID(project, serviceName)
}

func putCompatibilityLevel(ctx context.Context, client avngen.Client, d adapter.ResourceData) error {
	id := d.ID()
	level := d.Get("compatibility_level").(string)
	// The generated view replaces the planned level with the value confirmed by the PUT.
	if err := updateView(ctx, client, d); err != nil {
		return err
	}
	if confirmed := d.Get("compatibility_level"); confirmed != level {
		return fmt.Errorf("schema registry returned compatibility level %q after setting %q", confirmed, level)
	}
	// Flatten rebuilds the ID. An SDK import may have used a different spelling.
	if id != "" && d.ID() != id {
		return d.SetID(id)
	}
	return nil
}

// deleteView resets the global compatibility level to BACKWARD. The API has no delete endpoint.
func deleteView(ctx context.Context, client avngen.Client, d adapter.ResourceData) error {
	project := d.Get("project").(string)
	serviceName := d.Get("service_name").(string)

	enabled, err := registryEnabled(ctx, client, d)
	if err != nil || !enabled {
		return err
	}

	_, err = client.ServiceSchemaRegistryGlobalConfigPut(
		ctx,
		project,
		serviceName,
		&kafkaschemaregistry.ServiceSchemaRegistryGlobalConfigPutIn{
			Compatibility: kafkaschemaregistry.CompatibilityTypeBackward,
		},
	)
	return err
}
