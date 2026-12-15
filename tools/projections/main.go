// Command projections supplies the file-only extractors and the script review task.
package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) == 2 {
		switch os.Args[1] {
		case "extract":
			return extract(os.Stdin, os.Stdout)
		case "review":
			return review()
		case "comment":
			return renderComment(os.Stdin, os.Stdout, os.Getenv("BASE_SHA"), os.Getenv("HEAD_SHA"))
		}
	}
	return fmt.Errorf("usage: projections extract|review|comment")
}

func readJSON(filename string, dest any) error {
	b, err := os.ReadFile(filename)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, dest)
}

func projections(args ...string) *exec.Cmd {
	cmd := exec.Command(cmp.Or(os.Getenv("PROJECTIONS_BIN"), "projections"), args...)
	// CLI diagnostics may contain checkout paths or input fragments.
	if os.Getenv("GITHUB_ACTIONS") != "true" {
		cmd.Stderr = os.Stderr
	}
	return cmd
}

func projectionJSON(dest any, args ...string) error {
	data, err := projections(append(args, "--json")...).Output()
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dest)
}

func review() error {
	base := cmp.Or(os.Getenv("SCRIPT_BASE"), "HEAD")
	dir := os.Getenv("SCRIPT_HTML_DIR")
	traces, err := loadTraces(os.Getenv("SCRIPT_TRACE_DIR"), os.Getenv("SCRIPT_BASE_TRACE_DIR"))
	if err != nil {
		return err
	}
	var doc comparison
	if err := projectionJSON(&doc, "compare", base, "--trust", "--definition-revision", "working-tree", "-p", "terraform-tests"); err != nil {
		return err
	}
	report := doc.report(traces)
	if filename := os.Getenv("SCRIPT_REVIEW_DATA"); filename != "" {
		data := reviewData{Version: 1, Base: doc.Before.commit(), Head: doc.After.commit(), Summary: report.Summary}
		if err := writeJSON(filename, data); err != nil {
			return err
		}
	}
	if err := report.render(os.Stdout, true); err != nil {
		return err
	}
	if filename := os.Getenv("SCRIPT_SUMMARY"); filename != "" {
		f, err := os.OpenFile(filename, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		if err := report.render(f, false); err != nil {
			_ = f.Close()
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
	}
	if dir == "" {
		return nil
	}
	work, err := os.MkdirTemp("", "terraform-script-review-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	return renderReports(work, dir, doc, report.Runs)
}

func renderReports(work, dir string, doc comparison, traces []trace) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := renderHTML(work, "terraform-tests", filepath.Join(dir, "terraform-plans.html"), doc,
		&doc.Before.Extraction, doc.After.Extraction); err != nil {
		return err
	}
	if len(traces) == 0 {
		return nil
	}
	previous, current := graphRuns(traces)
	var before *extraction[apiCall]
	if len(previous) > 0 {
		before = new(requestGraph(previous))
	}
	return renderHTML(work, "terraform-flow", filepath.Join(dir, "terraform-requests.html"), doc, before, requestGraph(current))
}

func writeJSON(file string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return os.WriteFile(file, data, 0o600)
}

// Projections labels raw inputs as the working tree, even on the base side.
// Let it digest the display data after we strip block fingerprints, then
// carry over the script inputs without changing the extraction or its digest.
func (e extraction[T]) save(file, projection string, rev revision) error {
	if err := writeJSON(file, e); err != nil {
		return err
	}
	var doc map[string]any
	if err := projectionJSON(&doc, "show", "-p", projection, "--from", file); err != nil {
		return err
	}
	source, ok := doc["provenance"].(map[string]any)
	if !ok {
		return fmt.Errorf("%s: saved extraction has no provenance", projection)
	}
	source["revision"] = rev.Provenance.Revision
	if rev.Provenance.Configuration != nil {
		source["configuration"] = rev.Provenance.Configuration
	}
	source["limitations"] = []string{"Derived from the script review for this revision using the working tree's projection definition."}
	return writeJSON(file, doc)
}

func renderHTML[T any](work, projection, html string, doc comparison, before *extraction[T], after extraction[T]) error {
	output := "--html"
	if os.Getenv("SCRIPT_PR_ARTIFACT") == "1" {
		// The same self-contained page opens in both the PR and the Actions run.
		output = "--pr-artifact"
	}
	head := filepath.Join(work, "head.json")
	if err := after.save(head, projection, doc.After); err != nil {
		return err
	}
	if before == nil {
		return projections("show", "-p", projection, "--from", head, output, html).Run()
	}
	base := filepath.Join(work, "base.json")
	if err := before.save(base, projection, doc.Before); err != nil {
		return err
	}
	return projections("compare", "-p", projection,
		"--before-extraction", base, "--after-extraction", head, output, html).Run()
}
