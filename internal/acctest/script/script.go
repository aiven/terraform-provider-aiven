// Package script runs Terraform acceptance tests against the live API (Run) or an
// in-memory API (RunUnit). A testdata/*.md script has a title, prose, the contents,
// then a "## N. Title" section per step with the command and its expected output.
//
//	## 1. Create a topic
//
//	Prose about the step.
//
//	```console
//	$ terraform apply
//	```
//
//	```hcl
//	resource "aiven_kafka_topic" "orders" { ... }
//	```
//
//	```diff output
//	plan: + create aiven_kafka_topic.orders
//	api: ServiceKafkaTopicCreate POST /v1/project/${project}/service/${service}/topic {"partitions":3,"topic_name":"${orders}"}
//	state: aiven_kafka_topic.orders
//	  partitions = "3"
//	```
//
// A step has a console block with one "$ " command, then optionally an hcl or a diff block
// with its config, then a "diff output" block with its output: highlighted as a diff, as the
// changes print as "-" and "+" lines. An API write's JSON body prints on its line, or if it's
// longer than 100 characters, in a collapsed json block after the output, and the write ends
// with "{…}". Prose goes before the command. The commands:
//
//   - "terraform apply" applies the config, then prints the plan, the API writes and the
//     state. Every apply must end with an empty plan. Without a config, it applies the last
//     config again. The first apply prints the whole state, the next ones print what changed
//     since the last apply that succeeded: a new resource in full, a removed one as
//     "state: - ADDRESS", a changed one with its changed values as a diff, e.g.
//     `- partitions = "3"` and `+ partitions = "5"`.
//   - A diff block takes the last config that applied, or before any apply the last config,
//     and changes it: the whole config, each line marked " ", "-" or "+" as in a diff.
//   - "terraform plan" plans without applying and prints the plan. It expects changes,
//     unless its output is "plan: no changes".
//   - "terraform import ADDRESS [ID]" imports a resource and prints its imported state.
//     Without an ID, it imports the ID in the state, e.g. one the API assigned.
//   - "api METHOD PATH [BODY]" calls the API behind Terraform's back before the next step,
//     e.g. "api DELETE ..." to test that a missing resource is recreated. It waits until the
//     change shows: a deleted path answers 404, another path's GET has the body's strings.
//   - "terraform destroy" ends a script that applies, and prints the API writes.
//
// "-provider=VERSION" runs an apply or a plan with a released provider, e.g. to test state
// compatibility. "-summary" prints counts instead of lines, e.g. for a config with count; the
// next apply prints the whole state. "-state=full" prints an apply's whole state.
// "-expect-changes" lets the plan after an apply have changes, e.g. when the apply makes a
// resource unreadable. "NAME=VALUE terraform ..." sets an environment variable for the step,
// e.g. one the provider reads, with the placeholders in VALUE replaced; it's unset in the other
// steps.
//
// "${name}" is a placeholder: the Go test sets some, e.g. "${project}", and any other gets a
// random name. The output prints the placeholders back. "<set>" in an output line matches any
// non-empty text, e.g. a value the API picks, `maintenance_window_dow = <set>`, and
// SCRIPT_UPDATE=1 keeps it.
//
// SCRIPT_UPDATE=1 rewrites the outputs, the step numbers and the contents, a list of links to
// the steps, so a draft needs only the headings, commands and configs. The "error:" lines are
// written by hand and matched as a substring, as Terraform's errors can't be captured. They
// must match the error's own text, not the config Terraform prints with it.
//
// A multi-line string, e.g. a schema, prints as an indented block under its name, and in a
// plan as a line diff, with "-" and "+" for the changed lines. In an API write, it moves out
// of the JSON body to a block under the write.
//
// A failure names the step, e.g. `testdata/lifecycle.md:30: step 2 "Increase partitions": ...`,
// and a differing output prints its changed lines under their line in the script. The test
// then prints the patch that SCRIPT_UPDATE=1 would apply. In GitHub Actions, failures are
// also annotations at the script's line, and the patch is folded.
//
// # Design decisions
//
//   - The script records only writes. Reads vary between runs with polling, caching and
//     Terraform's refreshes. RunUnit can also trace all requests in SCRIPT_TRACE_DIR.
//   - Run records the current provider's Plugin Framework writes. RunUnit records all writes
//     through its local transport, including SDKv2. Released providers use their own clients.
//   - A resource's writes print in the order it made them, and the resources' are sorted, as
//     Terraform runs them in parallel. Retried attempts and failed writes aren't printed.
//   - A value that changes between runs prints as a stand-in: a name as its placeholder, a
//     masked ID as "<masked-N>", numbered by first appearance, and a volatile value as "<set>".
//   - A package's live scripts share one client and run one after another in one process.
//     The provider keeps the first client in singletons, e.g. the topic repository.
package script

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"

	avngen "github.com/aiven/go-client-codegen"
	tfjson "github.com/hashicorp/terraform-json"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
	"github.com/stretchr/testify/require"

	acc "github.com/aiven/terraform-provider-aiven/internal/acctest"
	"github.com/aiven/terraform-provider-aiven/internal/acctest/script/format"
	"github.com/aiven/terraform-provider-aiven/internal/common"
	"github.com/aiven/terraform-provider-aiven/internal/plugin"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
	"github.com/aiven/terraform-provider-aiven/internal/server"
)

