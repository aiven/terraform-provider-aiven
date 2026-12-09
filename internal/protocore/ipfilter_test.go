package protocore

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestIsDefaultIPFilter(t *testing.T) {
	t.Parallel()

	cases := []struct {
		cidrs []any
		want  bool
	}{
		{cidrs: []any{"0.0.0.0/0"}, want: true},
		{cidrs: []any{"::/0", "0.0.0.0/0"}, want: true},
		{cidrs: []any{map[string]any{"network": "::/0"}, map[string]any{"network": "0.0.0.0/0"}}, want: true},
		{cidrs: []any{map[string]any{"network": "10.0.0.0/8"}}, want: false},
		{cidrs: []any{"10.0.0.0/8"}, want: false},
		{cidrs: []any{}, want: false},
		{cidrs: nil, want: false},
	}
	for _, tc := range cases {
		t.Run("", func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.want, IsDefaultIPFilter(tc.cidrs))
		})
	}
}

func TestIsZeroValue(t *testing.T) {
	zero := []any{nil, "", false, 0, int64(0), 0.0, []any{}, map[string]any{}}
	for _, v := range zero {
		require.True(t, isZeroValue(v), "%#v", v)
	}

	nonZero := []any{"a", true, 1, 0.5, []any{"a"}, map[string]any{"a": "b"}, Null, Unknown}
	for _, v := range nonZero {
		require.False(t, isZeroValue(v), "%#v", v)
	}
}
