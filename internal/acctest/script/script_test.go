package script

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/kafkaschemaregistry"
	"github.com/aiven/go-client-codegen/handler/kafkatopic"
	tfjson "github.com/hashicorp/terraform-json"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/acctest/script/format"
)

func TestParse(t *testing.T) {
	lines, err := read("testdata/syntax.md")
	require.NoError(t, err)
	preamble, steps, err := parse(lines)
	require.NoError(t, err)
	require.Len(t, steps, 7)
	assert.Equal(t, "# Syntax", preamble[0])
	assert.Equal(t, "Create", steps[0].Title)
	assert.Contains(t, steps[0].config, "policy = <<EOF")
	assert.Equal(t, []string{"plan: + create aiven_x.x"}, steps[0].Output)
	assert.Contains(t, steps[1].config, `{"a": -1}`)
	assert.Equal(t, []string{"error: a policy must be positive"}, steps[1].Output)
	assert.Contains(t, steps[2].config, `{"a": 2}`)
	assert.Equal(t, []string{"DELETE", "/v1/x", ""}, steps[3].Args)
	assert.Equal(t, steps[2].config, steps[4].config, "a plan without a config runs the last config")
	assert.Equal(t, []string{"aiven_x.x", "${project}/x"}, steps[5].Args)
	assert.Equal(t, format.Destroy, steps[6].Verb)
	assert.NoError(t, checkLayout(lines, preamble, steps))
}

func TestCheckUnitSteps(t *testing.T) {
	apply := &step{Step: format.Step{Verb: format.Apply}}
	destroy := &step{Step: format.Step{Verb: format.Destroy}}
	api := &step{Step: format.Step{Verb: format.API}}
	external := &step{Step: format.Step{Verb: format.Plan, Provider: "4.68.0"}}
	require.NoError(t, checkUnitSteps([]*step{apply, destroy}))
	require.ErrorContains(t, checkUnitSteps([]*step{apply, api}), "RunUnit")
	require.ErrorContains(t, checkUnitSteps([]*step{apply, external}), "RunUnit")
}

func TestTracePath(t *testing.T) {
	root, err := filepath.Abs("../../..")
	require.NoError(t, err)
	const script = "testdata/syntax.md"
	const trace = "internal/acctest/script/testdata/syntax.md.json"
	require.Equal(t, filepath.Join(root, "traces", trace), tracePath("traces", script))
	dir := t.TempDir()
	require.Equal(t, filepath.Join(dir, trace), tracePath(dir, script))
}

func TestTracePathOutsideModule(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), nil, 0o600))
	t.Chdir(dir)
	require.Empty(t, tracePath("traces", "../outside.md"))
}

func TestLocalTransportCanceledBeforeDispatch(t *testing.T) {
	transport := &localTransport{t: t, handler: NoAPICalls(t)}
	transport.start(&format.Step{Title: "Read", Verb: format.Plan})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	resp, err := transport.RoundTrip(httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil))
	require.ErrorIs(t, err, context.Canceled)
	require.Nil(t, resp)
	require.Empty(t, transport.steps[0].Calls)
}

func TestLocalTransportDeadlineDuringRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		transport := &localTransport{t: t, handler: http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			<-req.Context().Done()
			w.WriteHeader(http.StatusOK)
		})}
		transport.start(&format.Step{Title: "Update", Verb: format.Apply})
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		rec := new(recorder)

		resp, err := rec.wrap(transport).RoundTrip(httptest.NewRequestWithContext(ctx, http.MethodPut, "/", nil))
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.Nil(t, resp)
		require.Len(t, transport.steps[0].Calls, 1)
		require.Empty(t, rec.take())
	})
}

func TestLocalTransportTrace(t *testing.T) {
	transport := &localTransport{t: t, handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "response")
	})}
	request := func(method, operation string) {
		t.Helper()
		ctx := context.WithValue(t.Context(), avngen.OperationIDKey{}, operation)
		req, err := http.NewRequestWithContext(ctx, method, "https://aiven.invalid/private", strings.NewReader("body"))
		require.NoError(t, err)
		req.Header.Set("Authorization", "token")
		resp, err := transport.RoundTrip(req)
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
	}
	transport.start(&format.Step{Title: "Apply", Line: 5, Verb: format.Apply})
	request(http.MethodPost, "Refresh")
	request(http.MethodGet, "List")
	request(http.MethodGet, "List")
	transport.start(&format.Step{Title: "Plan", Line: 12, Verb: format.Plan})
	out := filepath.Join(t.TempDir(), "script.json")
	transport.writeTrace(out)
	data, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.JSONEq(t, `[
		{"line":5,"title":"Apply","command":"apply","calls":[
			{"method":"POST","operation":"Refresh"},
			{"method":"GET","operation":"List"},
			{"method":"GET","operation":"List"}
		]},
		{"line":12,"title":"Plan","command":"plan","calls":[]}
	]`, string(data))
}

// Exercise the real test log and Actions annotations in a failing child test.
func TestActionsFailureOutput(t *testing.T) {
	if os.Getenv("SCRIPT_TEST_FAILURE") == "1" {
		s := &step{Step: format.Step{
			Line: 10, Number: 1, Title: "Plan", Verb: format.Plan,
			Command: "$ TOKEN=PRIVATE_COMMAND terraform plan", Output: []string{"error: PRIVATE_EXPECTATION"},
		}}
		r := &reporter{T: t, path: "testdata/example.md", annotate: true, steps: []*step{s}}
		r.differs(s, []string{"api: Update PUT /PRIVATE_TARGET?key=PRIVATE_QUERY PRIVATE_BODY"})
		r.patch(s.Output, []string{"PRIVATE_PATCH"})
		r.Errorf("Step 1/1 error: PRIVATE_DIAGNOSTIC")
		NoAPICalls(t).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/PRIVATE_URL", nil))
		return
	}
	exe, err := os.Executable()
	require.NoError(t, err)
	cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestActionsFailureOutput$")
	cmd.Env = []string{"SCRIPT_TEST_FAILURE=1"}
	log, err := cmd.CombinedOutput()
	require.Error(t, err)
	require.Zero(t, strings.Count(string(log), "PRIVATE_"), "diagnostic, diff or URL reached the test log")
	require.Equal(t, 2, strings.Count(string(log), "::error file="))
	require.Contains(t, string(log), "step 1 (plan)")
	require.Contains(t, string(log), "Run the script locally")
}

