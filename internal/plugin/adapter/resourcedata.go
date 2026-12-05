package adapter

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/google/go-cmp/cmp"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/samber/lo"

	"github.com/aiven/terraform-provider-aiven/internal/schemautil"
)

const idField = "id"

type ResourceData interface {
	Get(key string) any
	GetOk(key string) (any, bool)
	GetConfigOk(key string) (any, bool)
	GetState(key string) any
	GetStateOk(key string) (any, bool)
	GetPrivate(ctx context.Context, key string) ([]byte, error)
	SetPrivate(ctx context.Context, key string, value []byte) error
	HasChange(key string) bool
	HasChangeHoisted(object string) bool
	UserConfigChanges(name string) []string
	Set(key string, value any) error
	SetUnknown(keys ...string) error
	SetID(parts ...string) error
	ID() string
	IsNewResource() bool
	IsDataSource() bool
	IsResource() bool
	RequiresReplace(keys ...string)
	Schema() *Schema
	Expand(out any, modifiers ...MapModifier) error
	Flatten(in any, modifiers ...MapModifier) error
	tfValue() tftypes.Value
	setIDFromFields() error
	requiresReplaceKeys() []string
	isUnknown(key string) bool
	hasPlan() bool
}

type resourceData struct {
	schema                         *Schema
	plan, state, config, configRaw map[string]any
	idFields                       []string
	idFieldsOptional               []string
	isDataSource                   bool
	preservePlanValues             bool
	requiresReplace                []string
	private                        privateState
	privateValues                  map[string][]byte
}

// Framework's private state type is internal, so depend only on its public methods.
type privateState interface {
	GetKey(context.Context, string) ([]byte, diag.Diagnostics)
	SetKey(context.Context, string, []byte) diag.Diagnostics
}

var _ ResourceData = (*resourceData)(nil)

// GetPrivate reads a provider-private value.
func (d *resourceData) GetPrivate(ctx context.Context, key string) ([]byte, error) {
	if d.private != nil {
		value, diags := d.private.GetKey(ctx, key)
		return value, privateStateError(diags)
	}
	return bytes.Clone(d.privateValues[key]), nil
}

// SetPrivate persists a JSON value through Framework when a response is available.
// Standalone view tests keep writes local to this ResourceData instead.
func (d *resourceData) SetPrivate(ctx context.Context, key string, value []byte) error {
	if d.private != nil {
		return privateStateError(d.private.SetKey(ctx, key, value))
	}
	if d.privateValues == nil {
		d.privateValues = make(map[string][]byte)
	}
	d.privateValues[key] = bytes.Clone(value)
	return nil
}

func privateStateError(diags diag.Diagnostics) error {
	var result error
	for _, diagnostic := range diags.Errors() {
		result = errors.Join(result, fmt.Errorf("%s: %s", diagnostic.Summary(), diagnostic.Detail()))
	}
	return result
}

// GetConfigOk looks up a value in the original Terraform configuration. Unlike GetOk,
// it never falls back to plan or state. This is useful during a post-operation Read when
// the provider must compare the backend result with the user's configured intent.
func (d *resourceData) GetConfigOk(key string) (any, bool) {
	if d.config == nil {
		return nil, false
	}
	v, _, ok, err := getOk(d.schema, d.config, key)
	if err != nil {
		panic(fmt.Errorf("failed to get value for %q from config: %w", key, err))
	}
	return v, ok
}

// ID returns the value of the "id" field
// which is mandatory for all resources and datasources.
func (d *resourceData) ID() string {
	return d.Get(idField).(string)
}

// IsNewResource returns true if the resource is being created.
func (d *resourceData) IsNewResource() bool {
	return d.ID() == ""
}

// IsDataSource returns true if the ResourceData was created for a data source.
func (d *resourceData) IsDataSource() bool {
	return d.isDataSource
}

// IsResource returns true if the ResourceData was created for a managed resource.
func (d *resourceData) IsResource() bool {
	return !d.isDataSource
}

// SetID sets the value of the "id" field in path-like format.
func (d *resourceData) SetID(parts ...string) error {
	return d.Set(idField, strings.Join(parts, "/"))
}

// RequiresReplace marks top-level attributes whose planned value forces the resource to be
// replaced. Only ModifyPlan applies it: the schema plan modifiers that usually decide replacement
// have already run by the time a value is computed there, so a value ModifyPlan writes itself
// (for instance a file checksum) needs this to trigger a replacement.
func (d *resourceData) RequiresReplace(keys ...string) {
	for _, key := range keys {
		if _, ok := d.schema.Properties[key]; !ok {
			panic(fmt.Errorf("failed to mark %q for replacement: unknown attribute", key))
		}

		if !slices.Contains(d.requiresReplace, key) {
			d.requiresReplace = append(d.requiresReplace, key)
		}
	}
}

func (d *resourceData) requiresReplaceKeys() []string {
	return d.requiresReplace
}

// IsPlanUnknown reports whether a top-level plan value is unknown before Get applies its fallbacks.
func IsPlanUnknown(d ResourceData, key string) bool {
	return d.isUnknown(key)
}

