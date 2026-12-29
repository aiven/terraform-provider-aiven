package protocore

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strconv"
)

type secretsKey struct{}

// WithSecrets returns ctx whose reads include secrets or not. The tool decides:
// Terraform stores them in the state, the CLI shows them only on request, MCP never.
func WithSecrets(ctx context.Context, include bool) context.Context {
	return context.WithValue(ctx, secretsKey{}, include)
}

// SecretsIncluded reports whether reads include secrets, see WithSecrets. Without WithSecrets, they don't.
func SecretsIncluded(ctx context.Context) bool {
	include, _ := ctx.Value(secretsKey{}).(bool)
	return include
}

// IncludeSecrets is the include_secrets query parameter of a read, see SecretsIncluded.
func IncludeSecrets(ctx context.Context) [2]string {
	return [2]string{"include_secrets", strconv.FormatBool(SecretsIncluded(ctx))}
}

// Redacted is the value the API returns instead of a secret.
const Redacted = "<redacted>"

// redactedSubstr is Redacted in JSON.
const redactedSubstr = `\u003credacted\u003e`

var errContainsRedactedCreds = fmt.Errorf("unexpected redacted credentials")

// ContainsRedactedCreds looks for redactedSubstr in the given config
func ContainsRedactedCreds(config map[string]any) error {
	b, err := json.Marshal(&config)
	if err != nil {
		return err
	}

	if bytes.Contains(b, []byte(redactedSubstr)) {
		return errContainsRedactedCreds
	}
	return nil
}
