package main

import (
	"cmp"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/aiven/terraform-provider-aiven/internal/acctest/script/format"
)

// Compare the steps first. Totals alone can hide a request moving between steps.
type summary struct {
	Highlights                      []highlight
	Omitted                         int `json:"-"`
	Added, Removed, DifferentInputs int
	Matched, TracedNew              int
	Requests                        []requestDelta
	Focus                           bool
	Missing                         []string
}

type highlight struct {
	Title, Script                           string
	BeforeLine, AfterLine                   int
	Before, After                           string `json:"-"`
	Command                                 string
	ExpectsError, Observed, DifferentInputs bool
	OldPlan, NewPlan                        map[string]string
	Fields, RemovedFields                   []string
	Requests                                []requestDelta
	AddedWrites, RemovedWrites              []string
	Unchanged, CurrentOnly, NoRequests      bool
}

type requestDelta struct {
	Call                  format.Call
	Label                 string `json:"-"`
	Before, After, Added  int
	StepBefore, StepAfter int
}

type counts map[format.Call]requestDelta

var (
	commitID   = regexp.MustCompile(`^[0-9a-f]{40}$`)
	scriptFile = regexp.MustCompile(`^internal/plugin/[\w./-]+/testdata/[\w.-]+\.md$`)
)

func (r revision) commit() string {
	rev := r.Provenance.Revision
	if rev.Kind != "commit" || rev.Dirty || !commitID.MatchString(rev.Commit) {
		return ""
	}
	return rev.Commit
}

func (h highlight) File() string {
	return path.Base(path.Dir(path.Dir(h.Script))) + "/" + path.Base(h.Script)
}

func (h *highlight) link(base, head string) {
	source := func(commit string, line int) string {
		if commit == "" || !scriptFile.MatchString(h.Script) {
			return ""
		}
		return fmt.Sprintf("https://github.com/aiven/terraform-provider-aiven/blob/%s/%s?plain=1#L%d", commit, h.Script, line)
	}
	h.Before, h.After = source(base, h.BeforeLine), source(head, h.AfterLine)
	if h.Before == h.After {
		h.Before = ""
	}
}

// An empty step is evidence of zero requests only when the trace belongs to this script.
func matchesRun(steps []step, run []requestStep) bool {
	return len(run) > 0 && slices.EqualFunc(steps, run, func(s step, r requestStep) bool {
		if s.Data.Title != r.Title || s.Data.Command != r.Command || s.Evidence[0].Location.Line != r.Line {
			return false
		}
		return !slices.ContainsFunc(r.Groups, func(g requestGroup) bool { return g.Method == "" || g.Operation == "" })
	})
}

func sameInputs(a, b step) bool {
	x, y := a.Data.Fingerprints, b.Data.Fingerprints
	return a.ID == b.ID && x["console"] != "" && x["console"] == y["console"] &&
		x["hcl"] == y["hcl"] && x["diff"] == y["diff"]
}

