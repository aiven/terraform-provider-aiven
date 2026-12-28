package valkeyuser_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	acc "github.com/aiven/terraform-provider-aiven/internal/acctest"
	"github.com/aiven/terraform-provider-aiven/internal/acctest/script"
)

// TestAccAivenValkeyUserScripts runs the testdata scripts against one Valkey service.
func TestAccAivenValkeyUserScripts(t *testing.T) {
	project := acc.ProjectName()
	service := acc.RandName("valkey")
	ready := acc.CreateTestService(
		t,
		project,
		service,
		acc.WithServiceType("valkey"),
		acc.WithPlan("startup-4"),
		acc.WithCloud("google-europe-west1"),
	)
	require.NoError(t, <-ready)

	script.RunDir(t, "testdata", script.Options{
		Vars:         map[string]string{"project": project, "service": service},
		CheckDestroy: testAccCheckAivenValkeyUserResourceDestroy,
	})
}
