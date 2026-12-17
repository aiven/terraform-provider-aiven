package organizationapplicationusertoken_test

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sync/atomic"
	"testing"
	"time"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/applicationuser"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/stretchr/testify/mock"

	"github.com/aiven/terraform-provider-aiven/internal/plugin"
)

type failTokenRefresh struct{ next *atomic.Bool }

func (f failTokenRefresh) CheckPlan(context.Context, plancheck.CheckPlanRequest, *plancheck.CheckPlanResponse) {
	f.next.Store(true)
}

// Changing a timeout cannot change the token. Its full value is returned only at creation.
func TestTimeoutUpdateKeepsToken(t *testing.T) {
	const org, user, prefix = "example", "user", "prefix"
	const address = "aiven_organization_application_user_token.example"
	client := avngen.NewMockClient(t)
	api := client.EXPECT()
	api.ApplicationUserAccessTokenCreate(mock.Anything, org, user, mock.Anything).
		Return(&applicationuser.ApplicationUserAccessTokenCreateOut{TokenPrefix: prefix, FullToken: "example-value"}, nil).Once()
	var failNext atomic.Bool
	api.ApplicationUserAccessTokensList(mock.Anything, org, user).RunAndReturn(
		func(context.Context, string, string) ([]applicationuser.TokenOut, error) {
			if failNext.Swap(false) {
				return nil, errors.New("list failed after planning")
			}
			return []applicationuser.TokenOut{{TokenPrefix: prefix, CreateTime: time.Unix(1, 0).UTC(), ExtendWhenUsed: new(false)}}, nil
		})
	api.ApplicationUserAccessTokenDelete(mock.Anything, org, user, prefix).Return(nil).Once()

	config := func(timeout string) string {
		return fmt.Sprintf(`
resource "aiven_organization_application_user_token" "example" {
  organization_id = %q
  user_id         = %q
  timeouts {
    update = %q
  }
}
`, org, user, timeout)
	}
	check := resource.ComposeAggregateTestCheckFunc(
		resource.TestCheckResourceAttr(address, "token_prefix", prefix),
		resource.TestCheckResourceAttr(address, "full_token", "example-value"),
	)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: map[string]func() (tfprotov6.ProviderServer, error){
			"aiven": providerserver.NewProtocol6WithError(&plugin.AivenProvider{GenClient: client}),
		},
		PreventPostDestroyRefresh: true,
		Steps: []resource.TestStep{
			{Config: config("20m"), Check: check},
			{
				Config: config("21m"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{failTokenRefresh{&failNext}},
				},
				ExpectError: regexp.MustCompile("list failed after planning"),
			},
			// A subsequent refresh must still identify the same object.
			{Config: config("21m"), Check: check},
			{Config: config("22m"), Check: check},
		},
	})
}
