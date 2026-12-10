// Package modifiers has the request and response modifiers and the user config checks of the generated views.
// Every tool uses them: they must not import Terraform code, see protocore.TestBulkhead.
package modifiers

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"slices"

	avngen "github.com/aiven/go-client-codegen"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func ComposeMapModifiers(modifiers ...protocore.MapModifier) protocore.MapModifier {
	return func(d protocore.ResourceData, dto map[string]any) error {
		for _, modifier := range modifiers {
			if err := modifier(d, dto); err != nil {
				return err
			}
		}
		return nil
	}
}

// RenameFields renames field names terraform name -> dto name
func RenameFields(fields map[string]string) protocore.MapModifier {
	return func(_ protocore.ResourceData, dto map[string]any) error {
		for was, want := range fields {
			v, ok := dto[was]
			if ok {
				dto[want] = v
				delete(dto, was)
			}
		}
		return nil
	}
}

// SetFixedValues sets request fields, overriding the plan.
// Used for fields the user can't set, e.g. the discriminator of a polymorphic endpoint.
func SetFixedValues(values map[string]string) protocore.MapModifier {
	return func(_ protocore.ResourceData, dto map[string]any) error {
		for k, v := range values {
			dto[k] = v
		}
		return nil
	}
}

// ExpandUserConfig sends the block of the discriminator value as "user_config", e.g.,
// "datadog_user_config" for "datadog", see protocore.UserConfigBlock.
// Without the block, sends an empty object, as SDKv2 does: some requests require the field.
// The options get their API names, see expandOptions. An update sends the configured options, see protocore.KeepConfigured.
func ExpandUserConfig(discriminator string) protocore.MapModifier {
	return func(d protocore.ResourceData, dto map[string]any) error {
		block := protocore.UserConfigBlock(fmt.Sprint(dto[discriminator]))
		sch := d.Schema().Properties[block]
		var config map[string]any
		for name := range dto {
			if !protocore.IsUserConfigBlock(name) {
				continue
			}
			if v, ok := dto[name].(map[string]any); ok && name == block {
				config = v
				if !d.IsNewResource() && sch != nil {
					c, _ := d.GetConfigOk(name)
					config = protocore.KeepConfigured(sch.Items, config, protocore.FirstObject(c), protocore.FirstObject(d.GetState(name)))
				}
			}
			delete(dto, name)
		}

		if config == nil {
			config = make(map[string]any)
		}
		dropUnsetObjects(sch, config)
		if sch != nil {
			config = expandOptions(sch.Items, config, d.IsNewResource())
		}

		if err := checkIPFilterPurge(config); err != nil {
			return err
		}
		dto[userConfigField] = config
		return nil
	}
}

// expandOptions renames the options to the API names, e.g., {"foo__dot__bar": 1} is sent as {"foo.bar": 1}.
// Drops the create-only options on update: the API accepts them on create only, e.g., admin_password.
func expandOptions(sch *protocore.Schema, config map[string]any, isNew bool) map[string]any {
	result := make(map[string]any, len(config))
	for k, v := range config {
		p, ok := sch.Properties[k]
		switch {
		case !ok:
			result[k] = v
		case p.CreateOnly && !isNew:
		default:
			v = mapObjects(p, v, func(s *protocore.Schema, m map[string]any) any {
				return expandOptions(s, m, isNew)
			})

			// An empty block, e.g., public_access {}, isn't sent, as SDKv2 did
			if m, ok := v.(map[string]any); ok && p.IsObject && len(m) == 0 {
				continue
			}
			result[cmp.Or(p.JSONName, k)] = v
		}
	}
	return result
}

// flattenOptions renames the API options to the Terraform names, e.g., {"foo.bar": 1} is {"foo__dot__bar": 1}.
// The options of the same API name get the value each, e.g., ip_filter is ip_filter_string too,
// and a resource keeps the one set, see keepSetValues.
func flattenOptions(sch *protocore.Schema, config map[string]any) map[string]any {
	result := make(map[string]any, len(config))
	for k, p := range sch.Properties {
		name := cmp.Or(p.JSONName, k)
		v, ok := config[name]
		if !ok {
			continue
		}
		if name == "ip_filter" {
			v = convertIPFilter(p, v)
		}
		result[k] = mapObjects(p, v, func(s *protocore.Schema, m map[string]any) any { return flattenOptions(s, m) })
	}
	return result
}

