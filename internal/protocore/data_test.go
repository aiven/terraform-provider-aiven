package protocore

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// fakeData is a map-backed ResourceData; the methods it doesn't override panic.
type fakeData struct {
	ResourceData
	values map[string]any
	id     string
}

func newFakeData(values map[string]any) *fakeData {
	if values == nil {
		values = make(map[string]any)
	}
	return &fakeData{values: values}
}

func (d *fakeData) Get(key string) any                { return d.values[key] }
func (d *fakeData) GetOk(key string) (any, bool)      { v, ok := d.values[key]; return v, ok }
func (d *fakeData) GetStateOk(key string) (any, bool) { return d.GetOk(key) }
func (d *fakeData) Set(key string, value any) error   { d.values[key] = value; return nil }
func (d *fakeData) ID() string                        { return d.id }
func (d *fakeData) SetID(parts ...string) error       { d.id = strings.Join(parts, "/"); return nil }
func (d *fakeData) Schema() *Schema                   { return nil }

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
