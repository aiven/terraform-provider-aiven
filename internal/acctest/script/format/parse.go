// Package format describes Markdown Terraform scripts and their local HTTP traces.
// The test runner and Projections share it without importing Terraform or the provider.
package format

import (
	"cmp"
	"fmt"
	"html"
	"regexp"
	"slices"
	"strings"
)

// Verb is what a step runs.
type Verb string

const (
	// Apply runs "terraform apply" and prints the plan, the API writes and the state.
	Apply Verb = "apply"
	// Plan runs "terraform plan" without applying and prints the plan.
	Plan Verb = "plan"
	// Import runs "terraform import" and prints the imported state.
	Import Verb = "import"
	// Destroy runs "terraform destroy", the last step of a script that applies, and prints
	// the API writes.
	Destroy Verb = "destroy"
	// API calls the API behind Terraform's back, before the next step.
	API Verb = "api"
)

// Step retains the source blocks for comparisons and rewriting expected output.
// Number is the position in the file, even when the heading needs renumbering.
type Step struct {
	Line, Number int
	Title        string

	Command                           string // As written, including the "$ " prompt.
	Verb                              Verb
	Args                              []string
	Env                               []string // NAME=VALUE
	Provider                          string
	Summary, ExpectChanges, FullState bool

	ConfigBlock               Block
	Output                    []string
	OutputAt                  []int    // The script line for each output line, including folded bodies.
	BeforeOutput, AfterOutput []string // Preserved when the runner updates the script.
}

// Block holds the optional hcl or diff fence.
type Block struct {
	Kind  string
	Lines []string
}

type fence struct {
	Block
	start, end int // The lines of the opening and closing fences in the section.
}

const (
	// OutputFence marks the expected output block in a script.
	OutputFence = "diff output"
	jsonFence   = "json"
	// collapsed ends an API write whose body prints in a collapsed block after the output.
	collapsed  = " {…}"
	detailsEnd = "</details>"
)

