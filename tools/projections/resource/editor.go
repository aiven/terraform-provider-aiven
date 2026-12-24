package main

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/zclconf/go-cty/cty"
)

func (c completion) description() string {
	var text string
	if json.Unmarshal(c.Documentation, &text) != nil {
		var doc struct{ Value string }
		if json.Unmarshal(c.Documentation, &doc) != nil {
			return ""
		}
		text = doc.Value
	}
	return strings.Join(strings.Fields(text), " ")
}

// Constraints often appear at the end of otherwise identical help text.
func changedHelp(a, b completion) (string, string) {
	left, right := strings.Split(a.description(), ". "), strings.Split(b.description(), ". ")
	for len(left) > 0 && len(right) > 0 && left[0] == right[0] {
		left, right = left[1:], right[1:]
	}
	for len(left) > 0 && len(right) > 0 && left[len(left)-1] == right[len(right)-1] {
		left, right = left[:len(left)-1], right[:len(right)-1]
	}
	return strings.Join(left, ". "), strings.Join(right, ". ")
}

// Length constraints can be reported precisely without copying arbitrary
// help text, URLs, defaults or snippets from the provider.
var lengthRule = regexp.MustCompile(`^(?:(Maximum|Minimum) length: ([0-9]{1,9})|Length must be between ([0-9]{1,9}) and ([0-9]{1,9}))\.?$`)

// Plaintext completions can drop punctuation inside Markdown code spans.
// Flag that difference without copying the help text or example literals.
func (c completion) helpSummary(fragment string, attr *tfjson.SchemaAttribute) string {
	if fragment == "" {
		return "—"
	}
	if m := lengthRule.FindStringSubmatch(fragment); m != nil {
		if m[1] != "" {
			return m[1] + " length " + m[2]
		}
		return "Length " + m[3] + " to " + m[4]
	}
	if attr == nil {
		return textSize(fragment)
	}
	doc := c.description()
	parts := strings.Split(attr.Description, "`")
	for i := 1; i+1 < len(parts); i += 2 {
		if !strings.Contains(doc, parts[i]) {
			return textSize(fragment) + " · editor differs from schema code"
		}
	}
	return textSize(fragment)
}

func suggestion(available bool) string {
	if available {
		return "suggested"
	}
	return "not suggested"
}

func (r revision) block() *tfjson.SchemaBlock {
	return r.provider.ResourceSchemas[r.resource].Block
}

func (r revision) command(ctx context.Context, program string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Dir = filepath.Join(r.dir, "probe")
	// No dev overrides, user credentials or shared provider cache.
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + filepath.Join(r.dir, "home"),
		"CHECKPOINT_DISABLE=1", "TF_IN_AUTOMATION=1", "TF_CLI_CONFIG_FILE=" + filepath.Join(r.dir, "local.tfrc"),
		"HTTPS_PROXY=http://127.0.0.1:1", "HTTP_PROXY=http://127.0.0.1:1",
	}
	return cmd
}

func (r revision) terraform(args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return r.command(ctx, "terraform", args...).Output()
}

func (r revision) module(fields []string) (string, error) {
	var src strings.Builder
	fmt.Fprintf(&src, `terraform {
  required_providers {
    aiven = { source = "aiven/aiven", version = "0.0.1" }
  }
}

variable "input" {}
resource %q "example" {
`, r.resource)
	for _, k := range fields {
		fmt.Fprintf(&src, "  %s = var.input\n", k)
	}
	src.WriteString("  \n}\n")
	return src.String(), os.WriteFile(filepath.Join(r.dir, "probe", "main.tf"), []byte(src.String()), 0o600)
}

// Initialize Terraform and read the complete schema once per revision, even
// when several resources changed. No provider configuration is supplied.
func (r *revision) loadProvider() error {
	if _, err := r.module(nil); err != nil {
		return err
	}
	if _, err := r.terraform("init", "-backend=false", "-get=false", "-input=false", "-no-color"); err != nil {
		return fmt.Errorf("init via local mirror: %w", err)
	}
	data, err := r.terraform("providers", "schema", "-json")
	if err != nil {
		return fmt.Errorf("read provider schema: %w", err)
	}
	var schemas tfjson.ProviderSchemas
	if err := json.Unmarshal(data, &schemas); err != nil {
		return err
	}
	r.provider = schemas.Schemas["registry.terraform.io/aiven/aiven"]
	if r.provider == nil {
		return fmt.Errorf("missing Aiven provider schema")
	}
	return nil
}

