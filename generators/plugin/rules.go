package main

import (
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/dave/jennifer/jen"
	"github.com/samber/lo"
)

type stringFormatSpec struct {
	protocoreFormat string         // protocore.Format constant
	hint            string         // doc hint, skipped when the description matches documented
	documented      *regexp.Regexp // matches descriptions that already explain the format
	example         string         // wins over spec examples when the format is declared
}

var stringFormats = map[StringFormat]stringFormatSpec{
	StringFormatCIDR: {
		protocoreFormat: "FormatCIDR",
		hint:            "Must be a valid CIDR block, for example `10.0.0.0/24`.",
		documented:      regexp.MustCompile(`\b\d{1,3}(\.\d{1,3}){3}\b|[0-9a-fA-F]{1,4}::`),
		example:         "10.0.0.0/24",
	},
	StringFormatIPv4: {
		protocoreFormat: "FormatIPv4",
		hint:            "Must be a valid IPv4 address.",
		documented:      regexp.MustCompile(`(?i)\bipv4\b`),
		example:         "10.20.30.40",
	},
	StringFormatIPv4CIDR: {
		protocoreFormat: "FormatIPv4CIDR",
		hint:            "Must be a valid IPv4 CIDR block, for example `10.0.0.0/24`.",
		documented:      regexp.MustCompile(`\b\d{1,3}(\.\d{1,3}){3}\b`),
		example:         "10.0.0.0/24",
	},
	StringFormatUUID: {
		protocoreFormat: "FormatUUID",
		hint:            "Must be a valid UUID.",
		documented:      regexp.MustCompile(`(?i)uuid`),
		example:         uuidExample,
	},
}

// itemFormat returns the declared format, or guesses it from the name of a string field.
func itemFormat(item *Item) StringFormat {
	switch {
	case item.Format != "":
		return item.Format
	case item.Type != SchemaTypeString:
		return ""
	case item.Name == "uuid":
		return StringFormatUUID
	case strings.Contains(item.Name, "cidr") && item.MaxLength == ipv4CIDRMaxLength:
		return StringFormatIPv4CIDR
	case strings.Contains(item.Name, "cidr"):
		return StringFormatCIDR
	}
	return ""
}

const (
	uuidLength        = 36
	ipv4CIDRMaxLength = len("255.255.255.255/32")
)

// hasStringFormat reports whether the item gets a format validator, which supersedes length limits.
func hasStringFormat(item *Item) bool {
	_, ok := stringFormats[itemFormat(item)]
	return ok
}

// itemRules are the config checks of an item, which genSchemaInternal renders as protocore.Schema rules.
type itemRules struct {
	minimum, maximum     json.Number
	minLength, maxLength int
	minItems, maxItems   int
	pattern              string
	format               StringFormat
	enum                 []any

	conflictsWith, exactlyOneOf, atLeastOneOf, alsoRequires []string
}

func newItemRules(def *Definition, entity entityType, item *Item) itemRules {
	r := itemRules{
		minItems: max(item.MinItems, 0),
		maxItems: max(item.MaxItems, 0),
		enum:     item.Enum,
	}
	if item.Type == SchemaTypeInteger || item.Type == SchemaTypeNumber {
		r.minimum, r.maximum = item.Minimum, item.Maximum
	}
	if item.Type == SchemaTypeString {
		// A scalar field overridden to an array/set may carry a stray maxLength. A format supersedes it.
		if hasStringFormat(item) {
			r.format = itemFormat(item)
		} else {
			r.minLength, r.maxLength = max(item.MinLength, 0), max(item.MaxLength, 0)
		}
		if isValidRegex(item.Pattern) {
			r.pattern = item.Pattern
		}
	}
	if entity.isResource() && item.IsObject() {
		// todo: drop for objects in v5.0.0, see Item.TFType.
		r.maxItems = 1
	}

	r.exactlyOneOf = item.ExactlyOneOf
	r.atLeastOneOf = item.AtLeastOneOf
	r.alsoRequires = item.AlsoRequires

	// Other tools don't expose a Terraform-only field, so the shared members of its groups carry them too.
	if entity.isResource() && !terraformOnly(item) {
		siblings := item.Parent.PropertiesByEntity(entity)
		for _, name := range slices.Sorted(maps.Keys(siblings)) {
			s := siblings[name]
			if !terraformOnly(s) {
				continue
			}
			if slices.Contains(s.ExactlyOneOf, item.Name) {
				r.exactlyOneOf = lo.Uniq(slices.Concat(r.exactlyOneOf, []string{s.Name}, s.ExactlyOneOf))
			}
			if slices.Contains(s.AtLeastOneOf, item.Name) {
				r.atLeastOneOf = lo.Uniq(slices.Concat(r.atLeastOneOf, []string{s.Name}, s.AtLeastOneOf))
			}
		}
	}

	// Overlap with ExactlyOneOf is suppressed; mirrored in fmtDescription.
	exactly := r.exactlyOneOf
	if !entity.isResource() && item.IsRootProperty() && slices.Contains(def.Datasource.ExactlyOneOf, item.Name) {
		exactly = def.Datasource.ExactlyOneOf
	}
	r.conflictsWith = lo.Without(item.ConflictsWith, exactly...)
	return r
}

