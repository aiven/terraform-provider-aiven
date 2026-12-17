package valkeyuser_test

import (
	"context"
	"net/http"
	"sync/atomic"
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/service"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/stretchr/testify/mock"

	"github.com/aiven/terraform-provider-aiven/internal/plugin"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

// A provider upgrade can surface a list that was already present on the server
// when Terraform had no database option. Refresh must keep those restrictions.
func TestValkeyDatabasesOnRefresh(t *testing.T) {
	const config = `
resource "aiven_valkey_user" "example" {
  project      = "example"
  service_name = "valkey"
  username     = "reader"
}
`
	const project, name, user = "example", "valkey", "reader"
	defer protocore.SharedCache.ForgetService(project, name)
	client := avngen.NewMockClient(t)
	api := client.EXPECT()
	api.ServiceGet(mock.Anything, project, name).Return(&service.ServiceGetOut{
		ServiceType: "valkey", State: service.ServiceStateTypeRunning,
	}, nil)
	var exists, restricted atomic.Bool
	api.ServiceUserCreate(mock.Anything, project, name, mock.Anything).
		Run(func(context.Context, string, string, *service.ServiceUserCreateIn) { exists.Store(true) }).
		Return(&service.ServiceUserCreateOut{Username: user}, nil).Once()
	api.ServiceUserGet(mock.Anything, project, name, user, mock.Anything).RunAndReturn(
		func(context.Context, string, string, string, ...[2]string) (*service.ServiceUserGetOut, error) {
			if !exists.Load() {
				return nil, avngen.Error{Status: http.StatusNotFound}
			}
			result := &service.ServiceUserGetOut{Username: user, Password: "synthetic"}
			if restricted.Load() {
				result.AccessControl = &service.AccessControlOut{ValkeyAclDatabases: []string{"0", "3"}}
			}
			return result, nil
		})
	api.ServiceUserDelete(mock.Anything, project, name, user).Return(nil).Once()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: map[string]func() (tfprotov6.ProviderServer, error){
			"aiven": providerserver.NewProtocol6WithError(&plugin.AivenProvider{GenClient: client}),
		},
		PreventPostDestroyRefresh: true,
		Steps: []resource.TestStep{
			{Config: config},
			{
				PreConfig:          func() { restricted.Store(true) },
				Config:             config,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false,
			},
		},
	})
}
