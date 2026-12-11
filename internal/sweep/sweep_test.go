package sweep_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/require"

	_ "github.com/aiven/terraform-provider-aiven/internal/plugin/service/connectionpool/tf"
	_ "github.com/aiven/terraform-provider-aiven/internal/plugin/service/grafana/tf"
	_ "github.com/aiven/terraform-provider-aiven/internal/plugin/service/mysql/tf"
	_ "github.com/aiven/terraform-provider-aiven/internal/plugin/service/pg/tf"
	_ "github.com/aiven/terraform-provider-aiven/internal/plugin/service/staticip/tf"
	_ "github.com/aiven/terraform-provider-aiven/internal/plugin/service/thanos/tf"
	_ "github.com/aiven/terraform-provider-aiven/internal/plugin/service/valkey/tf"
	"github.com/aiven/terraform-provider-aiven/internal/plugin/util"
	"github.com/aiven/terraform-provider-aiven/internal/sdkprovider/provider"
	_ "github.com/aiven/terraform-provider-aiven/internal/sdkprovider/service/account"
	_ "github.com/aiven/terraform-provider-aiven/internal/sdkprovider/service/clickhouse"
	_ "github.com/aiven/terraform-provider-aiven/internal/sdkprovider/service/flink"
	_ "github.com/aiven/terraform-provider-aiven/internal/sdkprovider/service/kafka"
	_ "github.com/aiven/terraform-provider-aiven/internal/sdkprovider/service/opensearch"
	_ "github.com/aiven/terraform-provider-aiven/internal/sdkprovider/service/organization"
	_ "github.com/aiven/terraform-provider-aiven/internal/sdkprovider/service/project"
	_ "github.com/aiven/terraform-provider-aiven/internal/sdkprovider/service/serviceintegration"
	_ "github.com/aiven/terraform-provider-aiven/internal/sdkprovider/service/vpc"

	// Plugin framework sweepers
	_ "github.com/aiven/terraform-provider-aiven/internal/plugin/service/governanceaccess/tf"
	_ "github.com/aiven/terraform-provider-aiven/internal/plugin/service/kafkaconnectcustompluginfile/tf"
	_ "github.com/aiven/terraform-provider-aiven/internal/plugin/service/organizationaddress/tf"
	_ "github.com/aiven/terraform-provider-aiven/internal/plugin/service/organizationapplicationusertoken/tf"
	_ "github.com/aiven/terraform-provider-aiven/internal/plugin/service/organizationusergroup/tf"
	_ "github.com/aiven/terraform-provider-aiven/internal/plugin/service/organizationusergroupmember/tf"
	_ "github.com/aiven/terraform-provider-aiven/internal/plugin/service/upgradestep/tf"
	_ "github.com/aiven/terraform-provider-aiven/internal/plugin/vpc/tf"
	"github.com/aiven/terraform-provider-aiven/internal/sweep"
)

func TestMain(m *testing.M) {
	resource.TestMain(m)
}

// knownMissingSweepers returns a list of resources for which we don't have sweepers for a reason.
func knownMissingSweepers() []string {
	// These are resources for which we don't have sweepers.
	// When a correcponding serivce will be deleted, for example Kafka,
	// all the associated resources will be deleted as well, like Kafka ACLs, topics, etc.
	// Therefore, we don't need to have sweepers for them.
	return []string{
		"aiven_azure_privatelink_connection_approval",
		"aiven_cassandra_user",
		"aiven_clickhouse_database",
		"aiven_clickhouse_grant",
		"aiven_clickhouse_role",
		"aiven_clickhouse_user",
		"aiven_flink_application",
		"aiven_flink_application_deployment",
		"aiven_flink_application_version",
		"aiven_flink_jar_application",
		"aiven_flink_jar_application_deployment",
		"aiven_flink_jar_application_version",
		"aiven_gcp_privatelink_connection_approval",
		"aiven_kafka_acl",
		"aiven_kafka_native_acl",
		"aiven_kafka_quota",
		"aiven_kafka_schema",
		"aiven_kafka_schema_configuration",
		"aiven_kafka_schema_registry_acl",
		"aiven_kafka_topic",
		"aiven_kafka_user",
		"aiven_mysql_database",
		"aiven_mysql_user",
		"aiven_opensearch_acl_config",
		"aiven_opensearch_acl_rule",
		"aiven_opensearch_security_plugin_config",
		"aiven_opensearch_user",
		"aiven_organization_permission",
		"aiven_pg_database",
		"aiven_pg_user",
		"aiven_valkey_user",
	}
}

// TestCheckSweepers checks that we have sweepers for all the resources.
func TestCheckSweepers(t *testing.T) {
	t.Setenv(util.AivenEnableBeta, "true") // enable beta resources

	p, err := provider.Provider("test")
	require.NoError(t, err)

	resourceMap := p.ResourcesMap
	allResources := slices.Collect(maps.Keys(resourceMap))
	allSweepers := sweep.GetTestSweepersResources()
	missingSweepers := knownMissingSweepers()

	var missing []string
	for _, r := range allResources {
		if !slices.Contains(allSweepers, r) && !slices.Contains(missingSweepers, r) {
			missing = append(missing, r)
		}
	}

	if len(missing) > 0 {
		t.Errorf("missing sweepers for resources: %v", missing)
	}
}
