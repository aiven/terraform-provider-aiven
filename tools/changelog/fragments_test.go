package changelog

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFragments_gitOrder(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}

	dir := t.TempDir()
	t.Chdir(dir)
	git := func(date string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Env = append(os.Environ(), "GIT_COMMITTER_DATE="+date, "GIT_AUTHOR_DATE=2000-01-01T00:00:00")
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}
	// Similar contents on purpose: rename detection mustn't link the files.
	commit := func(date, name string) {
		t.Helper()
		path := filepath.Join(Dir, name)
		require.NoError(t, os.MkdirAll(Dir, 0o755))
		require.NoError(t, os.WriteFile(path, []byte("### New\n\n- "+name+"\n"), 0o644))
		git(date, "add", path)
		git(date, "commit", "-m", name)
	}

	git("", "init", "-b", "main")
	git("", "config", "user.email", "test@example.com")
	git("", "config", "user.name", "Test")
	git("", "config", "commit.gpgsign", "false")

	commit("2020-01-01T00:00:00", "reused.md")
	git("2020-06-01T00:00:00", "rm", "-q", filepath.Join(Dir, "reused.md"))
	git("2020-06-01T00:00:00", "commit", "-m", "release")
	commit("2021-01-01T00:00:00", "c-first.md")
	commit("2022-01-01T00:00:00", "b-second.md")
	commit("2023-01-01T00:00:00", "reused.md")
	require.NoError(t, os.WriteFile(filepath.Join(Dir, "a-uncommitted.md"), []byte("### New\n\n- x\n"), 0o644))

	paths, err := Fragments(Dir)
	require.NoError(t, err)
	require.Equal(
		t,
		[]string{
			filepath.Join(Dir, "c-first.md"),
			filepath.Join(Dir, "b-second.md"),
			filepath.Join(Dir, "reused.md"),
			filepath.Join(Dir, "a-uncommitted.md"),
		},
		paths,
	)

	git("", "clone", "-q", "--depth=1", "file://"+dir, "shallow")
	t.Chdir("shallow")
	_, err = Fragments(Dir)
	require.ErrorContains(t, err, "shallow clone")
}
