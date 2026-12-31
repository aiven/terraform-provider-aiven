package organizationaddress_test

import (
	"testing"

	acc "github.com/aiven/terraform-provider-aiven/internal/acctest"
	"github.com/aiven/terraform-provider-aiven/internal/acctest/script"
)

// TestAccAivenOrganizationAddressScripts runs the testdata scripts.
func TestAccAivenOrganizationAddressScripts(t *testing.T) {
	script.RunDir(t, "testdata", script.Options{
		Vars: map[string]string{"organization": acc.OrganizationName()},
		Mask: []string{"address_id", "organization_id"},
		Hide: []string{"aiven_organization"},
	})
}
