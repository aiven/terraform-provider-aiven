// Copyright (c) 2025 Aiven, Helsinki, Finland. https://aiven.io/

package terraform

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func TestResourceDataPrivateState(t *testing.T) {
	t.Parallel()

	t.Run("no private state stores nothing", func(t *testing.T) {
		ctx := t.Context()
		require.NoError(t, protocore.SetPrivate(ctx, "region", []byte(`"eu-west-1"`)))
		value, err := protocore.GetPrivate(ctx, "region")
		require.NoError(t, err)
		require.Nil(t, value)
	})

	t.Run("a nil response private state stores nothing", func(t *testing.T) {
		ctx := withPrivate(t.Context(), (*privateStateStub)(nil))
		require.NoError(t, protocore.SetPrivate(ctx, "region", []byte(`"eu-west-1"`)))
	})

	t.Run("response private state receives writes", func(t *testing.T) {
		private := &privateStateStub{values: map[string][]byte{"region": []byte(`"eu-west-1"`)}}
		ctx := withPrivate(t.Context(), private)
		require.NoError(t, protocore.SetPrivate(ctx, "region", []byte(`"us-east-1"`)))
		require.Equal(t, []byte(`"us-east-1"`), private.values["region"])
		value, err := protocore.GetPrivate(ctx, "region")
		require.NoError(t, err)
		require.Equal(t, private.values["region"], value)
	})

	t.Run("Framework diagnostics are returned as errors", func(t *testing.T) {
		private := &privateStateStub{diagnostics: diag.Diagnostics{diag.NewErrorDiagnostic("Private state error", "detail")}}
		ctx := withPrivate(t.Context(), private)
		_, err := protocore.GetPrivate(ctx, "region")
		require.EqualError(t, err, "Private state error: detail")
		require.EqualError(t, protocore.SetPrivate(ctx, "region", []byte(`"eu-west-1"`)), "Private state error: detail")
	})
}

type privateStateStub struct {
	values      map[string][]byte
	diagnostics diag.Diagnostics
}

func (p *privateStateStub) GetKey(_ context.Context, key string) ([]byte, diag.Diagnostics) {
	return p.values[key], p.diagnostics
}

func (p *privateStateStub) SetKey(_ context.Context, key string, value []byte) diag.Diagnostics {
	if p.diagnostics.HasError() {
		return p.diagnostics
	}
	p.values[key] = value
	return nil
}

func TestResourceDataSetUnknown(t *testing.T) {
	t.Parallel()
	sch := &protocore.Schema{
		Type: protocore.SchemaTypeObject,
		Properties: map[string]*protocore.Schema{
			"id":   {Type: protocore.SchemaTypeString, Computed: true},
			"tags": {Type: protocore.SchemaTypeMap, Items: &protocore.Schema{Type: protocore.SchemaTypeString}, Computed: true},
			"name": {Type: protocore.SchemaTypeString},
		},
	}
	t.Run("unknown values survive plan serialization", func(t *testing.T) {
		d, err := protocore.NewData(sch, []string{"id"}, protocore.WithPreservePlanValues(), protocore.WithPlan(map[string]any{"id": "old"}))
		require.NoError(t, err)
		require.NoError(t, d.SetUnknown("id"))
		require.NoError(t, d.SetUnknown("tags"))
		var attributes map[string]tftypes.Value
		require.NoError(t, tfValue(d).As(&attributes))
		require.False(t, attributes["id"].IsKnown())
		require.True(t, attributes["id"].Type().Equal(tftypes.String))
		require.False(t, attributes["tags"].IsKnown())
		require.True(t, attributes["tags"].Type().Equal(tftypes.Map{ElementType: tftypes.String}))
		require.ErrorContains(t, d.SetUnknown("missing"), "not found in schema")
		require.ErrorContains(t, d.SetUnknown("name"), "not computed")
	})
	t.Run("unknown values cannot be written outside ModifyPlan", func(t *testing.T) {
		for _, opt := range []protocore.DataOpt{protocore.WithState(map[string]any{"id": "old"}), protocore.WithPlan(map[string]any{"id": "old"})} {
			d, err := protocore.NewData(sch, []string{"id"}, opt)
			require.NoError(t, err)
			require.ErrorContains(t, d.SetUnknown("id"), "only supported during ModifyPlan")
			require.Equal(t, "old", d.ID())
		}
	})
}