// isUnknown tells if the planned value is unknown until apply, e.g., a dynamic block over an unknown list.
// Get returns a zero value for it, or the prior state for an ID field, see WithPreservePlanValues.
func (d *resourceData) isUnknown(key string) bool {
	v, ok := d.plan[key].(tftypes.Value)
	return ok && !v.IsKnown()
}

// hasPlan is false on Read.
func (d *resourceData) hasPlan() bool {
	return d.plan != nil
}

// Schema returns the schema of the resource.
// NOTE: do not modify the schema.
func (d *resourceData) Schema() *Schema {
	return d.schema
}

// currentState returns the current state map.
// Depending on the operation values are taken and written back to the same map.
//
// Create operation reads plan and config, writes back to the plan
// Update operation reads plan, state and config, writes back to the plan
// Read and Delete operations read state, writes back to the state
func (d *resourceData) currentState() map[string]any {
	if d.plan != nil {
		return d.plan
	}
	if d.state != nil {
		return d.state
	}
	return d.config
}

// Get returns value from plan, state or config that can be safely cast to the expected type.
func (d *resourceData) Get(key string) any {
	v, _ := d.GetOk(key)
	return v
}

// GetOk looks up a value by key, checking plan, then config, then state. Returns the value and whether it was found.
// ID fields are read from the state even if the plan is not present.
func (d *resourceData) GetOk(key string) (any, bool) {
	// getOk doesn't fail if plan is nil.
	// It returns a typed zero value.
	v, sch, ok, err := getOk(d.schema, d.plan, key)
	if err != nil {
		panic(fmt.Errorf("failed to get value for %q from plan: %w", key, err))
	}

	if ok {
		if d.preservePlanValues {
			v = withoutPreserved(sch, v)
		}
		return v, true
	}

	// 1. Datasource reads config only
	// 2. WriteOnly fields are read from the config
	if d.config != nil {
		v, _, ok, err = getOk(d.schema, d.config, key)
		if err != nil {
			panic(fmt.Errorf("failed to get value for %q from config: %w", key, err))
		}

		if ok {
			return v, true
		}
	}

	// State is consulted only in these cases:
	//   - Read/Delete operations (no plan): state is the source of truth.
	//   - "id" and its components: always needed for API calls, even during Update,
	//     where reading other fields from state could resurrect values the user removed.
	isIDComponent := slices.Contains(d.idFields, key)
	if d.state == nil || (d.plan != nil && key != idField && !isIDComponent) {
		return v, ok
	}

	v, _, ok, err = getOk(d.schema, d.state, key)
	if err != nil {
		panic(fmt.Errorf("failed to get value for %q from state: %w", key, err))
	}
	if ok {
		return v, true
	}

	// An id-field component may not be stored as its own field in state
	// (e.g. some legacy resources only persist the composite "id"). Try to derive it
	// by splitting the composite id, e.g. "project/vpc_id" -> ["project", "vpc_id"].
	if isIDComponent {
		if idStr, _ := d.state[idField].(string); idStr != "" {
			parts, err := splitID(idStr, d.idFields, d.idFieldsOptional)
			if err != nil {
				panic(fmt.Errorf("failed to split id from state: %w", err))
			}
			part := parts[slices.Index(d.idFields, key)]
			return part, part != ""
		}
	}

	return v, ok
}

// GetState returns a value from the state.
// Some resources may change ID fields during the Update operation.
// This will place new values into the URL, and the resource may not be found on the backend.
func (d *resourceData) GetState(key string) any {
	if d.state == nil {
		panic(fmt.Errorf("state is nil"))
	}
	v, _ := d.GetStateOk(key)
	return v
}

// GetStateOk reads only prior state. During Create there is no prior state,
// even after the new resource's ID has been checkpointed in the plan.
func (d *resourceData) GetStateOk(key string) (any, bool) {
	v, _, ok, err := getOk(d.schema, d.state, key)
	if err != nil {
		panic(fmt.Errorf("failed to get value for %q from state: %w", key, err))
	}
	return v, ok
}

// HasChangeHoisted reports whether any field hoisted from the object has changed, see Schema.HoistedFrom.
func (d *resourceData) HasChangeHoisted(object string) bool {
	for name, sch := range d.schema.Properties {
		if sch.HoistedFrom == object && d.HasChange(name) {
			return true
		}
	}
	return false
}

func (d *resourceData) HasChange(key string) bool {
	if (d.plan == nil) && (d.state == nil) {
		return false
	}

	// A value unknown until apply may change, e.g., the ID of a VPC created in the same apply
	if d.isUnknown(key) {
		return true
	}

	planVal, _, pOK, err := getOk(d.schema, d.plan, key)
	if err != nil {
		panic(fmt.Errorf("failed to get plan value for %q: %w", key, err))
	}

	stateVal, _, sOK, err := getOk(d.schema, d.state, key)
	if err != nil {
		panic(fmt.Errorf("failed to get state value for %q: %w", key, err))
	}
	if pOK != sOK {
		return true
	}
	return !cmp.Equal(withoutNulls(planVal), stateVal)
}