// Options configure a run.
type Options struct {
	// TerraformVersionChecks run before the first step, e.g. for scripts using terraform_data.
	TerraformVersionChecks []tfversion.TerraformVersionCheck

	// Vars are the values of the "${name}" placeholders. Any other placeholder gets a random
	// name, e.g. "${topic}" gives "test-acc-topic-<random>".
	Vars map[string]string

	// Mask lists the attributes and request fields whose values print as "<masked-N>", e.g.
	// server-assigned IDs. Equal values get the same N, and they're masked inside other values
	// too, e.g. "${project}/${service}/<masked-1>". Sensitive and write-only values always
	// print as "<sensitive>".
	Mask []string

	// Volatile lists the attributes whose values change outside Terraform, e.g. a service's
	// state after an update that doesn't wait. They print as "<set>", like "create_time".
	Volatile []string

	// Hide lists the resource types whose values don't print, only their addresses, e.g. a
	// service, whose many computed values would bury the script.
	Hide []string

	// CheckDestroy checks that the API removed the resources of the state before the destroy,
	// e.g. by polling, for a delete that doesn't wait.
	CheckDestroy func(*terraform.State) error
}

// UnitOptions configures a script with a local provider and API.
type UnitOptions struct {
	Options
	// ProviderFactories connects the provider to the local transport, below HTTP retries.
	ProviderFactories func(*testing.T, http.RoundTripper) map[string]func() (tfprotov6.ProviderServer, error)
	// API handles requests in memory. Use NoAPICalls(t) when the script expects no requests.
	API http.Handler
}

// volatile are the attributes that change on every run. They print as "<set>".
var volatile = []string{"create_time", "update_time", "terraform_data.id"}

// The provider keeps the first client in singletons, e.g. the topic repository, so the
// scripts share one client and recorder. They don't run in parallel.
var (
	rec       = new(recorder)
	newClient = sync.OnceValues(func() (avngen.Client, error) {
		return common.NewAivenGenClient(
			common.BuildVersionOpt("acc-tests"),
			common.GenOpts(avngen.TransportOpt(rec.wrap)),
		)
	})
)

// RunDir runs each *.md script in dir as a subtest.
func RunDir(t *testing.T, dir string, opts Options) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.md"))
	require.NoError(t, err)
	require.NotEmpty(t, paths, "no scripts in %s", dir)
	for _, path := range paths {
		t.Run(strings.TrimSuffix(filepath.Base(path), ".md"), func(t *testing.T) {
			Run(t, path, opts)
		})
	}
}

// Run runs a script file against the real API.
func Run(t *testing.T, path string, opts Options) {
	acc.SkipIfNotAcc(t)
	// A skip would pass the CI run that lost its secrets.
	for _, v := range []string{"AIVEN_TOKEN", "AIVEN_PROJECT_NAME"} {
		if os.Getenv(v) == "" {
			t.Fatalf("%s is set, but %s isn't", resource.EnvTfAcc, v)
		}
	}

	client, err := newClient()
	require.NoError(t, err)
	rec.take()
	provider := func() (tfprotov6.ProviderServer, error) {
		return server.NewMuxServerWith(
			context.Background(),
			"test",
			&plugin.AivenProvider{GenClient: client, Client: acc.GetTestAivenClient()},
		)
	}
	run(t, path, opts, rec, map[string]func() (tfprotov6.ProviderServer, error){"aiven": provider}, nil)
}

