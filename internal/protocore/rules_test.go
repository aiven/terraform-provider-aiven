package protocore

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFormat(t *testing.T) {
	t.Parallel()

	tests := []struct {
		format Format
		value  string
		ok     bool
	}{
		{FormatCIDR, "10.0.0.0/8", true},
		{FormatCIDR, "not-a-cidr", false},
		{FormatIPv4, "10.0.0.1", true},
		{FormatIPv4, "::ffff:10.0.0.1", false},
		{FormatIPv4, "2001:db8::1", false},
		{FormatIPv4CIDR, "10.0.0.0/24", true},
		{FormatIPv4CIDR, "::ffff:10.0.0.0/120", false},
		{FormatUUID, "550e8400-e29b-41d4-a716-446655440000", true},
		{FormatUUID, "550E8400-E29B-41D4-A716-446655440000", true},
		{FormatUUID, "550e8400e29b41d4a716446655440000", false},
		{FormatUUID, "{550e8400-e29b-41d4-a716-446655440000}", false},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%s/%s", tt.format, tt.value), func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tt.ok, formats[tt.format].valid(tt.value))
		})
	}

	t.Run("unknown format", func(t *testing.T) {
		t.Parallel()
		err := (&Schema{Type: SchemaTypeString, Format: "nope"}).Check("x")
		require.EqualError(t, err, `unknown format "nope"`)
	})
}

