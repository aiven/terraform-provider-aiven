// Package script runs acceptance tests written as scripts: Terraform steps against the real
// API, each followed by what it printed. A script is a testdata/*.md file: a title, prose,
// the contents, then a "## N. Title" section per step:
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
//     "${ADDRESS.ATTRIBUTE}" is a value of the last apply's state, e.g. an ID the API assigned:
//     "${aiven_service_integration.foo.integration_id}", or "${aiven_pg.foo.components.0.host}".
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
//   - Only writes are recorded. The reads, GETs and the POSTs that only read, vary between
//     runs with polling, caching and Terraform's refreshes, and the state shows what they
//     returned.
//   - Only the current provider's Plugin Framework writes are recorded: an SDK resource and a
//     released provider use their own clients. A missing "api:" line doesn't prove that
//     nothing was written.
//   - A resource's writes print in the order it made them, and the resources' are sorted, as
//     Terraform runs them in parallel. Retried attempts and failed writes aren't printed.
//   - A value that changes between runs prints as a stand-in: a name as its placeholder, a
//     masked ID as "<masked-N>", numbered by first appearance, and a volatile value as "<set>".
//   - A package's scripts run one after another in one process, sharing one client: the
//     provider keeps the first client in singletons, e.g. the topic repository.
package script

import (
	"cmp"
	"context"
	"fmt"
	"html"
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
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"

	acc "github.com/aiven/terraform-provider-aiven/internal/acctest"
	"github.com/aiven/terraform-provider-aiven/internal/common"
	"github.com/aiven/terraform-provider-aiven/internal/plugin"
	"github.com/aiven/terraform-provider-aiven/internal/server"
)

