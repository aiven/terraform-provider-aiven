package protocore

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// unitOnly are the PLAN.md rows no acceptance test can cover, with the reason.
var unitOnly = map[string]string{
	"R3": "the resources with an optional root bool or number build that request by hand, without Expand",
	"R6": "no resource has a root create-only field",
}

// TestPlanRows ties PLAN.md to the tests: every row id starts a t.Run or a table case name, e.g., "R2: removed map",
// and a step of an acceptance script, e.g., "## 3. R2, R12: remove the state".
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

	scripts, err := filepath.Glob("../plugin/service/*/testdata/*.md")
	require.NoError(t, err)
	steps := make(map[string]bool)
	stepIDs := regexp.MustCompile(`(?m)^## \d+\. ([A-Z]+[0-9]+(?:, [A-Z]+[0-9]+)*): `)
	for _, f := range scripts {
		b, err := os.ReadFile(f)
		require.NoError(t, err)
		for _, m := range stepIDs.FindAllStringSubmatch(string(b), -1) {
			for id := range strings.SplitSeq(m[1], ", ") {
				require.Contains(t, rows, id, "%s: a step id not in PLAN.md", f)
				steps[id] = true
			}
		}
	}
	for id := range rows {
		_, exempt := unitOnly[id]
		require.NotEqual(t, exempt, steps[id], "%s: want an acceptance script step, or a reason in unitOnly", id)
	}
}
