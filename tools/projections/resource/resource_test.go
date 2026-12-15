package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/acctest/script/format"
	"github.com/aiven/terraform-provider-aiven/tools/projections/internal/schema"
)

func TestWriteEvidence(t *testing.T) {
	t.Parallel()
	// A green apply can include a redundant or unsuccessful POST. The
	// successful-write recorder alone cannot tell the two cases apart.
	put := format.Call{Method: "PUT", Operation: "ServiceUpdate"}
	approve := format.Call{Method: "POST", Operation: "ServiceApprove"}
	src := format.Step{Title: "Change IP", Verb: format.Apply, Output: []string{
		"plan: ~ update aiven_test.example",
		`api: ServiceUpdate PUT /service/secret-target {"ip":"secret-address"}`,
	}}
	original := step{src, []format.Call{put}}
	for _, tc := range []struct {
		name         string
		calls        []format.Call
		want, detail string
	}{
		{"same", []format.Call{put}, "OK", ""},
		{"extra read", []format.Call{{Method: "GET", Operation: "ServiceList"}, put}, "OK", ""},
		{"unconfirmed POST", []format.Call{approve, put}, review, "no recorded write"},
		{"possible retry", []format.Call{put, put}, review, "Extra attempt"},
		{"method replaced", []format.Call{{Method: "POST", Operation: "ServiceUpdate"}}, "Incomplete", "Cannot match"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pair := stepPair{old: original, new: step{src, tc.calls}}
			p := report{Resource: "aiven_test", Matched: 1}
			p.compare(pair, operationLabels([]stepPair{pair}), map[string]bool{})
			require.Equal(t, tc.want, p.Verdict())
			text := p.markdown()
			require.Contains(t, text, tc.detail)
			require.NotContains(t, text, "secret-")
		})
	}
}

func TestRecordedBodies(t *testing.T) {
	t.Parallel()
	const input = "# Fixture" + "\n\n" +
		"## 1. Change" + "\n\n" +
		"```console\n$ terraform apply\n```" + "\n\n" +
		"```diff output\napi: Change PUT /secret-target {…}\n  notes:\n      secret-multiline\n```" + "\n\n" +
		"<details><summary>JSON</summary>" + "\n\n" +
		"```json\n{\n  \"password\": \"secret-password\",\n  \"settings\": {\"region\": \"secret-region\"},\n  \"enabled\": true,\n  \"proxy\": null\n}\n```" + "\n\n" +
		"</details>"
	_, steps, err := format.Parse(format.Lines(input))
	require.NoError(t, err)
	b := accepted(steps[0].Output)["PUT Change"]
	require.Equal(t, "enabled · boolean, notes · multiline, password · string, proxy · null, settings · object", bodies(b))
	require.NotContains(t, bodies(b), "secret")
	require.Equal(t, describeBody(`{"ip":"example","other":1}`, nil), describeBody(`{"other":1, "ip": "example"}`, nil))
	require.NotEqual(t, describeBody(`{"ip":"new"}`, nil), describeBody(`{"ip":"old"}`, nil))
	require.True(t, describeBody("unparsed", nil).partial)
	require.True(t, describeBody(`{"private@example.org":"value"}`, nil).partial)
	require.Equal(t, "no body", describeBody("", nil).fields)
}

func TestReviewBodyChange(t *testing.T) {
	t.Parallel()
	change := func(body string) step {
		return step{
			format.Step{Title: "Set a value", Verb: format.Apply, Output: []string{"api: Set PUT /hidden " + body}},
			[]format.Call{{Method: "PUT", Operation: "Set"}},
		}
	}
	for _, tc := range []struct{ body, reason string }{
		{`{"ip":"new-secret"}`, "Recorded content changed"},
		{`{"ip":null}`, "Recorded fields or types changed"},
		{`{"ip":"old-secret","force":true}`, "force · boolean"},
	} {
		pair := stepPair{old: change(`{"ip":"old-secret"}`), new: change(tc.body)}
		p := report{Matched: 1}
		p.writes(pair, operationLabels([]stepPair{pair}), false)
		require.Equal(t, review, p.Verdict())
		require.Contains(t, p.markdown(), tc.reason)
		require.NotContains(t, p.markdown(), "-secret")
	}
}

