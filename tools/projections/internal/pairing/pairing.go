// Package pairing matches steps within one script for both review reports.
package pairing

// Step describes the inputs to a command, never its expected or observed
// result. Command and Config may be fingerprints. An empty command means
// the input could not be resolved.
type Step struct {
	Title, Command, Config string
}

// Prefix returns the number of comparable steps from the start of the script.
// Side effects of an earlier change can affect every subsequent command.
func Prefix(base, head []Step) int {
	n := 0
	for n < min(len(base), len(head)) && base[n].Command != "" && base[n] == head[n] {
		n++
	}
	if len(base) != len(head) || n == len(base) || base[n].Title == head[n].Title {
		return n
	}

	// A heading edit can preserve a pair only when the entire input sequence
	// matches. Neither reused names nor repeated commands with the same config
	// can distinguish a rename from a move.
	type input struct{ command, config string }
	titles := make(map[string]int)
	inputs := make(map[input]int)
	for i, a := range base {
		b := head[i]
		if a.Command == "" || a.Command != b.Command || a.Config != b.Config {
			return n
		}
		titles[a.Title]++
		titles[b.Title]++
		inputs[input{a.Command, a.Config}]++
	}
	for i, a := range base {
		b := head[i]
		if a.Title != b.Title && (titles[a.Title] != 1 || titles[b.Title] != 1 || inputs[input{a.Command, a.Config}] != 1) {
			return n
		}
	}
	return len(base)
}
