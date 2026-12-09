package protocore

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	avngen "github.com/aiven/go-client-codegen"
	"github.com/stretchr/testify/require"
)

func TestIsNotFound(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "nil error", err: nil, want: false},
		{name: "ErrNotFound sentinel", err: ErrNotFound, want: true},
		{name: "wrapped ErrNotFound", err: fmt.Errorf("lookup failed: %w", ErrNotFound), want: true},
		{name: "avngen 404 error", err: avngen.Error{Status: http.StatusNotFound}, want: true},
		{name: "wrapped avngen 404", err: fmt.Errorf("api: %w", avngen.Error{Status: http.StatusNotFound}), want: true},
		{name: "avngen non-404 error", err: avngen.Error{Status: http.StatusInternalServerError}, want: false},
		{name: "avngen 403 error", err: avngen.Error{Status: http.StatusForbidden}, want: false},
		{name: "ErrMultiple is not not-found", err: ErrMultiple, want: false},
		{name: "unrelated error", err: errors.New("boom"), want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, IsNotFound(tt.err))
		})
	}
}
