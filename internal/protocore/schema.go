package protocore

import (
	"encoding/json"
	"fmt"
)

type SchemaType string

const (
	SchemaTypeString SchemaType = "string"
	SchemaTypeFloat  SchemaType = "float"
	SchemaTypeInt    SchemaType = "int"
	SchemaTypeBool   SchemaType = "bool"
	SchemaTypeList   SchemaType = "list"
	SchemaTypeSet    SchemaType = "set"
	SchemaTypeMap    SchemaType = "map"
	SchemaTypeObject SchemaType = "object"
)

func (t SchemaType) IsPrimitive() bool {
	switch t {
	case SchemaTypeString, SchemaTypeFloat, SchemaTypeInt, SchemaTypeBool:
		return true
	}
	return false
}

// Schema simplified schema similar to OpenAPI spec.
// Used internally to perform data normalization and validation,
// because TF schemas have different types for resource and datasource,
// they use blocks and attributes.
type Schema struct {
	Type       SchemaType
	Properties map[string]*Schema
	Items      *Schema

	// Description is the field's Markdown documentation, worded for any client.
	Description string

	// Sensitive fields hold secrets that clients must not show, e.g., a password.
	Sensitive bool

	// Computed fields are allowed to be read from the state.
	Computed bool

	// ReadOnly fields are computed and can't be set in the configuration, e.g., service_host.
	ReadOnly bool

	// In SDKv2, an object schema is represented as a list containing a single object.
	// The path syntax reflects this, using indices such as "foo.0.bar", where "bar" is a property of the single object, accessed via index 0.
	// This flag distinguishes between a direct object and a list containing one object, which is important for marshaling.
	IsObject bool

	// IsAttribute marks a collection rendered as a computed attribute instead of a block.
	// Unlike a block, it may hold values the configuration doesn't declare.
	IsAttribute bool

	// If true, the field value cannot be zero (i.e., it has a minimum, minLength, or minItems > 0).
	// In SDKv2, the state may contain empty values that should not be sent to the API.
	// Because we can't distinguish between zero values and missing values in the SDKv2 state,
	// this flag allows such cases to be ignored.
	ZeroNotAllowed bool

	// Required fields can't be null in the configuration. Unless Nullable, the API doesn't return null either,
	// so their "" is kept in the state, e.g., a tag value. The client decodes a null string as "".
	Required bool
	Nullable bool

	// Default is the API default of a user config list item field, which an update without the field restores,
	// see UserConfigItemsPlanModifier.
	Default any

	// IsUserConfig marks a user config block of a resource. The API merges it on update: the options missing
	// in the request keep their values, so removing its nested blocks changes only the state, see UserConfigChanges.
	IsUserConfig bool

	// HoistedFrom names the API object of a root field, e.g. "access_control".
	// Expand nests the field under it after the modifiers, Flatten lifts it before them.
	HoistedFrom string

	// JSONName is the API name of a user config option named differently,
	// e.g., "ip_filter" for "ip_filter_string", or "pg_stat_statements.track" for "pg_stat_statements__dot__track".
	JSONName string

	// CreateOnly fields are sent on create only, e.g., the admin_password option.
	// Changing a root one updates only the state, e.g., default_acl.
	CreateOnly bool

	// WriteOnly fields are always null in the plan and the state, so Get reads them from the config.
	WriteOnly bool

	// TerraformOnly fields aren't exposed to other tools, not even as input: the composed id,
	// a write-only field and the fields required with it, and a deprecated field the API doesn't have.
	// No other field may require one, see PROTOCORE.md.
	TerraformOnly bool

	// The rules below check the configuration, see Check. An empty or zero limit is no limit.
	Minimum   json.Number // of a number, as the spec writes it
	Maximum   json.Number
	MinLength int // in characters
	MaxLength int
	MinItems  int
	MaxItems  int
	Pattern   string
	Format    Format
	Enum      []any

	// The groups name sibling fields: ConflictsWith can't be set with this field, AlsoRequires must be;
	// exactly one (ExactlyOneOf) or at least one (AtLeastOneOf) of this field and the named ones must be set.
	ConflictsWith []string
	ExactlyOneOf  []string
	AtLeastOneOf  []string
	AlsoRequires  []string

	// ForceNew fields can't change after creation: Terraform plans a replacement, Update fails.
	ForceNew bool
}

// IsDefault tells if v, a string, bool or number, is the field's Default.
func (s *Schema) IsDefault(v any) bool {
	if s == nil || s.Default == nil {
		return false
	}
	switch v.(type) {
	case string, bool, int, int64, float64:
		// Sprint compares across numeric types: the default is an int or a float64, the value an int64.
		return fmt.Sprint(v) == fmt.Sprint(s.Default)
	}
	return false
}
