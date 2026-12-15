package protocore

import (
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/samber/lo"
)

// Format is a string format of Schema.Format.
type Format string

const (
	FormatCIDR     Format = "cidr"
	FormatIPv4     Format = "ipv4"
	FormatIPv4CIDR Format = "ipv4-cidr"
	FormatUUID     Format = "uuid"
)

// reUUID accepts only the canonical form the API returns. google/uuid also accepts
// braced, urn and unhyphenated forms, which would diff against the API value.
var reUUID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// formats name and check the formats. IPv4 formats reject IPv4-mapped IPv6 values, e.g. "::ffff:10.0.0.1".
var formats = map[Format]struct {
	name  string
	valid func(string) bool
}{
	FormatCIDR: {"CIDR", func(v string) bool {
		_, _, err := net.ParseCIDR(v)
		return err == nil
	}},
	FormatIPv4: {"IPv4 address", func(v string) bool {
		a, err := netip.ParseAddr(v)
		return err == nil && a.Is4()
	}},
	FormatIPv4CIDR: {"IPv4 CIDR", func(v string) bool {
		p, err := netip.ParsePrefix(v)
		return err == nil && p.Addr().Is4()
	}},
	FormatUUID: {"UUID", reUUID.MatchString},
}

var patterns sync.Map // pattern to *regexp.Regexp

// RuleError is a rule a configuration value breaks, see Schema.Check.
type RuleError struct {
	Path    string // e.g. "block.0.name", empty for the root
	Message string
}

func (e *RuleError) Error() string {
	if e.Path == "" {
		return e.Message
	}
	return e.Path + ": " + e.Message
}

// RuleErrors are the rules a configuration breaks, see Schema.Check.
type RuleErrors []*RuleError

func (e RuleErrors) Error() string {
	return strings.Join(lo.Map(e, func(e *RuleError, _ int) string { return e.Error() }), "\n")
}

// Check returns the rules v breaks as RuleErrors. v is a configuration value: a map for an object or
// a map, a slice for a list or a set. Null and unknown values pass, and so do the groups that have
// an unknown member, as in Terraform.
func (s *Schema) Check(v any) error {
	var errs RuleErrors
	s.check("", v, &errs)
	if len(errs) == 0 {
		return nil
	}
	return errs
}

func (s *Schema) check(path string, v any, errs *RuleErrors) {
	if _, ok := v.(Marker); ok || v == nil {
		return
	}

	fail := func(format string, args ...any) {
		*errs = append(*errs, &RuleError{Path: path, Message: fmt.Sprintf(format, args...)})
	}

	switch s.Type {
	case SchemaTypeObject:
		m, ok := v.(map[string]any)
		if !ok || m == nil {
			return
		}
		*errs = append(*errs, s.checkGroups(path, m)...)
		for _, name := range slices.Sorted(maps.Keys(s.Properties)) {
			prop := s.Properties[name]
			// An object is a list of one, which its items' Required is about.
			required := prop.Required || prop.IsObject && prop.Items.Required
			if required && absent(prop, m[name]) {
				*errs = append(*errs, &RuleError{Path: joinPath(path, name), Message: "is required"})
				continue
			}
			prop.check(joinPath(path, name), m[name], errs)
		}
	case SchemaTypeList, SchemaTypeSet:
		l, ok := v.([]any)
		if !ok {
			return
		}
		s.checkItems(len(l), fail)
		for i, el := range l {
			s.Items.check(joinPath(path, strconv.Itoa(i)), el, errs)
		}
	case SchemaTypeMap:
		m, ok := v.(map[string]any)
		if !ok {
			return
		}
		s.checkItems(len(m), fail)
		for _, k := range slices.Sorted(maps.Keys(m)) {
			s.Items.check(joinPath(path, k), m[k], errs)
		}
	default:
		s.checkScalar(v, fail)
	}
}

func (s *Schema) checkItems(n int, fail func(string, ...any)) {
	if s.MinItems > 0 && n < s.MinItems {
		fail("item count must be at least %d", s.MinItems)
	}
	if s.MaxItems > 0 && n > s.MaxItems {
		fail("item count must be at most %d", s.MaxItems)
	}
}

