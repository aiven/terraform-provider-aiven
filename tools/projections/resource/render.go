package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

//go:embed review.html.tmpl
var page string

func rank(status string) int {
	return slices.Index([]string{failed, review, missing, fixed, changed, same}, status)
}

func (p report) Findings() []row {
	var rows []row
	for _, s := range p.Sections() {
		for _, r := range s.Rows {
			if rank(r.Status) <= rank(missing) {
				rows = append(rows, r)
			}
		}
	}
	slices.SortStableFunc(rows, func(a, b row) int { return rank(a.Status) - rank(b.Status) })
	return rows
}

func renderPage(file string, reports []report) error {
	for _, p := range reports {
		for _, s := range p.Sections() {
			slices.SortStableFunc(s.Rows, func(a, b row) int { return rank(a.Status) - rank(b.Status) })
		}
	}
	t, err := template.New("report").Funcs(template.FuncMap{"split": strings.Split}).Parse(page)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if err = t.Execute(&buf, reports); err != nil {
		return err
	}
	return os.WriteFile(file, buf.Bytes(), 0o600)
}

func (p report) render(out string) error {
	if err := renderPage(filepath.Join(out, "review.html"), []report{p}); err != nil {
		return err
	}
	// Other local views can consume the same rows without parsing Markdown.
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "review.json"), data, 0o600); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(out, "review.md"), []byte(p.markdown()), 0o600)
}

func markdownCell(s string) string {
	return strings.NewReplacer("\n", "<br>", "|", "&#124;", "[", "&#91;", "]", "&#93;", "`", "&#96;", "*", "&#42;").Replace(html.EscapeString(s))
}

func (p report) markdown() string {
	var buf strings.Builder
	fmt.Fprintf(&buf, "# %s · `%s`\n\n`%s → %s` · %d matched steps · %d steps only in Head · local fixtures\n\n", p.Verdict(), p.Resource, p.Base, p.Head, p.Matched, p.Added)
	table := func(rows []row) {
		buf.WriteString("| Check | Before | After | Evidence |\n|---|---|---|---|\n")
		for _, r := range rows {
			links := ""
			if r.Left != "" {
				links += " [Base](" + r.Left + ")"
			}
			if r.Right != "" {
				links += " [Head](" + r.Right + ")"
			}
			fmt.Fprintf(&buf, "| **%s** · %s | %s | %s | %s%s |\n", r.Status, markdownCell(r.Check), markdownCell(r.Before), markdownCell(r.After), markdownCell(r.Note), links)
		}
		buf.WriteString("\n")
	}
	if rows := p.Findings(); len(rows) > 0 {
		table(rows)
	}
	for _, s := range p.Sections() {
		if len(s.Rows) == 0 {
			continue
		}
		label := s.Title
		if s.Summary != "" {
			label += " · " + s.Summary
		}
		fmt.Fprintf(&buf, "<details><summary>%s</summary>\n\n%s\n\n", markdownCell(label), s.Scope)
		table(s.Rows)
		buf.WriteString("</details>\n\n")
	}
	return buf.String()
}
