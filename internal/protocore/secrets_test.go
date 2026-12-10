package protocore

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIncludeSecrets(t *testing.T) {
	ctx := t.Context()
	assert.Equal(t, [2]string{"include_secrets", "false"}, IncludeSecrets(ctx))
	assert.Equal(t, [2]string{"include_secrets", "true"}, IncludeSecrets(WithSecrets(ctx, true)))
	assert.Equal(t, [2]string{"include_secrets", "false"}, IncludeSecrets(WithSecrets(ctx, false)))
}

func TestContainsRedactedCreds(t *testing.T) {
	cases := []struct {
		name     string
		hash     map[string]any
		expected error
	}{
		{
			name:     "contains redacted",
			hash:     map[string]any{"password": "<redacted>"},
			expected: errContainsRedactedCreds,
		},
		{
			name:     "contains invalid redacted",
			hash:     map[string]any{"password": "<REDACTED>"},
			expected: nil,
		},
		{
			name:     "does not contain redacted",
			hash:     map[string]any{"password": "123"},
			expected: nil,
		},
	}

	for _, opt := range cases {
		t.Run(opt.name, func(t *testing.T) {
			err := ContainsRedactedCreds(opt.hash)
			assert.Equal(t, opt.expected, err)
		})
	}
}