// TestGetOkFalseIsAValue pins down that a stored false is a value, not a missing one.
// Read overrides that fill in a field the API never returns (jardeployment's
// restart_enabled) use GetOk to tell "the user set this" from "nothing is stored",
// and would overwrite an explicit false if the two looked the same.
func TestGetOkFalseIsAValue(t *testing.T) {
	t.Parallel()

	sch := &protocore.Schema{
		Type: protocore.SchemaTypeObject,
		Properties: map[string]*protocore.Schema{
			"id":              {Type: protocore.SchemaTypeString, Computed: true},
			"restart_enabled": {Type: protocore.SchemaTypeBool, Computed: true},
		},
	}
	objType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"id":              tftypes.String,
		"restart_enabled": tftypes.Bool,
	}}

	// Decodes through the same path as WithState, where a null attribute drops out
	// of the map while false stays in it.
	newData := func(t *testing.T, restartEnabled any) *protocore.Data {
		t.Helper()

		state, err := fromTFValue(sch, tftypes.NewValue(objType, map[string]tftypes.Value{
			"id":              tftypes.NewValue(tftypes.String, "project/service"),
			"restart_enabled": tftypes.NewValue(tftypes.Bool, restartEnabled),
		}), false)
		require.NoError(t, err)

		d, err := protocore.NewData(sch, []string{"id"}, protocore.WithState(state))
		require.NoError(t, err)
		return d
	}

	t.Run("false is stored", func(t *testing.T) {
		got, ok := newData(t, false).GetOk("restart_enabled")
		require.True(t, ok)
		require.Equal(t, false, got)
	})

	t.Run("null is missing", func(t *testing.T) {
		_, ok := newData(t, nil).GetOk("restart_enabled")
		require.False(t, ok)
	})
}

// TestResourceDataAcceptsTypedContainers verifies that Expand, tfValue and
// Set all transparently accept strictly-typed string-keyed maps and slices
// (e.g. map[string]string, []string) via reflective conversion in
// asAnyMap / asAnySlice, with no JSON round-trip.
func TestResourceDataAcceptsTypedContainers(t *testing.T) {
	t.Parallel()

	sch := &protocore.Schema{
		Type: protocore.SchemaTypeObject,
		Properties: map[string]*protocore.Schema{
			"nested": {
				Type: protocore.SchemaTypeObject,
				Properties: map[string]*protocore.Schema{
					"bar": {Type: protocore.SchemaTypeString},
				},
			},
			"tags": {
				Type:  protocore.SchemaTypeList,
				Items: &protocore.Schema{Type: protocore.SchemaTypeString},
			},
			"labels": {
				Type:  protocore.SchemaTypeMap,
				Items: &protocore.Schema{Type: protocore.SchemaTypeString},
			},
		},
	}

	rd, err := protocore.NewData(sch, nil, protocore.WithPlan(map[string]any{
		"nested": map[string]string{"bar": "baz"},
		"tags":   []string{"a", "b"},
		"labels": map[string]string{"k": "v"},
	}),
	)
	require.NoError(t, err)

	var out map[string]any
	require.NoError(t, rd.Expand(&out))
	require.Equal(t, map[string]any{
		"nested": map[string]any{"bar": "baz"},
		"tags":   []any{"a", "b"},
		"labels": map[string]any{"k": "v"},
	}, out)

	require.NotPanics(t, func() { _ = tfValue(rd) })

	require.NoError(t, rd.Set("nested", map[string]string{"bar": "baz2"}))
	require.NoError(t, rd.Set("tags", []string{"c"}))
	require.NoError(t, rd.Set("labels", map[string]string{"k": "v2"}))
}

