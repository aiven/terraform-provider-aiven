package protocore

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEqual(t *testing.T) {
	t.Parallel()

	type fooType string
	var fooVar fooType = "foo"
	require.True(t, Equal(fooVar, "foo"))
	require.True(t, Equal(new(fooVar), "foo"))
	require.True(t, Equal(7, "7"), "an API number matches the configured string")

	// nil matches only nil, not its text.
	var nilPtr *string
	require.True(t, Equal(nil, nil))
	require.True(t, Equal(nilPtr, nil))
	require.False(t, Equal(nil, "<nil>"))
	require.False(t, Equal(nilPtr, "<nil>"))
	require.False(t, Equal(nilPtr, ""))
}