// Options configure a run.
type Options struct {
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

	lines, err := read(path)
	require.NoError(t, err)
	preamble, steps, err := parse(lines)
	if err != nil {
		t.Fatalf("%s:%v", path, err)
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
	client, err := newClient()
	require.NoError(t, err)
	rec.take()
	provider := func() (tfprotov6.ProviderServer, error) {
		srv, err := server.NewMuxServerWith(
			context.Background(),
			"test",
			&plugin.AivenProvider{GenClient: client, Client: acc.GetTestAivenClient()},
		)
		return numbered{ProviderServer: srv, rec: rec}, err
	}
	srv, err := provider()
	require.NoError(t, err)
	schema, err := srv.GetProviderSchema(t.Context(), &tfprotov6.GetProviderSchemaRequest{})
	require.NoError(t, err)
	p.secretPaths, p.secretFields = schemaSecrets(schema)
	factories := map[string]func() (tfprotov6.ProviderServer, error){"aiven": provider}

	// The variables the steps set, which t.Setenv restores after the run.
	var env []string
	for _, s := range steps {
		for _, e := range s.env {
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
			for _, e := range s.env {
				name, val, _ := strings.Cut(e, "=")
				require.NoError(t, os.Setenv(name, p.vars.expand(val)))
			}
		}
		if current != nil {
			current.got = append(current.got, p.api(rec.take(), current.summary)...)
		}
		current = s
	}
	var tc resource.TestCase
	var calls []*step
	for _, s := range steps {
		switch s.verb {
		case verbAPI:
			calls = append(calls, s)
		case verbDestroy:
			r.destroy = s
			r.steps = append(r.steps, s)
			// Ends the last step before the destroy, as a failed one runs no check.
			tc.Steps = append(tc.Steps, resource.TestStep{
				PreConfig:                func() { start(nil) },
				RefreshState:             true,
				ExpectNonEmptyPlan:       true,
				ProtoV6ProviderFactories: factories,
			})
			tc.CheckDestroy = func(st *terraform.State) error {
				s.got = p.api(rec.take(), s.summary)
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
					method, body := c.args[0], p.vars.expand(c.args[2])
					path, err := expandState(p.applied, p.vars.expand(c.args[1]))
					if err != nil {
						t.Fatalf("%s: %v", r.where(c), err)
					}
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
			got = keepSet(s.want, append(got, errorLines(s.want)...))
			if !update && !slices.Equal(s.want, got) {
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
	resource.Test(r, tc)
}

// read returns a script's lines, without the line endings.
func read(path string) ([]string, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	s := strings.ReplaceAll(string(src), "\r\n", "\n")
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n"), nil
}

// checkLayout reports whether the step numbers and the contents are up to date.
func checkLayout(lines, preamble []string, steps []*step) error {
	outputs := make([][]string, 0, len(steps))
	for _, s := range steps {
		outputs = append(outputs, s.want)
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
			line, title = s.line, fmt.Sprintf("step %d %q", s.num, s.title)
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
		msg += "\nwant:\n" + strings.Join(errorLines(s.want), "\n")
	}
	return s, r.where(s) + ": " + msg
}

// differs reports a step whose output differs: the changed lines with 2 lines of context, each
// part under its line in the script.
func (r *reporter) differs(s *step, got []string) {
	line, text := outputDiff(r.path, s, got)
	r.T.Errorf("%s (%s): the output differs, - want + got:%s", r.where(s), s.command, text)
	if r.annotate {
		annotate(
			r.path,
			line,
			fmt.Sprintf("step %d %q: the output differs", s.num, s.title),
			strings.TrimPrefix(text, "\n"),
		)
	}
}

// outputDiff returns the line of a step's first changed output line, and the changed lines, as
// "- " for the wanted lines, "+ " for the got ones, and two spaces for both.
func outputDiff(path string, s *step, got []string) (int, string) {
	line := 0
	var b strings.Builder
	for _, h := range hunks(s.want, got, 2) {
		// The script's line of the hunk's first want line, or past them, of the last one, or
		// without them, the step's last line.
		at := s.line + len(s.pre) - 1
		if n := len(s.wantAt); n > 0 {
			at = s.wantAt[min(max(h.old-1, 0), n-1)]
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
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	for dir := filepath.Dir(abs); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			if rel, err := filepath.Rel(dir, abs); err == nil {
				return filepath.ToSlash(rel)
			}
			break
		}
	}
	return path
}

func (r *reporter) where(s *step) string {
	return fmt.Sprintf("%s:%d: step %d %q", r.path, s.line, s.num, s.title)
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
	if s.provider != "" {
		ts.ExternalProviders = map[string]resource.ExternalProvider{"aiven": acc.ExternalAivenProvider(t, s.provider)}
	} else {
		ts.ProtoV6ProviderFactories = factories
	}

	printPlan := []plancheck.PlanCheck{
		checkPlan(func(plan *tfjson.Plan) {
			s.got = append(s.got, p.plan(plan, s.summary)...)
		}),
	}
	switch s.verb {
	case verbApply:
		ts.ExpectNonEmptyPlan = s.changes
		ts.ConfigPlanChecks.PreApply = printPlan
		ts.Check = func(state *terraform.State) error {
			if s.provider != "" {
				// The old providers can read a new topic or ACL as missing in the refresh.
				time.Sleep(oldProviderSettle)
			}
			lines := p.state(state, s.summary, s.fullState)
			s.got = append(s.got, p.api(rec.take(), s.summary)...)
			s.got = append(s.got, lines...)
			return nil
		}
	case verbPlan:
		ts.PlanOnly = true
		ts.ExpectNonEmptyPlan = !slices.Contains(s.want, planNoChanges)
		ts.ConfigPlanChecks.PostApplyPostRefresh = printPlan
	case verbImport:
		ts.ResourceName = p.vars.expand(s.args[0])
		if len(s.args) > 1 {
			ts.ImportStateId = p.vars.expand(s.args[1])
		}
		ts.ImportState = true
		ts.ImportStateCheck = func(states []*terraform.InstanceState) error {
			s.got = append(s.got, p.imported(states)...)
			return nil
		}
	}
	if lines := errorLines(s.want); len(lines) > 0 {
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

// verb is what a step runs.
type verb string

const (
	// verbApply runs "terraform apply" and prints the plan, the API writes and the state.
	verbApply verb = "apply"
	// verbPlan runs "terraform plan" without applying and prints the plan.
	verbPlan verb = "plan"
	// verbImport runs "terraform import" and prints the imported state.
	verbImport verb = "import"
	// verbDestroy runs "terraform destroy", the last step of a script that applies, and prints
	// the API writes.
	verbDestroy verb = "destroy"
	// verbAPI calls the API behind Terraform's back, before the next step.
	verbAPI verb = "api"
)

// step is a section of a script file: a heading, prose, a command, its config and its output.
type step struct {
	line      int // Of the heading.
	num       int
	title     string
	pre       []string // The lines before the output, from the heading.
	post      []string // The lines after the output.
	command   string   // As written, e.g. "$ terraform apply".
	verb      verb
	args      []string
	provider  string
	summary   bool
	changes   bool
	fullState bool
	env       []string // NAME=VALUE
	config    string
	want      []string
	wantAt    []int // The script's line of each want line.
	got       []string
}

const (
	// outputFence is the info string of an output block. Renderers highlight by the first word.
	outputFence = "diff output"
	jsonFence   = "json"
	// collapsed ends an API write whose body prints in a collapsed block after the output.
	collapsed  = " {…}"
	detailsEnd = "</details>"
)

var (
	heading   = regexp.MustCompile(`^## (\d+)\. (.+)$`)
	tocLine   = regexp.MustCompile(`^\d+\. \[.*\]\(#.*\)$`)
	envAssign = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*=`)
	details   = regexp.MustCompile(`^(<details><summary>.*</summary>|</details>)$`)
)

// fold renders an output block. A write's indented body, from "  {" to "  }", moves to a
// collapsed json block after it, and the write ends with "{…}".
func fold(out []string) []string {
	block := []string{"", "```" + outputFence}
	var bodies []string
	for i := 0; i < len(out); i++ {
		l, end := out[i], -1
		if strings.HasPrefix(l, "api: ") && i+1 < len(out) && (out[i+1] == "  {" || out[i+1] == "  [") {
			closing := strings.NewReplacer("{", "}", "[", "]").Replace(out[i+1])
			if j := slices.Index(out[i+1:], closing); j >= 0 {
				end = i + 1 + j
			}
		}
		if end < 0 {
			block = append(block, l)
			continue
		}
		block = append(block, l+collapsed)
		write := html.EscapeString(strings.TrimPrefix(l, "api: "))
		bodies = append(
			bodies,
			"",
			"<details><summary><code>"+write+"</code></summary>",
			"",
			"```"+jsonFence,
		)
		for _, b := range out[i+1 : end+1] {
			bodies = append(bodies, strings.TrimPrefix(b, "  "))
		}
		bodies = append(bodies, "```", "", detailsEnd)
		i = end
	}
	return slices.Concat(block, []string{"```"}, bodies)
}

// unfold reverses fold: it puts each json block under the write that ends with "{…}". It
// returns the lines and their lines in the script, whose section starts at line.
func unfold(out fence, bodies []fence, line int) ([]string, []int, error) {
	lines, at := make([]string, 0, len(out.body)), make([]int, 0, len(out.body))
	for k, l := range out.body {
		lines, at = append(lines, l), append(at, line+out.start+1+k)
		write, ok := strings.CutSuffix(l, collapsed)
		if !ok || !strings.HasPrefix(l, "api: ") {
			continue
		}
		lines[len(lines)-1] = write
		if len(bodies) == 0 {
			return nil, nil, fmt.Errorf("no json block for %q", l)
		}
		b := bodies[0]
		bodies = bodies[1:]
		for i, bl := range b.body {
			lines, at = append(lines, "  "+bl), append(at, line+b.start+1+i)
		}
	}
	if len(bodies) > 0 {
		return nil, nil, fmt.Errorf(`a json block without a write that ends with %q`, collapsed)
	}
	return lines, at, nil
}

type fence struct {
	info       string
	body       []string
	start, end int // The lines of the opening and the closing fence, in the section.
}

// parse returns the lines before the first step, e.g. the title and the contents, and the
// steps.
func parse(lines []string) ([]string, []*step, error) {
	// The step headings, outside the fences, e.g. not a "## 1. x" line in a heredoc.
	var heads []int
	inFence := false
	for j, l := range lines {
		switch {
		case strings.HasPrefix(l, "```"):
			inFence = !inFence
		case inFence:
		case heading.MatchString(l):
			heads = append(heads, j)
		case len(heads) == 0 && strings.HasPrefix(l, "##"):
			return nil, nil, fmt.Errorf(`%d: a heading before the steps, want "## N. Title"`, j+1)
		}
	}
	heads = append(heads, len(lines))
	preamble := lines[:heads[0]]
	steps := make([]*step, 0, len(heads)-1)
	var applied, last string
	for h, i := range heads[:len(heads)-1] {
		end := heads[h+1]
		s, body, err := parseStep(lines[i:end], i+1, len(steps)+1)
		if err != nil {
			return nil, nil, err
		}

		config := cmp.Or(applied, last)
		switch body.info {
		case "hcl":
			config = strings.Join(body.body, "\n")
		case "diff":
			from, to, err := applyDiff(body.body)
			if err != nil {
				return nil, nil, s.errorf("%w", err)
			}
			if from != cmp.Or(applied, last) {
				return nil, nil, s.errorf("the diff's old lines don't match the last config that applied")
			}
			config = to
		}
		switch s.verb {
		case verbApply, verbPlan, verbImport:
			if config == "" {
				return nil, nil, s.errorf("no config to run, or an empty one: Terraform needs a line, e.g. a comment")
			}
			s.config, last = config, config
			lines := errorLines(s.want)
			if s.verb == verbApply && lines == nil {
				applied = config
			}
			if lines == nil {
				break
			}
			re := errorPattern(lines)
			if re.String() == "" {
				return nil, nil, s.errorf("the error lines are empty, which would match any error")
			}
			// Terraform prints the config line of an attribute's error.
			if re.MatchString(config) {
				return nil, nil, s.errorf("the error lines match the config, want the error's own text")
			}
		}
		steps = append(steps, s)
	}
	return preamble, steps, validate(steps)
}

// parseStep parses a section: its heading, prose, then a console block with the command, an hcl or
// a diff block with the config, and a "diff output" block with the output.
func parseStep(section []string, line, num int) (*step, fence, error) {
	m := heading.FindStringSubmatch(section[0])
	s := &step{line: line, num: num, title: m[2]}
	var fences []fence
	for j := 1; j < len(section); j++ {
		l := section[j]
		if !strings.HasPrefix(l, "```") {
			if strings.HasPrefix(l, "#") {
				return nil, fence{}, s.errorf(`line %d: a heading inside the step, want "## N. Title"`, line+j)
			}
			if l == "" || len(fences) == 0 {
				continue
			}
			// The details lines wrap the json blocks after the output.
			info := fences[len(fences)-1].info
			if details.MatchString(l) && (info == outputFence || info == jsonFence) {
				continue
			}
			return nil, fence{}, s.errorf("line %d: text after the command, put it before", line+j)
		}
		f := fence{info: strings.TrimSpace(strings.TrimPrefix(l, "```")), start: j}
		for j++; j < len(section) && strings.TrimRight(section[j], " ") != "```"; j++ {
			f.body = append(f.body, section[j])
		}
		if j == len(section) {
			return nil, fence{}, s.errorf("line %d: no ``` ends the block", line+f.start)
		}
		f.end = j
		fences = append(fences, f)
	}
	if len(fences) == 0 || fences[0].info != "console" || len(fences[0].body) != 1 || !strings.HasPrefix(fences[0].body[0], "$ ") {
		return nil, fence{}, s.errorf(`want a console block with one "$ " command`)
	}
	rest := fences[1:]
	var config fence
	if len(rest) > 0 && (rest[0].info == "hcl" || rest[0].info == "diff") {
		config, rest = rest[0], rest[1:]
	}
	out := fences[len(fences)-1]
	s.pre, s.post = section[:out.end+1], section[out.end+1:]
	if len(rest) > 0 && rest[0].info == outputFence {
		out, rest = rest[0], rest[1:]
		if len(out.body) == 0 {
			return nil, fence{}, s.errorf("an empty output block, remove it")
		}
		s.pre = section[:out.start]
		for len(s.pre) > 1 && s.pre[len(s.pre)-1] == "" {
			s.pre = s.pre[:len(s.pre)-1]
		}
		var bodies []fence
		for len(rest) > 0 && rest[0].info == jsonFence {
			bodies, rest = append(bodies, rest[0]), rest[1:]
		}
		var err error
		if s.want, s.wantAt, err = unfold(out, bodies, line); err != nil {
			return nil, fence{}, s.errorf("%w", err)
		}
		s.post = section[out.end+1:]
		if len(bodies) > 0 {
			s.post = section[bodies[len(bodies)-1].end+1:]
			i := slices.Index(s.post, detailsEnd)
			if i < 0 {
				return nil, fence{}, s.errorf("no %s after the last json block", detailsEnd)
			}
			s.post = s.post[i+1:]
		}
	}
	if len(rest) > 0 {
		return nil, fence{}, s.errorf(`unexpected %q block: want console, then hcl or diff, then "diff output"`, rest[0].info)
	}

	s.command = fences[0].body[0]
	command := strings.TrimPrefix(s.command, "$ ")
	for {
		word, rest, _ := strings.Cut(command, " ")
		if !envAssign.MatchString(word) {
			break
		}
		s.env = append(s.env, word)
		command = strings.TrimLeft(rest, " ")
	}
	if strings.HasPrefix(command, "api ") {
		if len(s.env) > 0 {
			return nil, fence{}, s.errorf("takes no environment variables")
		}
		if err := s.setAPI(command); err != nil {
			return nil, fence{}, s.errorf("%w", err)
		}
		if config.info != "" || s.want != nil {
			return nil, fence{}, s.errorf("takes no config and prints nothing, the next step shows its effect")
		}
		return s, config, nil
	}
	if err := s.setCommand(strings.Fields(command), config.info != ""); err != nil {
		return nil, fence{}, s.errorf("%w", err)
	}
	return s, config, nil
}

// errorf returns an error at the step's heading, e.g. `12: step 2 "Increase partitions": ...`.
func (s *step) errorf(format string, args ...any) error {
	return fmt.Errorf("%d: step %d %q: %w", s.line, s.num, s.title, fmt.Errorf(format, args...))
}

// setAPI sets an "api METHOD PATH [BODY]" command. The body is the rest of the line.
func (s *step) setAPI(line string) error {
	parts := strings.SplitN(strings.TrimPrefix(line, "api "), " ", 3)
	if len(parts) < 2 || !strings.HasPrefix(parts[1], "/") {
		return fmt.Errorf(`want "api METHOD PATH [BODY]"`)
	}
	switch parts[0] {
	case "DELETE", "POST", "PUT", "PATCH":
	default:
		return fmt.Errorf("unknown method %q, want DELETE, POST, PUT or PATCH", parts[0])
	}
	s.verb, s.args = verbAPI, append(parts, "")[:3]
	return nil
}

func (s *step) setCommand(words []string, hasConfig bool) error {
	if len(words) < 2 || words[0] != "terraform" {
		return fmt.Errorf(`unknown command, want "terraform ..." or "api METHOD PATH [BODY]"`)
	}
	s.verb = verb(words[1])

	for _, w := range words[2:] {
		switch {
		case strings.HasPrefix(w, "-provider="):
			s.provider = strings.TrimPrefix(w, "-provider=")
		case w == "-summary":
			s.summary = true
		case w == "-expect-changes" && s.verb == verbApply:
			s.changes = true
		case w == "-state=full" && s.verb == verbApply:
			s.fullState = true
		case strings.HasPrefix(w, "-"):
			return fmt.Errorf("unknown flag %q", w)
		default:
			s.args = append(s.args, w)
		}
	}

	maxArgs := map[verb]int{verbApply: 0, verbPlan: 0, verbImport: 2, verbDestroy: 0}
	n, ok := maxArgs[s.verb]
	switch {
	case !ok:
		return fmt.Errorf("unknown command %q", s.verb)
	case len(s.args) > n || s.verb == verbImport && len(s.args) == 0:
		return fmt.Errorf("takes at most %d arguments, got %d", n, len(s.args))
	case s.verb == verbDestroy && (hasConfig || s.provider != "" || len(s.env) > 0):
		return fmt.Errorf("takes no config, provider or environment variables")
	case s.provider != "" && s.verb == verbImport:
		return fmt.Errorf("takes no provider")
	}
	return nil
}

func validate(steps []*step) error {
	if len(steps) == 0 {
		return fmt.Errorf("the script has no steps")
	}
	applies := false
	for i, s := range steps {
		applies = applies || s.verb == verbApply
		switch s.verb {
		case verbDestroy:
			if i != len(steps)-1 {
				return s.errorf("must be the last step")
			}
			if errorLines(s.want) != nil {
				return s.errorf("a destroy can't expect an error")
			}
		case verbAPI:
			if i == len(steps)-1 || steps[i+1].verb == verbDestroy {
				return s.errorf("an apply, a plan or an import must follow")
			}
		}
	}
	if applies && steps[len(steps)-1].verb != verbDestroy {
		return fmt.Errorf(`a script that applies must end with a "terraform destroy" step`)
	}
	return nil
}

// render writes a script: the preamble with the contents, then the numbered steps, each
// with its output.
func render(preamble []string, steps []*step, outputs [][]string) []string {
	toc := make([]string, 0, len(steps))
	for _, s := range steps {
		toc = append(toc, fmt.Sprintf("%d. [%s](#%s)", s.num, s.title, anchor(fmt.Sprintf("%d. %s", s.num, s.title))))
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
		lines = append(lines, fmt.Sprintf("## %d. %s", s.num, s.title))
		lines = append(lines, s.pre[1:]...)
		if len(outputs[i]) > 0 {
			lines = append(lines, fold(outputs[i])...)
		}
		lines = append(lines, s.post...)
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

// expandState replaces each "${ADDRESS.ATTRIBUTE}" with its value in the state.
func expandState(st *terraform.State, s string) (string, error) {
	var pairs []string
	if st != nil {
		for address, r := range st.RootModule().Resources {
			for k, v := range r.Primary.Attributes {
				if v != "" {
					pairs = append(pairs, "${"+address+"."+k+"}", v)
				}
			}
		}
	}
	expanded := strings.NewReplacer(pairs...).Replace(s)
	if strings.Contains(expanded, "${") {
		// Prints s: expanded can have a secret
		return "", fmt.Errorf("%s has a value that isn't in the last apply's state", s)
	}
	return expanded, nil
}

func (v *vars) unexpand(s string) string {
	return v.undo.Replace(s)
}
