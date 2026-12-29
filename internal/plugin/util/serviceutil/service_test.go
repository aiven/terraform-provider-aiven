package serviceutil

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/project"
	"github.com/aiven/go-client-codegen/handler/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

// A read without secrets, e.g. AIVEN_INCLUDE_SECRETS=false, gets a secret redacted: the resource keeps the value it has,
// so a configured secret doesn't differ from the plan after the apply, nor on the next plan.
func TestKeepSecrets(t *testing.T) {
	sch := &protocore.Schema{
		Type: protocore.SchemaTypeObject,
		Properties: map[string]*protocore.Schema{
			"grafana_user_config": {
				Type:     protocore.SchemaTypeList,
				IsObject: true,
				Items: &protocore.Schema{
					Type: protocore.SchemaTypeObject,
					Properties: map[string]*protocore.Schema{
						"smtp_server": {
							Type:     protocore.SchemaTypeList,
							IsObject: true,
							Items: &protocore.Schema{
								Type: protocore.SchemaTypeObject,
								Properties: map[string]*protocore.Schema{
									"host":     {Type: protocore.SchemaTypeString},
									"password": {Type: protocore.SchemaTypeString},
								},
							},
						},
					},
				},
			},
		},
	}
	smtp := func(password string) map[string]any {
		options := map[string]any{"host": "foo"}
		if password != "" {
			options["password"] = password
		}
		return map[string]any{"grafana_user_config": []any{map[string]any{"smtp_server": []any{options}}}}
	}

	cases := []struct {
		name    string
		secrets bool
		opts    []protocore.DataOpt
		want    string
	}{
		{
			name: "create or update response",
			opts: []protocore.DataOpt{protocore.WithPlan(smtp("new")), protocore.WithState(smtp("old"))},
			want: "new",
		},
		{
			name: "read",
			opts: []protocore.DataOpt{protocore.WithState(smtp("old"))},
			want: "old",
		},
		{
			// E.g., an import: the plan that sets the secret shows the change
			name: "no known value",
			opts: []protocore.DataOpt{protocore.WithState(smtp(""))},
			want: protocore.Redacted,
		},
		{
			name: "data source",
			opts: []protocore.DataOpt{protocore.WithState(smtp("old")), protocore.WithIsDataSource()},
			want: protocore.Redacted,
		},
		{
			// checkRedactedCreds fails the read
			name:    "secrets are read",
			secrets: true,
			opts:    []protocore.DataOpt{protocore.WithState(smtp("old"))},
			want:    protocore.Redacted,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d, err := protocore.NewData(sch, nil, c.opts...)
			require.NoError(t, err)

			// The response has a block as an object
			options := map[string]any{"host": "foo", "password": protocore.Redacted}
			dto := map[string]any{"grafana_user_config": map[string]any{"smtp_server": options}}
			Service{Type: "grafana"}.keepSecrets(protocore.WithSecrets(t.Context(), c.secrets), d, dto)
			assert.Equal(t, map[string]any{"host": "foo", "password": c.want}, options)
		})
	}
}

func forkSchema(svc Service) *protocore.Schema {
	str := &protocore.Schema{Type: protocore.SchemaTypeString}
	return &protocore.Schema{Type: protocore.SchemaTypeObject, Properties: map[string]*protocore.Schema{
		"id": str, "project": str, "service_name": str,
		svc.userConfig(): {Type: protocore.SchemaTypeList, IsObject: true, Items: &protocore.Schema{
			Type: protocore.SchemaTypeObject, Properties: map[string]*protocore.Schema{
				"service_to_fork_from": str,
				"project_to_fork_from": str,
				"custom_domain":        str,
				svc.Type + "_version":  str,
			},
		}},
	}}
}

// A redacted value is an error only for a read that asked for secrets, e.g. not a CLI read without --show-secrets.
func TestCheckRedactedCreds(t *testing.T) {
	svc := Service{Type: "grafana"}
	read := svc.checkRedactedCreds(func(_ context.Context, _ avngen.Client, d protocore.ResourceData) error {
		return d.Set(svc.userConfig(), []any{map[string]any{"custom_domain": protocore.Redacted}})
	})
	for _, secrets := range []bool{false, true} {
		d, err := protocore.NewData(forkSchema(svc), nil, protocore.WithState(map[string]any{}))
		require.NoError(t, err)
		err = read(protocore.WithSecrets(t.Context(), secrets), nil, d)
		if secrets {
			require.Error(t, err)
		} else {
			require.NoError(t, err)
		}
	}
}

