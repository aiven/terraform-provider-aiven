// Command resource compares provider resources in two locally built revisions.
// review.sh builds them separately. Only this working tree supplies the reviewer.
package main

import (
	"cmp"
	"fmt"
	"log"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	tfjson "github.com/hashicorp/terraform-json"

	"github.com/aiven/terraform-provider-aiven/tools/projections/internal/schema"
)

type revision struct {
	dir, sha, resource string
	provider           *tfjson.ProviderSchema
	completions        map[string]completion
}

var (
	resourceType = regexp.MustCompile(`^aiven_[a-z0-9_]{1,120}$`)
	commitSHA    = regexp.MustCompile(`^[a-f0-9]{40}$`)
)

func (r revision) source(path string, line int) string {
	if line < 1 {
		return ""
	}
	return fmt.Sprintf("https://github.com/aiven/terraform-provider-aiven/blob/%s/%s?plain=1#L%d", r.sha, path, line)
}

func keys[V any](a, b map[string]V) []string {
	keys := append(slices.Collect(maps.Keys(a)), slices.Collect(maps.Keys(b))...)
	slices.Sort(keys)
	return slices.Compact(keys)
}

func names[V any](m map[string]V) string {
	return strings.Join(slices.Sorted(maps.Keys(m)), ", ")
}

// A difference can be useful without implying a regression. Missing evidence
// must never count as a successful check.
const (
	failed  = "Failed"
	review  = "Review"
	missing = "Unverified"
	fixed   = "Fixed"
	changed = "Changed"
	same    = "Same"
)

type row struct {
	Status, Check, Before, After, Note string
	Left, Right                        string
}

type section struct {
	Title, Scope, Summary string
	Rows                  []row
	fields                []string // Compiled attribute paths, kept separate from display text.
	accepted, rejected    []string
	references            []schema.ReferenceFix
}

func (s *section) add(status, check, before, after, note string) *row {
	s.Rows = append(s.Rows, row{
		Status: status, Check: check, Before: cmp.Or(before, "—"), After: cmp.Or(after, "—"), Note: note,
	})
	return &s.Rows[len(s.Rows)-1]
}

func (s *section) highlight(fact string) {
	if s.Summary != "" {
		s.Summary += "  ·  "
	}
	s.Summary += fact
}

type report struct {
	Resource, Base, Head                            string
	Matched, Added, RejectedWithoutHTTP, SameBodies int
	Plans, Requests, SchemaOnly                     bool
	Behavior, Writes, Examples, Editor, Coverage    section
}

func (p report) Sections() []section {
	return []section{p.Behavior, p.Writes, p.Examples, p.Editor, p.Coverage}
}

func (p report) Verdict() string {
	verdict := "OK"
	for _, s := range p.Sections() {
		for _, r := range s.Rows {
			switch r.Status {
			case failed:
				return "Not OK"
			case review:
				verdict = review
			case missing:
				if verdict == "OK" {
					verdict = "Incomplete"
				}
			}
		}
	}
	if verdict == "OK" && !p.SchemaOnly && p.Matched == 0 {
		return "Incomplete"
	}
	return verdict
}

func main() {
	log.SetFlags(0)
	if len(os.Args) != 7 {
		log.Fatal("use task review-resource -- BASE HEAD RESOURCE PACKAGE_PATH")
	}
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(args []string) error {
	work, out, base, head, resource, pkg := args[0], args[1], args[2], args[3], args[4], args[5]
	a := revision{dir: filepath.Join(work, "before"), sha: base, resource: resource}
	b := revision{dir: filepath.Join(work, "after"), sha: head, resource: resource}
	if !commitSHA.MatchString(base) || !commitSHA.MatchString(head) {
		return fmt.Errorf("two full commit SHAs required")
	}
	if resource == "--schema" {
		return reviewSchemas(a, b, pkg, out)
	}
	if !resourceType.MatchString(resource) {
		return fmt.Errorf("invalid resource type")
	}
	p := report{Resource: resource, Base: base[:8], Head: head[:8]}
	_, err := os.Stat(filepath.Join(out, "terraform-plans.html"))
	p.Plans = err == nil
	_, err = os.Stat(filepath.Join(out, "terraform-requests.html"))
	p.Requests = err == nil
	for _, r := range []*revision{&a, &b} {
		if err := r.probe(); err != nil {
			return fmt.Errorf("%s: %w", r.sha[:8], err)
		}
	}
	if err := p.scripts(a, b, pkg); err != nil {
		return err
	}
	p.examples(a, b)
	p.editor(a, b)
	if err := p.render(out); err != nil {
		return err
	}
	fmt.Printf("%s · %d matched steps · %d steps only in Head\n", p.Verdict(), p.Matched, p.Added)
	return nil
}
