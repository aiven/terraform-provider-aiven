package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	tfjson "github.com/hashicorp/terraform-json"

	"github.com/aiven/terraform-provider-aiven/tools/projections/internal/schema"
)

type example struct {
	doc, label, cli, identity, intro, advice string
	cliOK, identityOK, embedded              bool
	importLine, docLine, titleLine           int
	refs                                     map[string]reference
}
type reference struct {
	text, file string
	line       int
	invalid    bool
}

func (r revision) docPath() string {
	return "docs/resources/" + strings.TrimPrefix(r.resource, "aiven_") + ".md"
}

func (r revision) readSource(name string) (string, error) {
	// A symlink in an example must not make us read files outside the checkout.
	root, err := os.OpenRoot(filepath.Join(r.dir, "src"))
	if err != nil {
		return "", err
	}
	defer root.Close()
	data, err := root.ReadFile(name)
	return strings.TrimSpace(string(data)), err
}

func (r revision) fieldLink(field string) string {
	doc, _ := r.readSource(r.docPath())
	for i, line := range strings.Split(doc, "\n") {
		if strings.HasPrefix(line, "- `"+field+"` ") {
			return r.source(r.docPath(), i+1)
		}
	}
	return ""
}

func (r revision) example() (example, error) {
	dir := "examples/resources/" + r.resource
	file := dir + "/resource.tf"
	src, err := r.readSource(file)
	if err != nil {
		return example{}, err
	}
	e, err := r.parseExample(file, src, 1)
	if err != nil {
		return e, err
	}
	e.doc = r.docPath()
	doc, err := r.readSource(e.doc)
	if err != nil {
		return e, err
	}
	pre, usage, _ := strings.Cut(doc, "## Example Usage")
	usage, _, _ = strings.Cut(usage, "\n## ")
	if prefix, rest, ok := strings.Cut(usage, "```terraform\n"); ok {
		content, _, closed := strings.Cut(rest, "\n```")
		line := strings.Count(pre+prefix, "\n") + 2
		e.embedded = closed && (content == src || e.mergePublished(r, content, line))
	}
	e.advice, e.docLine = guidance(pre)
	if top, body, ok := strings.Cut(pre, "\n# "+r.resource+" "); ok {
		_, content, _ := strings.Cut(body, "\n\n")
		e.intro, _, _ = strings.Cut(strings.TrimSpace(content), "\n\n")
		e.titleLine = strings.Count(top, "\n") + 2
	}
	intro, imports, ok := strings.Cut(doc, "## Import")
	cmd, err := r.readSource(dir + "/import.sh")
	if err != nil && !os.IsNotExist(err) {
		return e, err
	}
	if !ok && cmd == "" {
		return e, nil
	}
	e.importLine = 1 + strings.Count(intro, "\n")
	target := r.resource + "." + e.label
	e.cli, e.cliOK = importShape(cmd, target, imports)
	e.identity, e.identityOK = identityExample(imports, target, r.provider.ResourceIdentitySchemas[r.resource])
	return e, nil
}

// Generated docs can replace literals with references and add the referenced
// resources. Check those expressions at their actual lines in the Markdown.
func (e *example) mergePublished(r revision, content string, line int) bool {
	doc, err := r.parseExample(e.doc, content, line)
	if err != nil || doc.label != e.label {
		return false
	}
	consistent := true
	for name, ref := range doc.refs {
		if original, ok := e.refs[name]; ok {
			consistent = consistent && original.text == ref.text
			continue
		}
		e.refs[name] = ref
	}
	return consistent
}

func (r revision) parseExample(file, src string, line int) (example, error) {
	e := example{refs: map[string]reference{}}
	f, diags := hclsyntax.ParseConfig([]byte(src), file, hcl.Pos{Line: line, Column: 1})
	if diags.HasErrors() {
		return e, fmt.Errorf("cannot parse %s", file)
	}
	for _, b := range f.Body.(*hclsyntax.Body).Blocks {
		if b.Type != "resource" || len(b.Labels) != 2 {
			continue
		}
		prefix := strings.Join(b.Labels, ".") + "."
		if b.Labels[0] == r.resource {
			if e.label != "" {
				return e, fmt.Errorf("multiple example targets for %s", r.resource)
			}
			e.label = b.Labels[1]
			prefix = ""
		}
		e.references(b.Body, prefix, r.provider)
	}
	if e.label == "" {
		return e, fmt.Errorf("no example target for %s", r.resource)
	}
	return e, nil
}

