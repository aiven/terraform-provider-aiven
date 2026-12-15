package main

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/acctest/script/format"
)

const (
	setup = "## 1. Set up\n\n```console\n$ terraform apply\n```\n\n" +
		"```hcl\nvalue = \"private-config\"\n```\n\n```diff output\nplan: no changes\n```\n\n"
	edit = setup + "## 2. Edit the address\n\n```console\n$ terraform apply\n```\n\n" +
		"```diff\n- old\n+ new\n```\n\n```diff output\nplan: ~ update aiven_example.test\n"
	failedEdit    = edit + "error: arbitrary diagnostic\n```\n"
	completedEdit = edit + "api: ServiceEdit PUT /private-path\nstate: aiven_example.test\n+ address = \"private-value\"\n```\n"
)

// Feed the actual parser and the same trace shape as RunUnit. An HTTP attempt
// can be absent from the accepted writes even when the script passed.
func comparisonPair(t *testing.T, before, after string) (comparison, trace) {
	t.Helper()
	var doc comparison
	run := func(rev *extraction[expectation], script string) []format.TraceStep {
		t.Helper()
		if script == "" {
			return nil
		}
		require.NoError(t, addScript(rev, scriptPath, script))
		var rows []format.TraceStep
		for _, s := range rev.Entities {
			calls := []format.Call{{Method: "GET", Operation: "ServiceList"}}
			if s.Data.Writes["ServiceEdit"] > 0 {
				calls = append(calls, format.Call{Method: "PUT", Operation: "ServiceEdit"})
			}
			rows = append(rows, format.TraceStep{Line: s.Evidence[0].Location.Line, Title: s.Data.Title, Command: format.Apply, Calls: calls})
		}
		return rows
	}
	left, right := run(&doc.Before.Extraction, before), run(&doc.After.Extraction, after)
	return doc, newTrace(scriptPath, right, left)
}

func summaryMarkdown(t *testing.T, doc comparison, traces ...trace) string {
	t.Helper()
	var out strings.Builder
	require.NoError(t, doc.report(traces).render(&out, false))
	intro, _, _ := strings.Cut(out.String(), "## Terraform script expectations")
	return intro
}