func (s *Schema) checkScalar(v any, fail func(string, ...any)) {
	if len(s.Enum) > 0 && !slices.ContainsFunc(s.Enum, func(e any) bool { return valueString(e) == valueString(v) }) {
		fail("must be one of %s", quoteAll(s.Enum))
	}

	if v, ok := v.(string); ok {
		n := utf8.RuneCountInString(v)
		if s.MinLength > 0 && n < s.MinLength {
			fail("length must be at least %d", s.MinLength)
		}
		if s.MaxLength > 0 && n > s.MaxLength {
			fail("length must be at most %d", s.MaxLength)
		}
		if s.Pattern != "" {
			re, err := compilePattern(s.Pattern)
			switch {
			case err != nil:
				fail("invalid pattern %q: %s", s.Pattern, err)
			case !re.MatchString(v):
				fail("must match the pattern %q", s.Pattern)
			}
		}
		if s.Format != "" {
			f, ok := formats[s.Format]
			switch {
			case !ok:
				fail("unknown format %q", s.Format)
			case !f.valid(v):
				fail("must be a valid %s", f.name)
			}
		}
	}
	if n, ok := number(v); ok {
		bound := func(b json.Number, broken func(float64) bool, format string) {
			if b == "" {
				return
			}
			f, err := b.Float64()
			switch {
			case err != nil:
				fail("invalid limit %q", b)
			case broken(f):
				fail(format, b)
			}
		}
		bound(s.Minimum, func(m float64) bool { return n < m }, "must be at least %s")
		bound(s.Maximum, func(m float64) bool { return n > m }, "must be at most %s")
	}
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case float64:
		return n, true
	}
	return 0, false
}

// valueString formats a number without an exponent, so the generated float enum 1e+06 equals 1000000.
func valueString(v any) string {
	if n, ok := number(v); ok {
		return strconv.FormatFloat(n, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}

// absent tells if a configuration value of prop is unset: null, or an empty block.
func absent(prop *Schema, v any) bool {
	if l, ok := v.([]any); ok && prop != nil && prop.IsObject {
		return len(l) == 0
	}
	return v == nil || v == Null
}

// checkGroups returns the broken groups of the properties of an object, each once, on the path of
// its first field.
func (s *Schema) checkGroups(path string, m map[string]any) RuleErrors {
	set := func(name string) bool {
		return m[name] != Unknown && !absent(s.Properties[name], m[name])
	}
	unknown := func(names ...string) bool {
		return slices.ContainsFunc(names, func(name string) bool { return m[name] == Unknown })
	}

	var errs RuleErrors
	report := func(name, format string, args ...any) {
		err := &RuleError{Path: joinPath(path, name), Message: fmt.Sprintf(format, args...)}
		if !slices.ContainsFunc(errs, func(e *RuleError) bool { return *e == *err }) {
			errs = append(errs, err)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(s.Properties)) {
		prop := s.Properties[name]
		if set(name) {
			for _, other := range prop.ConflictsWith {
				if set(other) {
					pair := []string{name, other}
					slices.Sort(pair)
					report(pair[0], "can't be set with %s", pair[1])
				}
			}
			for _, other := range prop.AlsoRequires {
				if !set(other) && !unknown(other) {
					report(name, "requires %s", other)
				}
			}
		}
		if group := groupOf(name, prop.ExactlyOneOf); group != nil && !unknown(group...) {
			if n := lo.CountBy(group, set); n != 1 {
				report(group[0], "exactly one of %s must be set, got %d", strings.Join(group, ", "), n)
			}
		}
		if group := groupOf(name, prop.AtLeastOneOf); group != nil && !unknown(group...) && lo.CountBy(group, set) == 0 {
			report(group[0], "at least one of %s must be set", strings.Join(group, ", "))
		}
	}
	return errs
}

// groupOf returns the sorted names of name and others, or nil without others.
func groupOf(name string, others []string) []string {
	if len(others) == 0 {
		return nil
	}
	group := append([]string{name}, others...)
	slices.Sort(group)
	return slices.Compact(group)
}

func compilePattern(pattern string) (*regexp.Regexp, error) {
	if re, ok := patterns.Load(pattern); ok {
		return re.(*regexp.Regexp), nil
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}
	patterns.Store(pattern, re)
	return re, nil
}

func quoteAll(values []any) string {
	quoted := make([]string, len(values))
	for i, v := range values {
		if s, ok := v.(string); ok {
			quoted[i] = strconv.Quote(s)
		} else {
			quoted[i] = valueString(v)
		}
	}
	return strings.Join(quoted, ", ")
}

func joinPath(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}
