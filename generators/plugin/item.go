package main

import (
	"fmt"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/ettle/strcase"
	"gopkg.in/yaml.v3"
)

// AppearsIn is a bitmask for the field appearance (request, response, etc.)
type AppearsIn uint

const (
	CreateHandler AppearsIn = 1 << iota
	ReadHandler
	UpdateHandler
	DeleteHandler
	PathParameter
	RequestBody
	ResponseBody
)

func (a AppearsIn) Contains(other AppearsIn) bool {
	return other > 0 && a&other == other
}

func listSources() []AppearsIn {
	return []AppearsIn{
		PathParameter,
		RequestBody,
		ResponseBody,
	}
}

type OperationType string

const (
	OperationCreate OperationType = "create"
	OperationRead   OperationType = "read"
	OperationUpdate OperationType = "update"
	OperationDelete OperationType = "delete"
)

func listOperationTypes() []OperationType {
	return []OperationType{
		OperationCreate,
		OperationRead,
		OperationUpdate,
		OperationDelete,
	}
}

func operationToHandler() map[OperationType]AppearsIn {
	return map[OperationType]AppearsIn{
		OperationCreate: CreateHandler,
		OperationRead:   ReadHandler,
		OperationUpdate: UpdateHandler,
		OperationDelete: DeleteHandler,
	}
}

type OperationID string

type Operation struct {
	ID                   OperationID       `yaml:"id"`
	Type                 OperationType     `yaml:"type"`
	DisableView          bool              `yaml:"disableView"`
	DatasourceLookup     bool              `yaml:"datasourceLookup"`     // Inline this read op as the data source readView's id-empty branch (lookup by alternative key). Not wired into resource views.
	ResultIDField        string            `yaml:"resultIDField"`        // Go field name on the lookup result item that holds the primary id. When set on a datasourceLookup op, the lookup resolves the id and control falls through to the canonical read body in the same readView.
	ResultKey            string            `yaml:"resultKey"`            // E.g.: {errors: [], result: {}} - extract "result"
	ResultKeyField       string            `yaml:"resultKeyField"`       // Go field name on the client response struct to drill into before further processing. Combined with resultListLookupKeys it points at the list to search; otherwise it points at the inner object to flatten. E.g.: "Aws" emits d.Flatten(rsp.Aws).
	ResultListLookupKeys map[string]string `yaml:"resultListLookupKeys"` // When the response is a list, these keys are used to locate the correct item
	// When the API response is not an object (e.g., a primitive or array), wrap it into a map using this key.
	ResultToKey string `yaml:"resultToKey"`
	// Request fields always sent with these values, e.g. the discriminator of a polymorphic endpoint.
	// A field kept in the schema is computed-only.
	FixedValues map[string]string `yaml:"fixedValues"`

	// QueryParams are sent with every call.
	QueryParams map[string]string `yaml:"queryParams"`

	// IncludeSecrets sends include_secrets with protocore.IncludeSecrets.
	IncludeSecrets bool `yaml:"includeSecrets"`

	Request  *OASchema
	Response *OASchema

	// Pagination follows the next page cursor and reads all pages, see resolvePagination.
	Pagination *Pagination `yaml:"pagination"`
}

type Pagination struct {
	ItemsKey      string `yaml:"-"`             // The only response field besides NextField and the remove list, e.g. billing_groups
	NextField     string `yaml:"nextField"`     // The response field with the next page cursor, e.g. next
	CursorParam   string `yaml:"cursorParam"`   // The query parameter that takes NextField, e.g. cursor
	PageSizeParam string `yaml:"pageSizeParam"` // Optional, e.g. limit
	PageSize      int    `yaml:"pageSize"`      // Sent in pageSizeParam, see resolvePageSize
}

type Operations []*Operation