// RunUnit runs Terraform without TF_ACC, credentials or a listening HTTP server.
// The provider's client still encodes requests, retries and decodes responses.
func RunUnit(t *testing.T, path string, opts UnitOptions) {
	t.Helper()
	require.NotNil(t, opts.API, "RunUnit requires an API handler. Use script.NoAPICalls(t) if no requests are expected.")
	require.NotNil(t, opts.ProviderFactories)

	localRecorder := new(recorder)
	transport := &localTransport{t: t, handler: opts.API}
	if dir := os.Getenv("SCRIPT_TRACE_DIR"); dir != "" && os.Getenv("SCRIPT_UPDATE") != "1" {
		out := tracePath(dir, path)
		require.NotEmpty(t, out, "SCRIPT_TRACE_DIR requires a script inside the Go module, got %q", path)
		t.Cleanup(func() {
			if !t.Failed() && !t.Skipped() {
				transport.writeTrace(out)
			}
		})
	}
	factories := opts.ProviderFactories(t, localRecorder.wrap(transport))
	require.NotNil(t, factories["aiven"])
	run(t, path, opts.Options, localRecorder, factories, transport)
}

// FrameworkFactories runs the Plugin Framework provider with its generated client.
func FrameworkFactories(t *testing.T, transport http.RoundTripper) map[string]func() (tfprotov6.ProviderServer, error) {
	t.Helper()
	client, err := avngen.NewClient(
		avngen.HostOpt("https://aiven.invalid"),
		avngen.TokenOpt("local-test"),
		avngen.DebugOpt(false),
		avngen.RetryWaitMinOpt(0),
		avngen.RetryWaitMaxOpt(0),
		avngen.TransportOpt(func(http.RoundTripper) http.RoundTripper { return transport }),
	)
	require.NoError(t, err)
	// Share a private cache across the steps of this script only.
	p := &plugin.AivenProvider{GenClient: client, Hub: protocore.New(client, nil)}
	return map[string]func() (tfprotov6.ProviderServer, error){
		"aiven": providerserver.NewProtocol6WithError(p),
	}
}

// TODO: Let Run and RunUnit choose the Terraform runner and step checks explicitly.
// Currently, run infers the execution mode from the transport used for step tracing.
func run(
	t *testing.T, path string, opts Options, rec *recorder,
	factories map[string]func() (tfprotov6.ProviderServer, error), transport *localTransport,
) {
	t.Helper()
	lines, err := read(path)
	require.NoError(t, err)
	preamble, steps, err := parse(lines)
	if err != nil {
		t.Fatalf("%s:%v", path, err)
	}
	if transport != nil {
		require.NoError(t, checkUnitSteps(steps))
	}
	update := os.Getenv("SCRIPT_UPDATE") == "1"
	if !update {
		if err := checkLayout(lines, preamble, steps); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}
	r := &reporter{T: t, path: path, annotate: os.Getenv("GITHUB_ACTIONS") == "true"}

	p := &printer{
		vars:     newVars(strings.Join(lines, "\n"), opts.Vars),
		mask:     opts.Mask,
		volatile: slices.Concat(volatile, opts.Volatile),
		hide:     opts.Hide,
	}
	provider := factories["aiven"]
	factories = maps.Clone(factories)
	factories["aiven"] = func() (tfprotov6.ProviderServer, error) {
		srv, err := provider()
		return numbered{ProviderServer: srv, rec: rec}, err
	}
	srv, err := factories["aiven"]()
	require.NoError(t, err)
	schema, err := srv.GetProviderSchema(t.Context(), &tfprotov6.GetProviderSchemaRequest{})
	require.NoError(t, err)
	p.secretPaths, p.secretFields = schemaSecrets(schema)

	// The variables the steps set, which t.Setenv restores after the run.
	var env []string
	for _, s := range steps {
		for _, e := range s.Env {
			name, _, _ := strings.Cut(e, "=")
			if !slices.Contains(env, name) {
				env = append(env, name)
				t.Setenv(name, "")
			}
		}
	}

	// A failed step runs no state check, so its writes go to it when the next step starts.
	var current *step
	start := func(s *step) {
		for _, name := range env {
			require.NoError(t, os.Unsetenv(name))
		}
		if s != nil {
			for _, e := range s.Env {
				name, val, _ := strings.Cut(e, "=")
				require.NoError(t, os.Setenv(name, p.vars.expand(val)))
			}
		}
		if current != nil {
			current.got = append(current.got, p.api(rec.take(), current.Summary)...)
		}
		current = s
		if transport != nil && s != nil {
			transport.start(&s.Step)
		}
	}
	tc := resource.TestCase{TerraformVersionChecks: opts.TerraformVersionChecks}
	var calls []*step
	for _, s := range steps {
		switch s.Verb {
		case format.API:
			calls = append(calls, s)
		case format.Destroy:
			r.destroy = s
			r.steps = append(r.steps, s)
			// A failed step runs no check. The final refresh ends it and belongs to destroy.
			tc.Steps = append(tc.Steps, resource.TestStep{
				PreConfig:                func() { start(s) },
				RefreshState:             true,
				ExpectNonEmptyPlan:       true,
				ProtoV6ProviderFactories: factories,
			})
			tc.CheckDestroy = func(st *terraform.State) error {
				s.got = p.api(rec.take(), s.Summary)
				if opts.CheckDestroy == nil {
					return nil
				}
				return opts.CheckDestroy(st)
			}
		default:
			ts := testStep(t, s, p, rec, factories)
			pending := calls
			calls = nil
			ts.PreConfig = func() {
				start(s)
				for _, c := range pending {
					method, path, body := p.vars.expand(c.Args[0]), p.vars.expand(c.Args[1]), p.vars.expand(c.Args[2])
					if err := callOutOfBand(t.Context(), method, path, body); err != nil {
						t.Fatalf("%s: %v", r.where(c), err)
					}
				}
			}
			r.steps = append(r.steps, s)
			tc.Steps = append(tc.Steps, ts)
		}
	}

	defer func() {
		// A skipped run has no outputs to compare or write.
		if t.Failed() || t.Skipped() {
			return
		}
		start(nil)
		outputs := make([][]string, 0, len(steps))
		same := true
		for _, s := range steps {
			got := make([]string, 0, len(s.got))
			for _, l := range s.got {
				got = append(got, p.vars.unexpand(p.redact(l)))
			}
			got = keepSet(s.Output, append(got, errorLines(s.Output)...))
			if !update && !slices.Equal(s.Output, got) {
				same = false
				r.differs(s, got)
			}
			outputs = append(outputs, got)
		}
		rendered := render(preamble, steps, outputs)
		switch {
		case update:
			require.NoError(t, os.WriteFile(path, []byte(strings.Join(rendered, "\n")+"\n"), 0o644))
		case !same:
			// For runs that can't write the file, e.g. in CI.
			r.patch(lines, rendered)
		}
	}()
	if transport != nil {
		resource.UnitTest(r, tc)
		return
	}
	resource.Test(r, tc)
}

