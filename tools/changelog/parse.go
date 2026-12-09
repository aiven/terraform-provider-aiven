package changelog

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var reReleasedHeader = regexp.MustCompile(`^## \[\d`)

var newlines = strings.NewReplacer("\r\n", "\n", "\r", "\n")

func normalizeNL(content string) string {
	return newlines.Replace(content)
}

// ParseDraft parses a changelog file into sections and bullets.
func ParseDraft(body string) (*Draft, error) {
	d := &Draft{}
	var sec *Section

	// lastBullet is the bullet that nested and wrapped lines attach to.
	lastBullet := func() *Bullet {
		if sec == nil || len(sec.Bullets) == 0 {
			return nil
		}
		return &sec.Bullets[len(sec.Bullets)-1]
	}

	for i, raw := range strings.Split(normalizeNL(body), "\n") {
		line := i + 1

		switch {
		case strings.TrimSpace(raw) == "":
		case strings.HasPrefix(raw, "### "):
			name := strings.TrimSpace(strings.TrimPrefix(raw, "### "))
			if !slices.Contains(SectionOrder, name) {
				return nil, fmt.Errorf(
					"line %d: unknown section %q (want one of: %s)",
					line,
					name,
					strings.Join(SectionOrder, ", "),
				)
			}
			// A repeated header (e.g. left by a merge conflict) continues the first section.
			sec = d.section(name)
		case NormalizeSpace(raw) == "-" || NormalizeSpace(raw) == "*":
			return nil, fmt.Errorf("line %d: empty bullet", line)
		case strings.HasPrefix(raw, topBullet):
			if sec == nil {
				return nil, fmt.Errorf(
					"line %d: bullet before any section (allowed sections: %s)",
					line,
					strings.Join(SectionOrder, ", "),
				)
			}
			sec.Bullets = append(sec.Bullets, Bullet{Text: NormalizeSpace(strings.TrimPrefix(raw, topBullet))})
		case strings.HasPrefix(raw, childBullet):
			parent := lastBullet()
			if parent == nil {
				return nil, fmt.Errorf("line %d: child bullet without parent", line)
			}
			parent.Children = append(parent.Children, NormalizeSpace(strings.TrimPrefix(raw, childBullet)))
		case strings.HasPrefix(raw, " ") || strings.HasPrefix(raw, "\t"):
			parent := lastBullet()
			if parent == nil {
				return nil, fmt.Errorf("line %d: unexpected continuation", line)
			}
			cont := NormalizeSpace(raw)
			if strings.HasPrefix(cont, "- ") || strings.HasPrefix(cont, "* ") || strings.HasPrefix(cont, "+ ") {
				return nil, fmt.Errorf("line %d: nested bullets must start with %q", line, childBullet)
			}
			if n := len(parent.Children); n > 0 {
				parent.Children[n-1] = strings.TrimSpace(parent.Children[n-1] + " " + cont)
			} else {
				parent.Text = strings.TrimSpace(parent.Text + " " + cont)
			}
		default:
			return nil, fmt.Errorf("line %d: unexpected line %q", line, raw)
		}
	}

	return d, nil
}