// AppearsInID returns the AppearsIn bitmask for a given operation ID and handler type and source (such as PathParameter, RequestBody, or ResponseBody).
// Example: o.AppearsInID("FooReadOperationID", ReadHandler, PathParameter) will include:
//  1. The handler bit (e.g., ReadHandler) for this operation,
//  2. The source bit (e.g., PathParameter),
//  3. A unique bit specific to this operation ID and handler type and source, allowing fine-grained distinction.
//
// This enables querying for all sources of a type (like all path parameters) for a given operation ID and handler type,
// or isolating those associated with a particular operation ID and handler type.
// Different operations may define different sets of parameters, hence we need to distinguish them.
func (o Operations) AppearsInID(operationID OperationID, handler OperationType, source AppearsIn) AppearsIn {
	operationIndex := slices.IndexFunc(o, func(op *Operation) bool {
		return op.ID == operationID && op.Type == handler
	})

	sources := listSources()                            // PathParameter, RequestBody, ResponseBody
	generic := len(sources) + len(listOperationTypes()) // Reserved bits for generic bits: sources and generic handlers

	// Offset: [generic...create...read:path...update...delete...]
	// ---------------------------------^
	operationBucket := operationIndex * len(sources)
	bitOffset := generic + operationBucket + slices.Index(sources, source)
	if bitOffset > 63 {
		panic(fmt.Sprintf("bitOffset overflow %s: generic=%d, bitOffset=%d", operationID, generic, bitOffset))
	}

	// E.g.: [generic(CreateHandler, ResponseBody), create(OperationSpecificResponse)]
	return operationToHandler()[o[operationIndex].Type] | source | (1 << bitOffset)
}

// handlerMask ORs the AppearsInID bits of every matching op: generic
// handler/source bits plus one unique bit per op. Used by AppearsInHandler.
func (o Operations) handlerMask(handler OperationType, source AppearsIn) AppearsIn {
	var mask AppearsIn
	for _, op := range o {
		if op.Type == handler {
			mask |= o.AppearsInID(op.ID, handler, source)
		}
	}
	return mask
}

// AppearsInHandler reports whether itemBits appears in at least one op of the
// given handler and source. AND with handlerMask, then strip the generic bits
// that every matching op shares — a non-zero remainder means a per-op bit
// survived.
//
// Example: ops = [FooCreate, FooRead, FooAuxRead]. A field only in FooRead's
// response has {ReadHandler, ResponseBody, fooReadResBit}. AppearsInHandler
// with (Read, ResponseBody) returns true (fooReadResBit survives). The
// alternative itemBits.Contains(handlerMask(...)) would also require
// fooAuxReadResBit and wrongly return false.
func (o Operations) AppearsInHandler(itemBits AppearsIn, handler OperationType, source AppearsIn) bool {
	return itemBits&o.handlerMask(handler, source)&^(operationToHandler()[handler]|source) != 0
}

type Scope struct {
	OpenAPI     *OpenAPIDoc
	Definition  *Definition
	CurrentMeta *SchemaMeta

	// userConfigs are the "oneOf" fields found in the operations, see addUserConfigs.
	userConfigs []*userConfigSource
}

// SchemaMeta contains fields to override.
// Extend this struct if you need to override more fields and update the usage.
type SchemaMeta struct {
	Description           string `yaml:"description"`
	TerraformDescription  string `yaml:"terraformDescription,omitempty"`
	DeprecationMessage    string `yaml:"deprecationMessage,omitempty"`
	TerminationProtection bool   `yaml:"terminationProtection,omitempty"`
	// StateAttribute is the Terraform attribute polled by RefreshState.Desired and
	// DeleteState.Desired. Required when either list is set.
	StateAttribute string `yaml:"stateAttribute,omitempty"`
	// RefreshState configures the post-Create/Update Read, see protocore.RefreshStateOptions.
	RefreshState *RefreshState `yaml:"refreshState,omitempty"`
	// DisableRefreshState skips the post-Create/Update Read.
	DisableRefreshState bool `yaml:"disableRefreshState,omitempty"`
	// DeleteState enables the delete poller, see protocore.DeleteStateOptions.
	DeleteState   *DeleteState  `yaml:"deleteState,omitempty"`
	RemoveMissing bool          `yaml:"removeMissing,omitempty"`
	AlreadyExists AlreadyExists `yaml:"alreadyExists,omitempty"`
	// DisableExample skips the Terraform example file.
	DisableExample bool `yaml:"disableExample,omitempty"`
	// ImportExample overrides the shell example in import.sh and the resource documentation.
	ImportExample string `yaml:"importExample,omitempty"`
	// RefDepth limits the doc example to this many blocks along each ref chain, the resource included.
	// The last block renders its refs as literals. It also caps the block in dependents' examples.
	// Zero means unlimited.
	RefDepth       int  `yaml:"refDepth,omitempty"`
	ValidateConfig bool `yaml:"validateConfig,omitempty"`
	ModifyPlan     bool `yaml:"modifyPlan,omitempty"`

	// SchemaOverride is a datasource-only schema overlay merged on top of the
	// base Definition.Schema when generating the datasource. Resource
	// generation ignores this field. Only meaningful on Definition.Datasource.
	SchemaOverride map[string]*Item `yaml:"schemaOverride,omitempty"`

	// ExactlyOneOf declares the datasource's top-level "exactly one of"
	// discriminator group. Drives the example LOOKUP hint and the
	// `datasourcevalidator.ExactlyOneOf` block in datasourceConfigValidators.
	ExactlyOneOf []string `yaml:"exactlyOneOf,omitempty"`
}

