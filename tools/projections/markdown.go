package main

import (
	"cmp"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"text/template"
	"unicode"

	"github.com/aiven/terraform-provider-aiven/tools/projections/internal/pairing"
)

type revision struct {
	Extraction extraction[expectation]
	Provenance struct {
		Configuration json.RawMessage
		Revision      struct {
			Kind   string `json:"kind"`
			Commit string `json:"commit"`
			Ref    string `json:"ref"`
			Dirty  bool   `json:"dirty"`
		}
	}
}

type comparison struct {
	Before, After revision
	Comparison    struct {
		Changes []struct{ Collection, ID string }
	}
}

type scriptChange struct {
	File          string
	Before, After []*step
	Comparable    int
	Rows          []stepChange
	Reordered     bool
}

// Both reports name the edited blocks when the visible summary alone would
// hide a change. The HTML renderer displays every field, so drop comparison
// inputs once the Markdown report has consumed them.
func (c *comparison) describeBlockChanges() {
	before := make(map[string]*expectation, len(c.Before.Extraction.Entities))
	for _, e := range c.Before.Extraction.Entities {
		delete(e.Data.Fingerprints, "config")
		before[e.ID] = e.Data
	}
	for _, e := range c.After.Extraction.Entities {
		old, next := before[e.ID], e.Data
		delete(next.Fingerprints, "config")
		if old != nil && old.Signature == next.Signature && !maps.Equal(old.Fingerprints, next.Fingerprints) {
			next.Signature += " · changed " + changedBlocks(old.Fingerprints, next.Fingerprints)
		}
		next.Fingerprints = nil
	}
	for _, old := range before {
		old.Fingerprints = nil
	}
}

// Include unchanged scripts. A request can change even when no expectation did.
// The CLI sorts entities by ID. Evidence restores the order of the commands.
func (c comparison) scripts() []scriptChange {
	files := map[string]*scriptChange{}
	for i, rev := range []extraction[expectation]{c.Before.Extraction, c.After.Extraction} {
		for j := range rev.Entities {
			s := &rev.Entities[j]
			file := s.Evidence[0].Source
			if files[file] == nil {
				files[file] = &scriptChange{File: file}
			}
			f := files[file]
			if i == 0 {
				f.Before = append(f.Before, s)
			} else {
				f.After = append(f.After, s)
			}
		}
	}
	lineOrder := func(a, b *step) int {
		return cmp.Compare(a.Evidence[0].Location.Line, b.Evidence[0].Location.Line)
	}
	inputs := func(steps []*step) []pairing.Step {
		keys := make([]pairing.Step, len(steps))
		for i, s := range steps {
			f := s.Data.Fingerprints
			if f["config"] != "" {
				keys[i] = pairing.Step{Title: s.Data.Title, Command: f["console"], Config: f["config"]}
			}
		}
		return keys
	}
	scripts := make([]scriptChange, 0, len(files))
	for _, path := range slices.Sorted(maps.Keys(files)) {
		s := files[path]
		slices.SortFunc(s.Before, lineOrder)
		slices.SortFunc(s.After, lineOrder)
		s.Comparable = pairing.Prefix(inputs(s.Before), inputs(s.After))
		// Align the comparison IDs for Markdown and HTML. Each side keeps
		// its own title and source line for trace validation and links.
		for i := range s.Comparable {
			s.Before[i].ID = s.After[i].ID
		}
		s.Reordered = !slices.EqualFunc(s.Before, s.After, func(a, b *step) bool { return a.ID == b.ID })
		scripts = append(scripts, *s)
	}
	return scripts
}

//go:embed templates/*.md.tmpl
var templates embed.FS

// Only the changed value in the PR gets emphasis. Escape each cell before
// inserting the table separator.
func pair(before, after string) string {
	left, right := cell(before), cell(after)
	if before != after {
		right = "**" + right + "**"
	}
	return left + " | " + right
}

func attempts(before, after int) string {
	values := pair(fmt.Sprint(before), fmt.Sprint(after))
	if before == after {
		return values
	}
	delta := strings.Replace(fmt.Sprintf("%+d", after-before), "-", "−", 1)
	return values + " `" + delta + "`"
}

