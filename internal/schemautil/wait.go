package schemautil

import (
	"context"

	retryGo "github.com/avast/retry-go"

	"github.com/aiven/terraform-provider-aiven/internal/common"
)

// WaitUntilNotFound retries the given retryableFunc until it returns 404
// To stop the retrying, the function should return retryGo.Unrecoverable
func WaitUntilNotFound(ctx context.Context, retryableFunc retryGo.RetryableFunc, opts ...retryGo.Option) error {
	options := []retryGo.Option{
		retryGo.Context(ctx),
		retryGo.Attempts(5),
		retryGo.Delay(common.DefaultStateChangeDelay),
	}
	return retryGo.Do(
		func() error {
			return common.OmitNotFound(retryableFunc())
		},
		append(options, opts...)...,
	)
}

// RetryNotFoundAttempts just a random number
const RetryNotFoundAttempts = 10