func TestRestoreImportedGrafanaFork(t *testing.T) {
	svc := Service{Type: "grafana"}
	block := svc.userConfig()
	options := map[string]any{"custom_domain": "grafana.example.com", "grafana_version": "11"}
	state := map[string]any{}
	d, err := protocore.NewData(forkSchema(svc), nil, protocore.WithState(state))
	require.NoError(t, err)
	require.NoError(t, svc.restoreImportedFork(d, options))
	assert.Empty(t, state)

	options["service_to_fork_from"] = "source"
	options["project_to_fork_from"] = "other-project"
	require.NoError(t, svc.restoreImportedFork(d, options))
	want := map[string]any{"service_to_fork_from": "source", "project_to_fork_from": "other-project", "grafana_version": "11"}
	assert.Equal(t, []any{want}, d.Get(block))
}

// The import keeps the service's own read, e.g., kafka's default_acl, and restores the fork options after it.
func TestReadImportedFork(t *testing.T) {
	svc := Service{Type: "grafana"}
	for _, imported := range []bool{true, false} {
		t.Run(fmt.Sprintf("imported=%v", imported), func(t *testing.T) {
			state := map[string]any{"project": "my-project", "service_name": "my-grafana"}
			if !imported {
				state["id"] = "my-project/my-grafana"
			}
			d, err := protocore.NewData(
				forkSchema(svc),
				[]string{"project", "service_name"},
				protocore.WithState(state),
			)
			require.NoError(t, err)

			client := avngen.NewMockClient(t)
			if imported {
				client.EXPECT().
					ServiceGet(mock.Anything, "my-project", "my-grafana").
					Return(&service.ServiceGetOut{UserConfig: map[string]any{"service_to_fork_from": "source"}}, nil)
			}

			var read bool
			readView := func(_ context.Context, _ avngen.Client, d protocore.ResourceData) error {
				read = true
				return d.SetID("my-project", "my-grafana")
			}
			require.NoError(t, svc.readImportedFork(readView)(t.Context(), client, d))
			assert.True(t, read)
			if imported {
				assert.Equal(t, []any{map[string]any{"service_to_fork_from": "source"}}, d.Get(svc.userConfig()))
			}
		})
	}
}