// Inspect direct traversals, including ones in supporting Azure / Aiven resources.
// Check the first Aiven attribute against the provider that ships with the example.
func (e *example) references(body *hclsyntax.Body, prefix string, provider *tfjson.ProviderSchema) {
	for name, a := range body.Attributes {
		tr, diags := hcl.AbsTraversalForExpr(a.Expr)
		if diags.HasErrors() {
			continue
		}
		ref := reference{file: a.NameRange.Filename, line: a.NameRange.Start.Line}
		for _, step := range tr {
			switch t := step.(type) {
			case hcl.TraverseRoot:
				ref.text = t.Name
			case hcl.TraverseAttr:
				ref.text += "." + t.Name
			case hcl.TraverseIndex:
				ref.text += "[]"
			}
		}
		parts := strings.Split(strings.ReplaceAll(ref.text, "[]", ""), ".")
		schemas := provider.ResourceSchemas
		if parts[0] == "data" {
			schemas, parts = provider.DataSourceSchemas, parts[1:]
		}
		if len(parts) >= 3 && strings.HasPrefix(parts[0], "aiven_") {
			schema := schemas[parts[0]]
			ref.invalid = schema == nil || schema.Block == nil || schema.Block.Attributes[parts[2]] == nil && schema.Block.NestedBlocks[parts[2]] == nil
		}
		e.refs[prefix+name] = ref
	}
	for _, b := range body.Blocks {
		e.references(b.Body, prefix+b.Type+".", provider)
	}
}

// Two attributes wired to the same named resource are useful evidence when
// the example adds a selector next to an existing address.
func (e example) sharedSource(key, ref string) string {
	parts := strings.SplitN(ref, ".", 3)
	if len(parts) != 3 || strings.Contains(key, ".") || strings.Contains(parts[1], "[") {
		return ""
	}
	source := parts[0] + "." + parts[1] + "."
	fields := map[string]bool{}
	for name, other := range e.refs {
		if name != key && !strings.Contains(name, ".") && strings.HasPrefix(other.text, source) {
			fields[name] = true
		}
	}
	if len(fields) > 0 {
		return "Same source as " + names(fields) + "."
	}
	return ""
}

func guidance(doc string) (string, int) {
	var titles []string
	start := 0
	for i, line := range strings.Split(doc, "\n") {
		line = strings.TrimPrefix(line, "~> ")
		if s, ok := strings.CutPrefix(line, "**"); ok {
			if text, rest, ok := strings.Cut(s, "**"); ok {
				if start == 0 {
					start = i + 1
				}
				first, _, more := strings.Cut(strings.TrimSpace(rest), ". ")
				if more {
					first += "."
				}
				titles = append(titles, strings.ReplaceAll(strings.TrimSpace(text+" "+first), "`", ""))
			}
		}
	}
	return strings.Join(titles, "\n"), start
}

var idTemplate = regexp.MustCompile(`^[A-Z][A-Z_0-9]*(/[A-Z][A-Z_0-9]*)*$`)

func importShape(cmd, target, doc string) (string, bool) {
	// Some examples also describe an alternative in a shell comment.
	var f []string
	for line := range strings.SplitSeq(cmd, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") {
			f = append(f, strings.Fields(line)...)
		}
	}
	if len(f) != 4 || f[0] != "terraform" || f[1] != "import" || !idTemplate.MatchString(f[3]) {
		return "unrecognized example", false
	}
	if f[2] != target {
		return "target mismatch", false
	}
	if !strings.Contains(doc, "\n"+cmd+"\n") {
		return "import.sh differs from docs", false
	}
	return f[3], true
}

