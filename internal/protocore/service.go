package protocore

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/aiven/go-client-codegen/handler/service"
)

var (
	ErrServicePoweredOff   = errors.New("the service is powered off")
	ErrServiceTypeMismatch = errors.New("service type mismatch")
	ErrInvalidServiceType  = errors.New("invalid service type")
)

// serviceTypes are the codes CheckServiceReady accepts: the `requireServiceReady` enum in
// definitions/.schema.yml, see TestServiceTypesMatchManifestSchema.
var serviceTypes = []string{
	"cassandra", "clickhouse", "flink", "grafana", "kafka", "kafka_connect",
	"kafka_mirrormaker", "mysql", "opensearch", "pg", "thanos", "valkey",
}

// CheckServiceReady verifies the service exists, is powered on and has one of the types.
// Some APIs fail obscurely on a powered-off service, e.g. `ServiceDatabaseList` returns
// "503: An error occurred. Please try again later.", so this check gives a clearer error.
// It reads a running service at most once per serviceTTL, and a powered-off one every time,
// see Cache.StoreService.
func (c *Cache) CheckServiceReady(ctx context.Context, client avngen.Client, project, serviceName string, types ...string) error {
	if len(types) == 0 {
		return fmt.Errorf("%w: no service type given", ErrInvalidServiceType)
	}
	for _, t := range types {
		if !slices.Contains(serviceTypes, t) {
			return fmt.Errorf("%w: %q", ErrInvalidServiceType, t)
		}
	}

	s, err := c.services.Do(serviceTTL, c.clock, func() (*service.ServiceGetOut, bool, error) {
		s, err := client.ServiceGet(ctx, project, serviceName)
		return s, err == nil && s.State != service.ServiceStateTypePoweroff, err
	}, project, serviceName)
	if err != nil {
		return err
	}
	if !slices.Contains(types, s.ServiceType) {
		quoted := make([]string, len(types))
		for i, t := range types {
			quoted[i] = strconv.Quote(t)
		}
		expected := strings.Join(quoted, ", ")
		if len(types) > 1 {
			expected = "one of " + expected
		}
		return fmt.Errorf(
			"%w: service %s/%s is of type %q, expected %s",
			ErrServiceTypeMismatch,
			project,
			serviceName,
			s.ServiceType,
			expected,
		)
	}
	if s.State == service.ServiceStateTypePoweroff {
		return fmt.Errorf("%w: power on %s/%s first", ErrServicePoweredOff, project, serviceName)
	}
	return nil
}