// UserConfigChanges returns the options of a user config block that an update sends with a value the state doesn't have,
// e.g., ["public_access"]: the configured ones, and an IP filter cleared, see keepConfigured.
// A removed option is no change: the update doesn't send it, and the API keeps the value.
// Except in a list item: the update replaces the list, see UserConfigItemsPlanModifier.
func (d *resourceData) UserConfigChanges(name string) []string {
	sch := d.schema.Properties[name]
	plan := firstObject(d.plan[name])
	if sch == nil || sch.Items == nil || plan == nil || d.state == nil {
		return nil
	}

	config, state := firstObject(d.configRaw[name]), firstObject(d.state[name])
	const inItem = false
	var changed []string
	for k, v := range config {
		if configured(sch.Items.Properties[k], v, state[k], inItem) {
			changed = append(changed, k)
		}
	}
	for k, v := range keepConfigured(sch.Items, plan, firstObject(d.config[name]), state) {
		c, ok := config[k]
		if tv, isValue := c.(tftypes.Value); (!ok || isValue && tv.IsNull()) && !cmp.Equal(v, state[k]) {
			changed = append(changed, k)
		}
	}
	slices.Sort(changed)
	return changed
}

// configured tells if cfg sets a value that differs from state, see UserConfigChanges.
// In a list item, a removed field is a change too, unless the state has it unset, see isUnsetValue:
// the update replaces the list, see UserConfigItemsPlanModifier.
func configured(sch *Schema, cfg, state any, inItem bool) bool {
	if sch == nil {
		sch = new(Schema)
	}

	switch c := cfg.(type) {
	case tftypes.Value:
		// A null or an unknown placeholder
		return !c.IsKnown() || c.IsNull() && inItem && !isUnsetValue(sch, state)
	case map[string]any:
		st, _ := state.(map[string]any)
		for k, v := range c {
			if configured(sch.Properties[k], v, st[k], inItem) {
				return true
			}
		}
		return false
	case []any:
		if !isObjectList(c) {
			st, ok := state.([]any)
			if sch.Type != SchemaTypeSet || !ok || len(st) != len(c) {
				return !cmp.Equal(withoutNulls(c), state)
			}
			for _, v := range c {
				equal := func(s any) bool {
					return cmp.Equal(v, s)
				}
				if !slices.ContainsFunc(st, equal) {
					return true
				}
			}
			return false
		}

		// An object merges, e.g., public_access, unless it's in a list item
		changes := func(item, s any) bool {
			return configured(sch.Items, item, s, inItem || !sch.IsObject)
		}

		// A set block matches any state block, a list block is compared by index, unless the number of blocks changes
		st, _ := state.([]any)
		for i, item := range c {
			switch {
			case len(st) != len(c):
				if changes(item, nil) {
					return true
				}
			case sch.Type == SchemaTypeSet:
				unchanged := func(s any) bool {
					return !changes(item, s)
				}
				if !slices.ContainsFunc(st, unchanged) {
					return true
				}
			case changes(item, st[i]):
				return true
			}
		}
		return false
	}
	return !cmp.Equal(cfg, state)
}

// isUnsetValue tells if the state value of a list item field is unset: zero, or the API default of the option.
// SDKv2 stored both for an unset field, as the API returns the defaults.
func isUnsetValue(sch *Schema, v any) bool {
	if isZeroValue(v) {
		return true
	}
	if sch == nil || sch.Default == nil {
		return false
	}
	return cmp.Equal(scalarValue(v), scalarValue(sch.Default))
}

// scalarValue returns a scalar as a string, bool or float64, e.g., the state value or the default of an option.
func scalarValue(v any) any {
	switch x := v.(type) {
	case basetypes.StringValue:
		return x.ValueString()
	case basetypes.BoolValue:
		return x.ValueBool()
	case basetypes.Int64Value:
		return float64(x.ValueInt64())
	case basetypes.Float64Value:
		return x.ValueFloat64()
	case basetypes.NumberValue:
		f, _ := x.ValueBigFloat().Float64()
		return f
	case int:
		return float64(x)
	case int64:
		return float64(x)
	}
	return v
}

// isZeroValue tells if the state value is unset: nil, an empty list or map, or "", 0 or false, which SDKv2 stored for unset.
// Takes a framework value too, see UserConfigItemsPlanModifier.
func isZeroValue(v any) bool {
	if a, ok := v.(attr.Value); ok && (a.IsNull() || a.IsUnknown()) {
		return false
	}

	switch x := v.(type) {
	case nil:
		return true
	case basetypes.StringValue:
		return x.ValueString() == ""
	case basetypes.BoolValue:
		return !x.ValueBool()
	case basetypes.Int64Value:
		return x.ValueInt64() == 0
	case basetypes.Float64Value:
		return x.ValueFloat64() == 0
	case basetypes.NumberValue:
		return x.ValueBigFloat().Sign() == 0
	case basetypes.ListValue:
		return len(x.Elements()) == 0
	case basetypes.SetValue:
		return len(x.Elements()) == 0
	case basetypes.MapValue:
		return len(x.Elements()) == 0
	case map[string]any:
		return len(x) == 0
	case string:
		return x == ""
	case bool:
		return !x
	case int:
		return x == 0
	case int64:
		return x == 0
	case float64:
		return x == 0
	case []any:
		return len(x) == 0
	}
	return false
}

func isObjectList(list []any) bool {
	if len(list) == 0 {
		return false
	}
	for _, item := range list {
		if _, ok := item.(map[string]any); !ok {
			return false
		}
	}
	return true
}

