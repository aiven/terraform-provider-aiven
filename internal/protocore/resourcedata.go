package protocore

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/google/go-cmp/cmp"
	"github.com/samber/lo"
)

const idField = "id"

// Data is the map-backed ResourceData. Each tool decodes its plan, state and config into maps,
// see WithPlan, and encodes Result back.
type Data struct {
	schema                         *Schema
	plan, state, config, configRaw map[string]any
	idFields                       []string
	idFieldsOptional               []string
	isDataSource                   bool
	preservePlanValues             bool
	declaredOnly                   bool
	requiresReplace                []string
}

var _ PlanData = (*Data)(nil)

func (d *Data) GetConfigOk(key string) (any, bool) {
	v, _, ok, err := getOk(d.schema, d.config, key)
	if err != nil {
		panic(fmt.Errorf("failed to get value for %q from config: %w", key, err))
	}
	return v, ok
}

// ID returns the value of the "id" field
// which is mandatory for all resources and datasources.
func (d *Data) ID() string {
	return d.Get(idField).(string)
}

// IsNewResource returns true if the resource is being created.
func (d *Data) IsNewResource() bool {
	return d.ID() == ""
}

// IsDataSource returns true if the ResourceData was created for a data source.
func (d *Data) IsDataSource() bool {
	return d.isDataSource
}

// IsResource returns true if the ResourceData was created for a managed resource.
func (d *Data) IsResource() bool {
	return !d.isDataSource
}

// SetID sets the value of the "id" field in path-like format.
func (d *Data) SetID(parts ...string) error {
	return d.Set(idField, strings.Join(parts, "/"))
}

// RequiresReplace marks top-level attributes whose planned value forces the resource to be
// replaced. Only ModifyPlan applies it: the schema plan modifiers that usually decide replacement
// have already run by the time a value is computed there, so a value ModifyPlan writes itself
// (for instance a file checksum) needs this to trigger a replacement.
func (d *Data) RequiresReplace(keys ...string) {
	for _, key := range keys {
		if _, ok := d.schema.Properties[key]; !ok {
			panic(fmt.Errorf("failed to mark %q for replacement: unknown attribute", key))
		}

		if !slices.Contains(d.requiresReplace, key) {
			d.requiresReplace = append(d.requiresReplace, key)
		}
	}
}

// RequiresReplaceKeys returns the attributes marked with RequiresReplace.
func (d *Data) RequiresReplaceKeys() []string {
	return d.requiresReplace
}

// IsUnknown tells if a top-level planned value is unknown until apply, e.g., a dynamic block over an unknown list.
// Get returns a zero value for it, see WithPreservePlanValues.
func (d *Data) IsUnknown(key string) bool {
	return d.plan[key] == Unknown
}

// IsConfigUnknown reports whether a top-level input is unknown until apply.
func (d *Data) IsConfigUnknown(key string) bool {
	return d.configRaw[key] == Unknown
}

func (d *Data) HasPlan() bool {
	return d.plan != nil
}

func (d *Data) HasState() bool {
	return d.state != nil
}

// Schema returns the schema of the resource.
// NOTE: do not modify the schema.
func (d *Data) Schema() *Schema {
	return d.schema
}

// Result returns what the tool stores after the operation: the plan with what Set and Flatten wrote,
// else the state, else the config of a data source. It's Data's own copy, see WithPlan:
//
//	d, _ := NewData(sch, nil, WithPlan(plan))
//	_ = d.Set("name", "b") // plan["name"] is unchanged, d.Result()["name"] is "b"
func (d *Data) Result() map[string]any {
	if d.plan != nil {
		return d.plan
	}
	if d.state != nil {
		return d.state
	}
	return d.config
}

// Get returns value from plan, state or config that can be safely cast to the expected type.
func (d *Data) Get(key string) any {
	v, _ := d.GetOk(key)
	return v
}