// read returns a script's lines, without the line endings.
func read(path string) ([]string, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return format.Lines(string(src)), nil
}

// Both commands bypass the injected client. Reject the entire script before starting Terraform.
func checkUnitSteps(steps []*step) error {
	for _, s := range steps {
		if s.Verb == format.API || s.Provider != "" {
			return s.Errorf("RunUnit cannot run api commands or use -provider")
		}
	}
	return nil
}

// checkLayout reports whether the step numbers and the contents are up to date.
func checkLayout(lines, preamble []string, steps []*step) error {
	outputs := make([][]string, 0, len(steps))
	for _, s := range steps {
		outputs = append(outputs, s.Output)
	}
	if !slices.Equal(lines, render(preamble, steps, outputs)) {
		return fmt.Errorf("the step numbers or the contents are out of date, SCRIPT_UPDATE=1 fixes them")
	}
	return nil
}

// reporter puts the script's location on the framework's failures: "Step 2/5 error: ..."
// becomes `testdata/basic.md:12: step 2 "Change the field": ...`. The framework's steps
// don't match the script's, as API calls run in the next step, and a destroy adds one.
type reporter struct {
	*testing.T
	path    string
	steps   []*step // By the framework's step number, from 1.
	destroy *step   // The location of the failures after the steps.
	// annotate also prints the failures as GitHub Actions errors, which show on the pull
	// request at the script's line.
	annotate bool
}

var stepNumber = regexp.MustCompile(`^(?:Test)?Step (\d+)/\d+,?\s*(?:error:\s*)?`)

func (r *reporter) Fatal(args ...any) {
	r.Helper()
	r.T.Fatal(r.report(fmt.Sprint(args...)))
}

func (r *reporter) Fatalf(format string, args ...any) {
	r.Helper()
	r.T.Fatal(r.report(fmt.Sprintf(format, args...)))
}

func (r *reporter) Error(args ...any) {
	r.Helper()
	r.T.Error(r.report(fmt.Sprint(args...)))
}

func (r *reporter) Errorf(format string, args ...any) {
	r.Helper()
	r.T.Error(r.report(fmt.Sprintf(format, args...)))
}

func (r *reporter) report(msg string) string {
	s, msg := r.locate(msg)
	if r.annotate {
		line, title := 1, "script"
		if s != nil {
			line, title = s.Line, fmt.Sprintf("step %d %q", s.Number, s.Title)
		}
		annotate(r.path, line, title, msg)
	}
	return msg
}

