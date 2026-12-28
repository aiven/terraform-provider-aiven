package pg_test

import (
	"testing"

	acc "github.com/aiven/terraform-provider-aiven/internal/acctest"
	"github.com/aiven/terraform-provider-aiven/internal/acctest/script"
)

// TestAccAivenPGScripts runs the testdata scripts. Each creates its own service.
func TestAccAivenPGScripts(t *testing.T) {
	script.RunDir(t, "testdata", script.Options{
		Vars: map[string]string{"project": acc.ProjectName()},
		// The hosts have a random shard, and the ports are random.
		Mask: []string{"host", "service_host", "port", "service_port"},
		// An update doesn't wait for the service to be running.
		Volatile:     []string{"aiven_pg.state"},
		CheckDestroy: acc.TestAccCheckAivenServiceResourceDestroy,
	})
}
