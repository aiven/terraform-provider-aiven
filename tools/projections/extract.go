// The extractor has no Terraform or provider dependencies. Projections runs it
// from the definition's revision for both sides of a comparison.
package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/aiven/terraform-provider-aiven/internal/acctest/script/format"
)

type request struct {
	Projection struct{ ID string }
	Repository struct {
		Root, Project string
		Files         struct{ File string }
	}
}

type extraction[T any] struct {
	ProtocolVersion int         `json:"protocolVersion"`
	Schema          string      `json:"schema"`
	Entities        []entity[T] `json:"entities"`
	Relationships   []edge      `json:"relationships"`
}

type entity[T any] struct {
	ID       string     `json:"id"`
	Kind     string     `json:"kind"`
	Label    string     `json:"label"`
	Data     *T         `json:"data,omitempty"`
	Evidence []evidence `json:"evidence,omitempty"`
}

type evidence struct {
	Kind     string    `json:"kind"`
	Source   string    `json:"source"`
	Location *location `json:"location,omitempty"`
}

type location struct {
	Line   int `json:"line"`
	Column int `json:"column"`
}

type edge struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	From string `json:"from"`
	To   string `json:"to"`
}

func (e *extraction[T]) link(kind, from, to string) {
	e.Relationships = append(e.Relationships, edge{kind + ":" + from + "->" + to, kind, from, to})
}

type expectation struct {
	Command      string            `json:"command"`
	Title        string            `json:"title,omitzero"`
	Plan         map[string]string `json:"plan,omitempty"`
	ExpectsError bool              `json:"expectsError,omitzero"`
	Signature    string            `json:"signature,omitzero"`
	StateChanges []string          `json:"stateChanges,omitzero"`
	Writes       map[string]int    `json:"writes,omitzero"`
	Fingerprints map[string]string `json:"fingerprints,omitzero"`
}

type step = entity[expectation]

// Keep IDs stable across renumbering. A literal "Check:2" must not collide
// with the second occurrence of "Check".
type occurrences map[string]int

func (seen occurrences) next(title string) string {
	seen[title]++
	id := url.QueryEscape(title)
	if seen[title] > 1 {
		id += ":" + strconv.Itoa(seen[title])
	}
	return id
}

func extract(r io.Reader, w io.Writer) error {
	var req request
	if err := json.NewDecoder(r).Decode(&req); err != nil {
		return err
	}
	// The manifest excludes ignored files and works for materialized revisions without .git.
	repo := req.Repository
	var paths []string
	if err := readJSON(repo.Files.File, &paths); err != nil {
		return fmt.Errorf("read revision manifest: %w", err)
	}
	out := extraction[expectation]{Schema: "graph/v0", Entities: []step{}, Relationships: []edge{}}
	if req.Projection.ID == "terraform-tests" {
		out.Schema = "api/v0"
	}
	for _, file := range paths {
		name, ok := strings.CutPrefix(file, repo.Project)
		name = strings.TrimPrefix(name, "/")
		if !ok || !strings.HasPrefix(name, "internal/plugin/") || path.Base(path.Dir(name)) != "testdata" || !strings.HasSuffix(name, ".md") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(repo.Root, filepath.FromSlash(file)))
		if err != nil {
			return err
		}
		if err := addScript(&out, name, string(b)); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return json.NewEncoder(w).Encode(out)
}

var (
	resourceTitle = regexp.MustCompile("^# `aiven_([a-z0-9_]+)`")
	callCount     = regexp.MustCompile(` \(([0-9]+) calls\)$`)
	stateField    = regexp.MustCompile(`^[ +-] (\w+(?:\.[\w-]+)*) =(?: |$)`)
	planAddress   = regexp.MustCompile(`^[\w.-]+(?:\[[0-9]+\][\w.-]*)*$`)
)

// Both revisions use the same script syntax. Resolving HCL diffs and running
// Terraform belong to the test runner.
func addScript(out *extraction[expectation], file, text string) error {
	_, steps, err := format.Parse(format.Lines(text))
	if err != nil {
		return err
	}
	stem := strings.TrimSuffix(path.Base(file), ".md")
	resource := path.Base(path.Dir(path.Dir(file)))
	if m := resourceTitle.FindStringSubmatch(text); m != nil {
		resource = m[1]
	}
	words := strings.Split(resource, "_")
	short := words[len(words)-1]
	pkg := strings.Join(slices.Compact([]string{words[0], short}), " ")
	flow := out.Schema == "graph/v0"
	if flow {
		out.Entities = append(out.Entities, step{
			ID: file, Kind: "module", Label: groupLabel(short, stem),
			Evidence: []evidence{{Kind: "file", Source: file}},
		})
	}
	seen := occurrences{}
	var previous string
	for i := range steps {
		parsed := &steps[i]
		title := parsed.Title
		id := file + "#" + seen.next(title)
		s := step{ID: id, Evidence: []evidence{{Kind: "file", Source: file, Location: &location{parsed.Line, 1}}}}
		if flow {
			// Kind groups steps by command. The graph renderer needs the command
			// in data as well to show the old and new values in a comparison.
			command := commandLabel(parsed)
			s.Kind, s.Label = command, title
			s.Data = &expectation{Command: command}
			out.link("contains", file, id)
			if previous != "" {
				out.link("next", previous, id)
			}
			previous = id
		} else {
			s.Kind, s.Label = "method", pkg+" / "+stem+" · "+title
			s.Data = summarize(parsed)
		}
		out.Entities = append(out.Entities, s)
	}
	return nil
}