// RefreshState configures the post-Create/Update Read. Without it, the Read completes on its first
// success.
type RefreshState struct {
	// Desired waits until StateAttribute matches any value.
	Desired []string `yaml:"desired,omitempty"`
	// Failed fails the refresh when StateAttribute matches any value. Requires Desired.
	Failed []string `yaml:"failed,omitempty"`
	// Delay sleeps before the first Read.
	Delay time.Duration `yaml:"delay,omitempty"`
}

// DeleteState is "true", which completes when Read returns 404, or a block.
type DeleteState struct {
	// Desired also completes when StateAttribute matches any value.
	Desired []string `yaml:"desired,omitempty"`
}

// UnmarshalYAML rejects an empty block, so waiting for the resource to be gone stays explicit.
func (d *DeleteState) UnmarshalYAML(node *yaml.Node) error {
	type plain DeleteState
	v := (*plain)(d)
	if node.Kind == yaml.AliasNode {
		node = node.Alias
	}
	if node.Kind == yaml.MappingNode {
		if len(node.Content) == 0 {
			return fmt.Errorf("line %d: use true instead of an empty block", node.Line)
		}
		// Node.Decode ignores the decoder's KnownFields.
		known := yamlFieldNames(reflect.TypeOf(v).Elem())
		for i := 0; i < len(node.Content); i += 2 {
			if key := node.Content[i]; !known[key.Value] {
				return fmt.Errorf("line %d: field %s not found in deleteState", key.Line, key.Value)
			}
		}
	}
	if node.Kind != yaml.ScalarNode {
		return node.Decode(v)
	}
	var enabled bool
	if err := node.Decode(&enabled); err != nil || !enabled {
		return fmt.Errorf("line %d: want true or a block, omit it to disable", node.Line)
	}
	return nil
}

func yamlFieldNames(t reflect.Type) map[string]bool {
	names := make(map[string]bool, t.NumField())
	for i := range t.NumField() {
		names[strings.Split(t.Field(i).Tag.Get("yaml"), ",")[0]] = true
	}
	return names
}

// AlreadyExists sets protocore.Resource.AlreadyExists.
type AlreadyExists string

const (
	AlreadyExistsConflict AlreadyExists = "conflict"
	AlreadyExistsAdopt    AlreadyExists = "adopt"
	AlreadyExistsUpsert   AlreadyExists = "upsert"
)

type Definition struct {
	fileName               string            // e.g. organization_address.yaml
	typeName               string            // e.g. aiven_organization_address, aiven_kafka_topic
	Beta                   *bool             `yaml:"beta"` // Is figured as beta from `x-experimental` OpenAPI field
	LimitedAvailability    *bool             `yaml:"limitedAvailability"`
	Schema                 map[string]*Item  `yaml:"schema,omitempty"`
	Remove                 []string          `yaml:"remove,omitempty"`
	Rename                 map[string]string `yaml:"rename,omitempty"`
	Resource               *SchemaMeta       `yaml:"resource,omitempty"`
	Datasource             *SchemaMeta       `yaml:"datasource,omitempty"`
	IdentityFields         []string          `yaml:"identityFields,omitempty"`
	IdentityFieldsOptional []string          `yaml:"identityFieldsOptional,omitempty"`
	LegacyTimeouts         bool              `yaml:"legacyTimeouts,omitempty"`
	Operations             Operations        `yaml:"operations"`
	Version                *int              `yaml:"version"`
	ClientHandler          string            `yaml:"clientHandler,omitempty"`
	ReadModifier           bool              `yaml:"readModifier,omitempty"`
	ExpandModifier         bool              `yaml:"expandModifier,omitempty"`
	FlattenModifier        bool              `yaml:"flattenModifier,omitempty"`
	// RequireServiceReady gates Create/Read/Update via schemautil.CheckServiceReady when non-empty.
	// Its value lists the accepted service types (e.g. ["kafka"]). Requires `project` and `service_name`
	// in the schema. Delete is not gated.
	RequireServiceReady []string `yaml:"requireServiceReady,omitempty"`
	// UserConfigDiscriminator is the attribute whose value selects the user config schema, e.g. "endpoint_type".
	// Splits the "oneOf" user config field into a "<type>_user_config" block per schema,
	// e.g. "datadog_user_config" when "endpoint_type" is "datadog".
	UserConfigDiscriminator string `yaml:"userConfigDiscriminator,omitempty"`
	// Hoist lists the root objects whose children become root attributes, by glob, e.g. {"access_control": ["*"]}.
	Hoist map[string][]string `yaml:"hoist,omitempty"`

	// prunedFields holds cross-group attributes dropped by
	// pruneCrossGroupFields across the resource and datasource passes;
	// written back to the YAML's `remove:` list at end of generation.
	// Keyed by JSONPath(), value is the first non-empty description seen.
	prunedFields map[string]string

	// refTargets are the YAML definitions referenced by `ref` fields, keyed by type name.
	refTargets map[string]*Definition

	// resourceRoot and refExample are set when the resource is generated,
	// so definitions referencing this one can validate and render against them.
	resourceRoot *Item
	refExample   *refExample

	// datasourceRoot is set when the data source is generated, for `data.` refs.
	datasourceRoot *Item
}