// withoutNulls drops the null placeholders of ModifyPlan, as the state has no nulls, e.g.,
// {"foo": 1, "bar": tftypes.String<null>} → {"foo": 1}. An unknown value is a change, so it stays.
func withoutNulls(v any) any {
	switch v := v.(type) {
	case map[string]any:
		result := make(map[string]any, len(v))
		for k, item := range v {
			if tv, ok := item.(tftypes.Value); !ok || !tv.IsNull() {
				result[k] = withoutNulls(item)
			}
		}
		return result
	case []any:
		result := make([]any, len(v))
		for i, item := range v {
			result[i] = withoutNulls(item)
		}
		return result
	}
	return v
}

// Set sets a value by a path.
// Returns an error if the key is not found in the schema.
func (d *resourceData) Set(key string, value any) error {
	return d.set(key, value, false)
}

// SetUnknown marks the computed attributes as unknown during ModifyPlan so Read can
// determine their values during apply, e.g., the values a plan change resets.
// Unknown values cannot be written to state.
func (d *resourceData) SetUnknown(keys ...string) error {
	if d.plan == nil || !d.preservePlanValues {
		return fmt.Errorf("SetUnknown is only supported during ModifyPlan")
	}
	for _, key := range keys {
		prop, ok := d.schema.Properties[key]
		if !ok {
			return fmt.Errorf("key %q not found in schema", key)
		}
		if !prop.Computed {
			return fmt.Errorf("attribute %q is not computed", key)
		}
		value, err := toTFValue(prop, nil)
		if err != nil {
			return err
		}
		d.plan[key] = tftypes.NewValue(value.Type(), tftypes.UnknownValue)
	}
	return nil
}

func (d *resourceData) set(key string, value any, ignoreUnknownKeys bool) error {
	prop, ok := d.schema.Properties[key]
	if !ok {
		return fmt.Errorf("key %q not found in schema", key)
	}

	state := d.currentState()
	if value == nil {
		// Nil is a special case, means "remove"
		delete(state, key)
	} else {
		norm, err := normalizeStateValue(key, prop, value, ignoreUnknownKeys)
		if err != nil {
			return err
		}
		state[key] = norm
	}
	return nil
}

// ErrNoChanges tells that the update has nothing to send, see ResourceData.Expand.
var ErrNoChanges = errors.New("the update has no changes")

// Expand converts the plan to Request.
// On update, returns ErrNoChanges when the plan changes nothing but the timeouts, see isUnchanged.
// It doesn't run the modifiers then: they may look up the values in the API.
// A changed field outside the request still counts, e.g., password_wo_version, which triggers a password reset.
// The write-only values aren't in the plan: their version fields trigger the update.
// An update that sends several requests must not stop at the first one.
func (d *resourceData) Expand(out any, modifiers ...MapModifier) error {
	if d.plan == nil {
		return fmt.Errorf("no plan provided")
	}
	if d.isUnchanged() {
		return ErrNoChanges
	}

	norm, err := normalizeTyped(d.schema, d.plan, false, false)
	if err != nil {
		return err
	}

	// Sets empty strings and arrays for all removed values to override backend data.
	for k := range d.state {
		sch, ok := d.schema.Properties[k]
		if !ok || sch.Computed {
			// 1. !ok: this is unusual, the field is not in the schema.
			//    Not sure if this is possible.
			// 2. sch.Computed — computed fields when removed just preserve the value.
			//    We don't need to override/delete them on the backend.
			continue
		}

		// If the string/array/set field was removed, set it to empty value
		// to override the backend value.
		_, ok = norm[k]
		if !ok && !sch.ZeroNotAllowed {
			switch sch.Type {
			case SchemaTypeString, SchemaTypeList, SchemaTypeSet:
				norm[k] = zeroValue(sch.Type)
			}
		}
	}

	for k, sch := range d.schema.Properties {
		if sch.CreateOnly && !d.IsNewResource() {
			delete(norm, k)
		}
	}

	for _, modifier := range modifiers {
		if err := modifier(d, norm); err != nil {
			return err
		}
	}
	expandHoisted(d.schema, norm)
	return remarshal(&norm, out)
}

// expandHoisted nests the root fields under their API objects, see Schema.HoistedFrom.
func expandHoisted(sch *Schema, dto map[string]any) {
	for name, prop := range sch.Properties {
		v, ok := dto[name]
		if !ok || prop.HoistedFrom == "" {
			continue
		}
		nested, _ := dto[prop.HoistedFrom].(map[string]any)
		if nested == nil {
			nested = make(map[string]any)
			dto[prop.HoistedFrom] = nested
		}
		nested[name] = v
		delete(dto, name)
	}
}

// flattenHoisted lifts the fields out of their API objects, see Schema.HoistedFrom.
// A field the API omits keeps its state, like a root field.
func flattenHoisted(sch *Schema, dto map[string]any) {
	for name, prop := range sch.Properties {
		if prop.HoistedFrom == "" {
			continue
		}
		nested, _ := dto[prop.HoistedFrom].(map[string]any)
		if v, ok := nested[name]; ok {
			dto[name] = v
		}
	}
	for _, prop := range sch.Properties {
		if prop.HoistedFrom != "" {
			delete(dto, prop.HoistedFrom)
		}
	}
}

