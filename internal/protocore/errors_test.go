package protocore

import (
	"context"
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

func TestLifecycleFail(t *testing.T) {
	t.Parallel()

	g := &lifecycle{r: &Resource{TypeName: "aiven_thing", IdentityFields: []string{"project", "name", "unset"}}}
	d := newFakeData(map[string]any{"project": "p", "name": "n"})
	require.NoError(t, d.SetID("p", "n"))
	notFound := avngen.Error{Status: http.StatusNotFound}

	tests := []struct {
		name string
		err  error
		kind Kind
	}{
		{name: "not found", err: notFound, kind: KindNotFound},
		{name: "timeout wraps a 404", err: errors.Join(context.DeadlineExceeded, notFound), kind: KindTimeout},
		{name: "cancel wraps a 404", err: errors.Join(context.Canceled, notFound), kind: KindCanceled},
		{name: "conflict", err: fmt.Errorf("x: %w", ErrConflict), kind: KindConflict},
		{name: "powered off", err: fmt.Errorf("%w: p/s", ErrServicePoweredOff), kind: KindServicePoweredOff},
		{name: "refresh", err: &Error{Kind: KindRefreshFailed, Err: notFound}, kind: KindRefreshFailed},
		{name: "invalid", err: ErrInvalid, kind: KindInvalid},
		{name: "wrapped invalid", err: fmt.Errorf("name: %w", ErrInvalid), kind: KindInvalid},
		{name: "other", err: errors.New("boom"), kind: KindOther},
	}
	for _, tt := range tests {
		var e *Error
		err := g.fail(d, tt.err)
		require.ErrorAs(t, err, &e, tt.name)
		require.Equal(t, tt.kind, e.Kind, tt.name)
		require.Equal(t, "aiven_thing", e.TypeName, tt.name)
		require.Equal(t, "p/n", e.ID, tt.name)
		require.Equal(t, map[string]string{"project": "p", "name": "n"}, e.Fields, tt.name)
		require.Equal(t, tt.err.Error(), err.Error(), tt.name)
	}

	require.NoError(t, g.fail(d, nil))
	require.ErrorIs(t, g.fail(d, ErrNoChanges), ErrNoChanges)
}