func TestScriptBoundaries(t *testing.T) {
	t.Parallel()
	const script = "# Example\n## 1. Start" + "\n\n" +
		"```console\n$ terraform apply\n```" + "\n\n" +
		"```hcl\nresource \"aiven_test\" \"x\" {}\n```" + "\n\n" +
		"## 2. Check" + "\n\n" +
		"```console\n$ terraform plan\n```"
	const trace = `[{"line":2,"title":"Start","command":"apply","calls":[]},{"line":12,"title":"Check","command":"plan","calls":[]}]`
	makeSide := func(t *testing.T, file, doc, data string) revision {
		t.Helper()
		r := revision{dir: t.TempDir(), resource: "aiven_test"}
		write := func(name, content string) {
			path := filepath.Join(r.dir, name)
			require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
			require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
		}
		write("src/pkg/testdata/"+file, doc)
		if data != "" {
			write("traces/pkg/testdata/"+file+".json", data)
		}
		return r
	}
	base := makeSide(t, "test.md", script, trace)
	renamed := strings.Replace(script, "Start", "Create", 1)
	for _, tc := range []struct {
		name, doc, data string
		matched         int
		verdict         string
	}{
		{"empty is zero", script, trace, 2, "OK"},
		{"same explicit config as the inherited plan", script + "\n\n```hcl\nresource \"aiven_test\" \"x\" {}\n```", trace, 2, "OK"},
		{"new heading with its own trace", renamed, strings.Replace(trace, "Start", "Create", 1), 2, "OK"},
		{"new heading with the old trace", renamed, trace, 0, "Incomplete"},
		{"no trace", script, "", 0, "Incomplete"},
		{"stale trace", script, strings.Replace(trace, "12", "42", 1), 0, "Incomplete"},
		{"missing calls", script, strings.Replace(trace, "[]", "null", 1), 0, "Incomplete"},
		{"changed setup", strings.Replace(script, `"x"`, `"y"`, 1), trace, 0, "Incomplete"},
		{"changed later step", strings.Replace(script, "terraform plan", "terraform plan -summary", 1), trace, 1, "Incomplete"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := report{Resource: "aiven_test"}
			require.NoError(t, p.scripts(base, makeSide(t, "test.md", tc.doc, tc.data), "pkg"))
			require.Equal(t, tc.matched, p.Matched)
			require.Equal(t, tc.verdict, p.Verdict())
		})
	}
	t.Run("a move cannot establish new coverage", func(t *testing.T) {
		p := report{Resource: "aiven_test"}
		require.NoError(t, p.scripts(base, makeSide(t, "moved.md", script, trace), "pkg"))
		require.Zero(t, p.Matched)
		md := p.markdown()
		require.Contains(t, md, "2 steps only in Head")
		require.Contains(t, md, "may have moved or been renamed")
		require.NotContains(t, md, "new steps")
	})
}

func TestChangedPlanAndState(t *testing.T) {
	t.Parallel()
	snapshot := func(before string, extra ...string) step {
		lines := []string{"plan: ~ update aiven_test.test", "  address: " + before + " -> \"hidden\"", "state: aiven_test.test", "  id = \"hidden\""}
		return step{format.Step{Title: "Import", Verb: format.Apply, Output: slices.Concat(lines, extra)}, []format.Call{}}
	}
	pair := stepPair{old: snapshot(`""`), new: snapshot("null", "  selector = \"hidden\"")}
	added := map[string]bool{}
	p := report{Matched: 1, Resource: "aiven_test"}
	p.compare(pair, nil, added)
	require.True(t, added["selector"])
	require.Len(t, p.Findings(), 1)
	require.Equal(t, `"" → set`, p.Findings()[0].Before)
	require.Equal(t, "null → set", p.Findings()[0].After)
	require.NotContains(t, p.markdown(), "hidden")
}

