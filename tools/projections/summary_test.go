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
		"```diff\n-value = \"private-config\"\n+new\n```\n\n```diff output\nplan: ~ update aiven_example.test\n"
	failedEdit    = edit + "error: arbitrary diagnostic\n```\n"
	completedEdit = edit + "api: ServiceEdit PUT /private-path\nstate: aiven_example.test\n+ address = \"private-value\"\n```\n"
)

const (
	replan           = "## 3. Check again\n\n```console\n$ terraform plan\n```\n\n```hcl\nnew\n```\n\n```diff output\n"
	planAfterError   = replan + "plan: ~ update aiven_example.test\n```\n"
	planAfterSuccess = replan + "plan: no changes\n```\n"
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
			rows = append(rows, format.TraceStep{Line: s.Evidence[0].Location.Line, Title: s.Data.Title, Command: format.Verb(s.Data.Command), Calls: calls})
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

func TestRenameBoundaries(t *testing.T) {
	const again = "\n## 4. Repeat\n\n```console\n$ terraform plan\n```\n"
	before := completedEdit + planAfterSuccess
	renamed := strings.Replace(before, "Edit the address", "Change the IP", 1)
	for _, tc := range []struct {
		name, base, head string
		prefix           int
	}{
		{"earlier input changed", before, strings.Replace(renamed, "private-config", "different", 1), 0},
		{"later input changed", before, strings.Replace(renamed, "\nnew\n", "\nother\n", 1), 1},
		{"different command", before, strings.Replace(renamed, "$ terraform plan", "$ terraform plan -summary", 1), 1},
		{"inserted step", before, renamed + again, 1},
		{"swapped titles", before, strings.NewReplacer("Check again", "Edit the address", "Edit the address", "Check again").Replace(before), 1},
		{"repeated input", before + again, strings.Replace(before+again, "Check again", "Check now", 1), 2},
		{"duplicate heading", before, strings.Replace(before, "Edit the address", "Set up", 1), 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, tr := comparisonPair(t, tc.base, tc.head)
			r := doc.report([]trace{tr})
			require.Len(t, r.Runs[0].Before, tc.prefix)
		})
	}
}

