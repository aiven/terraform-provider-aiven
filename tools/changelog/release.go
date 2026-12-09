package changelog

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"regexp"
	"slices"
	"strings"

	vtool "github.com/aiven/terraform-provider-aiven/tools/version"
)

var (
	// ErrNoFragments indicates there is nothing to release.
	ErrNoFragments = errors.New("no changelog fragments")

	// ErrAlreadyReleased indicates a fragment repeats an entry of a released version.
	ErrAlreadyReleased = errors.New("changelog entries already released, delete them from the fragments")
)

// Release moves the fragments into CHANGELOG.md as a new version, in the given order,
// and deletes them.
func Release(changelogPath string, fragments []string, version, date string) error {
	version, err := vtool.Canonical(version)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidVersionFormat, err)
	}
	if len(fragments) == 0 {
		return ErrNoFragments
	}

	b, err := os.ReadFile(changelogPath)
	if err != nil {
		return err
	}
	content := normalizeNL(string(b))

	if regexp.MustCompile(`(?m)^## \[` + regexp.QuoteMeta(version) + `\]`).MatchString(content) {
		return fmt.Errorf("%w: %s", ErrVersionAlreadyExists, version)
	}

	// Released bullets, and children keyed by their parent: the same child, e.g.
	// "Added `ip_filter`", can belong to another user config. Wrapped bullets of
	// old versions aren't matched.
	lines := strings.Split(content, "\n")
	firstReleased := slices.IndexFunc(lines, reReleasedHeader.MatchString)
	if firstReleased < 0 {
		firstReleased = len(lines)
	}
	released := make(map[string]bool)
	var parent string
	for _, line := range lines[firstReleased:] {
		switch {
		case strings.HasPrefix(line, topBullet):
			parent = NormalizeSpace(strings.TrimPrefix(line, topBullet))
			released[parent] = true
		case strings.HasPrefix(line, childBullet):
			released[parent+"\n"+NormalizeSpace(strings.TrimPrefix(line, childBullet))] = true
		}
	}

	merged := &Draft{}
	var dupes []string
	for _, path := range fragments {
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		d, err := ParseDraft(string(raw))
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if RenderSections(d) == "" {
			return fmt.Errorf("%s: %w", path, ErrEmptyFragment)
		}
		for _, sec := range d.Sections {
			dst := merged.section(sec.Name)
			for _, bul := range sec.Bullets {
				if len(bul.Children) == 0 && released[bul.Text] {
					dupes = append(dupes, path+": "+bul.Text)
				}
				for _, ch := range bul.Children {
					if released[bul.Text+"\n"+ch] {
						dupes = append(dupes, path+": "+bul.Text+": "+ch)
					}
				}

				i := slices.IndexFunc(
					dst.Bullets,
					func(b Bullet) bool { return b.Text == bul.Text },
				)
				if i < 0 {
					dst.Bullets = append(dst.Bullets, bul)
					continue
				}
				for _, ch := range bul.Children {
					if !slices.Contains(dst.Bullets[i].Children, ch) {
						dst.Bullets[i].Children = append(dst.Bullets[i].Children, ch)
					}
				}
			}
		}
	}
	if len(dupes) > 0 {
		return fmt.Errorf("%w:\n%s", ErrAlreadyReleased, strings.Join(dupes, "\n"))
	}
	sortUserConfigurations(merged)

	updated := fmt.Sprintf(
		"## [%s] - %s\n\n%s\n\n%s",
		version,
		date,
		RenderSections(merged),
		strings.Join(lines[firstReleased:], "\n"),
	)
	if before := strings.TrimRight(strings.Join(lines[:firstReleased], "\n"), "\n"); before != "" {
		updated = before + "\n\n" + updated
	}

	info, err := os.Stat(changelogPath)
	if err != nil {
		return err
	}
	if err = os.WriteFile(changelogPath, []byte(updated), info.Mode()); err != nil {
		return fmt.Errorf("failed to write %s: %w", changelogPath, err)
	}
	for _, path := range fragments {
		if err := os.Remove(path); err != nil {
			return err
		}
	}

	slog.Info("Changelog released", "version", version, "fragments", len(fragments))
	return nil
}