// mapObjects applies f to an object, or to the objects of a list, e.g., to each ip_filter_object item.
func mapObjects(sch *protocore.Schema, v any, f func(*protocore.Schema, map[string]any) any) any {
	if sch.IsObject {
		sch = sch.Items
	}

	if m, ok := protocore.AsAnyMap(v); ok && sch.Type == protocore.SchemaTypeObject {
		return f(sch, m)
	}

	list, ok := protocore.AsAnySlice(v)
	if !ok || sch.Items == nil || sch.Items.Type != protocore.SchemaTypeObject {
		return v
	}

	result := make([]any, len(list))
	for i, item := range list {
		result[i] = mapObjects(sch.Items, item, f)
	}
	return result
}

// dropUnsetObjects removes the nested objects missing in the config: the plan has them as empty lists,
// which the API expects as objects.
func dropUnsetObjects(sch *protocore.Schema, value any) {
	if sch == nil {
		return
	}
	if sch.IsObject {
		// Expand unwraps the objects
		sch = sch.Items
	}

	switch v := value.(type) {
	case map[string]any:
		for k, item := range v {
			prop := sch.Properties[k]
			if list, ok := item.([]any); ok && len(list) == 0 && prop != nil && prop.IsObject {
				delete(v, k)
				continue
			}
			dropUnsetObjects(prop, item)
		}
	case []any:
		for _, item := range v {
			dropUnsetObjects(sch.Items, item)
		}
	}
}

// ValidateUserConfig fails when the config sets a block of another user config type,
// e.g. "datadog_user_config" when the discriminator value is "logs".
// The API never gets it, and Terraform rejects the state without it as an inconsistent result after apply.
func ValidateUserConfig(discriminator string) func(context.Context, avngen.Client, protocore.ResourceData) error {
	return func(_ context.Context, _ avngen.Client, d protocore.ResourceData) error {
		kind, ok := d.GetOk(discriminator)
		if !ok {
			// Unknown until apply
			return nil
		}

		block := protocore.UserConfigBlock(fmt.Sprint(kind))
		for name := range d.Schema().Properties {
			if name == block || !protocore.IsUserConfigBlock(name) {
				continue
			}
			if list, _ := protocore.AsAnySlice(d.Get(name)); len(list) > 0 {
				return fmt.Errorf("%s can't be set when %s is %q", name, discriminator, kind)
			}
		}
		return nil
	}
}

// RequireUserConfig fails the create plan without the block of a type with required options, which the API rejects.
// An update without it keeps the API settings, see protocore.ResourceData.Expand.
func RequireUserConfig(discriminator string, kinds ...string) func(context.Context, avngen.Client, protocore.PlanData) error {
	return func(_ context.Context, _ avngen.Client, d protocore.PlanData) error {
		kind := fmt.Sprint(d.Get(discriminator))
		if !d.IsNewResource() || !slices.Contains(kinds, kind) {
			return nil
		}

		block := protocore.UserConfigBlock(kind)
		if list, _ := protocore.AsAnySlice(d.Get(block)); len(list) > 0 || d.IsUnknown(block) {
			return nil
		}
		return fmt.Errorf("%s is required when %s is %q", block, discriminator, kind)
	}
}

// userConfigField is the API field of every type, e.g., {"endpoint_type": "datadog", "user_config": {...}}.
const userConfigField = "user_config"

// FlattenUserConfig is the reverse of ExpandUserConfig.
// The API returns the defaults too, so a resource keeps only the options set in the plan or the state,
// and no block when none is set. Otherwise, the defaults show up as diffs, or as blocks missing in the config.
// A data source keeps all the options, and sets no block for an empty field.
func FlattenUserConfig(discriminator string) protocore.MapModifier {
	return func(d protocore.ResourceData, dto map[string]any) error {
		config, _ := dto[userConfigField].(map[string]any)
		delete(dto, userConfigField)

		kind, ok := dto[discriminator]
		if !ok {
			kind = d.Get(discriminator)
		}

		name := protocore.UserConfigBlock(fmt.Sprint(kind))
		sch, ok := d.Schema().Properties[name]
		if !ok {
			return nil
		}

		config = flattenOptions(sch.Items, config)
		if d.IsResource() {
			if v, ok := keepSetValues(sch, config, d.Get(name), !d.HasPlan()); ok {
				dto[name] = v
			}
			return nil
		}

		if len(config) > 0 {
			dto[name] = config
		}
		return nil
	}
}