func (c comparison) summarize(scripts []scriptChange, traces []trace) *summary {
	runs := map[string]trace{}
	for _, t := range traces {
		runs[t.File] = t
	}

	var out summary
	totals := counts{}
	var focus counts
	for _, s := range scripts {
		run := runs[s.File]
		left, right := matchesRun(s.Before, run.Before), matchesRun(s.After, run.Steps)
		if len(s.After) > 0 && (len(run.Before) > 0 && (!left || !right) || len(run.Steps) > 0 && !right) {
			out.Missing = append(out.Missing, s.File)
		}

		old := map[string]step{}
		for _, e := range s.Before {
			old[e.ID] = e
		}
		// A configuration or side effect can carry over from any earlier step.
		// Appending a new step still leaves the entire previous prefix comparable.
		same := true
		for i, next := range s.After {
			same = same && i < len(s.Before) && sameInputs(s.Before[i], next)
			prev, exists := old[next.ID]
			if !exists {
				out.Added++
				if right {
					out.TracedNew++
					for _, g := range run.Steps[i].Groups {
						d := totals[g.Call]
						d.Added += g.Attempts
						totals[g.Call] = d
					}
				}
				continue
			}
			delete(old, next.ID)
			// A later step can still have a different recorded expectation,
			// even when the new setup rules out a like-for-like HTTP comparison.
			var observed counts
			if !same {
				out.DifferentInputs++
			} else if left && right {
				out.Matched++
				observed = totals.addPair(run.Before[i], run.Steps[i])
			}
			h := compareStep(prev.Data, next.Data, observed)
			if same && right && !left && !next.Data.ExpectsError {
				// Without a baseline only describe what the current run did.
				// A rejected attempt can be absent from the accepted writes.
				current := run.Steps[i]
				for _, d := range countRequests(requestStep{}, current).rows() {
					if !d.Call.IsRead() && next.Data.Writes[d.Call.Operation] == 0 {
						h.Requests = append(h.Requests, d)
						h.CurrentOnly = true
					}
				}
			}
			if h.empty() {
				continue
			}
			focus = observed
			h.DifferentInputs = !same
			h.Title, h.Script = next.Data.Title, s.File
			h.BeforeLine, h.AfterLine = prev.Evidence[0].Location.Line, next.Evidence[0].Location.Line
			h.link(c.Before.commit(), c.After.commit())
			out.Highlights = append(out.Highlights, h)
		}
		out.Removed += len(old)
	}
	if len(out.Highlights)+len(out.Missing)+out.Added+out.Removed+out.DifferentInputs == 0 {
		return nil
	}
	// With one finding, also show operations that occurred elsewhere but
	// were never attempted here. An untraced step cannot establish a zero.
	if len(out.Highlights) == 1 {
		out.Focus = len(focus) > 0
		for call, d := range totals {
			d.StepBefore, d.StepAfter = focus[call].Before, focus[call].After
			totals[call] = d
		}
		for i, d := range out.Highlights[0].Requests {
			out.Highlights[0].Requests[i].Added = totals[d.Call].Added
		}
	}
	out.Requests = totals.rows()
	return &out
}

// Compare the full method and operation ID. Shorten labels only for display.
func (c counts) rows() []requestDelta {
	rows := make([]requestDelta, 0, len(c))
	for call, d := range c {
		d.Call = call
		rows = append(rows, d)
	}
	labelRequests(rows)
	slices.SortFunc(rows, func(a, b requestDelta) int { return cmp.Compare(a.Label, b.Label) })
	return rows
}

func labelRequests(rows []requestDelta) {
	calls := make([]format.Call, len(rows))
	for i, d := range rows {
		calls[i] = d.Call
	}
	prefix := operationPrefix(calls)
	for i, call := range calls {
		rows[i].Label = call.Method + " " + strings.TrimPrefix(call.Operation, prefix)
	}
}

func (totals counts) addPair(before, after requestStep) counts {
	stepCounts := countRequests(before, after)
	for call, d := range stepCounts {
		total := totals[call]
		total.Before += d.Before
		total.After += d.After
		totals[call] = total
	}
	return stepCounts
}

func countRequests(before, after requestStep) counts {
	stepCounts := counts{}
	for _, g := range before.Groups {
		d := stepCounts[g.Call]
		d.Before += g.Attempts
		stepCounts[g.Call] = d
	}
	for _, g := range after.Groups {
		d := stepCounts[g.Call]
		d.After += g.Attempts
		stepCounts[g.Call] = d
	}

	return stepCounts
}

func (h highlight) Evidence() string {
	switch {
	case h.DifferentInputs:
		return "Expectations only (different inputs or step order)"
	case !h.Observed && !h.CurrentOnly:
		return "Expectations only (no matching pair of local runs)"
	default:
		return ""
	}
}