// Consumers can use connection values in triggers_replace. Keep the values known
// whenever the settings in the plan leave them unchanged.
func TestResetComputed(t *testing.T) {
	list := func(items *protocore.Schema) *protocore.Schema {
		return &protocore.Schema{Type: protocore.SchemaTypeList, Computed: true, Items: items}
	}
	object := func(properties map[string]*protocore.Schema) *protocore.Schema {
		return &protocore.Schema{Type: protocore.SchemaTypeObject, Properties: properties}
	}
	str := func() *protocore.Schema { return &protocore.Schema{Type: protocore.SchemaTypeString, Computed: true} }
	sch := object(map[string]*protocore.Schema{
		"id":                    str(),
		"cloud_name":            str(),
		"project_vpc_id":        str(),
		"plan":                  str(),
		"additional_disk_space": str(),
		"service_uri":           str(),
		"components":            list(str()),
		"pg":                    list(object(map[string]*protocore.Schema{"uris": list(str())})),
		"pg_user_config": {
			Type:     protocore.SchemaTypeList,
			IsObject: true,
			Items: object(map[string]*protocore.Schema{
				"backup_hour":            {Type: protocore.SchemaTypeInt},
				"enable_ha_replica_dns":  {Type: protocore.SchemaTypeBool},
				"pg_stat_monitor_enable": {Type: protocore.SchemaTypeBool},
				"pg": {Type: protocore.SchemaTypeList, IsObject: true, Items: object(map[string]*protocore.Schema{
					"max_connections": {Type: protocore.SchemaTypeInt},
				})},
			}),
		},
		"grafana": list(object(map[string]*protocore.Schema{"uris": list(str())})),
		"grafana_user_config": {
			Type:     protocore.SchemaTypeList,
			IsObject: true,
			Items: object(map[string]*protocore.Schema{
				"allow_embedding": {Type: protocore.SchemaTypeBool},
				"public_access": {
					Type:     protocore.SchemaTypeList,
					IsObject: true,
					Items:    object(map[string]*protocore.Schema{"grafana": {Type: protocore.SchemaTypeBool}}),
				},
			}),
		},
	})

	access := map[string]any{"public_access": []any{map[string]any{"grafana": true}}}
	cases := []struct {
		name    string
		kind    string
		option  map[string]any
		disk    string
		unknown []string
		known   []string
	}{
		{
			name:    "option",
			kind:    "grafana",
			option:  map[string]any{"allow_embedding": true},
			unknown: []string{"components"},
			known:   []string{"grafana", "service_uri"},
		},
		{
			name:    "access option",
			kind:    "grafana",
			option:  access,
			unknown: []string{"components", "grafana", "service_uri"},
		},
		{
			name:    "disk",
			kind:    "grafana",
			option:  map[string]any{},
			disk:    "10GiB",
			unknown: []string{"components"},
			known:   []string{"grafana", "service_uri"},
		},
		{
			name:    "disk and access option",
			kind:    "grafana",
			option:  access,
			disk:    "10GiB",
			unknown: []string{"components", "grafana", "service_uri"},
		},
		{
			name: "PG backup hour", kind: "pg", option: map[string]any{"backup_hour": 3},
			known: []string{"pg", "service_uri"}, unknown: []string{"components"},
		},
		{
			name: "PG connection limit", kind: "pg", option: map[string]any{"pg": []any{map[string]any{"max_connections": 200}}},
			unknown: []string{"pg", "components"},
		},
		{
			name: "PG replica DNS", kind: "pg", option: map[string]any{"enable_ha_replica_dns": true},
			unknown: []string{"pg", "components"},
		},
		{
			name: "PG option outside the stable ones", kind: "pg", option: map[string]any{"pg_stat_monitor_enable": true},
			unknown: []string{"pg", "components"}, known: []string{"service_uri"},
		},
		{
			name: "unknown Grafana user config", kind: "grafana",
			unknown: []string{"grafana", "components", "service_uri"},
		},
		{
			name: "unknown PG user config", kind: "pg",
			unknown: []string{"pg", "components", "service_uri"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := Service{Type: c.kind}
			values := func(option map[string]any) map[string]any {
				return map[string]any{
					"id":           "project/name",
					"cloud_name":   "google-europe-west1",
					"plan":         "startup-1",
					"service_uri":  "https://example.com",
					"components":   []any{s.Type},
					s.Type:         []any{map[string]any{"uris": []any{"https://example.com"}}},
					s.userConfig(): []any{option},
				}
			}

			plan, config := values(c.option), map[string]any{s.userConfig(): []any{c.option}}
			if c.option == nil {
				plan[s.userConfig()] = protocore.Unknown
				config[s.userConfig()] = protocore.Unknown
			}
			if c.disk != "" {
				plan["additional_disk_space"], config["additional_disk_space"] = c.disk, c.disk
			}
			d, err := protocore.NewData(
				sch,
				nil,
				protocore.WithPreservePlanValues(),
				protocore.WithPlan(plan),
				protocore.WithState(values(map[string]any{})),
				protocore.WithConfig(config, config),
			)
			require.NoError(t, err)

			noop := func(context.Context, avngen.Client, protocore.PlanData) error { return nil }
			computed := []string{"service_uri", "components", s.Type}
			require.NoError(t, s.resetComputed(noop, computed)(t.Context(), nil, d))

			isUnknown := d.IsUnknown
			for _, k := range c.unknown {
				assert.True(t, isUnknown(k), "%s must be unknown", k)
			}
			for _, k := range c.known {
				assert.False(t, isUnknown(k), "%s must stay known", k)
			}
		})
	}
}

