package main

import (
	"archive/zip"
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"io"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/aiven/terraform-provider-aiven/internal/acctest/script/format"
	"github.com/aiven/terraform-provider-aiven/tools/projections/internal/schema"
)

// The PR job provides observations, never a comment body. The publisher supplies
// the expected revisions and its own copy of the summary template.
type reviewData struct {
	Version    int
	Base, Head string
	Summary    *summary
}

var (
	errInvalidReview = errors.New("invalid or stale Terraform script review")
	fieldName        = regexp.MustCompile(`^` + attributePath + `$`)
	planAction       = regexp.MustCompile(`^(?:no changes|(?:[0-9]{1,6} to )?(?:create|read|update|delete|replace|output))$`)
)

// The two comparisons are independent. Never extract the archive or copy a
// Markdown body from the PR job. Either JSON member may be absent.
func readReview(r io.Reader, scripts *reviewData, resource *schema.Summary) error {
	const maxArchive = 2 << 20
	b, err := io.ReadAll(io.LimitReader(r, maxArchive+1))
	if err != nil || len(b) > maxArchive {
		return errInvalidReview
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil || len(z.File) > 3 {
		return errInvalidReview
	}
	seen := map[string]bool{}
	for _, file := range z.File {
		if seen[file.Name] {
			return errInvalidReview
		}
		seen[file.Name] = true
		switch file.Name {
		case "terraform-scripts.md":
			continue
		case "terraform-review.json":
			if !readMember(file, scripts) || scripts.Version != 1 {
				return errInvalidReview
			}
		case "terraform-schema.json":
			if !readMember(file, resource) || resource.Version != 1 {
				return errInvalidReview
			}
		default:
			return errInvalidReview
		}
	}
	if scripts.Version == 0 && resource.Version == 0 {
		return errInvalidReview
	}
	return nil
}

func readMember(file *zip.File, dest any) bool {
	const maxJSON = 64 << 10
	f, err := file.Open()
	if err != nil {
		return false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxJSON+1))
	if err != nil || len(data) > maxJSON || !json.Valid(data) {
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	return dec.Decode(dest) == nil
}

func renderComment(r io.Reader, w io.Writer, base, head string) error {
	var d reviewData
	var resource schema.Summary
	if !commitID.MatchString(base) || !commitID.MatchString(head) || readReview(r, &d, &resource) != nil ||
		d.Version != 0 && (d.Base != base || d.Head != head) ||
		resource.Version != 0 && !resource.Valid(base, head) {
		return errInvalidReview
	}
	var out strings.Builder
	if d.Summary != nil {
		if !d.Summary.prepareComment(base, head) || markdown.ExecuteTemplate(&out, "findings", d.Summary) != nil {
			return errInvalidReview
		}
	}
	if resource.Docs+resource.Editor > 0 {
		out.WriteString("\n\n")
		out.WriteString(resource.Markdown())
	}
	if out.Len() > 12000 {
		return errInvalidReview
	}
	_, err := io.WriteString(w, strings.TrimSpace(out.String()))
	return err
}

func validCounts(ns ...int) bool {
	return !slices.ContainsFunc(ns, func(n int) bool { return n < 0 || n > 1_000_000 })
}

func validCalls(rows []requestDelta) bool {
	for _, d := range rows {
		if !d.Call.Valid() || !validCounts(d.Before, d.After, d.Added, d.StepBefore, d.StepAfter) {
			return false
		}
	}
	return true
}

func validPlan(plan map[string]string) bool {
	for addr, actions := range plan {
		if len(addr) > 150 || addr != "" && !planAddress.MatchString(addr) {
			return false
		}
		for op := range strings.SplitSeq(actions, ", ") {
			if !planAction.MatchString(op) {
				return false
			}
		}
	}
	return true
}

func validScript(name string) bool {
	return len(name) <= 240 && path.Clean(name) == name && scriptFile.MatchString(name)
}

// Every string interpolated in the comment must be an identifier, a short
// heading or a known action. Links and request labels are rebuilt here.
func (s *summary) prepareComment(base, head string) bool {
	if !validCounts(s.Added, s.Removed, s.Matched, s.TracedNew, s.DifferentInputs) || s.TracedNew > s.Added ||
		!validCalls(s.Requests) {
		return false
	}
	for _, g := range s.Missing {
		allowed := []string{"", "missing", "incomplete", "skipped", "failed", "mismatched"}
		if !validScript(g.File) || !slices.Contains(allowed, g.Base) || !slices.Contains(allowed, g.Head) {
			return false
		}
	}
	if p := s.Coverage; p != nil {
		if !validScript(p.Script) || s.TracedNew < 2 || p.Success.Line == p.Rejection.Line || !coverageAction(p.Action) {
			return false
		}
		for _, step := range []coverageStep{p.Success, p.Rejection} {
			if step.Line < 1 || !format.ValidTitle(step.Title) {
				return false
			}
		}
		p.link(head)
	}
	labelRequests(s.Requests)
	labels := map[format.Call]string{}
	for _, d := range s.Requests {
		labels[d.Call] = d.Label
	}
	// Use the limited space in a PR for confirmed outcomes first. The job
	// summary still includes every changed step in execution order.
	slices.SortStableFunc(s.Highlights, func(a, b highlight) int {
		return cmp.Compare(a.priority(), b.priority())
	})
	const limit = 3
	if len(s.Highlights) > limit {
		s.Omitted = len(s.Highlights) - limit
		s.Highlights = s.Highlights[:limit]
	}
	for i := range s.Highlights {
		h := &s.Highlights[i]
		switch h.Command {
		case "", "apply", "plan", "import", "destroy", "api":
		default:
			return false
		}
		if !format.ValidTitle(h.Title) || !validScript(h.Script) || h.BeforeLine < 1 || h.AfterLine < 1 ||
			!validPlan(h.OldPlan) || !validPlan(h.NewPlan) || !validCalls(h.Requests) ||
			h.Observed && (h.DifferentInputs || h.CurrentOnly || s.Matched == 0) {
			return false
		}
		if (h.NextBefore != "" || h.NextAfter != "") &&
			(!h.Observed || h.Command != "apply" || s.Matched < 2 || !planAction.MatchString(h.NextBefore) || !planAction.MatchString(h.NextAfter)) {
			return false
		}
		for _, name := range slices.Concat(h.Fields, h.RemovedFields) {
			if len(name) > 150 || !fieldName.MatchString(name) {
				return false
			}
		}
		for _, op := range slices.Concat(h.AddedWrites, h.RemovedWrites) {
			if !format.ValidOperation(op) {
				return false
			}
		}
		for j, d := range h.Requests {
			label := labels[d.Call]
			if h.CurrentOnly {
				label = d.Call.Method + " " + d.Call.Operation
			} else if !h.Observed || label == "" {
				return false
			}
			h.Requests[j].Label = label
		}
		h.link(base, head)
	}
	return true
}

func (h highlight) priority() int {
	switch {
	case h.NextAfter != "":
		return 0
	case h.Observed && (h.Command != "" || h.Plan() != ""):
		return 1
	case h.Observed:
		return 2
	default:
		return 3
	}
}