func capitalize(s string) string {
	if s == "" {
		return ""
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

var markdown = template.Must(template.New("review.md.tmpl").Funcs(template.FuncMap{
	"pair":       pair,
	"capitalize": capitalize,
	"attempts":   attempts,
	"cell":       cell,
	"label":      label,
	"inc":        func(i int) int { return i + 1 },
}).ParseFS(templates, "templates/*.md.tmpl"))

type report struct {
	Summary  *summary
	Changes  []scriptChange
	Runs     []trace
	Diagrams bool
}

func (c comparison) report(traces []trace) report {
	scripts := c.scripts()
	runs := map[string]trace{}
	for _, t := range traces {
		runs[t.File] = t
	}
	// Discard stale traces before computing totals or rendering the request graph.
	var r report
	if traces != nil {
		r.Runs = []trace{}
	}
	for _, s := range scripts {
		t, ok := runs[s.File]
		if !ok {
			continue
		}
		if len(t.Before) > 0 && !matchesRun(s.Before, t.Before) {
			t.Before, t.BaseIssue = nil, "mismatched"
		}
		if len(t.Steps) > 0 && !matchesRun(s.After, t.Steps) {
			t.Steps, t.HeadIssue = nil, "mismatched"
		}
		runs[s.File] = t
		if len(t.Steps) > 0 {
			t.Before = slices.Clone(t.Before[:min(s.Comparable, len(t.Before))])
			for i := range t.Before {
				t.Before[i].ID = t.Steps[i].ID
			}
			r.Runs = append(r.Runs, t)
		}
	}
	r.Summary = c.summarize(scripts, runs)
	c.describeBlockChanges()
	changed := map[string]bool{}
	for _, change := range c.Comparison.Changes {
		if change.Collection == "entities" {
			changed[change.ID] = true
		}
	}
	for _, s := range scripts {
		s.Rows = s.rows(changed)
		if s.Reordered || len(s.Rows) > 0 {
			r.Changes = append(r.Changes, s)
		}
	}
	return r
}

func (r report) ShowRuns() bool { return r.Runs != nil }

// A head-only trace has no earlier sequence to compare.
func (r report) ChangedSequences() int {
	n := 0
	for _, run := range r.Runs {
		if len(run.Before) > 0 {
			n += len(run.Changes())
		}
	}
	return n
}

func (r report) render(w io.Writer, diagrams bool) error {
	r.Diagrams = diagrams
	return markdown.Execute(w, r)
}

type stepChange struct {
	Title, Before, After string
}

func (s scriptChange) rows(changed map[string]bool) []stepChange {
	before := map[string]*expectation{}
	for _, e := range s.Before {
		before[e.ID] = e.Data
	}
	rows := make([]stepChange, 0, len(s.After))
	for _, e := range s.After {
		old := before[e.ID]
		delete(before, e.ID)
		if !changed[e.ID] {
			continue
		}
		left, right := "—", e.Data.Signature
		if old != nil {
			left = old.Signature
			// Block edits already have a label. A heading or an inherited
			// input can change without changing this step's expectations.
			if left == right {
				continue
			}
		}
		rows = append(rows, stepChange{e.Data.Title, left, right})
	}
	for _, e := range s.Before {
		if before[e.ID] != nil {
			rows = append(rows, stepChange{e.Data.Title, e.Data.Signature, "—"})
		}
	}
	return rows
}

func changedBlocks(a, b map[string]string) string {
	diff := map[string]bool{}
	for key := range a {
		if a[key] != b[key] {
			diff[key] = true
		}
	}
	for key := range b {
		if a[key] != b[key] {
			diff[key] = true
		}
	}
	return strings.Join(slices.Sorted(maps.Keys(diff)), ", ")
}

type flow struct {
	Side  string
	Steps []*step
}

func (s scriptChange) Flows() []flow {
	return []flow{{"Before", s.Before}, {"After", s.After}}
}

// Script authors control titles and diagnostics. Keep them inside their table cells
// and use Mermaid's numeric entities for delimiters in labels and messages.
func cell(text string) string {
	var b strings.Builder
	for _, r := range strings.Join(strings.Fields(text), " ") {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '\\', '|', '`', '[', ']', '*', '~', '@':
			fmt.Fprintf(&b, "&#%d;", r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func label(text string) string {
	var b strings.Builder
	for _, r := range strings.Join(strings.Fields(text), " ") {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("_ .,+/()×-", r) {
			b.WriteRune(r)
		} else {
			fmt.Fprintf(&b, "#%d;", r)
		}
	}
	return b.String()
}