// ShortName returns the Terraform type name with the "aiven_" prefix stripped,
// e.g. "aiven_kafka_topic" -> "kafka_topic". It is the canonical form used for
// the root item's name and for the per-resource doc filename.
func (d *Definition) ShortName() string {
	return strings.TrimPrefix(d.typeName, typeNamePrefix)
}

// FixedValue returns the value the create operation always sends for the request field.
func (d *Definition) FixedValue(jsonName string) (string, bool) {
	for _, op := range d.Operations {
		if v, ok := op.FixedValues[jsonName]; ok && op.Type == OperationCreate {
			return v, true
		}
	}
	return "", false
}

// Location returns the package path for the generated files. The directory and
// the Go package name are the ShortName with underscores stripped, so a
// definition for aiven_kafka_topic ends up in internal/plugin/service/kafkatopic
// as package kafkatopic. There is no YAML field for it.
func (d *Definition) Location() string {
	return filepath.Join(providerFilePath, "service", strings.ReplaceAll(d.ShortName(), "_", ""))
}

// Import returns the import path of the service package.
func (d *Definition) Import() string {
	return projectPackagePrefix + "/" + filepath.ToSlash(d.Location())
}

// IsRemoved reports whether the given JSON path is excluded by the `remove` list.
// Entries are glob patterns matched against the slash-separated JSON path:
// `*` and `?` stay within a single segment, `**` spans segments, and a pattern
// without wildcards is an exact match.
func (d *Definition) IsRemoved(jsonPath string) (bool, error) {
	for _, pattern := range d.Remove {
		match, err := doublestar.Match(pattern, jsonPath)
		if err != nil {
			return false, fmt.Errorf("invalid remove pattern %q: %w", pattern, err)
		}

		if match {
			return true, nil
		}
	}
	return false, nil
}

// IsHoisted reports whether the `hoist` patterns of the parent object match the child name.
func (d *Definition) IsHoisted(parent, child string) (bool, error) {
	for _, pattern := range d.Hoist[parent] {
		match, err := doublestar.Match(pattern, child)
		if err != nil {
			return false, fmt.Errorf("invalid hoist pattern %q: %w", pattern, err)
		}
		if match {
			return true, nil
		}
	}
	return false, nil
}

// DatasourceLookupOp returns the single read op marked `datasourceLookup`, or nil. It
// is the authoritative source for the data source's lookup contract (validators,
// schema flags, example hint, readView's id-empty branch). Multiplicity is checked at load time.
func (d *Definition) DatasourceLookupOp() *Operation {
	if d == nil || d.Datasource == nil {
		return nil
	}
	for _, op := range d.Operations {
		if op.Type == OperationRead && !op.DisableView && op.DatasourceLookup {
			return op
		}
	}
	return nil
}

// DatasourceLookupID returns the name of the primary lookup attribute used to
// identify a single resource via the data source. For composite IDs, this is the
// most specific (leaf) required segment; otherwise it falls back to Terraform's standard "id".
// Optional fields are trailing and may be unset, so they can't be the lookup key.
func (d *Definition) DatasourceLookupID() string {
	if n := len(d.IdentityFields) - len(d.IdentityFieldsOptional); n > 0 {
		return d.IdentityFields[n-1]
	}
	return "id"
}

// DatasourceLookupComposedOf returns the alternative lookup attributes — sorted values
// of the datasourceLookup op's resultListLookupKeys. Nil when no datasourceLookup op exists.
func (d *Definition) DatasourceLookupComposedOf() []string {
	op := d.DatasourceLookupOp()
	if op == nil {
		return nil
	}
	out := slices.Collect(maps.Values(op.ResultListLookupKeys))
	sort.Strings(out)
	return out
}

