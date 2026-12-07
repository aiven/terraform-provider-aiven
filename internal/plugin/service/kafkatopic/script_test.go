package kafkatopic_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/kafkatopic"
	"github.com/avast/retry-go/v4"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"

	acc "github.com/aiven/terraform-provider-aiven/internal/acctest"
	"github.com/aiven/terraform-provider-aiven/internal/acctest/script"
)

// TestAccAivenKafkaTopic runs the testdata scripts against one Kafka service.
func TestAccAivenKafkaTopic(t *testing.T) {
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

	orgID := acc.OrganizationID()
	require.NotEmpty(t, orgID, "set AIVEN_ORGANIZATION_ID")

	script.RunDir(t, "testdata", script.Options{
		Vars: map[string]string{
			"project":         project,
			"service":         service,
			"organization_id": orgID,
		},
		Mask:         []string{"group_id", "owner_user_group_id"},
		CheckDestroy: checkDeleted,
	})
}

// checkDeleted checks the state's user groups are gone, and polls until its topics are: the
// delete doesn't wait for them.
func checkDeleted(st *terraform.State) error {
	client, err := acc.GetTestGenAivenClient()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	for key, r := range st.RootModule().Resources {
		if strings.HasPrefix(key, "data.") {
			continue
		}
		a := r.Primary.Attributes
		if r.Type == "aiven_organization_user_group" {
			_, err := client.UserGroupGet(ctx, a["organization_id"], a["group_id"])
			switch {
			case avngen.IsNotFound(err):
				continue
			case err != nil:
				return err
			}
			return fmt.Errorf("user group %s still exists", a["name"])
		}
		if r.Type != "aiven_kafka_topic" {
			continue
		}
		err := retry.Do(
			func() error {
				topics, err := client.ServiceKafkaTopicList(ctx, a["project"], a["service_name"])
				switch {
				case avngen.IsNotFound(err):
					return nil
				case err != nil:
					return err
				}
				if slices.ContainsFunc(topics, func(t kafkatopic.TopicOut) bool { return t.TopicName == a["topic_name"] }) {
					return fmt.Errorf("topic %s still exists", a["topic_name"])
				}
				return nil
			},
			retry.Context(ctx),
			retry.Delay(5*time.Second),
			retry.Attempts(0),
			retry.LastErrorOnly(true),
		)
		if err != nil {
			return err
		}
	}
	return nil
}
