# Reviewing Terraform scripts

Run these commands from the repository root with Task, Go and the [Projections CLI](https://github.com/githubnext/projections/blob/main/docs/setup/install.md). Use the version pinned in the `Install Projections` step of [Unit Tests](../workflows/unit-tests.yml). The [Go tool](../../tools/projections) uses [embedded templates](../../tools/projections/templates) for Markdown tables and [Mermaid diagrams](https://docs.github.com/en/get-started/writing-on-github/working-with-advanced-formatting/creating-diagrams). Local Markdown and standalone HTML reports require no browser.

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

The `terraform-flow` graph shows the order of steps and the commands they run. Editing an expected IP alone leaves this graph unchanged. The raw projections identify steps by script path, title and occurrence. Renumbering keeps these IDs. The review can also recognize an unambiguous heading edit.

## Include observed requests

Request traces come from successful `Test…TerraformScript…` tests that call [`script.RunUnit`](../../CONTRIBUTING.md#script-tests). If no such tests run, the review still shows the recorded expectations and omits the HTTP report.

Use a fresh directory per run. Both tasks resolve relative `SCRIPT_TRACE_DIR` paths from the repository root. Set `SCRIPT_HTML_DIR` to save interactive views alongside the Markdown. To preview the same pages as CI, also set `SCRIPT_PR_ARTIFACT=1` on `task review-scripts`. Projections uses Chrome or Chromium when available to embed light and dark previews. Local commands never publish the files.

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

The report pairs steps within a script by title and occurrence. A renamed step can still match at the same position if the entire sequence of commands and resolved configurations is identical. Both titles and the renamed step's inputs must be unique. Steps that move between scripts stay unmatched.

The report matches groups of consecutive requests by method, operation and occurrence within the step. The Markdown table shows changed sequences. Mermaid shows the head run. Poll counts can vary, so a different trace alone never fails a test.

Use fresh directories for each comparison. A skipped or failed local test can leave a short status marker instead of a request trace. The report distinguishes these cases from a missing trace and a successful run with zero requests. `SCRIPT_UPDATE=1` does not collect traces. Only a live acceptance test can establish cloud behavior.

| HTML file | Contents |
| --- | --- |
| `terraform-plans.html` | Changes in the expectations recorded in Markdown, including plan actions, diagnostics and writes. This comparison does not execute two provider versions. |
| `terraform-requests.html` | The request graph compares steps with matching inputs. If no pair is available it shows the head traces alone. Omitted when there are no head traces. The full Markdown also includes sequences for new steps. |

## Read the review summary

The [summary](../../tools/projections/summary.go) in the PR comment, job summary and Markdown report highlights changes to plans, command outcomes, recorded writes and fields in the state diff. The comment shows up to three highlights, prioritizing observed outcomes. Follow **Base** and **This PR** beside a title to inspect the step in both revisions.

| Local test | Base | This PR |
| :--- | :---: | :---: |
| Apply | Failed | **Succeeded** |
| Next plan, same config | Update | **No changes** |
| PUT ConnectionUpdate | 0 | **1** `+1` |
| POST ConnectionApproval | 0 | 0 |

Bold marks a changed result in either direction. A signed number gives the change in attempts since **Base**. For example, a drop from three attempts to one reads **1** `−2` in **This PR**. A failed Terraform command can be the expected outcome of a passing test.

To show whether an edit still needs to be applied, follow the apply step with a plain `terraform plan` and the same explicit HCL on both revisions. When both local scripts pass, the initial plans agree on a single resource and the apply outcome changes, the summary can show the subsequent plan in the same finding. An empty plan only covers this configuration and fixture.

Two matching local runs can reveal an extra write attempt even when the recorded result stayed the same. The summary checks each trace against the titles, commands and line numbers in its own revision. It compares attempts until the first unmatched step, different input or unresolved configuration. Later recorded expectations remain comparable. With only a head trace, an attempt without a matching recorded write is an observation about that run alone.

The review uses the runner's rules for diffs and inherited configuration, before variable expansion. For example, an implicit `terraform plan` after a failed apply can inherit an older configuration than the same command after a successful apply. **Next plan, same config** requires an explicit HCL block that repeats the intended configuration.

The first table highlights writes that appeared, disappeared or took more attempts. For a single matched finding, two zeroes mean neither run made that write in this step, but the operation occurred on another matched step for the same resource type.

Expand **API attempts** to see reads, fewer repeats and other calls for the highlighted step, followed by totals across all matched steps. A state change stays visible when it is the only finding. **New steps only** has no baseline. An attempt can be a retry or a request for a different object. Traces omit target IDs and response codes, and each revision supplies its own local API.

**New test steps** can show two new local apply steps that plan the same action on the same resource but expect different outcomes. They must be consecutive, except for one plain `terraform plan` after a successful apply. That plan must use the same configuration, show no changes and have a complete trace with no write attempts. It still counts toward the total. Follow the titles to inspect the configurations.

The summary works across resources without annotations. Keep checks that depend on the target, payload or service state in the test. Changes to Go code alone cannot establish a change in behavior without comparable script runs.

## View example infrastructure locally

Run the `terraform-examples` projection separately to see resource dependencies in the [Azure Private Link and Kafka schema examples](terraform-examples/projection.json). It reads the HCL without applying it.

```bash
out=$(mktemp -d)
projections show -p terraform-examples --html "$out/terraform-examples.html"
```

## Compare a resource locally

Use `review-resource` for two **trusted commits** that contain the same resource. It runs build tasks and local Terraform tests from both revisions, starting at their merge base. Run it from the checkout containing the review tool. Uncommitted provider changes are excluded.

```bash
task review-resource -- BASE_REF HEAD_REF \
  aiven_azure_privatelink_connection_approval \
  internal/plugin/service/azureprivatelinkconnectionapproval
```

In addition to the tools above, install the Terraform CLI and put `terraform-ls` on PATH or set `TERRAFORM_LS` to its executable. The probes use local provider mirrors. The command prints the path to `review.html`. The same directory contains `review.md`, the report rows in `review.json` and the existing Projections viewers. Set `REVIEW_DIR` to an existing directory to keep the reports there. Nothing is posted to GitHub.

| What the reviewer sees | Evidence and limits |
| --- | --- |
| Terraform behavior | Plans, expected errors and recorded top-level fields on matching script steps. Matching requires the same commands and resolved configurations from the beginning of each script. Each checkout supplies its own fixtures. |
| API writes | HTTP attempts paired with the top-level JSON field names and types in successful writes recorded by the tests. Different recorded contents are flagged without printing values. Traces alone cannot establish the target, body or outcome of a failed attempt. |
| Documentation and examples | Changes to the opening paragraph and highlighted instructions, direct HCL references, the executable CLI import and identity keys. The tool checks a single target block in `resource.tf` and the published example. Generated documentation can add references to other resources. The tool checks those against the compiled Aiven schema without provisioning the example. |
| Editor | Actual completions in an empty resource block, compared with top-level provider attributes. A separate `terraform validate` probe checks changed input names with unknown values. Nested field changes come from the compiled schema only. Validation cannot prove that a particular value will pass planning. |

`OK` means no check flagged a change. `Review` highlights a difference that needs judgment, including expected improvements. `Not OK` identifies a failed consistency check. Unavailable evidence is marked `Unverified` and prevents an `OK` verdict. These labels are advisory. A failed build or test stops the command.

## GitHub Actions

### Schema & docs

The [inventory](../../tools/projections/trace-scope.sh) selects resource names from changes to `definitions/aiven_*.yml`, `docs/resources/*.md` and `examples/resources/aiven_*/`. This check runs even when a PR has no Markdown tests. Changes confined to shared code or shared definitions need a targeted local comparison.

Unit Tests builds the merge base and PR head once each and loads their schemas through isolated Terraform filesystem mirrors. The probes run with an empty home directory and no cloud credentials. The editor check uses terraform-ls 0.39.1. If it is unavailable, the schema comparison still runs and marks completions as unverified. A resource missing on one side appears as added or removed.

Open **Schema & docs** to see schema flags, changed suggestions, validation results, example references and import checks. The schema check includes nested block modes and item limits. For a single resource the summary explains verified changes to suggestions and fixes to direct Aiven attribute references. When suggestions stay the same it lists fields with schema or help changes. Each source link uses the corresponding revision. A row about changed help links to the documented argument because the editor can render it differently. Follow those links for the wording and exact HCL.

### Scripts and publication

For PRs changing scripts, their packages, the runner, the script projections or either review workflow, [Unit Tests](../workflows/unit-tests.yml) downloads the CLI and [verifies it against the signed release](https://cli.github.com/manual/gh_release_verify-asset). Only the installation step receives `GH_TOKEN`. Unit tests still run if installation fails.

Before unit tests start, [the inventory](../../tools/projections/trace-scope.sh) looks for Markdown files in affected packages on both revisions. Packages calling `RunUnit` are expected to produce local traces. Other packages contribute recorded expectations only. The merge base runs `task test-script` in its own checkout even when the head removed the script or produced no trace. Missing or incompatible runs are identified in the report. No previous CI artifact is needed.

The job summary keeps request sequences in a collapsed section. When only the order or number of reads changes, the section title shows how many steps differ. The `terraform-scripts` archive contains the full Markdown with Mermaid and the structured inputs for the PR comment.

The comment links directly to the **Actions** reports for signed-in readers for seven days. Projections renders **Plan expectations** and **Local API requests** using `--pr-artifact`. **Schema & docs** uses a Go HTML template with no scripts. Each page is [uploaded separately without a ZIP archive](https://github.blog/changelog/2026-02-26-github-actions-now-supports-uploading-and-downloading-non-zipped-artifacts/). GitHub can also show copies in the PR's **Artifacts** tab when you enable [Pull request artifacts](https://docs.github.com/en/pull-requests/reference/pull-request-artifacts) in Feature preview.

Once installed on the default branch, [Terraform script review](../workflows/terraform-script-review.yml) maintains one comment per same-repository PR after Unit Tests finishes. A run with no findings keeps the details in Actions. If a previous comment exists, it is updated to retire stale findings. To publish manually, run the workflow on the PR branch and enter the completed Unit Tests run ID for that commit.

A read-only job runs the [comment renderer](../../tools/projections/comment.go) from the workflow revision. It reads only the bounded JSON entries from the archive, checks each comparison's merge base and PR head against GitHub and builds the Markdown locally. The script and schema comparisons can each produce a comment on their own. The download step keeps its token separate from the renderer.

The job with write access rechecks the PR and run attempt. For a verified comparison it forwards each standalone page up to 16 MiB to the [PR artifacts API](https://docs.github.com/en/rest/pulls/artifacts), using a fixed name and the reviewed head SHA. It never checks out code, extracts archives or runs the HTML. If verification or publication fails, the comment still links to the available Actions reports.

### What becomes public

Treat filenames, headings, resource addresses, field names, variable names and API operation names as public. Use plain step titles and synthetic identifiers in all fixtures. Check the original Markdown and examples before committing. Anyone with repository access can read the source behind a report link.

The reports summarize errors without including the diagnostic, compare request contents without printing values and omit the original help text. State changes keep indexed field paths such as `config.0.headers` and omit trailing map keys. The local HTTP trace contains step metadata, request methods and operation names. The script runner keeps raw diffs and patches out of GitHub Actions logs. Run the tests locally to inspect a failure.

Treat all reports from a PR as untrusted input. The [`workflow_run` publisher](https://docs.github.com/en/actions/reference/security/secure-use) uses code on the default branch. For manual publication, choose only a trusted PR branch because `workflow_dispatch` runs the workflow from that branch.

## Check the projections

Set `PROJECTIONS_BIN` to include the check that both PR viewers identify the correct base and head commits, even without browser previews.

```bash
PROJECTIONS_BIN="$(command -v projections)" task test-unit
projections check --trust
```
