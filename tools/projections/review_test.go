package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/acctest/script/format"
)

const scriptPath = "internal/plugin/service/example/testdata/lifecycle.md"

const sample = "# `aiven_example`: lifecycle\n" +
	"## 1. Create\n\n```console\n$ terraform apply\n```\n\n" +
	"```hcl\nvalue = <<EOF\n## 2. Inside HCL\nEOF\n```\n\n" +
	"```diff output\nplan: + create aiven_example.test\napi: Write (3 calls)\n" +
	"state: aiven_example.test\n+ ip = \"10.0.2.4\"\n```\n\n" +
	"## 2. Plan on the old provider\n\n```console\n$ terraform plan -provider=4.68.0\n```\n\n" +
	"```diff output\nerror: invalid address\n```\n"

func TestExtract(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(root, scriptPath)), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, scriptPath), []byte(sample), 0o600))
	// The file exists in the checkout but does not belong to the supplied revision.
	require.NoError(t, os.WriteFile(filepath.Join(root, filepath.Dir(scriptPath), "ignored.md"), []byte(sample), 0o600))
	var req request
	req.Repository.Root = root
	req.Repository.Files.File = filepath.Join(root, "files.json")
	require.NoError(t, os.WriteFile(req.Repository.Files.File, []byte(`["README.md","`+scriptPath+`"]`), 0o600))

	run := func(id string) extraction[expectation] {
		req.Projection.ID = id
		b, err := json.Marshal(req)
		require.NoError(t, err)
		var out bytes.Buffer
		require.NoError(t, extract(bytes.NewReader(b), &out))
		require.NotContains(t, out.String(), "10.0.2.4")
		var result extraction[expectation]
		require.NoError(t, json.Unmarshal(out.Bytes(), &result))
		return result
	}
	api := run("terraform-tests")
	require.Equal(t, "api/v0", api.Schema)
	require.Len(t, api.Entities, 2)
	require.Equal(t, "Create", api.Entities[0].Data.Title)
	require.Equal(t, map[string]int{"Write": 3}, api.Entities[0].Data.Writes)
	require.Equal(t, []string{"ip"}, api.Entities[0].Data.StateChanges)
	require.Equal(t, "plan @4.68.0 · expected error", api.Entities[1].Data.Signature)

	flow := run("terraform-flow")
	require.Equal(t, "graph/v0", flow.Schema)
	require.Len(t, flow.Entities, 3)
	require.Equal(t, "apply", flow.Entities[1].Kind)
	require.Equal(t, "Create", flow.Entities[1].Label)
	require.Equal(t, &expectation{Command: "apply"}, flow.Entities[1].Data)
	require.Len(t, flow.Relationships, 3)
	require.Equal(t, edge{
		Kind: "next", From: api.Entities[0].ID, To: api.Entities[1].ID,
		ID: "next:" + api.Entities[0].ID + "->" + api.Entities[1].ID,
	}, flow.Relationships[2])
}

func TestPublicScriptData(t *testing.T) {
	t.Parallel()
	const marker = "NOT_PUBLIC"
	s := format.Step{
		Title: "Check input", Command: "$ CREDENTIAL=NOT_PUBLIC terraform apply", Verb: format.Apply,
		ConfigBlock: format.Block{Kind: "hcl", Lines: []string{`password = "NOT_PUBLIC"`}},
		Output: []string{
			`plan: ~ update aiven_example.test["NOT_PUBLIC"]`,
			`api: ServiceUpdate PUT /service/NOT_PUBLIC?sig=NOT_PUBLIC {"password":"NOT_PUBLIC"}`,
			"state: aiven_example.test",
			`+ password = "NOT_PUBLIC"`,
			"error: Authentication failed for NOT_PUBLIC",
		},
	}
	data := summarize(&s)
	require.True(t, data.ExpectsError)
	require.Equal(t, []string{"password"}, data.StateChanges)
	require.Equal(t, map[string]int{"ServiceUpdate": 1}, data.Writes)
	for _, step := range []format.Step{
		s,
		{Verb: format.Plan, Summary: true, Output: []string{"plan: NOT_PUBLIC"}},
		{Verb: format.Plan, Provider: "https://example.invalid/NOT_PUBLIC"},
		{Verb: format.Apply, Output: []string{"api: /NOT_PUBLIC"}},
	} {
		b, err := json.Marshal(summarize(&step))
		require.NoError(t, err)
		require.False(t, bytes.Contains(b, []byte(marker)), "script content reached the report")
	}
}