func TestLocalTransportRetry(t *testing.T) {
	// The generated client only retries a 408 when the response includes its request.
	status := http.StatusRequestTimeout
	transport := &localTransport{t: t, handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		status = http.StatusOK
		_, _ = io.WriteString(w, `{"connections":[]}`)
	})}
	client, err := avngen.NewClient(
		avngen.HostOpt("https://aiven.invalid"),
		avngen.TokenOpt("local-test"),
		avngen.DebugOpt(false),
		avngen.RetryMaxOpt(1),
		avngen.RetryWaitMinOpt(0),
		avngen.RetryWaitMaxOpt(0),
		avngen.TransportOpt(func(http.RoundTripper) http.RoundTripper { return transport }),
	)
	require.NoError(t, err)
	transport.start(&format.Step{Title: "Read", Verb: format.Plan})
	_, err = client.ServicePrivatelinkAzureConnectionList(t.Context(), "p", "s")
	require.NoError(t, err)
	list := format.Call{Method: "GET", Operation: "ServicePrivatelinkAzureConnectionList"}
	require.Equal(t, []format.Call{list, list}, transport.steps[0].Calls)
}

func TestFrameworkFactoriesServiceCache(t *testing.T) {
	state := "RUNNING"
	api := http.NewServeMux()
	api.HandleFunc("GET /v1/project/p/service/s", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"service":{"service_type":"kafka","state":%q}}`, state)
	})
	api.HandleFunc("GET /v1/project/p/service/s/kafka/schema-registry/acl", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"acl":[{"id":"one","permission":"schema_registry_read","resource":"*","username":"user"}]}`)
	})
	transport := &localTransport{t: t, handler: api}
	transport.start(&format.Step{Title: "Read ACL", Verb: format.Plan})
	readACL := func(factory func() (tfprotov6.ProviderServer, error)) []*tfprotov6.Diagnostic {
		t.Helper()
		server, err := factory()
		require.NoError(t, err)
		configured, err := server.ConfigureProvider(t.Context(), &tfprotov6.ConfigureProviderRequest{
			Config: &tfprotov6.DynamicValue{JSON: []byte("{}")},
		})
		require.NoError(t, err)
		require.Empty(t, configured.Diagnostics)
		read, err := server.ReadDataSource(t.Context(), &tfprotov6.ReadDataSourceRequest{
			TypeName: "aiven_kafka_schema_registry_acl",
			Config:   &tfprotov6.DynamicValue{JSON: []byte(`{"project":"p","service_name":"s","acl_id":"one"}`)},
		})
		require.NoError(t, err)
		return read.Diagnostics
	}

	first := FrameworkFactories(t, transport)["aiven"]
	require.Empty(t, readACL(first))
	state = "POWEROFF"
	// A new server for the next step reuses this fixture's readiness check.
	require.Empty(t, readACL(first))

	// A different fixture must check the same service for itself.
	second := FrameworkFactories(t, transport)["aiven"]
	diags := readACL(second)
	require.Len(t, diags, 1)
	require.Equal(t, tfprotov6.DiagnosticSeverityError, diags[0].Severity)
	require.Contains(t, diags[0].Detail, "power on p/s first")
}

func TestSDKClientRetry(t *testing.T) {
	// A retry is two observed attempts but only one accepted write in the script.
	status := http.StatusRequestTimeout
	transport := &localTransport{t: t, handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		status = http.StatusOK
		_, _ = io.WriteString(w, `{"message":"refreshed"}`)
	})}
	rec := new(recorder)
	const op = "ServicePrivatelinkAzureRefresh"
	client := SDKClient(t, rec.wrap(transport), map[string]string{
		"POST /v1/project/p/service/s/privatelink/azure/refresh": op,
	})
	transport.start(&format.Step{Title: "Discover", Verb: format.Apply})
	require.NoError(t, client.AzurePrivatelink.Refresh(t.Context(), "p", "s"))
	refresh := format.Call{Method: "POST", Operation: op}
	require.Equal(t, []format.Call{refresh, refresh}, transport.steps[0].Calls)
	writes := rec.take()
	require.Len(t, writes, 1)
	require.Equal(t, op, writes[0].operation)
}

// TestParseScripts checks the layout even for scripts that need live credentials.
func TestParseScripts(t *testing.T) {
	var paths []string
	err := filepath.WalkDir("../..", func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && filepath.Ext(path) == ".md" && filepath.Base(filepath.Dir(path)) == "testdata" {
			paths = append(paths, path)
		}
		return err
	})
	require.NoError(t, err)
	require.Greater(t, len(paths), 1)
	for _, path := range paths {
		lines, err := read(path)
		require.NoError(t, err)
		preamble, steps, err := parse(lines)
		if err != nil && os.Getenv("GITHUB_ACTIONS") == "true" {
			t.Errorf("%s: invalid Terraform script, check the Markdown locally", path)
			continue
		}
		if assert.NoError(t, err, path) {
			assert.NoError(t, checkLayout(lines, preamble, steps), path)
		}
	}
}

// md builds a script of steps, each a command, an optional config block and an output.
func md(steps ...string) []string {
	var b strings.Builder
	for i, s := range steps {
		fmt.Fprintf(&b, "## %d. Step\n\n%s\n\n", i+1, s)
	}
	return strings.Split(strings.TrimSuffix(b.String(), "\n\n"), "\n")
}

const (
	applyA  = "```console\n$ terraform apply\n```\n\n```hcl\na\n```"
	planA   = "```console\n$ terraform plan\n```\n\n```hcl\na\n```"
	destroy = "```console\n$ terraform destroy\n```"
)

