package changelog

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestExtract validates the changelog extraction functionality.
func TestExtract(t *testing.T) {
	const changelogContent = `# Changelog

## [3.0.0] - 2025-06-01

### New

- ` + "`aiven_x`" + ` field ` + "`y`" + `: a long description.

### User configurations

- ` + "`aiven_pg.pg_user_config`" + `
  * Added ` + "`pg.new_option`" + `: text.
  * Changed ` + "`pg_version`" + ` (enum): add ` + "`19`" + `

## [2.0.0] - 2025-05-20

### BREAKING CHANGES

- Dropped support for old API.

### Features

- Added a major new feature
  that wraps onto
  three lines.
  - A nested item
    that wraps too.
- Pass the
  --verbose flag.

## [1.1.0] - 2025-04-15

### Enhancements

- Improved performance of an existing feature.

## [1.0.1] - 2025-04-10

- Fixed a bug.

## [1.0.0] - 2025-04-01
`

	testCases := []struct {
		name             string
		versionToExtract string
		expectedOutput   string
		expectErr        bool
		errContains      string
	}{
		{
			name:             "extract keeps nested user configuration bullets on their own lines",
			versionToExtract: "3.0.0",
			expectedOutput: `### New

- ` + "`aiven_x`" + ` field ` + "`y`" + `: a long description.

### User configurations

- ` + "`aiven_pg.pg_user_config`" + `
  * Added ` + "`pg.new_option`" + `: text.
  * Changed ` + "`pg_version`" + ` (enum): add ` + "`19`" + `

`,
		},
		{
			name:             "extract top version with multiple sections and wrapped lines",
			versionToExtract: "2.0.0",
			expectedOutput: `### BREAKING CHANGES

- Dropped support for old API.

### Features

- Added a major new feature that wraps onto three lines.
  - A nested item that wraps too.
- Pass the --verbose flag.`,
		},
		{
			name:             "extract middle version",
			versionToExtract: "1.1.0",
			expectedOutput: `### Enhancements

- Improved performance of an existing feature.`,
		},
		{
			name:             "extract version with single line content",
			versionToExtract: "1.0.1",
			expectedOutput:   `- Fixed a bug.`,
		},
		{
			name:             "extract version with no content",
			versionToExtract: "1.0.0",
			expectErr:        true,
			errContains:      "no content found for version \"1.0.0\"",
		},
		{
			name:             "extract non-existent version",
			versionToExtract: "9.9.9",
			expectErr:        true,
			errContains:      "version \"9.9.9\" not found",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			tempDir := t.TempDir()
			changelogPath := filepath.Join(tempDir, "CHANGELOG.md")

			err := os.WriteFile(changelogPath, []byte(changelogContent), 0o644)
			if err != nil {
				t.Fatalf("Failed to write initial changelog file: %v", err)
			}

			oldStdout := os.Stdout
			r, w, _ := os.Pipe()
			os.Stdout = w

			extractErr := Extract(changelogPath, tc.versionToExtract)

			w.Close()
			os.Stdout = oldStdout

			var capturedOutput bytes.Buffer
			_, _ = io.Copy(&capturedOutput, r)

			if tc.expectErr {
				if extractErr == nil {
					t.Fatal("Expected an error, but got nil")
				}
				if !strings.Contains(extractErr.Error(), tc.errContains) {
					t.Errorf("Expected error to contain %q, but got %q", tc.errContains, extractErr.Error())
				}
				return
			}

			if extractErr != nil {
				t.Fatalf("Did not expect an error, but got: %v", extractErr)
			}

			if strings.TrimSpace(capturedOutput.String()) != strings.TrimSpace(tc.expectedOutput) {
				t.Errorf("Captured output mismatch.\nExpected:\n%s\n\nGot:\n%s", tc.expectedOutput, capturedOutput.String())
			}
		})
	}
}