// terraformOnly reports whether only Terraform exposes the field, see protocore.Schema.TerraformOnly.
func terraformOnly(item *Item) bool {
	if item.Virtual || item.WriteOnly || item.DeprecationMessage != "" && item.AppearsIn == 0 {
		return true
	}
	return item.Parent != nil && lo.SomeBy(lo.Values(item.Parent.Properties), func(s *Item) bool {
		return s.WriteOnly && (slices.Contains(s.AlsoRequires, item.Name) || slices.Contains(item.AlsoRequires, s.Name))
	})
}

// validatesConfig reports whether the item gets config rules: a computed field isn't configured.
// Resource object blocks are always singletons even when rendered as ListNestedBlock for SDKv2 compatibility.
func validatesConfig(def *Definition, entity entityType, item *Item) bool {
	if item.RendersAsAttribute(def, entity) {
		return false
	}
	return !item.IsReadOnly(def, entity) || entity.isResource() && item.IsObject()
}

// schemaParams renders the rules as protocore.Schema fields.
func (r itemRules) schemaParams() jen.Dict {
	params := jen.Dict{}
	if r.minimum != "" {
		params[jen.Id("Minimum")] = jen.Lit(r.minimum.String())
	}
	if r.maximum != "" {
		params[jen.Id("Maximum")] = jen.Lit(r.maximum.String())
	}
	ints := map[string]int{
		"MinLength": r.minLength,
		"MaxLength": r.maxLength,
		"MinItems":  r.minItems,
		"MaxItems":  r.maxItems,
	}
	for name, v := range ints {
		if v > 0 {
			params[jen.Id(name)] = jen.Lit(v)
		}
	}
	if r.pattern != "" {
		params[jen.Id("Pattern")] = jen.Lit(r.pattern)
	}
	if r.format != "" {
		params[jen.Id("Format")] = jen.Qual(protocorePackage, stringFormats[r.format].protocoreFormat)
	}
	if len(r.enum) > 0 {
		params[jen.Id("Enum")] = enumValues(r.enum)
	}
	for name, list := range r.groups() {
		if len(list) > 0 {
			params[jen.Id(name)] = jen.Index().String().Values(lo.Map(list, func(v string, _ int) jen.Code {
				return jen.Lit(v)
			})...)
		}
	}
	return params
}

// groups returns the field groups by their protocore.Schema and validator names.
func (r itemRules) groups() map[string][]string {
	return map[string][]string{
		"ConflictsWith": r.conflictsWith,
		"ExactlyOneOf":  r.exactlyOneOf,
		"AtLeastOneOf":  r.atLeastOneOf,
		"AlsoRequires":  r.alsoRequires,
	}
}

// groupValidators renders the field groups as Terraform validators. A data source gets them so,
// as its lookup is Terraform's only, see genSchemaInternal.
func (r itemRules) groupValidators(item *Item) []jen.Code {
	pkg := getTypedImport(item.Type, validatorTypedImport)
	groups := r.groups()
	codes := make([]jen.Code, 0, len(groups))
	for _, name := range sortedKeys(groups) {
		if len(groups[name]) == 0 {
			continue
		}
		paths := lo.Map(groups[name], func(v string, _ int) jen.Code {
			return jen.Qual(pathPackage, "MatchRelative").Call().Dot("AtParent").Call().Dot("AtName").Call(jen.Lit(v))
		})
		codes = append(codes, jen.Qual(pkg, name).Call(paths...))
	}
	return codes
}

// enumValues renders values sorted and without duplicates.
func enumValues(values []any) jen.Code {
	return jen.Index().Any().Values(lo.Map(distinct(values...), func(v any, _ int) jen.Code {
		return jen.Lit(v)
	})...)
}