// locate returns the step of a failure, if any, and the failure at the step's location.
func (r *reporter) locate(msg string) (*step, string) {
	s := r.destroy
	if m := stepNumber.FindStringSubmatch(msg); m != nil {
		n, _ := strconv.Atoi(m[1])
		if n >= 1 && n <= len(r.steps) {
			s, msg = r.steps[n-1], msg[len(m[0]):]
		}
	}
	msg = unbox(msg)
	if s == nil {
		return nil, r.path + ": " + msg
	}
	if strings.Contains(msg, "expected an error") {
		msg += "\nwant:\n" + strings.Join(errorLines(s.Output), "\n")
	}
	return s, r.where(s) + ": " + msg
}

// differs reports a step whose output differs: the changed lines with 2 lines of context, each
// part under its line in the script.
func (r *reporter) differs(s *step, got []string) {
	line, text := outputDiff(r.path, s, got)
	r.T.Errorf("%s (%s): the output differs, - want + got:%s", r.where(s), s.Command, text)
	if r.annotate {
		annotate(
			r.path,
			line,
			fmt.Sprintf("step %d %q: the output differs", s.Number, s.Title),
			strings.TrimPrefix(text, "\n"),
		)
	}
}

// outputDiff returns the line of a step's first changed output line, and the changed lines, as
// "- " for the wanted lines, "+ " for the got ones, and two spaces for both.
func outputDiff(path string, s *step, got []string) (int, string) {
	line := 0
	var b strings.Builder
	for _, h := range hunks(s.Output, got, 2) {
		// The script's line of the hunk's first want line, or past them, of the last one, or
		// without them, the step's last line.
		at := s.Line + len(s.BeforeOutput) - 1
		if n := len(s.OutputAt); n > 0 {
			at = s.OutputAt[min(max(h.old-1, 0), n-1)]
		}
		if line == 0 {
			line = at
		}
		fmt.Fprintf(&b, "\n  @@ %s:%d @@", path, at)
		for _, l := range h.lines {
			if len(l) == 1 {
				// An empty line, without a trailing space.
				l = strings.TrimSpace(l)
			} else {
				l = l[:1] + " " + l[1:]
			}
			b.WriteString("\n" + l)
		}
	}
	return line, b.String()
}

// patch prints what SCRIPT_UPDATE=1 would change, as a patch that "git apply" takes. In GitHub
// Actions, it's folded.
func (r *reporter) patch(old, nu []string) {
	path := repoPath(r.path)
	r.Logf("%s: SCRIPT_UPDATE=1 would apply the patch printed below", r.path)
	lines := patchLines(path, old, nu)
	if r.annotate {
		lines = slices.Concat(
			[]string{"::group::" + path + ": the patch SCRIPT_UPDATE=1 would apply"},
			lines,
			[]string{"::endgroup::"},
		)
	}
	// Not t.Log, which indents the lines.
	fmt.Println(strings.Join(lines, "\n"))
}

func patchLines(path string, old, nu []string) []string {
	lines := []string{"--- a/" + path, "+++ b/" + path}
	for _, h := range hunks(old, nu, 3) {
		o, n := h.old, h.new
		// An empty side starts at the line before it.
		if h.oldLen == 0 {
			o--
		}
		if h.newLen == 0 {
			n--
		}
		lines = append(lines, fmt.Sprintf("@@ -%d,%d +%d,%d @@", o, h.oldLen, n, h.newLen))
		lines = append(lines, h.lines...)
	}
	return lines
}

// annotate prints a GitHub Actions error at a script's line.
func annotate(path string, line int, title, msg string) {
	data := strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A")
	property := strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A", ":", "%3A", ",", "%2C")
	fmt.Printf(
		"::error file=%s,line=%d,title=%s::%s\n",
		property.Replace(repoPath(path)),
		line,
		property.Replace(title),
		data.Replace(msg),
	)
}

// repoPath returns a path relative to the module's root, e.g. for a patch or an annotation.
func repoPath(path string) string {
	_, rel := scriptLocation(path)
	return rel
}

// Go tests run in the package directory, but review-scripts reads traces from the module root.
func tracePath(dir, script string) string {
	root, rel := scriptLocation(script)
	if root == "" {
		return ""
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(root, dir)
	}
	return filepath.Join(dir, rel+".json")
}

func scriptLocation(path string) (root, relative string) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", path
	}
	abs := path
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(cwd, path)
	}
	for dir := cwd; dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			if rel, err := filepath.Rel(dir, abs); err == nil && filepath.IsLocal(rel) {
				return dir, filepath.ToSlash(rel)
			}
			break
		}
	}
	return "", path
}

func (r *reporter) where(s *step) string {
	return fmt.Sprintf("%s:%d: step %d %q", r.path, s.Line, s.Number, s.Title)
}

