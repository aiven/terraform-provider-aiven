package serviceutil

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

func TestStaticIPsChanged(t *testing.T) {
	sch := &protocore.Schema{
		Type: protocore.SchemaTypeObject,
		Properties: map[string]*protocore.Schema{
			"static_ips": {
				Type:  protocore.SchemaTypeSet,
				Items: &protocore.Schema{Type: protocore.SchemaTypeString},
			},
		},
	}
	unknown := protocore.Unknown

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
			plan:  protocore.Unknown,
			state: []any{},
			want:  true,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d, err := protocore.NewData(
				sch,
				nil,
				protocore.WithPreservePlanValues(),
				protocore.WithPlan(map[string]any{"static_ips": c.plan}),
				protocore.WithState(map[string]any{"static_ips": c.state}),
			)
			require.NoError(t, err)
			assert.Equal(t, c.want, staticIPsChanged(d))
		})
	}
}
