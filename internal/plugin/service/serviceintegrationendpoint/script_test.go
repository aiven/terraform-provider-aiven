package serviceintegrationendpoint_test

import (
	"testing"

	acc "github.com/aiven/terraform-provider-aiven/internal/acctest"
	"github.com/aiven/terraform-provider-aiven/internal/acctest/script"
)

// TestAccAivenServiceIntegrationEndpointScripts runs the testdata scripts.
func TestAccAivenServiceIntegrationEndpointScripts(t *testing.T) {
	script.RunDir(t, "testdata", script.Options{
		Vars:         map[string]string{"project": acc.ProjectName()},
		Mask:         []string{"endpoint_id"},
		CheckDestroy: testAccCheckAivenServiceIntegraitonEndpointResourceDestroy,
	})
}
