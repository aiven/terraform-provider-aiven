package main

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/aiven/terraform-provider-aiven/internal/acctest/script/format"
)

// RunUnit records actual HTTP attempts. The API lines in Markdown omit GETs
// and are sorted, so they cannot supply the order for either diagram.
type trace struct {
	File          string
	Columns       []string
	Steps, Before []requestStep
}

type requestStep struct {
	Line, Total        int
	ID, Command, Title string
	Counts             []int
	Groups             []requestGroup
}

type requestGroup struct {
	format.Call
	Short    string
	Attempts int
}

func (g requestGroup) Caption() string {
	return repeated(strings.TrimSpace(g.Method+" "+g.Short), g.Attempts)
}

func loadTraces(dir, baseDir string) ([]trace, error) {
	if dir == "" && baseDir == "" {
		return nil, nil
	}
	// Keep the base run when the corresponding test was skipped on the head.
	before, err := readTraceDir(baseDir)
	if err != nil {
		return nil, err
	}
	after, err := readTraceDir(dir)
	if err != nil {
		return nil, err
	}
	traces := make([]trace, 0, len(after))
	for file, steps := range after {
		traces = append(traces, newTrace(file, steps, before[file]))
		delete(before, file)
	}
	for file, steps := range before {
		traces = append(traces, newTrace(file, nil, steps))
	}
	slices.SortFunc(traces, func(a, b trace) int { return cmp.Compare(a.File, b.File) })
	return traces, nil
}

func readTraceDir(dir string) (map[string][]format.TraceStep, error) {
	if dir == "" {
		return nil, nil
	}
	files := map[string][]format.TraceStep{}
	err := filepath.WalkDir(dir, func(file string, entry fs.DirEntry, err error) error {
		// RunUnit only creates the directory when it saves the first successful trace.
		if file == dir && entry == nil && errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil || !entry.Type().IsRegular() || !strings.HasSuffix(file, ".md.json") {
			return err
		}
		rel, err := filepath.Rel(dir, file)
		if err != nil {
			return err
		}
		var steps []format.TraceStep
		if err := readJSON(file, &steps); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		// RunUnit emits [] for a completed step with no requests. A missing
		// list of calls makes the trace incomplete, so do not report zeros.
		if !slices.ContainsFunc(steps, func(s format.TraceStep) bool { return s.Calls == nil }) {
			files[strings.TrimSuffix(filepath.ToSlash(rel), ".json")] = steps
		}
		return nil
	})
	return files, err
}

// Use the same column order and abbreviations for the table and both diagrams.
// Only adjacent attempts are grouped, so GET, PUT, GET stays in that order.
func newTrace(file string, steps, before []format.TraceStep) trace {
	t := trace{File: file}
	var calls []format.Call
	column := map[format.Call]int{}
	for _, s := range slices.Concat(steps, before) {
		for _, call := range s.Calls {
			if _, ok := column[call]; !ok {
				column[call] = len(calls)
				calls = append(calls, call)
			}
		}
	}
	prefix := operationPrefix(calls)
	for _, call := range calls {
		t.Columns = append(t.Columns, strings.TrimSpace(call.Method+" "+strings.TrimPrefix(call.Operation, prefix)))
	}
	t.Steps = groupRequests(steps, column, prefix)
	t.Before = groupRequests(before, column, prefix)
	return t
}

func groupRequests(steps []format.TraceStep, column map[format.Call]int, prefix string) []requestStep {
	seen := occurrences{}
	rows := make([]requestStep, 0, len(steps))
	for _, s := range steps {
		row := requestStep{
			ID: seen.next(s.Title), Line: s.Line, Command: string(s.Command), Title: s.Title,
			Total: len(s.Calls), Counts: make([]int, len(column)),
		}
		for _, call := range s.Calls {
			row.Counts[column[call]]++
			last := len(row.Groups) - 1
			if last >= 0 && row.Groups[last].Call == call {
				row.Groups[last].Attempts++
				continue
			}
			row.Groups = append(row.Groups, requestGroup{Call: call, Short: strings.TrimPrefix(call.Operation, prefix), Attempts: 1})
		}
		rows = append(rows, row)
	}
	return rows
}

func (s requestStep) sequence() string {
	calls := make([]string, 0, len(s.Groups))
	for _, g := range s.Groups {
		calls = append(calls, g.Caption())
	}
	return cmp.Or(strings.Join(calls, " → "), "No requests")
}

// Keep request order visible even when the totals are identical.
func (t trace) Changes() []stepChange {
	before := map[string]string{}
	for _, s := range t.Before {
		before[s.ID] = s.sequence()
	}
	var changes []stepChange
	for _, s := range t.Steps {
		prev := cmp.Or(before[s.ID], "—")
		if next := s.sequence(); prev != next {
			changes = append(changes, stepChange{s.Title, prev, next})
		}
		delete(before, s.ID)
	}
	for _, s := range t.Before {
		if prev, ok := before[s.ID]; ok {
			changes = append(changes, stepChange{s.Title, prev, "—"})
		}
	}
	return changes
}

// Keep the full names if abbreviating them would leave an empty label or "GET Get".
func operationPrefix(calls []format.Call) string {
	if len(calls) == 0 {
		return ""
	}
	prefix := calls[0].Operation
	for _, call := range calls[1:] {
		for !strings.HasPrefix(call.Operation, prefix) {
			prefix = prefix[:len(prefix)-1]
		}
	}
	for _, call := range calls {
		if call.Operation == prefix || strings.EqualFold(strings.TrimPrefix(call.Operation, prefix), call.Method) {
			return ""
		}
	}
	return prefix
}

type apiCall struct {
	Operation string `json:"operation,omitempty"`
	Attempts  int    `json:"attempts"`
}

func requestGraph(traces []trace) extraction[apiCall] {
	out := extraction[apiCall]{Schema: "graph/v0", Entities: []entity[apiCall]{}, Relationships: []edge{}}
	for _, t := range traces {
		for _, s := range t.Steps {
			group := t.File + "#" + s.ID
			title := strings.TrimSuffix(path.Base(t.File), ".md") + " · " + s.Command
			out.Entities = append(out.Entities, entity[apiCall]{ID: group, Kind: "module", Label: title})
			source := []evidence{{Kind: "file", Source: t.File, Location: &location{s.Line, 1}}}
			last := group + ":start"
			out.Entities = append(out.Entities, entity[apiCall]{
				ID: last, Kind: "local API", Label: s.Title, Evidence: source, Data: &apiCall{Attempts: s.Total},
			})
			out.link("contains", group, last)
			// A new PUT must not change the identity of every following GET.
			seen := occurrences{}
			for _, call := range s.Groups {
				id := group + ":call:" + seen.next(call.Method+" "+call.Operation)
				out.Entities = append(out.Entities, entity[apiCall]{
					ID: id, Kind: call.Method, Label: repeated(cmp.Or(call.Short, call.Method), call.Attempts),
					Data: &apiCall{call.Operation, call.Attempts}, Evidence: source,
				})
				out.link("contains", group, id)
				out.link("then", last, id)
				last = id
			}
		}
	}
	return out
}