// GetOk looks up a value by key, checking plan, then config, then state. Returns the value and whether it was found.
// With a plan, only write-only fields come from the config: they're always null in the plan.
// At apply the config is the raw HCL, ignore_changes included, so it can contradict the plan.
// ID fields are read from the state even if the plan is not present.
func (d *Data) GetOk(key string) (any, bool) {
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
	if d.config != nil && (d.plan == nil || sch.WriteOnly) {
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
			parts, err := SplitID(idStr, d.idFields, d.idFieldsOptional)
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
func (d *Data) GetState(key string) any {
	if d.state == nil {
		panic(fmt.Errorf("state is nil"))
	}
	v, _ := d.GetStateOk(key)
	return v
}

// GetStateOk reads only prior state. During Create there is no prior state,
// even after the new resource's ID has been checkpointed in the plan.
func (d *Data) GetStateOk(key string) (any, bool) {
	v, _, ok, err := getOk(d.schema, d.state, key)
	if err != nil {
		panic(fmt.Errorf("failed to get value for %q from state: %w", key, err))
	}
	return v, ok
}

// HasChangeHoisted reports whether any field hoisted from the object has changed, see Schema.HoistedFrom.
func (d *Data) HasChangeHoisted(object string) bool {
	for name, sch := range d.schema.Properties {
		if sch.HoistedFrom == object && d.HasChange(name) {
			return true
		}
	}
	return false
}

func (d *Data) HasChange(key string) bool {
	if (d.plan == nil) && (d.state == nil) {
		return false
	}

	// A value unknown until apply may change, e.g., the ID of a VPC created in the same apply
	if d.IsUnknown(key) {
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
// e.g., ["public_access"]: the configured ones, and an IP filter cleared, see KeepConfigured.
// A removed option is no change: the update doesn't send it, and the API keeps the value.
// Except in a list item: the update replaces the list, see the Terraform adapter's UserConfigItemsPlanModifier.
func (d *Data) UserConfigChanges(name string) []string {
	sch := d.schema.Properties[name]
	plan := FirstObject(d.plan[name])
	if sch == nil || sch.Items == nil || plan == nil || d.state == nil {
		return nil
	}

	config, state := FirstObject(d.configRaw[name]), FirstObject(d.state[name])
	const inItem = false
	var changed []string
	for k, v := range config {
		if configured(sch.Items.Properties[k], v, state[k], inItem) {
			changed = append(changed, k)
		}
	}
	for k, v := range KeepConfigured(sch.Items, plan, FirstObject(d.config[name]), state) {
		c, ok := config[k]
		if (!ok || c == Null) && !cmp.Equal(v, state[k]) {
			changed = append(changed, k)
		}
	}
	slices.Sort(changed)
	return changed
}

// configured tells if cfg sets a value that differs from state, see UserConfigChanges.
// In a list item, a removed field is a change too, unless the state has zero or the API default, which SDKv2
// stored for an unset field: the update replaces the list, see UserConfigItemsPlanModifier.
func configured(sch *Schema, cfg, state any, inItem bool) bool {
	if sch == nil {
		sch = new(Schema)
	}

	switch c := cfg.(type) {
	case Marker:
		return c == Unknown || c == Null && inItem && !isZeroValue(state) && !sch.IsDefault(state)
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
			for i, v := range c {
				equal := func(s any) bool {
					return cmp.Equal(v, s)
				}
				// Terraform keeps both sets in the same order, so an unchanged one needs no scan
				if !equal(st[i]) && !slices.ContainsFunc(st, equal) {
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
				if !sch.IsObject || changes(item, nil) {
					return true
				}
			case sch.Type == SchemaTypeSet:
				unchanged := func(s any) bool {
					return !changes(item, s)
				}
				if !unchanged(st[i]) && !slices.ContainsFunc(st, unchanged) {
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

// isZeroValue tells if the state value is unset: nil, an empty list or map, or "", 0 or false, which SDKv2 stored for unset.
func isZeroValue(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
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
// {"foo": 1, "bar": Null} → {"foo": 1}. An unknown value is a change, so it stays.
func withoutNulls(v any) any {
	switch v := v.(type) {
	case map[string]any:
		result := make(map[string]any, len(v))
		for k, item := range v {
			if item != Null {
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
func (d *Data) Set(key string, value any) error {
	prop, ok := d.schema.Properties[key]
	if !ok {
		return fmt.Errorf("key %q not found in schema", key)
	}

	state := d.Result()
	if state == nil {
		return fmt.Errorf("can't set %q: the data has no plan, state or config", key)
	}
	if value == nil {
		// Nil is a special case, means "remove"
		delete(state, key)
		return nil
	}
	norm, err := normalizeStateValue(key, prop, value, false)
	if err != nil {
		return err
	}
	state[key] = norm
	return nil
}

// SetUnknown marks the computed attributes as unknown during ModifyPlan so Read can
// determine their values during apply, e.g., the values a plan change resets.
// Unknown values cannot be written to state.
func (d *Data) SetUnknown(keys ...string) error {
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
		d.plan[key] = Unknown
	}
	return nil
}

// Expand converts the plan to Request.
// On update, returns ErrNoChanges when the plan changes nothing but the timeouts, see IsUnchanged.
// It doesn't run the modifiers then: they may look up the values in the API.
// A changed field outside the request still counts, e.g., password_wo_version, which triggers a password reset.
// The write-only values aren't in the plan: their version fields trigger the update.
// An update that sends several requests must not stop at the first one.
func (d *Data) Expand(out any, modifiers ...MapModifier) error {
	if d.plan == nil {
		return fmt.Errorf("no plan provided")
	}
	if d.IsUnchanged() {
		return ErrNoChanges
	}

	v, err := normalizeAny(d.schema, d.plan, false, false, false)
	if err != nil {
		return err
	}
	norm := v.(map[string]any) // an object schema normalizes a map to a map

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

		// A removed string or collection is sent empty to override the backend value: the read stores it as null.
		// A bool or a number isn't: the read would store the zero the plan doesn't have.
		_, ok = norm[k]
		if !ok && !sch.ZeroNotAllowed {
			switch sch.Type {
			case SchemaTypeString, SchemaTypeList, SchemaTypeSet, SchemaTypeMap:
				norm[k] = ZeroValue(sch.Type)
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
	return Remarshal(&norm, out)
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

// IsUnchanged tells if the plan matches the state, apart from the timeouts, the computed fields the plan doesn't set,
// e.g., unknown until apply or a removed block, and the fields Expand doesn't send: the create-only ones,
// and the user config options, see UserConfigChanges.
func (d *Data) IsUnchanged() bool {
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
			// On apply the raw config includes edits suppressed by ignore_changes.
			// Only the options that also changed in the plan warrant an API update.
			planned, prior := FirstObject(plan[k]), FirstObject(state[k])
			for _, name := range d.UserConfigChanges(k) {
				if !reflect.DeepEqual(planned[name], prior[name]) {
					return false
				}
			}
			delete(plan, k)
			delete(state, k)
		}
	}
	return reflect.DeepEqual(plan, state)
}

// Flatten converts the Response to State.
func (d *Data) Flatten(in any, modifiers ...MapModifier) error {
	state := d.Result()
	if state == nil {
		return fmt.Errorf("can't flatten: the data has no plan, state or config")
	}
	var m map[string]any
	err := Remarshal(in, &m)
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

	d.pruneResourceComputedObjectBlocks(state, norm)
	d.pruneUnsetEmptyCollections(state, norm)
	maps.Copy(state, norm)
	return SetIDFromFields(d, d.idFields, d.idFieldsOptional)
}

func (d *Data) pruneResourceComputedObjectBlocks(state, norm map[string]any) {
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

		if !d.declaredOnly {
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
func (d *Data) pruneUnsetEmptyCollections(state, norm map[string]any) {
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

// getOk returns a value by a path:
//
//	{
//	  "foo": [{"bar": [{"baz": "wrong!"}, {"baz": "here!"}]}]
//	}
//
// Returns "here!" when path is "foo.0.bar.1.baz"
//
// A missing value is the zero value of the path's own type, e.g. "" for "foo.0.bar" when foo is
// absent or an empty list. So is nil, and a Null or Unknown kept for ModifyPlan.
// A path the schema doesn't have is an error, whatever the data, and so is indexing a set.
func getOk(sch *Schema, data any, path string) (any, *Schema, bool, error) {
	if path == "" {
		return nil, nil, false, fmt.Errorf("key is empty")
	}

	if sch == nil {
		return nil, nil, false, fmt.Errorf("schema is nil")
	}

	parts := strings.Split(path, ".")
	for i, part := range parts {
		parent := sch.Type
		next, index, err := childSchema(sch, part, path)
		if err != nil {
			return nil, nil, false, err
		}
		sch = next

		var found bool
		switch parent {
		case SchemaTypeList:
			list, ok := data.([]any)
			if !ok {
				return nil, nil, false, fmt.Errorf("expected list %q at %q, got %T", part, path, data)
			}
			if found = index < len(list); found {
				data = list[index]
			}
		default:
			object, ok := data.(map[string]any)
			if !ok {
				return nil, nil, false, fmt.Errorf("expected %s %q at %q, got %T", parent, part, path, data)
			}
			data, found = object[part]
		}

		if _, marker := data.(Marker); !found || data == nil || marker {
			for _, part := range parts[i+1:] {
				if sch, _, err = childSchema(sch, part, path); err != nil {
					return nil, nil, false, err
				}
			}
			return ZeroValue(sch.Type), sch, false, nil
		}
	}

	return data, sch, true, nil
}

// childSchema returns the schema of part, a step of path under sch, and its index when sch is a list.
func childSchema(sch *Schema, part, path string) (*Schema, int, error) {
	switch sch.Type {
	case SchemaTypeSet:
		return nil, 0, fmt.Errorf("invalid path %q: set indexing is not supported", path)
	case SchemaTypeList:
		index, err := strconv.Atoi(part)
		if err == nil && index < 0 {
			err = fmt.Errorf("negative index")
		}
		if err != nil {
			return nil, 0, fmt.Errorf("invalid index %q for %q: %w", part, path, err)
		}
		return sch.Items, index, nil
	case SchemaTypeMap:
		return sch.Items, 0, nil
	case SchemaTypeObject:
		prop, ok := sch.Properties[part]
		if !ok {
			return nil, 0, fmt.Errorf("key %q at path %q not found in schema", part, path)
		}
		return prop, 0, nil
	}
	return nil, 0, fmt.Errorf("invalid path %q: %s has no field %q", path, sch.Type, part)
}

// DataOpt configures Data during construction.
type DataOpt func(*Data) error

// NewData creates Data from the options.
// Create operation needs WithPlan and WithConfig.
// Update operation needs WithPlan, WithState and WithConfig.
// Read and Delete operations need WithState.
func NewData(schema *Schema, idFields []string, opts ...DataOpt) (*Data, error) {
	d := &Data{
		schema:   schema,
		idFields: idFields,
	}
	for _, opt := range opts {
		if err := opt(d); err != nil {
			return nil, err
		}
	}
	return d, nil
}

// WithPreservePlanValues keeps the null and unknown plan values as Null and Unknown.
// Must be applied before the tool's option that decodes the plan.
func WithPreservePlanValues() DataOpt {
	return func(d *Data) error {
		d.preservePlanValues = true
		return nil
	}
}

// PreservesPlanValues tells the tool to decode null and unknown plan values as Null and Unknown.
func (d *Data) PreservesPlanValues() bool {
	return d.preservePlanValues
}

// WithIdentityFieldsOptional marks id fields that are left out of the ID when unset.
func WithIdentityFieldsOptional(fields []string) DataOpt {
	return func(d *Data) error {
		d.idFieldsOptional = fields
		return nil
	}
}

// WithPlan sets the plan. Data copies it, as WithState and WithConfig do: the tool's map never changes.
func WithPlan(plan map[string]any) DataOpt {
	return func(d *Data) error {
		d.plan = cloneMap(plan)
		return nil
	}
}

// WithState sets the state.
func WithState(state map[string]any) DataOpt {
	return func(d *Data) error {
		d.state = cloneMap(state)
		return nil
	}
}

// WithConfig sets the config. raw keeps the null and unknown values as Null and Unknown.
func WithConfig(config, raw map[string]any) DataOpt {
	return func(d *Data) error {
		d.config = cloneMap(config)
		d.configRaw = cloneMap(raw)
		return nil
	}
}

// cloneMap copies the map[string]any and []any containers of m, which Set and Flatten replace or
// prune. Other values, e.g. a []string, are shared: Data never edits a value in place.
// A nil m stays nil: no plan is not an empty plan.
func cloneMap(m map[string]any) map[string]any {
	c, _ := cloneValue(m).(map[string]any)
	return c
}

func cloneValue(v any) any {
	switch v := v.(type) {
	case map[string]any:
		if v == nil {
			return v
		}
		out := make(map[string]any, len(v))
		for k, item := range v {
			out[k] = cloneValue(item)
		}
		return out
	case []any:
		if v == nil {
			return v
		}
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = cloneValue(item)
		}
		return out
	}
	return v
}

// WithDeclaredOnly makes a resource's Flatten keep only what the config or the state declares:
// the computed blocks and the user config options, see FlattenUserConfig. Terraform requires it:
// it can't store a block the configuration lacks, and the API defaults would show up as diffs.
func WithDeclaredOnly() DataOpt {
	return func(d *Data) error {
		d.declaredOnly = true
		return nil
	}
}

// DeclaredOnly tells if Flatten keeps only the declared values, see WithDeclaredOnly.
func (d *Data) DeclaredOnly() bool {
	return d.declaredOnly
}

// WithIsDataSource marks Data as belonging to a data source.
func WithIsDataSource() DataOpt {
	return func(d *Data) error {
		d.isDataSource = true
		return nil
	}
}

// normalizeStateValue normalizes a top-level value for the state.
// A user config option can be an empty string, e.g., datadog_user_config.extra_tags_prefix = "".
// The FlattenUserConfig modifier keeps only the configured options, so the API's empty defaults don't get in.
func normalizeStateValue(key string, prop *Schema, value any, ignoreUnknownKeys bool) (any, error) {
	return normalizeAny(prop, value, ignoreUnknownKeys, true, IsUserConfigBlock(key))
}

// AsAnyMap returns the value as map[string]any. The fast path is a direct
// type assertion; the slow path uses reflection to convert any string-keyed
// map (e.g. map[string]string) so callers don't have to JSON round-trip
// strictly-typed maps to satisfy a map[string]any assertion. Entry values
// are returned as-is; downstream normalization handles their conversion.
func AsAnyMap(value any) (map[string]any, bool) {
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

// AsAnySlice mirrors AsAnyMap for slices and arrays: fast path is a direct
// type assertion to []any, slow path reflects any slice/array element type
// into []any.
func AsAnySlice(value any) ([]any, bool) {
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
		return ZeroValue(sch.Type), nil
	}

	// Preserved nil/unknown values from ModifyPlan are not real data; treat
	// them as missing so Expand and tfValue skip them.
	// Mirrors the same special case in getOk.
	if _, ok := value.(Marker); ok {
		return ZeroValue(sch.Type), nil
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
		list, ok := AsAnySlice(value)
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
		dict, ok := AsAnyMap(value)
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
		dict, ok := AsAnyMap(value)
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
			if _, ok := item.(Marker); ok {
				out[i] = ZeroValue(sch.Items.Type)
			} else {
				out[i] = withoutPreserved(sch.Items, item)
			}
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, item := range v {
			if _, ok := item.(Marker); ok {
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

// ZeroValue is what Get returns for an unset value of the type.
func ZeroValue(kind SchemaType) any {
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

// Remarshal marshals "in" object to "out" through json.
func Remarshal(in, out any) error {
	b, err := json.Marshal(in)
	if err != nil {
		return err
	}

	// Uses json.Number to avoid int->float64->int overflow issue.
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	return d.Decode(out)
}
