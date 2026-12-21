package protocore

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestPlanRows ties PLAN.md to the tests: every row id starts a t.Run or a table case name, e.g., "R2: removed map".
func TestPlanRows(t *testing.T) {
	doc, err := os.ReadFile("PLAN.md")
	require.NoError(t, err)
	rows := make(map[string]bool)
	for _, m := range regexp.MustCompile(`(?m)^\| ([A-Z]+[0-9]+) +\|`).FindAllStringSubmatch(string(doc), -1) {
		rows[m[1]] = false
	}
	require.NotEmpty(t, rows)

	var extra []string
	caseID := regexp.MustCompile(`(?:t\.Run\(|name: +)"([A-Z]+[0-9]+): `)
	for _, dir := range []string{
		".",
		"../adapters/terraform",
		"../plugin/modifiers",
		"../../generators/plugin",
	} {
		files, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
		require.NoError(t, err)
		for _, f := range files {
			b, err := os.ReadFile(f)
			require.NoError(t, err)
			for _, m := range caseID.FindAllStringSubmatch(string(b), -1) {
				if _, ok := rows[m[1]]; !ok {
					extra = append(extra, m[1])
				}
				rows[m[1]] = true
			}
		}
	}

	var missing []string
	for id, tested := range rows {
		if !tested {
			missing = append(missing, id)
		}
	}
	require.Empty(t, missing, "PLAN.md rows without a test case")
	require.Empty(t, extra, "test case ids not in PLAN.md")
}