// isUnchanged tells if the plan matches the state, apart from the timeouts, the computed fields the plan doesn't set,
// e.g., unknown until apply or a removed block, and the fields Expand doesn't send: the create-only ones,
// and the user config options, see UserConfigChanges.
func (d *resourceData) isUnchanged() bool {
	if d.state == nil {
		return false
	}

	plan := maps.Clone(d.plan)
	state := maps.Clone(d.state)
	delete(plan, "timeouts")
	delete(state, "timeouts")
	for k, sch := range d.schema.Properties {
		_, ok := d.plan[k]
		switch {
		case sch.Computed && !ok:
			delete(state, k)
		case sch.CreateOnly:
			delete(plan, k)
			delete(state, k)
		case ok && sch.IsUserConfig:
			if len(d.UserConfigChanges(k)) > 0 {
				return false
			}
			delete(plan, k)
			delete(state, k)
		}
	}
	return reflect.DeepEqual(plan, state)
}

// Flatten converts the Response to State.
func (d *resourceData) Flatten(in any, modifiers ...MapModifier) error {
	var m map[string]any
	err := remarshal(in, &m)
	if err != nil {
		return err
	}

	flattenHoisted(d.schema, m)
	for _, modifier := range modifiers {
		if err := modifier(d, m); err != nil {
			return err
		}
	}

	norm := make(map[string]any, len(m))
	for k, v := range m {
		prop, ok := d.schema.Properties[k]
		if !ok {
			// A new field from the API, or a field not exposed to the user
			continue
		}
		norm[k], err = normalizeStateValue(k, prop, v, true)
		if err != nil {
			return err
		}
	}

	state := d.currentState()
	d.pruneResourceComputedObjectBlocks(state, norm)
	d.pruneUnsetEmptyCollections(state, norm)
	maps.Copy(state, norm)
	return d.setIDFromFields()
}

// setIDFromFields sets the ID from the identity fields, leaving out unset optional ones.
func (d *resourceData) setIDFromFields() error {
	id := make([]string, 0, len(d.idFields))
	for i, name := range d.idFields {
		v, ok := d.GetOk(name)
		if !ok {
			if slices.Contains(d.idFieldsOptional, name) {
				continue
			}
			return fmt.Errorf("no value for id field %q", name)
		}
		// Omitting a middle field would shift later values when the ID is split.
		if i != len(id) {
			return fmt.Errorf("id field %q is set but preceding optional field %q is not", name, d.idFields[len(id)])
		}
		id = append(id, v.(string))
	}
	return d.SetID(id...)
}

func (d *resourceData) pruneResourceComputedObjectBlocks(state, norm map[string]any) {
	if !d.IsResource() {
		return
	}

	for name, sch := range d.schema.Properties {
		if !sch.IsObject || !sch.Computed {
			continue
		}

		// Unlike a block, a computed attribute is owned entirely by the API. Preserve
		// values it explicitly returns, including an empty collection, but remove a
		// prior value when the response omits the attribute.
		if sch.IsAttribute {
			if _, ok := norm[name]; !ok {
				delete(state, name)
			}
			continue
		}

		if isMapValueUnsetOrEmpty(norm, name) {
			delete(norm, name)
			delete(state, name)
			continue
		}

		if d.config != nil {
			if isMapValueUnsetOrEmpty(d.config, name) {
				delete(norm, name)
				delete(state, name)
			}
			continue
		}

		// During resource Read the framework doesn't provide raw config. Avoid introducing a computed block that was absent from prior state.
		// Plugin Framework cannot add resource blocks that are absent from configuration.
		if isMapValueUnsetOrEmpty(state, name) {
			delete(norm, name)
		}
	}
}

// pruneUnsetEmptyCollections drops empty lists, sets and maps that the API reports for
// configurable attributes the user never set. Both a null and an empty collection mean "no value" to the
// API, but Terraform tells them apart and requires the value written back to keep the
// configured shape. So an empty collection is stored only when it's already known to
// Terraform, otherwise it would show up as a new "[]" or "{}" where the configuration has
// nothing at all. Object blocks are lists here, see Schema.IsObject.
func (d *resourceData) pruneUnsetEmptyCollections(state, norm map[string]any) {
	for name, sch := range d.schema.Properties {
		switch sch.Type {
		case SchemaTypeList, SchemaTypeSet, SchemaTypeMap:
		default:
			continue
		}

		// A computed attribute has no configured shape to preserve. Its explicit API
		// value is authoritative, even when that value is an empty collection.
		if sch.Computed && (sch.IsAttribute || !sch.IsObject) {
			continue
		}

		if !isMapValueUnsetOrEmpty(norm, name) {
			continue
		}

		_, inState := state[name]
		_, inConfig := d.config[name]
		if !inState && !inConfig {
			delete(norm, name)
		}
	}
}

func isMapValueUnsetOrEmpty(m map[string]any, key string) bool {
	v, ok := m[key]
	if !ok || v == nil {
		return true
	}

	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Array, reflect.Map, reflect.Slice, reflect.String:
		return rv.Len() == 0
	default:
		return false
	}
}

// tfValue converts the current state to tftypes.Value to write it to the user's state.
func (d *resourceData) tfValue() tftypes.Value {
	v, err := toTFValue(d.schema, d.currentState())
	if err != nil {
		panic(fmt.Errorf("failed to convert state to tftypes.Value: %w", err))
	}
	return v
}

