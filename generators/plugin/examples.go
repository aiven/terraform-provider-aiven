package main

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/aiven/go-client-codegen/handler/billinggroup"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/samber/lo"
	"github.com/zclconf/go-cty/cty"
	ctyjson "github.com/zclconf/go-cty/cty/json"
)

// exampleLabel is the block label of generated examples.
const exampleLabel = "example"

// exampleRoot generates example usage for the TF resource or data source.
func exampleRoot(def *Definition, entity entityType, item *Item) ([]byte, error) {
	w := &exampleWriter{def: def, entity: entity}
	return w.root(item)
}

// exampleWriter renders an example block.
type exampleWriter struct {
	def    *Definition
	entity entityType

	// withRefs renders `ref` fields as references to the target resources, collected in deps.
	withRefs bool
	deps     []*refExample

	// refDepth is the number of blocks left along the ref chain, this one included. Zero means unlimited.
	refDepth int

	// requiredOnly skips optional and computed fields.
	requiredOnly bool
}

func (w *exampleWriter) root(item *Item) ([]byte, error) {
	t := "data"
	if w.entity.isResource() {
		t = "resource"
	}

	f := hclwrite.NewEmptyFile()
	rootBody := f.Body().AppendNewBlock(t, []string{w.def.typeName, exampleLabel}).Body()
	err := w.object(item, rootBody, false)
	if err != nil {
		return nil, err
	}

	return f.Bytes(), nil
}

func sortedKeysPriority(def *Definition, entity entityType, item *Item) []string {
	props := item.PropertiesByEntity(entity)
	keys := lo.Keys(props)
	slices.SortFunc(keys, func(i, j string) int {
		itemI := props[i]
		itemJ := props[j]

		priorityI := getExampleItemPriority(def, entity, itemI)
		priorityJ := getExampleItemPriority(def, entity, itemJ)

		if priorityI < priorityJ {
			return -1
		} else if priorityI != priorityJ {
			return 1
		}

		// Same priority, sort alphabetically by name
		return strings.Compare(i, j)
	})

	return keys
}

func getExampleItemPriority(def *Definition, entity entityType, item *Item) int {
	score := 100
	required := item.IsRequired(def, entity)
	optional := item.IsOptional(def, entity)

	switch {
	case item.IDAttribute && (optional || required):
		return item.IDAttributePosition
	case required:
		score = 10
	case optional:
		score = 20
	}

	// We want users to use write-only fields, so we prefer them over.
	if entity.isResource() {
		if item.WriteOnly {
			score -= 1
		}

		for _, v := range item.AlsoRequires {
			if item.Parent.Properties[v].WriteOnly {
				score -= 1
				break
			}
		}
	}

	// ID fields are usually prioritized.
	for _, v := range []string{"id", "uuid"} {
		if item.Name == v || strings.HasSuffix(item.Name, "_"+v) {
			score -= 1
			break
		}
	}

	return score
}

// exampleSection groups example fields. Optional and computed sections start with a heading.
type exampleSection int

const (
	sectionRequired exampleSection = iota
	sectionOptional
	sectionComputed
)

type exampleField struct {
	name    string
	item    *Item
	section exampleSection
}

// fields returns the fields to render, grouped by section, in priority order within each.
func (w *exampleWriter) fields(item *Item, alternatives map[string]bool) []exampleField {
	def, entity := w.def, w.entity
	keys := sortedKeysPriority(def, entity, item)
	fields := make([]exampleField, 0, len(keys))
	conflictsWith := make(map[string]bool)
	for _, k := range keys {
		v := item.Properties[k]
		// Don't expose internal virtual properties, like "id", or deprecated properties.
		if v.Virtual || v.DeprecationMessage != "" || v.DisableExample {
			continue
		}

		// An empty block, e.g., "pg_user_config {}"
		if v.MinimalExample && !hasRequiredFields(def, entity, v) {
			continue
		}

		// Lookup alternatives are exempt: they surface as commented hints.
		if conflictsWith[k] && !alternatives[k] {
			continue
		}

		for _, c := range v.ConflictsWith {
			if alternatives[c] {
				continue
			}
			conflictsWith[c] = true
			for _, sub := range item.Properties[c].AlsoRequires {
				conflictsWith[sub] = true
			}
		}
		fields = append(fields, exampleField{name: k, item: v})
	}

	chosen := chosenAlternatives(item, fields)
	for i, f := range fields {
		switch {
		case f.item.IsRequired(def, entity) || chosen[f.name]:
			fields[i].section = sectionRequired
		case f.item.IsOptional(def, entity):
			fields[i].section = sectionOptional
		default:
			fields[i].section = sectionComputed
		}
	}
	if w.requiredOnly {
		fields = slices.DeleteFunc(fields, func(f exampleField) bool { return f.section != sectionRequired })
	}
	slices.SortStableFunc(fields, func(a, b exampleField) int { return cmp.Compare(a.section, b.section) })
	return fields
}

