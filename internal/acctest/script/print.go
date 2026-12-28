package script

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const (
	planNoChanges = "plan: no changes"
	volatileLabel = "<set>"
	sensitive     = "<sensitive>"
	unknown       = "(known after apply)"
)

// printer prints what a step did. The placeholders go back in when the output is compared.
type printer struct {
	vars *vars
	mask []string
	// volatile are masked values that change on every run. They print as "<set>", not numbered.
	volatile []string
	hide     []string
	// labels maps masked values to "<masked-N>", numbered by first appearance, so equal values
	// print equal.
	labels   map[string]string
	numbered int
	// scrubbed holds the masked values to mask inside other values too, e.g. an ID in a path,
	// longest first. A composite ID, e.g. "project/service/acl_id", is left out: its parts are.
	scrubbed []string
	// secrets holds the values Terraform marks sensitive, longest first.
	secrets []string
	// secretPaths maps a type to its sensitive and write-only attributes, e.g. "config.password".
	secretPaths map[string][]string
	// secretFields are the names of the write-only attributes, without "_wo", to redact in
	// requests, also with a "new_" prefix, e.g. "new_password": their values never show in a
	// plan or a state. A sensitive value is redacted by value, as its name can be generic,
	// e.g. "key".
	secretFields []string
	// last is the last printed state's values by address, which the next state prints the
	// changes of. Nil prints the next state in full.
	last map[string]map[string]shown

	// applied is the state of the last apply, for the values an "api" step takes from it.
	applied *terraform.State
}

// scrub masks the masked values in s.
func (p *printer) scrub(s string) string {
	return replaceAll(s, p.scrubbed, func(v string) string { return p.labels[v] })
}

// redact masks the sensitive values in s.
func (p *printer) redact(s string) string {
	return replaceAll(s, p.secrets, func(string) string { return sensitive })
}

// replaceAll replaces the values, longest first, in one pass, so a short value doesn't match
// inside a label it wrote.
func replaceAll(s string, values []string, with func(string) string) string {
	pairs := make([]string, 0, 2*len(values))
	for _, v := range values {
		pairs = append(pairs, v, with(v))
	}
	return strings.NewReplacer(pairs...).Replace(s)
}

// label returns the mask of v, the value of a masked name.
func (p *printer) label(typ, name, v string) string {
	if l, ok := p.labels[v]; ok {
		return l
	}
	l := volatileLabel
	if !matches(p.volatile, typ, name) {
		p.numbered++
		l = fmt.Sprintf("<masked-%d>", p.numbered)
	}
	if p.labels == nil {
		p.labels = make(map[string]string)
	}
	p.labels[v] = l
	// A volatile value isn't an ID, e.g. "RUNNING", so other values keep it.
	if l != volatileLabel && v != "" && !strings.Contains(v, "/") {
		p.scrubbed = append(p.scrubbed, v)
		slices.SortFunc(p.scrubbed, func(a, b string) int { return len(b) - len(a) })
	}
	return l
}

// masks reports whether a resource type's value at path, e.g. "config[0].retention_ms" or
// "config.0.name", is masked: the mask has its last name, e.g. "retention_ms", or the type and
// the name, e.g. "aiven_kafka_topic.retention_ms".
func (p *printer) masks(typ, path string) bool {
	name := lastName(path)
	return matches(p.mask, typ, name) || matches(p.volatile, typ, name)
}

func matches(names []string, typ, name string) bool {
	return slices.Contains(names, name) || slices.Contains(names, typ+"."+name)
}

func lastName(path string) string {
	name, _, _ := strings.Cut(path[strings.LastIndex(path, ".")+1:], "[")
	return name
}

// value prints a plan's JSON value, with the masked values inside it masked too, e.g. an ID in
// a composite ID.
func (p *printer) value(typ, path, v string) string {
	switch {
	case v == "null" || v == unknown:
		return v
	case !p.masks(typ, path):
		return p.scrub(v)
	}
	var s string
	if json.Unmarshal([]byte(v), &s) != nil {
		s = v
	}
	return p.label(typ, lastName(path), s)
}