var (
	heading   = regexp.MustCompile(`^## [0-9]+\. (.+)$`)
	envAssign = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*=`)
	details   = regexp.MustCompile(`^(<details><summary>.*</summary>|</details>)$`)
)

// Lines normalizes line endings while preserving blank lines within a script.
func Lines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// Parse reads step headings, blocks and commands. Use ConfigHistory to resolve
// the config of each step in execution order.
func Parse(lines []string) ([]string, []Step, error) {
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
	steps := make([]Step, len(heads)-1)
	for i := range steps {
		start := heads[i]
		s := &steps[i]
		s.Line, s.Number, s.Title = start+1, i+1, heading.FindStringSubmatch(lines[start])[1]
		if err := s.parse(lines[start:heads[i+1]]); err != nil {
			return nil, nil, err
		}
	}
	return preamble, steps, nil
}

func (s *Step) parse(section []string) error {
	var fences []fence
	for j := 1; j < len(section); j++ {
		l := section[j]
		if !strings.HasPrefix(l, "```") {
			if strings.HasPrefix(l, "#") {
				return s.Errorf(`line %d: a heading inside the step, want "## N. Title"`, s.Line+j)
			}
			if l == "" || len(fences) == 0 {
				continue
			}
			// The details lines wrap the json blocks after the output.
			info := fences[len(fences)-1].Kind
			if details.MatchString(l) && (info == OutputFence || info == jsonFence) {
				continue
			}
			return s.Errorf("line %d: text after the command, put it before", s.Line+j)
		}
		f := fence{start: j}
		f.Kind = strings.TrimSpace(strings.TrimPrefix(l, "```"))
		j++
		for j < len(section) && strings.TrimRight(section[j], " ") != "```" {
			j++
		}
		if j == len(section) {
			return s.Errorf("line %d: no ``` ends the block", s.Line+f.start)
		}
		f.end = j
		f.Lines = section[f.start+1 : f.end]
		fences = append(fences, f)
	}
	if len(fences) == 0 || fences[0].Kind != "console" || len(fences[0].Lines) != 1 || !strings.HasPrefix(fences[0].Lines[0], "$ ") {
		return s.Errorf(`want a console block with one "$ " command`)
	}
	rest := fences[1:]
	if len(rest) > 0 && (rest[0].Kind == "hcl" || rest[0].Kind == "diff") {
		s.ConfigBlock, rest = rest[0].Block, rest[1:]
	}
	out := fences[len(fences)-1]
	s.BeforeOutput, s.AfterOutput = section[:out.end+1], section[out.end+1:]
	if len(rest) > 0 && rest[0].Kind == OutputFence {
		out, rest = rest[0], rest[1:]
		if len(out.Lines) == 0 {
			return s.Errorf("an empty output block, remove it")
		}
		s.BeforeOutput = section[:out.start]
		for len(s.BeforeOutput) > 1 && s.BeforeOutput[len(s.BeforeOutput)-1] == "" {
			s.BeforeOutput = s.BeforeOutput[:len(s.BeforeOutput)-1]
		}
		var bodies []fence
		for len(rest) > 0 && rest[0].Kind == jsonFence {
			bodies, rest = append(bodies, rest[0]), rest[1:]
		}
		var err error
		if s.Output, s.OutputAt, err = unfold(out, bodies, s.Line); err != nil {
			return s.Errorf("%w", err)
		}
		s.AfterOutput = section[out.end+1:]
		if len(bodies) > 0 {
			s.AfterOutput = section[bodies[len(bodies)-1].end+1:]
			i := slices.Index(s.AfterOutput, detailsEnd)
			if i < 0 {
				return s.Errorf("no %s after the last json block", detailsEnd)
			}
			s.AfterOutput = s.AfterOutput[i+1:]
		}
	}
	if len(rest) > 0 {
		return s.Errorf(`unexpected %q block: want console, then hcl or diff, then "diff output"`, rest[0].Kind)
	}

	s.Command = fences[0].Lines[0]
	command := strings.TrimPrefix(s.Command, "$ ")
	for {
		word, rest, _ := strings.Cut(command, " ")
		if !envAssign.MatchString(word) {
			break
		}
		s.Env = append(s.Env, word)
		command = strings.TrimLeft(rest, " ")
	}
	if strings.HasPrefix(command, "api ") {
		if len(s.Env) > 0 {
			return s.Errorf("takes no environment variables")
		}
		if err := s.setAPI(command); err != nil {
			return s.Errorf("%w", err)
		}
		if s.ConfigBlock.Kind != "" || s.Output != nil {
			return s.Errorf("takes no config and prints nothing, the next step shows its effect")
		}
		return nil
	}
	if err := s.setCommand(strings.Fields(command)); err != nil {
		return s.Errorf("%w", err)
	}
	return nil
}

// Errorf returns an error at the step's heading, e.g. `12: step 2 "Increase partitions": ...`.
func (s *Step) Errorf(format string, args ...any) error {
	return fmt.Errorf("%d: step %d %q: %w", s.Line, s.Number, s.Title, fmt.Errorf(format, args...))
}

// ErrorLines returns the expected Terraform diagnostic, if any.
func (s *Step) ErrorLines() []string {
	i := slices.IndexFunc(s.Output, func(l string) bool { return strings.HasPrefix(l, "error: ") })
	if i < 0 {
		return nil
	}
	return s.Output[i:]
}

// ConfigHistory resolves both implicit configs and diffs against the last
// successful apply, or the most recent config before any apply succeeded.
type ConfigHistory struct {
	applied, last string
}