func TestSchemaCheck(t *testing.T) {
	t.Parallel()

	objItem := func(props map[string]*Schema) *Schema {
		return &Schema{
			Type:     SchemaTypeList,
			IsObject: true,
			Items:    &Schema{Type: SchemaTypeObject, Properties: props},
		}
	}

	tests := []struct {
		name    string
		schema  *Schema
		value   any
		wantErr string
	}{
		{
			name:    "int minimum boundary ok",
			schema:  &Schema{Type: SchemaTypeInt, Minimum: "2"},
			value:   2,
			wantErr: "",
		},
		{
			name:    "int minimum boundary fail",
			schema:  &Schema{Type: SchemaTypeInt, Minimum: "2"},
			value:   1,
			wantErr: "must be at least 2",
		},
		{
			name:    "int64 minimum",
			schema:  &Schema{Type: SchemaTypeInt, Minimum: "3"},
			value:   int64(2),
			wantErr: "must be at least 3",
		},
		{
			name:    "zero minimum",
			schema:  &Schema{Type: SchemaTypeInt, Minimum: "0"},
			value:   int64(-1),
			wantErr: "must be at least 0",
		},
		{
			name:    "float64 maximum",
			schema:  &Schema{Type: SchemaTypeInt, Maximum: "10"},
			value:   float64(10.5),
			wantErr: "must be at most 10",
		},
		{
			name:    "float maximum",
			schema:  &Schema{Type: SchemaTypeFloat, Maximum: "100"},
			value:   100.5,
			wantErr: "must be at most 100",
		},
		{
			name:    "fractional minimum",
			schema:  &Schema{Type: SchemaTypeFloat, Minimum: "0.5"},
			value:   0.25,
			wantErr: "must be at least 0.5",
		},
		{
			name:    "invalid limit",
			schema:  &Schema{Type: SchemaTypeInt, Minimum: "one"},
			value:   1,
			wantErr: `invalid limit "one"`,
		},
		{
			name:    "string min length ok",
			schema:  &Schema{Type: SchemaTypeString, MinLength: 2},
			value:   "ab",
			wantErr: "",
		},
		{
			name:    "string min length fail",
			schema:  &Schema{Type: SchemaTypeString, MinLength: 2},
			value:   "a",
			wantErr: "length must be at least 2",
		},
		{
			name:    "string max length fail",
			schema:  &Schema{Type: SchemaTypeString, MaxLength: 1},
			value:   "ab",
			wantErr: "length must be at most 1",
		},
		{
			name:    "string length counts characters",
			schema:  &Schema{Type: SchemaTypeString, MaxLength: 4},
			value:   "ääää",
			wantErr: "",
		},
		{
			name:    "nil config",
			schema:  &Schema{Type: SchemaTypeObject, Properties: map[string]*Schema{"a": {Type: SchemaTypeString, Required: true}}},
			value:   map[string]any(nil),
			wantErr: "",
		},
		{
			name:    "pattern match",
			schema:  &Schema{Type: SchemaTypeString, Pattern: `^[a-z]+$`},
			value:   "abc",
			wantErr: "",
		},
		{
			name:    "pattern mismatch",
			schema:  &Schema{Type: SchemaTypeString, Pattern: `^[a-z]+$`},
			value:   "a1",
			wantErr: `must match the pattern "^[a-z]+$"`,
		},
		{
			name:    "format uuid",
			schema:  &Schema{Type: SchemaTypeString, Format: FormatUUID},
			value:   "not-a-uuid",
			wantErr: "must be a valid UUID",
		},
		{
			name:    "string enum ok",
			schema:  &Schema{Type: SchemaTypeString, Enum: []any{"a", "b"}},
			value:   "a",
			wantErr: "",
		},
		{
			name:    "string enum fail",
			schema:  &Schema{Type: SchemaTypeString, Enum: []any{"a", "b"}},
			value:   "c",
			wantErr: `must be one of "a", "b"`,
		},
		{
			name:   "float enum matches int",
			schema: &Schema{Type: SchemaTypeInt, Enum: []any{1000000.0}},
			value:  int64(1000000),
		},
		{
			name:    "float enum message without exponent",
			schema:  &Schema{Type: SchemaTypeInt, Enum: []any{1000000.0}},
			value:   int64(1),
			wantErr: "must be one of 1000000",
		},
		{
			name:    "int enum int64",
			schema:  &Schema{Type: SchemaTypeInt, Enum: []any{1, 2}},
			value:   int64(1),
			wantErr: "",
		},
		{
			name:    "int enum float64 fail",
			schema:  &Schema{Type: SchemaTypeInt, Enum: []any{1, 2}},
			value:   float64(3),
			wantErr: "must be one of 1, 2",
		},
		{
			name: "list min items",
			schema: &Schema{
				Type:     SchemaTypeList,
				MinItems: 2,
				Items:    &Schema{Type: SchemaTypeString},
			},
			value:   []any{"a"},
			wantErr: "item count must be at least 2",
		},
		{
			name: "list max items",
			schema: &Schema{
				Type:     SchemaTypeList,
				MaxItems: 1,
				Items:    &Schema{Type: SchemaTypeString},
			},
			value:   []any{"a", "b"},
			wantErr: "item count must be at most 1",
		},
		{
			name: "list item enum",
			schema: &Schema{
				Type:  SchemaTypeList,
				Items: &Schema{Type: SchemaTypeString, Enum: []any{"on", "off"}},
			},
			value:   []any{"on", "bad"},
			wantErr: "1: must be one of \"on\", \"off\"",
		},
		{
			name: "map value rules",
			schema: &Schema{
				Type:  SchemaTypeMap,
				Items: &Schema{Type: SchemaTypeString, MinLength: 2},
			},
			value:   map[string]any{"k": "a"},
			wantErr: "k: length must be at least 2",
		},
		{
			name: "nested object path",
			schema: &Schema{
				Type: SchemaTypeObject,
				Properties: map[string]*Schema{
					"block": objItem(map[string]*Schema{
						"name": {Type: SchemaTypeString, MinLength: 3},
					}),
				},
			},
			value: map[string]any{
				"block": []any{map[string]any{"name": "ab"}},
			},
			wantErr: "block.0.name: length must be at least 3",
		},
		{
			name:    "null scalar passes",
			schema:  &Schema{Type: SchemaTypeString, MinLength: 3},
			value:   Null,
			wantErr: "",
		},
		{
			name:    "unknown scalar passes",
			schema:  &Schema{Type: SchemaTypeString, MinLength: 3},
			value:   Unknown,
			wantErr: "",
		},
		{
			name:    "nil scalar passes",
			schema:  &Schema{Type: SchemaTypeString, MinLength: 3},
			value:   nil,
			wantErr: "",
		},
		{
			name: "required property missing",
			schema: &Schema{
				Type: SchemaTypeObject,
				Properties: map[string]*Schema{
					"needed": {Type: SchemaTypeString, Required: true},
				},
			},
			value:   map[string]any{},
			wantErr: "needed: is required",
		},
		{
			name: "required on is object item property",
			schema: &Schema{
				Type: SchemaTypeObject,
				Properties: map[string]*Schema{
					"block": objItem(map[string]*Schema{
						"name": {Type: SchemaTypeString, Required: true},
					}),
				},
			},
			value: map[string]any{
				"block": []any{map[string]any{}},
			},
			wantErr: "block.0.name: is required",
		},
		{
			name: "required object missing",
			schema: &Schema{
				Type: SchemaTypeObject,
				Properties: map[string]*Schema{
					"block": {Type: SchemaTypeList, IsObject: true, Items: &Schema{Type: SchemaTypeObject, Required: true}},
				},
			},
			value:   map[string]any{},
			wantErr: "block: is required",
		},
		{
			name: "required object empty",
			schema: &Schema{
				Type: SchemaTypeObject,
				Properties: map[string]*Schema{
					"block": {Type: SchemaTypeList, IsObject: true, Items: &Schema{Type: SchemaTypeObject, Required: true}},
				},
			},
			value:   map[string]any{"block": []any{}},
			wantErr: "block: is required",
		},
		{
			name: "required property null",
			schema: &Schema{
				Type:       SchemaTypeObject,
				Properties: map[string]*Schema{"needed": {Type: SchemaTypeString, Required: true}},
			},
			value:   map[string]any{"needed": Null},
			wantErr: "needed: is required",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := tt.schema.Check(tt.value)
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.EqualError(t, err, tt.wantErr)
		})
	}
}