func TestGroupLabel(t *testing.T) {
	require.Equal(t, "test/résumé détaillé", groupLabel("test", "résumé_détaillé"))
	require.Equal(t, "éé. val. workflow", groupLabel("topic", "éé_validation_workflow"))
}

func TestAPICommand(t *testing.T) {
	// A string in the payload can look like a Terraform flag.
	const command = "$ api PUT /private-path " + `{"value":"set -provider=private-value"}`
	script := "## 1. Change outside Terraform\n\n```console\n" + command + "\n```\n"
	var out extraction[expectation]
	require.NoError(t, addScript(&out, scriptPath, script))
	require.Len(t, out.Entities, 1)
	data := out.Entities[0].Data
	require.Equal(t, "api PUT", data.Signature)
	require.Equal(t, fingerprint(command), data.Fingerprints["console"])
	b, err := json.Marshal(out)
	require.NoError(t, err)
	require.NotContains(t, string(b), "private-")
}

func TestFoldedWrite(t *testing.T) {
	const command = "$ EXAMPLE=private-value terraform apply"
	output := []string{"api: ServiceCreate POST /private-path", "  {", `    "name": "private-name"`, "  }"}
	lines := slices.Concat([]string{"## 1. Create", "```console", command, "```"}, format.Fold(output))
	var out extraction[expectation]
	require.NoError(t, addScript(&out, scriptPath, strings.Join(lines, "\n")))
	require.Len(t, out.Entities, 1)
	data := out.Entities[0].Data
	require.Equal(t, "apply · 1 write", data.Signature)
	require.Equal(t, map[string]int{"ServiceCreate": 1}, data.Writes)
	require.Equal(t, fingerprint(command), data.Fingerprints["console"])
	require.Equal(t, fingerprint(strings.Join(output, "\n")), data.Fingerprints[format.OutputFence])
	b, err := json.Marshal(out)
	require.NoError(t, err)
	require.NotContains(t, string(b), "private-")
}

func TestNestedStateChanges(t *testing.T) {
	// A provider upgrade can change state even when Terraform plans no actions.
	data := summarize(&format.Step{Title: "Upgrade", Verb: format.Apply, Output: []string{
		"plan: no changes",
		"state: aiven_kafka_topic.test",
		`- config.0.message_downconversion_enable = "false"`,
		`- config.0.min_cleanable_dirty_ratio = "0"`,
		`+ config.0.min_cleanable_dirty_ratio = "0.5"`,
		"state: terraform_data.endpoint",
		`+ output.ip = "10.0.2.5"`,
	}})
	require.Equal(t, []string{"config.0.message_downconversion_enable", "config.0.min_cleanable_dirty_ratio"}, data.StateChanges)
	require.Equal(t, "apply · plan unchanged · config.0.message_downconversion_enable · config.0.min_cleanable_dirty_ratio", data.Signature)
}

func TestStateMapKeysStayOutOfReports(t *testing.T) {
	data := summarize(&format.Step{Verb: format.Apply, Output: []string{
		"state: aiven_service_integration_endpoint.test",
		`- opentelemetry_user_config.0.headers.x-example = "old"`,
		`+ opentelemetry_user_config.0.headers.x-example = "new"`,
		`+ tags.NOT_PUBLIC_TENANT = "new"`,
		`+ tags.customer = "new"`,
	}})
	require.Equal(t, []string{"opentelemetry_user_config.0.headers", "tags"}, data.StateChanges)
	require.Equal(t, "apply · opentelemetry_user_config.0.headers · tags", data.Signature)
}

func TestMultilineStateChanges(t *testing.T) {
	data := summarize(&format.Step{Title: "Edit a schema", Verb: format.Apply, Output: []string{
		"state: aiven_kafka_schema.new",
		"  initial =",
		"      unchanged text",
		"state: aiven_kafka_schema.existing",
		"  schema =",
		"      message Record {",
		"-       string old = 1;",
		"+       string new = 1;",
		"      }",
		`- version = "1"`,
		`+ version = "2"`,
		"state: terraform_data.example",
		"  output =",
		"+     ignored",
	}})
	require.Equal(t, []string{"schema", "version"}, data.StateChanges)
	require.Equal(t, "apply · schema · version", data.Signature)
}