// TestResourceDataPreservedUnknownAndNullPlan verifies that preserved
// protocore.Null and protocore.Unknown entries (produced by fromTFValue with preservePlanValues=true
// for the ModifyPlan flow) are coerced to zero values by normalizeAny, so
// Expand and tfValue never see the markers and never panic. This
// mirrors the marker short-circuit in getOk.
func TestResourceDataPreservedUnknownAndNullPlan(t *testing.T) {
	t.Parallel()

	sch := &protocore.Schema{
		Type: protocore.SchemaTypeObject,
		Properties: map[string]*protocore.Schema{
			"id":      {Type: protocore.SchemaTypeString, Computed: true},
			"name":    {Type: protocore.SchemaTypeString},
			"enabled": {Type: protocore.SchemaTypeBool},
		},
	}

	type request struct {
		Enabled bool   `json:"enabled,omitempty"`
		Name    string `json:"name,omitempty"`
	}

	cases := []struct {
		name string
		plan map[string]any
		want request
	}{
		{
			name: "unknown_string",
			plan: map[string]any{
				"name": protocore.Unknown,
			},
		},
		{
			name: "null_bool",
			plan: map[string]any{
				"name":    "target",
				"enabled": protocore.Null,
			},
			want: request{Name: "target"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rd, err := protocore.NewData(sch, []string{"id"}, protocore.WithPlan(tc.plan))
			require.NoError(t, err)

			var got request
			require.NoError(t, rd.Expand(&got))
			require.Equal(t, tc.want, got)

			require.NotPanics(t, func() { _ = tfValue(rd) })
		})
	}
}

func TestResourceDataGetDropsNestedPreservedValues(t *testing.T) {
	t.Parallel()

	sch := &protocore.Schema{
		Type: protocore.SchemaTypeObject,
		Properties: map[string]*protocore.Schema{
			"id": {Type: protocore.SchemaTypeString, Computed: true},
			"refs": {
				Type: protocore.SchemaTypeSet,
				Items: &protocore.Schema{
					Type: protocore.SchemaTypeObject,
					Properties: map[string]*protocore.Schema{
						"name":    {Type: protocore.SchemaTypeString},
						"subject": {Type: protocore.SchemaTypeString},
						"version": {Type: protocore.SchemaTypeInt},
					},
				},
			},
			"tags": {Type: protocore.SchemaTypeList, Items: &protocore.Schema{Type: protocore.SchemaTypeString}},
		},
	}

	rd, err := protocore.NewData(sch, []string{"id"}, protocore.WithPreservePlanValues(), protocore.WithPlan(map[string]any{
		"refs": []any{map[string]any{
			"name":    "a",
			"subject": protocore.Null,
			"version": protocore.Unknown,
		}},
		"tags": []any{"x", protocore.Unknown},
	}),
	)
	require.NoError(t, err)
	require.Equal(t, []any{map[string]any{"name": "a"}}, rd.Get("refs"))
	require.Equal(t, []any{"x", ""}, rd.Get("tags"))
	require.NotPanics(t, func() { _ = tfValue(rd) })
}

