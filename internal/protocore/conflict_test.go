package protocore

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestClaimConflict(t *testing.T) {
	t.Parallel()

	cache := &Cache{}
	claims := []struct {
		typeName string
		plan     map[string]any
	}{
		{"type_a", map[string]any{"name": "a", "kind": ""}},
		{"type_a", map[string]any{"name": "", "kind": "a"}},
		{"type_a", map[string]any{"name": "a/b", "kind": "c"}},
		{"type_a", map[string]any{"name": "a", "kind": "b/c"}},
		{"type_b", map[string]any{"name": "a", "kind": ""}},
	}
	for _, c := range claims {
		r := &Resource{TypeName: c.typeName, IdentityFields: []string{"name", "kind"}}
		require.NoError(t, cache.claimConflict(r, newFakeData(c.plan)), c)
	}
	for _, c := range claims {
		r := &Resource{TypeName: c.typeName, IdentityFields: []string{"name", "kind"}}
		require.ErrorIs(t, cache.claimConflict(r, newFakeData(c.plan)), ErrConflict, c)
	}
}

func TestReleaseConflict(t *testing.T) {
	t.Parallel()

	cache := &Cache{}
	d := newFakeData(map[string]any{"project": "p", "name": "db1"})
	r := &Resource{TypeName: "type", IdentityFields: []string{"project", "name"}, AlreadyExists: AlreadyExistsConflict}
	require.NoError(t, cache.claimConflict(r, d))
	cache.releaseConflict(r, d)
	require.NoError(t, cache.claimConflict(r, d))
}
