package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/aiven/terraform-provider-aiven/internal/acctest/script/format"
	"github.com/aiven/terraform-provider-aiven/tools/projections/internal/schema"
)

func commentArchive(t *testing.T, data []byte) *bytes.Buffer {
	t.Helper()
	return reviewArchive(t, map[string][]byte{
		"terraform-scripts.md":  []byte("### Untrusted job summary @someone"),
		"terraform-review.json": data,
	})
}

func reviewArchive(t *testing.T, members map[string][]byte) *bytes.Buffer {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, content := range members {
		f, err := z.Create(name)
		require.NoError(t, err)
		_, err = f.Write(content)
		require.NoError(t, err)
	}
	require.NoError(t, z.Close())
	return &b
}

func TestSchemaComment(t *testing.T) {
	t.Parallel()
	base, head := strings.Repeat("a", 40), strings.Repeat("b", 40)
	totals := schema.Summary{Version: 1, Base: base, Head: head, Resources: 1, Docs: 2, Editor: 1, Suggests: []string{"private_endpoint_id"}}
	content, err := json.Marshal(totals)
	require.NoError(t, err)
	files := map[string][]byte{"terraform-schema.json": content}
	var only strings.Builder
	require.NoError(t, renderComment(reviewArchive(t, files), &only, base, head))
	require.Contains(t, only.String(), "Schema & docs")
	require.Contains(t, only.String(), "`private_endpoint_id`")
	require.NotContains(t, only.String(), "API attempts")

	t.Run("a nested change with no editor suggestions", func(t *testing.T) {
		s := schema.Summary{Version: 1, Base: base, Head: head, Resources: 1, Editor: 1, Fields: []string{"config.enabled"}}
		require.True(t, s.Valid(base, head))
		require.Contains(t, s.Markdown(), "1 change in schema and editor")
		require.Contains(t, s.Markdown(), "`config.enabled`")
		require.NotContains(t, s.Markdown(), "0 changes")
		s.Fields = []string{"config.` @someone"}
		require.False(t, s.Valid(base, head))
	})

	t.Run("only verified inputs and direct reference fixes replace the counters", func(t *testing.T) {
		s := schema.Summary{
			Version: 1, Base: base, Head: head, Resources: 1, Docs: 1, Editor: 2, Fixed: 2,
			Suggests: []string{"selector"}, NoLongerSuggests: []string{"id"},
			Accepted: []string{"selector"}, Rejected: []string{"id"},
			References: []schema.ReferenceFix{{Resource: "aiven_pg", Before: "name", After: "service_name"}},
		}
		require.True(t, s.Valid(base, head))
		md := s.Markdown()
		require.Contains(t, md, "`selector`")
		require.Contains(t, md, "`id`")
		require.Contains(t, md, "~~`name`~~ → **`service_name`**")
		require.NotContains(t, md, "2 fixed")
		s.Accepted = []string{"other"}
		require.False(t, s.Valid(base, head))
		s.Accepted = nil
		s.References[0].After = "name` @someone"
		require.False(t, s.Valid(base, head))
	})

	doc, tr := comparisonPair(t, failedEdit, completedEdit)
	files["terraform-review.json"], err = json.Marshal(reviewData{Version: 1, Base: base, Head: head, Summary: doc.report([]trace{tr}).Summary})
	require.NoError(t, err)
	files["terraform-scripts.md"] = []byte("Untrusted job summary")
	var both strings.Builder
	require.NoError(t, renderComment(reviewArchive(t, files), &both, base, head))
	require.Contains(t, both.String(), "| Apply | Failed | **Succeeded** |")
	require.Contains(t, both.String(), only.String())
	require.NotContains(t, both.String(), "Untrusted")

	for _, invalid := range [][]byte{
		bytes.Replace(content, []byte(base), []byte(head), 1),
		bytes.Replace(content, []byte("private_endpoint_id"), []byte("@someone"), 1),
		bytes.Replace(content, []byte(`"Docs":2`), []byte(`"Docs":-1`), 1),
		bytes.Replace(content, []byte(`"Docs":2`), []byte(`"Body":"untrusted"`), 1),
	} {
		files["terraform-schema.json"] = invalid
		var out strings.Builder
		require.ErrorIs(t, renderComment(reviewArchive(t, files), &out, base, head), errInvalidReview)
		require.Empty(t, out.String())
	}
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
		for _, omit := range []string{"private-", "arbitrary diagnostic", "https:", "Succeeded", "fingerprint"} {
			require.NotContains(t, string(raw), omit)
		}
		var out strings.Builder
		require.NoError(t, renderComment(commentArchive(t, raw), &out, base, head))
		md := out.String()
		require.Contains(t, md, "### Edit the address")
		require.Contains(t, md, "| Apply | Failed | **Succeeded** |")
		require.Contains(t, md, "Both plans show update")
		require.Contains(t, md, "| PUT Edit | 0 | **1** `+1` |")
		require.Contains(t, md, "| Local test | Base | This PR |")
		require.Contains(t, md, "**New in the state diff** · `address`")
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
		require.Contains(t, out.String(), "| Request | New steps only |")
		require.NotContains(t, out.String(), "| Base |")
		require.NotContains(t, out.String(), "`+")
	})
	t.Run("a new success and an expected error on the same target are separate coverage", func(t *testing.T) {
		success := strings.Replace(setup, "plan: no changes", "plan: ~ update aiven_example.test", 1)
		input := strings.Replace(failedEdit, setup, success, 1)
		doc, tr := comparisonPair(t, "", input+planAfterError)
		d := payload()
		d.Summary = doc.report([]trace{tr}).Summary
		var out strings.Builder
		require.NoError(t, renderComment(commentArchive(t, encode(d)), &out, base, head))
		require.Contains(t, out.String(), "**New test steps** · 2 of 3 shown · This PR only")
		require.Contains(t, out.String(), "[Set up](https://github.com/")
		require.Contains(t, out.String(), "| Update | Succeeded |")
		require.Contains(t, out.String(), "| Update | Expected error |")
		require.NotContains(t, out.String(), "/blob/"+base)
		require.NotContains(t, out.String(), "arbitrary diagnostic")
		require.Nil(t, doc.report(nil).Summary.Coverage)
		d.Summary.Coverage.Success.Title = "@someone"
		out.Reset()
		require.ErrorIs(t, renderComment(commentArchive(t, encode(d)), &out, base, head), errInvalidReview)
		require.Empty(t, out.String())

		doc, tr = comparisonPair(t, "", strings.Replace(input, "aiven_example.test", "aiven_example.other", 1))
		require.Nil(t, doc.report([]trace{tr}).Summary.Coverage)
	})
	t.Run("a renamed apply links to each revision's own source line", func(t *testing.T) {
		doc, tr := comparisonPair(t, failedEdit+planAfterError,
			"Intro\n\n"+strings.Replace(completedEdit+planAfterSuccess, "Edit the address", "Change the IP", 1))
		d := reviewData{Version: 1, Base: base, Head: head, Summary: doc.report([]trace{tr}).Summary}
		var out strings.Builder
		require.NoError(t, renderComment(commentArchive(t, encode(d)), &out, base, head))
		md := out.String()
		require.Contains(t, md, "### Change the IP")
		require.Contains(t, md, "/blob/"+base+"/"+scriptPath+"?plain=1#L15)")
		require.Contains(t, md, "/blob/"+head+"/"+scriptPath+"?plain=1#L17)")
		require.Contains(t, md, "| Next plan, same config | Update | **No changes** |")
		require.NotContains(t, md, "New coverage")
		require.NotContains(t, md, "Unmatched steps")
	})
	t.Run("only a clean drift check can separate two new apply examples", func(t *testing.T) {
		const check = "## 2. Check for drift\n\n```console\n$ terraform plan\n```\n\n```diff output\nplan: no changes\n```\n\n"
		success := strings.Replace(setup, "plan: no changes", "plan: ~ update aiven_example.test", 1)
		fail := strings.Replace(strings.TrimPrefix(failedEdit, setup), "## 2.", "## 3.", 1)
		explicit := strings.Replace(check, "```diff output", "```hcl\nvalue = \"private-config\"\n```\n\n```diff output", 1)
		for _, tc := range []struct {
			name, middle string
			write, pair  bool
		}{
			{"same inherited config", check, false, true},
			{"same explicit config", explicit, false, true},
			{"attempted write", check, true, false},
			{"different config", strings.Replace(explicit, "private-config", "different", 1), false, false},
			{"flags", strings.Replace(check, "terraform plan", "terraform plan -summary", 1), false, false},
			{"drift", strings.Replace(check, "no changes", "~ update aiven_example.test", 1), false, false},
			{"expected error", strings.Replace(check, "no changes", "no changes\nerror: invalid input", 1), false, false},
			{"two checks", check + check, false, false},
		} {
			t.Run(tc.name, func(t *testing.T) {
				doc, tr := comparisonPair(t, "", success+tc.middle+fail)
				if tc.write {
					tr.Steps[1].Groups = append(tr.Steps[1].Groups, requestGroup{
						Call: format.Call{Method: "POST", Operation: "ServiceRefresh"}, Attempts: 1,
					})
				}
				d := reviewData{Version: 1, Base: base, Head: head, Summary: doc.report([]trace{tr}).Summary}
				var out strings.Builder
				require.NoError(t, renderComment(commentArchive(t, encode(d)), &out, base, head))
				require.Equal(t, tc.pair, strings.Contains(out.String(), "**New test steps**"))
				if tc.pair {
					require.Contains(t, out.String(), "2 of 3 shown")
					require.Contains(t, out.String(), "| GET ServiceList | 3 |")
				}
			})
		}
		t.Run("a drift check after a failed apply breaks the pair", func(t *testing.T) {
			rejected := strings.Replace(success, "update aiven_example.test", "update aiven_example.test\nerror: refused", 1)
			accepted := strings.Replace(fail, "error: arbitrary diagnostic\n", "", 1)
			doc, tr := comparisonPair(t, "", rejected+check+accepted)
			require.Nil(t, doc.report([]trace{tr}).Summary.Coverage)
		})
		t.Run("a partial trace cannot establish a read-only plan", func(t *testing.T) {
			doc, tr := comparisonPair(t, "", success+check+fail)
			tr.Steps = tr.Steps[:2]
			require.Nil(t, doc.report([]trace{tr}).Summary.Coverage)
		})
	})
	t.Run("an observed apply and its next plan form one finding", func(t *testing.T) {
		doc, tr := comparisonPair(t, failedEdit+planAfterError, completedEdit+planAfterSuccess)
		d := payload()
		d.Summary = doc.report([]trace{tr}).Summary
		var out strings.Builder
		require.NoError(t, renderComment(commentArchive(t, encode(d)), &out, base, head))
		require.Contains(t, out.String(), "| Next plan, same config | Update | **No changes** |")
		require.Equal(t, 1, strings.Count(out.String(), "### "))
	})
	t.Run("a missing trace cannot imply a write count or a successful apply", func(t *testing.T) {
		doc, tr := comparisonPair(t, failedEdit+planAfterError, completedEdit+planAfterSuccess)
		tr.Steps = tr.Steps[:1]
		d := payload()
		d.Summary = doc.report([]trace{tr}).Summary
		var out strings.Builder
		require.NoError(t, renderComment(commentArchive(t, encode(d)), &out, base, head))
		require.Contains(t, out.String(), "**Incomplete run**")
		require.Contains(t, out.String(), "Request changes are unknown.")
		require.Contains(t, out.String(), "New in the state diff")
		require.NotContains(t, out.String(), "| Base |")
		require.NotContains(t, out.String(), "**Succeeded**")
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
		require.NotContains(t, out.String(), "**Succeeded**")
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
		require.NotContains(t, out.String(), "| Base |")
		require.NotContains(t, out.String(), "`+")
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
	t.Run("a confirmed outcome outranks earlier changes in expectations", func(t *testing.T) {
		doc, tr := comparisonPair(t, failedEdit+planAfterError, completedEdit+planAfterSuccess)
		d := payload()
		d.Summary = doc.report([]trace{tr}).Summary
		h := highlight{Script: scriptPath, Title: "Earlier change", Command: "plan", BeforeLine: 1, AfterLine: 1}
		d.Summary.Highlights = append([]highlight{h, h, h}, d.Summary.Highlights...)
		var out strings.Builder
		require.NoError(t, renderComment(commentArchive(t, encode(d)), &out, base, head))
		require.True(t, strings.HasPrefix(out.String(), "### Edit the address"))
		require.Contains(t, out.String(), "1 other step.")
	})
	for name, modify := range map[string]func(*reviewData){
		"stale base":        func(d *reviewData) { d.Base = head },
		"stale head":        func(d *reviewData) { d.Head = base },
		"unknown format":    func(d *reviewData) { d.Version++ },
		"negative count":    func(d *reviewData) { d.Summary.Matched = -1 },
		"invalid reason":    func(d *reviewData) { d.Summary.Missing = []gap{{File: scriptPath, Head: "@someone"}} },
		"invalid next plan": func(d *reviewData) { d.Summary.Highlights[0].NextAfter = "run this" },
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