func TestPublishedExample(t *testing.T) {
	t.Parallel()
	r := revision{dir: t.TempDir(), resource: "aiven_test", provider: &tfjson.ProviderSchema{}}
	write := func(file, content string) {
		p := filepath.Join(r.dir, "src", file)
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o700))
		require.NoError(t, os.WriteFile(p, []byte(content), 0o600))
	}
	const example = `resource "aiven_test" "sample" {
  project = aiven_project.example.name
  selector = azure_endpoint.first.id
  address = azure_endpoint.first.ip[0].address
}`
	write("examples/resources/aiven_test/resource.tf", example)
	write("docs/resources/test.md", "---\n# generated by a tool\n---\n\n# aiven_test (Resource)\n\nActual summary.\n\n"+
		"~> **Check the ID.** Before apply.\n\n## Example Usage\n\n```terraform\n"+example+"\n```\n")
	e, err := r.example()
	require.NoError(t, err)
	require.True(t, e.embedded)
	require.Equal(t, "Actual summary.", e.intro)
	require.Equal(t, "Check the ID. Before apply.", e.advice)
	require.Equal(t, "Same source as address.", e.sharedSource("selector", e.refs["selector"].text))
	require.True(t, e.refs["project"].invalid)

	// The generator keeps standalone examples small and expands references
	// to other resources in the published page.
	write("examples/resources/aiven_test/resource.tf", `resource "aiven_test" "sample" { project = "example" }`)
	e, err = r.example()
	require.NoError(t, err)
	require.True(t, e.embedded)
	require.True(t, e.refs["project"].invalid)
	require.Equal(t, "docs/resources/test.md", e.refs["project"].file)
	require.Equal(t, 15, e.refs["project"].line)

	write("examples/resources/aiven_test/resource.tf", `resource "aiven_test" "other" {}`)
	e, err = r.example()
	require.NoError(t, err)
	require.False(t, e.embedded)
}

func TestImportTargets(t *testing.T) {
	t.Parallel()
	const addr = "aiven_test.example"
	const cmd = "terraform import " + addr + " PROJECT/SERVICE_NAME"
	value, ok := importShape(cmd, addr, "\n"+cmd+"\n")
	require.True(t, ok)
	require.Equal(t, "PROJECT/SERVICE_NAME", value)
	annotated := cmd + "\n# For a specific connection\n# " + cmd + "/CONNECTION"
	_, ok = importShape(annotated, addr, "\n"+annotated+"\n")
	require.True(t, ok)
	_, ok = importShape(annotated, addr, "\n"+cmd+"\n")
	require.False(t, ok)
	_, ok = importShape(cmd, "aiven_test.wrong", "\n"+cmd+"\n")
	require.False(t, ok)
	schema := &tfjson.IdentitySchema{Attributes: map[string]*tfjson.IdentityAttribute{
		"project": {RequiredForImport: true}, "service_name": {RequiredForImport: true},
	}}
	doc := "```terraform\nimport {\n to = " + addr + "\n identity = {project = \"PROJECT\", service_name = \"SERVICE\"}\n}\n```"
	keys, ok := identityExample(doc, addr, schema)
	require.True(t, ok)
	require.Equal(t, "project, service_name", keys)
	_, ok = identityExample(doc, "aiven_test.wrong", schema)
	require.False(t, ok)
	_, ok = identityExample(strings.Replace(doc, "project =", "typo =", 1), addr, schema)
	require.False(t, ok)
	_, ok = identityExample(strings.Replace(doc, ", service_name = \"SERVICE\"", "", 1), addr, schema)
	require.False(t, ok)
}

func TestSchemaReportOnlyPublishesMetadata(t *testing.T) {
	t.Parallel()
	const name = "aiven_example"
	mkRevision := func(sha, input string, sensitive bool) revision {
		t.Helper()
		example := fmt.Sprintf(`resource "aiven_example" "%[1]s" {
  project = aiven_project.%[1]s.name
  password = "%[1]s"
  token = var.credentials.%[1]s
  subscription = data.azurerm_client_config.%[1]s.subscription_id
}`, input)
		cli := "terraform import aiven_example." + input + " PROJECT/" + input
		doc := "---\n---\n\n# aiven_example (Resource)\n\n" + input + ".\n\n~> **Important** " + input + "\n\n" +
			"## Example Usage\n\n```terraform\n" + example + "\n```\n\n## Schema\n\n- `password` " + input +
			"\n\n## Import\n```sh\n" + cli + "\n```\n"
		dir := t.TempDir()
		for file, content := range map[string]string{
			"examples/resources/aiven_example/resource.tf": example,
			"examples/resources/aiven_example/import.sh":   cli,
			"docs/resources/example.md":                    doc,
		} {
			path := filepath.Join(dir, "src", file)
			require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
			require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
		}
		return revision{
			dir: dir, sha: strings.Repeat(sha, 40), resource: name,
			completions: map[string]completion{"password": {Detail: input, Documentation: json.RawMessage(`"` + input + `"`)}},
			provider: &tfjson.ProviderSchema{ResourceSchemas: map[string]*tfjson.Schema{
				name: {Block: &tfjson.SchemaBlock{Attributes: map[string]*tfjson.SchemaAttribute{
					"project": {Required: true}, "password": {Optional: true, Sensitive: sensitive, Description: "`" + input + "`"},
				}}},
			}},
		}
	}
	a, b := mkRevision("a", "PRIVATE_BEFORE", true), mkRevision("b", "PRIVATE_AFTER", false)
	p := report{Resource: name, SchemaOnly: true}
	p.examples(a, b)
	// No probe directory here, so Terraform validation is unavailable.
	p.editor(a, b)
	out := t.TempDir()
	require.NoError(t, p.render(out))
	for _, ext := range []string{"html", "md", "json"} {
		data, err := os.ReadFile(filepath.Join(out, "review."+ext))
		require.NoError(t, err)
		require.False(t, bytes.Contains(data, []byte("PRIVATE_")), "raw example or completion in %s", ext)
		require.Contains(t, string(data), "var.credentials")
		require.Contains(t, string(data), "azurerm_client_config → subscription_id")
		require.Contains(t, string(data), "password")
		require.Contains(t, string(data), "sensitive")
		require.Contains(t, string(data), "docs/resources/example.md")
	}
	require.Equal(t, review, schemaChange(&tfjson.SchemaAttribute{WriteOnly: true}, &tfjson.SchemaAttribute{}))
}

