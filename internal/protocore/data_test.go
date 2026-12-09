package protocore

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSplitID(t *testing.T) {
	fields, optional := []string{"foo", "bar", "baz"}, []string{"bar", "baz"}
	for id, want := range map[string][]string{
		"a/b/c": {"a", "b", "c"},
		"a/b":   {"a", "b", ""},
		"a":     {"a", "", ""},
	} {
		got, err := SplitID(id, fields, optional)
		require.NoError(t, err)
		require.Equal(t, want, got, id)
	}
	_, err := SplitID("a", fields, []string{"baz"})
	require.Error(t, err)
}