func TestInheritedConfig(t *testing.T) {
	const implicit = "```console\n$ terraform plan\n```"
	const edit = "```console\n$ terraform apply\n```\n\n```diff\n-a\n+b\n```"
	const rejected = "\n\n```diff output\nerror: refused\n```"
	for _, tc := range []struct {
		name, first, change, want string
	}{
		{"failed edit keeps the applied config", applyA, edit + rejected, "a"},
		{"successful edit replaces the applied config", applyA, edit, "b"},
		{"no successful apply uses the latest config", planA, edit + rejected, "b"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, steps, err := parse(md(tc.first, tc.change, implicit, destroy))
			require.NoError(t, err)
			require.Equal(t, tc.want, steps[2].config)
		})
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string][]string{
		"stale diff":       md(applyA, "```console\n$ terraform apply\n```\n\n```diff\n-b\n+c\n```", destroy),
		"no fence end":     md("```console\n$ terraform apply\n```\n\n```hcl\na"),
		"no destroy":       md(applyA),
		"destroy not last": md(applyA, destroy, planA),
		"api last":         md(planA, "```console\n$ api DELETE /x\n```"),
		"api output":       md(planA, "```console\n$ api DELETE /x\n```\n\n```diff output\napi: x\n```", planA),
		"unknown flag":     md("```console\n$ terraform apply -auto-approve\n```\n\n```hcl\na\n```", destroy),
		"unknown command":  md("```console\n$ terraform refresh\n```"),
		"api method":       md(planA, "```console\n$ api GET /x\n```", planA),
		"api path":         md(planA, "```console\n$ api PUT x\n```", planA),
		"import args":      md("```console\n$ terraform import\n```\n\n```hcl\na\n```"),
		"no config":        md("```console\n$ terraform plan\n```"),
		"no command":       md("```hcl\na\n```"),
		"two commands":     md("```console\n$ terraform plan\n$ terraform apply\n```"),
		"text after":       md(planA + "\n\nprose"),
		"empty output":     md(planA + "\n\n```diff output\n```"),
		"text output":      md(planA + "\n\n```text\nplan: no changes\n```"),
		"blocks order":     md("```console\n$ terraform plan\n```\n\n```diff output\nplan: no changes\n```\n\n```hcl\na\n```"),
		"no prompt":        md("```console\nterraform plan\n```\n\n```hcl\na\n```"),
		"sh block":         md("```sh\n$ terraform plan\n```\n\n```hcl\na\n```"),
		"destroy error":    md(applyA, "```console\n$ terraform destroy\n```\n\n```diff output\nerror: blocked\n```"),
		"empty error":      md(planA + "\n\n```diff output\nerror: \n```"),
		"error in config": md(
			"```console\n$ terraform plan\n```\n\n```hcl\ncompatibility_level = \"FORWARD\"\n```\n\n" +
				"```diff output\nerror: compatibility_level = \"FORWARD\"\n```",
		),
		"destroy config":  md(applyA, "```console\n$ terraform destroy\n```\n\n```hcl\na\n```"),
		"heading in step": md(planA + "\n\n### More"),
		"bad heading":     append([]string{"# Title", "", "## Create", ""}, md(planA)...),
	}
	for name, lines := range cases {
		t.Run(name, func(t *testing.T) {
			_, _, err := parse(lines)
			assert.Error(t, err)
		})
	}
}

func TestParseHeadingInFence(t *testing.T) {
	_, steps, err := parse(md("```console\n$ terraform apply\n```\n\n```hcl\nx = <<EOT\n## 3. Not a step\nEOT\n```", destroy))
	require.NoError(t, err)
	require.Len(t, steps, 2)
	assert.Contains(t, steps[0].config, "## 3. Not a step")
}

func TestParseFlags(t *testing.T) {
	_, steps, err := parse(md("```console\n$ terraform apply -provider=4.56.0 -summary -expect-changes -state=full\n```\n\n```hcl\na\n```", destroy))
	require.NoError(t, err)
	assert.Equal(t, "4.56.0", steps[0].Provider)
	assert.True(t, steps[0].Summary)
	assert.True(t, steps[0].ExpectChanges)
	assert.True(t, steps[0].FullState)
	_, _, err = parse(md("```console\n$ terraform plan -expect-changes\n```\n\n```hcl\na\n```"))
	require.Error(t, err, "only an apply takes -expect-changes")
	_, _, err = parse(md("```console\n$ terraform plan -state=full\n```\n\n```hcl\na\n```"))
	require.Error(t, err, "only an apply takes -state=full")

	_, steps, err = parse(md(
		"```console\n$ AIVEN_ALLOW_IP_FILTER_PURGE=1 terraform apply\n```\n\n```hcl\na\n```",
		"```console\n$ terraform apply\n```\n\n```hcl\na\n```",
		destroy,
	))
	require.NoError(t, err)
	assert.Equal(t, []string{"AIVEN_ALLOW_IP_FILTER_PURGE=1"}, steps[0].Env)
	assert.Empty(t, steps[1].Env)
	_, _, err = parse(md(applyA, "```console\n$ AIVEN_ALLOW_IP_FILTER_PURGE=1 terraform destroy\n```"))
	require.Error(t, err, "destroy rejects environment variables")
	_, _, err = parse(md(planA, "```console\n$ allow_ip=1 terraform apply\n```\n\n```hcl\na\n```", planA, destroy))
	require.Error(t, err, "lowercase env prefix is an unknown command")
	_, _, err = parse(md(planA, "```console\n$ FOO=1 api DELETE /x\n```", planA, destroy))
	require.Error(t, err, "api rejects environment variables")
}

func TestParseAPIBody(t *testing.T) {
	_, steps, err := parse(md(planA, "```console\n$ api PUT /x {\"a\": \"b c\"}\n```", planA))
	require.NoError(t, err)
	assert.Equal(t, []string{"PUT", "/x", `{"a": "b c"}`}, steps[1].Args)
}

func TestRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.md")
	src := "## 1. Plan\r\n\r\n```console \r\n$ terraform plan\r\n``` \r\n\r\n```hcl\r\na\r\n```\r\n"
	require.NoError(t, os.WriteFile(path, []byte(src), 0o600))
	lines, err := read(path)
	require.NoError(t, err)
	_, steps, err := parse(lines)
	require.NoError(t, err)
	assert.Equal(t, format.Plan, steps[0].Verb)
	assert.Equal(t, "a", steps[0].config)
}

func TestParseErrorLine(t *testing.T) {
	_, _, err := parse(append([]string{"# Title", ""}, md(planA, "```console\n$ terraform refresh\n```")...))
	assert.EqualError(t, err, `13: step 2 "Step": unknown command "refresh"`)
}

func TestRender(t *testing.T) {
	lines := append([]string{"# Title", "", "Prose.", ""}, md(applyA, destroy)...)
	preamble, steps, err := parse(lines)
	require.NoError(t, err)
	require.Error(t, checkLayout(lines, preamble, steps), "no contents")

	steps[0].Title = "Create `x`"
	got := render(preamble, steps, [][]string{{"plan: + create aiven_x.x"}, nil})
	want := []string{
		"# Title", "", "Prose.", "",
		"1. [Create `x`](#1-create-x)",
		"2. [Step](#2-step)",
		"",
		"## 1. Create `x`", "", "```console", "$ terraform apply", "```", "", "```hcl", "a", "```",
		"", "```diff output", "plan: + create aiven_x.x", "```",
		"",
		"## 2. Step", "", "```console", "$ terraform destroy", "```",
	}
	assert.Equal(t, want, got)

	preamble, steps, err = parse(got)
	require.NoError(t, err)
	assert.NoError(t, checkLayout(got, preamble, steps))
	assert.Equal(t, got, render(preamble, steps, [][]string{{"plan: + create aiven_x.x"}, nil}), "a render is stable")

	stale := slices.Clone(got)
	stale[slices.Index(stale, "## 2. Step")] = "## 5. Step"
	preamble, steps, err = parse(stale)
	require.NoError(t, err)
	require.Error(t, checkLayout(stale, preamble, steps), "a stale step number")
	assert.Equal(t, got, render(preamble, steps, [][]string{{"plan: + create aiven_x.x"}, nil}), "renumbered")
}

