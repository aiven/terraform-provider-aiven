# Welcome!

Contributions are very welcome on terraform-provider-aiven. When contributing please keep this in mind:

- Open an issue to discuss new bigger features.
- Write code consistent with the project style and make sure the tests are passing.
- Stay in touch with us if we have follow up questions or requests for further changes.

## Development

### Local environment

[Go](https://go.dev/doc/install) >=1.25 \
[Terraform](https://learn.hashicorp.com/tutorials/terraform/install-cli) >=1.2 \
[Task](https://taskfile.dev/#/installation) >=3.20.0

#### Alternative command to build/test inside a container

In case you would like to avoid Go dependency on your local machine or CI, you can use the following build command:

```bash
podman run -v .:/terraform-provider-aiven:z --workdir /terraform-provider-aiven golang:latest <command>
```

> _**N.B.** You need to be in the root of terraform-provider-aiven repository and replace the _&lt;command&gt;_ placeholder with your desired task command, e.g. `task ci:docs`._

### Tests

Run the tests with the command below:

```bash
task test
```

Acceptance tests interact with the real Aiven API and require an API token and existing project and organization on Aiven to create resources in. A non-default API URL can be used by setting the `AIVEN_WEB_URL` environment variable to e.g. `https://your.custom.api:443`.

Run the acceptance tests with the commands below:

```bash
export AIVEN_TOKEN="your-token"
export AIVEN_PROJECT_NAME="your-project-name"
export AIVEN_ORGANIZATION_NAME="your-existing-org-name"
export AIVEN_ORGANIZATION_ID="your-existing-org-id"
export AIVEN_ACCOUNT_NAME="$AIVEN_ORGANIZATION_NAME"
# an existing billing group in the organization, assigned to test projects
export AIVEN_BILLING_GROUP_ID="your-billing-group-id"

# run all acceptance tests
task test-acc

# or run a specific acceptance test
task test-acc -- -run=TestAccAivenOrganizationUserDataSource_using_email
```

> _**N.B.** Acceptance tests create real resources, and often cost money to run._

For information about writing acceptance tests, see the main [Terraform contributing guide](https://www.terraform.io/docs/extend/testing/acceptance-tests/index.html).

#### Script tests

Some acceptance tests are scripts: `testdata/*.md` files next to the resource, e.g. `internal/plugin/service/kafkatopic/testdata`. Each step is a `## N. Title` section with a `terraform` command, its config, and the plan, API writes and state it must print. The [`script` package doc](internal/acctest/script/script.go) describes the format.

The outputs are recorded, not written by hand. Draft the steps with their commands and configs only, with any step numbers, then record: it writes the outputs, the step numbers and the contents. Review the outputs in the diff: they are what the test asserts. Only the `error:` lines are written by hand, `plan: no changes` for a plan you expect to be empty, and `<set>` in place of a value the API picks, which matches any non-empty text. An `error:` line is a substring of the error's own message, not of the config Terraform prints with it.

Live scripts record only the current provider's Plugin Framework writes. An SDK resource's writes, e.g. a service's, and a `-provider=VERSION` step's don't show, so a missing `api:` line doesn't prove that nothing was written. Reads aren't recorded: they vary between runs. The package doc's design decisions give the reasons.

```bash
# record the outputs
SCRIPT_UPDATE=1 PKG_PATH=internal/plugin/service/kafkatopic task test-acc -- -run TestAccAivenKafkaTopic

# record one script
SCRIPT_UPDATE=1 PKG_PATH=internal/plugin/service/kafkatopic task test-acc -- -run 'TestAccAivenKafkaTopic/lifecycle$'

# compare against them
PKG_PATH=internal/plugin/service/kafkatopic task test-acc -- -run TestAccAivenKafkaTopic
```

Scripts are public. Sensitive values print as `<sensitive>` only when the schema marks them, so search the recorded scripts for credentials, your token and project name, and real hosts before pushing: the [tf-script-tests](tools/agents/skills/tf-script-tests/SKILL.md#before-pushing-no-sensitive-data) skill has the commands.

`tools/scripts/test-scripts.sh` runs a package's scripts in parallel, one process per script, for scripts that create their own services, e.g. `tools/scripts/test-scripts.sh -update internal/plugin/service/grafana`. Its header describes the options.

When the outputs differ, GitHub Actions annotates the affected step and line. Run the test locally for the diagnostic, changed lines and patch that `SCRIPT_UPDATE=1` would apply. Check the patch for sensitive values before saving or sharing it. `task test-unit` checks the format of every script without the API.

For local Terraform tests, use `script.RunUnit` in a test named `Test…TerraformScript...`. Set `UnitOptions.ProviderFactories` to `script.FrameworkFactories` and `UnitOptions.API` to an in-memory HTTP handler. Use `script.NoAPICalls(t)` when the test must fail on any API request. Local scripts reject `api` commands and `-provider=VERSION` because both bypass the injected transport.

To record SDKv2 behavior before a migration, supply a factory that configures the SDK resource with `script.SDKClient(t, transport, operations)`. Map each fixture route (`METHOD /path`) to the generated client's operation name. Both clients then record accepted writes in Markdown. Keep the script path, step titles, HCL and local API the same across the migration to compare both runs.

```bash
task test-script
```

If a step sets environment variables or the factory uses `script.SDKClient`, avoid `t.Parallel` in the test and its parent tests. Both paths call `t.Setenv`, which Go disallows in parallel tests.

Use the live runner for `aiven_kafka_topic` scripts for now. The [topic repository](internal/plugin/kafkatopicrepository/repository.go) reuses the first client in the process, so a later `RunUnit` test can send requests to an earlier test's handler.

These tests also run in `task test-unit`. Use `SCRIPT_UPDATE=1` to record local script outputs. With Projections installed, `task review-scripts > review.md` compares script expectations with `HEAD` using Markdown tables and Mermaid diagrams. See [Reviewing Terraform scripts](.github/projections/README.md) for the interactive PR reports and how to include HTTP requests from local tests.

#### Testing examples

Run example tests with the following commands:

```bash
export AIVEN_TOKEN="your-token"
export AIVEN_PROJECT_NAME="your-project-name"

task test-examples
```

### Linting and formatting

Before pushing your changes, run the following commands to ensure code quality:

```bash
task lint
task fmt
```

### Using a dev build

To test local changes during development, you can create and use a development build of the provider.

1. Build the provider and show the installation path by running:

```bash
task build-dev
task: [build-dev] mkdir -p /Users/<USERNAME>/.terraform.d/plugins/registry.terraform.io/aiven-dev/aiven/0.0.0+dev/darwin_arm64
```

2. Create the `~/.terraformrc` file with the path using the output from the previous step:

```hcl
provider_installation {
  dev_overrides {
    "registry.terraform.io/aiven-dev/aiven" = "/Users/<USERNAME>/.terraform.d/plugins/registry.terraform.io/aiven-dev/aiven/0.0.0+dev/darwin_arm64/"
  }

  direct {}
}
```

3. Update your Terraform configuration to use the development provider by changing the source to `aiven-dev/aiven`:

```hcl
terraform {
  required_providers {
    aiven = {
      source = "aiven-dev/aiven"
    }
  }
}

resource "aiven_pg" "example" {
  // ...
}
```

4. To test your changes directly, run the following command. You can skip the `terraform init` step.

```bash
terraform plan
```

After making code changes, rebuild by running `task build-dev`.

For more information, see [Development Overrides for Provider Developers](https://developer.hashicorp.com/terraform/cli/config/config-file#development-overrides-for-provider-developers).


### Using a custom Aiven API endpoint

To use a custom Aiven API endpoint, set the `AIVEN_WEB_URL` environment variable:

```bash
export AIVEN_WEB_URL="your-custom-url"
```

### Debugging

To start debugging the provider we use the `dlv debug` command and pass the `-debug` flag to the compiled binary:

```bash
dlv debug -- -debug
Type 'help' for list of commands.
(dlv)
```

Next, we set a breakpoint at a function that we want to look into and continue to start the plugin:

```log
(dlv) break resourceServiceCreate
Breakpoint 1 set at 0x129667b for github.com/aiven/terraform-provider-aiven/aiven.resourceServiceCreate() ./aiven/resource_service.go:806
(dlv) c
{"@level":"debug","@message":"plugin address","@timestamp":"2021-10-12T16:36:45.528158+02:00","address":"/tmp/plugin252726151","network":"unix"}
Provider started, to attach Terraform set the TF_REATTACH_PROVIDERS env var:
    TF_REATTACH_PROVIDERS='{"registry.terraform.io/aiven/aiven":{"Protocol":"grpc","ProtocolVersion":5,"Pid":3153652,"Test":true,"Addr":{"Network":"unix","String":"/tmp/plugin252726151"}}}'
```

Next, in a different terminal session we start terraform using the `TF_REATTACH_PROVIDERS` environment variable and run some commands:

```bash
export TF_REATTACH_PROVIDERS='{"registry.terraform.io/aiven/aiven":{"Protocol":"grpc","ProtocolVersion":5,"Pid":3153652,"Test":true,"Addr":{"Network":"unix","String":"/tmp/plugin252726151"}}}'
terraform init -upgrade
terraform plan
terraform apply -parallelism=1
```

Now we can see that the debugged process did hit the breakpoint we specified earlier:

```log
> github.com/aiven/terraform-provider-aiven/aiven.resourceServiceCreate() ./aiven/resource_service.go:806 (hits goroutine(326):1 total:1) (PC: 0x129667b)
   801:			return resourceServiceCreate(ctx, d, m)
   802:		}
   803:
   804:	}
   805:
=> 806:	func resourceServiceCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
   807:		client := m.(*aiven.Client)
   808:		serviceType := d.Get("service_type").(string)
   809:		userConfig := ConvertTerraformUserConfigToAPICompatibleFormat("service", serviceType, true, d)
   810:		vpcID := d.Get("project_vpc_id").(string)
   811:		var apiServiceIntegrations []aiven.NewServiceIntegration
```

## Opening a PR

- Commit messages should describe the changes, not the filenames. Win our admiration by following the [excellent advice from Chris Beams](https://chris.beams.io/posts/git-commit/) when composing commit messages.
- Choose a meaningful title for your pull request.
- The pull request description should focus on what changed and why.
- Check that the tests pass (and add test coverage for your changes if appropriate).

### Commit Messages

This project adheres to the [Conventional Commits](https://conventionalcommits.org/en/v1.0.0/) specification.
Please, make sure that your commit messages follow that specification.

## Changelog

Add the PR's entries to `.changelog/<branch>.md`, named after the branch with `/` replaced by `-`, e.g.
`.changelog/byashimov-NEX-2994-migrate-grafana.md` for `byashimov/NEX-2994/migrate-grafana`. Don't edit
`CHANGELOG.md`: the release moves every `.changelog/*.md` into a new version, in merge order, and deletes them. A PR open
during a release keeps its own file, so its entries go to the next version. The release fails if an entry repeats one
of a released version: delete it from the file, or reword it if the change happened again.

An entry tells users what changes when they upgrade from the latest release. Don't add one for a change to something no
release has yet, e.g. a fix to a field added after the last tag: edit the field's unreleased entry, if needed, so it
describes the final behavior. `git tag --contains <commit>` lists the releases that have a commit.

Use `###` sections in this fixed order: `Action required`, `New`, `Improved`, `Fixed`, `User configurations`. Omit empty
sections. Start each bullet with the subject, not a verb; the section supplies it:

```markdown
### Fixed

- `aiven_kafka_topic`: a topic deleted outside Terraform is removed from the state.
```

The changelog check fails a PR that doesn't add or change its `.changelog/<branch>.md`, or that edits `CHANGELOG.md`, unless
it has the `no changelog` or `release` label, or a `[skip no-changelog]` commit. To fix another PR's entry, edit its file
before the release or `CHANGELOG.md` after it, in a PR labeled `no changelog`.

When a change addresses a GitHub issue, end the bullet with its link, e.g. `([#3082](https://github.com/aiven/terraform-provider-aiven/issues/3082))`.

`Action required` lists anything users must do when upgrading (breaking changes, state upgrades, new required fields), including the exact action.

| Commit type | Section |
|-------------|---------|
| `feat` | `New`, or `Improved` if it alters existing behavior |
| `fix` | `Fixed` |
| `perf` and `refactor` (including [Plugin Framework migrations](https://registry.terraform.io/providers/aiven/aiven/latest/docs/guides/upgrade-guide-v3-to-v4#plugin-framework-migration)) | `Improved`; `Action required` if users must act |
| `!` or `BREAKING CHANGE` | `Action required` |
| `docs`, `test`, `ci`, `build`, `chore`, `style` | None; if no commit in the PR needs an entry, add `[skip no-changelog]` to a commit message (any commit skips the whole PR) |

`task update-schemas` writes `User configurations` and the schema field and enum bullets in `New` and `Improved` to
`.changelog/<branch>.md` for the schema changes from its dependency update. Schema edits made before it runs aren't captured, and `task generate` writes
no entries. Don't change a generated bullet to describe a different schema; if a later schema edit makes one stale, delete it.

Write each bullet on one line. Wrap a long bullet by indenting the continuation lines with two spaces; `task fmt` joins
them into one line. Unindented text that isn't a bullet fails `task fmt`, as does a bullet outside a section or an unknown
section.
