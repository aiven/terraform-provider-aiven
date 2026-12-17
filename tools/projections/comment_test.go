package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func commentArchive(t *testing.T, data []byte) *bytes.Buffer {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	f, err := z.Create("terraform-scripts.md")
	require.NoError(t, err)
	_, err = f.Write([]byte("### Untrusted job summary @someone"))
	require.NoError(t, err)
	f, err = z.Create("terraform-review.json")
	require.NoError(t, err)
	_, err = f.Write(data)
	require.NoError(t, err)
	require.NoError(t, z.Close())
	return &b
}

func TestReviewComment(t *testing.T) {
	base, head := strings.Repeat("a", 40), strings.Repeat("b", 40)
	payload := func() reviewData {
		doc, tr := comparisonPair(t, failedEdit, completedEdit)
		return reviewData{Version: 1, Base: base, Head: head, Summary: doc.report([]trace{tr}).Summary}
	}
	encode := func(d reviewData) []byte {
		b, err := json.Marshal(d)
		require.NoError(t, err)
		return b
	}
	t.Run("renders the finding and both links from data alone", func(t *testing.T) {
		raw := encode(payload())
		for _, omit := range []string{"private-", "arbitrary diagnostic", "https:", "now succeeds", "fingerprint"} {
			require.NotContains(t, string(raw), omit)
		}
		var out strings.Builder
		require.NoError(t, renderComment(commentArchive(t, raw), &out, base, head))
		md := out.String()
		require.Contains(t, md, "### Edit the address")
		require.Contains(t, md, "Apply now succeeds in the local test")
		require.Contains(t, md, "Both plans show update")
		require.Contains(t, md, "PUT Edit · 0 → 1")
		require.Contains(t, md, "| PUT Edit | 0 → 1 | 0 → 1 |")
		require.Contains(t, md, "**New in the state diff** · address")
		require.Contains(t, md, "/blob/"+base+"/"+scriptPath+"?plain=1#L")
		require.Contains(t, md, "/blob/"+head+"/"+scriptPath+"?plain=1#L")
		require.NotContains(t, md, "Untrusted")
		require.NotContains(t, md, "@someone")
	})
	t.Run("only additions have no baseline", func(t *testing.T) {
		doc, tr := comparisonPair(t, "", completedEdit)
		d := payload()
		d.Summary = doc.report([]trace{tr}).Summary
		var out strings.Builder
		require.NoError(t, renderComment(commentArchive(t, encode(d)), &out, base, head))
		require.Contains(t, out.String(), "**New coverage** · 2 new steps")
		require.NotContains(t, out.String(), "0 →")
	})
	t.Run("without matching runs the comment only describes expectations", func(t *testing.T) {
		doc, _ := comparisonPair(t, failedEdit, completedEdit)
		d := payload()
		d.Summary = doc.report(nil).Summary
		d.Summary.Highlights[0].Fields = []string{"config.0.retention_ms"}
		var out strings.Builder
		require.NoError(t, renderComment(commentArchive(t, encode(d)), &out, base, head))
		require.Contains(t, out.String(), "expects terraform apply to succeed")
		require.Contains(t, out.String(), "config.0.retention_ms")
		require.Contains(t, out.String(), "Expectations only")
		require.NotContains(t, out.String(), "now succeeds")
	})
	t.Run("a request with no baseline is not a new request", func(t *testing.T) {
		doc, tr := comparisonPair(t, completedEdit, completedEdit)
		tr.Before = nil
		tr.Steps[1].Groups[1].Operation = "ExtraWrite"
		d := payload()
		d.Summary = doc.report([]trace{tr}).Summary
		var out strings.Builder
		require.NoError(t, renderComment(commentArchive(t, encode(d)), &out, base, head))
		require.Contains(t, out.String(), "Current run")
		require.Contains(t, out.String(), "PUT ExtraWrite")
		require.NotContains(t, out.String(), "New request")
	})
	t.Run("no findings emits no commentary", func(t *testing.T) {
		d := payload()
		d.Summary = nil
		var out strings.Builder
		require.NoError(t, renderComment(commentArchive(t, encode(d)), &out, base, head))
		require.Empty(t, out.String())
	})
	t.Run("caps the number of visible steps", func(t *testing.T) {
		d := payload()
		for range 4 {
			d.Summary.Highlights = append(d.Summary.Highlights, d.Summary.Highlights[0])
		}
		var out strings.Builder
		require.NoError(t, renderComment(commentArchive(t, encode(d)), &out, base, head))
		require.Equal(t, 3, strings.Count(out.String(), "### Edit the address"))
		require.Contains(t, out.String(), "2 other steps")
	})
	for name, modify := range map[string]func(*reviewData){
		"stale base":        func(d *reviewData) { d.Base = head },
		"stale head":        func(d *reviewData) { d.Head = base },
		"unknown format":    func(d *reviewData) { d.Version++ },
		"negative count":    func(d *reviewData) { d.Summary.Matched = -1 },
		"invalid script":    func(d *reviewData) { d.Summary.Highlights[0].Script = "internal/plugin/../testdata/other.md" },
		"invalid title":     func(d *reviewData) { d.Summary.Highlights[0].Title = "@someone\n[link](https://example.com)" },
		"invalid field":     func(d *reviewData) { d.Summary.Highlights[0].Fields = []string{"</details>"} },
		"invalid action":    func(d *reviewData) { d.Summary.Highlights[0].NewPlan[""] = "run this" },
		"invalid method":    func(d *reviewData) { d.Summary.Requests[0].Call.Method = "OTHER" },
		"invalid operation": func(d *reviewData) { d.Summary.Highlights[0].Requests[0].Call.Operation = "See https://example.com" },
	} {
		t.Run(name, func(t *testing.T) {
			d := payload()
			modify(&d)
			var out strings.Builder
			require.Error(t, renderComment(commentArchive(t, encode(d)), &out, base, head))
			require.Empty(t, out.String())
		})
	}
	t.Run("malformed or oversized data produces no partial comment", func(t *testing.T) {
		raw := encode(payload())
		withURL := bytes.Replace(raw, []byte(`"Title":`), []byte(`"After":"https://example.com","Title":`), 1)
		for _, b := range [][]byte{[]byte("{"), withURL, append(bytes.Clone(raw), '0'), append(raw, bytes.Repeat([]byte(" "), 1<<17)...)} {
			var out strings.Builder
			require.Error(t, renderComment(commentArchive(t, b), &out, base, head))
			require.Empty(t, out.String())
		}
	})
}
