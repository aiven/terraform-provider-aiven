package terraform

import (
	"fmt"
	"math/rand"
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/aiven/terraform-provider-aiven/internal/plugin/modifiers"
	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

var roundTripItemType = types.ObjectType{AttrTypes: map[string]attr.Type{
	"name":    types.StringType,
	"fmt":     types.StringType,
	"acks":    types.Int64Type,
	"enabled": types.BoolType,
	"desc":    types.StringType,
}}

func roundTripSchema() *protocore.Schema {
	tables := &protocore.Schema{
		Type:     protocore.SchemaTypeList,
		Computed: true,
		Items: &protocore.Schema{
			Type:     protocore.SchemaTypeObject,
			Computed: true,
			Properties: map[string]*protocore.Schema{
				"name":    {Type: protocore.SchemaTypeString, Required: true},
				"fmt":     {Type: protocore.SchemaTypeString, Required: true},
				"acks":    {Type: protocore.SchemaTypeInt, Default: -1, Computed: true},
				"enabled": {Type: protocore.SchemaTypeBool, Default: true, Computed: true},
				"desc":    {Type: protocore.SchemaTypeString, Computed: true},
			},
		},
	}
	uc := &protocore.Schema{
		Type:         protocore.SchemaTypeList,
		IsObject:     true,
		IsUserConfig: true,
		Computed:     true,
		Items: &protocore.Schema{
			Type: protocore.SchemaTypeObject,
			Properties: map[string]*protocore.Schema{
				"tables": tables,
			},
		},
	}
	return &protocore.Schema{
		Type: protocore.SchemaTypeObject,
		Properties: map[string]*protocore.Schema{
			"id":              {Type: protocore.SchemaTypeString, Computed: true},
			"kind":            {Type: protocore.SchemaTypeString},
			"foo_user_config": uc,
		},
	}
}

func toMap(v attr.Value, raw bool) map[string]any {
	o := v.(types.Object)
	m := map[string]any{}
	for k, a := range o.Attributes() {
		switch {
		case a.IsUnknown():
			if raw {
				m[k] = protocore.Unknown
			}
		case a.IsNull():
			if raw {
				m[k] = protocore.Null
			}
		default:
			switch x := a.(type) {
			case types.String:
				m[k] = x.ValueString()
			case types.Int64:
				m[k] = int(x.ValueInt64())
			case types.Bool:
				m[k] = x.ValueBool()
			}
		}
	}
	return m
}

func listItems(items []attr.Value, raw bool) []any {
	out := make([]any, len(items))
	for i, v := range items {
		out[i] = toMap(v, raw)
	}
	return out
}

func randomItem(r *rand.Rand, name string) attr.Value {
	pickS := func(vals ...string) types.String {
		i := r.Intn(len(vals) + 1)
		if i == len(vals) {
			return types.StringNull()
		}
		return types.StringValue(vals[i])
	}
	pickI := func(vals ...int64) types.Int64 {
		i := r.Intn(len(vals) + 1)
		if i == len(vals) {
			return types.Int64Null()
		}
		return types.Int64Value(vals[i])
	}
	pickB := func() types.Bool {
		switch r.Intn(3) {
		case 0:
			return types.BoolValue(true)
		case 1:
			return types.BoolValue(false)
		}
		return types.BoolNull()
	}
	f := types.StringValue([]string{"json", "avro"}[r.Intn(2)])
	return types.ObjectValueMust(roundTripItemType.AttrTypes, map[string]attr.Value{
		"name":    types.StringValue(name),
		"fmt":     f,
		"acks":    pickI(0, -1, 5),
		"enabled": pickB(),
		"desc":    pickS("", "x"),
	})
}

// apiItem is stored state after apply: absent fields get defaults, desc stays absent.
func apiItem(sent map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range sent {
		out[k] = v
	}
	if _, ok := out["acks"]; !ok {
		out["acks"] = -1
	}
	if _, ok := out["enabled"]; !ok {
		out["enabled"] = true
	}
	return out
}

// TestUserConfigItemsRoundTrip sends random tables through plan, update, a simulated API and read: a plan that
// differs from the state sends an update, the read matches the plan, the next plan is empty, and an unchanged
// table keeps its values.
func TestUserConfigItemsRoundTrip(t *testing.T) {
	const seeds = 20000

	sch := roundTripSchema()
	mod := UserConfigItemsPlanModifier(func() *protocore.Schema { return sch })
	tablesPath := path.Root("foo_user_config").AtListIndex(0).AtName("tables")
	names := []string{"a", "b", "c"}
	fails := 0
	for seed := int64(0); seed < seeds && fails < 5; seed++ {
		r := rand.New(rand.NewSource(seed))
		var state, config []attr.Value
		for _, n := range names {
			if r.Intn(3) > 0 {
				state = append(state, randomItem(r, n))
			}
		}
		perm := r.Perm(len(names))
		for _, i := range perm {
			if r.Intn(3) > 0 {
				config = append(config, randomItem(r, names[i]))
			}
		}
		if len(config) == 0 || len(state) == 0 {
			continue
		}
		stList := types.ListValueMust(roundTripItemType, state)
		cfgList := types.ListValueMust(roundTripItemType, config)
		req := planmodifier.ListRequest{
			Path:        tablesPath,
			ConfigValue: cfgList,
			PlanValue:   cfgList,
			StateValue:  stList,
		}
		rsp := &planmodifier.ListResponse{PlanValue: cfgList}
		mod.PlanModifyList(t.Context(), req, rsp)
		if rsp.Diagnostics.HasError() {
			t.Fatalf("seed %d: %v", seed, rsp.Diagnostics)
		}
		plan := rsp.PlanValue.Elements()

		planM := map[string]any{
			"id":   "1",
			"kind": "foo",
			"foo_user_config": []any{
				map[string]any{"tables": listItems(plan, false)},
			},
		}
		stateM := map[string]any{
			"id":   "1",
			"kind": "foo",
			"foo_user_config": []any{
				map[string]any{"tables": listItems(state, false)},
			},
		}
		cfgM := map[string]any{
			"kind": "foo",
			"foo_user_config": []any{
				map[string]any{"tables": listItems(config, false)},
			},
		}
		rawM := map[string]any{
			"kind": "foo",
			"foo_user_config": []any{
				map[string]any{"tables": listItems(config, true)},
			},
		}
		d, err := protocore.NewData(
			sch,
			[]string{"id"},
			protocore.WithPlan(planM),
			protocore.WithState(stateM),
			protocore.WithConfig(cfgM, rawM),
		)
		if err != nil {
			t.Fatal(err)
		}
		planEqState := rsp.PlanValue.Equal(stList)
		changes := d.UserConfigChanges("foo_user_config")
		if planEqState {
			continue
		}
		var dto map[string]any
		err = d.Expand(&dto, modifiers.ExpandUserConfig("kind"))
		if err != nil {
			fails++
			t.Errorf(
				"seed %d: plan differs from state but Expand: %v (changes %v)\nconfig %v\nstate  %v\nplan   %v",
				seed,
				err,
				changes,
				listItems(config, true),
				listItems(state, false),
				listItems(plan, true),
			)
			continue
		}
		uc, _ := dto["user_config"].(map[string]any)
		sentTables, sent := uc["tables"].([]any)
		var remote []any
		if sent {
			for _, it := range sentTables {
				remote = append(remote, apiItem(it.(map[string]any)))
			}
		} else {
			remote = listItems(state, false)
		}

		// A table that doesn't change keeps its values wherever it moves: every field is configured
		// with its state value, or removed while the state has it unset.
		for i, c := range config {
			if !sent {
				break
			}
			cm := toMap(c, true)
			for _, s := range state {
				sm := toMap(s, false)
				if sm["name"] != cm["name"] || sm["fmt"] != cm["fmt"] {
					continue
				}
				fields := sch.Properties["foo_user_config"].Items.Properties["tables"].Items.Properties
				unchanged := true
				for k, v := range cm {
					sv, ok := sm[k]
					switch v {
					case protocore.Null:
						unchanged = unchanged && (!ok || isUnset(fields[k], s.(types.Object).Attributes()[k]))
					default:
						unchanged = unchanged && ok && fmt.Sprint(v) == fmt.Sprint(sv)
					}
				}
				if !unchanged {
					break
				}
				for k, v := range sm {
					if got := remote[i].(map[string]any)[k]; fmt.Sprint(got) != fmt.Sprint(v) {
						fails++
						t.Errorf(
							"seed %d: unchanged table %v: %s %v -> %v\nconfig %v\nstate  %v\nsent   %v",
							seed,
							cm["name"],
							k,
							v,
							got,
							listItems(config, true),
							listItems(state, false),
							sentTables,
						)
					}
				}
				break
			}
		}
		d2, _ := protocore.NewData(
			sch,
			[]string{"id"},
			protocore.WithPlan(planM),
			protocore.WithState(stateM),
			protocore.WithConfig(cfgM, rawM),
			protocore.WithDeclaredOnly(),
		)
		err = d2.Flatten(
			map[string]any{
				"id":   "1",
				"kind": "foo",
				"user_config": map[string]any{
					"tables": remote,
				},
			},
			modifiers.FlattenUserConfig("kind"),
		)
		if err != nil {
			t.Fatal(err)
		}
		got := protocore.FirstObject(d2.Result()["foo_user_config"])["tables"]
		gotL, _ := got.([]any)
		if len(gotL) != len(plan) {
			fails++
			t.Errorf("seed %d: read has %d items, plan %d", seed, len(gotL), len(plan))
			continue
		}
		st2 := make([]attr.Value, 0, len(gotL))
		for _, g := range gotL {
			gm := g.(map[string]any)
			attrs := map[string]attr.Value{
				"name":    types.StringNull(),
				"fmt":     types.StringNull(),
				"acks":    types.Int64Null(),
				"enabled": types.BoolNull(),
				"desc":    types.StringNull(),
			}
			for k, v := range gm {
				switch k {
				case "acks":
					attrs[k] = types.Int64Value(int64(v.(int)))
				case "enabled":
					attrs[k] = types.BoolValue(v.(bool))
				default:
					attrs[k] = types.StringValue(v.(string))
				}
			}
			st2 = append(st2, types.ObjectValueMust(roundTripItemType.AttrTypes, attrs))
		}
		st2List := types.ListValueMust(roundTripItemType, st2)
		req2 := planmodifier.ListRequest{
			Path:        tablesPath,
			ConfigValue: cfgList,
			PlanValue:   cfgList,
			StateValue:  st2List,
		}
		rsp2 := &planmodifier.ListResponse{PlanValue: cfgList}
		mod.PlanModifyList(t.Context(), req2, rsp2)
		if !rsp2.PlanValue.Equal(st2List) {
			fails++
			t.Errorf(
				"seed %d: second plan not empty\nconfig %v\nstate1 %v\nplan1  %v\nstate2 %v\nplan2  %v",
				seed,
				listItems(config, true),
				listItems(state, false),
				listItems(plan, true),
				gotL,
				listItems(rsp2.PlanValue.Elements(), true),
			)
		}
		for i, p := range plan {
			pm := toMap(p, true)
			g := gotL[i].(map[string]any)
			for k, v := range pm {
				if v == protocore.Unknown {
					continue
				}
				gv, ok := g[k]
				if v == protocore.Null {
					if ok && gv != nil {
						fails++
						t.Errorf(
							"seed %d item %d %s: plan null, read %v\nconfig %v\nstate  %v\nplan   %v\nsent %v",
							seed,
							i,
							k,
							gv,
							listItems(config, true),
							listItems(state, false),
							listItems(plan, true),
							sentTables,
						)
					}
					continue
				}
				if !reflect.DeepEqual(fmt.Sprint(v), fmt.Sprint(gv)) {
					fails++
					t.Errorf(
						"seed %d item %d %s: plan %v, read %v\nconfig %v\nstate  %v\nplan   %v\nsent %v",
						seed,
						i,
						k,
						v,
						gv,
						listItems(config, true),
						listItems(state, false),
						listItems(plan, true),
						sentTables,
					)
				}
			}
		}
	}
}
