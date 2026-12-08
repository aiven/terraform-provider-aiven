package changelog

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	vtool "github.com/aiven/terraform-provider-aiven/tools/version"
)

const FileName = "CHANGELOG.md"

var (
	// ErrInvalidVersionFormat indicates that the provided version format is invalid.
	ErrInvalidVersionFormat = errors.New("invalid version format")

	// ErrVersionAlreadyExists indicates that the version already exists in the changelog.
	ErrVersionAlreadyExists = errors.New("version already exists")

	// continuationRegex matches an indented line that isn't a list item: GitHub renders newlines
	// in PR bodies and release notes as hard breaks, so wrapped lines are joined.
	continuationRegex = regexp.MustCompile(`\n[ \t]+([^-*+\s]|[-*+]\S)`)
)

// Extract finds the notes for a specific version and prints them to stdout
func Extract(filePath, version string) error {
	version, err := vtool.Canonical(version)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidVersionFormat, err)
	}

	file, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("error opening file %s: %w", filePath, err)
	}
	defer file.Close()

	// find the specific version header.
	startRegex, err := regexp.Compile(`^## \[` + regexp.QuoteMeta(version) + `\]`)
	if err != nil {
		return fmt.Errorf("invalid version string for regex: %w", err)
	}
	// find the start of *any* other version section.
	anyVersionRegex := regexp.MustCompile(`^## \[`)

	var contentBuilder strings.Builder
	capturing := false
	versionFound := false

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()

		if capturing {
			if anyVersionRegex.MatchString(line) {
				break
			}
			contentBuilder.WriteString(line + "\n")
		} else if startRegex.MatchString(line) {
			capturing = true
			versionFound = true
		}
	}

	if err = scanner.Err(); err != nil {
		return fmt.Errorf("error reading file %s: %w", filePath, err)
	}

	if !versionFound {
		return fmt.Errorf("version %q not found in %s", version, filePath)
	}

	trimmedContent := strings.TrimSpace(contentBuilder.String())
	if trimmedContent == "" {
		return fmt.Errorf("no content found for version %q (the version header exists, but the section is empty)", version)
	}

	// print the final content directly to stdout
	fmt.Println(continuationRegex.ReplaceAllString(trimmedContent, " $1"))

	return nil
}
