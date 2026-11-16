package serviceutil

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/plugin/adapter"
)

func TestStaticIPsChanged(t *testing.T) {
	sch := &adapter.Schema{
		Type: adapter.SchemaTypeObject,
		Properties: map[string]*adapter.Schema{
			"static_ips": {
				Type:  adapter.SchemaTypeSet,
				Items: &adapter.Schema{Type: adapter.SchemaTypeString},
			},
		},
	}
	unknown := tftypes.NewValue(tftypes.String, tftypes.UnknownValue)

	cases := []struct {
		name  string
		plan  any
		state []any
		want  bool
	}{
		{name: "same order", plan: []any{"a", "b"}, state: []any{"a", "b"}},
		{name: "other order", plan: []any{"b", "a"}, state: []any{"a", "b"}},
		{name: "added", plan: []any{"a", "b"}, state: []any{"a"}, want: true},
		{name: "removed", plan: []any{}, state: []any{"a"}, want: true},
		{name: "unknown item", plan: []any{"a", unknown}, state: []any{"a", "b"}, want: true},
		{
			name:  "unknown list",
			plan:  tftypes.NewValue(tftypes.Set{ElementType: tftypes.String}, tftypes.UnknownValue),
			state: []any{},
			want:  true,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d, err := adapter.NewResourceData(
				sch,
				nil,
				adapter.WithPreservePlanValues(),
				adapter.WithTestPlan(map[string]any{"static_ips": c.plan}),
				adapter.WithTestState(map[string]any{"static_ips": c.state}),
			)
			require.NoError(t, err)
			assert.Equal(t, c.want, staticIPsChanged(d))
		})
	}
}
