package format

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

// IsRead identifies calls the script recorder always omits from api: lines.
// The topic list and compatibility check use POST for queries.
func (c Call) IsRead() bool {
	return c.Method == "GET" || c.Method == "HEAD" ||
		c.Operation == "ServiceKafkaTopicListV2" || c.Operation == "ServiceSchemaRegistryCompatibility"
}
