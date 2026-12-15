# Reviewing Terraform scripts

Run these commands from the repository root with Task, Go and the [Projections CLI](https://github.com/githubnext/projections/blob/main/docs/setup/install.md). Use the version pinned in the `Install Projections` step of [Unit Tests](../workflows/unit-tests.yml). The [Go tool](../../tools/projections) uses [embedded templates](../../tools/projections/templates) for Markdown tables and [Mermaid diagrams](https://docs.github.com/en/get-started/writing-on-github/working-with-advanced-formatting/creating-diagrams). It can also generate standalone HTML viewers. Generating reports requires no browser.

## Review a change

Review the [extractor](../../tools/projections/extract.go) and [shared script parser](../../internal/acctest/script/format) before running these commands. The task uses `--trust` to run the working tree's projection on both revisions.

```bash
out=$(mktemp -d)
task review-scripts > "$out/review.md"
echo "$out/review.md"
```

By default this compares `HEAD` with the working tree, including new scripts. For committed PR changes use `task review-scripts BASE=origin/main...HEAD`. Set `PROJECTIONS_BIN` if the executable is outside your PATH.

| Review question | View | Evidence |
| --- | --- | --- |
| Did a plan start replacing a resource, accepting a write or expecting an error? | Before/after table | Changed commands and recorded expectations in `internal/plugin/**/testdata/*.md` |
| Which steps were inserted, removed or reordered? | Mermaid flowchart | Script order on each side, shown only when the sequence changed |
| Did a change introduce another API call or retry? | Before/after request sequences and an interactive graph | Local Terraform runs on the same script at the merge base and PR head |
| Does validation call the API? | Request counts and Mermaid sequence diagram | A successful local Terraform run with tracing enabled |

Markdown and the interactive plan report share the `terraform-tests` comparison. The extractor reads the same steps and commands as the test runner without executing Terraform. When only a value changes, both reports name the affected block, for example `changed diff output`. The review task discards the block hashes before rendering either report. Check the script for exact HCL or state values. The plan counts include helper resources such as `terraform_data`.

The `terraform-flow` graph shows the order of steps and the commands they run. Editing an expected IP alone leaves this graph unchanged. Both projections identify steps by script path and title. Renumbering keeps a step, while renaming shows removal and addition.

## Include observed requests

Request traces come from successful `Test…TerraformScript…` tests that call [`script.RunUnit`](../../CONTRIBUTING.md#script-tests). If no such tests run, the review still shows the recorded expectations and omits the HTTP report.

Use a fresh directory per run. Both tasks resolve relative `SCRIPT_TRACE_DIR` paths from the repository root. Set `SCRIPT_HTML_DIR` to save interactive views alongside the Markdown.

```bash
out=$(mktemp -d)
SCRIPT_TRACE_DIR="$out/traces" task test-script
SCRIPT_TRACE_DIR="$out/traces" SCRIPT_HTML_DIR="$out/html" task review-scripts > "$out/review.md"
echo "$out"
```

The Markdown recorder keeps accepted writes in order within each resource operation. It sorts the operations for stable output and omits reads. The sequence diagram uses the request order recorded by `script.RunUnit` against an in-memory API, including GETs, retries and the final pre-destroy refresh. Only consecutive identical requests are grouped. The [trace format](../../internal/acctest/script/format/trace.go) records step metadata and a `method` and `operation` for each request. It omits URLs, headers and payloads.

To compare two runs, use the same Terraform version and a separate trace directory for each checkout. Run this from the PR head with `BASE` set to the previous branch in the stack or `origin/main`. Review the code in both revisions first.

Comparing requests requires matching local tests and compatible tracing in both revisions. If the base predates `test-script` or lacks tracing, skip the command that writes `$out/before`. The report still compares recorded expectations and shows any requests traced on the head branch. Without head traces, only the expectations remain.

```bash
out=$(mktemp -d)
base=$(git merge-base "$BASE" HEAD)
git worktree add --detach "$out/base" "$base"
SCRIPT_TRACE_DIR="$out/before" task --dir "$out/base" test-script
SCRIPT_TRACE_DIR="$out/after" task test-script
SCRIPT_BASE_TRACE_DIR="$out/before" SCRIPT_TRACE_DIR="$out/after" \
  SCRIPT_SUMMARY="$out/summary.md" SCRIPT_HTML_DIR="$out/html" \
  task review-scripts BASE="$base...HEAD" > "$out/review.md"
git worktree remove "$out/base"
```

The report pairs steps by script path, title and occurrence. It matches groups of consecutive requests by method, operation and occurrence within the step. The Markdown table shows changed sequences. Mermaid shows the head run. Poll counts can vary, so a different trace alone never fails a test.

Skipped, failed and `SCRIPT_UPDATE=1` runs produce no new traces. An observed zero-request run is reported separately from a missing trace. Only a live acceptance test can establish cloud behavior.

| HTML file | Contents |
| --- | --- |
| `terraform-plans.html` | Changes in the expectations recorded in Markdown, including plan actions, diagnostics and writes. This comparison does not execute two provider versions. |
| `terraform-requests.html` | A graph comparing the observed requests when both runs are available. Scripts with only a head trace show that run alone. Omitted when there are no head traces. |

## Read the review summary

The [summary](../../tools/projections/summary.go) in the PR comment, job summary and Markdown report highlights steps where the plan, expected success or error, recorded writes, or fields in the state diff changed. The comment shows up to three highlights. Follow the **Before** and **After** links to inspect a step in both revisions. Changes to values, polling counts and request order are visible in the detailed tables. A passing test can expect a Terraform command to fail.

Two matching local runs can reveal an extra write attempt even when the recorded result stayed the same. The summary checks each trace against its script's step titles, commands and line numbers. It compares attempts only while the order, commands and configuration blocks match from the start of the script through that step. If an earlier input changed, you can still compare the recorded expectations. With only a head trace, an attempt without a matching recorded write is an observation about that run alone.

Expand **API attempts** to separate a behavior change from additional coverage. When one matched step is highlighted, **This step** shows its counts, including operations seen elsewhere. **All matched steps** includes that step. **New steps only** has no baseline. An attempt can be a retry or a request for a different object. Traces omit target IDs and response codes, and each revision supplies its own local API.

The summary works across resources without annotations. Keep checks that depend on the target, payload or service state in the test. Changes to Go code alone cannot establish a change in behavior without comparable script runs.

## View example infrastructure locally

Run the `terraform-examples` projection separately to see resource dependencies in the [Azure Private Link and Kafka schema examples](terraform-examples/projection.json). It reads the HCL without applying it.

```bash
out=$(mktemp -d)
projections show -p terraform-examples --html "$out/terraform-examples.html"
```

## GitHub Actions

For PRs changing scripts, their packages, the runner or the script projections, [Unit Tests](../workflows/unit-tests.yml) downloads the CLI and [verifies it against the signed release](https://cli.github.com/manual/gh_release_verify-asset). Only the installation step receives `GH_TOKEN`. Unit tests still run if installation fails.

The job collects head traces during the existing unit tests. For affected packages with matching scripts, it runs only `task test-script` in a separate checkout of the merge base. If the base run is unavailable, the job still reports head requests and compares the recorded expectations. No previous CI artifact is needed.

The job summary keeps request sequences in a collapsed section. When only the order or number of reads changes, the section title shows how many steps differ. Open the HTML viewers from the run's **Artifacts** section or the PR comment. The `terraform-scripts` archive contains the full Markdown with Mermaid and the structured inputs for the PR comment.

Each HTML file is [uploaded separately without a ZIP archive](https://github.blog/changelog/2026-02-26-github-actions-now-supports-uploading-and-downloading-non-zipped-artifacts/). Sign in to GitHub with read access to open the links in a browser. Reports expire after seven days.

Once installed on the default branch, [Terraform script review](../workflows/terraform-script-review.yml) updates one comment per same-repository PR after Unit Tests finishes. To publish manually, run the workflow on the PR branch and enter the completed Unit Tests run ID for that commit.

A read-only job runs the [comment renderer](../../tools/projections/comment.go) from the workflow revision. It reads only the bounded JSON entry from the archive, checks the merge base and PR head against GitHub and builds the links and Markdown from a fixed template. The test observations still come from the PR. The job with write access rechecks the PR and run attempt, then posts the findings and HTML links. It never checks out code or downloads artifacts. When the summary cannot be verified, the comment still links to available reports.

## Check the projections

```bash
task test-unit
projections check --trust
```