// TestResourceDataFlattenComputedAttributes verifies that API-owned nested attributes
// preserve explicit empty collections and remove prior state only when omitted.
func TestResourceDataFlattenComputedAttributes(t *testing.T) {
	t.Parallel()

	sch := &protocore.Schema{
		Type: protocore.SchemaTypeObject,
		Properties: map[string]*protocore.Schema{
			"id":   {Type: protocore.SchemaTypeString, Computed: true},
			"name": {Type: protocore.SchemaTypeString},
			"versions": {
				Type:        protocore.SchemaTypeList,
				Computed:    true,
				IsAttribute: true,
				Items: &protocore.Schema{
					Type: protocore.SchemaTypeObject,
					Properties: map[string]*protocore.Schema{
						"id": {Type: protocore.SchemaTypeString, Computed: true},
					},
				},
			},
			"deployment": {
				Type:        protocore.SchemaTypeList,
				Computed:    true,
				IsAttribute: true,
				IsObject:    true,
				Items: &protocore.Schema{
					Type: protocore.SchemaTypeObject,
					Properties: map[string]*protocore.Schema{
						"id": {Type: protocore.SchemaTypeString, Computed: true},
					},
				},
			},
		},
	}

	stateValue := func(t *testing.T, rd *protocore.Data, name string) tftypes.Value {
		t.Helper()

		var attrs map[string]tftypes.Value
		require.NoError(t, tfValue(rd).As(&attrs))
		return attrs[name]
	}

	t.Run("explicit empty list stays empty", func(t *testing.T) {
		rd, err := protocore.NewData(sch, []string{"name"}, protocore.WithState(map[string]any{"name": "my-resource"}))
		require.NoError(t, err)
		require.NoError(t, rd.Flatten(map[string]any{
			"name":     "my-resource",
			"versions": []any{},
		}))

		got, ok := rd.GetOk("versions")
		require.True(t, ok)
		require.Equal(t, []any{}, got)
		require.False(t, stateValue(t, rd, "versions").IsNull())
	})

	t.Run("omitted object removes stale state", func(t *testing.T) {
		rd, err := protocore.NewData(sch, []string{"name"}, protocore.WithState(map[string]any{
			"name":       "my-resource",
			"deployment": []any{map[string]any{"id": "stale"}},
		}),
		)
		require.NoError(t, err)
		require.NoError(t, rd.Flatten(map[string]any{"name": "my-resource"}))

		_, ok := rd.GetOk("deployment")
		require.False(t, ok)
		require.True(t, stateValue(t, rd, "deployment").IsNull())
	})
}

