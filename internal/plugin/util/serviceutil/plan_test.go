package serviceutil

import (
	"maps"
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/staticip"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

// Some roles can't list static IPs, e.g., role:project:admin: a plan that keeps them doesn't list them
func TestModifyPlanStaticIPs(t *testing.T) {
	str := &protocore.Schema{Type: protocore.SchemaTypeString}
	objects := &protocore.Schema{Type: protocore.SchemaTypeList, Items: &protocore.Schema{Type: protocore.SchemaTypeObject}}
	sch := &protocore.Schema{
		Type: protocore.SchemaTypeObject,
		Properties: map[string]*protocore.Schema{
			"id":                    str,
			"project":               str,
			"service_name":          str,
			"service_type":          str,
			"plan":                  str,
			"disk_space":            str,
			"additional_disk_space": str,
			"tag":                   objects,
			"service_integrations":  objects,
			"static_ips":            {Type: protocore.SchemaTypeSet, Items: str},
		},
	}

	// ip-a belongs to my-pg, ip-b to another service, ip-c to none
	list := []staticip.StaticIPOut{
		{StaticIPAddressId: "ip-a", ServiceName: "my-pg"},
		{StaticIPAddressId: "ip-b", ServiceName: "other"},
		{StaticIPAddressId: "ip-c"},
	}
	cases := []struct {
		name    string
		ips     []any
		lists   bool
		wantErr string
	}{
		{name: "unchanged", ips: []any{"ip-a"}},
		{name: "added a free IP", ips: []any{"ip-a", "ip-c"}, lists: true},
		{
			name:    "added an IP of another service",
			ips:     []any{"ip-a", "ip-b"},
			lists:   true,
			wantErr: "the static ip 'ip-b' is currently associated with service 'other'",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			state := map[string]any{
				"id":                   "my-project/my-pg",
				"project":              "my-project",
				"service_name":         "my-pg",
				"plan":                 "startup-4",
				"tag":                  []any{},
				"service_integrations": []any{},
				"static_ips":           []any{"ip-a"},
			}
			plan := maps.Clone(state)
			plan["static_ips"] = c.ips
			d, err := protocore.NewData(
				sch,
				nil,
				protocore.WithPreservePlanValues(),
				protocore.WithPlan(plan),
				protocore.WithState(state),
			)
			require.NoError(t, err)

			// The mock fails on a request it doesn't expect
			client := avngen.NewMockClient(t)
			if c.lists {
				client.EXPECT().StaticIPList(mock.Anything, "my-project").Return(list, nil)
			}

			err = Service{Type: "pg"}.ModifyPlan(t.Context(), client, d)
			if c.wantErr == "" {
				assert.NoError(t, err)
			} else {
				assert.EqualError(t, err, c.wantErr)
			}
		})
	}
}