func TestSchemaInventory(t *testing.T) {
	t.Parallel()
	old := revision{resource: "aiven_test", sha: strings.Repeat("a", 40), provider: &tfjson.ProviderSchema{
		ResourceSchemas: map[string]*tfjson.Schema{"aiven_test": {}},
	}}
	next := revision{resource: old.resource, sha: strings.Repeat("b", 40), provider: &tfjson.ProviderSchema{}}
	var totals schema.Summary
	require.Equal(t, review, compareSchema(old, next, &totals).Verdict())
	require.Equal(t, "OK", compareSchema(next, old, &totals).Verdict())
	require.Equal(t, "Incomplete", compareSchema(next, next, &totals).Verdict())
	require.Equal(t, 2, totals.Editor)
	require.Equal(t, 1, totals.Review)
	require.Equal(t, 1, totals.Missing)
}

func TestCompletionMessages(t *testing.T) {
	t.Parallel()
	frame := func(s string) string { return fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(s), s) }
	messages := frame(`{"method":"textDocument/publishDiagnostics"}`) +
		frame(`{"method":"window/workDoneProgress/create","id":"server"}`) +
		frame(`{"id":1,"result":{"items":[]}}`)
	in := new(bytes.Buffer)
	srv := languageServer{in: in, out: bufio.NewReader(strings.NewReader(messages))}
	data, err := srv.call("textDocument/completion", nil)
	require.NoError(t, err)
	require.JSONEq(t, `{"items":[]}`, string(data))
	require.Contains(t, in.String(), `"id":"server"`)
}

func TestChangedHelp(t *testing.T) {
	t.Parallel()
	a := completion{Documentation: json.RawMessage(`"Client group. Maximum length 255. Forces replacement."`)}
	b := completion{Documentation: json.RawMessage(`{"kind":"markdown","value":"Client group. Length 1 to 255. Forces replacement."}`)}
	before, after := changedHelp(a, b)
	require.Equal(t, "Maximum length 255", before)
	require.Equal(t, "Length 1 to 255", after)
	b.Documentation = json.RawMessage(`{"value":"Client group.\nMaximum length 255. Forces replacement."}`)
	before, after = changedHelp(a, b)
	require.Empty(t, before)
	require.Empty(t, after)
	require.Equal(t, "Maximum length 255", a.helpSummary("Maximum length: 255", nil))
	require.Equal(t, "Length 1 to 255", b.helpSummary("Length must be between 1 and 255.", nil))
	require.Equal(t, "5 words", b.helpSummary("Maximum length: 255 plus secret", nil))
}

func TestCompletionCodeSpans(t *testing.T) {
	t.Parallel()
	schema := &tfjson.SchemaAttribute{Description: "Project name. Must match pattern: `^[a-zA-Z0-9_-]*$`. Use `project`."}
	plain := completion{Documentation: json.RawMessage(`"Project name. Must match pattern: ^[a-zA-Z0-9-]$. Use project."`)}
	fragment := "Must match pattern: ^[a-zA-Z0-9-]$"
	require.Contains(t, plain.helpSummary(fragment, schema), "editor differs")
	require.Equal(t, "—", plain.helpSummary("", schema))
	require.Equal(t, "4 words", plain.helpSummary(fragment, nil))
	intact := completion{Documentation: json.RawMessage(`"Must match pattern: ^[a-zA-Z0-9_-]*$. Use project."`)}
	require.Equal(t, "4 words", intact.helpSummary("Must match pattern: ^[a-zA-Z0-9_-]*$", schema))
}