func TestMultilineStateHeaders(t *testing.T) {
	data := summarize(&format.Step{Title: "Change fields", Verb: format.Apply, Output: []string{
		"state: aiven_example.test",
		"- old =",
		"-     removed",
		"+ config.0.new =",
		"+     added",
	}})
	require.Equal(t, []string{"config.0.new", "old"}, data.StateChanges)
}

func TestFencedPreamble(t *testing.T) {
	const preamble = "# Examples\n\n```markdown\n## 1. Example\n```\n\n"
	var out extraction[expectation]
	require.NoError(t, addScript(&out, scriptPath, preamble+"## 1. Check\n\n```console\n$ terraform plan\n```\n"))
	require.Len(t, out.Entities, 1)
	require.Equal(t, scriptPath+"#Check", out.Entities[0].ID)
	require.Equal(t, 7, out.Entities[0].Evidence[0].Location.Line)
}

func TestRepeatedStepTitles(t *testing.T) {
	const command = "\n\n```console\n$ terraform plan\n```\n\n"
	script := "## 1. Check" + command + "## 2. Check" + command + "## 3. Check:2" + command
	out := extraction[expectation]{Schema: "graph/v0"}
	require.NoError(t, addScript(&out, scriptPath, script))
	require.Len(t, out.Entities, 4)
	require.Equal(t, "Check:2", out.Entities[3].Label)
	require.NotEqual(t, out.Entities[1].ID, out.Entities[2].ID)
	require.NotEqual(t, out.Entities[2].ID, out.Entities[3].ID)
}

func renderMarkdown(t *testing.T, changes []scriptChange, traces []trace, diagrams bool) string {
	t.Helper()
	var buf strings.Builder
	r := report{Changes: changes, Runs: traces}
	require.NoError(t, r.render(&buf, diagrams))
	return buf.String()
}

func TestPRArtifactRevisions(t *testing.T) {
	if os.Getenv("PROJECTIONS_BIN") == "" {
		t.Skip("Set PROJECTIONS_BIN to check the HTML generated by the Projections CLI")
	}
	t.Setenv("SCRIPT_PR_ARTIFACT", "1")
	// Exercise the text fallback independently of Chrome and its screenshots.
	t.Setenv("PROJECTIONS_BROWSER", filepath.Join(t.TempDir(), "no-browser"))
	doc, tr := comparisonPair(t, failedEdit, completedEdit)
	doc.Before.Provenance.Revision.Commit = strings.Repeat("a", 40)
	doc.After.Provenance.Revision.Commit = strings.Repeat("b", 40)
	for _, rev := range []*revision{&doc.Before, &doc.After} {
		rev.Provenance.Revision.Kind = "commit"
		rev.Provenance.Revision.Ref = rev.Provenance.Revision.Commit
		rev.Provenance.Configuration = json.RawMessage(`{"declared":[],"files":[]}`)
		rev.Extraction.Schema = "api/v0"
		rev.Extraction.Relationships = []edge{}
	}
	out := t.TempDir()
	report := doc.report([]trace{tr})
	require.NoError(t, renderReports(t.TempDir(), out, doc, report.Runs))
	for _, file := range []string{"terraform-plans.html", "terraform-requests.html"} {
		page, err := os.ReadFile(filepath.Join(out, file))
		require.NoError(t, err)
		// The embedded JavaScript also contains the text of every possible notice.
		fallback, _, ok := strings.Cut(string(page), "</pre>")
		require.True(t, ok)
		require.Contains(t, fallback, "Comparing commit aaaaaaaaaaaa with commit bbbbbbbbbbbb")
		require.NotContains(t, fallback, "Both extractions were saved before Projections recorded")
		require.NotContains(t, fallback, "private-value")
	}
}