// getOk returns a value by a path:
//
//	{
//	  "foo": [{"bar": [{"baz": "wrong!"}, {"baz": "here!"}]}]
//	}
//
// Returns "here!" when path is "foo.0.bar.1.baz"
//
// - When the path is valid (exists in the schema), but the value is not found, returns zero value.
// - When the path is invalid, returns an error.
// - A set can't be indexed, returns an error.
func getOk(sch *Schema, data any, path string) (any, *Schema, bool, error) {
	if path == "" {
		return nil, nil, false, fmt.Errorf("key is empty")
	}

	if sch == nil {
		return nil, nil, false, fmt.Errorf("schema is nil")
	}

	parts := strings.SplitSeq(path, ".")
	for part := range parts {
		switch sch.Type {
		case SchemaTypeSet:
			return nil, nil, false, fmt.Errorf("invalid path %q: set indexing is not supported", path)
		case SchemaTypeList:
			index, err := strconv.Atoi(part)
			if err != nil {
				return nil, nil, false, fmt.Errorf("invalid index %q for %q: %w", part, path, err)
			}
			sch = sch.Items
			list, ok := data.([]any)
			if !ok {
				return nil, nil, false, fmt.Errorf("expected list %q at %q, got %T", part, path, data)
			}

			// Handle empty lists and index overflows gracefully.
			if index < 0 || index >= len(list) {
				return nil, nil, false, fmt.Errorf("invalid list %q at %q: index %d out of range (len=%d)", part, path, index, len(list))
			}

			data = list[index]
		case SchemaTypeObject:
			object, ok := data.(map[string]any)
			if !ok {
				return nil, nil, false, fmt.Errorf("expected object %q at %q, got %T", part, path, data)
			}

			sch, ok = sch.Properties[part]
			if !ok {
				return nil, nil, false, fmt.Errorf("key %q at path %q not found in schema", part, path)
			}

			prop, ok := object[part]
			if !ok {
				return zeroValue(sch.Type), sch, false, nil
			}
			data = prop
		case SchemaTypeMap:
			dict, ok := data.(map[string]any)
			if !ok {
				return nil, nil, false, fmt.Errorf("expected map %q at %q, got %T", part, path, data)
			}

			sch = sch.Items
			val, ok := dict[part]
			if !ok {
				return zeroValue(sch.Type), sch, false, nil
			}
			data = val
		case SchemaTypeString, SchemaTypeFloat, SchemaTypeInt, SchemaTypeBool:
			val, err := normalizeAny(sch, data, false, false, false)
			if err != nil {
				return nil, nil, false, fmt.Errorf("invalid value for %q at %q: %w", part, path, err)
			}
			data = val
		}

		// This is a preserved nil/unknown value for ModifyPlan.
		if _, ok := data.(tftypes.Value); ok {
			return zeroValue(sch.Type), sch, false, nil
		}
	}

	return data, sch, true, nil
}

// ResourceDataOpt configures a resourceData instance during construction.
type ResourceDataOpt func(*resourceData) error

// NewResourceData creates a new ResourceData from the given options.
// Create operation needs WithPlan and WithConfig.
// Update operation needs WithPlan, WithState and WithConfig.
// Read and Delete operations need WithState.
func NewResourceData(schema *Schema, idFields []string, opts ...ResourceDataOpt) (ResourceData, error) {
	rd := &resourceData{
		schema:   schema,
		idFields: idFields,
	}
	for _, opt := range opts {
		if err := opt(rd); err != nil {
			return nil, err
		}
	}
	return rd, nil
}

// WithPreservePlanValues keeps nil/unknown tftypes.Value entries in the plan map.
// Must be applied before WithPlan.
func WithPreservePlanValues() ResourceDataOpt {
	return func(d *resourceData) error {
		d.preservePlanValues = true
		return nil
	}
}

// WithIdentityFieldsOptional marks id fields that are left out of the ID when unset.
func WithIdentityFieldsOptional(fields []string) ResourceDataOpt {
	return func(d *resourceData) error {
		d.idFieldsOptional = fields
		return nil
	}
}

// splitID maps id onto idFields. Optional fields are trailing, so a shorter ID omits the last
// ones, which get "".
func splitID(id string, idFields, optional []string) ([]string, error) {
	n := min(max(strings.Count(id, "/")+1, len(idFields)-len(optional)), len(idFields))
	parts, err := schemautil.SplitResourceID(id, n)
	if err != nil {
		return nil, err
	}
	return append(parts, make([]string, len(idFields)-n)...), nil
}

// WithPlan decodes the Terraform plan into ResourceData.
func WithPlan(plan tfsdk.Plan) ResourceDataOpt {
	return func(d *resourceData) error {
		planMap, err := fromTFValue(d.schema, plan.Raw, d.preservePlanValues)
		if err != nil {
			return fmt.Errorf("failed to decode plan: %w", err)
		}
		d.plan = planMap
		return nil
	}
}

// WithPrivate uses the response's private state. A nil one isn't stored: the interface would be non-nil.
func WithPrivate[T interface {
	comparable
	privateState
}](private T) ResourceDataOpt {
	return func(d *resourceData) error {
		var zero T
		if private != zero {
			d.private = private
		}
		return nil
	}
}

