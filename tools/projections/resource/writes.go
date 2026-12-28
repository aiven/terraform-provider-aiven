package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/aiven/terraform-provider-aiven/internal/acctest/script/format"
)

// Use only the recorded 2xx writes for body comparisons. The HTTP trace covers
// attempts (including errors and retries) and deliberately has no bodies.
type body struct {
	fields  string
	digest  [32]byte
	partial bool
}

var (
	fieldName    = regexp.MustCompile(`^[A-Za-z_][A-Za-z_0-9]{0,80}$`)
	multilineKey = regexp.MustCompile(`^  ([a-zA-Z_]\w*)(?:[.[][^:]*)?:$`)
)

func fieldType(v any) string {
	switch x := v.(type) {
	case string:
		if x == "" {
			return "empty string"
		}
		if strings.HasPrefix(x, "<masked-") || x == "(sensitive value)" {
			return "masked"
		}
		return "string"
	case bool:
		return "boolean"
	case float64:
		return "number"
	case []any:
		return "list"
	case map[string]any:
		return "object"
	default:
		return "null"
	}
}

func describeBody(inline string, lines []string) body {
	fields := map[string]string{}
	var multiline []string
	for i, line := range lines {
		if multilineKey.MatchString(line) {
			if inline == "" {
				inline = strings.Join(lines[:i], "\n")
			}
			multiline = lines[i:]
			break
		}
	}
	if inline == "" && len(multiline) == 0 {
		inline = strings.Join(lines, "\n")
	}
	if inline == "" {
		return body{fields: "no body"}
	}
	var obj map[string]any
	if json.Unmarshal([]byte(inline), &obj) != nil || obj == nil {
		return body{fields: "unparsed body", partial: true}
	}
	for name, value := range obj {
		if !fieldName.MatchString(name) {
			return body{fields: "unrecognized key", partial: true}
		}
		fields[name] = fieldType(value)
	}
	for _, line := range multiline {
		if k := multilineKey.FindStringSubmatch(line); k != nil {
			fields[k[1]] = "multiline"
		}
	}
	parts := make([]string, 0, len(fields))
	for _, k := range slices.Sorted(maps.Keys(fields)) {
		parts = append(parts, k+" · "+fields[k])
	}
	if len(parts) == 0 {
		parts = append(parts, "empty object")
	}
	// Compare values in memory. Do not retain, print or serialize their hashes.
	normalized, _ := json.Marshal(obj)
	return body{fields: strings.Join(parts, ", "), digest: sha256.Sum256(append(normalized, strings.Join(multiline, "\n")...))}
}

func accepted(lines []string) map[string][]body {
	out := map[string][]body{}
	for i, line := range lines {
		rest, ok := strings.CutPrefix(line, "api: ")
		if !ok {
			continue
		}

		f := strings.SplitN(rest, " ", 4)
		if len(f) < 3 || !fieldName.MatchString(f[0]) || !fieldName.MatchString(f[1]) {
			out["?"] = []body{{partial: true}}
			continue
		}
		inline := ""
		if len(f) == 4 {
			inline = f[3]
		}
		end := i + 1
		for end < len(lines) && strings.HasPrefix(lines[end], "  ") {
			end++
		}
		key := f[1] + " " + f[0]
		out[key] = append(out[key], describeBody(inline, lines[i+1:end]))
	}
	return out
}

func bodies(b []body) string {
	if len(b) == 0 {
		return "no recorded write"
	}
	labels := make([]string, 0, len(b))
	for _, v := range b {
		labels = append(labels, v.fields)
	}
	return strings.Join(slices.Compact(labels), "\n")
}

func attempts(calls []format.Call) map[string]int {
	counts := map[string]int{}
	for _, c := range calls {
		if !c.IsRead() {
			counts[c.Method+" "+c.Operation]++
		}
	}
	return counts
}

func writeSummary(calls []format.Call, labels map[string]string) string {
	var seq []string
	for _, c := range calls {
		if !c.IsRead() {
			seq = append(seq, labels[c.Method+" "+c.Operation])
		}
	}
	var out []string
	for len(seq) > 0 {
		n := 1
		for n < len(seq) && seq[n] == seq[0] {
			n++
		}
		label := seq[0]
		if n > 1 {
			label += " ×" + strconv.Itoa(n)
		}
		out = append(out, label)
		seq = seq[n:]
	}
	return strings.Join(out, " → ")
}

func (p *report) writes(pair stepPair, labels map[string]string, focus bool) {
	left, right := attempts(pair.old.calls), attempts(pair.new.calls)
	x, y := accepted(pair.old.Output), accepted(pair.new.Output)
	for _, op := range keys(x, y) {
		if labels[op] == "" || len(x[op]) > left[op] || len(y[op]) > right[op] {
			p.Writes.add(missing, pair.new.Title, "", "", "Cannot match the recorded writes to HTTP attempts.")
			return
		}
	}
	for _, op := range slices.Sorted(maps.Keys(labels)) {
		a, b := left[op], right[op]
		if a+b == 0 && !focus {
			continue
		}
		old, next := bodies(x[op]), bodies(y[op])
		level, note := same, ""
		switch {
		case slices.ContainsFunc(x[op], partial) || slices.ContainsFunc(y[op], partial):
			level, note = missing, "Body comparison unavailable."
		case b-len(y[op]) > a-len(x[op]):
			level, note = review, "Extra attempt without a recorded 2xx write. Check for a retry or rejection."
		case a == 0 && b > 0:
			level, note = changed, "First attempt in this step."
			if !focus {
				level = review
			}
		case b == 0 && a > 0:
			level, note = review, "No longer attempted."
		case old != next:
			level, note = review, "Recorded fields or types changed."
		case b != a || len(x[op]) != len(y[op]):
			level, note = changed, "Different count."
			if b > a {
				level = review
			}
		case !slices.Equal(x[op], y[op]):
			level, note = review, "Recorded content changed. Field names and types stayed the same."
		}
		if level == same {
			for _, write := range x[op] {
				if write.fields != "no body" {
					p.SameBodies++
				}
			}
		}
		label := func(n int, fields string) string {
			if n == 0 {
				return "0"
			}
			return fmt.Sprintf("%d · %s", n, fields)
		}
		item := p.Writes.add(level, labels[op], label(a, old), label(b, next), pair.new.Title)
		if note != "" {
			item.Note += "\n" + note
		}
		item.Left, item.Right = pair.left, pair.right
	}
}

func partial(b body) bool { return b.partial }

func (p *report) requestTotals(pairs []stepPair, labels map[string]string) {
	// Totals describe matched steps only. An attempt can move between steps
	// without affecting the total, so findings are computed per step above.
	left, right := map[string]int{}, map[string]int{}
	for _, pair := range pairs {
		for k, v := range attempts(pair.old.calls) {
			left[k] += v
		}
		for k, v := range attempts(pair.new.calls) {
			right[k] += v
		}
	}
	for _, k := range keys(left, right) {
		if left[k] != right[k] {
			p.Writes.highlight(fmt.Sprintf("%s %d → %d", labels[k], left[k], right[k]))
		}
	}
	if p.SameBodies == 1 {
		p.Writes.highlight("1 recorded body unchanged")
	}
	if p.SameBodies > 1 {
		p.Writes.highlight(fmt.Sprintf("%d recorded bodies unchanged", p.SameBodies))
	}
	if p.Writes.Summary == "" && len(pairs) > 0 {
		p.Writes.highlight("Same total attempts per operation")
	}
}