func TestScriptSummary(t *testing.T) {
	withCreate := func(s string) string {
		return strings.Replace(s, "plan: no changes", "plan: + create aiven_example.test", 1)
	}
	t.Run("a title change preserves the apply and its explicit replan", func(t *testing.T) {
		after := strings.Replace(completedEdit+planAfterSuccess, "Edit the address", "Change the IP\n\nMore context.", 1)
		doc, tr := comparisonPair(t, withCreate(failedEdit+planAfterError), withCreate(after))
		grant := requestGroup{Call: format.Call{Method: "POST", Operation: "ServiceGrant"}, Attempts: 1}
		tr.Before[0].Groups = append(tr.Before[0].Groups, grant)
		tr.Steps[0].Groups = append(tr.Steps[0].Groups, grant)
		r := doc.report([]trace{tr})
		require.NotNil(t, r.Summary)
		require.Equal(t, 3, r.Summary.Matched)
		require.Zero(t, r.Summary.Added)
		require.Zero(t, r.Summary.Removed)
		require.Len(t, r.Summary.Highlights, 1)
		h := r.Summary.Highlights[0]
		require.Equal(t, "Change the IP", h.Title)
		require.Equal(t, "no changes", h.NextAfter)
		require.Len(t, r.Runs, 1)
		old, current := graphRuns(r.Runs)
		require.Len(t, old, 1)
		require.Len(t, old[0].Steps, 3)
		require.Equal(t, old[0].Steps[1].ID, current[0].Steps[1].ID)
		require.Equal(t, "Edit the address", old[0].Steps[1].Title)
		require.Equal(t, "Change the IP", current[0].Steps[1].Title)
		var md strings.Builder
		require.NoError(t, r.render(&md, false))
		require.Contains(t, md.String(), "| PUT Edit | 0 | **1** `+1` |")
		require.Contains(t, md.String(), "| POST Grant | 0 | 0 |")
	})
	t.Run("two renamed steps do not change coverage or split off destroy", func(t *testing.T) {
		const teardown = "\n## 4. Destroy\n\n```console\n$ terraform destroy\n```\n"
		before := completedEdit + planAfterSuccess + teardown
		after := strings.NewReplacer("Edit the address", "Change the IP", "Check again", "Check for drift").Replace(before)
		doc, tr := comparisonPair(t, before, after)
		for _, e := range doc.After.Extraction.Entities[1:3] {
			doc.Comparison.Changes = append(doc.Comparison.Changes, struct{ Collection, ID string }{"entities", e.ID})
		}
		r := doc.report([]trace{tr})
		require.Nil(t, r.Summary)
		require.Len(t, r.Runs[0].Before, 4)
		require.Zero(t, r.ChangedSequences())
		require.Empty(t, r.Changes)
	})
	t.Run("an implicit plan can inherit different configurations after the same edit", func(t *testing.T) {
		implicit := func(plan string) string { return strings.Replace(plan, "```hcl\nnew\n```\n\n", "", 1) }
		doc, tr := comparisonPair(t, failedEdit+implicit(planAfterError), completedEdit+implicit(planAfterSuccess))
		tr.Steps[2].Groups[0].Attempts = 9
		r := doc.report([]trace{tr})
		require.Equal(t, 2, r.Summary.Matched)
		require.Equal(t, 1, r.Summary.DifferentInputs)
		require.Len(t, r.Runs[0].Before, 2)
		require.Equal(t, 1, r.ChangedSequences())
		require.True(t, r.Summary.Highlights[0].Observed)
		require.False(t, r.Summary.Highlights[1].Observed)
		require.Empty(t, r.Summary.Highlights[0].NextAfter)
		require.Equal(t, 2, r.Summary.Requests[0].After)
	})
	t.Run("a change to the inherited input is not a change to the recorded plan", func(t *testing.T) {
		plan := strings.Replace(planAfterSuccess, "```hcl\nnew\n```\n\n", "", 1)
		doc, tr := comparisonPair(t, failedEdit+plan, completedEdit+plan)
		for _, e := range doc.After.Extraction.Entities[1:] {
			doc.Comparison.Changes = append(doc.Comparison.Changes, struct{ Collection, ID string }{"entities", e.ID})
		}
		r := doc.report([]trace{tr})
		require.Equal(t, 1, r.Summary.DifferentInputs)
		require.Len(t, r.Changes, 1)
		require.Len(t, r.Changes[0].Rows, 1)
		require.Equal(t, "Edit the address", r.Changes[0].Rows[0].Title)
	})
	t.Run("unknown effective inputs only allow a comparison of expectations", func(t *testing.T) {
		doc, tr := comparisonPair(t, strings.Replace(failedEdit, "-value", "-wrong", 1), strings.Replace(completedEdit, "-value", "-wrong", 1))
		md := summaryMarkdown(t, doc, tr)
		require.Contains(t, md, "Expectations only")
		require.NotContains(t, md, "**Succeeded**")
		require.NotContains(t, md, "`+1`")
	})
	t.Run("a stale trace with the old title cannot verify a renamed step", func(t *testing.T) {
		doc, tr := comparisonPair(t, failedEdit, strings.Replace(completedEdit, "Edit the address", "Change the IP", 1))
		tr.Steps[1].Title = tr.Before[1].Title
		r := doc.report([]trace{tr})
		require.Empty(t, r.Runs)
		require.Zero(t, r.Summary.Matched)
		require.Equal(t, "mismatched", r.Summary.Missing[0].Head)
		require.Len(t, r.Summary.Highlights, 1)
		require.False(t, r.Summary.Highlights[0].Observed)
	})
	t.Run("an explicit plan checks the same change after a failed and successful apply", func(t *testing.T) {
		doc, tr := comparisonPair(t, failedEdit+planAfterError, completedEdit+planAfterSuccess)
		intro, details, _ := strings.Cut(summaryMarkdown(t, doc, tr), "<details>")
		require.Contains(t, intro, "| Local test | Base | This PR |\n"+
			"| :--- | :---: | :---: |\n"+
			"| Apply | Failed | **Succeeded** |\n"+
			"| Next plan, same config | Update | **No changes** |\n"+
			"| PUT Edit | 0 | **1** `+1` |")
		require.NotContains(t, intro, "### Check again")
		require.NotContains(t, intro, "New in the state diff")
		require.Contains(t, details, "<summary>API attempts and state · 3 matched steps</summary>")
		require.Contains(t, details, "**New in the state diff** · `address`")
		require.Contains(t, details, "Includes the highlighted step.")
	})
	t.Run("a newly failing apply can be a passing test", func(t *testing.T) {
		doc, tr := comparisonPair(t, completedEdit+planAfterSuccess, failedEdit+planAfterError)
		intro, _, _ := strings.Cut(summaryMarkdown(t, doc, tr), "<details>")
		require.Contains(t, intro, "| Apply | Succeeded | **Failed** |")
		require.Contains(t, intro, "| Next plan, same config | No changes | **Update** |")
		require.Contains(t, intro, "| PUT Edit | 1 | **0** `−1` |")
		require.Contains(t, intro, "The local test expects this error.")
	})
	t.Run("equal outcomes and counts have no emphasis or delta", func(t *testing.T) {
		doc, tr := comparisonPair(t, failedEdit+planAfterError, completedEdit+planAfterError)
		md := summaryMarkdown(t, doc, tr)
		require.Contains(t, md, "| Next plan, same config | Update | Update |")
		require.Contains(t, md, "| GET List | 1 | 1 |")
		require.NotContains(t, md, "`+0`")
	})
	t.Run("an unrelated plan or incomplete trace cannot establish convergence", func(t *testing.T) {
		for _, change := range []func(string) string{
			func(s string) string { return strings.ReplaceAll(s, "\nnew\n", "\nother\n") },
			func(s string) string { return strings.ReplaceAll(s, "aiven_example.test", "aiven_example.other") },
			func(s string) string { return strings.ReplaceAll(s, "plan: no changes", "error: validation failed") },
		} {
			doc, tr := comparisonPair(t, failedEdit+change(planAfterError), completedEdit+change(planAfterSuccess))
			require.NotContains(t, summaryMarkdown(t, doc, tr), "Next plan, same config")
		}
		doc, tr := comparisonPair(t, failedEdit+planAfterError, completedEdit+planAfterSuccess)
		tr.Steps = tr.Steps[:2]
		require.NotContains(t, summaryMarkdown(t, doc, tr), "Next plan, same config")
	})
	t.Run("a passing test can expect a failed apply", func(t *testing.T) {
		doc, tr := comparisonPair(t, failedEdit, completedEdit)
		doc.Before.Provenance.Revision.Kind = "commit"
		doc.After.Provenance.Revision.Kind = "commit"
		doc.Before.Provenance.Revision.Commit = strings.Repeat("a", 40)
		doc.After.Provenance.Revision.Commit = strings.Repeat("b", 40)
		md := summaryMarkdown(t, doc, tr)
		require.Contains(t, md, "Edit the address")
		require.Contains(t, md, "| Apply | Failed | **Succeeded** |")
		require.Contains(t, md, "Both plans show update")
		require.Contains(t, md, "PUT Edit")
		require.Contains(t, md, "0 | **1** `+1`")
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
		require.Contains(t, intro, "0 | **1** `+1`")
		require.Contains(t, intro, "recorded result is unchanged")
		require.NotContains(t, intro, "succeeds")
	})
	t.Run("changed setup prevents attributing a difference to the provider", func(t *testing.T) {
		doc, tr := comparisonPair(t, failedEdit, strings.Replace(completedEdit, "private-config", "different", 1))
		md := summaryMarkdown(t, doc, tr)
		require.Contains(t, md, "inputs")
		require.NotContains(t, md, "**Succeeded**")
		require.NotContains(t, md, "0 | **1** `+1`")
	})
	t.Run("changing a later step leaves earlier pairs comparable", func(t *testing.T) {
		doc, tr := comparisonPair(t, failedEdit, completedEdit+"\n## 3. Check\n\n```console\n$ terraform plan\n```\n")
		tr.Steps[2].Command = "plan"
		tr.Steps[2].Groups[0].Operation = "ServiceCheck"
		md := summaryMarkdown(t, doc, tr)
		require.Contains(t, md, "| Apply | Failed | **Succeeded** |")
		require.Contains(t, md, "1 new step")
		require.Contains(t, md, "| GET Check | — | — | 1 |")
	})
	t.Run("the request graph cannot count added coverage as changed behavior", func(t *testing.T) {
		doc, tr := comparisonPair(t, failedEdit, completedEdit+planAfterSuccess)
		const file = "internal/plugin/service/example/testdata/new.md"
		require.NoError(t, addScript(&doc.After.Extraction, file, completedEdit))
		extra := trace{File: file, Steps: tr.Steps[:2]}
		r := doc.report([]trace{tr, extra})
		require.Equal(t, 2, r.Summary.Matched)
		require.Equal(t, 3, r.Summary.TracedNew)
		require.Equal(t, 1, r.ChangedSequences())
		before, after := graphRuns(r.Runs)
		require.Equal(t, []trace{{File: tr.File, Steps: tr.Before}}, before)
		require.Equal(t, []trace{{File: tr.File, Steps: tr.Steps[:2]}}, after)
		before, after = graphRuns([]trace{extra})
		require.Empty(t, before)
		require.Equal(t, []trace{extra}, after)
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
		require.NotContains(t, md, "The local test expects this error.")
		require.NotContains(t, md, "1 | **0** `−1`")
	})
	t.Run("two successful traces can prove that no API calls were made", func(t *testing.T) {
		before := strings.Replace(setup, "plan: no changes", "plan: + create aiven_example.test", 1)
		after := strings.Replace(setup, "plan: no changes", "error: invalid name", 1)
		doc, tr := comparisonPair(t, before, after)
		tr.Before[0].Groups = nil
		tr.Steps[0].Groups = nil
		md := summaryMarkdown(t, doc, tr)
		require.Contains(t, md, "create aiven_example.test")
		require.Contains(t, md, "The local test expects this error.")
		require.Contains(t, md, "Neither run made an API request")
	})
	t.Run("new scripts do not contribute to the edit delta", func(t *testing.T) {
		doc, tr := comparisonPair(t, failedEdit, completedEdit)
		const file = "internal/plugin/service/example/testdata/new.md"
		require.NoError(t, addScript(&doc.After.Extraction, file, completedEdit))
		md := summaryMarkdown(t, doc, tr, trace{File: file, Steps: tr.Steps})
		require.Contains(t, md, "2 matched steps")
		require.Contains(t, md, "2 new steps")
		require.Contains(t, md, "| PUT Edit | 0 | **1** `+1` | 1 |")
		require.NotContains(t, md, "0 | **2** `+2`")
	})
	t.Run("a zero in the step comparison requires a related write on matched inputs", func(t *testing.T) {
		doc, tr := comparisonPair(t, withCreate(failedEdit), withCreate(completedEdit))
		grant := requestGroup{Call: format.Call{Method: "POST", Operation: "ServiceGrant"}, Attempts: 1}
		tr.Before[0].Groups = append(tr.Before[0].Groups, grant)
		tr.Steps[0].Groups = append(tr.Steps[0].Groups, grant)
		tr.Before[1].Groups[0].Attempts = 3
		intro, totals, _ := strings.Cut(summaryMarkdown(t, doc, tr), "<details>")
		require.Contains(t, intro, "| POST Grant | 0 | 0 |")
		require.NotContains(t, intro, "GET List")
		require.Contains(t, totals, "| GET List | 3 | **1** `−2` |")
		require.Contains(t, totals, "| POST Grant | 1 | 1 |")

		other := func(s string) string {
			return strings.Replace(withCreate(s), "create aiven_example", "create aiven_other", 1)
		}
		doc, _ = comparisonPair(t, other(failedEdit), other(completedEdit))
		intro, totals, _ = strings.Cut(summaryMarkdown(t, doc, tr), "<details>")
		require.NotContains(t, intro, "POST Grant")
		require.Contains(t, totals, "| POST Grant | 1 | 1 |")
	})
	t.Run("an accepted write can disappear even with the same attempts", func(t *testing.T) {
		doc, tr := comparisonPair(t, completedEdit, strings.Replace(completedEdit, "api: ServiceEdit PUT /private-path\n", "", 1))
		tr.Steps[1].Groups = tr.Before[1].Groups
		md := summaryMarkdown(t, doc, tr)
		require.Contains(t, md, "Removed from recorded writes")
		require.Contains(t, md, "ServiceEdit")
		require.NotContains(t, md, "1 | **0** `−1`")
	})
	t.Run("losing a state change stays visible", func(t *testing.T) {
		doc, tr := comparisonPair(t, completedEdit, strings.Replace(completedEdit, "+ address = \"private-value\"\n", "", 1))
		intro, details, _ := strings.Cut(summaryMarkdown(t, doc, tr), "<details>")
		require.Contains(t, intro, "No longer in the state diff")
		require.NotContains(t, details, "state diff")
	})
	t.Run("only significant writes stay above the fold even with many different calls", func(t *testing.T) {
		doc, tr := comparisonPair(t, completedEdit, completedEdit)
		tr.Steps[1].Groups[1].Attempts = 2
		for _, op := range []string{"Load", "ListItems", "Read", "Fetch", "Lookup", "Info"} {
			call := requestGroup{Call: format.Call{Method: "GET", Operation: "Service" + op}, Attempts: 1}
			tr.Before[1].Groups = append(tr.Before[1].Groups, call)
			tr.Steps[1].Groups = append(tr.Steps[1].Groups, call)
		}
		refresh := requestGroup{Call: format.Call{Method: "POST", Operation: "ServiceRefresh"}, Attempts: 3}
		tr.Before[1].Groups = append(tr.Before[1].Groups, refresh)
		refresh.Attempts = 1
		tr.Steps[1].Groups = append(tr.Steps[1].Groups, refresh)
		intro, details, _ := strings.Cut(summaryMarkdown(t, doc, tr), "<details>")
		require.Contains(t, intro, "| PUT Edit | 1 | **2** `+1` |")
		require.NotContains(t, intro, "Refresh")
		require.NotContains(t, intro, "GET")
		other, totals, _ := strings.Cut(details, "**All matched steps**")
		require.Contains(t, other, "**Other API attempts in this step**")
		require.Contains(t, other, "| POST Refresh | 3 | **1** `−2` |")
		require.Contains(t, other, "| GET List | 1 | 1 |")
		require.NotContains(t, other, "PUT Edit")
		require.Contains(t, totals, "| GET List | 2 | 2 |")
	})
	t.Run("writes beyond the first six stay in the step breakdown", func(t *testing.T) {
		doc, tr := comparisonPair(t, failedEdit, completedEdit)
		for _, op := range []string{"Add", "Check", "Enable", "Grant", "Refresh", "Sync"} {
			tr.Steps[1].Groups = append(tr.Steps[1].Groups, requestGroup{
				Call: format.Call{Method: "POST", Operation: "Service" + op}, Attempts: 1,
			})
		}
		intro, details, _ := strings.Cut(summaryMarkdown(t, doc, tr), "<details>")
		require.Equal(t, 6, strings.Count(intro, "| POST "))
		require.NotContains(t, intro, "PUT Edit")
		step, _, _ := strings.Cut(details, "**All matched steps**")
		require.Contains(t, step, "| PUT Edit | 0 | **1** `+1` |")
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
		intro, details, _ := strings.Cut(summaryMarkdown(t, doc, tr), "<details>")
		require.Contains(t, intro, "Set up")
		require.Contains(t, intro, "Edit the address")
		require.Contains(t, intro, "| PUT Edit | 1 | **0** `−1` |")
		require.Contains(t, intro, "| PUT Edit | 0 | **1** `+1` |")
		require.Contains(t, details, "| PUT Edit | 1 | 1 |")
		require.NotContains(t, details, "Includes the highlighted step.")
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
		require.NotContains(t, md, "`+")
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
	t.Run("a moved test cannot establish new or lost coverage", func(t *testing.T) {
		const moved = "internal/plugin/service/example/testdata/moved.md"
		doc, tr := comparisonPair(t, completedEdit, "")
		require.NoError(t, addScript(&doc.After.Extraction, moved, completedEdit))
		md := summaryMarkdown(t, doc, tr, trace{File: moved, Steps: tr.Before})
		require.Contains(t, md, "Unmatched steps")
		require.Contains(t, md, "2 only in Base")
		require.Contains(t, md, "2 only in This PR")
		require.NotContains(t, md, "Coverage removed")
		require.NotContains(t, md, "New coverage")
		require.Contains(t, md, "Unmatched steps only")
		require.NotContains(t, strings.ToLower(md), "new steps")
		require.NotContains(t, md, "`+")
	})
	t.Run("a removed test has no matching head steps", func(t *testing.T) {
		doc, tr := comparisonPair(t, completedEdit, "")
		md := summaryMarkdown(t, doc, tr)
		require.Contains(t, md, "2 only in Base")
		require.NotContains(t, md, "1 | **0** `−1`")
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
			require.NotContains(t, md, "**Succeeded**")
			require.NotContains(t, md, "0 | **1** `+1`")
		}
	})
	t.Run("without traces the script describes an expectation", func(t *testing.T) {
		doc, _ := comparisonPair(t, failedEdit, completedEdit)
		md := summaryMarkdown(t, doc)
		require.Contains(t, md, "expects")
		require.Contains(t, md, "Expectations only (no matching pair of local runs)")
		require.Contains(t, md, "ServiceEdit")
		require.NotContains(t, md, "**Succeeded**")
	})
	t.Run("a changed plan names the affected resource among helpers", func(t *testing.T) {
		before := strings.Replace(completedEdit, "plan: ~ update", "plan: ~ update terraform_data.helper\nplan: ~ update", 1)
		after := strings.Replace(before, "~ update aiven_example.test", "-/+ replace aiven_example.test", 1)
		doc, _ := comparisonPair(t, before, after)
		md := summaryMarkdown(t, doc)
		require.Contains(t, md, "aiven_example.test")
		require.Contains(t, md, "update → **replace**")
		require.NotContains(t, md, "helper")
	})
	t.Run("different directions of replacement changes are not conflated", func(t *testing.T) {
		doc, _ := comparisonPair(t, strings.Replace(completedEdit, "~ update", "-/+ replace", 1), completedEdit)
		require.Contains(t, summaryMarkdown(t, doc), "replace → **update**")
	})
	t.Run("a script with only new steps cannot establish zero baseline calls", func(t *testing.T) {
		doc, tr := comparisonPair(t, "", completedEdit)
		md := summaryMarkdown(t, doc, tr)
		require.Contains(t, md, "2 new steps")
		require.NotContains(t, md, "`+")
		require.NotContains(t, md, "0 matched")
		require.Contains(t, md, "| Request | New steps only |")
		require.Contains(t, md, "| PUT Edit | 1 |")
		require.NotContains(t, md, "| Base |")
		require.NotContains(t, md, "difference from Base")
	})
	t.Run("a missing run cannot contribute to totals from a different test", func(t *testing.T) {
		doc, tr := comparisonPair(t, failedEdit, completedEdit)
		tr.Before = nil
		const file = "internal/plugin/service/example/testdata/new.md"
		require.NoError(t, addScript(&doc.After.Extraction, file, completedEdit))
		md := summaryMarkdown(t, doc, tr, trace{File: file, Steps: tr.Steps})
		require.Contains(t, md, "expects")
		require.NotContains(t, md, "This step")
		require.NotContains(t, md, "`+")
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
			require.Contains(t, text, "| Apply | Failed | **Succeeded** |")
			require.NotContains(t, text, "private-")
			require.Equal(t, strings.Count(text, "<details>"), strings.Count(text, "</details>"))
		}
	})
}