func TestScriptSummary(t *testing.T) {
	t.Run("a passing test can expect a failed apply", func(t *testing.T) {
		doc, tr := comparisonPair(t, failedEdit, completedEdit)
		doc.Before.Provenance.Revision.Kind = "commit"
		doc.After.Provenance.Revision.Kind = "commit"
		doc.Before.Provenance.Revision.Commit = strings.Repeat("a", 40)
		doc.After.Provenance.Revision.Commit = strings.Repeat("b", 40)
		md := summaryMarkdown(t, doc, tr)
		require.Contains(t, md, "Edit the address")
		require.Contains(t, md, "Apply now succeeds in the local test")
		require.Contains(t, md, "Both plans show update")
		require.Contains(t, md, "PUT Edit")
		require.Contains(t, md, "0 → 1")
		require.Contains(t, md, strings.Repeat("b", 40)+"/"+scriptPath)
		require.NotContains(t, md, "arbitrary diagnostic")
		require.NotContains(t, md, "private-")
	})
	t.Run("a new attempt is visible even with identical Markdown", func(t *testing.T) {
		doc, tr := comparisonPair(t, completedEdit, completedEdit)
		tr.Steps[1].Groups = append(tr.Steps[1].Groups, requestGroup{Call: format.Call{
			Method: "POST", Operation: "PreviouslyUnknownCall",
		}, Attempts: 1})
		md := summaryMarkdown(t, doc, tr)
		intro, _, _ := strings.Cut(md, "<details>")
		require.Contains(t, intro, "POST PreviouslyUnknownCall")
		require.Contains(t, intro, "0 → 1")
		require.Contains(t, intro, "recorded result is unchanged")
		require.NotContains(t, intro, "succeeds")
	})
	t.Run("changed setup prevents attributing a difference to the provider", func(t *testing.T) {
		doc, tr := comparisonPair(t, failedEdit, strings.Replace(completedEdit, "private-config", "different", 1))
		md := summaryMarkdown(t, doc, tr)
		require.Contains(t, md, "inputs")
		require.NotContains(t, md, "now succeeds")
		require.NotContains(t, md, "0 → 1")
	})
	t.Run("changing a later step leaves earlier pairs comparable", func(t *testing.T) {
		doc, tr := comparisonPair(t, failedEdit, completedEdit+"\n## 3. Check\n\n```console\n$ terraform plan\n```\n")
		tr.Steps[2].Command = "plan"
		md := summaryMarkdown(t, doc, tr)
		require.Contains(t, md, "Apply now succeeds")
		require.Contains(t, md, "1 new step")
	})
	t.Run("a new plan in the middle preserves the next recorded replacement change", func(t *testing.T) {
		const check = "## 2. Extra plan\n\n```console\n$ terraform plan\n```\n\n"
		before := strings.Replace(completedEdit, "~ update", "-/+ replace", 1)
		after := strings.NewReplacer("## 2. Edit", check+"## 3. Edit", "plan: ~ update aiven_example.test\n", "").Replace(failedEdit)
		doc, tr := comparisonPair(t, before, after)
		tr.Steps[1].Command = "plan"
		md := summaryMarkdown(t, doc, tr)
		require.Contains(t, md, "expects terraform apply to fail")
		require.Contains(t, md, "replace aiven_example.test")
		require.Contains(t, md, "inputs")
		require.Contains(t, md, "Expectations only (different inputs or step order)")
		require.NotContains(t, md, "returns the expected error")
		require.NotContains(t, md, "1 → 0")
	})
	t.Run("two successful traces can prove that no API calls were made", func(t *testing.T) {
		before := strings.Replace(setup, "plan: no changes", "plan: + create aiven_example.test", 1)
		after := strings.Replace(setup, "plan: no changes", "error: invalid name", 1)
		doc, tr := comparisonPair(t, before, after)
		tr.Before[0].Groups = nil
		tr.Steps[0].Groups = nil
		md := summaryMarkdown(t, doc, tr)
		require.Contains(t, md, "create aiven_example.test")
		require.Contains(t, md, "returns the expected error in the local test")
		require.Contains(t, md, "Neither run made an API request")
	})
	t.Run("new scripts do not contribute to the edit delta", func(t *testing.T) {
		doc, tr := comparisonPair(t, failedEdit, completedEdit)
		const file = "internal/plugin/service/example/testdata/new.md"
		require.NoError(t, addScript(&doc.After.Extraction, file, completedEdit))
		md := summaryMarkdown(t, doc, tr, trace{File: file, Steps: tr.Steps})
		require.Contains(t, md, "2 matched steps")
		require.Contains(t, md, "2 new steps")
		require.Contains(t, md, "| PUT Edit | 0 → 1 | 0 → 1 | 1 |")
		require.NotContains(t, md, "0 → 2")
	})
	t.Run("an operation seen only on a different step has a meaningful zero here", func(t *testing.T) {
		doc, tr := comparisonPair(t, failedEdit, completedEdit)
		grant := requestGroup{Call: format.Call{Method: "POST", Operation: "ServiceGrant"}, Attempts: 1}
		tr.Before[0].Groups = append(tr.Before[0].Groups, grant)
		tr.Steps[0].Groups = append(tr.Steps[0].Groups, grant)
		md := summaryMarkdown(t, doc, tr)
		require.Contains(t, md, "| POST Grant | 0 → 0 | 1 → 1 |")
	})
	t.Run("an accepted write can disappear even with the same attempts", func(t *testing.T) {
		doc, tr := comparisonPair(t, completedEdit, strings.Replace(completedEdit, "api: ServiceEdit PUT /private-path\n", "", 1))
		tr.Steps[1].Groups = tr.Before[1].Groups
		md := summaryMarkdown(t, doc, tr)
		require.Contains(t, md, "Removed from recorded writes")
		require.Contains(t, md, "ServiceEdit")
		require.NotContains(t, md, "1 → 0")
	})
	t.Run("losing a state change stays visible", func(t *testing.T) {
		doc, tr := comparisonPair(t, completedEdit, strings.Replace(completedEdit, "+ address = \"private-value\"\n", "", 1))
		md := summaryMarkdown(t, doc, tr)
		require.Contains(t, md, "address")
		require.Contains(t, md, "No longer in the state diff")
	})
	t.Run("head and baseline use different IDs for the same script location", func(t *testing.T) {
		doc, tr := comparisonPair(t, completedEdit, completedEdit)
		tr.Steps[1].Groups[1].Operation = "ServicePublish"
		md := summaryMarkdown(t, doc, tr)
		require.Contains(t, md, "PUT Publish")
		require.Contains(t, md, "PUT Edit")
	})
	t.Run("a change in polling alone is quiet", func(t *testing.T) {
		doc, tr := comparisonPair(t, completedEdit, completedEdit)
		tr.Steps[1].Groups[0].Attempts++
		report := doc.report([]trace{tr})
		var job, full strings.Builder
		require.NoError(t, report.render(&job, false))
		require.NoError(t, report.render(&full, true))
		require.NotContains(t, job.String(), "## Terraform script review")
		require.Contains(t, job.String(), "<summary>Local API requests · 1 step with a different sequence</summary>")
		intro, details, _ := strings.Cut(job.String(), "<details>")
		require.NotContains(t, intro, "GET List")
		require.Contains(t, details, "GET List ×2")
		require.Contains(t, details, "</details>")
		require.NotContains(t, full.String(), "<details>")
		require.Contains(t, full.String(), "GET List ×2")
	})
	t.Run("a step change is visible despite unchanged totals", func(t *testing.T) {
		doc, tr := comparisonPair(t, completedEdit, completedEdit)
		tr.Steps[1].Groups, tr.Steps[0].Groups = tr.Steps[0].Groups, tr.Steps[1].Groups
		md := summaryMarkdown(t, doc, tr)
		require.Contains(t, md, "Set up")
		require.Contains(t, md, "Edit the address")
		require.Contains(t, md, "1 → 0")
		require.Contains(t, md, "0 → 1")
	})
	t.Run("an unrelated PR only ran the current test", func(t *testing.T) {
		doc, tr := comparisonPair(t, completedEdit, completedEdit)
		tr.Before = nil
		require.Empty(t, summaryMarkdown(t, doc, tr))
	})
	t.Run("a head-only request without a recorded write is an observation", func(t *testing.T) {
		doc, tr := comparisonPair(t, completedEdit, completedEdit)
		tr.Before = nil
		tr.Steps[1].Groups = append(tr.Steps[1].Groups, requestGroup{
			Call: format.Call{Method: "POST", Operation: "ServiceGrant"}, Attempts: 1,
		})
		md := summaryMarkdown(t, doc, tr)
		require.Contains(t, md, "POST Grant")
		require.Contains(t, md, "no matching recorded write")
		require.Contains(t, md, "Earlier attempts are unknown")
		require.NotContains(t, md, "0 →")
		require.NotContains(t, md, "New request")
	})
	t.Run("read-only POSTs are not missing writes", func(t *testing.T) {
		doc, tr := comparisonPair(t, completedEdit, completedEdit)
		tr.Before = nil
		tr.Steps[1].Groups = append(tr.Steps[1].Groups, requestGroup{
			Call: format.Call{Method: "POST", Operation: "ServiceKafkaTopicListV2"}, Attempts: 1,
		})
		require.Empty(t, summaryMarkdown(t, doc, tr))
	})
	t.Run("a write rejected on purpose needs no matching accepted write", func(t *testing.T) {
		doc, tr := comparisonPair(t, failedEdit, failedEdit)
		tr.Before = nil
		tr.Steps[1].Groups = append(tr.Steps[1].Groups, requestGroup{
			Call: format.Call{Method: "PUT", Operation: "ServiceEdit"}, Attempts: 1,
		})
		require.Empty(t, summaryMarkdown(t, doc, tr))
	})
	t.Run("a removed test loses coverage", func(t *testing.T) {
		doc, tr := comparisonPair(t, completedEdit, "")
		md := summaryMarkdown(t, doc, tr)
		require.Contains(t, md, "2 removed steps")
		require.NotContains(t, md, "1 → 0")
	})
	t.Run("missing and mismatched observations never establish zero", func(t *testing.T) {
		for _, change := range []func(*trace){
			func(tr *trace) { tr.Before = nil },
			func(tr *trace) { tr.Steps = nil },
			func(tr *trace) { tr.Steps[1].Title = "Different step" },
			func(tr *trace) { tr.Steps[1].Line++ },
			func(tr *trace) { tr.Steps[1].Command = "plan" },
			func(tr *trace) { tr.Steps[1].Groups[0].Operation = "" },
		} {
			doc, tr := comparisonPair(t, failedEdit, completedEdit)
			change(&tr)
			md := summaryMarkdown(t, doc, tr)
			require.Contains(t, md, "expects")
			require.NotContains(t, md, "now succeeds")
			require.NotContains(t, md, "0 → 1")
		}
	})
	t.Run("without traces the script describes an expectation", func(t *testing.T) {
		doc, _ := comparisonPair(t, failedEdit, completedEdit)
		md := summaryMarkdown(t, doc)
		require.Contains(t, md, "expects")
		require.Contains(t, md, "Expectations only (no matching pair of local runs)")
		require.Contains(t, md, "ServiceEdit")
		require.NotContains(t, md, "now succeeds")
	})
	t.Run("a changed plan names the affected resource among helpers", func(t *testing.T) {
		before := strings.Replace(completedEdit, "plan: ~ update", "plan: ~ update terraform_data.helper\nplan: ~ update", 1)
		after := strings.Replace(before, "~ update aiven_example.test", "-/+ replace aiven_example.test", 1)
		doc, _ := comparisonPair(t, before, after)
		md := summaryMarkdown(t, doc)
		require.Contains(t, md, "aiven_example.test")
		require.Contains(t, md, "update → replace")
		require.NotContains(t, md, "helper")
	})
	t.Run("different directions of replacement changes are not conflated", func(t *testing.T) {
		doc, _ := comparisonPair(t, strings.Replace(completedEdit, "~ update", "-/+ replace", 1), completedEdit)
		require.Contains(t, summaryMarkdown(t, doc), "replace → update")
	})
	t.Run("a script with only new steps cannot establish zero baseline calls", func(t *testing.T) {
		doc, tr := comparisonPair(t, "", completedEdit)
		md := summaryMarkdown(t, doc, tr)
		require.Contains(t, md, "2 new steps")
		require.NotContains(t, md, "0 →")
		require.NotContains(t, md, "0 matched")
	})
	t.Run("a missing run cannot contribute to totals from a different test", func(t *testing.T) {
		doc, tr := comparisonPair(t, failedEdit, completedEdit)
		tr.Before = nil
		const file = "internal/plugin/service/example/testdata/new.md"
		require.NoError(t, addScript(&doc.After.Extraction, file, completedEdit))
		md := summaryMarkdown(t, doc, tr, trace{File: file, Steps: tr.Steps})
		require.Contains(t, md, "expects")
		require.NotContains(t, md, "This step")
		require.NotContains(t, md, "0 →")
	})
	t.Run("an unnamed or dirty revision does not get a permalink", func(t *testing.T) {
		doc, tr := comparisonPair(t, failedEdit, completedEdit)
		doc.After.Provenance.Revision.Kind = "commit"
		doc.After.Provenance.Revision.Commit = strings.Repeat("b", 40)
		doc.After.Provenance.Revision.Dirty = true
		md := summaryMarkdown(t, doc, tr)
		require.Contains(t, md, "lifecycle.md")
		require.NotContains(t, md, strings.Repeat("b", 40))
	})
	t.Run("both views share the finding but only the job summary folds the details", func(t *testing.T) {
		doc, tr := comparisonPair(t, failedEdit, completedEdit)
		r := doc.report([]trace{tr})
		var summary, full strings.Builder
		require.NoError(t, r.render(&summary, false))
		require.NoError(t, r.render(&full, true))
		require.Contains(t, summary.String(), "<summary>All script expectations")
		require.NotContains(t, summary.String(), "```mermaid")
		require.NotContains(t, full.String(), "<summary>All script expectations")
		require.Contains(t, full.String(), "```mermaid")
		for _, text := range []string{summary.String(), full.String()} {
			require.Contains(t, text, "Apply now succeeds")
			require.NotContains(t, text, "private-")
			require.Equal(t, strings.Count(text, "<details>"), strings.Count(text, "</details>"))
		}
	})
}