// schemaSecrets returns the sensitive and write-only attributes of a provider's resources and
// data sources, for secretPaths and secretFields.
func schemaSecrets(schema *tfprotov6.GetProviderSchemaResponse) (map[string][]string, []string) {
	paths := make(map[string][]string)
	var fields []string
	var walk func(typ, prefix string, attrs []*tfprotov6.SchemaAttribute, blocks []*tfprotov6.SchemaNestedBlock)
	walk = func(typ, prefix string, attrs []*tfprotov6.SchemaAttribute, blocks []*tfprotov6.SchemaNestedBlock) {
		for _, a := range attrs {
			if a.Sensitive || a.WriteOnly {
				paths[typ] = append(paths[typ], prefix+a.Name)
			}
			if f := strings.TrimSuffix(a.Name, "_wo"); a.WriteOnly && !slices.Contains(fields, f) {
				fields = append(fields, f)
			}
			if a.NestedType != nil {
				walk(typ, prefix+a.Name+".", a.NestedType.Attributes, nil)
			}
		}
		for _, b := range blocks {
			if b.Block != nil {
				walk(typ, prefix+b.TypeName+".", b.Block.Attributes, b.Block.BlockTypes)
			}
		}
	}
	for _, schemas := range []map[string]*tfprotov6.Schema{schema.ResourceSchemas, schema.DataSourceSchemas} {
		for typ, s := range schemas {
			if s != nil && s.Block != nil {
				walk(typ, "", s.Block.Attributes, s.Block.BlockTypes)
			}
		}
	}
	return paths, fields
}

// secret reports whether a type's value at path, e.g. "config[0].password" or
// "config.0.password", is sensitive or write-only, or is inside such a value.
func (p *printer) secret(typ, path string) bool {
	var names []string
	for _, n := range strings.Split(strings.NewReplacer("[", ".", "]", "").Replace(path), ".") {
		if _, err := strconv.Atoi(n); err != nil {
			names = append(names, n)
		}
	}
	for i := range names {
		if slices.Contains(p.secretPaths[typ], strings.Join(names[:i+1], ".")) {
			return true
		}
	}
	return false
}

// addSecret adds a value for redact. A number or a boolean, e.g. "3", is left out: it would
// redact unrelated values, and its own attribute prints as "<sensitive>" by the schema.
func (p *printer) addSecret(v string) {
	_, isNumber := strconv.ParseFloat(v, 64)
	if v == "" || isNumber == nil || v == "true" || v == "false" || slices.Contains(p.secrets, v) {
		return
	}
	p.secrets = append(p.secrets, v)
	slices.SortFunc(p.secrets, func(a, b string) int { return len(b) - len(a) })
}

// collectSecrets adds the strings of v that the matching sensitivity flags mark: true marks a
// whole value, a map or a list marks its elements.
func (p *printer) collectSecrets(v, flags any) {
	switch f := flags.(type) {
	case bool:
		if f {
			for _, s := range flatten(v) {
				if str, ok := jsonString(s, true); ok {
					p.addSecret(str)
				}
			}
		}
	case map[string]any:
		m, _ := v.(map[string]any)
		for k, e := range f {
			p.collectSecrets(m[k], e)
		}
	case []any:
		l, _ := v.([]any)
		for i, e := range f {
			if i < len(l) {
				p.collectSecrets(l[i], e)
			}
		}
	}
}