// SDKv2 stored an empty string after a CMK reset, and the API returns null.
// Applying the same reset again must not send a PUT that powers on a service.
func TestRedundantCMKReset(t *testing.T) {
	t.Parallel()

	sch := &protocore.Schema{Type: protocore.SchemaTypeObject, Properties: map[string]*protocore.Schema{
		"id":                     {Type: protocore.SchemaTypeString},
		"project":                {Type: protocore.SchemaTypeString},
		"service_name":           {Type: protocore.SchemaTypeString},
		"cmk_id":                 {Type: protocore.SchemaTypeString, Computed: true},
		"tag":                    {Type: protocore.SchemaTypeSet},
		"static_ips":             {Type: protocore.SchemaTypeSet},
		"termination_protection": {Type: protocore.SchemaTypeBool},
	}}
	stop := errors.New("stop after expanding the update")
	reset := func(t *testing.T, before, changes map[string]any) (map[string]any, error) {
		t.Helper()
		client := avngen.NewMockClient(t)
		client.EXPECT().StaticIPList(mock.Anything, "p").Return(nil, nil).Maybe()
		state := map[string]any{"id": "p/example", "project": "p", "service_name": "example"}
		maps.Copy(state, before)
		plan := maps.Clone(state)
		plan["cmk_id"] = zeroCMKID
		maps.Copy(plan, changes)
		d, err := protocore.NewData(sch, nil, protocore.WithState(state), protocore.WithPlan(plan))
		require.NoError(t, err)

		var req map[string]any
		update := waitUpdate(func(_ context.Context, _ avngen.Client, d protocore.ResourceData) error {
			if err := d.Expand(&req); err != nil {
				return err
			}
			return stop
		})
		err = update(t.Context(), client, d)
		require.Equal(t, zeroCMKID, d.Get("cmk_id"))
		return req, err
	}

	t.Run("missing", func(t *testing.T) {
		_, err := reset(t, nil, nil)
		require.ErrorIs(t, err, protocore.ErrNoChanges)
	})

	t.Run("SDKv2", func(t *testing.T) {
		_, err := reset(t, map[string]any{"cmk_id": ""}, nil)
		require.ErrorIs(t, err, protocore.ErrNoChanges)
	})

	t.Run("actual reset", func(t *testing.T) {
		req, err := reset(t, map[string]any{"cmk_id": "11111111-2222-3333-4444-555555555555"}, nil)
		require.ErrorIs(t, err, stop)
		require.Equal(t, zeroCMKID, req["cmk_id"])
	})

	t.Run("another change", func(t *testing.T) {
		req, err := reset(t, nil, map[string]any{"termination_protection": true})
		require.ErrorIs(t, err, stop)
		require.Equal(t, true, req["termination_protection"])
		require.NotContains(t, req, "cmk_id")
	})
}

// SDKv2 failed to store the user config of another service type, e.g., on an import of a pg as a grafana.
func TestFlattenModifierServiceType(t *testing.T) {
	str := &protocore.Schema{Type: protocore.SchemaTypeString}
	sch := &protocore.Schema{
		Type:       protocore.SchemaTypeObject,
		Properties: map[string]*protocore.Schema{"id": str, "project": str, "service_name": str},
	}
	state := map[string]any{"project": "my-project", "service_name": "my-pg"}
	d, err := protocore.NewData(sch, []string{"project", "service_name"}, protocore.WithState(state))
	require.NoError(t, err)

	// The mock fails on a request: the modifier must return before it reads the disk and the static IPs
	client := avngen.NewMockClient(t)
	dto := map[string]any{"service_name": "my-pg", "service_type": "pg"}
	err = Service{Type: "grafana"}.FlattenModifier(t.Context(), client)(d, dto)
	require.ErrorIs(t, err, protocore.ErrServiceTypeMismatch)
	require.ErrorContains(t, err, `service my-project/my-pg is of type "pg", expected "grafana"`)
	assert.Empty(t, d.ID())
}

// A disk resized outside Terraform must show as a disk_space change: the update sends the configured size,
// and a plan without the change would promise the old disk_space_used.
func TestFlattenDiskSpace(t *testing.T) {
	str := &protocore.Schema{Type: protocore.SchemaTypeString}
	sch := &protocore.Schema{
		Type: protocore.SchemaTypeObject,
		Properties: map[string]*protocore.Schema{
			"project":               str,
			"disk_space":            str,
			"additional_disk_space": str,
		},
	}

	cases := []struct {
		name       string
		diskSpace  string
		disk       int
		autoscaler bool
		want       any
	}{
		{name: "same size", diskSpace: "90G", disk: 92160},
		{name: "resized", diskSpace: "90G", disk: 102400, want: "100GiB"},
		{name: "resized by the autoscaler", diskSpace: "90G", disk: 102400, autoscaler: true},
		{name: "no disk", diskSpace: "90G"},
		{name: "not set", disk: 102400},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			state := map[string]any{"project": "my-project", "disk_space": c.diskSpace}
			d, err := protocore.NewData(sch, nil, protocore.WithState(state))
			require.NoError(t, err)

			client := avngen.NewMockClient(t)
			client.EXPECT().
				ProjectServicePlanSpecsGet(mock.Anything, "my-project", "grafana", "startup-1").
				Return(&project.ProjectServicePlanSpecsGetOut{DiskSpaceMb: 81920}, nil)

			rsp := &service.ServiceGetOut{Plan: "startup-1", DiskSpaceMb: &c.disk}
			if c.autoscaler {
				rsp.ServiceIntegrations = []service.ServiceIntegrationOut{{IntegrationType: service.IntegrationTypeAutoscaler}}
			}

			dto := make(map[string]any)
			require.NoError(t, Service{Type: "grafana"}.flattenDisk(t.Context(), client, d, dto, rsp))
			assert.Equal(t, c.want, dto["disk_space"])
		})
	}
}
