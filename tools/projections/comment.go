package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/aiven/terraform-provider-aiven/internal/acctest/script/format"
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
	stepTitle        = regexp.MustCompile(`^[\pL\pN](?:[\pL\pN _,'-]|\.[0-9]){0,119}$`)
	fieldName        = regexp.MustCompile(`^[a-z][a-z0-9_]*(?:\.[0-9]+\.[a-z][a-z0-9_]*)*$`)
	operationID      = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]{0,127}$`)
	planAction       = regexp.MustCompile(`^(?:no changes|(?:[0-9]{1,6} to )?(?:create|read|update|delete|replace|output))$`)
)

// Read just the data member, never extract the archive to the runner.
func reviewJSON(r io.Reader) ([]byte, error) {
	const maxArchive, maxJSON = 2 << 20, 64 << 10
	b, err := io.ReadAll(io.LimitReader(r, maxArchive+1))
	if err != nil || len(b) > maxArchive {
		return nil, errInvalidReview
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil || len(z.File) > 2 {
		return nil, errInvalidReview
	}
	f, err := z.Open("terraform-review.json")
	if err != nil {
		return nil, errInvalidReview
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxJSON+1))
	if err != nil || len(data) > maxJSON || !json.Valid(data) {
		return nil, errInvalidReview
	}
	return data, nil
}

func renderComment(r io.Reader, w io.Writer, base, head string) error {
	b, err := reviewJSON(r)
	if err != nil {
		return err
	}
	var d reviewData
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if dec.Decode(&d) != nil || d.Version != 1 || !commitID.MatchString(base) || !commitID.MatchString(head) ||
		d.Base != base || d.Head != head {
		return errInvalidReview
	}
	if d.Summary == nil {
		return nil
	}
	if !d.Summary.prepareComment(base, head) {
		return errInvalidReview
	}
	var out strings.Builder
	if err := markdown.ExecuteTemplate(&out, "findings", d.Summary); err != nil || out.Len() > 12000 {
		return errInvalidReview
	}
	_, err = io.WriteString(w, strings.TrimSpace(out.String()))
	return err
}

func validCounts(ns ...int) bool {
	return !slices.ContainsFunc(ns, func(n int) bool { return n < 0 || n > 1_000_000 })
}

func validCalls(rows []requestDelta) bool {
	for _, d := range rows {
		switch d.Call.Method {
		case "GET", "HEAD", "POST", "PUT", "PATCH", "DELETE":
		default:
			return false
		}
		if !operationID.MatchString(d.Call.Operation) || !validCounts(d.Before, d.After, d.Added, d.StepBefore, d.StepAfter) {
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
		!validCalls(s.Requests) || slices.ContainsFunc(s.Missing, func(f string) bool { return !validScript(f) }) {
		return false
	}
	labelRequests(s.Requests)
	labels := map[format.Call]string{}
	for _, d := range s.Requests {
		labels[d.Call] = d.Label
	}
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
		if !stepTitle.MatchString(h.Title) || !validScript(h.Script) || h.BeforeLine < 1 || h.AfterLine < 1 ||
			!validPlan(h.OldPlan) || !validPlan(h.NewPlan) || !validCalls(h.Requests) ||
			h.Observed && (h.DifferentInputs || h.CurrentOnly || s.Matched == 0) {
			return false
		}
		for _, name := range slices.Concat(h.Fields, h.RemovedFields) {
			if len(name) > 150 || !fieldName.MatchString(name) {
				return false
			}
		}
		for _, op := range slices.Concat(h.AddedWrites, h.RemovedWrites) {
			if !operationID.MatchString(op) {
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