// plan prints a plan's changes: "plan: + create", "~ update", "-/+ replace", "- delete",
// "<= read" or "~ output", and for an update or a replacement, each changed value. A computed
// value that was unset and stays unknown is left out.
func (p *printer) plan(plan *tfjson.Plan, summary bool) []string {
	lines := make([]string, 0, len(plan.ResourceChanges))
	counts := make(map[string]int)
	for _, rc := range plan.ResourceChanges {
		p.collectSecrets(rc.Change.Before, rc.Change.BeforeSensitive)
		p.collectSecrets(rc.Change.After, rc.Change.AfterSensitive)
		a := rc.Change.Actions
		var sign string
		switch {
		case a.Replace():
			sign = "-/+ replace"
		case a.Create():
			sign = "+ create"
		case a.Update():
			sign = "~ update"
		case a.Delete():
			sign = "- delete"
		case a.Read():
			sign = "<= read"
		default:
			continue
		}
		counts[sign]++
		lines = append(lines, fmt.Sprintf("plan: %s %s", sign, rc.Address))
		if a.Create() || a.Delete() || a.Read() || slices.Contains(p.hide, rc.Type) {
			continue
		}
		before, after, unknowns := flatten(rc.Change.Before), flatten(rc.Change.After), flatten(rc.Change.AfterUnknown)
		sensitives := flatten(rc.Change.BeforeSensitive)
		maps.Copy(sensitives, flatten(rc.Change.AfterSensitive))
		replace := replacePaths(rc.Change.ReplacePaths)
		for _, path := range sortedKeys(before, after, unknowns) {
			from, had := before[path]
			to, ok := after[path]
			if marked(unknowns, path) {
				if !had {
					continue
				}
				to, ok = unknown, true
			}
			if ok && had && from == to || !ok && !had {
				continue
			}
			forces := ""
			if slices.Contains(replace, path) {
				forces = " (forces replacement)"
			}
			if p.secret(rc.Type, path) || marked(sensitives, path) {
				from, to = p.secretValue(from, had), p.secretValue(to, ok)
				lines = append(lines, fmt.Sprintf("  %s: %s -> %s", path, orNull(from, had), orNull(to, ok))+forces)
				continue
			}
			oldText, isOld := jsonString(from, had)
			newText, isNew := jsonString(to, ok)
			if (strings.Contains(oldText, "\n") || strings.Contains(newText, "\n")) && !p.masks(rc.Type, path) {
				// A multi-line string prints as a line diff, e.g. a schema.
				header := "  " + path + ":"
				if !isNew {
					header += " -> " + orNull(to, ok)
				}
				var oldLines, newLines []string
				if isOld {
					oldLines = textLines(oldText)
				}
				if isNew {
					newLines = textLines(newText)
				}
				lines = append(lines, header+forces)
				lines = append(lines, block(diff(oldLines, newLines))...)
				if isOld && isNew && strings.HasSuffix(oldText, "\n") != strings.HasSuffix(newText, "\n") {
					lines = append(lines, "    (the final newline changes)")
				}
				continue
			}
			line := fmt.Sprintf("  %s: %s -> %s", path, p.value(rc.Type, path, orNull(from, had)), p.value(rc.Type, path, orNull(to, ok)))
			lines = append(lines, line+forces)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(plan.OutputChanges)) {
		if a := plan.OutputChanges[name].Actions; len(a) > 0 && !a.NoOp() {
			counts["~ output"]++
			lines = append(lines, "plan: ~ output "+name)
		}
	}
	switch {
	case len(counts) == 0:
		return []string{planNoChanges}
	case summary:
		var parts []string
		for _, sign := range []string{"+ create", "~ update", "-/+ replace", "- delete", "<= read", "~ output"} {
			if n := counts[sign]; n > 0 {
				parts = append(parts, fmt.Sprintf("%d to %s", n, strings.Fields(sign)[1]))
			}
		}
		return []string{"plan: " + strings.Join(parts, ", ")}
	}
	return lines
}

// state prints the resources and data sources that changed since the last state: a new one
// with all its set values, a removed one as "state: - ADDRESS", and a changed one with its
// changed values, e.g. `name = "a" -> "b"`. With full, or after a summary, it prints them all.
// It reads the flat state, whose values are strings: the JSON state has float64 numbers, which
// round int64s.
func (p *printer) state(st *terraform.State, summary, full bool) []string {
	p.applied = st
	resources := st.RootModule().Resources
	last := p.last
	p.last = nil
	if summary {
		return []string{fmt.Sprintf("state: %d resources", len(resources))}
	}
	addrs := slices.Sorted(maps.Keys(resources))
	// Labels first, so a value that refers to a later resource's ID is scrubbed too.
	for _, addr := range addrs {
		if r := resources[addr]; !slices.Contains(p.hide, r.Type) {
			p.learn(r.Type, r.Primary.Attributes)
		}
	}
	p.last = make(map[string]map[string]shown, len(addrs))
	for _, addr := range addrs {
		r := resources[addr]
		p.last[addr] = map[string]shown{}
		if !slices.Contains(p.hide, r.Type) {
			p.last[addr] = p.values(r.Type, r.Primary.Attributes)
		}
	}
	if full {
		last = nil
	}
	return stateDiff(last, p.last)
}

// imported prints the imported resources.
func (p *printer) imported(states []*terraform.InstanceState) []string {
	lines := make([]string, 0, len(states))
	for _, s := range states {
		var attrs []string
		if !slices.Contains(p.hide, s.Ephemeral.Type) {
			attrs = valueLines(p.values(s.Ephemeral.Type, s.Attributes))
		}
		lines = append(lines, "import: "+s.Ephemeral.Type+" "+p.scrub(s.ID))
		lines = append(lines, attrs...)
	}
	return lines
}

// shown is a state value as it prints: a line, or the lines of a multi-line string.
type shown struct {
	line string
	text []string
}

// values returns a flat state's set values as they print, without the counts of its lists and
// maps.
func (p *printer) values(typ string, attrs map[string]string) map[string]shown {
	// Labels first, so a composite value that sorts before its masked part is scrubbed too.
	p.learn(typ, attrs)
	out := make(map[string]shown, len(attrs))
	for k, raw := range attrs {
		if raw == "" || strings.HasSuffix(k, "%") || strings.HasSuffix(k, "#") {
			continue
		}
		v := p.scrub(raw)
		switch {
		case p.secret(typ, k):
			out[k] = shown{line: sensitive}
		case p.masks(typ, k):
			out[k] = shown{line: p.labels[raw]}
		case strings.Contains(v, "\n"):
			out[k] = shown{text: textLines(v)}
		default:
			out[k] = shown{line: strconv.Quote(v)}
		}
	}
	return out
}

func valueLines(values map[string]shown) []string {
	lines := make([]string, 0, len(values))
	for _, k := range slices.Sorted(maps.Keys(values)) {
		lines = append(lines, valueLine(k, values[k])...)
	}
	return lines
}

func valueLine(k string, v shown) []string {
	if v.text == nil {
		return []string{fmt.Sprintf("  %s = %s", k, v.line)}
	}
	return append([]string{fmt.Sprintf("  %s =", k)}, block(diff(v.text, v.text))...)
}

// stateDiff prints the resources of cur that changed since last, see state.
func stateDiff(last, cur map[string]map[string]shown) []string {
	var lines []string
	for _, addr := range sortedKeys(last, cur) {
		from, had := last[addr]
		to, ok := cur[addr]
		switch {
		case !ok:
			lines = append(lines, "state: - "+addr)
		case !had:
			lines = append(lines, "state: "+addr)
			lines = append(lines, valueLines(to)...)
		default:
			if changes := valueChanges(from, to); len(changes) > 0 {
				lines = append(lines, "state: "+addr)
				lines = append(lines, changes...)
			}
		}
	}
	return lines
}

// valueChanges prints the changed values as a diff of their lines, "-" for the last and "+" for
// the current. The mark replaces a line's first space, so the values stay aligned.
func valueChanges(last, cur map[string]shown) []string {
	keys := sortedKeys(last, cur)
	lines := make([]string, 0, 2*len(keys))
	for _, k := range keys {
		from, had := last[k]
		to, ok := cur[k]
		if had && ok && from.line == to.line && slices.Equal(from.text, to.text) {
			continue
		}
		var old, nu []string
		if had {
			old = valueLine(k, from)
		}
		if ok {
			nu = valueLine(k, to)
		}
		for _, l := range diff(old, nu) {
			mark, text := l[:1], l[1:]
			if text == "" {
				// An empty line of a multi-line value.
				lines = append(lines, strings.TrimSpace(mark))
				continue
			}
			lines = append(lines, mark+text[1:])
		}
	}
	return lines
}

// learn adds the secrets and the mask labels of a resource's attributes, in key order.
func (p *printer) learn(typ string, attrs map[string]string) {
	for _, k := range slices.Sorted(maps.Keys(attrs)) {
		switch {
		case attrs[k] == "":
		case p.secret(typ, k):
			p.addSecret(attrs[k])
		case p.masks(typ, k):
			p.label(typ, lastName(k), attrs[k])
		}
	}
}

// textLines splits a multi-line string, without its final newline. A carriage return prints
// as "\r", which a script's line ends would lose.
func textLines(s string) []string {
	return strings.Split(strings.ReplaceAll(strings.TrimSuffix(s, "\n"), "\r", `\r`), "\n")
}

// block indents the lines of diff, keeping their marks, "-" or "+", in the first column.
func block(marked []string) []string {
	out := make([]string, 0, len(marked))
	for _, l := range marked {
		out = append(out, strings.TrimRight(l[:1]+"     "+l[1:], " "))
	}
	return out
}

// secretValue collects a plan's JSON value v, if set, and returns what prints instead.
func (p *printer) secretValue(v string, set bool) string {
	if !set || v == "null" || v == unknown {
		return v
	}
	if s, ok := jsonString(v, true); ok {
		p.addSecret(s)
	}
	return sensitive
}

// jsonString decodes a plan's JSON value v, if set and a string.
func jsonString(v string, set bool) (string, bool) {
	var s string
	if !set || v == "null" || json.Unmarshal([]byte(v), &s) != nil {
		return "", false
	}
	return s, true
}

// api prints the writes, sorted, or with summary, their count per operation.
func (p *printer) api(calls []call, summary bool) []string {
	if summary {
		counts := make(map[string]int)
		for _, c := range calls {
			counts[cmp.Or(c.operation, c.method)]++
		}
		lines := make([]string, 0, len(counts))
		for op, n := range counts {
			lines = append(lines, fmt.Sprintf("api: %s (%d calls)", op, n))
		}
		slices.Sort(lines)
		return lines
	}
	// A resource operation's writes keep their order, as it makes them one after another, but
	// the operations run in parallel, so they're sorted.
	groups := make([][]call, 0, len(calls))
	at := make(map[int64]int)
	for _, c := range calls {
		if i, ok := at[c.change]; ok && c.change != 0 {
			groups[i] = append(groups[i], c)
			continue
		}
		at[c.change] = len(groups)
		groups = append(groups, []call{c})
	}

	// Labels are numbered by first appearance, so the operations are sorted first by how they
	// print with the placeholders in and without the numbers of the labels they add, which all
	// change between runs. The lines keep their values: Run puts the placeholders in, once.
	keys, order := make([]string, len(groups)), make([]int, len(groups))
	for i, g := range groups {
		dry := *p
		dry.labels, dry.scrubbed = maps.Clone(p.labels), slices.Clone(p.scrubbed)
		var out []string
		for _, c := range g {
			out = append(out, dry.write(c)...)
		}
		keys[i] = maskLabel.ReplaceAllStringFunc(
			p.vars.unexpand(strings.Join(out, "\n")),
			func(l string) string {
				if n, _ := strconv.Atoi(l[len("<masked-") : len(l)-1]); n > p.numbered {
					return "<masked>"
				}
				return l
			},
		)
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(keys[a], keys[b]) })
	var lines []string
	for _, i := range order {
		for _, c := range groups[i] {
			lines = append(lines, p.write(c)...)
		}
	}
	return lines
}

