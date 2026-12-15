package grafana_test

import (
	"testing"

	acc "github.com/aiven/terraform-provider-aiven/internal/acctest"
)

func TestAccAivenGrafana_WriteOnlyPassword(t *testing.T) {
	acc.TestAccCheckAivenServiceWriteOnlyPassword(t, acc.ServicePasswordTestOptions{
		ResourceType: "aiven_grafana",
		Username:     "avnadmin",
		Plan:         "startup-1", // Grafana uses startup-1 instead of startup-4
	})
}