func TestRenderBodies(t *testing.T) {
	_, steps, err := parse(md(applyA, destroy))
	require.NoError(t, err)
	wantOutput := []string{
		"api: Create /x/<masked-1>",
		"  {",
		`    "a": 1`,
		"  }",
		"  schema:",
		"      x",
		"api: Delete /y",
		"api: Put /z {}",
		"api: Put /z",
		"  [",
		"    1",
		"  ]",
	}
	got := render(nil, steps, [][]string{wantOutput, nil})
	want := []string{
		"1. [Step](#1-step)", "2. [Step](#2-step)", "",
		"## 1. Step", "", "```console", "$ terraform apply", "```", "", "```hcl", "a", "```",
		"", "```diff output",
		"api: Create /x/<masked-1> {…}",
		"  schema:",
		"      x",
		"api: Delete /y",
		"api: Put /z {}",
		"api: Put /z {…}",
		"```",
		"", "<details><summary><code>Create /x/&lt;masked-1&gt;</code></summary>", "", "```json", "{", `  "a": 1`, "}", "```", "", "</details>",
		"", "<details><summary><code>Put /z</code></summary>", "", "```json", "[", "  1", "]", "```", "", "</details>",
		"",
		"## 2. Step", "", "```console", "$ terraform destroy", "```",
	}
	assert.Equal(t, want, got)

	preamble, steps, err := parse(got)
	require.NoError(t, err)
	assert.Equal(t, wantOutput, steps[0].Output, "the bodies go back under their writes")
	assert.Equal(t, slices.Index(got, `  "a": 1`)+1, steps[0].OutputAt[2], "a body line is at its line in the script")
	require.NoError(t, checkLayout(got, preamble, steps))

	cases := map[string]struct {
		lines []string
		err   string
	}{
		"no body": {
			md(planA + "\n\n```diff output\napi: Create /x {…}\n```"),
			"no json block",
		},
		"extra body": {
			md(planA + "\n\n```diff output\nplan: no changes\n```\n\n<details><summary>x</summary>\n\n```json\n{}\n```\n\n</details>"),
			"a json block without a write",
		},
		"no close": {
			md(planA + "\n\n```diff output\napi: Create /x {…}\n```\n\n<details><summary>x</summary>\n\n```json\n{}\n```"),
			"no </details>",
		},
		"stray html": {
			md(planA + "\n\n<details><summary>x</summary>\n\n```diff output\nplan: no changes\n```"),
			"text after the command",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, _, err := parse(c.lines)
			assert.ErrorContains(t, err, c.err)
		})
	}
}

func TestHasStrings(t *testing.T) {
	assert.True(t, hasStrings(`{"compatibilityLevel":"FULL"}`, `{"compatibility":"FULL"}`))
	assert.False(t, hasStrings(`{"compatibilityLevel":"BACKWARD"}`, `{"compatibility":"FULL"}`))
	assert.True(t, hasStrings(`{}`, ""))
	assert.True(t, hasStrings(`{"topic_description":"say \"hi\" \u003c3"}`, `{"description":"say \"hi\" <3"}`))
	assert.False(t, hasStrings(`{"FULL":1}`, `{"compatibility":"FULL"}`), "a key isn't a value")
}

func TestVars(t *testing.T) {
	v := newVars(`name = "${topic}-${count.index}" ${topic_two}`, map[string]string{"project": "p1", "service": "p1-kafka"})
	topic := v.expand("${topic}")
	assert.True(t, strings.HasPrefix(topic, "test-acc-topic-"), topic)
	assert.True(t, strings.HasPrefix(v.expand("${topic_two}"), "test-acc-topic-two-"))
	assert.Equal(t, "${count.index} ${unknown}", v.expand("${count.index} ${unknown}"))
	assert.Equal(t, "${project}/${service}/${topic}", v.unexpand("p1/p1-kafka/"+topic))

	v = newVars("", map[string]string{"a": "prod", "b": "a"})
	assert.Equal(t, "${a} ${b}", v.unexpand("prod a"), "doesn't replace inside a placeholder it wrote")
}

func TestErrorPattern(t *testing.T) {
	re := errorPattern([]string{"error: topic conflict, already exists:", `error: "t"`})
	assert.True(t, re.MatchString("Error: topic conflict,\n│ already exists: \"t\""))
	assert.False(t, re.MatchString("topic conflict"))

	re = errorPattern([]string{"error: schema validation error: avro: unknown type: enum"})
	assert.True(t, re.MatchString("schema validation error: avro: unknown type: enum"), "keeps an error: inside the message")
}

func TestPrinterMask(t *testing.T) {
	p := &printer{vars: newVars("", nil), mask: []string{"group_id", "aiven_x.id"}, volatile: []string{"update_time"}}
	got := p.write(call{method: "POST", path: "/x", body: []byte(`{"n":9223372036854775807,"group_id":"x","l":[{"group_id":"y"}]}`)})
	want := `api: POST /x {"group_id":"<masked-1>","l":[{"group_id":"<masked-2>"}],"n":9223372036854775807}`
	assert.Equal(t, []string{want}, got, "an int64 keeps its digits")

	attrs := map[string]string{"id": "p/s/x", "group_id": "x", "tag.#": "1", "tag.0.key": "k", "empty": "", "update_time": "t"}
	wantLines := []string{`  group_id = <masked-1>`, `  id = "p/s/<masked-1>"`, `  tag.0.key = "k"`, `  update_time = <set>`}
	assert.Equal(t, wantLines, valueLines(p.values("aiven_y", attrs)), "a composite value masks its masked part")
	assert.Equal(t, `  id = <masked-3>`, valueLines(p.values("aiven_x", attrs))[1], "a masked composite value gets its own label")

	assert.Equal(t, `"p/s/<masked-1>"`, p.value("aiven_y", "vpc_id", `"p/s/x"`), "a plan value masks its masked part")
	assert.Equal(
		t,
		[]string{`  note = "RUNNING"`, `  update_time = <set>`},
		valueLines(p.values("aiven_y", map[string]string{"update_time": "RUNNING", "note": "RUNNING"})),
		"other values keep a volatile value",
	)
	assert.Equal(t, []string{"api: DELETE /v1/p/s/<masked-1>"}, p.api([]call{{method: "DELETE", path: "/v1/p/s/x"}}, false))
	imported := p.imported([]*terraform.InstanceState{{
		ID:        "p/s/x",
		Ephemeral: terraform.EphemeralState{Type: "aiven_y"},
	}})
	assert.Equal(t, []string{"import: aiven_y p/s/<masked-1>"}, imported)
}