func TestSchemaCheckGroups(t *testing.T) {
	t.Parallel()

	root := func(props map[string]*Schema) *Schema {
		return &Schema{Type: SchemaTypeObject, Properties: props}
	}

	tests := []struct {
		name    string
		schema  *Schema
		value   map[string]any
		wantErr string
	}{
		{
			name: "conflicts with both set once",
			schema: root(map[string]*Schema{
				"a": {Type: SchemaTypeString, ConflictsWith: []string{"b"}},
				"b": {Type: SchemaTypeString, ConflictsWith: []string{"a"}},
			}),
			value:   map[string]any{"a": "1", "b": "2"},
			wantErr: "a: can't be set with b",
		},
		{
			name: "also requires missing",
			schema: root(map[string]*Schema{
				"a": {Type: SchemaTypeString, AlsoRequires: []string{"b"}},
				"b": {Type: SchemaTypeString},
			}),
			value:   map[string]any{"a": "1"},
			wantErr: "a: requires b",
		},
		{
			name: "exactly one of none set",
			schema: root(map[string]*Schema{
				"a": {Type: SchemaTypeString, ExactlyOneOf: []string{"b"}},
				"b": {Type: SchemaTypeString},
			}),
			value:   map[string]any{},
			wantErr: "a: exactly one of a, b must be set, got 0",
		},
		{
			name: "exactly one of two set",
			schema: root(map[string]*Schema{
				"a": {Type: SchemaTypeString, ExactlyOneOf: []string{"b"}},
				"b": {Type: SchemaTypeString},
			}),
			value:   map[string]any{"a": "1", "b": "2"},
			wantErr: "a: exactly one of a, b must be set, got 2",
		},
		{
			name: "exactly one of one set",
			schema: root(map[string]*Schema{
				"a": {Type: SchemaTypeString, ExactlyOneOf: []string{"b"}},
				"b": {Type: SchemaTypeString},
			}),
			value:   map[string]any{"a": "1"},
			wantErr: "",
		},
		{
			name: "exactly one of an empty block",
			schema: root(map[string]*Schema{
				"a": {Type: SchemaTypeString, ExactlyOneOf: []string{"b"}},
				"b": {Type: SchemaTypeList, IsObject: true, Items: &Schema{Type: SchemaTypeObject}},
			}),
			value:   map[string]any{"a": "1", "b": []any{}},
			wantErr: "",
		},
		{
			name: "exactly one of skipped when unknown",
			schema: root(map[string]*Schema{
				"a": {Type: SchemaTypeString, ExactlyOneOf: []string{"b"}},
				"b": {Type: SchemaTypeString},
			}),
			value:   map[string]any{"a": Unknown, "b": "2"},
			wantErr: "",
		},
		{
			name: "at least one of none set",
			schema: root(map[string]*Schema{
				"a": {Type: SchemaTypeString, AtLeastOneOf: []string{"b"}},
				"b": {Type: SchemaTypeString},
			}),
			value:   map[string]any{},
			wantErr: "a: at least one of a, b must be set",
		},
		{
			name: "at least one of one set",
			schema: root(map[string]*Schema{
				"a": {Type: SchemaTypeString, AtLeastOneOf: []string{"b"}},
				"b": {Type: SchemaTypeString},
			}),
			value:   map[string]any{"b": "2"},
			wantErr: "",
		},
		{
			name: "null counts as unset for groups",
			schema: root(map[string]*Schema{
				"a": {Type: SchemaTypeString, ExactlyOneOf: []string{"b"}},
				"b": {Type: SchemaTypeString},
			}),
			value:   map[string]any{"a": Null, "b": "2"},
			wantErr: "",
		},
		{
			name: "empty string counts as set",
			schema: root(map[string]*Schema{
				"a": {Type: SchemaTypeString, ExactlyOneOf: []string{"b"}},
				"b": {Type: SchemaTypeString},
			}),
			value:   map[string]any{"a": "", "b": "2"},
			wantErr: "a: exactly one of a, b must be set, got 2",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := tt.schema.Check(tt.value)
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.EqualError(t, err, tt.wantErr)
		})
	}

	// Both sides declare ConflictsWith; the message must appear once in the join.
	t.Run("conflicts deduplicated in join", func(t *testing.T) {
		t.Parallel()
		sch := root(map[string]*Schema{
			"a": {Type: SchemaTypeString, ConflictsWith: []string{"b"}},
			"b": {Type: SchemaTypeString, ConflictsWith: []string{"a"}},
		})
		err := sch.Check(map[string]any{"a": "1", "b": "2"})
		require.Error(t, err)
		require.Equal(t, 1, strings.Count(err.Error(), "can't be set with"))
	})
}
