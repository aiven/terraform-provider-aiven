package kafkaschemaconfiguration_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	acc "github.com/aiven/terraform-provider-aiven/internal/acctest"
	"github.com/aiven/terraform-provider-aiven/internal/acctest/script"
)

// TestAccAivenKafkaSchemaConfiguration runs the testdata scripts against one Kafka service
// with the schema registry. They run in order, as they share the registry's global level.
func TestAccAivenKafkaSchemaConfiguration(t *testing.T) {
	project := acc.ProjectName()
	service := acc.RandName("kafka")
	ready := acc.CreateTestService(
		t,
		project,
		service,
		acc.WithServiceType("kafka"),
		acc.WithPlan("startup-4"),
		acc.WithCloud("google-europe-west1"),
		acc.WithUserConfig(map[string]any{"schema_registry": true}),
	)
	require.NoError(t, <-ready)

	script.RunDir(t, "testdata", script.Options{
		Vars: map[string]string{"project": project, "service": service},
	})
}
