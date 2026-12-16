package test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewTest(t *testing.T) {
	t.Parallel()
	testCases := []struct {
		name         string
		path         string
		expectedName string
		expectedType string
	}{
		{
			name:         "standard plugin path",
			path:         filepath.Join(".", "internal", "plugin", "datasource", "kafka"),
			expectedName: "kafka",
			expectedType: "plugin",
		},
		{
			name:         "standard sdkprovider path",
			path:         filepath.Join(".", "internal", "sdkprovider", "service", "vpc"),
			expectedName: "vpc",
			expectedType: "sdk",
		},
		{
			name:         "generic path without prefix",
			path:         filepath.Join(".", "internal", "schema", "util"),
			expectedName: "util",
			expectedType: "generic",
		},
		{
			name:         "deeply nested sdkprovider path",
			path:         filepath.Join(".", "internal", "sdkprovider", "very", "deep", "path"),
			expectedName: "path",
			expectedType: "sdk",
		},
		{
			name:         "root internal path component",
			path:         filepath.Join(".", "internal", "client"),
			expectedName: "client",
			expectedType: "generic",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			test := newTest(tc.path)
			assert.Equal(t, tc.path, test.Path)
			assert.Equal(t, tc.expectedName, test.Name)
			assert.Equal(t, tc.expectedType, test.Type)
		})
	}
}

func TestPathToUniqueName(t *testing.T) {
	t.Parallel()
	testCases := []struct {
		name     string
		root     string
		path     string
		expected string
	}{
		{
			name:     "plugin path",
			root:     filepath.Join(".", "internal"),
			path:     filepath.Join(".", "internal", "plugin", "datasource", "foo"),
			expected: "plugin-datasource-foo",
		},
		{
			name:     "sdkprovider path with name collision potential",
			root:     filepath.Join(".", "internal"),
			path:     filepath.Join(".", "internal", "sdkprovider", "service", "common"),
			expected: "sdk-service-common",
		},
		{
			name:     "plugin path with name collision potential",
			root:     filepath.Join(".", "internal"),
			path:     filepath.Join(".", "internal", "plugin", "service", "common"),
			expected: "plugin-service-common",
		},
		{
			name:     "generic path",
			root:     filepath.Join(".", "internal"),
			path:     filepath.Join(".", "internal", "acme", "client"),
			expected: "acme-client",
		},
		{
			name:     "path with single component under internal",
			root:     filepath.Join(".", "internal"),
			path:     filepath.Join(".", "internal", "foo"),
			expected: "foo",
		},
		{
			name:     "root from different base directory - plugin",
			root:     filepath.Join(".", "src"),
			path:     filepath.Join(".", "src", "plugin", "service", "test"),
			expected: "plugin-service-test",
		},
		{
			name:     "root from different base directory - sdk",
			root:     filepath.Join(".", "lib"),
			path:     filepath.Join(".", "lib", "sdkprovider", "client"),
			expected: "sdk-client",
		},
		{
			name:     "path outside root uses relative path",
			root:     filepath.Join(".", "internal"),
			path:     filepath.Join(".", "outside", "test"),
			expected: "..-outside-test",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			actual := pathToUniqueName(tc.root, tc.path)
			assert.Equal(t, tc.expected, actual)
		})
	}
}

func TestPathToLabel(t *testing.T) {
	t.Parallel()
	root := filepath.Join(".", "internal")
	testCases := []struct {
		name     string
		path     string
		expected string
	}{
		{
			name:     "plugin service under a parent service",
			path:     filepath.Join(root, "plugin", "service", "pg", "user"),
			expected: "pg/user",
		},
		{
			name:     "plugin service sibling with the same base name",
			path:     filepath.Join(root, "plugin", "service", "mysql", "user"),
			expected: "mysql/user",
		},
		{
			name:     "plugin top-level service",
			path:     filepath.Join(root, "plugin", "service", "billinggroup"),
			expected: "billinggroup",
		},
		{
			name:     "plugin nested service with the same base name as a top-level one",
			path:     filepath.Join(root, "plugin", "service", "organization", "billinggroup"),
			expected: "organization/billinggroup",
		},
		{
			name:     "plugin package outside service",
			path:     filepath.Join(root, "plugin", "kafkatopicrepository"),
			expected: "kafkatopicrepository",
		},
		{
			name:     "sdk service",
			path:     filepath.Join(root, "sdkprovider", "service", "kafka"),
			expected: "kafka",
		},
		{
			name:     "sdk package outside service",
			path:     filepath.Join(root, "sdkprovider", "userconfig", "converters"),
			expected: "userconfig/converters",
		},
		{
			name:     "generic package keeps its full relative path",
			path:     filepath.Join(root, "schemautil", "userconfig"),
			expected: "schemautil/userconfig",
		},
		{
			name:     "generic single component",
			path:     filepath.Join(root, "sweep"),
			expected: "sweep",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.expected, pathToLabel(root, tc.path))
		})
	}
}