func (r *revision) probe() error {
	if r.provider == nil {
		if err := r.loadProvider(); err != nil {
			return err
		}
	}
	if r.provider.ResourceSchemas[r.resource] == nil || r.block() == nil {
		return fmt.Errorf("resource %s missing from provider schema", r.resource)
	}
	src, err := r.module(nil)
	if err != nil {
		return err
	}
	ls := cmp.Or(os.Getenv("TERRAFORM_LS"), "terraform-ls")
	r.completions, err = r.complete(ls, src)
	if err != nil {
		log.Printf("%s: editor completion unavailable", r.sha[:8])
	}
	return nil
}

// Validate a control first. The same unknown input tests whether the argument
// can be written, without assuming a valid IP, identifier or secret.
func (r revision) validate(fields []string) string {
	if _, err := r.module(fields); err != nil {
		return "unverified"
	}
	data, err := r.terraform("validate", "-json")
	var result struct {
		Valid  bool
		Errors int `json:"error_count"`
	}
	if json.Unmarshal(data, &result) == nil {
		if err == nil && result.Valid {
			return "accepted"
		}
		if !result.Valid && result.Errors > 0 {
			return "rejected"
		}
	}
	return "unverified"
}

func nesting(mode tfjson.SchemaNestingMode, minimum, maximum uint64) string {
	label := string(mode)
	if minimum != 0 {
		label += fmt.Sprintf(" · min %d", minimum)
	}
	if maximum != 0 {
		label += fmt.Sprintf(" · max %d", maximum)
	}
	return label
}

func attrLabel(x *tfjson.SchemaAttribute) string {
	if x == nil {
		return "absent"
	}
	var parts []string
	if x.AttributeType != cty.NilType {
		parts = append(parts, x.AttributeType.FriendlyName())
	} else if t := x.AttributeNestedType; t != nil {
		parts = append(parts, nesting(t.NestingMode, t.MinItems, t.MaxItems))
	}
	if x.Required {
		parts = append(parts, "required")
	}
	if x.Optional {
		parts = append(parts, "optional")
	}
	if x.Computed {
		parts = append(parts, "computed")
	}
	if x.Sensitive {
		parts = append(parts, "sensitive")
	}
	if x.WriteOnly {
		parts = append(parts, "write-only")
	}
	if x.Deprecated {
		parts = append(parts, "deprecated")
	}
	return strings.Join(parts, " · ")
}

func schemaChange(a, b *tfjson.SchemaAttribute) string {
	if b == nil || b.Required && (a == nil || !a.Required) ||
		a != nil && (!a.AttributeType.Equals(b.AttributeType) || a.Sensitive && !b.Sensitive || a.WriteOnly && !b.WriteOnly) {
		return review
	}
	if a != nil && a.AttributeNestedType != nil && b.AttributeNestedType != nil {
		x, y := a.AttributeNestedType, b.AttributeNestedType
		if nesting(x.NestingMode, x.MinItems, x.MaxItems) != nesting(y.NestingMode, y.MinItems, y.MaxItems) {
			return review
		}
	}
	return changed
}

func (s *section) field(status, name, before, after, note string) *row {
	s.fields = append(s.fields, name)
	return s.add(status, name, before, after, note)
}

// Completions are measured only at the root. Walk common containers in the
// compiled schemas separately. One added group needs one row, not a row per leaf.
func (s *section) nestedSchema(prefix string, a, b *tfjson.SchemaBlock) {
	for _, k := range keys(a.Attributes, b.Attributes) {
		x, y := a.Attributes[k], b.Attributes[k]
		if prefix != "" && attrLabel(x) != attrLabel(y) {
			s.field(schemaChange(x, y), prefix+k, attrLabel(x), attrLabel(y), "Nested attribute in the provider schema")
		}
		if x != nil && y != nil && x.AttributeNestedType != nil && y.AttributeNestedType != nil {
			s.nestedSchema(prefix+k+".",
				&tfjson.SchemaBlock{Attributes: x.AttributeNestedType.Attributes},
				&tfjson.SchemaBlock{Attributes: y.AttributeNestedType.Attributes})
		}
	}
	for _, k := range keys(a.NestedBlocks, b.NestedBlocks) {
		x, y := a.NestedBlocks[k], b.NestedBlocks[k]
		switch {
		case x == nil:
			status := changed
			if y.MinItems > 0 {
				status = review
			}
			s.field(status, prefix+k, "absent", nesting(y.NestingMode, y.MinItems, y.MaxItems), "New block in the provider schema")
		case y == nil:
			s.field(review, prefix+k, nesting(x.NestingMode, x.MinItems, x.MaxItems), "absent", "Block removed from the provider schema")
		default:
			left := nesting(x.NestingMode, x.MinItems, x.MaxItems)
			right := nesting(y.NestingMode, y.MinItems, y.MaxItems)
			if left != right {
				s.field(review, prefix+k, left, right, "Block nesting or item limits changed")
			}
			if x.Block != nil && y.Block != nil {
				s.nestedSchema(prefix+k+".", x.Block, y.Block)
			}
		}
	}
}