// chosenAlternatives returns the first rendered member of each `exactlyOneOf` group and the fields it
// requires. Configurations must set one member, so the example shows it with the required fields.
func chosenAlternatives(item *Item, fields []exampleField) map[string]bool {
	chosen := make(map[string]bool)
	for _, p := range item.Properties {
		if len(p.ExactlyOneOf) == 0 {
			continue
		}
		i := slices.IndexFunc(fields, func(f exampleField) bool { return slices.Contains(p.ExactlyOneOf, f.name) })
		if i < 0 {
			continue
		}
		chosen[fields[i].name] = true
		for _, name := range fields[i].item.AlsoRequires {
			chosen[name] = true
		}
	}
	return chosen
}

// object renders an object item into the body.
// inComputedBlock - true if the current block is a computed block, so we don't add "Computed" title within a computed block.
func (w *exampleWriter) object(item *Item, body *hclwrite.Body, inComputedBlock bool) error {
	if len(item.Variants) >= 2 {
		item = exampleVariantScope(item)
	}
	def, entity := w.def, w.entity
	alternatives, err := datasourceAlternativeAttrs(def, entity, item)
	if err != nil {
		return err
	}

	hasLookup := !entity.isResource() && def.DatasourceLookupOp() != nil
	section := sectionRequired
	for i, f := range w.fields(item, alternatives) {
		k, v := f.name, f.item
		if !inComputedBlock && f.section != section {
			section = f.section
			comment := "/* COMPUTED FIELDS"
			if section == sectionOptional {
				comment = "// OPTIONAL FIELDS"
				if hasLookup {
					comment = lookupExampleHint(def, item)
				}
			}
			if comment != "" {
				if i > 0 {
					body.AppendNewline()
				}
				body.AppendUnstructuredTokens(hclwrite.Tokens{{Type: hclsyntax.TokenComment, Bytes: []byte(comment)}})
				body.AppendNewline()
			}
		}

		if v.IsNested() && !v.RendersAsAttribute(def, entity) {
			requiredOnly := w.requiredOnly
			w.requiredOnly = requiredOnly || v.MinimalExample
			if v.IsArray() {
				v = v.Items
			}

			valBlock := hclwrite.NewBlock(k, nil)
			err := w.object(v, valBlock.Body(), section == sectionComputed || inComputedBlock)
			w.requiredOnly = requiredOnly
			if err != nil {
				return fmt.Errorf("example items error: %w", err)
			}

			// hclwrite renders an empty block on two lines
			if len(valBlock.Body().Attributes()) == 0 && len(valBlock.Body().Blocks()) == 0 {
				body.AppendUnstructuredTokens(hclwrite.Tokens{
					{Type: hclsyntax.TokenIdent, Bytes: []byte(k)},
					{Type: hclsyntax.TokenOBrace, Bytes: []byte("{"), SpacesBefore: 1},
					{Type: hclsyntax.TokenCBrace, Bytes: []byte("}")},
					{Type: hclsyntax.TokenNewline, Bytes: []byte("\n")},
				})
			} else {
				body.AppendBlock(valBlock)
			}
			continue
		}

		val, err := exampleItemValue(def, entity, v)
		if err != nil {
			return err
		}

		var tokens hclwrite.Tokens
		var comments []string
		if w.withRefs && w.refDepth != 1 && v.Ref != "" && !v.IsReadOnly(def, entity) {
			tokens, err = w.refTokens(v)
			if err != nil {
				return err
			}
			comments = append(comments, "e.g. "+string(hclwrite.TokensForValue(val).Bytes()))
		} else if jsonTokens, ok := exampleJSONTokens(val); ok {
			tokens = jsonTokens
		} else {
			tokens = hclwrite.TokensForValue(val)
			if val.Type().IsListType() {
				tokens = exampleCollectionTokens(val)
			}
		}
		if item.IsRoot() && entity.isResource() && v.ForceNew {
			comments = append(comments, "Force new")
		}
		if len(comments) > 0 {
			tokens = append(tokens, &hclwrite.Token{
				Type:  hclsyntax.TokenComment,
				Bytes: []byte("// " + strings.Join(comments, ". ")),
			})
		}

		fieldName := k
		if alternatives[k] {
			fieldName = "// " + k
		}

		body.SetAttributeRaw(fieldName, tokens)
	}

	if !inComputedBlock && section == sectionComputed {
		comment := hclwrite.Tokens{
			&hclwrite.Token{
				Type:         hclsyntax.TokenComment,
				Bytes:        []byte("*/"),
				SpacesBefore: 0,
			},
		}
		body.AppendUnstructuredTokens(comment)
		body.AppendNewline()
	}

	return nil
}

