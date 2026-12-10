package protocore

import (
	"slices"
)

// TODO: ip_filter is service-specific; after the service migration, move this file to the modifiers package.

// IPFilterOptions set the same "ip_filter" field of a user config.
var IPFilterOptions = []string{"ip_filter", "ip_filter_string", "ip_filter_object"}

// clearsIPFilter tells if an update sends "ip_filter": [] for an option the config removes, which the state has,
// unless it's a default list, which the API keeps, see IsDefaultIPFilter.
// The plan has no blocks for removed ip_filter_object, as in SDKv2, and IPFilterPlanModifier clears a removed list.
func clearsIPFilter(name string, plan, config, state map[string]any) bool {
	if plan[name] == Unknown {
		return false
	}
	p, _ := AsAnySlice(plan[name])
	s, _ := AsAnySlice(state[name])
	return slices.Contains(IPFilterOptions, name) &&
		isMapValueUnsetOrEmpty(config, name) &&
		len(p) == 0 &&
		len(s) > 0 &&
		!IsDefaultIPFilter(s)
}

// ipFilterDefaults are the lists the API sets when ip_filter is not sent, sorted.
var ipFilterDefaults = [][]string{
	{"0.0.0.0/0"},
	{"0.0.0.0/0", "::/0"},
}

// IsDefaultIPFilter tells if the items are a list the API sets when ip_filter is not sent, in any order.
// An item is a CIDR or an object with the network, e.g., "0.0.0.0/0" or {"network": "0.0.0.0/0"}.
func IsDefaultIPFilter(items []any) bool {
	cidrs := make([]string, len(items))
	for i, v := range items {
		if m, ok := AsAnyMap(v); ok {
			v = m["network"]
		}
		cidrs[i], _ = v.(string)
	}
	slices.Sort(cidrs)
	equal := func(d []string) bool {
		return slices.Equal(d, cidrs)
	}
	return slices.ContainsFunc(ipFilterDefaults, equal)
}
