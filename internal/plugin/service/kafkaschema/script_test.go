package kafkaschema_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"

	acc "github.com/aiven/terraform-provider-aiven/internal/acctest"
	"github.com/aiven/terraform-provider-aiven/internal/acctest/script"
)

// TestAccAivenKafkaSchema runs the testdata scripts against one Kafka service with the schema
// registry. They run in order, as some set the registry's global level. The lifecycle script
// creates its own service, to turn the registry off and on.
func TestAccAivenKafkaSchema(t *testing.T) {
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
		Vars:         map[string]string{"project": project, "service": service},
		Hide:         []string{"aiven_kafka"},
		CheckDestroy: checkSubjectsDeleted,
	})
}

// checkSubjectsDeleted checks the registry no longer lists the state's subjects: the delete is
// soft, so their versions stay behind.
func checkSubjectsDeleted(st *terraform.State) error {
	client, err := acc.GetTestGenAivenClient()
	if err != nil {
		return err
	}
	ctx := context.Background()
	for key, r := range st.RootModule().Resources {
		if r.Type != "aiven_kafka_schema" || strings.HasPrefix(key, "data.") {
			continue
		}
		a := r.Primary.Attributes
		subjects, err := client.ServiceSchemaRegistrySubjects(ctx, a["project"], a["service_name"])
		switch {
		case avngen.IsNotFound(err):
			continue
		case err != nil:
			return err
		}
		if slices.Contains(subjects, a["subject_name"]) {
			return fmt.Errorf("subject %s still exists", a["subject_name"])
		}
	}
	return nil
}
