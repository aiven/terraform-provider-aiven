package acctest

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// UserPasswordKeptOptions configures TestAccServiceUserPasswordKept.
type UserPasswordKeptOptions struct {
	// ResourceType is the Terraform resource type, e.g., "aiven_valkey_user"
	ResourceType   string
	ServiceName    string
	UserName       string
	ServiceIsReady <-chan error
	CheckDestroy   resource.TestCheckFunc

	// Attributes is the resource-specific configuration the user is created with
	Attributes string

	// Updates are applied one by one, each must keep the generated password
	Updates []UserPasswordKeptUpdate
}

// UserPasswordKeptUpdate is a change of the resource-specific configuration.
type UserPasswordKeptUpdate struct {
	Attributes string
	Check      resource.TestCheckFunc
}

// TestAccServiceUserPasswordKept checks that updates unrelated to the password don't change it,
// neither in the state nor in Aiven, whether it's generated, custom, or write-only.
func TestAccServiceUserPasswordKept(t *testing.T, opts UserPasswordKeptOptions) {
	t.Helper()

	const (
		customPassword    = "acc-custom-Test$1234"
		writeOnlyPassword = "acc-write-only-Test$1234"
	)

	resourceName := opts.ResourceType + ".foo"
	attributes := opts.Attributes
	config := func(timeout, password string) string {
		return fmt.Sprintf(`
resource %[1]q "foo" {
  project      = %[2]q
  service_name = %[3]q
  username     = %[4]q
  %[5]s
  %[6]s

  timeouts {
    update = %[7]q
  }
}`, opts.ResourceType, ProjectName(), opts.ServiceName, opts.UserName, password, attributes, timeout)
	}

	custom := fmt.Sprintf("password = %q", customPassword)
	writeOnly := fmt.Sprintf("password_wo = %q\n  password_wo_version = 1", writeOnlyPassword)

	var generated string
	generatedKept := func(s *terraform.State) error {
		return TestAccPasswordHasCustomPassword(resourceName, generated)(s)
	}

	steps := []resource.TestStep{
		{
			PreConfig: func() {
				require.NoError(t, <-opts.ServiceIsReady)
			},
			Config: config("21m", ""),
			Check: resource.ComposeTestCheckFunc(
				TestAccPasswordHasGeneratedPassword(resourceName),
				resource.TestCheckResourceAttrWith(resourceName, "password", func(p string) error {
					generated = p
					return nil
				}),
			),
		},
		{
			// only the timeouts change
			Config: config("22m", ""),
			Check:  generatedKept,
		},
	}

	for _, u := range opts.Updates {
		// only the resource-specific attributes change
		attributes = u.Attributes
		checks := []resource.TestCheckFunc{generatedKept}
		if u.Check != nil {
			checks = append(checks, u.Check)
		}
		steps = append(steps, resource.TestStep{
			Config: config("22m", ""),
			Check:  resource.ComposeTestCheckFunc(checks...),
		})
	}

	steps = append(
		steps,
		resource.TestStep{
			Config: config("22m", custom),
			Check:  TestAccPasswordHasCustomPassword(resourceName, customPassword),
		},
		resource.TestStep{
			// only the password is removed from the configuration
			Config: config("22m", ""),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
			},
			Check: TestAccPasswordHasCustomPassword(resourceName, customPassword),
		},
		resource.TestStep{
			// the password is still not configured, and the timeouts change
			Config: config("23m", ""),
			Check:  TestAccPasswordHasCustomPassword(resourceName, customPassword),
		},
		resource.TestStep{
			Config: config("23m", writeOnly),
			Check: resource.ComposeTestCheckFunc(
				TestAccPasswordHasWOPassword(resourceName),
				TestAccPasswordMatches(resourceName, writeOnlyPassword),
			),
		},
		resource.TestStep{
			// password_wo_version doesn't change
			Config: config("24m", writeOnly),
			Check: resource.ComposeTestCheckFunc(
				TestAccPasswordHasWOPassword(resourceName),
				TestAccPasswordMatches(resourceName, writeOnlyPassword),
			),
		},
	)

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: TestProtoV6ProviderFactories,
		CheckDestroy:             opts.CheckDestroy,
		Steps:                    steps,
	})
}
