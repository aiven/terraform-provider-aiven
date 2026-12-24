package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/aiven/terraform-provider-aiven/internal/acctest/script/format"
	"github.com/aiven/terraform-provider-aiven/tools/projections/internal/pairing"
)

type step struct {
	format.Step
	calls []format.Call
}

type stepPair struct {
	old, new    step
	left, right string
}

func (r revision) load(pkg string) (map[string][]step, error) {
	root := filepath.Join(r.dir, "src")
	files, err := filepath.Glob(filepath.Join(root, pkg, "testdata", "*.md"))
	if err != nil {
		return nil, err
	}
	out := map[string][]step{}
	for _, name := range files {
		file := filepath.ToSlash(strings.TrimPrefix(name, root+string(filepath.Separator)))
		text, err := r.readSource(file)
		if err != nil {
			return nil, err
		}
		if !strings.Contains(text, `resource "`+r.resource+`"`) {
			continue
		}
		_, steps, err := format.Parse(format.Lines(text))
		if err != nil {
			return nil, fmt.Errorf("invalid script in %s", file)
		}
		data, err := os.ReadFile(filepath.Join(r.dir, "traces", file+".json"))
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		var run []format.TraceStep
		if err == nil {
			if err := json.Unmarshal(data, &run); err != nil {
				return nil, fmt.Errorf("decode trace for %s: %w", file, err)
			}
		}
		valid := slices.EqualFunc(steps, run, func(s format.Step, t format.TraceStep) bool {
			return s.Line == t.Line && s.Title == t.Title && s.Verb == t.Command && t.Calls != nil && t.Valid()
		})
		for i, src := range steps {
			if !format.ValidTitle(src.Title) {
				return nil, fmt.Errorf("use a plain step heading in %s at line %d", file, src.Line)
			}
			item := step{Step: src}
			if valid {
				item.calls = run[i].Calls
			}
			out[file] = append(out[file], item)
		}
	}
	return out, nil
}

func inputs(steps []step) []pairing.Step {
	var history format.ConfigHistory
	keys := make([]pairing.Step, len(steps))
	for i := range steps {
		s := &steps[i].Step
		config, err := history.Resolve(s)
		if err != nil {
			break
		}
		keys[i] = pairing.Step{Title: s.Title, Command: s.Command, Config: config}
	}
	return keys
}

func (p *report) scripts(a, b revision, pkg string) error {
	p.Behavior = section{Title: "Terraform behavior", Scope: "Commands and resolved configurations match through each compared step. Arrows show write attempts in trace order. Each revision has its own local API."}
	p.Writes = section{Title: "API writes · matched steps", Scope: "Attempts from HTTP traces. Top-level body fields and types from recorded 2xx writes. Counts include retries. Targets, headers and values are omitted."}
	p.Coverage = section{Title: "Unmatched steps", Scope: "Steps may have moved or been renamed. Their requests are excluded from the comparison."}
	before, err := a.load(pkg)
	if err != nil {
		return err
	}
	after, err := b.load(pkg)
	if err != nil {
		return err
	}
	var pairs []stepPair
	for _, file := range keys(before, after) {
		x, y := before[file], after[file]
		n := pairing.Prefix(inputs(x), inputs(y))
		for i := range n {
			left, right := a.source(file, x[i].Line), b.source(file, y[i].Line)
			if x[i].calls == nil || y[i].calls == nil {
				p.Coverage.add(missing, y[i].Title, "", "", "Missing or stale HTTP trace.")
			} else {
				pairs = append(pairs, stepPair{x[i], y[i], left, right})
			}
		}
		if n < len(x) {
			item := p.Coverage.add(missing, filepath.Base(file), fmt.Sprintf("%d steps", len(x)-n), fmt.Sprintf("%d steps", len(y)-n), "Unmatched steps. Inputs may differ or steps may have moved or been renamed.")
			item.Left = a.source(file, x[n].Line)
		} else if n < len(y) {
			p.additional(file, y[n:], b)
		}
	}
	p.Matched = len(pairs)
	if len(pairs) == 0 {
		p.Behavior.add(missing, "No matching steps", "", "", "Both revisions need the same script inputs and fresh traces.")
	}
	labels := operationLabels(pairs)
	addedFields := map[string]bool{}
	for _, pair := range pairs {
		p.compare(pair, labels, addedFields)
	}
	if len(addedFields) > 0 {
		p.Behavior.highlight("Added to recorded state · " + names(addedFields))
	}
	if p.Added > 0 {
		p.Coverage.highlight(fmt.Sprintf("%d steps only in Head", p.Added))
	}
	if p.RejectedWithoutHTTP > 0 {
		p.Coverage.highlight(fmt.Sprintf("%d expected errors with no HTTP", p.RejectedWithoutHTTP))
	}
	p.requestTotals(pairs, labels)
	return nil
}

// Shorten display names only. Compare the full method and operation ID.
func operationLabels(pairs []stepPair) map[string]string {
	ops := map[string]string{}
	var prefix string
	for _, pair := range pairs {
		for _, s := range []step{pair.old, pair.new} {
			for _, c := range s.calls {
				if c.IsRead() {
					continue
				}
				if len(ops) == 0 {
					prefix = c.Operation
				}
				for !strings.HasPrefix(c.Operation, prefix) {
					prefix = prefix[:len(prefix)-1]
				}
				ops[c.Method+" "+c.Operation] = c.Operation
			}
		}
	}
	for _, op := range ops {
		if prefix == op {
			prefix = ""
			break
		}
	}
	for k, op := range ops {
		method, _, _ := strings.Cut(k, " ")
		ops[k] = method + " " + strings.TrimPrefix(op, prefix)
	}
	return ops
}

