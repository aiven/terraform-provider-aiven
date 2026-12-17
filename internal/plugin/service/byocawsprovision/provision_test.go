package byocawsprovision_test

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/byoc"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/plugin"
	"github.com/aiven/terraform-provider-aiven/internal/plugin/service/byocawsprovision"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func TestBYOCProvisionReplacement(t *testing.T) {
	t.Setenv("PROVIDER_AIVEN_ENABLE_BETA", "true")
	const (
		org   = "org1234567890"
		first = "00000000-0000-4000-8000-000000000001"
		next  = "00000000-0000-4000-8000-000000000abc"
		taken = "00000000-0000-4000-8000-000000000002"
		role  = "arn:aws:iam::000000000000:role/fixture"
	)
	client := avngen.NewMockClient(t)
	api := client.EXPECT()
	for _, id := range []string{first, next} {
		var started, deleted atomic.Bool
		env := &byoc.CustomCloudEnvironmentGetOut{
			CustomCloudEnvironmentId: id,
			State:                    byoc.CustomCloudEnvironmentStateTypeActive,
			AWSIamRoleArn:            new(role),
		}
		api.CustomCloudEnvironmentProvision(mock.Anything, org, id, mock.Anything).Run(
			func(context.Context, string, string, *byoc.CustomCloudEnvironmentProvisionIn) {
				started.Store(true)
			}).Return(&byoc.CustomCloudEnvironmentProvisionOut{
			CustomCloudEnvironmentId: id,
			State:                    byoc.CustomCloudEnvironmentStateTypeValidating,
			AWSIamRoleArn:            new(role),
		}, nil).Once()
		api.CustomCloudEnvironmentGet(mock.Anything, org, id).RunAndReturn(
			func(context.Context, string, string) (*byoc.CustomCloudEnvironmentGetOut, error) {
				if deleted.Load() {
					return nil, avngen.Error{Status: http.StatusNotFound}
				}
				if !started.Load() {
					return &byoc.CustomCloudEnvironmentGetOut{
						CustomCloudEnvironmentId: id, State: byoc.CustomCloudEnvironmentStateTypeDraft,
					}, nil
				}
				return env, nil
			})
		api.CustomCloudEnvironmentDelete(mock.Anything, org, id).Run(
			func(context.Context, string, string) { deleted.Store(true) }).Return(nil).Once()
	}

	api.CustomCloudEnvironmentGet(mock.Anything, org, taken).Return(&byoc.CustomCloudEnvironmentGetOut{
		CustomCloudEnvironmentId: taken,
		State:                    byoc.CustomCloudEnvironmentStateTypeActive,
		AWSIamRoleArn:            new(role),
	}, nil).Maybe()

	config := func(id, description, arn string) string {
		return fmt.Sprintf(`
resource "terraform_data" "role" {
  input = {
    arn         = %q
    description = %q
  }
}

resource "aiven_byoc_aws_provision" "test" {
  organization_id             = %q
  custom_cloud_environment_id = %q
  aws_iam_role_arn            = %s

  lifecycle {
    create_before_destroy = true
  }
}
`, role, description, org, id, arn)
	}
	const computed = "terraform_data.role.output.arn"
	rejected := regexp.MustCompile(`cannot replace.+same environment`)
	original := config(next, "old", computed)
	unknown := regexp.MustCompile(`cannot verify.+different environment`)
	withComputed := func(config, value string) string {
		return strings.Replace(config, fmt.Sprintf("%q", value), "terraform_data.env.output", 1) +
			fmt.Sprintf(`
resource "terraform_data" "env" { input = "%s" }
`, value)
	}
	triggered := strings.Replace(original, "create_before_destroy = true", `create_before_destroy = true
    replace_triggered_by  = [terraform_data.generation]`, 1) + `
resource "terraform_data" "generation" { input = 1 }
`
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: map[string]func() (tfprotov6.ProviderServer, error){
			"aiven": providerserver.NewProtocol6WithError(&plugin.AivenProvider{GenClient: client}),
		},
		PreventPostDestroyRefresh: true,
		Steps: []resource.TestStep{
			{Config: config(first, "old", computed)},
			{
				Config: original,
				Check:  resource.TestCheckResourceAttr("aiven_byoc_aws_provision.test", "id", org+"/"+next),
			},
			// A change to an unrelated field makes the unchanged ARN unknown during planning.
			{Config: config(next, "new", computed), PlanOnly: true, ExpectError: rejected},
			{Config: config(next, "old", `"`+role+`-other"`), PlanOnly: true, ExpectError: rejected},
			{Config: config(strings.ToUpper(next), "old", computed), PlanOnly: true, ExpectError: rejected},
			// Environments cannot change organizations. The same UUID under
			// a different organization is an invalid destination.
			{Config: strings.Replace(original, org, "org0987654321", 1), PlanOnly: true, ExpectError: rejected},
			{Config: strings.Replace(withComputed(original, next), org, "org0987654321", 1), PlanOnly: true, ExpectError: unknown},
			// A new expression can resolve to the original ID.
			{Config: withComputed(original, next), PlanOnly: true, ExpectError: unknown},
			{Config: withComputed(original, org), PlanOnly: true, ExpectError: rejected},
			{Config: withComputed(config(first, "old", computed), org), PlanOnly: true, ExpectError: unknown},
			{Config: config(taken, "old", computed), PlanOnly: true, ExpectError: regexp.MustCompile(`already\s+active`)},
			{Config: config(first, "old", computed), PlanOnly: true, ExpectError: regexp.MustCompile("cannot verify.*environment")},
			{Config: triggered},
			{Config: strings.Replace(triggered, "input = 1", "input = 2", 1), PlanOnly: true, ExpectError: rejected},
		},
	})
}

