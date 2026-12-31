// Package kafkaschemaconfiguration implements the aiven_kafka_schema_configuration resource and data source.
package kafkaschemaconfiguration

import (
	"context"
	"errors"
	"fmt"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/kafkaschemaregistry"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

var errRegistryDisabled = errors.New("schema registry is disabled")

func init() {
	// A read right after the PUT can still return the previous level.
	Resource.RefreshStateCheck = func(d protocore.ResourceData) error {
		want, ok := d.GetConfigOk("compatibility_level")
		if got := d.Get("compatibility_level"); ok && got != want {
			return fmt.Errorf("%w: compatibility level is %q, want %q", protocore.ErrRefreshStateDesired, got, want)
		}
		return nil
	}
}

// registryEnabled reads the service, not the cached readiness check: the registry may have been
// enabled earlier in the same apply.
func registryEnabled(ctx context.Context, client avngen.Client, d protocore.ResourceData) (bool, error) {
	svc, err := client.ServiceGet(ctx, d.Get("project").(string), d.Get("service_name").(string))
	if err != nil {
		return false, err
	}
	return svc.UserConfig["schema_registry"] == true, nil
}

func createView(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	// Without a level, Create makes no API call, and Read would poll a disabled registry until the timeout.
	enabled, err := registryEnabled(ctx, client, d)
	if err != nil {
		return err
	}
	if !enabled {
		return errRegistryDisabled
	}
	if err := putCompatibilityLevel(ctx, client, d); err != nil {
		return err
	}
	return d.SetID(
		d.Get("project").(string),
		d.Get("service_name").(string),
	)
}

func updateView(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	if !d.HasChange("compatibility_level") {
		return protocore.ErrNoChanges
	}
	return putCompatibilityLevel(ctx, client, d)
}

func readView(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	project := d.Get("project").(string)
	serviceName := d.Get("service_name").(string)

	enabled, err := registryEnabled(ctx, client, d)
	if err != nil {
		return err
	}
	if !enabled {
		return fmt.Errorf("%w: %w", protocore.ErrNotFound, errRegistryDisabled)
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

func putCompatibilityLevel(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
	level := d.Get("compatibility_level").(string)
	if level == "" {
		return nil
	}
	project := d.Get("project").(string)
	serviceName := d.Get("service_name").(string)
	_, err := client.ServiceSchemaRegistryGlobalConfigPut(
		ctx,
		project,
		serviceName,
		&kafkaschemaregistry.ServiceSchemaRegistryGlobalConfigPutIn{
			Compatibility: kafkaschemaregistry.CompatibilityType(level),
		},
	)
	return err
}

// deleteView resets the global compatibility level to BACKWARD. The API has no delete endpoint.
func deleteView(ctx context.Context, client avngen.Client, d protocore.ResourceData) error {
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
