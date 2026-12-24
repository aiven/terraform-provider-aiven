// Package schema is the data contract between the provider probes and the
// PR comment renderer. Only counters and schema identifiers cross that boundary.
package schema

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

type Summary struct {
	Version                        int
	Base, Head                     string
	Resources, Docs, Editor        int
	Failed, Review, Fixed, Missing int
	Suggests, NoLongerSuggests     []string
	Fields                         []string       `json:",omitempty"`
	Accepted, Rejected             []string       `json:",omitempty"`
	References                     []ReferenceFix `json:",omitempty"`
}

type ReferenceFix struct {
	Resource, Before, After string
}

var (
	argument   = regexp.MustCompile(`^[a-z][a-z0-9_]*(?:\.[a-z][a-z0-9_]*)*$`)
	identifier = regexp.MustCompile(`^[a-z][a-z0-9_]{0,119}$`)
)

func (r ReferenceFix) Valid() bool {
	return r.Before != r.After && strings.HasPrefix(r.Resource, "aiven_") &&
		identifier.MatchString(r.Resource) && identifier.MatchString(r.Before) && identifier.MatchString(r.After)
}

func (s Summary) Valid(base, head string) bool {
	if s.Version != 1 || s.Base != base || s.Head != head || s.Resources < 1 ||
		s.Failed+s.Review+s.Fixed > s.Docs+s.Editor {
		return false
	}
	for _, n := range []int{s.Resources, s.Docs, s.Editor, s.Failed, s.Review, s.Fixed, s.Missing} {
		if n < 0 || n > 1_000_000 {
			return false
		}
	}
	if len(s.References)+len(s.Rejected) > s.Fixed || len(s.References) > s.Docs ||
		len(s.References) > 0 && s.Resources != 1 ||
		slices.ContainsFunc(s.References, func(r ReferenceFix) bool { return !r.Valid() }) ||
		slices.ContainsFunc(s.Accepted, func(k string) bool { return !slices.Contains(s.Suggests, k) }) ||
		slices.ContainsFunc(s.Rejected, func(k string) bool { return !slices.Contains(s.NoLongerSuggests, k) }) {
		return false
	}
	names := slices.Concat(s.Suggests, s.NoLongerSuggests, s.Fields)
	return len(names) <= s.Editor+s.Missing && (len(names) == 0 || s.Resources == 1) &&
		!slices.ContainsFunc(names, func(k string) bool { return len(k) > 180 || !argument.MatchString(k) })
}

func (s Summary) Markdown() string {
	count := func(n int, noun string) string {
		if n != 1 {
			noun += "s"
		}
		return fmt.Sprintf("%d %s", n, noun)
	}
	var b strings.Builder
	b.WriteString("**Schema & docs**")
	if s.Resources > 1 {
		fmt.Fprintf(&b, " · %s", count(s.Resources, "resource"))
	}
	if s.Docs > 0 && len(s.References) == 0 {
		fmt.Fprintf(&b, " · %s in examples and docs", count(s.Docs, "change"))
	}
	if s.Editor > 0 && len(s.Suggests)+len(s.NoLongerSuggests) == 0 {
		fmt.Fprintf(&b, " · %s in schema and editor", count(s.Editor, "change"))
	}
	unlisted := s.Fixed - len(s.Rejected) - min(3, len(s.References))
	for _, item := range []struct {
		n    int
		text string
	}{{s.Failed, "failed"}, {s.Review, "to review"}, {unlisted, "fixed"}, {s.Missing, "unverified"}} {
		if item.n != 0 {
			fmt.Fprintf(&b, " · %d %s", item.n, item.text)
		}
	}
	b.WriteString("\n")
	other := func(names, explained []string) []string {
		return slices.DeleteFunc(slices.Clone(names), func(k string) bool { return slices.Contains(explained, k) })
	}
	for _, item := range []struct {
		keys []string
		text string
	}{
		{s.Accepted, "Now suggested by the editor and accepted by `terraform validate` ·"},
		{s.Rejected, "Removed from editor suggestions (both versions rejected this input) ·"},
		{other(s.Suggests, s.Accepted), "Editor now suggests"},
		{other(s.NoLongerSuggests, s.Rejected), "Editor no longer suggests"},
		{s.Fields, "Schema or help changed for"},
	} {
		if n := len(item.keys); n != 0 {
			fmt.Fprintf(&b, "\n- %s `%s`", item.text, strings.Join(item.keys[:min(3, n)], "`, `"))
			if n > 3 {
				fmt.Fprintf(&b, " and %d more", n-3)
			}
		}
	}
	for _, r := range s.References[:min(3, len(s.References))] {
		fmt.Fprintf(&b, "\n- Fixed example reference on `%s` · ~~`%s`~~ → **`%s`**", r.Resource, r.Before, r.After)
	}
	return b.String()
}