// unbox drops the box Terraform draws around a diagnostic.
func unbox(msg string) string {
	lines := strings.Split(msg, "\n")
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		switch t := strings.TrimSpace(l); {
		case t == "╷" || t == "╵":
		case strings.HasPrefix(t, "│"):
			out = append(out, strings.TrimPrefix(strings.TrimPrefix(t, "│"), " "))
		default:
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

// keepSet returns got with each line that a want line with "<set>" matches replaced by it, so
// an update keeps it. "<set>" matches any text, but not none.
func keepSet(want, got []string) []string {
	patterns := make(map[string]*regexp.Regexp)
	for _, l := range want {
		if strings.Contains(l, volatileLabel) {
			parts := strings.Split(l, volatileLabel)
			for i := range parts {
				parts[i] = regexp.QuoteMeta(parts[i])
			}
			patterns[l] = regexp.MustCompile("^" + strings.Join(parts, ".+") + "$")
		}
	}
	if len(patterns) == 0 {
		return got
	}
	matches := func(w, g string) bool {
		re := patterns[w]
		return w == g || re != nil && re.MatchString(g)
	}
	kept := make([]string, 0, len(got))
	for _, l := range diffFunc(want, got, matches) {
		if l[0] != '-' {
			kept = append(kept, l[1:])
		}
	}
	return kept
}

// diff marks the lines of want and got as in a diff: " " in both, "-" only in want, "+" only
// in got.
func diff(want, got []string) []string {
	return diffFunc(want, got, func(w, g string) bool { return w == g })
}

// diffFunc is diff with an equality function. A line in both prints as in want.
func diffFunc(want, got []string, eq func(w, g string) bool) []string {
	// The common ends are context, so the matrix covers the changed middle only, e.g. of a
	// long schema.
	pre := 0
	for pre < len(want) && pre < len(got) && eq(want[pre], got[pre]) {
		pre++
	}
	suf := 0
	for suf < len(want)-pre && suf < len(got)-pre && eq(want[len(want)-1-suf], got[len(got)-1-suf]) {
		suf++
	}
	out := make([]string, 0, len(want)+len(got))
	for _, l := range want[:pre] {
		out = append(out, " "+l)
	}
	tail := want[len(want)-suf:]
	want, got = want[pre:len(want)-suf], got[pre:len(got)-suf]
	// lcs[i][j] is the length of the longest common subsequence of want[i:] and got[j:].
	lcs := make([][]int, len(want)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(got)+1)
	}
	for i := len(want) - 1; i >= 0; i-- {
		for j := len(got) - 1; j >= 0; j-- {
			if eq(want[i], got[j]) {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	i, j := 0, 0
	for i < len(want) || j < len(got) {
		switch {
		case i < len(want) && j < len(got) && eq(want[i], got[j]):
			out = append(out, " "+want[i])
			i, j = i+1, j+1
		case i < len(want) && (j == len(got) || lcs[i+1][j] >= lcs[i][j+1]):
			out = append(out, "-"+want[i])
			i++
		default:
			out = append(out, "+"+got[j])
			j++
		}
	}
	for _, l := range tail {
		out = append(out, " "+l)
	}
	return out
}

// hunk is a part of a diff: changed lines with their context, marked as by diff.
type hunk struct {
	old, new       int // The first lines of each side, from 1.
	oldLen, newLen int
	lines          []string
}

// hunks returns the parts of the diff of a and b that change, each with up to context lines
// around the changes. Changes up to twice the context apart share a part.
func hunks(a, b []string, context int) []hunk {
	marked := diff(a, b)
	// The lines of each side before each marked line.
	olds, news := make([]int, len(marked)), make([]int, len(marked))
	o, n := 0, 0
	for i, l := range marked {
		olds[i], news[i] = o, n
		if l[0] != '+' {
			o++
		}
		if l[0] != '-' {
			n++
		}
	}
	var out []hunk
	for i := 0; i < len(marked); {
		if marked[i][0] == ' ' {
			i++
			continue
		}
		last := i
		// Up to twice the context of unchanged lines between changes.
		for j := i; j < len(marked) && j-last-1 <= 2*context; j++ {
			if marked[j][0] != ' ' {
				last = j
			}
		}
		start, stop := max(0, i-context), min(len(marked), last+context+1)
		h := hunk{old: olds[start] + 1, new: news[start] + 1, lines: marked[start:stop]}
		for _, l := range h.lines {
			if l[0] != '+' {
				h.oldLen++
			}
			if l[0] != '-' {
				h.newLen++
			}
		}
		out = append(out, h)
		i = stop
	}
	return out
}

// oldProviderSettle is the wait after an apply with a released provider, before the refresh.
const oldProviderSettle = 10 * time.Second

func testStep(
	t *testing.T,
	s *step,
	p *printer,
	rec *recorder,
	factories map[string]func() (tfprotov6.ProviderServer, error),
) resource.TestStep {
	ts := resource.TestStep{Config: p.vars.expand(s.config)}
	if s.Provider != "" {
		ts.ExternalProviders = map[string]resource.ExternalProvider{"aiven": acc.ExternalAivenProvider(t, s.Provider)}
	} else {
		ts.ProtoV6ProviderFactories = factories
	}

	printPlan := []plancheck.PlanCheck{
		checkPlan(func(plan *tfjson.Plan) {
			s.got = append(s.got, p.plan(plan, s.Summary)...)
		}),
	}
	switch s.Verb {
	case format.Apply:
		ts.ExpectNonEmptyPlan = s.ExpectChanges
		ts.ConfigPlanChecks.PreApply = printPlan
		ts.Check = func(state *terraform.State) error {
			if s.Provider != "" {
				// The old providers can read a new topic or ACL as missing in the refresh.
				time.Sleep(oldProviderSettle)
			}
			lines := p.state(state, s.Summary, s.FullState)
			s.got = append(s.got, p.api(rec.take(), s.Summary)...)
			s.got = append(s.got, lines...)
			return nil
		}
	case format.Plan:
		ts.PlanOnly = true
		ts.ExpectNonEmptyPlan = !slices.Contains(s.Output, planNoChanges)
		ts.ConfigPlanChecks.PostApplyPostRefresh = printPlan
	case format.Import:
		ts.ResourceName = p.vars.expand(s.Args[0])
		if len(s.Args) > 1 {
			ts.ImportStateId = p.vars.expand(s.Args[1])
		}
		ts.ImportState = true
		ts.ImportStateCheck = func(states []*terraform.InstanceState) error {
			s.got = append(s.got, p.imported(states)...)
			return nil
		}
	}
	if lines := errorLines(s.Output); len(lines) > 0 {
		expanded := make([]string, 0, len(lines))
		for _, l := range lines {
			expanded = append(expanded, p.vars.expand(l))
		}
		ts.ExpectError = errorPattern(expanded)
	}
	return ts
}

// errorPattern matches the words of "error: ..." lines, however Terraform wraps them.
func errorPattern(lines []string) *regexp.Regexp {
	words := make([]string, 0, len(lines))
	for _, l := range lines {
		words = append(words, strings.Fields(strings.TrimPrefix(l, "error:"))...)
	}
	for i, w := range words {
		words[i] = regexp.QuoteMeta(w)
	}
	return regexp.MustCompile(strings.Join(words, `[\s│]+`))
}

func errorLines(lines []string) []string {
	i := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "error: ") })
	if i < 0 {
		return nil
	}
	return lines[i:]
}

// step adds the resolved configuration and observed output to a parsed step.
type step struct {
	format.Step
	config string
	got    []string
}

var tocLine = regexp.MustCompile(`^\d+\. \[.*\]\(#.*\)$`)

func parse(lines []string) ([]string, []*step, error) {
	preamble, parsed, err := format.Parse(lines)
	if err != nil {
		return nil, nil, err
	}
	steps := make([]*step, 0, len(parsed))
	var applied, last string
	for i := range parsed {
		s := &step{Step: parsed[i]}
		body := s.ConfigBlock
		config := cmp.Or(applied, last)
		switch body.Kind {
		case "hcl":
			config = strings.Join(body.Lines, "\n")
		case "diff":
			from, to, err := applyDiff(body.Lines)
			if err != nil {
				return nil, nil, s.Errorf("%w", err)
			}
			if from != cmp.Or(applied, last) {
				return nil, nil, s.Errorf("the diff's old lines don't match the last config that applied")
			}
			config = to
		}
		switch s.Verb {
		case format.Apply, format.Plan, format.Import:
			if config == "" {
				return nil, nil, s.Errorf("no config to run, or an empty one: Terraform needs a line, e.g. a comment")
			}
			s.config, last = config, config
			lines := errorLines(s.Output)
			if s.Verb == format.Apply && lines == nil {
				applied = config
			}
			if lines == nil {
				break
			}
			re := errorPattern(lines)
			if re.String() == "" {
				return nil, nil, s.Errorf("the error lines are empty, which would match any error")
			}
			// Terraform prints the config line of an attribute's error.
			if re.MatchString(config) {
				return nil, nil, s.Errorf("the error lines match the config, want the error's own text")
			}
		}
		steps = append(steps, s)
	}
	return preamble, steps, validate(steps)
}

func validate(steps []*step) error {
	if len(steps) == 0 {
		return fmt.Errorf("the script has no steps")
	}
	applies := false
	for i, s := range steps {
		applies = applies || s.Verb == format.Apply
		switch s.Verb {
		case format.Destroy:
			if i != len(steps)-1 {
				return s.Errorf("must be the last step")
			}
			if errorLines(s.Output) != nil {
				return s.Errorf("a destroy can't expect an error")
			}
		case format.API:
			if i == len(steps)-1 || steps[i+1].Verb == format.Destroy {
				return s.Errorf("an apply, a plan or an import must follow")
			}
		}
	}
	if applies && steps[len(steps)-1].Verb != format.Destroy {
		return fmt.Errorf(`a script that applies must end with a "terraform destroy" step`)
	}
	return nil
}

// render writes a script: the preamble with the contents, then the numbered steps, each
// with its output.
func render(preamble []string, steps []*step, outputs [][]string) []string {
	toc := make([]string, 0, len(steps))
	for _, s := range steps {
		toc = append(toc, fmt.Sprintf("%d. [%s](#%s)", s.Number, s.Title, anchor(fmt.Sprintf("%d. %s", s.Number, s.Title))))
	}
	first := slices.IndexFunc(preamble, tocLine.MatchString)
	if first < 0 {
		first = len(preamble)
		toc = append(toc, "")
	}
	after := first
	for after < len(preamble) && tocLine.MatchString(preamble[after]) {
		after++
	}
	lines := slices.Concat(preamble[:first], toc, preamble[after:])
	for i, s := range steps {
		lines = append(lines, fmt.Sprintf("## %d. %s", s.Number, s.Title))
		lines = append(lines, s.BeforeOutput[1:]...)
		if len(outputs[i]) > 0 {
			lines = append(lines, format.Fold(outputs[i])...)
		}
		lines = append(lines, s.AfterOutput...)
	}
	return lines
}

// anchor returns GitHub's anchor of a heading: lowercase, spaces as "-", without punctuation.
func anchor(heading string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(heading) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteRune('-')
		}
	}
	return b.String()
}