// hasRequiredFields tells whether a minimal block renders any field, see Item.MinimalExample.
func hasRequiredFields(def *Definition, entity entityType, item *Item) bool {
	if item.IsArray() {
		item = item.Items
	}
	for _, p := range item.PropertiesByEntity(entity) {
		if !p.Virtual && p.DeprecationMessage == "" && !p.DisableExample && p.IsRequired(def, entity) {
			return true
		}
	}
	return false
}

// exampleItemValue builds the cty example for an attribute: scalars, collections,
// maps, and computed nested objects (as a one-element list, matching Item.TFType).
func exampleItemValue(def *Definition, entity entityType, item *Item) (cty.Value, error) {
	switch {
	case item.IsNested():
		obj := item
		if item.IsArray() {
			obj = item.Items
		}
		attrs := make(map[string]cty.Value, len(obj.Properties))
		for _, k := range sortedKeysPriority(def, entity, obj) {
			v := obj.Properties[k]
			if v.Virtual || v.DeprecationMessage != "" || v.DisableExample {
				continue
			}
			val, err := exampleItemValue(def, entity, v)
			if err != nil {
				return cty.NilVal, err
			}
			attrs[k] = val
		}
		return cty.ListVal([]cty.Value{cty.ObjectVal(attrs)}), nil
	case item.IsScalar():
		return exampleScalarItem(refSource(def, item))
	case item.IsArray():
		// Always a list literal so the example keeps source order. Sets and lists
		// share `[...]` HCL syntax, but cty.SetVal reorders lexicographically.
		elems, err := exampleArrayElems(def, item)
		if err != nil {
			return cty.NilVal, err
		}
		return cty.ListVal(elems), nil
	case item.IsMapNested():
		// There is no Map Block thing, only Map Attribute.
		// https://developer.hashicorp.com/terraform/plugin/framework/handling-data/attributes/map-nested
		// Currently we support scalars only in map's objects,
		// because otherwise we need to learn to generate nested attributes.
		attrs := make(map[string]cty.Value)
		for k, v := range item.Items.Properties {
			if !v.IsScalar() {
				return cty.NilVal, fmt.Errorf("unsupported type %s for map %s", v.Type, item.Path())
			}
			value, err := exampleScalarItem(def, v)
			if err != nil {
				return cty.NilVal, err
			}
			attrs[k] = value
		}
		return cty.ObjectVal(map[string]cty.Value{"foo": cty.ObjectVal(attrs)}), nil
	case item.IsMap():
		value, err := exampleScalarItem(def, item.Items)
		if err != nil {
			return cty.NilVal, err
		}
		return cty.ObjectVal(map[string]cty.Value{"foo": value}), nil
	default:
		return cty.NilVal, fmt.Errorf("unknown property type %q for %s", item.Type, item.Path())
	}
}

const uuidExample = "1a2b3c4d-5e6f-4a8b-9c0d-1e2f3a4b5c6d"

// exampleListWrapWidth is the single-line length above which a list/set example
// is rendered one element per line. hclwrite.TokensForValue always emits
// collections on a single line and terraform fmt preserves it, so long lists
// (e.g. many regexes) otherwise overflow the rendered docs code block.
const exampleListWrapWidth = 80

// exampleCollectionTokens renders a list/set value on a single line when short,
// or one element per line when the single-line form would be too long.
func exampleCollectionTokens(val cty.Value) hclwrite.Tokens {
	single := hclwrite.TokensForValue(val)
	elems := val.AsValueSlice()
	if len(elems) <= 1 || len(single.Bytes()) <= exampleListWrapWidth {
		return single
	}

	tokens := hclwrite.Tokens{
		{Type: hclsyntax.TokenOBrack, Bytes: []byte("[")},
		{Type: hclsyntax.TokenNewline, Bytes: []byte("\n")},
	}
	for _, e := range elems {
		tokens = append(tokens, hclwrite.TokensForValue(e)...)
		tokens = append(tokens,
			&hclwrite.Token{Type: hclsyntax.TokenComma, Bytes: []byte(",")},
			&hclwrite.Token{Type: hclsyntax.TokenNewline, Bytes: []byte("\n")},
		)
	}
	tokens = append(tokens, &hclwrite.Token{Type: hclsyntax.TokenCBrack, Bytes: []byte("]")})
	return tokens
}

