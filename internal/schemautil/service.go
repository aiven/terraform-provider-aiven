package schemautil

import (
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"

	"github.com/aiven/terraform-provider-aiven/internal/common"
)

// defaultTimeout is the default timeout for service operations. This is not a const because it can be changed during
// compile time with -ldflags "-X github.com/aiven/terraform-provider-aiven/internal/schemautil.defaultTimeout=30".
var defaultTimeout time.Duration = 20

func DefaultResourceTimeouts() *schema.ResourceTimeout {
	return &schema.ResourceTimeout{
		Create: schema.DefaultTimeout(defaultTimeout * time.Minute),
		Update: schema.DefaultTimeout(defaultTimeout * time.Minute),
		Delete: schema.DefaultTimeout(defaultTimeout * time.Minute),
		// DEPRECATED: Default timeout is deprecated.
		// The Plugin Framework does not support the Default timeout field.
		// This field will be removed in a future major version.
		// See: https://developer.hashicorp.com/terraform/plugin/framework/resources/timeouts
		Default: schema.DefaultTimeout(defaultTimeout * time.Minute),
		Read:    schema.DefaultTimeout(defaultTimeout * time.Minute),
	}
}

// GetDefaultTimeout returns the default timeout for service operations.
func GetDefaultTimeout() time.Duration {
	return defaultTimeout * time.Minute
}

// TODO: promote these to a `type ServiceType string` enum once the remaining
// SDKv2 service resources are migrated to the Plugin Framework. We attempted
// the retype but SDKv2 resource schemas and user-config glue pass the raw
// string through many APIs (`map[string]*schema.Schema` keys, `string + "_user_config"`
// concatenation, `*schema.ResourceData.Set/Get` keys), so the cascade of
// `string(...)` conversions made the diff too large to justify at this stage.
// Revisit after the plugin-framework migration shrinks that surface.
const (
	ServiceTypePG               = "pg"
	ServiceTypeCassandra        = "cassandra"
	ServiceTypeOpenSearch       = "opensearch"
	ServiceTypeGrafana          = "grafana"
	ServiceTypeMySQL            = "mysql"
	ServiceTypeKafka            = "kafka"
	ServiceTypeKafkaConnect     = "kafka_connect"
	ServiceTypeKafkaMirrormaker = "kafka_mirrormaker"
	ServiceTypeFlink            = "flink"
	ServiceTypeClickhouse       = "clickhouse"
	ServiceTypeThanos           = "thanos"
	ServiceTypeValkey           = "valkey"
)

// DefaultServiceUsername returns the default admin username managed by Aiven for a given service type.
// Different services use different default usernames (e.g., avnadmin, default, etc.).
func DefaultServiceUsername(serviceType string) string {
	switch serviceType {
	case ServiceTypeValkey:
		return "default"
	default:
		return "avnadmin" // most services use avnadmin
	}
}

func ResourceReadHandleNotFound(err error, d ResourceData) error {
	if err != nil && common.IsUnknownResource(err) && !d.IsNewResource() {
		d.SetId("")
		return nil
	}
	return err
}
