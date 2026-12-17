package modifiers

import (
	"context"
	"encoding/json"

	"github.com/aiven/terraform-provider-aiven/internal/protocore"
)

const serviceForkKey = "service_fork_options"

// ServiceForkOptions returns only the create-only fork options of a service.
func ServiceForkOptions(config map[string]any) map[string]any {
	fork := make(map[string]any)
	for _, k := range []string{"service_to_fork_from", "project_to_fork_from", "pg_service_to_fork_from", "recovery_target_time"} {
		if value, _ := config[k].(string); value != "" {
			fork[k] = value
		}
	}
	return fork
}

// RememberServiceFork runs on ServiceGet before FlattenUserConfig filters out
// undeclared options. Removing a block must not lose the service's fork source.
func RememberServiceFork(ctx context.Context) protocore.MapModifier {
	return func(d protocore.ResourceData, dto map[string]any) error {
		if d.IsDataSource() {
			return nil
		}
		config, _ := dto[userConfigField].(map[string]any)
		fork := ServiceForkOptions(config)
		if len(fork) == 0 {
			return protocore.SetPrivate(ctx, serviceForkKey, nil)
		}
		encoded, err := json.Marshal(fork)
		if err != nil {
			return err
		}
		return protocore.SetPrivate(ctx, serviceForkKey, encoded)
	}
}

// ServiceForkOption returns the last value reported by ServiceGet, or "" if unset.
func ServiceForkOption(ctx context.Context, key string) (string, error) {
	raw, err := protocore.GetPrivate(ctx, serviceForkKey)
	if err != nil || len(raw) == 0 {
		return "", err
	}
	var fork map[string]string
	if err := json.Unmarshal(raw, &fork); err != nil {
		return "", err
	}
	return fork[key], nil
}