// applyDiff returns the old and the new side of a diff with full context. A blank line is
// context.
func applyDiff(lines []string) (from, to string, err error) {
	var old, nu []string
	for _, l := range lines {
		mark, text := " ", l
		if l != "" {
			mark, text = l[:1], l[1:]
		}
		switch mark {
		case " ":
			old, nu = append(old, text), append(nu, text)
		case "-":
			old = append(old, text)
		case "+":
			nu = append(nu, text)
		default:
			return "", "", fmt.Errorf("a diff line starts with %q, not \" \", \"-\" or \"+\": %q", mark, l)
		}
	}
	return strings.Join(old, "\n"), strings.Join(nu, "\n"), nil
}

var placeholder = regexp.MustCompile(`\$\{([a-z][a-z0-9_]*)\}`)

// vars maps placeholders to values. HCL's own interpolations, e.g. "${count.index}", aren't
// placeholders, as they hold a dot.
type vars struct {
	values map[string]string
	// undo replaces the values with their placeholders in one pass, longest first, so a value
	// inside another, or inside a placeholder it just wrote, prints right.
	undo *strings.Replacer
}

func newVars(src string, given map[string]string) *vars {
	v := &vars{values: make(map[string]string)}
	for k, val := range given {
		v.values[k] = val
	}
	for _, m := range placeholder.FindAllStringSubmatch(src, -1) {
		if _, ok := v.values[m[1]]; !ok {
			v.values[m[1]] = acc.RandName(strings.ReplaceAll(m[1], "_", "-"))
		}
	}
	var names []string
	for k, val := range v.values {
		if val != "" {
			names = append(names, k)
		}
	}
	slices.SortFunc(names, func(a, b string) int {
		return cmp.Or(cmp.Compare(len(v.values[b]), len(v.values[a])), cmp.Compare(a, b))
	})
	pairs := make([]string, 0, 2*len(names))
	for _, k := range names {
		pairs = append(pairs, v.values[k], "${"+k+"}")
	}
	v.undo = strings.NewReplacer(pairs...)
	return v
}

func (v *vars) expand(s string) string {
	return placeholder.ReplaceAllStringFunc(s, func(m string) string {
		if val, ok := v.values[m[2:len(m)-1]]; ok {
			return val
		}
		return m
	})
}

func (v *vars) unexpand(s string) string {
	return v.undo.Replace(s)
}
