package protocore

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
)

// ResourceData is what a view reads and writes for one resource in one operation.
// The tool fills three sources, see WithPlan, WithState and WithConfig:
//
//	operation         plan             state           config
//	Create            desired values   -               desired values
//	Read, Delete      -                stored values   -
//	Update            desired values   stored values   desired values
//	data source Read  -                -               input
//
// Desired values are the Terraform plan, stored values the Terraform state. Config is the input
// as given: it has the write-only fields, which the plan doesn't.
// Keys are paths, e.g. "foo.0.bar". Get on a path missing in the schema panics.
type ResourceData interface {
	Schema() *Schema

	// ID is the identity fields joined with "/", empty before Create sets it.
	ID() string
	SetID(parts ...string) error
	IsNewResource() bool
	IsDataSource() bool
	IsResource() bool
	// HasPlan is false on Read and Delete: Get returns the stored values.
	HasPlan() bool
	// DeclaredOnly tells Flatten to keep only the values the config or the state declares, see WithDeclaredOnly.
	DeclaredOnly() bool

	// Get returns the value of key, or the zero value of its type, see GetOk.
	Get(key string) any
	// GetOk reads the plan, then the config, then the state. With a plan, the state gives only
	// "id" and the identity fields, so a removed value doesn't come back.
	GetOk(key string) (any, bool)
	// GetConfigOk reads only the config, e.g. to compare a read value with the input.
	GetConfigOk(key string) (any, bool)
	// GetState reads only the stored values, e.g. the ID fields an Update changes. It panics without state.
	GetState(key string) any
	GetStateOk(key string) (any, bool)
	// HasChange compares the plan with the state. An unknown planned value is a change.
	HasChange(key string) bool
	// HasChangeHoisted tells if a field hoisted from the API object has changed, see Schema.HoistedFrom.
	HasChangeHoisted(object string) bool
	// IsUnchanged tells if the plan changes nothing but the timeouts, see Data.IsUnchanged.
	IsUnchanged() bool

	// Set writes the value the tool stores: into the plan, else the state, else the config.
	// A nil value removes it.
	Set(key string, value any) error
	// Expand converts the plan to an API request, see Data.Expand.
	Expand(out any, modifiers ...MapModifier) error
	// Flatten writes an API response where Set writes, then sets the ID from the identity fields.
	Flatten(in any, modifiers ...MapModifier) error
}

// PlanData is ResourceData while a tool plans a change, e.g. Terraform's ModifyPlan.
// The plan keeps the Null and Unknown values, see WithPreservePlanValues.
type PlanData interface {
	ResourceData

	// HasState is false on create: no Read has stored the resource yet.
	HasState() bool
	// IsUnknown tells if a top-level planned value is known only after apply.
	IsUnknown(key string) bool
	// IsConfigUnknown distinguishes a configured expression from an omitted computed value.
	IsConfigUnknown(key string) bool
	// UserConfigChanges lists the options of a user config block that the update sends.
	UserConfigChanges(name string) []string
	// SetUnknown marks computed attributes as known only after apply, e.g. the ones a change resets.
	SetUnknown(keys ...string) error
	// RequiresReplace marks top-level attributes whose planned change replaces the resource.
	// Tools read the marks from the *Data they made, see [Data.RequiresReplaceKeys].
	RequiresReplace(keys ...string)
}

// Marker is a plan value that has no data yet. Get returns the zero value for it.
type Marker int

const (
	// Null is a value the configuration leaves unset.
	Null Marker = iota + 1
	// Unknown is a value known only after apply, e.g. a computed one.
	Unknown
)

// MapModifier edits the request in Expand or the response in Flatten.
type MapModifier func(d ResourceData, dto map[string]any) error

// SetIDFromFields sets the ID from the fields, leaving out the unset optional ones.
func SetIDFromFields(d ResourceData, fields, optional []string) error {
	id := make([]string, 0, len(fields))
	for i, name := range fields {
		v, ok := d.GetOk(name)
		if !ok {
			if slices.Contains(optional, name) {
				continue
			}
			return fmt.Errorf("no value for id field %q", name)
		}
		// Omitting a middle field would shift later values when the ID is split.
		if i != len(id) {
			return fmt.Errorf("id field %q is set but preceding optional field %q is not", name, fields[len(id)])
		}
		id = append(id, v.(string))
	}
	return d.SetID(id...)
}

// SplitID maps id onto idFields, see SetIDFromFields. Optional fields are trailing, so a shorter ID
// omits the last ones, which get "". Each part is path-unescaped.
func SplitID(id string, idFields, optional []string) ([]string, error) {
	n := min(max(strings.Count(id, "/")+1, len(idFields)-len(optional)), len(idFields))
	parts, err := SplitResourceID(id, n)
	if err != nil {
		return nil, err
	}
	return append(parts, make([]string, len(idFields)-n)...), nil
}

// BuildResourceID joins the parts into an ID, path-escaping each one.
func BuildResourceID(parts ...string) string {
	escaped := make([]string, len(parts))
	for i, part := range parts {
		escaped[i] = url.PathEscape(part)
	}
	return strings.Join(escaped, "/")
}

// SplitResourceID splits id into exactly n path-unescaped parts.
func SplitResourceID(id string, n int) ([]string, error) {
	parts := strings.SplitN(id, "/", n)
	for i, part := range parts {
		parts[i], _ = url.PathUnescape(part)
	}
	if len(parts) != n {
		return nil, fmt.Errorf("invalid resource id: %s", id)
	}
	return parts, nil
}

// SplitResourceID2 splits id into exactly two path-unescaped parts, see SplitResourceID.
func SplitResourceID2(id string) (string, string, error) {
	parts, err := SplitResourceID(id, 2)
	if err != nil {
		return "", "", err
	}
	return parts[0], parts[1], nil
}