func (h highlight) Result() string {
	cmd := h.Command
	if cmd == "" {
		return ""
	}
	verb := strings.ToUpper(cmd[:1]) + cmd[1:]
	switch {
	case h.Observed && h.ExpectsError:
		return verb + " now returns the expected error in the local test."
	case h.Observed:
		return verb + " now succeeds in the local test. The earlier run expected an error."
	case h.ExpectsError:
		return "The script now expects terraform " + cmd + " to fail."
	default:
		return "The script now expects terraform " + cmd + " to succeed."
	}
}

func (h highlight) Plan() string {
	return planChange(h.OldPlan, h.NewPlan, h.Command != "")
}

func (h highlight) empty() bool {
	return h.Command == "" && h.Plan() == "" && len(h.Fields)+len(h.RemovedFields) == 0 &&
		len(h.Requests)+len(h.AddedWrites)+len(h.RemovedWrites) == 0
}

func compareStep(a, b *expectation, observed counts) highlight {
	h := highlight{
		Unchanged:  a.Fingerprints[format.OutputFence] == b.Fingerprints[format.OutputFence],
		NoRequests: observed != nil && len(observed) == 0,
		Observed:   observed != nil,
		OldPlan:    a.Plan, NewPlan: b.Plan,
	}
	if a.ExpectsError != b.ExpectsError {
		h.Command, _, _ = strings.Cut(b.Command, " ")
		h.ExpectsError = b.ExpectsError
	}
	for _, field := range b.StateChanges {
		if !slices.Contains(a.StateChanges, field) {
			h.Fields = append(h.Fields, field)
		}
	}
	for _, field := range a.StateChanges {
		if !slices.Contains(b.StateChanges, field) {
			h.RemovedFields = append(h.RemovedFields, field)
		}
	}
	// Polling and fewer repeats stay in the detailed comparison. A new
	// attempt can matter even when the recorded writes have not changed.
	mentioned := map[string]bool{}
	for _, d := range observed.rows() {
		if !d.Call.IsRead() && (d.After > d.Before || d.Before > 0 && d.After == 0) {
			h.Requests = append(h.Requests, d)
			mentioned[d.Call.Operation] = true
		}
	}
	for op := range b.Writes {
		if a.Writes[op] == 0 && !mentioned[op] {
			h.AddedWrites = append(h.AddedWrites, op)
		}
	}
	for op := range a.Writes {
		if b.Writes[op] == 0 && !mentioned[op] {
			h.RemovedWrites = append(h.RemovedWrites, op)
		}
	}
	slices.Sort(h.AddedWrites)
	slices.Sort(h.RemovedWrites)
	return h
}

func planChange(a, b map[string]string, resultChanged bool) string {
	if len(a) == 0 || len(b) == 0 {
		if resultChanged && len(a) > 0 {
			return "Earlier plan · " + describePlan(a)
		}
		if resultChanged && len(b) > 0 {
			return "Current plan · " + describePlan(b)
		}
		return ""
	}
	if maps.Equal(a, b) {
		if resultChanged && len(a) == 1 {
			for _, action := range a {
				return "Both plans show " + action + "."
			}
		}
		return ""
	}
	if a[""] != "" && b[""] != "" {
		return a[""] + " → " + b[""]
	}
	var changes []string
	for _, name := range sortedTargets(a, b) {
		left, right := cmp.Or(a[name], a[""], "—"), cmp.Or(b[name], b[""], "—")
		if left != right {
			changes = append(changes, name+" · "+left+" → "+right)
		}
	}
	return strings.Join(changes, ", ")
}

func describePlan(plan map[string]string) string {
	actions := make([]string, 0, len(plan))
	for _, name := range slices.Sorted(maps.Keys(plan)) {
		actions = append(actions, strings.TrimSpace(plan[name]+" "+name))
	}
	return strings.Join(actions, ", ")
}

func sortedTargets(a, b map[string]string) []string {
	names := maps.Clone(a)
	maps.Copy(names, b)
	delete(names, "")
	return slices.Sorted(maps.Keys(names))
}
