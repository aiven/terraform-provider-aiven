package protocore

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSchemaIsDefault(t *testing.T) {
	cases := []struct {
		sch  *Schema
		v    any
		want bool
	}{
		{sch: nil, v: "", want: false},
		{sch: &Schema{}, v: "earliest", want: false},
		{sch: &Schema{Default: "earliest"}, v: "earliest", want: true},
		{sch: &Schema{Default: "earliest"}, v: "latest", want: false},
		{sch: &Schema{Default: 1000000}, v: int64(1000000), want: true},
		{sch: &Schema{Default: 1000000}, v: 1000000, want: true},
		{sch: &Schema{Default: 0.5}, v: 0.5, want: true},
		{sch: &Schema{Default: true}, v: true, want: true},
		{sch: &Schema{Default: 1}, v: nil, want: false},
		{sch: &Schema{Default: 1}, v: []any{1}, want: false},
	}
	for _, tc := range cases {
		require.Equal(t, tc.want, tc.sch.IsDefault(tc.v), "%#v %#v", tc.sch, tc.v)
	}
}
