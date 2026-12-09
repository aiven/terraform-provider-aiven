package changelog

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Fragments returns dir/*.md in merge order: by the commit time of the commit that
// added each file, then by name. Uncommitted files go last.
func Fragments(dir string) ([]string, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.md"))
	if err != nil {
		return nil, err
	}

	// A shallow clone dates old fragments by its boundary commit.
	out, err := exec.Command("git", "rev-parse", "--is-shallow-repository").Output()
	if err != nil {
		return nil, fmt.Errorf("git rev-parse: %w", err)
	}
	if strings.TrimSpace(string(out)) == "true" {
		return nil, errors.New("shallow clone, fetch the full history to order the fragments")
	}

	addedAt := make(map[string]int64, len(paths))
	for _, path := range paths {
		// Not --follow: it takes a short fragment for a copy of an older, similar one.
		// The newest add counts: a reused branch name re-adds a released fragment.
		out, err := exec.Command("git", "log", "-1", "--no-renames", "--diff-filter=A", "--format=%ct", "--", path).Output()
		if err != nil {
			return nil, fmt.Errorf("git log %s: %w", path, err)
		}
		s := strings.TrimSpace(string(out))
		if s == "" {
			addedAt[path] = math.MaxInt64
			continue
		}
		if addedAt[path], err = strconv.ParseInt(s, 10, 64); err != nil {
			return nil, err
		}
	}

	slices.SortFunc(paths, func(a, b string) int {
		return cmp.Or(
			cmp.Compare(addedAt[a], addedAt[b]),
			cmp.Compare(a, b),
		)
	})
	return paths, nil
}