func identityExample(doc, target string, schema *tfjson.IdentitySchema) (string, bool) {
	_, src, ok := strings.Cut(doc, "```terraform\n")
	if !ok {
		return "", true
	}
	src, _, _ = strings.Cut(src, "\n```")
	f, d := hclsyntax.ParseConfig([]byte(src), "import.tf", hcl.InitialPos)
	if d.HasErrors() {
		return "invalid HCL", false
	}
	blocks := f.Body.(*hclsyntax.Body).Blocks
	if len(blocks) != 1 || blocks[0].Type != "import" {
		return "unrecognized block", false
	}
	attrs := blocks[0].Body.Attributes
	if attrs["identity"] == nil {
		return "", true
	}
	if schema == nil || attrs["to"] == nil || string(attrs["to"].Expr.Range().SliceBytes([]byte(src))) != target {
		return "target or schema mismatch", false
	}
	obj, d := hcl.ExprMap(attrs["identity"].Expr)
	if d.HasErrors() {
		return "invalid identity", false
	}
	fields := map[string]bool{}
	for _, kv := range obj {
		k := hcl.ExprAsKeyword(kv.Key)
		if k == "" || schema.Attributes[k] == nil {
			return "unknown identity key", false
		}
		fields[k] = true
	}
	for name, a := range schema.Attributes {
		if a.RequiredForImport && !fields[name] {
			return "missing " + name, false
		}
	}
	return names(fields), true
}

// Compare the text locally. Keep example values, instance labels and prose
// out of every report, including the JSON used for other presentations.
func textSize(text string) string {
	switch n := len(strings.Fields(text)); n {
	case 0:
		return "—"
	case 1:
		return "1 word"
	default:
		return fmt.Sprintf("%d words", n)
	}
}

// Mention documented arguments when possible. A field name is only public
// here if it also exists in the compiled schema on the same revision.
func (r revision) topics(text string) string {
	fields := map[string]bool{}
	for _, word := range strings.Fields(text) {
		k := strings.Trim(word, "`.,()[]:")
		if strings.ContainsRune(k, '_') && r.block().Attributes[k] != nil {
			fields[k] = true
		}
	}
	if len(fields) != 0 {
		return "Mentions " + names(fields)
	}
	return textSize(text)
}

func (r reference) display() string {
	if r.text == "" {
		return "—"
	}
	parts := strings.Split(strings.ReplaceAll(r.text, "[]", ""), ".")
	switch parts[0] {
	case "var", "local":
		// Further traversal can name a user-provided map key.
		if len(parts) >= 2 && fieldName.MatchString(parts[1]) {
			return parts[0] + "." + parts[1]
		}
		return "reference"
	case "data":
		// data.type.instance.field has one more component than a resource.
		parts = parts[1:]
	}
	if len(parts) < 3 || !fieldName.MatchString(parts[0]) || !fieldName.MatchString(parts[2]) {
		return "reference"
	}
	return parts[0] + " → " + parts[2]
}

func importLabel(shape string, ok bool, rev revision) string {
	if !ok {
		return shape // A fixed diagnostic from importShape.
	}
	parts := strings.Split(shape, "/")
	for i, part := range parts {
		if rev.block().Attributes[strings.ToLower(part)] == nil {
			parts[i] = "…"
		}
	}
	return strings.Join(parts, "/")
}