// DatasourceLookupHas reports whether name is part of the lookup set (id or composedOf).
// Returns false on a nil Definition or when no datasourceLookup op exists.
func (d *Definition) DatasourceLookupHas(name string) bool {
	if d == nil || d.DatasourceLookupOp() == nil {
		return false
	}
	if name == d.DatasourceLookupID() {
		return true
	}
	return slices.Contains(d.DatasourceLookupComposedOf(), name)
}

// Item carries every piece of information the generator needs about a single
// schema node (root, property, array element, map value). Public-facing
// `yaml:"..."` tags mirror the keys users write in definition YAML files
// (e.g. `required`, `optional`, `computed` map into the Override* pointers
// so user values cleanly override the API-derived defaults). Internal runtime
// fields — set by createRootItem / fillOptionalFields / recalcDeep — use an
// underscore-prefixed tag (`_appearsIn`, `_required`, …) so a yaml round-trip
// can deep-copy an Item without losing computed state, without clashing with
// the user-facing keys, and without being settable from user YAML (the schema
// validator rejects unknown keys, and underscore-prefixed names are reserved
// for the generator). Only `Parent` is excluded (`yaml:"-"`) because it forms
// a cycle; deepCopyItem re-wires it after unmarshal.
type Item struct {
	Parent              *Item     `yaml:"-"`
	AppearsIn           AppearsIn `yaml:"_appearsIn,omitempty"` // In Create, Read, Update, Delete request or response
	Name                string    `yaml:"_name,omitempty"`
	IDAttribute         bool      `yaml:"_idAttribute,omitempty"` // If field is part of ID attribute or it is ID attribute
	IDAttributePosition int       `yaml:"_idAttributePosition,omitempty"`

	// Tagged fields are exposed to the Definition.yaml
	Properties map[string]*Item `yaml:"properties,omitempty"`
	Items      *Item            `yaml:"items,omitempty"` // Array item or Map item

	// Inherited from the user definition and propagated to "Items";
	// this simplifies generation logic, as both arrays and maps use "Items" similarly.
	AdditionalProperties *Item `yaml:"additionalProperties,omitempty"`

	// User-defined fields for YAML generation
	OverrideRequired  *bool `yaml:"required,omitempty"`
	OverrideComputed  *bool `yaml:"computed,omitempty"`
	OverrideOptional  *bool `yaml:"optional,omitempty"`
	OverrideSensitive *bool `yaml:"sensitive,omitempty"`
	OverrideForceNew  *bool `yaml:"forceNew,omitempty"`
	OverrideNullable  *bool `yaml:"nullable,omitempty"`

	// Overrides what UsesStateForUnknown infers.
	OverrideUseStateForUnknown *bool `yaml:"useStateForUnknown,omitempty"`

	// DropDefault removes an OpenAPI default from the generated schema.
	// A workaround for migrated resources: SDKv2 stored the Terraform zero value for an
	// omitted optional field, and a generated default would plan a change against it. The
	// resource then applies the API default itself, in its create view.
	// todo: drop in v5.0.0, when the state written by SDKv2 is no longer supported.
	DropDefault bool `yaml:"dropDefault,omitempty"`

	// EmptyIsNull treats null and "" of a string as unset, see terraform.EmptyIsNullPlanModifier.
	// Implies Computed in the Terraform schema.
	// todo: drop in v5.0.0, when the state written by SDKv2 is no longer supported.
	EmptyIsNull bool `yaml:"emptyIsNull,omitempty"`

	// CreateOnly root fields are sent on create only, and changing them updates only the state.
	// The spec's "createOnly" means ForceNew instead.
	CreateOnly bool `yaml:"createOnly,omitempty"`

	WriteOnly bool `yaml:"writeOnly,omitempty"`

	// FromSchemaOverride is an internal flag set during datasource.schemaOverride
	// merging on every item the overlay touched. The datasource branch of
	// IsRequired/IsOptional/IsComputed honours the merged Required/Optional/
	// Computed values for these items so user-set Required/Optional/Computed
	// (and the cascading effects of e.g. overriding an ID attribute to Optional)
	// survive without being rewritten by the entity-aware default rules.
	// Not user-settable from YAML.
	FromSchemaOverride bool `yaml:"_fromSchemaOverride,omitempty"`

	// TF Validators
	// https://developer.hashicorp.com/terraform/plugin/framework/migrating/attributes-blocks/validators-predefined#background
	ConflictsWith []string `yaml:"conflictsWith,omitempty"`
	ExactlyOneOf  []string `yaml:"exactlyOneOf,omitempty"`
	AtLeastOneOf  []string `yaml:"atLeastOneOf,omitempty"`
	AlsoRequires  []string `yaml:"alsoRequires,omitempty"`

	JSONName             string       `yaml:"jsonName,omitempty"`
	HoistedFrom          string       `yaml:"_hoistedFrom,omitempty"`
	Type                 SchemaType   `yaml:"type,omitempty"`
	Description          string       `yaml:"description,omitempty"`
	TerraformDescription string       `yaml:"terraformDescription,omitempty"`
	DeprecationMessage   string       `yaml:"deprecationMessage,omitempty"`
	Format               StringFormat `yaml:"format,omitempty"`
	Pattern              string       `yaml:"pattern,omitempty"`
	Required             bool         `yaml:"_required,omitempty"`
	Computed             bool         `yaml:"_computed,omitempty"`
	// AutoComputed marks a user-settable scalar/enum that is echoed by the
	// Read response for Optional+Computed promotion (plus UseStateForUnknown).
	// Without this, d.Flatten(rsp) in the Read handler would write the server
	// value into state for an Optional-only attribute, which the framework
	// rejects and which breaks terraform import.
	//
	// Qualifiers (set by recalcDeep):
	//   - Root attribute, not Required.
	//   - int/number/bool, or enum string. Free-form strings and collections
	//     are cleared by sending empty values, which would silently retain a
	//     removed value.
	//   - Not ForceNew. Adding Computed can make config removal preserve state
	//     instead of triggering replacement (e.g. application user token max_age_seconds).
	//     ForceNew fields may still explicitly opt into Computed and UseStateForUnknown
	//     when retaining server values is part of their contract (e.g. Flink parallelism).
	//   - Appears in a Create request body AND a Read response body (per-op,
	//     see Operations.AppearsInHandler). E.g. kafka_topic.retention_bytes:
	//     user sets it on create, server defaults it, Read echoes the value.
	AutoComputed bool  `yaml:"_autoComputed,omitempty"`
	Virtual      bool  `yaml:"_virtual,omitempty"` // The field doesn't appear in API request/response. Only "id" for now.
	Nullable     bool  `yaml:"_nullable,omitempty"`
	Optional     bool  `yaml:"_optional,omitempty"`
	Sensitive    bool  `yaml:"_sensitive,omitempty"`
	ForceNew     bool  `yaml:"_forceNew,omitempty"`
	Default      any   `yaml:"default,omitempty"`
	Enum         []any `yaml:"enum,omitempty"`
	EnumExclude  []any `yaml:"enumExclude,omitempty"` // Removes values from the OpenAPI enum, e.g., the internal types
	MinLength    int   `yaml:"minLength,omitempty"`
	MaxLength    int   `yaml:"maxLength,omitempty"`
	MinItems     int   `yaml:"minItems,omitempty"`
	MaxItems     int   `yaml:"maxItems,omitempty"`
	Minimum      int   `yaml:"minimum,omitempty"`
	Maximum      int   `yaml:"maximum,omitempty"`
	Example      any   `yaml:"example,omitempty"`

	// DisableExample keeps the field out of the generated examples, e.g., a block the service type rejects.
	DisableExample bool `yaml:"disableExample,omitempty"`

	// MinimalExample renders only the required fields of the block, or nothing without them, e.g., "pg_user_config".
	MinimalExample bool `yaml:"minimalExample,omitempty"`

	// Ref points to the resource attribute this field usually references, e.g. "aiven_kafka.service_name".
	// Documentation only: the doc example renders the target resource and references its attribute.
	// The field's examples use the attribute's example value.
	Ref string `yaml:"ref,omitempty"`

	// UserConfigType is the discriminator value of a user config block, e.g. "datadog" for "datadog_user_config".
	UserConfigType string `yaml:"_userConfigType,omitempty"`

	// DocDefault is the spec default of a user config option, documented, but not set in the schema:
	// the API applies it to a new service, and keeps the value of an option removed from the config.
	// A schema Default would plan the removed option back to the default and reset it, which SDKv2 never did.
	// E.g. pg_stat_monitor_enable defaults to false. Its description ends with "The default value is `false`.",
	// and removing pg_stat_monitor_enable = true from the config keeps the extension enabled.
	// A definition sets it when its Default differs from the API's: only a Terraform resource applies Default.
	DocDefault any `yaml:"docDefault,omitempty"`

	// DocExample is the example of the field schema, documented only: Example feeds the generated examples.
	DocExample any `yaml:"_docExample,omitempty"`

	// DocEnum is the spec enum of a user config "*_version" option, documented, but not validated:
	// a provider release can't keep up with the versions the API adds, so a OneOf would reject them.
	// E.g. pg_version lists "The possible values are `13`, ... and `19`." in its description,
	// and an older provider still sets pg_version = "20" once the API supports it.
	DocEnum []any `yaml:"_docEnum,omitempty"`

	// Variants records oneOf/anyOf object alternatives merged into this item.
	Variants   []*Variant `yaml:"_variants,omitempty"`
	AnyVariant bool       `yaml:"_anyVariant,omitempty"`

	// DescriptionConflict tells how the merged variants describe it differently.
	// Fails the generation, unless the definition sets the description.
	DescriptionConflict string `yaml:"_descriptionConflict,omitempty"`
}

