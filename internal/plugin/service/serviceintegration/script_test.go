package serviceintegration_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	acc "github.com/aiven/terraform-provider-aiven/internal/acctest"
	"github.com/aiven/terraform-provider-aiven/internal/acctest/script"
)

// TestAccAivenServiceIntegrationScripts runs the testdata scripts against one Kafka and one ClickHouse service.
func TestAccAivenServiceIntegrationScripts(t *testing.T) {
	project := acc.ProjectName()
	kafka, clickhouse := acc.RandName("kafka"), acc.RandName("clickhouse")
	kafkaReady := acc.CreateTestService(
		t,
		project,
		kafka,
		acc.WithServiceType("kafka"),
		acc.WithPlan("startup-4"),
		acc.WithCloud("google-europe-west1"),
	)
	clickhouseReady := acc.CreateTestService(
		t,
		project,
		clickhouse,
		acc.WithServiceType("clickhouse"),
		acc.WithPlan("startup-16"),
		acc.WithCloud("google-europe-west1"),
	)
	require.NoError(t, <-kafkaReady)
	require.NoError(t, <-clickhouseReady)

	script.RunDir(t, "testdata", script.Options{
		Vars:         map[string]string{"project": project, "kafka": kafka, "clickhouse": clickhouse},
		Mask:         []string{"integration_id"},
		CheckDestroy: testAccCheckAivenServiceIntegrationResourceDestroy,
	})
}
