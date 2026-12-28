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
	Missing                         []gap
	Coverage                        *coveragePair `json:",omitempty"`
}

type gap struct{ File, Base, Head string }

// Two new steps can illustrate a boundary without claiming a change from the base.
type coveragePair struct {
	Script, Action     string
	Success, Rejection coverageStep
}

type coverageStep struct {
	Title string
	Line  int
	Link  string `json:"-"`
}

func (p *coveragePair) link(head string) {
	p.Success.Link = stepLink(head, p.Script, p.Success.Line)
	p.Rejection.Link = stepLink(head, p.Script, p.Rejection.Line)
}

type highlight struct {
	Title, Script                           string
	BeforeLine, AfterLine                   int
	Before, After                           string `json:"-"`
	Command                                 string
	ExpectsError, Observed, DifferentInputs bool
	OldPlan, NewPlan                        map[string]string
	NextBefore, NextAfter                   string `json:",omitempty"`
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
	Related               bool `json:",omitempty"`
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

func stepLink(commit, file string, line int) string {
	if commit == "" || !scriptFile.MatchString(file) {
		return ""
	}
	return fmt.Sprintf("https://github.com/aiven/terraform-provider-aiven/blob/%s/%s?plain=1#L%d", commit, file, line)
}

func (h *highlight) link(base, head string) {
	h.Before, h.After = stepLink(base, h.Script, h.BeforeLine), stepLink(head, h.Script, h.AfterLine)
	if h.Before == h.After {
		h.Before = ""
	}
}

// An empty step is evidence of zero requests only when the trace belongs to this script.
func matchesRun(steps []*step, run []requestStep) bool {
	return len(run) > 0 && slices.EqualFunc(steps, run, func(s *step, r requestStep) bool {
		if s.Data.Title != r.Title || s.Data.Command != r.Command || s.Evidence[0].Location.Line != r.Line {
			return false
		}
		return !slices.ContainsFunc(r.Groups, func(g requestGroup) bool { return g.Method == "" || g.Operation == "" })
	})
}

func singleResource(plan map[string]string) (kind, action string) {
	if len(plan) == 1 {
		for addr, op := range plan {
			kind, _, ok := strings.Cut(addr, ".")
			if ok && strings.HasPrefix(kind, "aiven_") {
				return kind, op
			}
		}
	}
	return "", ""
}

func coverageAction(action string) bool {
	return action == "update" || action == "create" || action == "replace"
}

// Only example selection can look past one read-only drift check. The plan
// still counts as a step and still participates in the input comparison.
func (s scriptChange) newCoverage(old map[string]*step, run []requestStep) *coveragePair {
	for i, b := range s.After {
		if i == 0 || b.Data.Command != "apply" || old[b.ID] != nil {
			continue
		}
		a := s.After[i-1]
		if i > 1 && driftCheck(s.After[i-2].Data, a.Data, run[i-1]) {
			a = s.After[i-2]
		}
		_, action := singleResource(a.Data.Plan)
		if old[a.ID] != nil || a.Data.Command != "apply" || a.Data.ExpectsError == b.Data.ExpectsError ||
			!coverageAction(action) || !maps.Equal(a.Data.Plan, b.Data.Plan) {
			continue
		}
		if a.Data.ExpectsError {
			a, b = b, a
		}
		return &coveragePair{
			Script: s.File, Action: action,
			Success:   coverageStep{Title: a.Data.Title, Line: a.Evidence[0].Location.Line},
			Rejection: coverageStep{Title: b.Data.Title, Line: b.Evidence[0].Location.Line},
		}
	}
	return nil
}

func driftCheck(apply, plan *expectation, run requestStep) bool {
	if apply.Command != "apply" || apply.ExpectsError || plan.ExpectsError || plan.Fingerprints["console"] != fingerprint("$ terraform plan") {
		return false
	}
	config := plan.Fingerprints["config"]
	if config == "" || config != apply.Fingerprints["config"] || len(plan.Plan) != 1 || plan.Plan[""] != "no changes" {
		return false
	}
	return len(plan.Writes) == 0 && !slices.ContainsFunc(run.Groups, func(g requestGroup) bool { return !g.IsRead() })
}

func (c comparison) summarize(scripts []scriptChange, runs map[string]trace) *summary {
	var out summary
	totals := counts{}
	var focus counts
	type resourceCall struct {
		kind string
		call format.Call
	}
	writes := map[resourceCall]bool{}
	for _, s := range scripts {
		run := runs[s.File]
		left, right := len(run.Before) > 0, len(run.Steps) > 0
		if left && !right && len(s.After) > 0 && run.HeadIssue == "" {
			run.HeadIssue = "missing"
		}
		if run.BaseIssue != "" || run.HeadIssue != "" {
			out.Missing = append(out.Missing, gap{s.File, run.BaseIssue, run.HeadIssue})
		}

		old := map[string]*step{}
		for _, e := range s.Before {
			old[e.ID] = e
		}
		if right && out.Coverage == nil {
			out.Coverage = s.newCoverage(old, run.Steps)
		}
		for i, next := range s.After {
			same := i < s.Comparable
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
				// Only related, matched writes can supply a meaningful zero
				// for a step that made no such request.
				oldKind, _ := singleResource(prev.Data.Plan)
				if kind, _ := singleResource(next.Data.Plan); kind != "" && kind == oldKind {
					for call := range observed {
						if !call.IsRead() {
							writes[resourceCall{kind, call}] = true
						}
					}
				}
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
			// A following plan can establish whether the same change is
			// still outstanding. Preserve any other finding on that step.
			if i > 0 && same && h.Observed && prev.Data.Replan && next.Data.Replan &&
				!prev.Data.ExpectsError && !next.Data.ExpectsError && len(out.Highlights) > 0 {
				last := &out.Highlights[len(out.Highlights)-1]
				if last.Script == s.File && last.AfterLine == s.After[i-1].Evidence[0].Location.Line && last.attachPlan(h) {
					continue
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
		kind, _ := singleResource(out.Highlights[0].NewPlan)
		for call, d := range totals {
			d.StepBefore, d.StepAfter = focus[call].Before, focus[call].After
			d.Related = writes[resourceCall{kind, call}]
			totals[call] = d
		}
	}
	if out.Coverage != nil {
		out.Coverage.link(c.After.commit())
	}
	out.Requests = totals.rows()
	return &out
}

// A write deserves attention when it appears, disappears or takes more attempts.
func (d requestDelta) significantWrite() bool {
	return !d.Call.IsRead() && (d.After > d.Before || d.Before > 0 && d.After == 0)
}

type stepBreakdown struct {
	Key, Other []requestDelta
	State      *highlight
}

// Only a single matched finding has per-step counts for operations beyond
// the significant writes. Keep the remaining attempts separate from totals.
func (s summary) FocusedStep() *stepBreakdown {
	if !s.Focus || len(s.Highlights) != 1 || !s.Highlights[0].Observed || len(s.Requests) == 0 {
		return nil
	}
	var writes, absent, other, reads []requestDelta
	for _, d := range s.Requests {
		d.Before, d.After = d.StepBefore, d.StepAfter
		switch {
		case d.Before == 0 && d.After == 0:
			if d.Related && !d.Call.IsRead() {
				absent = append(absent, d)
			}
		case d.significantWrite():
			writes = append(writes, d)
		case d.Call.IsRead():
			reads = append(reads, d)
		default:
			other = append(other, d)
		}
	}
	key := slices.Concat(writes, absent)
	n := min(6, len(key))
	step := &stepBreakdown{Key: key[:n], Other: slices.Concat(key[n:], other, reads)}
	h := &s.Highlights[0]
	if len(h.Fields)+len(h.RemovedFields) > 0 && (h.Command != "" || h.Plan() != "" || len(writes) > 0) {
		step.State = h
	}
	return step
}

// For fully traced additions the API table already has the coverage count.
func (s summary) ShowAdded() bool {
	return s.Added > 0 && (s.Matched == 0 || s.TracedNew < s.Added || len(s.Requests) == 0)
}

// Only collapse a plain re-plan of the single resource in the original plan.
// The full step, including any requests, stays in the detailed report.
func (h *highlight) attachPlan(plan highlight) bool {
	if !h.Observed || h.Command != "apply" || len(h.OldPlan) != 1 || !maps.Equal(h.OldPlan, h.NewPlan) ||
		len(plan.Requests)+len(plan.AddedWrites)+len(plan.RemovedWrites)+len(plan.Fields)+len(plan.RemovedFields) != 0 {
		return false
	}
	for addr := range h.OldPlan {
		action := func(p map[string]string) string {
			if addr == "" || len(p) != 1 {
				return ""
			}
			if p[""] == "no changes" {
				return p[""]
			}
			return p[addr]
		}
		before, after := action(plan.OldPlan), action(plan.NewPlan)
		if before != "" && after != "" {
			h.NextBefore, h.NextAfter = before, after
			return true
		}
	}
	return false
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

func (h highlight) Plan() string {
	if h.NextAfter != "" {
		for _, action := range h.OldPlan {
			if action == "update" {
				return "Both versions plan an in-place update."
			}
		}
	}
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
		if d.significantWrite() {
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
			return "Earlier plan · " + cell(describePlan(a))
		}
		if resultChanged && len(b) > 0 {
			return "Current plan · " + cell(describePlan(b))
		}
		return ""
	}
	if maps.Equal(a, b) {
		if resultChanged && len(a) == 1 {
			for _, action := range a {
				return "Both plans show " + cell(action) + "."
			}
		}
		return ""
	}
	if a[""] != "" && b[""] != "" {
		return cell(a[""]) + " → **" + cell(b[""]) + "**"
	}
	var changes []string
	for _, name := range sortedNames(a, b) {
		left, right := cmp.Or(a[name], a[""], "—"), cmp.Or(b[name], b[""], "—")
		if left != right {
			changes = append(changes, cell(name)+" · "+cell(left)+" → **"+cell(right)+"**")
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

func sortedNames[V any](a, b map[string]V) []string {
	names := make(map[string]V, len(a)+len(b))
	maps.Copy(names, a)
	maps.Copy(names, b)
	delete(names, "")
	return slices.Sorted(maps.Keys(names))
}
