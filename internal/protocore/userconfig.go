package protocore

import (
	"cmp"
	"maps"
	"strings"
)

// KeepConfigured returns the plan without the options removed from the config, which the plan has from the state,
// as SDKv2 sent the config only. The API keeps them, e.g., removing alerting_enabled = true sends nothing, and the API
// keeps true. So does removing every block of a list, e.g., datadog_tags. Except an IP filter cleared, see clearsIPFilter.
func KeepConfigured(sch *Schema, plan, config, state map[string]any) map[string]any {
	result := maps.Clone(plan)
	for k, p := range sch.Properties {
		_, configured := config[k]
		switch {
		case p.IsObject:
			if c := FirstObject(plan[k]); c != nil && configured {
				result[k] = KeepConfigured(p.Items, c, FirstObject(config[k]), FirstObject(state[k]))
			} else {
				delete(result, k)
			}
		case isFieldConfigured(sch, config, k):
			delete(result, k)
		case clearsIPFilter(k, plan, config, state):
			result[k] = []any{}
		case isBlockList(p) && isMapValueUnsetOrEmpty(config, k), !configured:
			delete(result, k)
		}
	}
	return result
}

// isFieldConfigured tells if another option of the API field has items, e.g., ip_filter_string for ip_filter.
func isFieldConfigured(sch *Schema, config map[string]any, name string) bool {
	field := cmp.Or(sch.Properties[name].JSONName, name)
	for k, p := range sch.Properties {
		if k != name && cmp.Or(p.JSONName, k) == field && !isMapValueUnsetOrEmpty(config, k) {
			return true
		}
	}
	return false
}

// FirstObject returns the object of a block, which the state keeps as a list: [{"a": 1}] is {"a": 1}.
func FirstObject(v any) map[string]any {
	if list, ok := AsAnySlice(v); ok {
		if len(list) == 0 {
			return nil
		}
		v = list[0]
	}
	m, _ := AsAnyMap(v)
	return m
}

// userConfigSuffix is the suffix of a block name, e.g., "datadog_user_config".
const userConfigSuffix = "_user_config"

// UserConfigBlock names the block of a user config type "<type>_user_config", or "<type>" for the legacy blocks.
func UserConfigBlock(kind string) string {
	switch kind {
	// The endpoint types whose blocks SDKv2 named without the suffix.
	// Kept for compatibility, never add more: the definition renames the blocks to match.
	// todo: rename to "<type>_user_config" in v5.0.0.
	case "external_google_cloud_bigquery", "external_postgresql":
		return kind
	}
	return kind + userConfigSuffix
}

// IsUserConfigBlock reports whether the field is a user config block. A legacy block is named as its type.
func IsUserConfigBlock(name string) bool {
	return strings.HasSuffix(name, userConfigSuffix) || UserConfigBlock(name) == name
}

func isBlockList(sch *Schema) bool {
	return sch != nil && sch.Type == SchemaTypeList && !sch.IsAttribute && sch.Items != nil && sch.Items.Type == SchemaTypeObject
}