// Variant is one object alternative of a merged oneOf/anyOf schema.
type Variant struct {
	Title      string   `yaml:"title"`
	Attributes []string `yaml:"attributes"`
	Required   []string `yaml:"required"`
}

// InUserConfig reports whether the item is a user config block or nested in one.
func (item *Item) InUserConfig() bool {
	for v := item; v != nil; v = v.Parent {
		if v.UserConfigType != "" {
			return true
		}
	}
	return false
}

// UniqueName generates unique name by composing all ancestor names
func (item *Item) UniqueName() string {
	p := strings.ReplaceAll(item.Path(), "/", "_")
	return firstUpper(strcase.ToGoCamel(p))
}

func (item *Item) TFType() string {
	switch {
	case item.IsObject():
		// List type is compatible with SDKv2. Costs a size validator, "Max: 1" in the docs
		// and .0 indexing wherever it is read.
		// todo: replace with object in v5.0.0, dropping every site marked with that version.
		return "List"
	case item.IsList():
		return "List"
	case item.IsSet():
		return "Set"
	case item.IsMap():
		return "Map"
	}
	return typingMapping()[item.Type]
}

func (item *Item) GoType() string {
	return strings.ToLower(item.TFType())
}

func (item *Item) ancestors() []*Item {
	seen := make(map[string]int)
	items := make([]*Item, 0)
	for v := item; v.Parent != nil; {
		// Duplicate check
		k := fmt.Sprint(v)
		seen[k]++
		if seen[k] > 1 {
			panic("Duplicate ancestor item found: " + v.Name)
		}

		// 1. Removes the root node, because it is the same for all items,
		//    and makes an unnecessary prefixing (v.Parent != nil)
		// 2. Ignores parent node when it is a map or array — they must have the same name,
		//    or the last part in the name will be duplicated
		if v.Parent.Items == nil {
			items = append(items, v)
		}
		v = v.Parent
	}

	slices.Reverse(items)
	return items
}

