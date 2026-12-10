package protocore

import (
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// forbidden matches Terraform's libraries, the "tf" halves of resource packages,
// and the provider packages that pull them in transitively.
var forbidden = regexp.MustCompile(
	`^github\.com/hashicorp/(terraform-|hcl)|` +
		`^github\.com/aiven/terraform-provider-aiven/internal/(adapters/terraform|sdkprovider|common)\b|` +
		`^github\.com/aiven/terraform-provider-aiven/internal/(plugin|schemautil)$|` +
		`/tf$`,
)

// TestBulkhead checks the packages every tool shares.
func TestBulkhead(t *testing.T) {
	t.Parallel()

	for _, pkg := range []string{".", "./registry", "../plugin/modifiers"} {
		t.Run(pkg, func(t *testing.T) {
			t.Parallel()
			out, err := exec.CommandContext(t.Context(), "go", "list", "-deps", pkg).Output()
			require.NoError(t, err)
			deps := strings.Fields(string(out))
			var leaks []string
			for _, dep := range deps[:len(deps)-1] { // The package itself is last.
				if forbidden.MatchString(dep) {
					leaks = append(leaks, dep)
				}
			}
			require.Empty(t, leaks, "%s must not depend on Terraform code", pkg)
		})
	}
}
