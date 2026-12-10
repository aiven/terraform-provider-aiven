package protocore

import (
	"context"
	"fmt"
	"time"
)

// DefaultTimeout bounds an operation whose input sets no timeout.
const DefaultTimeout = 20 * time.Minute

// Timeout names an operation's key in the "timeouts" field: Terraform's timeouts block,
// the CLI's --timeout.
type Timeout string

const (
	TimeoutCreate Timeout = "create"
	TimeoutRead   Timeout = "read"
	TimeoutUpdate Timeout = "update"
	TimeoutDelete Timeout = "delete"

	// timeoutDefault applies to the operations without their own timeout.
	timeoutDefault Timeout = "default"
)

// WithTimeout bounds ctx by the timeout of op in d, then its "default" one, then [DefaultTimeout].
// Operations of [Hub] apply it themselves.
func WithTimeout(ctx context.Context, d ResourceData, op Timeout) (context.Context, context.CancelFunc, error) {
	timeout, err := timeoutOf(d, op)
	if err != nil {
		return ctx, func() {}, err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	return ctx, cancel, nil
}

func timeoutOf(d ResourceData, op Timeout) (time.Duration, error) {
	v, ok := timeoutValue(d, op)
	if !ok {
		v, ok = timeoutValue(d, timeoutDefault)
	}
	if !ok {
		return DefaultTimeout, nil
	}
	s, ok := v.(string)
	if !ok {
		return 0, fmt.Errorf("timeout value for %q must be a duration string, got %T", op, v)
	}
	timeout, err := time.ParseDuration(s)
	if err != nil {
		return 0, fmt.Errorf("failed to parse timeout value for %q: %w", op, err)
	}
	return timeout, nil
}

// timeoutValue returns the "timeouts" value of op, if the schema has it.
func timeoutValue(d ResourceData, op Timeout) (any, bool) {
	s := d.Schema()
	if s == nil || s.Properties["timeouts"] == nil {
		return nil, false
	}
	if _, ok := s.Properties["timeouts"].Properties[string(op)]; !ok {
		return nil, false
	}
	return d.GetOk(fmt.Sprintf("timeouts.%s", op))
}
