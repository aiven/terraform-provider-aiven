package main

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	cl "github.com/aiven/terraform-provider-aiven/tools/changelog"
)

func TestFormatFragment_mergeGenerated(t *testing.T) {
	gen := []cl.GeneratedEntry{
		{Section: cl.SectionNew, Text: "`foo` resource field `bar`: Baz."},
	}
	sample := `### Fixed

- Fix aiven_project: can't migrate
`
	result, err := cl.FormatFragment(sample, gen...)
	require.NoError(t, err)
	assert.Contains(t, result, "### New\n\n")
	assert.Contains(t, result, "`foo` resource field `bar`: Baz.")
	assert.Contains(t, result, "### Fixed")
	assert.Contains(t, result, "Fix aiven_project")
}

func TestFormatFragment_handWrittenOrder(t *testing.T) {
	sample := `### New

- First hand-written
- Second hand-written
`
	gen := []cl.GeneratedEntry{{Section: cl.SectionNew, Text: "`z` resource: new."}}
	result, err := cl.FormatFragment(sample, gen...)
	require.NoError(t, err)
	iFirst := strings.Index(result, "First hand-written")
	iSecond := strings.Index(result, "Second hand-written")
	iGen := strings.Index(result, "`z` resource")
	assert.Less(t, iFirst, iSecond)
	assert.Less(t, iSecond, iGen)
}

func TestFormatFragment_userConfigMerge(t *testing.T) {
	sample := `### User configurations

- ` + "`aiven_grafana.grafana_user_config`" + `
  * Added ` + "`existing`" + `: Old entry
`
	gen := []cl.GeneratedEntry{
		{
			Section: cl.SectionUserConfigurations,
			Group:   "`aiven_grafana.grafana_user_config`",
			Text:    "Added `existing`: Old entry",
		},
		{
			Section: cl.SectionUserConfigurations,
			Group:   "`aiven_grafana.grafana_user_config`",
			Text:    "Changed `grafana_version` (enum): add `13`",
		},
	}
	result, err := cl.FormatFragment(sample, gen...)
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(result, "`aiven_grafana.grafana_user_config`"))
	assert.Contains(t, result, "Changed `grafana_version` (enum): add `13`")
}

func TestFormatFragment_parseErrors(t *testing.T) {
	_, err := cl.FormatFragment("- bullet before section\n")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "bullet before any section")
}

func TestGeneratedEntry_singleSpaced(t *testing.T) {
	item := &Item{
		Path:        "aiven_x.y_user_config.opt",
		Kind:        ResourceRootKind,
		Description: "First line.\n  Second   line.",
	}
	flat := generatedEntry(&Diff{Action: ChangeDiffAction, Item: &Item{Path: "aiven_x.y", Kind: ResourceRootKind}, Description: "a\n b"})
	child := generatedEntry(&Diff{Action: AddDiffAction, Item: item})

	assert.NotContains(t, flat.Text, "\n")
	assert.NotContains(t, child.Text, "\n")
	assert.NotContains(t, child.Text, "  ")
}