func (p *report) editor(a, b revision) {
	s := &p.Editor
	s.Title = "Editor & configuration"
	s.Scope = "Completions inside an empty resource block from terraform-ls. Where shown, terraform validate checks argument names with unknown values, without planning."
	ready := a.completions != nil && b.completions != nil
	if !ready {
		s.add(missing, "Editor suggestions", "", "", "Install terraform-ls or set TERRAFORM_LS. No suggestions inferred from the schema.")
	}
	x, y := a.block().Attributes, b.block().Attributes
	var required []string
	for _, k := range slices.Sorted(maps.Keys(x)) {
		if x[k].Required {
			required = append(required, k)
		}
	}
	// A help-only change needs no validation probe. Some resources cannot
	// be validated with their required attributes alone.
	control := sync.OnceValue(func() bool {
		if a.validate(required) == "accepted" && b.validate(required) == "accepted" {
			return true
		}
		s.add(missing, "Configuration probe", "", "", "The minimal baseline configuration could not be validated on both sides.")
		return false
	})
	var added, removed []string
	for _, k := range keys(x, y) {
		old, next := attrLabel(x[k]), attrLabel(y[k])
		l, lok := a.completions[k]
		r, rok := b.completions[k]
		if ready && lok && rok && string(l.Documentation) != string(r.Documentation) {
			if before, after := changedHelp(l, r); before != after {
				item := s.field(changed, k, l.helpSummary(before, x[k]), r.helpSummary(after, y[k]), "Changed completion text from terraform-ls. See the published argument.")
				item.Check += " · help"
				item.Left, item.Right = a.fieldLink(k), b.fieldLink(k)
			}
		}

		if old == next && (!ready || l.Detail == r.Detail && lok == rok) {
			continue
		}
		status, note := schemaChange(x[k], y[k]), "Provider schema"
		if ready {
			old = "Editor · " + suggestion(lok) + "\nSchema · " + old
			next = "Editor · " + suggestion(rok) + "\nSchema · " + next
			note = "Completion / schema"
			if lok && rok && l.Detail != r.Detail {
				note = "The completion detail changed."
			}
		}
		inputChanged := x[k] == nil || y[k] == nil || x[k].Optional != y[k].Optional || ready && lok != rok
		if inputChanged && !slices.Contains(required, k) && control() {
			fields := append(slices.Clone(required), k)
			left, right := a.validate(fields), b.validate(fields)
			old += "\nvalidate · " + left
			next += "\nvalidate · " + right
			switch {
			case left == "unverified" || right == "unverified":
				status = missing
			case left == "accepted" && right == "rejected":
				status = failed
				note = "Previously accepted input now fails validation."
			case left == "rejected" && right == "rejected" && ready && lok && !rok:
				note = "The old suggestion was already rejected."
				if status == changed {
					status = fixed
					s.rejected = append(s.rejected, k)
				}
			case left == "rejected" && right == "accepted":
				note = "New input accepted by Terraform."
				if ready && !lok && rok {
					s.accepted = append(s.accepted, k)
				}
			}
		}
		if ready && lok != rok {
			label := k
			if status == fixed {
				label += " (already rejected)"
			}
			if rok {
				added = append(added, label)
			} else {
				removed = append(removed, label)
			}
		}
		item := s.field(status, k, old, next, note)
		item.Left, item.Right = a.fieldLink(k), b.fieldLink(k)
	}
	if len(added) > 0 {
		s.highlight("Suggests " + strings.Join(added, ", "))
	}
	if len(removed) > 0 {
		s.highlight("Stops suggesting " + strings.Join(removed, ", "))
	}
	if !ready {
		s.highlight("Completion unavailable")
	}
	s.nestedSchema("", a.block(), b.block())
	if len(s.Rows) == 0 {
		s.add(same, "Top-level arguments", "No difference", "No difference", "")
	}
}
