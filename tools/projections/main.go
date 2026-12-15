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

func projections(args ...string) error {
	cmd := exec.Command(cmp.Or(os.Getenv("PROJECTIONS_BIN"), "projections"), args...)
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func review() error {
	base := cmp.Or(os.Getenv("SCRIPT_BASE"), "HEAD")
	dir := os.Getenv("SCRIPT_HTML_DIR")
	traces, err := loadTraces(os.Getenv("SCRIPT_TRACE_DIR"), os.Getenv("SCRIPT_BASE_TRACE_DIR"))
	if err != nil {
		return err
	}
	work, err := os.MkdirTemp("", "terraform-script-review-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	input := filepath.Join(work, "comparison.json")
	if err := projections("compare", base, "--trust", "--definition-revision", "working-tree",
		"-p", "terraform-tests", "--output", input); err != nil {
		return err
	}
	var doc comparison
	if err := readJSON(input, &doc); err != nil {
		return err
	}
	report := doc.report(traces)
	if filename := os.Getenv("SCRIPT_REVIEW_DATA"); filename != "" {
		data, err := json.Marshal(reviewData{Version: 1, Base: doc.Before.commit(), Head: doc.After.commit(), Summary: report.Summary})
		if err != nil {
			return err
		}
		if err := os.WriteFile(filename, data, 0o600); err != nil {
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
	return renderReports(work, dir, doc, report.Runs)
}

func renderReports(work, dir string, doc comparison, traces []trace) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := renderHTML(work, "terraform-tests", filepath.Join(dir, "terraform-plans.html"),
		&doc.Before.Extraction, doc.After.Extraction); err != nil {
		return err
	}
	if len(traces) == 0 {
		return nil
	}
	var previous []trace
	for _, t := range traces {
		if len(t.Before) > 0 {
			previous = append(previous, trace{File: t.File, Steps: t.Before})
		}
	}
	var before *extraction[apiCall]
	if len(previous) > 0 {
		before = new(requestGraph(previous))
	}
	return renderHTML(work, "terraform-flow", filepath.Join(dir, "terraform-requests.html"), before, requestGraph(traces))
}

func (e extraction[T]) write(file string) error {
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	return os.WriteFile(file, data, 0o600)
}

func renderHTML[T any](work, projection, html string, before *extraction[T], after extraction[T]) error {
	head := filepath.Join(work, "head.json")
	if err := after.write(head); err != nil {
		return err
	}
	if before == nil {
		return projections("show", "-p", projection, "--from", head, "--html", html)
	}
	base := filepath.Join(work, "base.json")
	if err := before.write(base); err != nil {
		return err
	}
	return projections("compare", "-p", projection,
		"--before-extraction", base, "--after-extraction", head, "--html", html)
}