func (item *Item) JSONPath() string {
	chunks := make([]string, 0)
	for _, v := range item.ancestors() {
		if v.HoistedFrom != "" {
			chunks = append(chunks, v.HoistedFrom, v.JSONName)
		} else {
			chunks = append(chunks, v.JSONName)
		}
	}
	return strings.Join(chunks, "/")
}

func (item *Item) Path() string {
	chunks := make([]string, 0)
	for _, v := range item.ancestors() {
		chunks = append(chunks, v.Name)
	}
	return strings.Join(chunks, "/")
}

func (item *Item) IsRequired(def *Definition, entity entityType) bool {
	if entity.isResource() || item.FromSchemaOverride {
		return item.Required
	}

	if item.Virtual {
		return false
	}

	// ID attributes are required in data sources, except when they participate in the lookup set.
	return item.IDAttribute && !def.DatasourceLookupHas(item.Name)
}

func (item *Item) IsOptional(def *Definition, entity entityType) bool {
	if entity.isResource() || item.FromSchemaOverride {
		return item.Optional
	}

	if item.Virtual {
		return false
	}

	return def.DatasourceLookupHas(item.Name)
}

func (item *Item) IsComputed(def *Definition, entity entityType) bool {
	if item.IsRoot() {
		return false
	}

	if entity.isResource() || item.FromSchemaOverride {
		return item.Computed
	}

	return !item.IsRequired(def, entity)
}

func (item *Item) IsReadOnly(def *Definition, entity entityType) bool {
	return !item.IsRequired(def, entity) && !item.IsOptional(def, entity)
}

// RendersAsAttribute reports whether a nested collection renders as a computed attribute
// instead of a block. Blocks cannot be computed: Terraform plans them from the configuration,
// so a block holding API values diffs forever. The state type is the same either way.
// Only read-only all the way down qualifies: an optional+computed block, like the kafka topic
// "config", keeps the syntax users write. Data source blocks are not planned, so they are fine.
func (item *Item) RendersAsAttribute(def *Definition, entity entityType) bool {
	return entity.isResource() &&
		item.IsNested() &&
		item.IsComputed(def, entity) &&
		item.isReadOnlyDeep(def, entity)
}