func (p *report) additional(file string, steps []step, b revision) {
	results := make([]string, 0, len(steps))
	level := changed
	for _, s := range steps {
		label := fmt.Sprintf("%d calls", len(s.calls))
		if len(s.calls) == 1 {
			label = "1 call"
		}
		if s.calls != nil && len(s.calls) == 0 && s.outcome(p.Resource).rejected {
			p.RejectedWithoutHTTP++
		}
		if s.calls == nil {
			label = "trace missing"
			level = missing
		}
		if s.outcome(p.Resource).rejected {
			label = "expected error · " + label
		}
		results = append(results, s.Title+" · "+label)
	}
	p.Added += len(steps)
	item := p.Coverage.add(level, filepath.Base(file), "", fmt.Sprintf("%d steps only in Head", len(steps)), strings.Join(results, "\n"))
	item.Right = b.source(file, steps[0].Line)
}

type outcome struct {
	plan     string
	rejected bool
	values   map[string]string
	fields   map[string]bool
}

var (
	planChange = regexp.MustCompile(`^  ([a-z_]\w*): (.*?) -> (.*)$`)
	stateKey   = regexp.MustCompile(`^  ([a-z_]\w*) =`)
)

func (s step) outcome(resource string) outcome {
	r := outcome{values: map[string]string{}, fields: map[string]bool{}}
	var plan, state bool
	for _, line := range s.Output {
		k, v, _ := strings.Cut(line, " ")
		if strings.HasSuffix(k, ":") {
			plan = false
			state = false
		}
		switch k {
		case "error:":
			r.rejected = true
		case "plan:":
			parts := strings.Fields(v)
			if v == "no changes" {
				r.plan = v
			}
			if len(parts) == 3 && slices.Contains([]string{"create", "update", "replace", "delete", "read"}, parts[1]) &&
				strings.HasPrefix(parts[2], resource+".") {
				plan = true
				r.plan = strings.TrimPrefix(r.plan+", "+parts[1], ", ")
			}
		case "state:", "import:":
			state = strings.HasPrefix(v, resource+".") || strings.HasPrefix(v, resource+" ")
		}
		if plan {
			if m := planChange.FindStringSubmatch(line); m != nil {
				r.values[m[1]] = planValue(m[2]) + " → " + planValue(m[3])
			}
		}
		if state {
			if m := stateKey.FindStringSubmatch(line); m != nil {
				r.fields[m[1]] = true
			}
		}
	}
	return r
}

func planValue(value string) string {
	switch value {
	case "null", `""`:
		return value
	case "(known after apply)":
		return "unknown"
	default:
		return "set"
	}
}

func (p *report) compare(pair stepPair, labels map[string]string, addedFields map[string]bool) {
	old, next := pair.old, pair.new
	a, b := old.outcome(p.Resource), next.outcome(p.Resource)
	focus := a.rejected != b.rejected || a.plan != b.plan
	level, note := same, ""
	x, y := writeSummary(old.calls, labels), writeSummary(next.calls, labels)
	switch {
	case focus:
		level, note = review, "Check the new outcome."
		if a.plan == b.plan && b.plan != "" {
			note = "Both plans show " + a.plan + "."
		}
	case x != y:
		level = changed
	}
	result := func(o outcome, seq string) string {
		status := "success"
		if o.rejected {
			status = "expected error"
		}
		verb := cmp.Or(o.plan, string(old.Verb))
		if focus && a.plan == b.plan {
			verb = string(old.Verb)
		}
		return strings.TrimSpace(verb + " · " + status + "\n" + seq)
	}
	if focus {
		left, right := attempts(old.calls), attempts(next.calls)
		var absent []string
		bodies := accepted(next.Output)
		for k, label := range labels {
			if left[k]+right[k] == 0 {
				absent = append(absent, label)
			}
			if left[k] == 0 && right[k] > 0 && len(bodies[k]) == 1 && !bodies[k][0].partial && bodies[k][0].fields != "no body" {
				y = strings.Replace(y, label, label+" ("+bodies[k][0].fields+")", 1)
			}
		}
		if len(absent) == 1 {
			note += "\n" + absent[0] + " · 0 → 0"
		}
	}
	item := p.Behavior.add(level, next.Title, result(a, x), result(b, y), note)
	item.Left, item.Right = pair.left, pair.right
	for _, k := range keys(a.values, b.values) {
		l, r := a.values[k], b.values[k]
		if l != r {
			level := review
			if (l == "" || r == "") && strings.HasSuffix(l+r, " → unknown") {
				level = changed
			}
			item = p.Behavior.add(level, k+" · plan", cmp.Or(l, "not shown"), cmp.Or(r, "not shown"), next.Title+"\nValues in the plan.")
			item.Left, item.Right = pair.left, pair.right
		}
	}
	if len(a.fields) > 0 && len(b.fields) > 0 {
		for _, k := range keys(a.fields, b.fields) {
			if a.fields[k] == b.fields[k] {
				continue
			}
			level, before, after := changed, "absent", "present"
			if b.fields[k] {
				addedFields[k] = true
			}
			if !b.fields[k] {
				level, before, after = review, after, before
			}
			item = p.Behavior.add(level, "Recorded state · "+k, before, after, next.Title)
			item.Left, item.Right = pair.left, pair.right
		}
	}
	p.writes(pair, labels, focus)
}