// keepSetValues returns the response value with only the object fields set in known,
// the plan or the state value of the same schema. The objects of a list are matched by index.
// Other lists, sets and maps are kept whole. Returns false when known is not set.
// With grow, a nonempty list keeps the response objects beyond known, see keepSetItems.
// The create-only options keep the known value: the API might not return them, e.g., admin_password.
func keepSetValues(sch *protocore.Schema, rsp, known any, grow bool) (any, bool) {
	if sch == nil {
		return nil, false
	}

	if sch.IsObject {
		list, _ := protocore.AsAnySlice(known)
		if len(list) == 0 {
			return nil, false
		}
		known, sch = list[0], sch.Items
	}

	if known == nil {
		return nil, false
	}

	switch {
	case sch.Type == protocore.SchemaTypeList && sch.Items != nil && sch.Items.Type == protocore.SchemaTypeObject:
		return keepSetItems(sch.Items, rsp, known, grow), true
	case sch.Type != protocore.SchemaTypeObject:
		return rsp, true
	}

	knownObj, _ := protocore.AsAnyMap(known)
	rspObj, _ := protocore.AsAnyMap(rsp)
	result := make(map[string]any, len(knownObj))
	for k, v := range rspObj {
		if v == nil {
			continue
		}
		if v, ok := keepSetValues(sch.Properties[k], v, knownObj[k], grow); ok {
			result[k] = v
		}
	}

	for k, v := range knownObj {
		if p := sch.Properties[k]; p != nil && p.CreateOnly && v != nil && result[k] == nil {
			result[k] = v
		}
	}
	return result, true
}

// keepSetItems filters each response object by the known object of the same index.
// The response objects without a known one are dropped, e.g. the default clickhouse_postgresql databases,
// unless grow is set and known isn't empty: on Read, the objects added outside of Terraform show up in the plan.
// On apply, the state must have the planned number of objects.
func keepSetItems(sch *protocore.Schema, rsp, known any, grow bool) []any {
	rspList, _ := protocore.AsAnySlice(rsp)
	knownList, _ := protocore.AsAnySlice(known)
	n := min(len(rspList), len(knownList))
	if grow && len(knownList) > 0 {
		n = len(rspList)
	}
	result := make([]any, n)
	for i := range result {
		result[i] = rspList[i]
		if i >= len(knownList) {
			continue
		}
		if kept, ok := keepSetValues(sch, rspList[i], knownList[i], grow); ok {
			result[i] = kept
		}
	}
	return result
}

// AllowIPFilterPurge confirms sending an empty ip_filter, which blocks all the traffic to the service.
const AllowIPFilterPurge = "AIVEN_ALLOW_IP_FILTER_PURGE"

// checkIPFilterPurge requires AllowIPFilterPurge to send an empty ip_filter.
func checkIPFilterPurge(config map[string]any) error {
	if v, ok := config["ip_filter"].([]any); !ok || len(v) > 0 {
		return nil
	}
	if _, ok := os.LookupEnv(AllowIPFilterPurge); ok {
		return nil
	}
	return fmt.Errorf(
		"ip_filter list is empty, but %[1]s is not set. Please set %[1]s to confirm that you want "+
			"to remove all IP filters, which is going to block all traffic to the service",
		AllowIPFilterPurge,
	)
}

// convertIPFilter fits the items to the option: the API returns them as sent, strings or objects,
// e.g., "10.0.0.0/8" is {"network": "10.0.0.0/8"} in ip_filter_object, and the other way round.
func convertIPFilter(sch *protocore.Schema, v any) any {
	list, ok := protocore.AsAnySlice(v)
	if !ok || sch.Items == nil {
		return v
	}

	result := make([]any, len(list))
	for i, item := range list {
		m, isObject := protocore.AsAnyMap(item)
		switch {
		case isObject && sch.Items.Type == protocore.SchemaTypeString:
			item = m["network"]
		case !isObject && sch.Items.Type == protocore.SchemaTypeObject:
			item = map[string]any{"network": item}
		}
		result[i] = item
	}
	return result
}
