package grafana_test

import (
	"testing"

	acc "github.com/aiven/terraform-provider-aiven/internal/acctest"
	"github.com/aiven/terraform-provider-aiven/internal/acctest/script"
)

// TestAccAivenGrafana runs the testdata scripts. Each creates its own services.
func TestAccAivenGrafana(t *testing.T) {
	script.RunDir(t, "testdata", script.Options{
		Vars: map[string]string{"project": acc.ProjectName()},
		// The hosts have a random shard, e.g. "name-project.e.aivencloud.com".
		Mask: []string{"aiven_project_vpc.project_vpc_id", "host", "service_host"},
		// An update doesn't wait for the service to be running.
		Volatile:     []string{"aiven_grafana.state"},
		CheckDestroy: acc.TestAccCheckAivenServiceResourceDestroy,
	})
}