// Resolve advances the history by one step, before variable expansion.
func (h *ConfigHistory) Resolve(s *Step) (string, error) {
	if s.Verb == Destroy || s.Verb == API {
		return "", nil
	}
	config := cmp.Or(h.applied, h.last)
	switch body := s.ConfigBlock; body.Kind {
	case "hcl":
		config = strings.Join(body.Lines, "\n")
	case "diff":
		from, to, err := ApplyDiff(body.Lines)
		if err != nil {
			return "", s.Errorf("%w", err)
		}
		if from != config {
			return "", s.Errorf("the diff's old lines don't match the last config that applied")
		}
		config = to
	}
	if config == "" {
		return "", s.Errorf("no config to run, or an empty one: Terraform needs a line, e.g. a comment")
	}
	h.last = config
	if s.Verb == Apply && s.ErrorLines() == nil {
		h.applied = config
	}
	return config, nil
}

// setAPI sets an "api METHOD PATH [BODY]" command. The body is the rest of the line.
func (s *Step) setAPI(line string) error {
	parts := strings.SplitN(strings.TrimPrefix(line, "api "), " ", 3)
	if len(parts) < 2 || !strings.HasPrefix(parts[1], "/") {
		return fmt.Errorf(`want "api METHOD PATH [BODY]"`)
	}
	switch parts[0] {
	case "DELETE", "POST", "PUT", "PATCH":
	default:
		return fmt.Errorf("unknown method %q, want DELETE, POST, PUT or PATCH", parts[0])
	}
	s.Verb, s.Args = API, append(parts, "")[:3]
	return nil
}

func (s *Step) setCommand(words []string) error {
	if len(words) < 2 || words[0] != "terraform" {
		return fmt.Errorf(`unknown command, want "terraform ..." or "api METHOD PATH [BODY]"`)
	}
	s.Verb = Verb(words[1])

	for _, w := range words[2:] {
		switch {
		case strings.HasPrefix(w, "-provider="):
			s.Provider = strings.TrimPrefix(w, "-provider=")
		case w == "-summary":
			s.Summary = true
		case w == "-expect-changes" && s.Verb == Apply:
			s.ExpectChanges = true
		case w == "-state=full" && s.Verb == Apply:
			s.FullState = true
		case strings.HasPrefix(w, "-"):
			return fmt.Errorf("unknown flag %q", w)
		default:
			s.Args = append(s.Args, w)
		}
	}

	maxArgs := map[Verb]int{Apply: 0, Plan: 0, Import: 2, Destroy: 0}
	n, ok := maxArgs[s.Verb]
	switch {
	case !ok:
		return fmt.Errorf("unknown command %q", s.Verb)
	case len(s.Args) > n || s.Verb == Import && len(s.Args) == 0:
		return fmt.Errorf("takes at most %d arguments, got %d", n, len(s.Args))
	case s.Verb == Destroy && (s.ConfigBlock.Kind != "" || s.Provider != "" || len(s.Env) > 0):
		return fmt.Errorf("takes no config, provider or environment variables")
	case s.Provider != "" && s.Verb == Import:
		return fmt.Errorf("takes no provider")
	}
	return nil
}

// Fold renders an output block. A write's indented body, from "  {" to "  }", moves to a
// collapsed json block after it, and the write ends with "{…}".
func Fold(out []string) []string {
	block := []string{"", "```" + OutputFence}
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

// unfold reverses Fold: it puts each json block under the write that ends with "{…}". It
// returns the lines and their lines in the script, whose section starts at line.
func unfold(out fence, bodies []fence, line int) ([]string, []int, error) {
	lines, at := make([]string, 0, len(out.Lines)), make([]int, 0, len(out.Lines))
	for k, l := range out.Lines {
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
		for i, bl := range b.Lines {
			lines, at = append(lines, "  "+bl), append(at, line+b.start+1+i)
		}
	}
	if len(bodies) > 0 {
		return nil, nil, fmt.Errorf(`a json block without a write that ends with %q`, collapsed)
	}
	return lines, at, nil
}

// ApplyDiff returns the old and the new side of a diff with full context. A blank line is
// context.
func ApplyDiff(lines []string) (from, to string, err error) {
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