// A different IAM role must not trigger provisioning of an active environment.
func TestProvisionPreconditions(t *testing.T) {
	t.Parallel()
	const (
		org  = "org1234567890"
		id   = "00000000-0000-4000-8000-000000000abc"
		role = "arn:aws:iam::000000000000:role/fixture"
	)
	for _, state := range []byoc.CustomCloudEnvironmentStateType{
		byoc.CustomCloudEnvironmentStateTypeActive,
		byoc.CustomCloudEnvironmentStateTypeValidating,
		byoc.CustomCloudEnvironmentStateTypeCreating,
		byoc.CustomCloudEnvironmentStateTypeReconnecting,
		byoc.CustomCloudEnvironmentStateTypeDeleting,
		byoc.CustomCloudEnvironmentStateTypeDeletionFailed,
		byoc.CustomCloudEnvironmentStateTypeDisconnected,
		byoc.CustomCloudEnvironmentStateTypeDraft,
		byoc.CustomCloudEnvironmentStateTypeCreationFailed,
	} {
		t.Run(string(state), func(t *testing.T) {
			t.Parallel()
			r := byocawsprovision.Resource
			plan := map[string]any{"organization_id": org, "custom_cloud_environment_id": id, "aws_iam_role_arn": role}
			d, err := r.NewData(protocore.WithPlan(plan), protocore.WithConfig(plan, plan))
			require.NoError(t, err)
			client := avngen.NewMockClient(t)
			env := &byoc.CustomCloudEnvironmentGetOut{
				CustomCloudEnvironmentId: id, State: state, AWSIamRoleArn: new(role + "-old"),
			}
			client.EXPECT().CustomCloudEnvironmentGet(mock.Anything, org, id).Return(env, nil).Twice()
			retry := state == byoc.CustomCloudEnvironmentStateTypeDraft || state == byoc.CustomCloudEnvironmentStateTypeCreationFailed
			// A previous run can time out after the environment starts provisioning.
			// On the next plan catch that before Terraform replaces the original role.
			hub := protocore.New(client, &protocore.Cache{})
			err = hub.ModifyPlan(t.Context(), r, d)
			if retry {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, string(state))
			}
			conflict := avngen.Error{Status: http.StatusConflict, Message: "provisioning conflict"}
			if retry {
				client.EXPECT().CustomCloudEnvironmentProvision(mock.Anything, org, id, mock.Anything).Return(nil, conflict).Once()
				client.EXPECT().CustomCloudEnvironmentGet(mock.Anything, org, id).Return(&byoc.CustomCloudEnvironmentGetOut{
					CustomCloudEnvironmentId: id, State: byoc.CustomCloudEnvironmentStateTypeActive, AWSIamRoleArn: new(role),
				}, nil).Maybe()
			}

			var saved bool
			err = hub.Create(t.Context(), r, d, func() { saved = true })
			if retry {
				require.ErrorIs(t, err, conflict)
			} else {
				require.ErrorContains(t, err, string(state))
			}
			require.False(t, saved)
			require.Empty(t, d.ID())
		})
	}
}