// exampleJSONTokens renders a JSON object string as jsonencode({...}), which reads better than an escaped string.
func exampleJSONTokens(val cty.Value) (hclwrite.Tokens, bool) {
	if !val.Type().Equals(cty.String) || !strings.HasPrefix(strings.TrimSpace(val.AsString()), "{") {
		return nil, false
	}

	src := []byte(val.AsString())
	t, err := ctyjson.ImpliedType(src)
	if err != nil {
		return nil, false
	}
	obj, err := ctyjson.Unmarshal(src, t)
	if err != nil {
		return nil, false
	}

	return hclwrite.TokensForFunctionCall("jsonencode", hclwrite.TokensForValue(obj)), true
}

// exampleArrayElems builds the element values for an array example. A list-valued
// example set on the array itself (e.g. example: ["a", "b"]) renders every element,
// but only when the items schema is a plain scalar. Some fields flatten an object
// list to a scalar list (e.g. billing emails keep the object's "email" property on
// the items), and their spec example is a list of objects that doesn't fit a scalar
// element; those fall back to the items example. So do items with a declared format.
func exampleArrayElems(def *Definition, item *Item) ([]cty.Value, error) {
	if list, ok := item.Example.([]any); ok && len(list) > 0 && item.Items.IsScalar() && len(item.Items.Properties) == 0 &&
		stringFormats[item.Items.Format].example == "" {
		elems := make([]cty.Value, 0, len(list))
		for _, e := range list {
			value, err := exampleScalarValue(def, item.Items, e)
			if err != nil {
				return nil, err
			}
			elems = append(elems, value)
		}
		return elems, nil
	}

	value, err := exampleScalarItem(def, item.Items)
	if err != nil {
		return nil, err
	}
	return []cty.Value{value}, nil
}

func exampleScalarItem(def *Definition, item *Item) (cty.Value, error) {
	var anyValue any
	switch {
	case !isEmpty(item.Default):
		// Default values are preferred for examples,
		// because "default" usually means "best", while "example" is just a random value.
		anyValue = item.Default
	case stringFormats[item.Format].example != "":
		// Spec examples of declared formats are often not valid values.
		anyValue = stringFormats[item.Format].example
	case !isEmpty(item.Example):
		anyValue = item.Example
	case item.Minimum > 0:
		anyValue = item.Minimum
	case item.Maximum > 0:
		anyValue = item.Maximum
	case item.IsEnum():
		anyValue = item.Enum[0]
	}

	return exampleScalarValue(def, item, anyValue)
}

// exampleScalarValue renders anyValue as the item's scalar type. When anyValue is
// nil it falls back to type-specific placeholders (used by callers that don't
// pre-resolve a value, e.g. items without an example).
func exampleScalarValue(def *Definition, item *Item, anyValue any) (cty.Value, error) {
	switch item.Type {
	case SchemaTypeString:
		if anyValue == nil {
			anyValue = "foo"
			switch {
			case item.Name == "service_name":
				for _, k := range billinggroup.ServiceTypeChoices() {
					// "kafka_connect" is better than "kafka", so it should be preferred
					if strings.Contains(def.typeName, k) {
						anyValue = "my-" + k
						break
					}
				}
			case stringFormats[itemFormat(item)].example != "":
				anyValue = stringFormats[itemFormat(item)].example
			case item.MinLength == uuidLength:
				// Too weak a signal for a validator, prefixed IDs can be 36 chars long.
				anyValue = uuidExample
			default:
				// Some placeholders that can improve the example
				placeholders := map[string]string{
					"_ip":              "192.168.1.1",
					"email":            "foo@example.com",
					"password":         "password123",
					"role":             "admin",
					"name":             "foo",
					"description":      "example description",
					"organization_id":  "org1a23f456789",
					"time":             "2021-01-01T00:00:00Z",
					"created_at":       "2021-01-01T00:00:00Z",
					"updated_at":       "2021-01-01T00:00:00Z",
					"project":          "my-project",
					"service_name":     "my-service",
					"billing_group_id": uuidExample,
				}

				for pattern, example := range placeholders {
					if strings.Contains(item.JSONName, pattern) {
						anyValue = example
						break
					}
				}
			}
		}

		return cty.StringVal(fmt.Sprint(anyValue)), nil
	case SchemaTypeBoolean:
		if anyValue == nil {
			anyValue = true
		}
		return cty.BoolVal(anyValue.(bool)), nil
	case SchemaTypeInteger:
		if anyValue == nil {
			anyValue = int64(42)
		}

		// ParseInt handles case when value is a float, e.g. "10.0".
		i, err := strconv.ParseInt(fmt.Sprint(anyValue), 10, 64)
		if err != nil {
			return cty.NilVal, fmt.Errorf(`invalid integer "%v" for %q: %w`, anyValue, item.Path(), err)
		}
		return cty.NumberIntVal(i), nil
	case SchemaTypeNumber:
		if anyValue == nil {
			anyValue = 3.14
		}

		// Minimum and maximum are integers
		f, err := strconv.ParseFloat(fmt.Sprint(anyValue), 64)
		if err != nil {
			return cty.NilVal, fmt.Errorf(`invalid number "%v" for %q: %w`, anyValue, item.Path(), err)
		}
		return cty.NumberFloatVal(f), nil
	}
	return cty.NilVal, fmt.Errorf("unknown scalar type %q for %q", item.Type, item.Path())
}