func TestPrinterText(t *testing.T) {
	p := &printer{vars: newVars("", nil)}
	assert.Equal(t, []string{
		"  name = \"n\"",
		"  schema =",
		"      {",
		"",
		"        \"type\": \"int\"",
		"      }",
	}, valueLines(p.values("aiven_x", map[string]string{"name": "n", "schema": "{\n\n  \"type\": \"int\"\n}\n"})))

	plan := &tfjson.Plan{ResourceChanges: []*tfjson.ResourceChange{{
		Address: "aiven_x.x",
		Type:    "aiven_x",
		Change: &tfjson.Change{
			Actions: tfjson.Actions{tfjson.ActionUpdate},
			Before:  map[string]any{"schema": "{\n  \"type\": \"int\"\n}"},
			After:   map[string]any{"schema": "{\n  \"type\": \"string\"\n}"},
		},
	}}}
	assert.Equal(t, []string{
		"plan: ~ update aiven_x.x",
		"  schema:",
		"      {",
		"-       \"type\": \"int\"",
		"+       \"type\": \"string\"",
		"      }",
	}, p.plan(plan, false))

	got := p.write(call{method: "POST", path: "/s", body: []byte(`{"schema":"{\n}","schemaType":"AVRO"}`)})
	assert.Equal(t, []string{`api: POST /s {"schemaType":"AVRO"}`, "  schema:", "      {", "      }"}, got)
	assert.Equal(
		t,
		[]string{`api: POST /s "a=1\nb=2"`},
		p.write(call{method: "POST", path: "/s", body: []byte("a=1\nb=2")}),
		"a body that isn't JSON prints quoted, on one line",
	)
}

func TestPrinterWriteWidth(t *testing.T) {
	name := strings.Repeat("n", 80)
	body := []byte(`{"tags":[{"key":"k"}],"topic_name":"` + name + `"}`)
	p := &printer{vars: newVars("", nil)}
	assert.Equal(t, []string{
		"api: POST /topic",
		"  {",
		`    "tags": [`,
		"      {",
		`        "key": "k"`,
		"      }",
		"    ],",
		`    "topic_name": "` + name + `"`,
		"  }",
	}, p.write(call{method: "POST", path: "/topic", body: body}), "a body wider than inlineWidth indents")

	p = &printer{vars: newVars("", map[string]string{"topic": name})}
	assert.Equal(
		t,
		[]string{`api: POST /topic {"tags":[{"key":"k"}],"topic_name":"` + name + `"}`},
		p.write(call{method: "POST", path: "/topic", body: body}),
		"the width counts the placeholders, not their values",
	)
}

func TestPrinterSecrets(t *testing.T) {
	p := new(printer)
	p.collectSecrets(
		map[string]any{"name": "n", "password": "hunter2", "users": []any{map[string]any{"token": "t0ken"}}, "certs": []any{"c1"}},
		map[string]any{"password": true, "users": []any{map[string]any{"token": true}}, "certs": true},
	)
	assert.ElementsMatch(t, []string{"hunter2", "t0ken", "c1"}, p.secrets)
	assert.Equal(t, `  password = "<sensitive>", name = "n"`, p.redact(`  password = "hunter2", name = "n"`))
	p.addSecret("3")
	p.addSecret("true")
	assert.Equal(t, `partitions = "3", flag = "true"`, p.redact(`partitions = "3", flag = "true"`), "numbers and booleans stay")
	r := &reporter{path: "script.md", redact: p.redact}
	assert.Equal(t, "script.md: rejected <sensitive>", r.report("rejected t0ken"))
}

func TestPrinterMaskEmpty(t *testing.T) {
	p := &printer{vars: newVars("", nil), mask: []string{"group_id"}}
	assert.Equal(t, "<masked-1>", p.label("", "group_id", ""))
	assert.Equal(t, "/v1/x", p.scrub("/v1/x"), "an empty value masks nothing inside others")
}

func TestSchemaSecrets(t *testing.T) {
	str := tftypes.String
	schema := &tfprotov6.GetProviderSchemaResponse{
		ResourceSchemas: map[string]*tfprotov6.Schema{"aiven_x": {Block: &tfprotov6.SchemaBlock{
			Attributes: []*tfprotov6.SchemaAttribute{
				{Name: "name", Type: str},
				{Name: "password", Type: str, Sensitive: true},
				{Name: "token_wo", Type: str, WriteOnly: true},
				{Name: "auth", NestedType: &tfprotov6.SchemaObject{Attributes: []*tfprotov6.SchemaAttribute{
					{Name: "key", Type: str, Sensitive: true},
				}}},
			},
			BlockTypes: []*tfprotov6.SchemaNestedBlock{{TypeName: "config", Block: &tfprotov6.SchemaBlock{
				Attributes: []*tfprotov6.SchemaAttribute{{Name: "cert", Type: str, Sensitive: true}},
			}}},
		}}},
	}
	paths, fields := schemaSecrets(schema)
	assert.ElementsMatch(t, []string{"password", "token_wo", "auth.key", "config.cert"}, paths["aiven_x"])
	assert.Equal(t, []string{"token"}, fields)

	p := &printer{vars: newVars("", nil), secretPaths: paths, secretFields: fields}
	assert.True(t, p.secret("aiven_x", "config.0.cert"))
	assert.True(t, p.secret("aiven_x", "config[0].cert"))
	assert.False(t, p.secret("aiven_x", "config.0.name"))
	assert.False(t, p.secret("aiven_y", "password"))

	secret := "a \"quoted\"\nmulti-line secret"
	assert.Equal(
		t,
		[]string{"import: aiven_x x", `  name = "n"`, "  password = <sensitive>"},
		p.imported([]*terraform.InstanceState{{
			ID:         "x",
			Ephemeral:  terraform.EphemeralState{Type: "aiven_x"},
			Attributes: map[string]string{"name": "n", "password": secret},
		}}),
	)
	got := p.write(call{method: "POST", path: "/x", body: []byte(`{"key":"k","token":"t0ken","note":"has a \"quoted\"\nmulti-line secret"}`)})
	assert.Equal(t, []string{`api: POST /x {"key":"k","note":"has <sensitive>","token":"<sensitive>"}`}, got)

	plan := &tfjson.Plan{ResourceChanges: []*tfjson.ResourceChange{{
		Address: "aiven_x.x",
		Type:    "aiven_x",
		Change: &tfjson.Change{
			Actions: tfjson.Actions{tfjson.ActionUpdate},
			Before:  map[string]any{"password": "old"},
			After:   map[string]any{"password": "new"},
		},
	}}}
	assert.Equal(t, []string{"plan: ~ update aiven_x.x", "  password: <sensitive> -> <sensitive>"}, p.plan(plan, false))
	assert.Contains(t, p.secrets, "new")
}