// TestGenerateMatrixLabelsAreUnique runs against the real ./internal tree: every CI job title
// (label + type) must be unique, otherwise failures are impossible to tell apart in the UI.
func TestGenerateMatrixLabelsAreUnique(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..", "internal")
	matrix, err := GenerateMatrix(root, "", "")
	require.NoError(t, err)

	all := append(append([]Test{}, matrix.Normal...), matrix.Slow...)
	require.NotEmpty(t, all)

	seen := make(map[string]string, len(all))
	for _, test := range all {
		require.NotEmpty(t, test.Label, "label missing for %s", test.Path)
		key := test.Label + " (" + test.Type + ")"
		if prev, dup := seen[key]; dup {
			t.Errorf("duplicate job title %q for %s and %s", key, prev, test.Path)
		}
		seen[key] = test.Path
	}
}

// TestDefaultSlowTestsExist runs against the real ./internal tree: a stale entry would silently send nothing to the slow lane.
func TestDefaultSlowTestsExist(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..", "internal")
	matrix, err := GenerateMatrix(root, strings.Join(DefaultSlowTests, ","), "")
	require.NoError(t, err)

	found := make([]string, 0, len(matrix.Slow))
	for _, test := range matrix.Slow {
		found = append(found, pathToUniqueName(root, test.Path))
	}
	assert.ElementsMatch(t, DefaultSlowTests, found, "every DefaultSlowTests entry must match an existing test package")
}

func TestGenerateMatrix(t *testing.T) {
	t.Parallel()

	tempRoot := t.TempDir()
	internalDir := filepath.Join(tempRoot, "internal")

	testDirs := []string{
		"plugin/service/common",
		"sdkprovider/service/common",
		"sdkprovider/service/kafka",
		"acme/client",
		"plugin/deep/nested/test",
	}

	for _, dir := range testDirs {
		fullDir := filepath.Join(internalDir, dir)
		require.NoError(t, os.MkdirAll(fullDir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(fullDir, "dummy_test.go"), []byte("package dummy"), 0o644))
	}

	// test multiple files in one directory
	multiFileDir := filepath.Join(internalDir, "acme", "client")
	require.NoError(t, os.WriteFile(filepath.Join(multiFileDir, "extra_test.go"), []byte("package dummy"), 0o644))

	// directory with no test files (should be ignored)
	require.NoError(t, os.MkdirAll(filepath.Join(internalDir, "no-tests-here"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(internalDir, "no-tests-here", "code.go"), []byte("package dummy"), 0o644))

	allTests := []string{"plugin-service-common", "sdk-service-common", "sdk-service-kafka", "acme-client", "plugin-deep-nested-test"}

	testCases := []struct {
		name         string
		slowTestsCSV string
		expectedSlow []string
	}{
		{
			name:         "no slow tests",
			slowTestsCSV: "",
			expectedSlow: []string{},
		},
		{
			name:         "one slow test",
			slowTestsCSV: "sdk-service-kafka",
			expectedSlow: []string{"sdk-service-kafka"},
		},
		{
			name:         "slow test with ambiguity (sdk)",
			slowTestsCSV: "sdk-service-common",
			expectedSlow: []string{"sdk-service-common"},
		},
		{
			name:         "slow test with ambiguity (plugin)",
			slowTestsCSV: "plugin-service-common",
			expectedSlow: []string{"plugin-service-common"},
		},
		{
			name:         "multiple slow tests with whitespace",
			slowTestsCSV: "  acme-client, plugin-deep-nested-test  ",
			expectedSlow: []string{"acme-client", "plugin-deep-nested-test"},
		},
		{
			name:         "all tests slow",
			slowTestsCSV: strings.Join(allTests, ","),
			expectedSlow: allTests,
		},
		{
			name:         "non-existent slow test",
			slowTestsCSV: "this-does-not-exist",
			expectedSlow: []string{},
		},
		{
			name:         "empty csv string",
			slowTestsCSV: ", ,",
			expectedSlow: []string{},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			matrix, err := GenerateMatrix(internalDir, tc.slowTestsCSV, "")
			require.NoError(t, err)

			getUniqueNames := func(tests []Test) []string {
				names := make([]string, len(tests))
				for i, test := range tests {
					names[i] = pathToUniqueName(internalDir, test.Path)
				}
				return names
			}

			slowSet := make(map[string]struct{})
			for _, slow := range tc.expectedSlow {
				slowSet[slow] = struct{}{}
			}

			var expectedNormal []string
			for _, test := range allTests {
				if _, isSlow := slowSet[test]; !isSlow {
					expectedNormal = append(expectedNormal, test)
				}
			}

			assert.ElementsMatch(t, tc.expectedSlow, getUniqueNames(matrix.Slow), "mismatch in slow tests")
			assert.ElementsMatch(t, expectedNormal, getUniqueNames(matrix.Normal), "mismatch in normal tests")
		})
	}
}