// WithState decodes the Terraform state into ResourceData.
func WithState(state tfsdk.State) ResourceDataOpt {
	return func(d *resourceData) error {
		stateMap, err := fromTFValue(d.schema, state.Raw, false)
		if err != nil {
			return fmt.Errorf("failed to decode state: %w", err)
		}
		d.state = stateMap
		return nil
	}
}

// WithConfig decodes the Terraform config into ResourceData.
func WithConfig(config tfsdk.Config) ResourceDataOpt {
	return func(d *resourceData) error {
		configMap, err := fromTFValue(d.schema, config.Raw, false)
		if err != nil {
			return fmt.Errorf("failed to decode config: %w", err)
		}
		d.config = configMap

		configRaw, err := fromTFValue(d.schema, config.Raw, true)
		if err != nil {
			return fmt.Errorf("failed to decode raw config: %w", err)
		}
		d.configRaw = configRaw
		return nil
	}
}

// WithIsDataSource marks ResourceData as belonging to a data source.
func WithIsDataSource() ResourceDataOpt {
	return func(d *resourceData) error {
		d.isDataSource = true
		return nil
	}
}

// WithTestPlan sets the plan from a map. For tests only.
func WithTestPlan(plan map[string]any) ResourceDataOpt {
	return func(d *resourceData) error {
		d.plan = plan
		return nil
	}
}

// WithTestState sets the state from a map. For tests only.
func WithTestState(state map[string]any) ResourceDataOpt {
	return func(d *resourceData) error {
		d.state = state
		return nil
	}
}

// WithTestConfig sets the config from a map. For tests only.
func WithTestConfig(config map[string]any) ResourceDataOpt {
	return func(d *resourceData) error {
		d.config = config
		d.configRaw = config
		return nil
	}
}

// RequiresReplaceKeys returns the attributes ModifyPlan marked with RequiresReplace. For tests only.
func RequiresReplaceKeys(d ResourceData) []string {
	return d.requiresReplaceKeys()
}

// normalizeStateValue normalizes a top-level value for the state.
// A user config option can be an empty string, e.g., datadog_user_config.extra_tags_prefix = "".
// FlattenUserConfig keeps only the configured options, so the API's empty defaults don't get in.
func normalizeStateValue(key string, prop *Schema, value any, ignoreUnknownKeys bool) (any, error) {
	return normalizeAny(prop, value, ignoreUnknownKeys, true, isUserConfigBlock(key))
}

// normalizeTyped see normalizeAny for more details.
func normalizeTyped[T any](sch *Schema, m T, ignoreUnknownKeys bool, setFlow bool) (T, error) {
	v, err := normalizeAny(sch, m, ignoreUnknownKeys, setFlow, false)
	if err != nil {
		return m, err
	}

	t, ok := v.(T)
	if !ok {
		return t, fmt.Errorf("expected %T, got %T", t, m)
	}
	return t, nil
}

// asAnyMap returns the value as map[string]any. The fast path is a direct
// type assertion; the slow path uses reflection to convert any string-keyed
// map (e.g. map[string]string) so callers don't have to JSON round-trip
// strictly-typed maps to satisfy a map[string]any assertion. Entry values
// are returned as-is; downstream normalization handles their conversion.
func asAnyMap(value any) (map[string]any, bool) {
	if m, ok := value.(map[string]any); ok {
		return m, true
	}
	rv := reflect.ValueOf(value)
	if !rv.IsValid() || rv.Kind() != reflect.Map || rv.Type().Key().Kind() != reflect.String {
		return nil, false
	}
	out := make(map[string]any, rv.Len())
	for _, k := range rv.MapKeys() {
		out[k.String()] = rv.MapIndex(k).Interface()
	}
	return out, true
}

// asAnySlice mirrors asAnyMap for slices and arrays: fast path is a direct
// type assertion to []any, slow path reflects any slice/array element type
// into []any.
func asAnySlice(value any) ([]any, bool) {
	if s, ok := value.([]any); ok {
		return s, true
	}
	rv := reflect.ValueOf(value)
	if !rv.IsValid() || (rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array) {
		return nil, false
	}
	out := make([]any, rv.Len())
	for i := 0; i < rv.Len(); i++ {
		out[i] = rv.Index(i).Interface()
	}
	return out, true
}

// dereference dereferences a pointer: only a single level of indirection is allowed.
func dereference(value any) (any, error) {
	for i := 0; ; i++ {
		if lo.IsNil(value) {
			return nil, nil
		}

		val := reflect.ValueOf(value)
		if val.Kind() == reflect.Pointer && !val.IsNil() {
			value = val.Elem().Interface()
		} else {
			break
		}

		if i == 1 {
			return nil, fmt.Errorf("pointer to pointer not allowed")
		}
	}
	return value, nil
}