func TestComparison(t *testing.T) {
	revision := func(schema, script string) extraction[expectation] {
		out := extraction[expectation]{Schema: schema}
		require.NoError(t, addScript(&out, scriptPath, script))
		return out
	}
	renumbered := strings.Replace(sample, "## 2. Plan on the old provider", "## 7. Plan on the old provider", 1)
	require.NotEqual(t, sample, renumbered)
	edited := strings.ReplaceAll(sample, "10.0.2.4", "10.0.2.5")
	// A value edit changes the expectations, but not the graph of commands.
	flow := revision("graph/v0", sample)
	require.Equal(t, flow.Relationships, revision("graph/v0", renumbered).Relationships)
	require.Equal(t, flow, revision("graph/v0", edited))
	replanned := revision("graph/v0", strings.Replace(sample, "$ terraform apply", "$ terraform plan", 1))
	require.Equal(t, flow.Entities[1].ID, replanned.Entities[1].ID)
	require.Equal(t, "plan", replanned.Entities[1].Data.Command)

	var doc comparison
	doc.Before.Extraction = revision("api/v0", sample)
	doc.After.Extraction = revision("api/v0", renumbered)
	require.Equal(t, doc.Before.Extraction, doc.After.Extraction)
	require.Empty(t, doc.report(nil).Changes)

	doc.Before.Extraction = revision("api/v0", sample)
	doc.After.Extraction = revision("api/v0", edited)
	require.NotEqual(t, doc.Before.Extraction.Entities[0].Data.Fingerprints, doc.After.Extraction.Entities[0].Data.Fingerprints)
	doc.Comparison.Changes = append(doc.Comparison.Changes, struct{ Collection, ID string }{"entities", scriptPath + "#Create"})
	changes := doc.report(nil).Changes
	require.Equal(t, "apply · create · ip · 3 writes", doc.Before.Extraction.Entities[0].Data.Signature)
	require.Equal(t, "apply · create · ip · 3 writes · changed diff output", doc.After.Extraction.Entities[0].Data.Signature)
	for _, rev := range []extraction[expectation]{doc.Before.Extraction, doc.After.Extraction} {
		b, err := json.Marshal(rev)
		require.NoError(t, err)
		require.NotContains(t, string(b), "fingerprints")
		require.NotContains(t, string(b), "10.0.2.")
	}
	md := renderMarkdown(t, changes, nil, true)
	require.Contains(t, md, "| Create |")
	require.Contains(t, md, "changed diff output")
	require.NotContains(t, md, "10.0.2.")
	require.NotContains(t, md, "flowchart")

	// Projections sorts by ID. The source lines alone determine step order.
	doc.Comparison.Changes = nil
	doc.After.Extraction = revision("api/v0", sample)
	doc.After.Extraction.Entities[1].Evidence[0].Location.Line = 1
	changes = doc.report(nil).Changes
	md = renderMarkdown(t, changes, nil, true)
	require.Contains(t, md, "Before1[\"1. apply<br/>Create")
	require.Contains(t, md, "After1[\"1. plan #64;4.68.0<br/>Plan on the old provider")
	require.NotContains(t, md, "sequenceDiagram")
	require.NotContains(t, renderMarkdown(t, changes, nil, false), "```")
}

func TestDescribeBlockChanges(t *testing.T) {
	var doc comparison
	require.NoError(t, addScript(&doc.Before.Extraction, scriptPath, sample))
	edited := strings.NewReplacer("3 calls", "2 calls", "Inside HCL", "Updated HCL").Replace(sample)
	require.NoError(t, addScript(&doc.After.Extraction, scriptPath, edited))
	doc.describeBlockChanges()
	// A visible change needs no extra label. The unchanged step stays unchanged.
	require.Equal(t, "apply · create · ip · 2 writes", doc.After.Extraction.Entities[0].Data.Signature)
	require.Equal(t, doc.Before.Extraction.Entities[1], doc.After.Extraction.Entities[1])
}

func TestObservedRequests(t *testing.T) {
	require.Empty(t, operationPrefix([]format.Call{
		{Method: "GET", Operation: "ServiceGet"}, {Method: "GET", Operation: "ServiceSchemaRegistrySubjects"},
	}))
	list := format.Call{Method: "GET", Operation: "ServiceList"}
	update := format.Call{Method: "PUT", Operation: "ServiceUpdate"}
	runs := []trace{newTrace(scriptPath, []format.TraceStep{
		{Line: 3, Command: "apply", Title: "Create", Calls: []format.Call{list, list, update, list}},
		{Line: 9, Command: "plan", Title: "Check"},
	}, nil)}
	md := renderMarkdown(t, nil, runs, true)
	require.Contains(t, md, "| Step | GET List | PUT Update |")
	require.Contains(t, md, "| Create | 3 | 1 |")
	require.Contains(t, md, "GET List ×2\n    P->>A: PUT Update\n    P->>A: GET List")
	require.Contains(t, md, "plan - Check (no requests)")
	summary := renderMarkdown(t, nil, runs, false)
	require.Contains(t, summary, "| Create | 3 | 1 |")
	require.Contains(t, summary, "<summary>Local API requests</summary>")
	require.NotContains(t, summary, "different sequence")
	require.NotContains(t, summary, "sequenceDiagram")
	graph := requestGraph(runs)
	var labels []string
	for _, node := range graph.Entities {
		if node.Data != nil && node.Data.Operation != "" {
			labels = append(labels, node.Label)
		}
	}
	require.Equal(t, []string{"List ×2", "Update", "List"}, labels)
	second := runs[0]
	second.File = "internal/plugin/service/other/testdata/lifecycle.md"
	ids := map[string]bool{}
	for _, node := range requestGraph(append(runs, second)).Entities {
		require.False(t, ids[node.ID], node.ID)
		ids[node.ID] = true
	}
}