func TestPrinterPlanFinalNewline(t *testing.T) {
	p := &printer{vars: newVars("", nil)}
	plan := &tfjson.Plan{ResourceChanges: []*tfjson.ResourceChange{{
		Address: "aiven_x.x",
		Type:    "aiven_x",
		Change: &tfjson.Change{
			Actions: tfjson.Actions{tfjson.ActionUpdate},
			Before:  map[string]any{"schema": "a\nb"},
			After:   map[string]any{"schema": "a\nb\n"},
		},
	}}}
	want := []string{"plan: ~ update aiven_x.x", "  schema:", "      a", "      b", "    (the final newline changes)"}
	assert.Equal(t, want, p.plan(plan, false))
}

func TestPrinterPlanMarks(t *testing.T) {
	p := &printer{vars: newVars("", nil)}
	plan := &tfjson.Plan{ResourceChanges: []*tfjson.ResourceChange{{
		Address: "aiven_x.x",
		Type:    "aiven_x",
		Change: &tfjson.Change{
			Actions:         tfjson.Actions{tfjson.ActionUpdate},
			Before:          map[string]any{"config": []any{map[string]any{"name": "a"}}, "port": 1.0},
			After:           map[string]any{"port": 2.0},
			AfterUnknown:    map[string]any{"config": true},
			AfterSensitive:  map[string]any{"port": true},
			BeforeSensitive: false,
		},
	}}}
	assert.Equal(
		t,
		[]string{
			"plan: ~ update aiven_x.x",
			`  config[0].name: "a" -> (known after apply)`,
			"  port: <sensitive> -> <sensitive>",
		},
		p.plan(plan, false),
	)
}

func TestPrinterAPIMasksInOrder(t *testing.T) {
	calls := []call{
		{method: "POST", path: "/x", body: []byte(`{"group_id":"g1","name":"b"}`)},
		{method: "POST", path: "/x", body: []byte(`{"group_id":"g2","name":"a"}`)},
	}
	p := &printer{vars: newVars("", nil), mask: []string{"group_id"}}
	want := []string{
		`api: POST /x {"group_id":"<masked-1>","name":"a"}`,
		`api: POST /x {"group_id":"<masked-2>","name":"b"}`,
	}
	assert.Equal(t, want, p.api(calls, false))
	p = &printer{vars: newVars("", nil), mask: []string{"group_id"}}
	assert.Equal(t, want, p.api([]call{calls[1], calls[0]}, false), "the transport order doesn't matter")

	learned := func() *printer {
		p := &printer{vars: newVars("", nil), mask: []string{"group_id"}}
		p.label("", "group_id", "g2")
		p.label("", "group_id", "g1")
		return p
	}
	same := []call{
		{method: "DELETE", path: "/x", body: []byte(`{"group_id":"g1"}`)},
		{method: "DELETE", path: "/x", body: []byte(`{"group_id":"g2"}`)},
	}
	want = []string{`api: DELETE /x {"group_id":"<masked-1>"}`, `api: DELETE /x {"group_id":"<masked-2>"}`}
	assert.Equal(t, want, learned().api(same, false))
	assert.Equal(t, want, learned().api([]call{same[1], same[0]}, false), "the labels from an earlier step sort the writes")
}

func TestPrinterScrubOnePass(t *testing.T) {
	p := &printer{vars: newVars("", nil), mask: []string{"id"}}
	p.label("", "id", "abcdefgh")
	p.label("", "id", "1")
	assert.Equal(t, "<masked-1>/<masked-2>", p.scrub("abcdefgh/1"), "a short value doesn't match inside a label")
	p.addSecret("hunter2")
	p.addSecret("sens")
	assert.Equal(t, "<sensitive> <sensitive>", p.redact("hunter2 sens"))
}

func TestPrinterHide(t *testing.T) {
	p := &printer{vars: newVars("", nil), hide: []string{"aiven_kafka"}}
	state := &terraform.State{Modules: []*terraform.ModuleState{{
		Path: []string{"root"},
		Resources: map[string]*terraform.ResourceState{
			"aiven_kafka.k": {Type: "aiven_kafka", Primary: &terraform.InstanceState{Attributes: map[string]string{"service_password": "secret"}}},
			"aiven_x.x":     {Type: "aiven_x", Primary: &terraform.InstanceState{Attributes: map[string]string{"name": "x"}}},
		},
	}}}
	assert.Equal(t, []string{"state: aiven_kafka.k", "state: aiven_x.x", `  name = "x"`}, p.state(state, false, false))
}

