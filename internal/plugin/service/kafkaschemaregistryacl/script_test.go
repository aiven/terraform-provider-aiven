package kafkaschemaregistryacl_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/kafkaschemaregistry"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"

	acc "github.com/aiven/terraform-provider-aiven/internal/acctest"
	"github.com/aiven/terraform-provider-aiven/internal/acctest/script"
)

// TestAccAivenKafkaSchemaRegistryACL runs the testdata scripts against one Kafka service.
func TestAccAivenKafkaSchemaRegistryACL(t *testing.T) {
	project := acc.ProjectName()
	service := acc.RandName("kafka")
	ready := acc.CreateTestService(
		t,
		project,
		service,
		acc.WithServiceType("kafka"),
		acc.WithPlan("startup-4"),
		acc.WithCloud("google-europe-west1"),
	)
	require.NoError(t, <-ready)

	script.RunDir(t, "testdata", script.Options{
		Vars:         map[string]string{"project": project, "service": service},
		Mask:         []string{"acl_id"},
		CheckDestroy: checkACLsDeleted,
	})
}

// checkACLsDeleted checks the service no longer lists the state's ACLs.
func checkACLsDeleted(st *terraform.State) error {
	client, err := acc.GetTestGenAivenClient()
	if err != nil {
		return err
	}
	ctx := context.Background()
	for key, r := range st.RootModule().Resources {
		if r.Type != "aiven_kafka_schema_registry_acl" || strings.HasPrefix(key, "data.") {
			continue
		}
		a := r.Primary.Attributes
		acls, err := client.ServiceSchemaRegistryAclList(ctx, a["project"], a["service_name"])
		switch {
		case avngen.IsNotFound(err):
			continue
		case err != nil:
			return err
		}
		if slices.ContainsFunc(acls, func(acl kafkaschemaregistry.AclOut) bool {
			return acl.Id != nil && *acl.Id == a["acl_id"]
		}) {
			return fmt.Errorf("ACL %s still exists", r.Primary.ID)
		}
	}
	return nil
}