func TestMissingTraceAndNoRequests(t *testing.T) {
	require.Contains(t, renderMarkdown(t, nil, nil, false), "Recorded Markdown expectations are unchanged. No local runs were compared.")
	dir := t.TempDir()
	empty, err := loadTraces(dir, "")
	require.NoError(t, err)
	require.Contains(t, renderMarkdown(t, nil, empty, true), "No successful local script traces")
	missing, err := loadTraces(filepath.Join(dir, "no-runs"), "")
	require.NoError(t, err)
	require.Equal(t, empty, missing)
	require.NotContains(t, renderMarkdown(t, nil, nil, true), "Local Terraform runs")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "check.md.json"), []byte(`[{"line":1,"title":"Check","command":"plan","calls":[]}]`), 0o600))
	traces, err := loadTraces(dir, t.TempDir())
	require.NoError(t, err)
	require.Contains(t, renderMarkdown(t, nil, traces, true), "No API calls observed in this step.")

	// Preserve the evidence that the earlier run completed. An incomplete
	// head trace must not appear as zero calls or a graph of deleted requests.
	head := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(head, "check.md.json"), []byte(`[{"line":1,"title":"Check","command":"plan"}]`), 0o600))
	traces, err = loadTraces(head, dir)
	require.NoError(t, err)
	require.Len(t, traces, 1)
	require.Len(t, traces[0].Before, 1)
	require.Empty(t, traces[0].Steps)
	require.Empty(t, comparison{}.report(traces).Runs)
}

func TestDeclaredCoverage(t *testing.T) {
	for _, status := range []string{"missing", "skipped", "failed"} {
		t.Run(status, func(t *testing.T) {
			dir := t.TempDir()
			file := filepath.Join(dir, scriptPath)
			require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o755))
			require.NoError(t, os.WriteFile(file+".status", []byte(status), 0o600))
			doc, _ := comparisonPair(t, setup, setup)
			traces, err := loadTraces(dir, "")
			require.NoError(t, err)
			md := summaryMarkdown(t, doc, traces...)
			require.Contains(t, md, "Head · "+status)
			require.NotContains(t, md, "No API calls")
		})
	}
	t.Run("success overrides the inventory marker and proves zero", func(t *testing.T) {
		dir := t.TempDir()
		file := filepath.Join(dir, scriptPath)
		require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o755))
		require.NoError(t, os.WriteFile(file+".status", []byte("missing"), 0o600))
		require.NoError(t, os.WriteFile(file+".json", []byte(`[{"line":1,"title":"Set up","command":"apply","calls":[]}]`), 0o600))
		traces, err := loadTraces(dir, dir)
		require.NoError(t, err)
		doc, _ := comparisonPair(t, setup, strings.Replace(setup, "plan: no changes", "error: expected", 1))
		md := summaryMarkdown(t, doc, traces...)
		require.Contains(t, md, "Neither run made an API request")
		require.NotContains(t, md, "Incomplete run")
	})
	t.Run("a stale trace does not reach either request viewer", func(t *testing.T) {
		doc, tr := comparisonPair(t, completedEdit, completedEdit)
		tr.Steps[0].Line++
		r := doc.report([]trace{tr})
		require.Empty(t, r.Runs)
		require.NotNil(t, r.Summary)
	})
}

