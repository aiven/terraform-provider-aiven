package common

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestReadSecrets(t *testing.T) {
	cases := map[string]bool{
		"":        true,
		"true":    true,
		"invalid": true,
		"false":   false,
		"0":       false,
	}
	for env, want := range cases {
		t.Run(env, func(t *testing.T) {
			t.Setenv(IncludeSecretsEnv, env)
			assert.Equal(t, want, ReadSecrets())
		})
	}
}