// The architecture renderer puts each group heading on one line.
func groupLabel(resource, stem string) string {
	title := strings.ReplaceAll(stem, "_", " ")
	length := utf8.RuneCountInString(title)
	if utf8.RuneCountInString(resource)+length < 20 {
		return resource + "/" + title
	}
	if length <= 20 {
		return title
	}
	words := strings.Split(title, " ")
	for i, word := range words[:len(words)-1] {
		runes := []rune(word)
		words[i] = string(runes[:min(3, len(runes))]) + "."
	}
	return strings.Join(words, " ")
}

func commandLabel(s *format.Step) string {
	command := string(s.Verb)
	if s.Verb == format.API {
		return command + " " + s.Args[0]
	}
	if s.Provider != "" {
		return command + " @" + s.Provider
	}
	return command
}

// Detect value-only changes without copying HCL, payloads or state values into the report.
func fingerprint(text string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(text)))
}

func summarize(s *format.Step) *expectation {
	e := &expectation{
		Title: s.Title, Command: commandLabel(s), Writes: map[string]int{}, Plan: map[string]string{},
		Fingerprints: map[string]string{"console": fingerprint(s.Command)},
	}
	if block := s.ConfigBlock; block.Kind != "" {
		e.Fingerprints[block.Kind] = fingerprint(strings.Join(block.Lines, "\n"))
	}
	if s.Output != nil {
		e.Fingerprints[format.OutputFence] = fingerprint(strings.Join(s.Output, "\n"))
	}
	var actions, checks []string
	counts := map[string]int{}
	fields := map[string]bool{}
	var multiline string
	inState, writes := false, 0
	for _, row := range s.Output {
		key, value, _ := strings.Cut(row, " ")
		if strings.HasSuffix(key, ":") {
			inState = key == "state:" && !strings.HasPrefix(value, "terraform_data.")
			multiline = ""
		}
		switch key {
		case "plan:":
			sign, rest, _ := strings.Cut(value, " ")
			if slices.Contains([]string{"+", "-", "~", "-/+", "<="}, sign) {
				action, address, _ := strings.Cut(rest, " ")
				value = action
				// for_each keys may contain user values. Keep those actions in the aggregate only.
				if planAddress.MatchString(address) {
					e.Plan[address] = action
				}
			} else if value == "no changes" || s.Summary {
				e.Plan[""] = value
			}
			if counts[value] == 0 {
				actions = append(actions, value)
			}
			counts[value]++
		case "api:":
			op, _, _ := strings.Cut(value, " ")
			n := 1
			if m := callCount.FindStringSubmatch(value); m != nil {
				n, _ = strconv.Atoi(m[1])
			}
			e.Writes[op] += n
			writes += n
		case "error:":
			e.ExpectsError = true
			checks = append(checks, "reject · "+value)
		case "import:":
			checks = append(checks, "imported state")
		case "", "+", "-":
			if !inState {
				continue
			}
			// A multiline value can change under an unchanged "  field =" header.
			if m := stateField.FindStringSubmatch(row); m != nil {
				multiline = ""
				if key != "" {
					fields[m[1]] = true
				} else if strings.HasSuffix(row, " =") {
					multiline = m[1]
				}
			} else if key != "" && multiline != "" {
				fields[multiline] = true
			}
		}
	}
	e.StateChanges = slices.Sorted(maps.Keys(fields))
	if e.StateChanges == nil {
		e.StateChanges = []string{}
	}
	parts := []string{e.Command}
	for _, action := range actions {
		count := counts[action]
		if action == "no changes" && len(e.StateChanges) > 0 {
			action = "plan unchanged"
		}
		parts = append(parts, repeated(action, count))
	}
	parts = append(parts, checks...)
	parts = append(parts, e.StateChanges...)
	if writes == 1 {
		parts = append(parts, "1 write")
	} else if writes > 1 {
		parts = append(parts, fmt.Sprintf("%d writes", writes))
	}
	e.Signature = strings.Join(parts, " · ")
	return e
}

func repeated(text string, n int) string {
	if n > 1 {
		return fmt.Sprintf("%s ×%d", text, n)
	}
	return text
}