// TestResourceDataEmptyCollections verifies that Flatten keeps an empty collection apart
// from a null one: the API reports both as "no values", but Terraform requires the state
// to keep the shape the configuration asked for.
func TestResourceDataEmptyCollections(t *testing.T) {
	t.Parallel()

	sch := &protocore.Schema{
		Type: protocore.SchemaTypeObject,
		Properties: map[string]*protocore.Schema{
			"id":   {Type: protocore.SchemaTypeString, Computed: true},
			"name": {Type: protocore.SchemaTypeString},
			"keys": {Type: protocore.SchemaTypeList, Items: &protocore.Schema{Type: protocore.SchemaTypeString}},
			"tags": {Type: protocore.SchemaTypeMap, Items: &protocore.Schema{Type: protocore.SchemaTypeString}},
		},
	}

	// The API has no values for "keys" and "tags".
	flattenIn := map[string]any{
		"name": "my-resource",
		"keys": []any{},
		"tags": map[string]any{},
	}

	// stateValue returns the value written to the Terraform state.
	stateValue := func(t *testing.T, rd *protocore.Data, name string) tftypes.Value {
		t.Helper()

		var attrs map[string]tftypes.Value
		require.NoError(t, tfValue(rd).As(&attrs))
		return attrs[name]
	}

	// flatten applies the API values on top of a plan that mirrors the configuration.
	flatten := func(t *testing.T, plan map[string]any) *protocore.Data {
		t.Helper()

		rd, err := protocore.NewData(sch, []string{"name"}, protocore.WithPlan(plan), protocore.WithConfig(plan, plan))
		require.NoError(t, err)
		require.NoError(t, rd.Flatten(flattenIn))
		return rd
	}

	t.Run("R14: configured empty list stays empty", func(t *testing.T) {
		rd := flatten(t, map[string]any{"name": "my-resource", "keys": []any{}})

		got, ok := rd.GetOk("keys")
		require.True(t, ok)
		require.Equal(t, []any{}, got)
		require.False(t, stateValue(t, rd, "keys").IsNull(), "a configured empty list must not become null")
	})

	t.Run("R14: configured empty map stays empty", func(t *testing.T) {
		rd := flatten(t, map[string]any{"name": "my-resource", "tags": map[string]any{}})

		got, ok := rd.GetOk("tags")
		require.True(t, ok)
		require.Equal(t, map[string]any{}, got)
		require.False(t, stateValue(t, rd, "tags").IsNull(), "a configured empty map must not become null")
	})

	t.Run("unset collections stay null", func(t *testing.T) {
		rd := flatten(t, map[string]any{"name": "my-resource"})

		_, ok := rd.GetOk("keys")
		require.False(t, ok)
		require.True(t, stateValue(t, rd, "keys").IsNull(), "an unset list must not become an empty list")

		_, ok = rd.GetOk("tags")
		require.False(t, ok)
		require.True(t, stateValue(t, rd, "tags").IsNull(), "an unset map must not become an empty map")
	})

	t.Run("empty collections survive a refresh", func(t *testing.T) {
		// Read gets no config, so the prior state is the only sign that the empty
		// collections were configured. Dropping them here would plan a null to "[]" change
		// on the next run.
		rd, err := protocore.NewData(sch, []string{"name"}, protocore.WithState(map[string]any{
			"name": "my-resource",
			"keys": []any{},
			"tags": map[string]any{},
		}),
		)
		require.NoError(t, err)
		require.NoError(t, rd.Flatten(flattenIn))

		require.False(t, stateValue(t, rd, "keys").IsNull(), "an empty list in state must not become null")
		require.False(t, stateValue(t, rd, "tags").IsNull(), "an empty map in state must not become null")
	})

	t.Run("values dropped by the API are reported as empty", func(t *testing.T) {
		rd, err := protocore.NewData(sch, []string{"name"}, protocore.WithState(map[string]any{
			"name": "my-resource",
			"keys": []any{"stale"},
			"tags": map[string]any{"stale": "value"},
		}),
		)
		require.NoError(t, err)
		require.NoError(t, rd.Flatten(flattenIn))

		require.Equal(t, []any{}, rd.Get("keys"))
		require.Equal(t, map[string]any{}, rd.Get("tags"))
	})

	t.Run("computed optional set kept when unset", func(t *testing.T) {
		computedSch := &protocore.Schema{
			Type: protocore.SchemaTypeObject,
			Properties: map[string]*protocore.Schema{
				"id":         {Type: protocore.SchemaTypeString, Computed: true},
				"name":       {Type: protocore.SchemaTypeString},
				"static_ips": {Type: protocore.SchemaTypeSet, Computed: true, IsAttribute: true, Items: &protocore.Schema{Type: protocore.SchemaTypeString}},
			},
		}
		rd, err := protocore.NewData(computedSch, []string{"name"}, protocore.WithPlan(map[string]any{"name": "my-resource"}), protocore.WithConfig(map[string]any{"name": "my-resource"}, map[string]any{"name": "my-resource"}))
		require.NoError(t, err)
		require.NoError(t, rd.Flatten(map[string]any{"name": "my-resource", "static_ips": []any{}}))

		got, ok := rd.GetOk("static_ips")
		require.True(t, ok)
		require.Equal(t, []any{}, got)
		require.False(t, stateValue(t, rd, "static_ips").IsNull())
	})

	t.Run("R13: optional set pruned when unset", func(t *testing.T) {
		optionalSch := &protocore.Schema{
			Type: protocore.SchemaTypeObject,
			Properties: map[string]*protocore.Schema{
				"id":        {Type: protocore.SchemaTypeString, Computed: true},
				"name":      {Type: protocore.SchemaTypeString},
				"allowlist": {Type: protocore.SchemaTypeSet, Items: &protocore.Schema{Type: protocore.SchemaTypeString}},
			},
		}
		rd, err := protocore.NewData(optionalSch, []string{"name"}, protocore.WithPlan(map[string]any{"name": "my-resource"}), protocore.WithConfig(map[string]any{"name": "my-resource"}, map[string]any{"name": "my-resource"}))
		require.NoError(t, err)
		require.NoError(t, rd.Flatten(map[string]any{"name": "my-resource", "allowlist": []any{}}))

		_, ok := rd.GetOk("allowlist")
		require.False(t, ok)
		require.True(t, stateValue(t, rd, "allowlist").IsNull())
	})
}
