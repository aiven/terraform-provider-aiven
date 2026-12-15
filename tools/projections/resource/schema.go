// Copyright (c) 2026 Aiven, Helsinki, Finland. https://aiven.io/

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/aiven/terraform-provider-aiven/tools/projections/internal/schema"
)

// Keep the probes independent of the script runs. A docs-only PR may have
// no scripts at all, and multiple resources can share one provider build.
func reviewSchemas(a, b revision, inventory, out string) error {
	list, err := os.ReadFile(inventory)
	if err != nil {
		return err
	}
	resources := strings.Fields(string(list))
	if len(resources) == 0 {
		return fmt.Errorf("empty resource inventory")
	}
	for _, name := range resources {
		if !resourceType.MatchString(name) {
			return fmt.Errorf("invalid resource inventory")
		}
	}
	for _, r := range []*revision{&a, &b} {
		r.resource = resources[0]
		if err := r.loadProvider(); err != nil {
			return fmt.Errorf("cannot load %s provider schema", r.sha[:8])
		}
	}
	totals := schema.Summary{Version: 1, Base: a.sha, Head: b.sha, Resources: len(resources)}
	reports := make([]report, 0, len(resources))
	for _, name := range resources {
		a.resource, b.resource = name, name
		reports = append(reports, compareSchema(a, b, &totals))
	}
	if !totals.Valid(a.sha, b.sha) {
		return fmt.Errorf("invalid schema comparison")
	}
	if err := os.MkdirAll(out, 0o700); err != nil {
		return err
	}
	if err := renderPage(filepath.Join(out, "terraform-schema.html"), reports); err != nil {
		return err
	}
	data, err := json.Marshal(totals)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "terraform-schema.json"), data, 0o600); err != nil {
		return err
	}
	fmt.Println(totals.Markdown())
	return nil
}

func compareSchema(a, b revision, totals *schema.Summary) report {
	p := report{SchemaOnly: true, Resource: a.resource, Base: a.sha[:8], Head: b.sha[:8]}
	p.Editor.Title = "Provider schema"
	before, after := a.provider.ResourceSchemas[a.resource], b.provider.ResourceSchemas[b.resource]
	switch {
	case before != nil && after == nil:
		p.Editor.add(review, "Resource removed", "present", "absent", "The provider no longer exposes this resource.")
	case before == nil && after != nil:
		p.Editor.add(changed, "Resource added", "absent", "present", "There is no earlier resource to compare.")
	case before == nil || a.probe() != nil || b.probe() != nil:
		p.Editor.add(missing, "Resource comparison", "", "", "The resource must be available in both provider schemas.")
	default:
		p.examples(a, b)
		p.editor(a, b)
		if totals.Resources == 1 {
			totals.References = p.Examples.references
			totals.Accepted, totals.Rejected = p.Editor.accepted, p.Editor.rejected
		}
		if totals.Resources == 1 && a.completions != nil && b.completions != nil {
			for _, k := range keys(a.block().Attributes, b.block().Attributes) {
				_, old := a.completions[k]
				_, next := b.completions[k]
				if !old && next {
					totals.Suggests = append(totals.Suggests, k)
				} else if old && !next {
					totals.NoLongerSuggests = append(totals.NoLongerSuggests, k)
				}
			}
		}
		if totals.Resources == 1 && len(totals.Suggests)+len(totals.NoLongerSuggests) == 0 {
			totals.Fields = slices.Compact(p.Editor.fields)
		}
	}
	for _, s := range []*section{&p.Examples, &p.Editor} {
		for _, r := range s.Rows {
			switch r.Status {
			case same:
				continue
			case missing:
				totals.Missing++
				continue
			case failed:
				totals.Failed++
			case fixed:
				totals.Fixed++
			case review:
				totals.Review++
			}
			if s == &p.Examples {
				totals.Docs++
			} else {
				totals.Editor++
			}
		}
	}
	return p
}