// normalizeAny
// For reads: returns a typed value from an "any" type, so you can safely do "any.(int)".
// For writes: validates and casts the value according to the schema.
// ignoreUnknownKeys — when true, unknown fields are ignored (useful when ResourceData.Flatten sets values; new fields from the API can be safely skipped).
// setFlow — when true, objects must be wrapped in a list. See Schema.IsObject for more details.
// keepEmpty — when true, setFlow keeps empty strings instead of removing them.
func normalizeAny(sch *Schema, value any, ignoreUnknownKeys, setFlow, keepEmpty bool) (any, error) {
	value, err := dereference(value)
	if err != nil {
		return nil, err
	}
	if value == nil {
		return zeroValue(sch.Type), nil
	}

	// Preserved nil/unknown values from ModifyPlan are not real data; treat
	// them as missing so Expand / tfValue don't trip on the raw tftypes.Value.
	// Mirrors the same special case in getOk.
	if _, ok := value.(tftypes.Value); ok {
		return zeroValue(sch.Type), nil
	}

	if sch.Type.IsPrimitive() {
		str := fmt.Sprint(value)
		var v any
		var err error
		switch sch.Type {
		case SchemaTypeString:
			if str == "" && setFlow && !keepEmpty && !(sch.Required && !sch.Nullable) {
				// We don't want to store empty strings in the state
				return nil, nil
			}
			return str, nil
		case SchemaTypeInt:
			v, err = strconv.Atoi(str)
		case SchemaTypeFloat:
			v, err = strconv.ParseFloat(str, 64)
		case SchemaTypeBool:
			v, err = strconv.ParseBool(str)
		}
		if err != nil {
			return nil, fmt.Errorf("failed to parse %q as %s: %w", str, sch.Type, err)
		}
		return v, nil
	}

	switch sch.Type {
	case SchemaTypeSet, SchemaTypeList:
		list, ok := asAnySlice(value)
		if !ok {
			if sch.IsObject && setFlow {
				// Objects are lists of a single object.
				list = append(list, value)
			} else {
				return nil, fmt.Errorf("expected set or list, got %T", value)
			}
		}
		if sch.IsObject && len(list) > 1 {
			return nil, fmt.Errorf("expected at most one object, got %d", len(list))
		}
		norm := make([]any, 0, len(list))
		for _, elem := range list {
			item, err := normalizeAny(sch.Items, elem, ignoreUnknownKeys, setFlow, keepEmpty)
			if err != nil {
				return nil, err
			}
			if sch.IsObject && !setFlow {
				// Objects are lists of a single object.
				// We need to return the object directly, not the list.
				return item, nil
			}
			norm = append(norm, item)
		}
		return norm, nil
	case SchemaTypeMap:
		dict, ok := asAnyMap(value)
		if !ok {
			return nil, fmt.Errorf("expected map, got %T", value)
		}
		norm := make(map[string]any, len(dict))
		for key, elem := range dict {
			itemSetFlow := setFlow
			if sch.Items.Type == SchemaTypeString {
				// Empty strings are valid map values. In particular, open API maps may
				// use them to distinguish a present key from an absent one.
				itemSetFlow = false
			}
			item, err := normalizeAny(sch.Items, elem, ignoreUnknownKeys, itemSetFlow, keepEmpty)
			if err != nil {
				return nil, err
			}
			norm[key] = item
		}
		return norm, nil
	case SchemaTypeObject:
		dict, ok := asAnyMap(value)
		if !ok {
			return nil, fmt.Errorf("expected object, got %T", value)
		}
		norm := make(map[string]any, len(dict))
		for key, elem := range dict {
			prop, ok := sch.Properties[key]
			if !ok {
				if ignoreUnknownKeys {
					// This is likely a new field from the API or a field we do not want to expose to the user.
					// Terraform might complain about unknown properties.
					continue
				}
				return nil, fmt.Errorf("unknown property %q", key)
			}
			item, err := normalizeAny(prop, elem, ignoreUnknownKeys, setFlow, keepEmpty)
			if err != nil {
				return nil, err
			}
			norm[key] = item
		}
		return norm, nil
	default:
		return nil, fmt.Errorf("can't normalize type: %T", value)
	}
}

// withoutPreserved copies a list, map or object without the nil/unknown values kept by
// WithPreservePlanValues, as if the plan was decoded without it.
func withoutPreserved(sch *Schema, data any) any {
	switch v := data.(type) {
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			if _, ok := item.(tftypes.Value); ok {
				out[i] = zeroValue(sch.Items.Type)
			} else {
				out[i] = withoutPreserved(sch.Items, item)
			}
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, item := range v {
			if _, ok := item.(tftypes.Value); ok {
				continue
			}
			itemSch := sch.Items
			if sch.Type == SchemaTypeObject {
				itemSch = sch.Properties[k]
			}
			out[k] = withoutPreserved(itemSch, item)
		}
		return out
	}
	return data
}

func zeroValue(kind SchemaType) any {
	switch kind {
	case SchemaTypeString:
		return ""
	case SchemaTypeInt:
		return 0
	case SchemaTypeFloat:
		return 0.0
	case SchemaTypeBool:
		return false
	case SchemaTypeList, SchemaTypeSet:
		return []any{}
	case SchemaTypeMap, SchemaTypeObject:
		return map[string]any{}
	}
	panic(fmt.Sprintf("unknown schema type: %q", kind))
}

func remarshal(in, out any) error {
	b, err := json.Marshal(in)
	if err != nil {
		return err
	}

	// Uses json.Number to avoid int->float64->int overflow issue.
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	return d.Decode(out)
}