func TestPrinterStateDiff(t *testing.T) {
	p := &printer{vars: newVars("", nil), mask: []string{"aiven_x.id"}}
	state := func(resources map[string]map[string]string) *terraform.State {
		rs := make(map[string]*terraform.ResourceState, len(resources))
		for addr, attrs := range resources {
			rs[addr] = &terraform.ResourceState{
				Type:    strings.Split(addr, ".")[0],
				Primary: &terraform.InstanceState{Attributes: attrs},
			}
		}
		return &terraform.State{Modules: []*terraform.ModuleState{{Path: []string{"root"}, Resources: rs}}}
	}
	first := state(map[string]map[string]string{
		"aiven_x.a": {"id": "id-1", "name": "a", "schema": "{\n  \"a\": 1\n}", "gone": "x", "tags.%": "0"},
		"aiven_x.b": {"id": "id-2", "name": "b"},
	})
	assert.Equal(t, []string{
		"state: aiven_x.a",
		`  gone = "x"`,
		"  id = <masked-1>",
		`  name = "a"`,
		"  schema =",
		"      {",
		`        "a": 1`,
		"      }",
		"state: aiven_x.b",
		"  id = <masked-2>",
		`  name = "b"`,
	}, p.state(first, false, false), "the first state prints in full")

	second := state(map[string]map[string]string{
		"aiven_x.a": {"id": "id-3", "name": "a", "schema": "{\n  \"a\": 2\n}", "new": "y"},
		"aiven_x.c": {"id": "id-4", "name": "c"},
	})
	assert.Equal(t, []string{
		"state: aiven_x.a",
		`- gone = "x"`,
		"- id = <masked-1>",
		"+ id = <masked-3>",
		`+ new = "y"`,
		"  schema =",
		"      {",
		`-       "a": 1`,
		`+       "a": 2`,
		"      }",
		"state: - aiven_x.b",
		"state: aiven_x.c",
		"  id = <masked-4>",
		`  name = "c"`,
	}, p.state(second, false, false))
	assert.Empty(t, p.state(second, false, false), "an unchanged state prints nothing")
	assert.Len(t, p.state(second, false, true), 11, "-state=full prints it all")

	assert.Equal(t, []string{"state: 2 resources"}, p.state(second, true, false))
	assert.Len(t, p.state(second, false, false), 11, "a summary prints no values, so the next state prints in full")
}

func TestPrinterStateLabelsFirst(t *testing.T) {
	p := &printer{vars: newVars("", nil), mask: []string{"aiven_z.id"}}
	state := &terraform.State{Modules: []*terraform.ModuleState{{
		Path: []string{"root"},
		Resources: map[string]*terraform.ResourceState{
			"aiven_a.a": {Type: "aiven_a", Primary: &terraform.InstanceState{Attributes: map[string]string{"ref": "p/42"}}},
			"aiven_z.z": {Type: "aiven_z", Primary: &terraform.InstanceState{Attributes: map[string]string{"id": "42"}}},
		},
	}}}
	want := []string{"state: aiven_a.a", `  ref = "p/<masked-1>"`, "state: aiven_z.z", "  id = <masked-1>"}
	assert.Equal(t, want, p.state(state, false, false))
}

func TestPrinterPlanReadAndOutputs(t *testing.T) {
	p := &printer{vars: newVars("", nil)}
	plan := &tfjson.Plan{
		ResourceChanges: []*tfjson.ResourceChange{{
			Address: "data.aiven_x.x",
			Type:    "aiven_x",
			Change:  &tfjson.Change{Actions: tfjson.Actions{tfjson.ActionRead}},
		}},
		OutputChanges: map[string]*tfjson.Change{
			"b": {Actions: tfjson.Actions{tfjson.ActionCreate}},
			"a": {Actions: tfjson.Actions{tfjson.ActionNoop}},
		},
	}
	assert.Equal(t, []string{"plan: <= read data.aiven_x.x", "plan: ~ output b"}, p.plan(plan, false))
	assert.Equal(t, []string{"plan: 1 to read, 1 to output"}, p.plan(plan, true))
}

func TestTextLinesCR(t *testing.T) {
	assert.Equal(t, []string{`a\r`, "b"}, textLines("a\r\nb\n"))
}

// applyServer is a provider whose ApplyResourceChange runs apply.
type applyServer struct {
	tfprotov6.ProviderServer
	apply func(ctx context.Context) error
}

func (s applyServer) ApplyResourceChange(
	ctx context.Context,
	_ *tfprotov6.ApplyResourceChangeRequest,
) (*tfprotov6.ApplyResourceChangeResponse, error) {
	return &tfprotov6.ApplyResourceChangeResponse{}, s.apply(ctx)
}