// liveExactlyOneOf returns the non-deprecated members of
// `def.Datasource.ExactlyOneOf` in YAML order. Errors when a listed name
// does not exist on the root.
func liveExactlyOneOf(def *Definition, root *Item) ([]string, error) {
	var live []string
	for _, name := range def.Datasource.ExactlyOneOf {
		p, ok := root.Properties[name]
		if !ok {
			return nil, fmt.Errorf("datasource.exactlyOneOf references unknown attribute %q on %s", name, def.typeName)
		}
		if p.DeprecationMessage == "" {
			live = append(live, name)
		}
	}
	return live, nil
}

// lookupExampleHint renders the HCL comment above the lookup block, mirroring
// the validator contract: `datasource.exactlyOneOf` when set, otherwise the
// lookup id and composedOf keys from the read op. Returns an empty string
// when fewer than two non-deprecated exactlyOneOf members remain — there's
// no real choice to advertise.
func lookupExampleHint(def *Definition, root *Item) string {
	if len(def.Datasource.ExactlyOneOf) > 0 {
		live, _ := liveExactlyOneOf(def, root)
		if len(live) < 2 {
			return ""
		}
		return fmt.Sprintf("// LOOKUP — exactly one of: %s", humanizeCodeList(live, " or "))
	}
	id := def.DatasourceLookupID()
	composedOf := def.DatasourceLookupComposedOf()
	if len(composedOf) == 1 {
		return fmt.Sprintf("// LOOKUP — provide `%s` or %s", id, humanizeCodeList(composedOf, " and "))
	}
	return fmt.Sprintf("// LOOKUP — provide `%s`, or all of: %s", id, humanizeCodeList(composedOf, " and "))
}

// exampleVariantScope keeps the attributes of the first variant, and the attributes in no variant.
func exampleVariantScope(item *Item) *Item {
	others := lo.FlatMap(item.Variants[1:], func(v *Variant, _ int) []string { return v.Attributes })
	clone := *item
	clone.Properties = lo.OmitByKeys(item.Properties, lo.Without(others, item.Variants[0].Attributes...))
	return &clone
}

// datasourceAlternativeAttrs returns root-level attribute names rendered as
// commented hints. When `datasource.exactlyOneOf` is set it is authoritative:
// every non-deprecated member except the first (the primary) becomes an
// alternative. Otherwise we fall back to the lookup op's composedOf keys.
// composedOf is intentionally ignored when exactlyOneOf is set so a key that
// appears in both (e.g. resultListLookupKeys → cloud_name and live[0]) is not
// demoted to a commented alternative, which would leave the LOOKUP block with
// no uncommented primary.
func datasourceAlternativeAttrs(def *Definition, entity entityType, item *Item) (map[string]bool, error) {
	out := make(map[string]bool)
	if entity.isResource() || !item.IsRoot() {
		return out, nil
	}
	live, err := liveExactlyOneOf(def, item)
	if err != nil {
		return nil, err
	}
	var list []string
	switch len(live) {
	case 1:
		// no alternatives if only one; leave list empty
	case 0:
		list = def.DatasourceLookupComposedOf()
	default:
		list = live[1:]
	}
	for _, name := range list {
		out[name] = true
	}
	return out, nil
}
