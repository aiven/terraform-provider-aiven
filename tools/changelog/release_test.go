package changelog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRelease(t *testing.T) {
	t.Run("inserts before first released section", func(t *testing.T) {
		dir := t.TempDir()
		changelogPath := filepath.Join(dir, "CHANGELOG.md")
		fragDir := filepath.Join(dir, Dir)
		require.NoError(t, os.Mkdir(fragDir, 0o755))
		require.NoError(t, os.WriteFile(changelogPath, []byte("# Changelog\n\n<!-- note -->\n\n## [1.0.0] - 2020-01-01\n\n### New\n\n- old\n"), 0o644))
		fixed := filepath.Join(fragDir, "a.md")
		breaking := filepath.Join(fragDir, "b.md")
		require.NoError(t, os.WriteFile(fixed, []byte("### Fixed\n\n- fresh\n"), 0o644))
		require.NoError(t, os.WriteFile(breaking, []byte("### Action required\n\n- act\n"), 0o644))

		require.NoError(t, Release(changelogPath, []string{fixed, breaking}, "2.0.0", "2025-01-02"))

		got, err := os.ReadFile(changelogPath)
		require.NoError(t, err)
		want := "# Changelog\n\n<!-- note -->\n\n## [2.0.0] - 2025-01-02\n\n" +
			"### Action required\n\n- act\n\n### Fixed\n\n- fresh\n\n" +
			"## [1.0.0] - 2020-01-01\n\n### New\n\n- old\n"
		assert.Equal(t, want, string(got))
		for _, f := range []string{fixed, breaking} {
			_, err = os.Stat(f)
			assert.True(t, os.IsNotExist(err))
		}
	})

	t.Run("duplicate child against released", func(t *testing.T) {
		dir := t.TempDir()
		changelogPath := filepath.Join(dir, "CHANGELOG.md")
		initial := "# Changelog\n\n## [1.0.0] - 2020-01-01\n\n### User configurations\n\n- `pg`\n  * Added `a`\n"
		require.NoError(t, os.WriteFile(changelogPath, []byte(initial), 0o644))
		frag := filepath.Join(dir, "x.md")
		require.NoError(t, os.WriteFile(frag, []byte("### User configurations\n\n- `pg`\n  * Added `a`\n  * Added `b`\n"), 0o644))

		err := Release(changelogPath, []string{frag}, "2.0.0", "2025-01-02")
		require.ErrorIs(t, err, ErrAlreadyReleased)
		assert.Contains(t, err.Error(), "x.md: `pg`: Added `a`")
		assert.NotContains(t, err.Error(), "Added `b`")
	})

	t.Run("merges in fragment order", func(t *testing.T) {
		dir := t.TempDir()
		changelogPath := filepath.Join(dir, "CHANGELOG.md")
		released := "## [1.0.0] - 2020-01-01\n\n### Fixed\n\n- `x`: released leaf\n"
		require.NoError(t, os.WriteFile(changelogPath, []byte(released), 0o644))
		f1 := filepath.Join(dir, "1.md")
		f2 := filepath.Join(dir, "2.md")
		require.NoError(t, os.WriteFile(f1, []byte("### Fixed\n  \n- second\n- shared\n  * a\n"), 0o644))
		require.NoError(t, os.WriteFile(f2, []byte("### Fixed\n\n- first\n- shared\n  * a\n  * b\n- `x`: released leaf\n  * child\n"), 0o644))

		require.NoError(t, Release(changelogPath, []string{f2, f1}, "2.0.0", "2025-01-02"))

		got, err := os.ReadFile(changelogPath)
		require.NoError(t, err)
		want := "## [2.0.0] - 2025-01-02\n\n### Fixed\n\n" +
			"- first\n- shared\n  * a\n  * b\n- `x`: released leaf\n  * child\n- second\n\n" + released
		assert.Equal(t, want, string(got))
	})

	t.Run("same child of another parent not duplicate", func(t *testing.T) {
		dir := t.TempDir()
		changelogPath := filepath.Join(dir, "CHANGELOG.md")
		initial := "## [1.0.0] - 2020-01-01\n\n### User configurations\n\n- `kafka`\n  * Added `ip_filter`\n"
		require.NoError(t, os.WriteFile(changelogPath, []byte(initial), 0o644))
		frag := filepath.Join(dir, "x.md")
		require.NoError(t, os.WriteFile(frag, []byte("### User configurations\n\n- `pg`\n  * Added `ip_filter`\n"), 0o644))

		require.NoError(t, Release(changelogPath, []string{frag}, "2.0.0", "2025-01-02"))
	})

	t.Run("writes the canonical version", func(t *testing.T) {
		dir := t.TempDir()
		changelogPath := filepath.Join(dir, "CHANGELOG.md")
		require.NoError(t, os.WriteFile(changelogPath, []byte("# Changelog\n"), 0o644))
		first := filepath.Join(dir, "1.md")
		require.NoError(t, os.WriteFile(first, []byte("### Fixed\n\n- once\n"), 0o644))
		require.NoError(t, Release(changelogPath, []string{first}, "v2.0", "2025-01-02"))

		second := filepath.Join(dir, "2.md")
		require.NoError(t, os.WriteFile(second, []byte("### Fixed\n\n- once\n"), 0o644))
		require.ErrorIs(t, Release(changelogPath, []string{second}, "v2.1.0", "2025-01-03"), ErrAlreadyReleased)
		require.ErrorIs(t, Release(changelogPath, []string{second}, "2.0.0", "2025-01-03"), ErrVersionAlreadyExists)

		got, err := os.ReadFile(changelogPath)
		require.NoError(t, err)
		assert.Equal(t, "# Changelog\n\n## [2.0.0] - 2025-01-02\n\n### Fixed\n\n- once\n\n", string(got))
		require.NoError(t, Extract(changelogPath, "v2.0.0"))
	})

	t.Run("invalid version", func(t *testing.T) {
		err := Release(filepath.Join(t.TempDir(), "CHANGELOG.md"), []string{"x.md"}, "not-a-version", "2025-01-02")
		require.ErrorIs(t, err, ErrInvalidVersionFormat)
	})

	t.Run("dedupes bullets across fragments", func(t *testing.T) {
		dir := t.TempDir()
		changelogPath := filepath.Join(dir, "CHANGELOG.md")
		fragDir := filepath.Join(dir, Dir)
		require.NoError(t, os.Mkdir(fragDir, 0o755))
		require.NoError(t, os.WriteFile(changelogPath, []byte("# Changelog\n\n## [1.0.0] - 2020-01-01\n\n### New\n\n- old\n"), 0o644))
		f1 := filepath.Join(fragDir, "1.md")
		f2 := filepath.Join(fragDir, "2.md")
		require.NoError(t, os.WriteFile(f1, []byte("### Fixed\n\n- same\n"), 0o644))
		require.NoError(t, os.WriteFile(f2, []byte("### Fixed\n\n- same\n  * child\n"), 0o644))

		require.NoError(t, Release(changelogPath, []string{f1, f2}, "2.0.0", "2025-01-02"))

		got, err := os.ReadFile(changelogPath)
		require.NoError(t, err)
		assert.Equal(t, 1, strings.Count(string(got), "- same\n"))
		assert.Contains(t, string(got), "  * child")
	})

	t.Run("sorts user configurations across fragments", func(t *testing.T) {
		dir := t.TempDir()
		changelogPath := filepath.Join(dir, "CHANGELOG.md")
		fragDir := filepath.Join(dir, Dir)
		require.NoError(t, os.Mkdir(fragDir, 0o755))
		require.NoError(t, os.WriteFile(changelogPath, []byte("# Changelog\n\n## [1.0.0] - 2020-01-01\n\n### New\n\n- old\n"), 0o644))
		f1 := filepath.Join(fragDir, "1.md")
		f2 := filepath.Join(fragDir, "2.md")
		require.NoError(t, os.WriteFile(f1, []byte("### User configurations\n\n- `zebra`\n  * Added `z`: z\n"), 0o644))
		require.NoError(t, os.WriteFile(f2, []byte("### User configurations\n\n- `zebra`\n  * Added `a`: a\n- `alpha`\n  * Added `b`: b\n"), 0o644))

		require.NoError(t, Release(changelogPath, []string{f1, f2}, "2.0.0", "2025-01-02"))

		got, err := os.ReadFile(changelogPath)
		require.NoError(t, err)
		assert.Contains(
			t,
			string(got),
			"### User configurations\n\n- `alpha`\n  * Added `b`: b\n- `zebra`\n  * Added `a`: a\n  * Added `z`: z\n",
		)
	})

	t.Run("rejects empty fragments and bullets", func(t *testing.T) {
		for name, content := range map[string]string{
			"empty section": "### Fixed\n",
			"empty bullet":  "### Fixed\n\n- \n",
			"empty child":   "### Fixed\n\n- a\n  * \n",
		} {
			t.Run(name, func(t *testing.T) {
				dir := t.TempDir()
				changelogPath := filepath.Join(dir, "CHANGELOG.md")
				initial := "# Changelog\n\n## [1.0.0] - 2020-01-01\n"
				require.NoError(t, os.WriteFile(changelogPath, []byte(initial), 0o644))
				frag := filepath.Join(dir, "x.md")
				require.NoError(t, os.WriteFile(frag, []byte(content), 0o644))

				err := Release(changelogPath, []string{frag}, "2.0.0", "2025-01-02")
				require.ErrorContains(t, err, "x.md: ")
				got, readErr := os.ReadFile(changelogPath)
				require.NoError(t, readErr)
				assert.Equal(t, initial, string(got))
			})
		}
	})

	t.Run("duplicate against released writes nothing", func(t *testing.T) {
		dir := t.TempDir()
		changelogPath := filepath.Join(dir, "CHANGELOG.md")
		fragDir := filepath.Join(dir, Dir)
		require.NoError(t, os.Mkdir(fragDir, 0o755))
		initial := "# Changelog\n\n## [1.0.0] - 2020-01-01\n\n### Fixed\n\n- dup bullet\n"
		require.NoError(t, os.WriteFile(changelogPath, []byte(initial), 0o644))
		frag := filepath.Join(fragDir, "x.md")
		require.NoError(t, os.WriteFile(frag, []byte("### Fixed\n\n- dup bullet\n"), 0o644))

		err := Release(changelogPath, []string{frag}, "2.0.0", "2025-01-02")
		require.ErrorIs(t, err, ErrAlreadyReleased)
		assert.Contains(t, err.Error(), "x.md: dup bullet")

		got, readErr := os.ReadFile(changelogPath)
		require.NoError(t, readErr)
		assert.Equal(t, initial, string(got))
		_, statErr := os.Stat(frag)
		require.NoError(t, statErr)
	})

	t.Run("parent with children not duplicate when adding child", func(t *testing.T) {
		dir := t.TempDir()
		changelogPath := filepath.Join(dir, "CHANGELOG.md")
		fragDir := filepath.Join(dir, Dir)
		require.NoError(t, os.Mkdir(fragDir, 0o755))
		parent := "`aiven_pg.pg_user_config`"
		initial := "# Changelog\n\n## [1.0.0] - 2020-01-01\n\n### User configurations\n\n- " + parent + "\n  * Added `old`: old\n"
		require.NoError(t, os.WriteFile(changelogPath, []byte(initial), 0o644))
		frag := filepath.Join(fragDir, "x.md")
		require.NoError(t, os.WriteFile(frag, []byte("### User configurations\n\n- "+parent+"\n  * Added `new`: new\n"), 0o644))

		require.NoError(t, Release(changelogPath, []string{frag}, "2.0.0", "2025-01-02"))
	})

	t.Run("no fragments", func(t *testing.T) {
		dir := t.TempDir()
		changelogPath := filepath.Join(dir, "CHANGELOG.md")
		require.NoError(t, os.WriteFile(changelogPath, []byte("# Changelog\n\n## [1.0.0] - 2020-01-01\n"), 0o644))
		err := Release(changelogPath, nil, "2.0.0", "2025-01-02")
		require.ErrorIs(t, err, ErrNoFragments)
	})

	t.Run("version exists", func(t *testing.T) {
		dir := t.TempDir()
		changelogPath := filepath.Join(dir, "CHANGELOG.md")
		fragDir := filepath.Join(dir, Dir)
		require.NoError(t, os.Mkdir(fragDir, 0o755))
		require.NoError(t, os.WriteFile(changelogPath, []byte("# Changelog\n\n## [2.0.0] - 2020-01-01\n"), 0o644))
		frag := filepath.Join(fragDir, "a.md")
		require.NoError(t, os.WriteFile(frag, []byte("### New\n\n- n\n"), 0o644))
		err := Release(changelogPath, []string{frag}, "2.0.0", "2025-01-02")
		require.ErrorIs(t, err, ErrVersionAlreadyExists)
	})

	t.Run("parse error mentions path", func(t *testing.T) {
		dir := t.TempDir()
		changelogPath := filepath.Join(dir, "CHANGELOG.md")
		fragDir := filepath.Join(dir, Dir)
		require.NoError(t, os.Mkdir(fragDir, 0o755))
		require.NoError(t, os.WriteFile(changelogPath, []byte("# Changelog\n\n## [1.0.0] - 2020-01-01\n"), 0o644))
		frag := filepath.Join(fragDir, "bad.md")
		require.NoError(t, os.WriteFile(frag, []byte("- orphan\n"), 0o644))

		err := Release(changelogPath, []string{frag}, "2.0.0", "2025-01-02")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "bad.md:")
	})
}