func TestRecorder(t *testing.T) {
	statuses := []int{http.StatusServiceUnavailable, http.StatusCreated}
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		assert.JSONEq(t, `{"topic_name":"t"}`, string(b), "a retry sends the body again")
		n := int(requests.Add(1))
		if n > len(statuses) {
			t.Errorf("an extra request %d", n)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(statuses[n-1])
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	rec := new(recorder)
	client, err := avngen.NewClient(
		avngen.TokenOpt("t"),
		avngen.HostOpt(srv.URL),
		avngen.TransportOpt(rec.wrap),
		avngen.RetryWaitMinOpt(0),
		avngen.RetryWaitMaxOpt(0),
		avngen.DebugOpt(false),
	)
	require.NoError(t, err)
	provider := numbered{rec: rec, ProviderServer: applyServer{apply: func(ctx context.Context) error {
		return client.ServiceKafkaTopicCreate(ctx, "p", "s", &kafkatopic.ServiceKafkaTopicCreateIn{TopicName: "t"})
	}}}
	_, err = provider.ApplyResourceChange(context.Background(), &tfprotov6.ApplyResourceChangeRequest{})
	require.NoError(t, err)
	assert.Equal(t, int32(len(statuses)), requests.Load(), "the client retried the 503")

	calls := rec.take()
	require.Len(t, calls, 1)
	assert.Equal(t, int64(1), calls[0].change, "the write carries its resource operation's number")
	p := &printer{vars: newVars("", nil)}
	assert.Equal(t, []string{`api: ServiceKafkaTopicCreate POST /v1/project/p/service/s/topic {"topic_name":"t"}`}, p.api(calls, false))
	assert.Empty(t, rec.take())
}

func TestRecorderQuery(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	rec := new(recorder)
	client, err := avngen.NewClient(
		avngen.TokenOpt("t"),
		avngen.HostOpt(srv.URL),
		avngen.TransportOpt(rec.wrap),
		avngen.DebugOpt(false),
	)
	require.NoError(t, err)
	err = client.ServiceSchemaRegistrySubjectDelete(
		context.Background(),
		"p",
		"s",
		"x",
		kafkaschemaregistry.ServiceSchemaRegistrySubjectDeletePermanent(true),
	)
	require.NoError(t, err)

	p := &printer{vars: newVars("", nil)}
	want := "api: ServiceSchemaRegistrySubjectDelete DELETE /v1/project/p/service/s/kafka/schema/subjects/x?permanent=true"
	assert.Equal(t, []string{want}, p.api(rec.take(), false))
}

func TestPrinterAPIGroupsChanges(t *testing.T) {
	create := func(name string, change int64) call {
		return call{operation: "ServiceCreate", method: "POST", path: "/s", body: []byte(`{"service_name":"` + name + `"}`), change: change}
	}
	tags := func(name string, change int64) call {
		return call{operation: "ProjectServiceTagsReplace", method: "PUT", path: "/s/" + name + "/tags", change: change}
	}
	want := []string{
		`api: ServiceCreate POST /s {"service_name":"a"}`,
		"api: ProjectServiceTagsReplace PUT /s/a/tags",
		`api: ServiceCreate POST /s {"service_name":"b"}`,
		"api: ProjectServiceTagsReplace PUT /s/b/tags",
	}
	p := &printer{vars: newVars("", nil)}
	assert.Equal(t, want, p.api([]call{create("b", 1), create("a", 2), tags("a", 2), tags("b", 1)}, false))
	assert.Equal(
		t,
		want,
		p.api([]call{create("a", 4), create("b", 3), tags("b", 3), tags("a", 4)}, false),
		"an operation's writes keep their order, the operations are sorted",
	)
}

func TestPrinterAPISortsByPlaceholder(t *testing.T) {
	p := &printer{vars: newVars("", map[string]string{"foo": "acc-foo-a", "foo_strings": "acc-foo-strings-b"})}
	got := p.api([]call{{method: "DELETE", path: "/acc-foo-strings-b"}, {method: "DELETE", path: "/acc-foo-a"}}, false)
	assert.Equal(t, []string{"api: DELETE /acc-foo-strings-b", "api: DELETE /acc-foo-a"}, got)
}

func TestReporterLocate(t *testing.T) {
	apply := &step{Step: format.Step{Line: 4, Number: 1, Title: "Create", Output: []string{"error: topic conflict"}}}
	destroy := &step{Step: format.Step{Line: 9, Number: 2, Title: "Destroy"}}
	r := &reporter{path: "testdata/basic.md", steps: []*step{apply, destroy}, destroy: destroy}
	locate := func(msg string) string {
		_, located := r.locate(msg)
		return located
	}

	box := "Error: summary\n╷\n│ Error: topic conflict\n│ \n│   with aiven_kafka_topic.foo,\n╵"
	assert.Equal(
		t,
		"testdata/basic.md:4: step 1 \"Create\": Error: summary\nError: topic conflict\n\n  with aiven_kafka_topic.foo,",
		locate("Step 1/2 error: "+box),
	)
	assert.Equal(
		t,
		"testdata/basic.md:4: step 1 \"Create\": expected an error with pattern, no match on: x\nwant:\nerror: topic conflict",
		locate("Step 1/2, expected an error with pattern, no match on: x"),
	)
	assert.Equal(t, "testdata/basic.md:9: step 2 \"Destroy\": Error running post-test destroy", locate("Error running post-test destroy"))
	assert.Equal(t, "testdata/basic.md:9: step 2 \"Destroy\": TestStep 7/2 error: x", locate("TestStep 7/2 error: x"), "an unknown step")

	r.destroy = nil
	assert.Equal(t, "testdata/basic.md: TestCase error running init: x", locate("TestCase error running init: x"))
}

func TestDiff(t *testing.T) {
	assert.Equal(
		t,
		[]string{" plan: ~ update aiven_x.x", "-  name: a -> b", "+  name: a -> c", " state: aiven_x.x", "+  id = \"x\""},
		diff(
			[]string{"plan: ~ update aiven_x.x", "  name: a -> b", "state: aiven_x.x"},
			[]string{"plan: ~ update aiven_x.x", "  name: a -> c", "state: aiven_x.x", `  id = "x"`},
		),
	)
	assert.Equal(t, []string{"+a"}, diff(nil, []string{"a"}))
	assert.Equal(t, []string{"-a = <set>", `+a = "1"`}, diff([]string{"a = <set>"}, []string{`a = "1"`}), "diff is exact")
}

func TestKeepSet(t *testing.T) {
	want := []string{"state: aiven_x.x", "  dow = <set>", `  uri = "<set>:443"`, `  name = "a"`, "  time = <set>"}
	got := []string{"state: aiven_x.x", `  dow = "monday"`, `  new = "x"`, `  uri = "h.io:443"`, `  name = "b"`, "  time = "}
	assert.Equal(
		t,
		[]string{"state: aiven_x.x", "  dow = <set>", `  new = "x"`, `  uri = "<set>:443"`, `  name = "b"`, "  time = "},
		keepSet(want, got),
		"keeps the matched <set> lines and the got lines, but <set> doesn't match no text",
	)
	assert.Equal(t, []string{`  dow = "monday"`}, keepSet([]string{"  time = <set>"}, []string{`  dow = "monday"`}))
}

func TestOutputDiff(t *testing.T) {
	lines, err := read("testdata/syntax.md")
	require.NoError(t, err)
	_, steps, err := parse(lines)
	require.NoError(t, err)

	create := steps[0]
	line, text := outputDiff("testdata/syntax.md", create, append([]string{"plan: <= read data.aiven_x.x"}, create.Output...))
	assert.Equal(t, create.Output[0], lines[line-1], "points at the output's first line")
	assert.Equal(t, fmt.Sprintf("\n  @@ testdata/syntax.md:%d @@\n+ plan: <= read data.aiven_x.x\n  plan: + create aiven_x.x", line), text)

	spaced := slices.Clone(create.Output)
	spaced[0] += " "
	_, text = outputDiff("testdata/syntax.md", create, spaced)
	assert.Contains(t, text, "\n+ "+spaced[0], "keeps a trailing space")

	destroy := steps[len(steps)-1]
	line, text = outputDiff("testdata/syntax.md", destroy, []string{"api: Delete /v1/x"})
	assert.Equal(t, "```", lines[line-1], "without an output, points at the step's last line")
	assert.Contains(t, text, "\n+ api: Delete /v1/x")
}

func TestHunks(t *testing.T) {
	a := []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12"}
	b := slices.Clone(a)
	b[1] = "two"
	b[10] = "eleven"
	got := hunks(a, b, 2)
	require.Len(t, got, 2, "changes farther apart than twice the context")
	assert.Equal(t, hunk{old: 1, new: 1, oldLen: 4, newLen: 4, lines: []string{" 1", "-2", "+two", " 3", " 4"}}, got[0])
	assert.Equal(t, 9, got[1].old)
	assert.Len(t, hunks(a, b, 4), 1, "changes up to twice the context apart")
	assert.Empty(t, hunks(a, a, 2))

	assert.Equal(t, []string{
		"--- a/x.md", "+++ b/x.md",
		"@@ -0,0 +1,1 @@", "+new",
	}, patchLines("x.md", nil, []string{"new"}), "an empty side starts at the line before it")
}