func TestNestedSchema(t *testing.T) {
	t.Parallel()
	group := func(fields map[string]*tfjson.SchemaAttribute) *tfjson.SchemaBlock {
		return &tfjson.SchemaBlock{NestedBlocks: map[string]*tfjson.SchemaBlockType{
			"settings": {Block: &tfjson.SchemaBlock{Attributes: fields}},
		}}
	}
	state := group(map[string]*tfjson.SchemaAttribute{"legacy": {
		Computed: true, AttributeNestedType: &tfjson.SchemaNestedAttributeType{
			NestingMode: tfjson.SchemaNestingModeList,
			Attributes:  map[string]*tfjson.SchemaAttribute{"enabled": {Computed: true}},
		},
	}})
	var s section
	s.nestedSchema("", group(nil), state)
	require.Len(t, s.Rows, 1)
	require.Equal(t, "settings.legacy", s.Rows[0].Check)
	require.Equal(t, "list · computed", s.Rows[0].After)
	updated := group(map[string]*tfjson.SchemaAttribute{"legacy": {
		Computed: true, AttributeNestedType: &tfjson.SchemaNestedAttributeType{NestingMode: tfjson.SchemaNestingModeList},
	}})
	s.nestedSchema("", state, updated)
	require.Len(t, s.Rows, 2)
	require.Equal(t, "settings.legacy.enabled", s.Rows[1].Check)
	require.Equal(t, review, s.Rows[1].Status)

	// Container changes matter even when the element schema stays the same.
	previous, next := group(nil), group(nil)
	previous.NestedBlocks["settings"].NestingMode = tfjson.SchemaNestingModeList
	next.NestedBlocks["settings"].NestingMode = tfjson.SchemaNestingModeSet
	next.NestedBlocks["settings"].MaxItems = 2
	var blocks section
	blocks.nestedSchema("", previous, next)
	require.Len(t, blocks.Rows, 1)
	require.Equal(t, "settings", blocks.Rows[0].Check)
	require.Equal(t, "list", blocks.Rows[0].Before)
	require.Equal(t, "set · max 2", blocks.Rows[0].After)
	require.Equal(t, review, blocks.Rows[0].Status)

	attr := updated.NestedBlocks["settings"].Block.Attributes["legacy"]
	limited := &tfjson.SchemaAttribute{Computed: true, AttributeNestedType: &tfjson.SchemaNestedAttributeType{
		NestingMode: tfjson.SchemaNestingModeList, MinItems: 1,
	}}
	require.NotEqual(t, attrLabel(attr), attrLabel(limited))
	require.Equal(t, review, schemaChange(attr, limited))
}

func TestVerdictAndRendering(t *testing.T) {
	t.Parallel()
	p := report{Resource: "aiven_test"}
	require.Equal(t, "Incomplete", p.Verdict())
	p.Matched = 1
	p.Examples.add(fixed, "example", "broken", "fixed", "")
	require.Equal(t, "OK", p.Verdict())
	p.Editor.add(missing, "Suggestions", "", "", "")
	require.Equal(t, "Incomplete", p.Verdict())
	p.Behavior.add(review, "Apply", "expected error", "success", "")
	require.Equal(t, review, p.Verdict())
	p.Examples.add(failed, "<img src=x> | [link](x)", "ok", "mismatch", "")
	require.Equal(t, "Not OK", p.Verdict())
	dir := t.TempDir()
	require.NoError(t, p.render(dir))
	result, err := os.ReadFile(filepath.Join(dir, "review.json"))
	require.NoError(t, err)
	var saved report
	require.NoError(t, json.Unmarshal(result, &saved))
	require.Equal(t, p, saved)
	for _, ext := range []string{"html", "md"} {
		data, err := os.ReadFile(filepath.Join(dir, "review."+ext))
		require.NoError(t, err)
		require.NotContains(t, string(data), "<img")
		require.NotContains(t, string(data), "terraform-requests.html")
		require.Contains(t, string(data), "Not OK")
	}
	require.NotContains(t, p.markdown(), "[link](x)")
}