// isReadOnlyDeep reports whether the item and everything nested in it is read-only.
func (item *Item) isReadOnlyDeep(def *Definition, entity entityType) bool {
	if !item.IsReadOnly(def, entity) {
		return false
	}

	if item.Items != nil && !item.Items.isReadOnlyDeep(def, entity) {
		return false
	}

	for _, v := range item.PropertiesByEntity(entity) {
		if !v.isReadOnlyDeep(def, entity) {
			return false
		}
	}

	return true
}

// assignedOnceAttributes are values the API assigns at creation and never changes.
// Matched exactly: the API also names configuration after creation, e.g. "create_table".
var assignedOnceAttributes = []string{"uuid", "created_at", "created_by", "create_time"}

// UsesStateForUnknown reports whether the attribute keeps its state value instead of
// planning as "known after apply", which would cascade unknowns into everything
// referencing it. The definition wins when set, otherwise root "*_id",
// assignedOnceAttributes, and AutoComputed attributes qualify. Nested ones don't:
// a child entity (e.g. the current deployment) is replaced over its parent's lifetime.
// Unrelated to the spec's "createOnly", which means ForceNew.
func (item *Item) UsesStateForUnknown() bool {
	if item.OverrideUseStateForUnknown != nil {
		return *item.OverrideUseStateForUnknown
	}

	if !item.IsRootProperty() || !item.Computed || item.Required {
		return false
	}

	// Auto-promoted scalar/enum optionals get USFU so the server-echoed value
	// doesn't flap between apply and refresh.
	if item.AutoComputed {
		return true
	}

	if item.Optional {
		return false
	}

	return strings.HasSuffix(item.Name, "_id") || slices.Contains(assignedOnceAttributes, item.Name)
}

// isAutoComputedShape is the Operations-independent half of the AutoComputed
// rule: root scalar/enum, not required. recalcDeep ANDs this with the
// per-operation AppearsIn check to set item.AutoComputed.
func (item *Item) isAutoComputedShape() bool {
	if !item.IsRootProperty() || item.Required {
		return false
	}
	switch item.Type {
	case SchemaTypeInteger, SchemaTypeNumber, SchemaTypeBoolean:
		return true
	case SchemaTypeString:
		return item.IsEnum()
	}
	return false
}

func (item *Item) PropertiesByEntity(entity entityType) map[string]*Item {
	props := maps.Clone(item.Properties)
	for k, v := range item.Properties {
		if entity.IsDataSource() && v.WriteOnly {
			delete(props, k)
			for _, a := range v.AlsoRequires {
				delete(props, a)
			}
		}
	}

	return props
}

func (item *Item) IsScalar() bool {
	switch item.Type {
	case SchemaTypeString, SchemaTypeInteger, SchemaTypeNumber, SchemaTypeBoolean:
		return true
	}
	return false
}

// IsNested is an object (not map) or an array with complex objects
func (item *Item) IsNested() bool {
	return item.IsObject() || item.IsArray() && item.Items.IsNested()
}

// IsMapNested returns true if the item is a map with complex objects
func (item *Item) IsMapNested() bool {
	return item.IsMap() && item.Items.IsNested()
}

func (item *Item) IsMap() bool {
	return item.Type == SchemaTypeObject && item.Items != nil
}

func (item *Item) IsArray() bool {
	return item.IsSet() || item.IsList()
}

func (item *Item) IsSet() bool {
	return item.Type == SchemaTypeArray
}

func (item *Item) IsList() bool {
	return item.Type == SchemaTypeArrayOrdered
}

func (item *Item) IsObject() bool {
	return item.Type == SchemaTypeObject && item.Items == nil && len(item.Properties) > 0
}

func (item *Item) IsRoot() bool {
	return item.Parent == nil
}

func (item *Item) IsRootProperty() bool {
	return !item.IsRoot() && item.Parent.IsRoot()
}

func (item *Item) IsEnum() bool {
	return len(item.Enum) > 0
}

func (item *Item) GetIDFields() []*Item {
	fields := make([]*Item, 0)
	for _, v := range item.Properties {
		if v.IDAttribute {
			if !v.Virtual {
				fields = append(fields, v)
			}
		}
	}

	sort.Slice(fields, func(i, j int) bool {
		return fields[i].IDAttributePosition < fields[j].IDAttributePosition
	})
	return fields
}
