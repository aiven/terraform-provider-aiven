package protocore

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/service"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestCheckServiceReadyNotFoundNotCached(t *testing.T) {
	const projectName = "test-project-ready-not-found"
	const serviceName = "test-service-ready-not-found"

	ctx := context.Background()
	cache := &Cache{}
	mockClient := avngen.NewMockClient(t)
	mockClient.EXPECT().
		ServiceGet(ctx, projectName, serviceName).
		Return(nil, avngen.Error{Status: http.StatusNotFound}).
		Once()
	mockClient.EXPECT().
		ServiceGet(ctx, projectName, serviceName).
		Return(&service.ServiceGetOut{State: service.ServiceStateTypeRunning, ServiceType: "pg"}, nil).
		Once()

	err := cache.CheckServiceReady(ctx, mockClient, projectName, serviceName, "pg")
	require.True(t, avngen.IsNotFound(err))

	// The success is cached: the mock fails on a third ServiceGet.
	for range 2 {
		require.NoError(t, cache.CheckServiceReady(ctx, mockClient, projectName, serviceName, "pg"))
	}
}

// A running service is trusted for serviceTTL: someone may power it off meanwhile.
func TestCheckServiceReadyExpires(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	cache := &Cache{now: func() time.Time { return now }}
	mockClient := avngen.NewMockClient(t)
	mockClient.EXPECT().
		ServiceGet(ctx, "p", "s").
		Return(&service.ServiceGetOut{State: service.ServiceStateTypeRunning, ServiceType: "pg"}, nil).
		Once()
	mockClient.EXPECT().
		ServiceGet(ctx, "p", "s").
		Return(&service.ServiceGetOut{State: service.ServiceStateTypePoweroff, ServiceType: "pg"}, nil).
		Once()

	require.NoError(t, cache.CheckServiceReady(ctx, mockClient, "p", "s", "pg"))
	now = now.Add(serviceTTL - time.Second)
	require.NoError(t, cache.CheckServiceReady(ctx, mockClient, "p", "s", "pg"), "still cached")
	now = now.Add(time.Second)
	require.ErrorIs(t, cache.CheckServiceReady(ctx, mockClient, "p", "s", "pg"), ErrServicePoweredOff)
}

// A check that reads a powered-off service drops the running one cached before, under the key's lock.
func TestCheckServiceReadyPoweredOffDropsStale(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	cache := &Cache{now: func() time.Time { return now }}
	cache.StoreService("p", "s", &service.ServiceGetOut{State: service.ServiceStateTypeRunning, ServiceType: "pg"})
	now = now.Add(serviceTTL)

	mockClient := avngen.NewMockClient(t)
	mockClient.EXPECT().
		ServiceGet(ctx, "p", "s").
		Return(&service.ServiceGetOut{State: service.ServiceStateTypePoweroff, ServiceType: "pg"}, nil).
		Twice()
	for range 2 {
		require.ErrorIs(t, cache.CheckServiceReady(ctx, mockClient, "p", "s", "pg"), ErrServicePoweredOff)
	}
}

// A powered-off service is read every time, so powering it on takes effect at once.
func TestCheckServiceReadyPoweredOffNotCached(t *testing.T) {
	ctx := context.Background()
	cache := &Cache{}
	mockClient := avngen.NewMockClient(t)
	mockClient.EXPECT().
		ServiceGet(ctx, "p", "s").
		Return(&service.ServiceGetOut{State: service.ServiceStateTypePoweroff, ServiceType: "pg"}, nil).
		Once()
	mockClient.EXPECT().
		ServiceGet(ctx, "p", "s").
		Return(&service.ServiceGetOut{State: service.ServiceStateTypeRunning, ServiceType: "pg"}, nil).
		Once()

	require.ErrorIs(t, cache.CheckServiceReady(ctx, mockClient, "p", "s", "pg"), ErrServicePoweredOff)
	require.NoError(t, cache.CheckServiceReady(ctx, mockClient, "p", "s", "pg"))
}