func TestGenerateMatrixWithFilter(t *testing.T) {
	t.Parallel()

	tempRoot := t.TempDir()
	internalDir := filepath.Join(tempRoot, "internal")

	testDirs := []string{
		"sdkprovider/service/kafka",
		"sdkprovider/service/kafkatopic",
		"sdkprovider/service/kafkaschema",
		"sdkprovider/service/pg",
		"sdkprovider/service/clickhouse",
		"sdkprovider/service/vpc",
		"plugin/service/organization",
		"sdkprovider/service/organization",
		"plugin/service/awsvpcpeeringconnection",
		"plugin/service/awsvpcpeeringconnection/tf",
	}

	for _, dir := range testDirs {
		fullDir := filepath.Join(internalDir, dir)
		require.NoError(t, os.MkdirAll(fullDir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(fullDir, "dummy_test.go"), []byte("package dummy"), 0o644))
	}

	testCases := []struct {
		name          string
		filterCSV     string
		expectedPaths []string
		slowTestsCSV  string
		expectError   bool
	}{
		{
			name:          "no filter returns all tests",
			filterCSV:     "",
			expectedPaths: []string{"kafka", "kafkatopic", "kafkaschema", "pg", "clickhouse", "vpc", "organization", "organization", "awsvpcpeeringconnection", "tf"},
		},
		{
			name:          "filter picks the test packages under a picked one",
			filterCSV:     "awsvpcpeeringconnection",
			expectedPaths: []string{"awsvpcpeeringconnection", "tf"},
		},
		{
			name:          "filter single service - kafka matches multiple",
			filterCSV:     "kafka",
			expectedPaths: []string{"kafka", "kafkatopic", "kafkaschema"},
		},
		{
			name:          "filter single service - pg",
			filterCSV:     "pg",
			expectedPaths: []string{"pg"},
		},
		{
			name:          "filter multiple services comma-separated",
			filterCSV:     "kafka,pg",
			expectedPaths: []string{"kafka", "kafkatopic", "kafkaschema", "pg"},
		},
		{
			name:          "filter multiple services space-separated",
			filterCSV:     "kafka pg",
			expectedPaths: []string{"kafka", "kafkatopic", "kafkaschema", "pg"},
		},
		{
			name:          "filter multiple services mixed separators",
			filterCSV:     "kafka, pg vpc",
			expectedPaths: []string{"kafka", "kafkatopic", "kafkaschema", "pg", "vpc"},
		},
		{
			name:          "filter with whitespace",
			filterCSV:     "  kafka  ,  pg  ",
			expectedPaths: []string{"kafka", "kafkatopic", "kafkaschema", "pg"},
		},
		{
			name:        "filter non-existent service returns error",
			filterCSV:   "nonexistent",
			expectError: true,
		},
		{
			name:          "filter matches organization in both sdk and plugin",
			filterCSV:     "organization",
			expectedPaths: []string{"organization", "organization"},
		},
		{
			name:          "case insensitive matching",
			filterCSV:     "KAFKA",
			expectedPaths: []string{"kafka", "kafkatopic", "kafkaschema"},
		},
		{
			name:          "fuzzy match - typo correction (kafk→kafka)",
			filterCSV:     "kafk",
			expectedPaths: []string{"kafka", "kafkatopic", "kafkaschema"},
		},
		{
			name:          "fuzzy match - typo correction (vcp→vpc)",
			filterCSV:     "vcp",
			expectedPaths: []string{"vpc"},
		},
		{
			name:          "fuzzy match - mixed correct and typo (pg clickhuse)",
			filterCSV:     "pg clickhuse",
			expectedPaths: []string{"pg", "clickhouse"},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			matrix, err := GenerateMatrix(internalDir, tc.slowTestsCSV, tc.filterCSV)

			if tc.expectError {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)

			allTests := make([]Test, 0, len(matrix.Normal)+len(matrix.Slow))
			allTests = append(allTests, matrix.Normal...)
			allTests = append(allTests, matrix.Slow...)
			actualNames := make([]string, len(allTests))

			for i, test := range allTests {
				actualNames[i] = test.Name
			}

			assert.ElementsMatch(t, tc.expectedPaths, actualNames, "mismatch in filtered tests")
		})
	}
}

func TestMatchesAnyService(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		path     string
		filters  []string
		expected bool
	}{
		{
			name:     "exact match",
			path:     "internal/sdkprovider/service/kafka",
			filters:  []string{"kafka"},
			expected: true,
		},
		{
			name:     "prefix match",
			path:     "internal/sdkprovider/service/kafkatopic",
			filters:  []string{"kafka"},
			expected: true,
		},
		{
			name:     "no match - substring but not prefix",
			path:     "internal/schemautil/typeupgrader",
			filters:  []string{"pg"},
			expected: false,
		},
		{
			name:     "match in filters list",
			path:     "internal/sdkprovider/service/pg",
			filters:  []string{"kafka", "pg", "vpc"},
			expected: true,
		},
		{
			name:     "case insensitive",
			path:     "internal/sdkprovider/service/Kafka",
			filters:  []string{"kafka"},
			expected: true,
		},
		{
			name:     "empty filters",
			path:     "internal/sdkprovider/service/kafka",
			filters:  []string{},
			expected: false,
		},
		{
			name:     "filter with whitespace",
			path:     "internal/sdkprovider/service/kafka",
			filters:  []string{"  kafka  "},
			expected: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			actual := matchesAnyService(tc.path, tc.filters)
			assert.Equal(t, tc.expected, actual)
		})
	}
}