func TestCompareRequests(t *testing.T) {
	list := format.Call{Method: "GET", Operation: "ServiceList"}
	refresh := format.Call{Method: "POST", Operation: "ServiceRefresh"}
	put := format.Call{Method: "PUT", Operation: "ServiceUpdate"}
	before := []format.TraceStep{
		{Title: "Check", Command: "plan"},
		{Title: "Apply", Command: "apply", Calls: []format.Call{refresh, refresh, list, refresh, list}},
		{Title: "Check", Command: "plan", Calls: []format.Call{list}},
	}
	after := []format.TraceStep{
		{Title: "Check", Command: "plan"},
		{Title: "Apply", Command: "apply", Calls: []format.Call{refresh, list, put, list}},
		{Title: "Check", Command: "plan"},
	}
	run := newTrace(scriptPath, after, before)
	md := renderMarkdown(t, nil, []trace{run}, false)
	require.Contains(t, md, "| Apply | POST Refresh ×2 → GET List → POST Refresh → GET List | POST Refresh → GET List → PUT Update → GET List |")
	require.Contains(t, md, "| Check | GET List | No requests |")
	require.NotContains(t, md, "| Check | No requests | No requests |")
	require.NotContains(t, md, "sequenceDiagram")

	// Inserting a step and an unrelated trace must not turn a GET into a PUT.
	old := requestGraph([]trace{{File: scriptPath, Steps: run.Before}})
	extra := format.TraceStep{Title: "Start", Command: "plan"}
	next := requestGraph([]trace{
		newTrace("other.md", after, nil),
		newTrace(scriptPath, append([]format.TraceStep{extra}, after...), before),
	})
	ids := func(graph extraction[apiCall], method string) []string {
		var result []string
		for _, node := range graph.Entities {
			if node.Kind == method && strings.HasPrefix(node.ID, scriptPath+"#Apply:") {
				result = append(result, node.ID)
			}
		}
		return result
	}
	require.Len(t, ids(old, "GET"), 2)
	require.Equal(t, ids(old, "GET"), ids(next, "GET"))
	require.Len(t, ids(next, "PUT"), 1)
	require.NotContains(t, ids(old, "POST"), ids(next, "PUT")[0])
}

func TestLoadBothRuns(t *testing.T) {
	head, base := t.TempDir(), t.TempDir()
	const file = "check.md.json"
	const calls = `[{"line":1,"title":"Check","command":"plan","calls":[{"method":"GET","operation":"List"},{"method":"POST","operation":"Refresh"}]}]`
	require.NoError(t, os.WriteFile(filepath.Join(head, file), []byte(calls), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(base, file), []byte(calls), 0o600))
	runs, err := loadTraces(head, base)
	require.NoError(t, err)
	require.Contains(t, renderMarkdown(t, nil, runs, false), "Same request sequence")
	// Reordered calls change the report even when counts are identical.
	reordered := `[{"line":1,"title":"Check","command":"plan","calls":[{"method":"POST","operation":"Refresh"},{"method":"GET","operation":"List"}]}]`
	require.NoError(t, os.WriteFile(filepath.Join(base, file), []byte(reordered), 0o600))
	runs, err = loadTraces(head, base)
	require.NoError(t, err)
	require.Contains(t, renderMarkdown(t, nil, runs, false), "| Check | POST Refresh → GET List | GET List → POST Refresh |")
	require.NoError(t, os.WriteFile(filepath.Join(base, file), []byte("["), 0o600))
	_, err = loadTraces(head, base)
	require.ErrorContains(t, err, filepath.Join(base, file))
}

func TestMalformedTrace(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "broken.md.json")
	require.NoError(t, os.WriteFile(path, []byte("["), 0o600))
	_, err := loadTraces(dir, "")
	require.ErrorContains(t, err, path)
}

func TestMarkdownDelimiters(t *testing.T) {
	title := "x | \"]\n```\nclick n0; <b> {{.File}}"
	md := renderMarkdown(t, nil, []trace{newTrace(scriptPath, []format.TraceStep{
		{Line: 1, Command: "plan", Title: title, Calls: []format.Call{{Method: "GET", Operation: "List"}}},
	}, nil)}, true)
	require.Equal(t, 2, strings.Count(md, "```"))
	require.NotContains(t, md, "<b>")
	require.Contains(t, md, "{{.File}}")
	for _, row := range strings.Split(md, "\n") {
		if strings.HasPrefix(row, "|") {
			require.Equal(t, 3, strings.Count(row, "|"))
		}
	}
}
