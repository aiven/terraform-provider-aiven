package changelog

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFormatFragment_joinWrappedInput(t *testing.T) {
	file := `### New

- First part of bullet
  continues on the next line

### User configurations

- ` + "`group`" + `
  * Added ` + "`child`" + `: first line
    and second line
`
	got, err := FormatFragment(file)
	require.NoError(t, err)
	assert.Contains(t, got, "- First part of bullet continues on the next line\n")
	assert.Contains(t, got, "  * Added `child`: first line and second line")
}

func TestFormatFragment_longBulletOneLine(t *testing.T) {
	long := strings.Repeat("word ", 60)
	file := `### New

- ` + long + `
`
	got, err := FormatFragment(file)
	require.NoError(t, err)
	lines := strings.Split(got, "\n")
	var bullet string
	for _, line := range lines {
		if strings.HasPrefix(line, "- ") && !strings.HasPrefix(line, "###") {
			bullet = line
			break
		}
	}
	require.NotEmpty(t, bullet)
	assert.Less(t, len(bullet), 500)
	assert.NotContains(t, got, "\n  word")
}

func TestFormatFragment_idempotent(t *testing.T) {
	file := `### New

- One entry

### Fixed

- Another entry
`
	once, err := FormatFragment(file)
	require.NoError(t, err)
	twice, err := FormatFragment(once)
	require.NoError(t, err)
	assert.Empty(t, cmp.Diff(once, twice))
}

func TestFormatFragment_CRLF(t *testing.T) {
	const lf = "### New\n\n- One bullet\n"
	crlf := strings.ReplaceAll(lf, "\n", "\r\n")
	gotLF, err := FormatFragment(lf)
	require.NoError(t, err)
	gotCRLF, err := FormatFragment(crlf)
	require.NoError(t, err)
	assert.Empty(t, cmp.Diff(gotLF, gotCRLF))
	assert.NotContains(t, gotCRLF, "\r")
}

func TestMergeGenerated_emptyPreservesUserConfigOrder(t *testing.T) {
	file := `### User configurations

- ` + "`zebra.service`" + `
  * Added ` + "`z_first`" + `: first
  * Changed ` + "`z_second`" + `: second
- ` + "`alpha.service`" + `
  * Added ` + "`a_only`" + `: only
`
	got, err := FormatFragment(file)
	require.NoError(t, err)
	alpha := strings.Index(got, "`alpha.service`")
	zebra := strings.Index(got, "`zebra.service`")
	require.Positive(t, alpha)
	require.Positive(t, zebra)
	assert.Less(t, zebra, alpha, "hand-written group order must be preserved")

	zFirst := strings.Index(got, "`z_first`")
	zSecond := strings.Index(got, "`z_second`")
	assert.Less(t, zFirst, zSecond, "hand-written child order must be preserved")
}

func TestFormatFragment_orphanBulletError(t *testing.T) {
	_, err := FormatFragment("- orphan bullet\n")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "line 1:")
}

func TestFormatFragment_misindentedChildIsError(t *testing.T) {
	for name, child := range map[string]string{
		"tab":        "\t* Added `x`: y",
		"one space":  " * Added `x`: y",
		"four space": "    * Added `x`: y",
		"dash":       "  - Added `x`: y",
	} {
		t.Run(name, func(t *testing.T) {
			file := "### User configurations\n\n- `g`\n" + child + "\n"
			_, err := FormatFragment(file)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "nested bullets must start with")
		})
	}
}

func TestMergeGenerated_existingSectionAfterNewOne(t *testing.T) {
	file := "### Fixed\n\n- keep me\n"
	got, err := FormatFragment(
		file,
		GeneratedEntry{Section: SectionNew, Text: "new added"},
		GeneratedEntry{Section: SectionImproved, Text: "new changed"},
		GeneratedEntry{Section: SectionFixed, Text: "new fixed"},
	)
	require.NoError(t, err)
	assert.Contains(t, got, "- keep me\n- new fixed")
	assert.Contains(t, got, "- new added")
	assert.Contains(t, got, "- new changed")
}

func TestParseDraft_duplicateSectionIsMerged(t *testing.T) {
	file := "### Fixed\n\n- first\n\n### New\n\n- a\n\n### Fixed\n\n- second\n"
	got, err := FormatFragment(file)
	require.NoError(t, err)
	assert.Contains(t, got, "### Fixed\n\n- first\n- second")
	assert.Equal(t, 1, strings.Count(got, "### Fixed"))
}

func TestMergeGenerated_childrenSortAddedChangedRemoved(t *testing.T) {
	file := "### User configurations\n\n- `g`\n  * Removed `z`\n"
	got, err := FormatFragment(
		file,
		GeneratedEntry{Section: SectionUserConfigurations, Group: "`g`", Text: "Changed `b`: x"},
		GeneratedEntry{Section: SectionUserConfigurations, Group: "`g`", Text: "Added `c`: y"},
		GeneratedEntry{Section: SectionUserConfigurations, Group: "`g`", Text: "Added `a`: y"},
	)
	require.NoError(t, err)
	assert.Contains(t, got, "- `g`\n  * Added `a`: y\n  * Added `c`: y\n  * Changed `b`: x\n  * Removed `z`")
}