var maskLabel = regexp.MustCompile(`<masked-\d+>`)

// inlineWidth is the widest body that prints on its write's line, with the placeholders in,
// so that the layout doesn't depend on the project's name.
const inlineWidth = 100

// write prints a write: its operation, method, path and body, as JSON with sorted keys and masked
// fields. A body that fits in inlineWidth, or isn't JSON, quoted, prints on the line, any other
// indented under it, which the script folds. The multi-line strings, e.g. a schema, move out
// of the body to blocks under it, each under its path.
func (p *printer) write(c call) []string {
	line := "api: " + strings.TrimPrefix(c.operation+" "+c.method+" ", " ") + p.scrub(c.path)
	if len(c.body) == 0 {
		return []string{line}
	}
	dec := json.NewDecoder(bytes.NewReader(c.body))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return []string{line + " " + p.scrub(strconv.Quote(string(c.body)))}
	}
	var texts []string
	var walk func(path string, v any) any
	walk = func(path string, v any) any {
		switch v := v.(type) {
		case string:
			return p.redact(p.scrub(v))
		case map[string]any:
			// Sorted, as the labels are numbered by first appearance.
			for _, k := range slices.Sorted(maps.Keys(v)) {
				e := v[k]
				s, isString := e.(string)
				s = p.redact(p.scrub(s))
				switch {
				case e != nil && slices.Contains(p.secretFields, strings.TrimPrefix(k, "new_")):
					v[k] = sensitive
				case e != nil && p.masks("", k):
					v[k] = p.label("", k, fmt.Sprint(e))
				case isString && strings.Contains(s, "\n"):
					delete(v, k)
					text := textLines(s)
					texts = append(texts, "  "+strings.TrimPrefix(path+"."+k, ".")+":")
					texts = append(texts, block(diff(text, text))...)
				default:
					v[k] = walk(strings.TrimPrefix(path+"."+k, "."), e)
				}
			}
		case []any:
			for i, e := range v {
				v[i] = walk(fmt.Sprintf("%s[%d]", path, i), e)
			}
		}
		return v
	}
	v = walk("", v)
	if inline := encodeJSON(v, ""); utf8.RuneCountInString(p.vars.unexpand(inline)) <= inlineWidth {
		return append([]string{line + " " + inline}, texts...)
	}
	return slices.Concat([]string{line}, strings.Split("  "+encodeJSON(v, "  "), "\n"), texts)
}