func TestStoreService(t *testing.T) {
	ctx := context.Background()
	cache := &Cache{}

	// A stored running service needs no read; the mock fails on any call.
	cache.StoreService("p", "running", &service.ServiceGetOut{State: service.ServiceStateTypeRunning, ServiceType: "pg"})
	require.NoError(t, cache.CheckServiceReady(ctx, avngen.NewMockClient(t), "p", "running", "pg"))

	// A stored powered-off service is read again.
	cache.StoreService("p", "off", &service.ServiceGetOut{State: service.ServiceStateTypePoweroff, ServiceType: "pg"})
	mockClient := avngen.NewMockClient(t)
	mockClient.EXPECT().
		ServiceGet(ctx, "p", "off").
		Return(&service.ServiceGetOut{State: service.ServiceStateTypeRunning, ServiceType: "pg"}, nil).
		Once()
	require.NoError(t, cache.CheckServiceReady(ctx, mockClient, "p", "off", "pg"))
}

// serviceTypes must accept what the manifests may declare in requireServiceReady.
func TestServiceTypesMatchManifestSchema(t *testing.T) {
	b, err := os.ReadFile("../../definitions/.schema.yml")
	require.NoError(t, err)
	var root map[string]any
	require.NoError(t, yaml.Unmarshal(b, &root))

	var find func(v any) []any
	find = func(v any) []any {
		switch v := v.(type) {
		case map[string]any:
			if ready, ok := v["requireServiceReady"].(map[string]any); ok {
				items, _ := ready["items"].(map[string]any)
				enum, _ := items["enum"].([]any)
				return enum
			}
			for _, child := range v {
				if enum := find(child); enum != nil {
					return enum
				}
			}
		case []any:
			for _, child := range v {
				if enum := find(child); enum != nil {
					return enum
				}
			}
		}
		return nil
	}
	enum := find(root)
	require.NotEmpty(t, enum, "requireServiceReady enum not found")
	declared := make([]string, len(enum))
	for i, v := range enum {
		declared[i] = v.(string)
	}
	require.ElementsMatch(t, declared, serviceTypes)
}

func TestCheckServiceReady(t *testing.T) {
	cases := []struct {
		name         string
		actual       string
		state        service.ServiceStateType
		serviceTypes []string
		expectErr    error
		expectMsg    string
	}{
		{
			name:         "single type matches",
			actual:       "kafka",
			state:        service.ServiceStateTypeRunning,
			serviceTypes: []string{"kafka"},
		},
		{
			name:         "second of several types matches",
			actual:       "kafka_connect",
			state:        service.ServiceStateTypeRunning,
			serviceTypes: []string{"kafka", "kafka_connect"},
		},
		{
			name:         "single type mismatch",
			actual:       "kafka_connect",
			state:        service.ServiceStateTypeRunning,
			serviceTypes: []string{"kafka"},
			expectErr:    ErrServiceTypeMismatch,
			expectMsg:    `service type mismatch: service p/s is of type "kafka_connect", expected "kafka"`,
		},
		{
			name:         "several types mismatch",
			actual:       "pg",
			state:        service.ServiceStateTypeRunning,
			serviceTypes: []string{"kafka", "kafka_connect"},
			expectErr:    ErrServiceTypeMismatch,
			expectMsg:    `service type mismatch: service p/s is of type "pg", expected one of "kafka", "kafka_connect"`,
		},
		{
			name:         "powered off",
			actual:       "kafka_connect",
			state:        service.ServiceStateTypePoweroff,
			serviceTypes: []string{"kafka", "kafka_connect"},
			expectErr:    ErrServicePoweredOff,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			const projectName, serviceName = "p", "s"
			cache := &Cache{}

			ctx := context.Background()
			mockClient := avngen.NewMockClient(t)
			mockClient.EXPECT().
				ServiceGet(ctx, projectName, serviceName).
				Return(&service.ServiceGetOut{State: tc.state, ServiceType: tc.actual}, nil).
				Once()

			err := cache.CheckServiceReady(ctx, mockClient, projectName, serviceName, tc.serviceTypes...)
			if tc.expectErr == nil {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, tc.expectErr)
			if tc.expectMsg != "" {
				require.EqualError(t, err, tc.expectMsg)
			}
		})
	}
}

func TestCheckServiceReadyInvalidServiceTypes(t *testing.T) {
	// No ServiceGet expected: invalid input fails before the lookup.
	mockClient := avngen.NewMockClient(t)
	ctx := context.Background()
	cache := &Cache{}

	err := cache.CheckServiceReady(ctx, mockClient, "p", "s")
	require.ErrorIs(t, err, ErrInvalidServiceType)

	err = cache.CheckServiceReady(ctx, mockClient, "p", "s", "kafka", "nope")
	require.ErrorIs(t, err, ErrInvalidServiceType)
	require.ErrorContains(t, err, `"nope"`)
}