func (p *report) examples(a, b revision) {
	s := &p.Examples
	s.Title = "Documentation & examples"
	s.Scope = "Direct HCL references, import targets and identity keys checked against the compiled Aiven schemas. No cloud resources were created."
	x, leftErr := a.example()
	y, rightErr := b.example()
	if leftErr != nil || rightErr != nil {
		s.add(missing, "Example comparison", "", "", "Check the resource page and resource.tf. A single target resource block is required.")
		return
	}
	if x.intro != y.intro {
		r := s.add(changed, "Resource description", a.topics(x.intro), b.topics(y.intro), "Opening paragraph changed.")
		r.Left, r.Right = a.source(x.doc, x.titleLine), b.source(y.doc, y.titleLine)
	}
	if x.advice != y.advice {
		r := s.add(changed, "Guidance", a.topics(x.advice), b.topics(y.advice), "Highlighted instructions before the example changed.")
		r.Left, r.Right = a.source(x.doc, x.docLine), b.source(y.doc, y.docLine)
	}
	if x.advice != "" && y.advice == "" {
		s.highlight("Guidance removed")
	}
	if !x.embedded || !y.embedded {
		s.add(missing, "Published example", "", "", "Could not match the published resource and references to resource.tf.")
	}
	// Coalesce a rename used at multiple sites. Keep the first evidence link.
	seen := map[[2]string]bool{}
	for _, key := range keys(x.refs, y.refs) {
		l, r := x.refs[key], y.refs[key]
		if l.text == r.text && l.invalid == r.invalid && !r.invalid {
			continue
		}
		pair := [2]string{l.text, r.text}
		if seen[pair] {
			continue
		}
		seen[pair] = true
		level, note := changed, ""
		switch {
		case r.invalid:
			level, note = failed, "The new reference is missing from the provider schema."
		case l.invalid && r.text != "":
			s.highlight("Fixed " + l.display())
			level, note = fixed, "The old attribute was absent from the provider schema."
			// Only describe a direct attribute change on the same Aiven
			// resource type. Instance labels and map keys stay in the example.
			from, to := strings.Split(l.text, "."), strings.Split(r.text, ".")
			if len(from) == 3 && len(to) == 3 && from[0] == to[0] {
				fix := schema.ReferenceFix{Resource: from[0], Before: from[2], After: to[2]}
				if fix.Valid() {
					s.references = append(s.references, fix)
				}
			}
		default:
			note = y.sharedSource(key, r.text)
		}
		label := key
		if strings.Contains(label, ".") {
			label = "Example · " + label[strings.LastIndex(label, ".")+1:]
		}
		if note == "" && l.display() == r.display() {
			note = "Reference changed. See the example for the exact expression."
		}
		item := s.add(level, label, l.display(), r.display(), note)
		item.Left, item.Right = a.source(l.file, l.line), b.source(r.file, r.line)
	}
	for _, c := range []struct {
		key, l, r string
		ok, was   bool
		note      string
	}{
		{"CLI import", x.cli, y.cli, y.cliOK, x.cliOK, "The import address matches the example."},
		{"Identity import", x.identity, y.identity, y.identityOK, x.identityOK, "The target and keys agree with the compiled identity."},
	} {
		if c.l == "" && c.r == "" {
			continue
		}
		level := same
		if c.l != c.r || x.label != y.label {
			level = changed
		}
		if !c.was && c.ok {
			level = fixed
		}
		if !c.ok {
			level, c.note = failed, "Check the target and required identity fields."
			if strings.HasPrefix(c.r, "unrecognized") {
				level, c.note = missing, "Unsupported import example format."
			}
		}
		if c.r == "" {
			level, c.note = review, "An import example disappeared."
		}
		if c.key == "Identity import" && c.l == "" && c.r != "" && c.ok {
			s.highlight("Identity example added")
		}
		if c.key == "CLI import" {
			if c.was && c.ok && c.l == c.r {
				s.highlight("CLI ID unchanged")
			} else if c.ok && c.was && c.l != c.r {
				s.highlight("CLI ID changed")
			}
			if c.l != c.r && level == changed {
				level = review
			}
			if x.cliOK && y.cliOK && x.label != y.label {
				c.note = "The import target follows the renamed example."
			}
			c.l, c.r = importLabel(c.l, x.cliOK, a), importLabel(c.r, y.cliOK, b)
		}
		item := s.add(level, c.key, c.l, c.r, c.note)
		item.Left, item.Right = a.source(x.doc, x.importLine), b.source(y.doc, y.importLine)
		if c.key == "CLI import" && !y.cliOK && y.cli != "" {
			item.Right = b.source("examples/resources/"+b.resource+"/import.sh", 1)
		}
	}
}
