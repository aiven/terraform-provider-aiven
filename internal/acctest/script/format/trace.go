package format

import (
	"regexp"
	"slices"
)

// TraceStep groups HTTP attempts in request order, including reads and retries.
type TraceStep struct {
	Line    int    `json:"line"`
	Title   string `json:"title"`
	Command Verb   `json:"command"`
	Calls   []Call `json:"calls"`
}

// Call deliberately excludes URLs, headers and bodies.
type Call struct {
	Method    string `json:"method"`
	Operation string `json:"operation"`
}

// Only names belong in the public report. Never fall back to a URL, a
// request line or a diagnostic when the operation cannot be identified.
var (
	title     = regexp.MustCompile(`^[\pL\pN](?:[\pL\pN _,'-]|[.:][0-9]){0,119}$`)
	operation = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]{0,127}$`)
)

func ValidTitle(s string) bool     { return title.MatchString(s) }
func ValidOperation(s string) bool { return operation.MatchString(s) }

func (c Call) Valid() bool {
	switch c.Method {
	case "GET", "HEAD", "POST", "PUT", "PATCH", "DELETE":
		return ValidOperation(c.Operation)
	default:
		return false
	}
}

func (t TraceStep) Valid() bool {
	switch t.Command {
	case Apply, Plan, Import, Destroy:
		return ValidTitle(t.Title) && !slices.ContainsFunc(t.Calls, func(c Call) bool { return !c.Valid() })
	default:
		return false
	}
}

// IsRead identifies calls the script recorder always omits from api: lines.
// The topic list and compatibility check use POST for queries.
func (c Call) IsRead() bool {
	return c.Method == "GET" || c.Method == "HEAD" ||
		c.Operation == "ServiceKafkaTopicListV2" || c.Operation == "ServiceSchemaRegistryCompatibility"
}