// encodeJSON encodes decoded JSON, which can't fail, compact or with each line after the first
// prefixed with indent.
func encodeJSON(v any, indent string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if indent != "" {
		enc.SetIndent(indent, "  ")
	}
	_ = enc.Encode(v)
	return strings.TrimSuffix(b.String(), "\n")
}

// replacePaths turns the plan's replace paths, e.g. ["config", 0, "name"], into flatten's paths.
func replacePaths(paths []any) []string {
	out := make([]string, 0, len(paths))
	for _, path := range paths {
		steps, _ := path.([]any)
		var b strings.Builder
		for _, step := range steps {
			if k, ok := step.(string); ok {
				if b.Len() > 0 {
					b.WriteString(".")
				}
				b.WriteString(k)
			} else {
				fmt.Fprintf(&b, "[%v]", step)
			}
		}
		out = append(out, b.String())
	}
	return out
}

// flatten turns nested values into paths, e.g. "config[0].retention_ms", and JSON leaves.
// Nulls and empty collections are left out.
func flatten(v any) map[string]string {
	out := make(map[string]string)
	var walk func(prefix string, v any)
	walk = func(prefix string, v any) {
		switch v := v.(type) {
		case nil:
		case map[string]any:
			for k, e := range v {
				walk(strings.TrimPrefix(prefix+"."+k, "."), e)
			}
		case []any:
			for i, e := range v {
				walk(fmt.Sprintf("%s[%d]", prefix, i), e)
			}
		default:
			b, _ := json.Marshal(v)
			out[prefix] = string(b)
		}
	}
	walk("", v)
	return out
}

// marked reports whether flatten's flags mark path or a value it's inside, e.g. "config" for
// "config[0].name".
func marked(flags map[string]string, path string) bool {
	for {
		if flags[path] == "true" {
			return true
		}
		i := max(strings.LastIndex(path, "."), strings.LastIndex(path, "["))
		if i < 0 {
			return path != "" && flags[""] == "true"
		}
		path = path[:i]
	}
}

func sortedKeys[V any](maps ...map[string]V) []string {
	var keys []string
	for _, m := range maps {
		for k := range m {
			if !slices.Contains(keys, k) {
				keys = append(keys, k)
			}
		}
	}
	slices.Sort(keys)
	return keys
}

func orNull(v string, ok bool) string {
	if !ok {
		return "null"
	}
	return v
}

type checkPlan func(*tfjson.Plan)

func (f checkPlan) CheckPlan(_ context.Context, req plancheck.CheckPlanRequest, _ *plancheck.CheckPlanResponse) {
	f(req.Plan)
}
