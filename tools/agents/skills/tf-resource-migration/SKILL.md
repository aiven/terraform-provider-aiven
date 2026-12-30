---
name: tf-resource-migration
description: Migrate existing Terraform resources from SDK provider (sdkprovider) to Plugin Framework. Use when converting legacy resources, ensuring state compatibility, or when the user asks to port/migrate existing resources.
allowed-tools: Read, Grep, Glob, Bash, Edit, Write, Agent
---

# Terraform Resource Migration Skill

Migrate existing SDK-based resources to Plugin Framework while maintaining state compatibility and behavior parity.

## Tooling Rule (read first)

Always drive generation, formatting, and linting through Task:

- `task generate` — generates code and runs `task fmt` automatically at the end
- `task fmt` — formats Go, Terraform, and whitespace
- `task lint` — runs all linters

Do NOT use `go run ./generators/...`, `go generate`, `gofmt`, `goimports`, `golangci-lint`, or `make` for these workflows. See `AGENTS.md` and `Taskfile.dist.yml` (run `task --list`) for the full command surface.

## Overview

This skill guides migration of resources from:
- **Source**: `internal/sdkprovider/` (terraform-plugin-sdk/v2)
- **Target**: `internal/plugin/` (terraform-plugin-framework) with YAML-generated code

**Key Challenge**: Preserve exact behavior and state compatibility so users don't experience breaking changes.

**Prerequisites**: This skill builds on **tf-resource-generator**. For YAML syntax, adapter API, modifier patterns, custom view overrides, write-only fields, and all implementation details, see that skill.

## When to Use This Skill

**Use this skill when:**
- Migrating existing `aiven_*` resources from SDK to Plugin Framework
- User says: "migrate", "convert", "port", "move to Plugin Framework"

**Use tf-resource-generator skill when:**
- Creating brand new resources from scratch
- Questions about YAML syntax, adapter API, or implementation patterns

## Migration Workflow

### 1. Analyze the Existing SDK Resource

**Find the SDK resource:**
```bash
# Find resource file
find internal/sdkprovider -name "*resource_*.go" | grep -i "resource_name"

# Find data source file
find internal/sdkprovider -name "*datasource_*.go" | grep -i "resource_name"
```

**Read and document:**
- Schema definition (all fields, types, attributes)
- CRUD functions (Create, Read, Update, Delete)
- Custom logic and transformations
- Schema version (`SchemaVersion`)
- Existing tests (critical for parity)

### 2. Identify API Operations

Check what API operations the SDK resource uses:
```bash
# Search for API client calls in the resource
grep -A 5 "client\." internal/sdkprovider/service/resource_name.go

# IMPORTANT: Also check the data source — it may use a different API operation
grep -A 5 "client\." internal/sdkprovider/service/resource_name_data_source.go
```

Then find corresponding OpenAPI operation IDs. See **tf-resource-generator** for OpenAPI search patterns.

**Determine `clientHandler`**: The `clientHandler` YAML value is the Go package name under `github.com/aiven/go-client-codegen/handler/`. Find it by searching for the operation ID in the client source, at the version pinned in `go.mod`:
```bash
go mod download github.com/aiven/go-client-codegen   # no-op once built; ensures {{.Dir}} is populated
grep -rl "OperationID: \"<OperationID>\"" "$(go list -m -f '{{.Dir}}' github.com/aiven/go-client-codegen)/handler/"
```
A local checkout of `go-client-codegen` next to this repo works as well, and is easier to read than the module cache.
For example, `ServiceFlinkCreateApplication` lives in `handler/flinkapplication/`, so `clientHandler: flinkapplication`.

### 3. Map SDK Schema to YAML

#### SDK Type -> YAML Type

| SDK Type | YAML Type |
|----------|-----------|
| `schema.TypeString` | `type: string` |
| `schema.TypeInt` | `type: integer` |
| `schema.TypeFloat` | `type: number` |
| `schema.TypeBool` | `type: boolean` |
| `schema.TypeList` | `type: arrayOrdered` |
| `schema.TypeSet` | `type: array` (or `arrayOrdered` for performance) |
| `schema.TypeMap` | `additionalProperties: {type: string}` |

#### SDK Attributes -> YAML Attributes

| SDK Attribute | YAML Attribute |
|---------------|----------------|
| `Required: true` | `required: true` |
| `Optional: true` | `optional: true` |
| `Computed: true` | `computed: true` |
| `Sensitive: true` | `sensitive: true` |
| `ForceNew: true` | `forceNew: true` |
| `ConflictsWith: []` | `conflictsWith: []` |
| `ExactlyOneOf: []` | `exactlyOneOf: []` |

#### Nested Blocks

**SDK Set of objects:**
```go
"tags": {
    Type:     schema.TypeSet,
    Elem: &schema.Resource{
        Schema: map[string]*schema.Schema{
            "key":   {Type: schema.TypeString},
            "value": {Type: schema.TypeString},
        },
    },
}
```

**YAML (use arrayOrdered for performance):**
```yaml
schema:
  tags:
    type: arrayOrdered
    items:
      type: object
      properties:
        key:
          type: string
        value:
          type: string
```

#### Read-Only Nested Collections

**Do not reshape a field to fix a diff.** A list stays a list and a set stays a set, which is
what keeps an existing state readable.

Nested collections are the one exception, and the generator decides it: a collection that is
read-only all the way down becomes a **computed nested attribute**, everything else a **block**.
No YAML key asks for this — `Item.RendersAsAttribute` derives it.

The Plugin Framework has no computed blocks: Terraform plans a block from the configuration, so
a value stored for a block the configuration doesn't declare either shows up as a permanent
diff or fails the apply with an inconsistent result. An attribute can be computed, and a
read-only collection gives up nothing by losing the block body — it has no field to write in
it. The two are interchangeable for readers: same `list(object({...}))` in the state, same
expressions (`app.application_versions[0].id`), so no state upgrade is involved.

An `object` stays a one-element collection in both forms, as the SDKv2 state holds it. That is
**due for removal in v5.0.0**, when `current_deployment.0.status` becomes
`current_deployment.status`. Never anticipate it in a migration: it breaks every reader.

**Caveat — this holds only when nothing inside is settable.** An `optional: true` +
`computed: true` collection such as the kafka topic `config` stays a block, because real
configurations write it in block syntax. Marking one nested field `optional: true` is enough to
turn the whole collection back into a block. Data sources keep blocks too: their result is not
planned against a configuration, so a block holding API values causes no diff there.

For an optional+computed block, drop the values the user did not set instead — see
`flattenConfig` in `internal/plugin/service/kafkatopic/topic.go`. `Flatten` writes back only
the keys the response carries, so `delete(dto, name)` leaves whatever prior state holds;
`d.Set(name, nil)` removes it.

Generated example: `application_versions` in
`internal/plugin/service/flinkjarapplication/tf/zz_resource.go`.

### 4. Preserve ID Structure

**CRITICAL**: The ID format MUST stay the same for state compatibility.

**Find the ID format in SDK code:**
```bash
# Look for ResourceData.SetId calls
grep -A 2 "SetId" internal/sdkprovider/service/resource_name.go

# Look for ID builder functions
grep -B 5 "buildResourceID\|parseResourceID" internal/sdkprovider/service/resource_name.go
```

**Common ID patterns:**
- Single field: `project`
- Composite: `project/service_name/database_name`

**Set in YAML:**
```yaml
identityFields: [project, service_name, database_name]
```

### 5. Handle Custom Logic

**Identify in SDK code and map to generator features:**

| SDK Pattern | Generator Feature |
|-------------|------------------|
| `StateUpgraders` | Not ported, keep `SchemaVersion` as `version` in YAML (see [State Compatibility Verification](#8-state-compatibility-verification)) |
| `CustomizeDiff` | `modifyPlan: true` (writes plan values, `d.RequiresReplace` for replacement) — not `readModifier`, which runs inside Read |
| Flatten/Expand functions | `expandModifier: true` / `flattenModifier: true` |
| `DiffSuppressFunc` | No equivalent, see [Diff Suppression Has No Equivalent](#diff-suppression-has-no-equivalent) |
| Post-Create/Update waiter (poll Read until the resource converges) | The default Read after Create and Update when the waiter only waits for the resource to appear; for a target state, `stateAttribute` with `refreshState.desired`/`refreshState.failed`, or `Resource.RefreshStateCheck` when the value is nested (see tf-resource-generator) |
| Multiple API calls in Update | Custom `updateView` via `init()` override |
| Delete waiter (poll until gone/terminal state; conflicts clear as Delete is re-issued) | `deleteState` (see tf-resource-generator); avoid a custom `deleteView` |
| Complex delete (cancel + delete state machine) | Custom `deleteView` via `init()` override |
| Data source looks up by alt key (e.g. name) | A second `read` op with `datasourceLookup: true` + `resultListLookupKeys`; add `resultIDField: <GoField>` when the lookup endpoint differs in shape from the canonical read and should only resolve the id |
| Sensitive field not stored in state | `writeOnly: true` |

For implementation details of each, see **tf-resource-generator** skill.

#### Diff Suppression Has No Equivalent

`DiffSuppressFunc` cannot be ported. Terraform rejects a plan whose value for a configured attribute
differs from the configuration, which is why the Plugin Framework offers no such hook: SDKv2 only got
away with it through its legacy type-system shims. Decide what the suppression was buying:

- **It hid a change that needs no API call** (e.g. a local file path the API never sees). Set
  `forceNew: false` on the attribute and let the change apply in place. No update view is needed:
  the adapter skips a nil `Update` and refreshes the state, so the new value is simply stored.
- **It hid a formatting difference** the API normalizes (casing, trailing slash). Normalize the same
  way in `modifyPlan` — but only for computed attributes, since a configured one must keep the
  configured value.
- **It paired with a computed attribute that drove replacement** (`CustomizeDiff` + `SetNew` on a
  `ForceNew` computed field). Compute the value in `modifyPlan` and call `d.RequiresReplace` on it.

Whichever applies, the behavior changes for at least some configurations, so call it out in the
appropriate section of `.changelog/<branch>.md` (see [CONTRIBUTING.md — Changelog](../../../../CONTRIBUTING.md#changelog)).
When the change addresses a GitHub issue, end the bullet with its link.
`internal/plugin/service/flinkjarapplicationversion` migrated a resource that used both a
`DiffSuppressFunc` and `CustomizeDiff`.

### 6. Create YAML Definition

Create `definitions/aiven_resource_name.yml`. For complete YAML syntax reference, see **tf-resource-generator** skill.

**IMPORTANT**: Definition files MUST have the `aiven_` prefix. The filename becomes the resource name directly.

Focus on migration-specific concerns:
- Match all SDK schema fields exactly
- Preserve ID structure
- Copy descriptions from SDK resource
- Keep every SDK `Sensitive` field as `sensitive: true` in YAML (no regressions)
- Add `ref:` to fields that reference other resources, see **tf-resource-generator** → Field References.
  The SDK example's references show the intent: `data.aiven_project.foo.project` becomes
  `ref: aiven_organization_project.project_id` (newest, non-deprecated target).
- The OpenAPI spec is the first source of truth for validation, and the generator applies its rules. Add an SDK rule
  only when the spec lacks it. For a field with a `ref`, add it to the referenced attribute, which passes it on,
  unless it's there already.
- Once migrated, the resource passes its validation on too: drop the rules its dependents repeat.
- Once the YAML has a generated example, definitions referencing this resource use that generated block,
  labelled `example`, instead of the hand-written one. Regenerate and review their docs.

### 7. Generate and Build

```bash
task generate
task build
task lint
```

### 8. State Compatibility Verification

**CRITICAL**: Ensure state is compatible between SDK and Plugin Framework versions.

**Check schema version in SDK:**
```bash
grep -A 3 "SchemaVersion" internal/sdkprovider/service/resource_name.go
```

If SDK has `SchemaVersion > 0`, set the same `version` in YAML, or the state can't be read.
Don't port the `StateUpgraders`: users upgrade an older state with the last release that has them,
the latest version in `CHANGELOG.md`. Then:

- Add a row to the table in `templates/guides/upgrade-guide-v3-to-v4.md`, e.g., `aiven_service_integration` and 4.65.1.
  Keep it sorted by version, then by name.
- Under `### Action required` in `.changelog/<branch>.md`, add the upgrade action, e.g. when upgrading from v3, run
  `terraform apply -refresh-only` with v4.65.1 first, see the [upgrade guide](https://registry.terraform.io/providers/aiven/aiven/latest/docs/guides/upgrade-guide-v3-to-v4).
  Format rules: [CONTRIBUTING.md — Changelog](../../../../CONTRIBUTING.md#changelog).

### 9. Backward Compatibility Testing

**CRITICAL**: Test that existing state from SDK version works with Plugin Framework version.

In a package with script tests (see the `tf-script-tests` skill), apply with the
last release, then with the current provider, whose plan must be empty:

````markdown
## 1. Create with the last release

```console
$ terraform apply -provider=latest
```

```hcl
...
```

## 2. Apply with the current provider

```console
$ terraform apply
```

## 3. Destroy

```console
$ terraform destroy
```
````

Example: `internal/plugin/service/kafkaschemaconfiguration/testdata/backward_compat.md`.

Otherwise, use the `acc.BackwardCompatibilitySteps()` helper:

```go
func TestAccAivenResource_backwardCompat(t *testing.T) {
    resourceName := "aiven_resource_name.test"
    projectName := acc.ProjectName()

    resource.ParallelTest(t, resource.TestCase{
        PreCheck: func() { acc.TestAccPreCheck(t) },
        Steps: acc.BackwardCompatibilitySteps(t, acc.BackwardCompatConfig{
            TFConfig: testAccResourceConfig(projectName),
            // OldProviderVersion is optional. When empty, acc.GetLastStableVersion uses
            // AIVEN_BACKWARD_COMPAT_VERSION or else the newest local `v*` git tag (no
            // prerelease filtering; errors if neither is available). Pin it when the
            // resource needs a specific older provider, e.g. the last version before a
            // schema change.
            Checks: resource.ComposeTestCheckFunc(
                resource.TestCheckResourceAttr(resourceName, "project", projectName),
                // Add all key attribute checks
            ),
        }),
    })
}
```

When the package's tests already create a service with `acc.CreateTestService`, run the backward-compatibility
test as a subtest that reuses it rather than creating another one. Leave `OldProviderVersion` empty unless there's
a reason to pin it: users upgrade from the latest release.

**Run it** like any acceptance test (CI runs the same tests through `task test-backward`, which only
adds the `backwardcompat` build tag; no test file is gated by it today):
```bash
task test-acc -- -run TestAccAivenResource_backwardCompat
task test-acc -- -run '^TestAccAivenResource$/^backward_compat$' # as a subtest
```

**What this test does:**
1. Creates resource with OLD SDK provider version
2. Applies with NEW Plugin Framework version
3. Verifies state is compatible and attributes match

**Examples**:
- `internal/plugin/service/mysqldatabase/database_test.go` - Basic backward compatibility
- `internal/plugin/service/pguser/user_test.go` - Complex resource with custom update logic

### 10. Parity Testing

**CRITICAL**: Verify behavior matches SDK resource exactly.

Keep the existing tests: move them only as far as they need to compile, without changing their
steps or checks, so their passing proves the migration. The one exception is the error patterns
that Framework diagnostics word differently, see Error handling below. Adding tests, e.g. the backward
compatibility one or a missing update step, is fine. Rewrite the existing ones as scripts in a
separate PR after this one merges, see the `tf-script-tests` skill.

**Find SDK tests:**
```bash
ls internal/sdkprovider/service/*resource_name*_test.go
```

**Ensure Plugin Framework tests cover:**
- All CRUD operations from SDK tests
- Update step: If the resource implements `Update` (mutable fields that are not all `ForceNew`), acceptance tests MUST include a Terraform apply that changes at least one updatable attribute after create — i.e. an explicit `update` step in the test sequence, not only create + destroy. Skip this only when the resource is create/delete-only or every mutable change forces replacement.
- Edge cases
- Error handling. `ExpectError` patterns from SDK tests break: the Plugin Framework shows a generic summary
  ("failed to modify plan", "failed to update resource") with the message as the detail, and Terraform wraps the
  detail. Match the message itself, without an `Error:` prefix, and use `\s+` between words. A script's
  `error:` lines match this way already.
- Import functionality
- Special field behaviors

## State Compatibility Checklist

Before marking migration complete:

- [ ] Resource ID format is identical
- [ ] All schema fields are present (no removals)
- [ ] Field types match exactly, and no optional field turned from a block into an attribute
- [ ] Computed fields work the same way
- [ ] Default values match
- [ ] Required/Optional flags match
- [ ] All SDK-sensitive fields remain `sensitive: true` in YAML
- [ ] ForceNew behavior matches
- [ ] Import works with existing IDs
- [ ] Existing state can be used without migration
- [ ] Backward compatibility test added: a `-provider=latest` script step or `acc.BackwardCompatibilitySteps()`
- [ ] All SDK test scenarios pass with Plugin version
- [ ] When the resource supports Update, acceptance tests include an update step (apply with changed config after create)
- [ ] Changelog entries added to `.changelog/<branch>.md` per [CONTRIBUTING.md — Changelog](../../../../CONTRIBUTING.md#changelog), linking any GitHub issue the change addresses

## Common Migration Issues

| Issue | Solution |
|-------|----------|
| Sensitive field no longer marked sensitive | Set `sensitive: true` on the attribute (and nested fields if applicable); match SDK `Sensitive: true` exactly |
| ID format changed accidentally | Verify `identityFields` matches SDK's ID builder |
| Set ordering causes diffs | Use `arrayOrdered` instead of `array` |
| Read-only list of objects diffs on every plan | It must render as a computed attribute; check nothing inside it is `optional` (see Read-Only Nested Collections) |
| Computed field becomes required | Keep as `computed: true` if API provides it |
| Custom validation lost | Implement in custom modifier or use schema validation |
| State from an older `SchemaVersion` fails to load | Not supported, see [State Compatibility Verification](#8-state-compatibility-verification) |
| DiffSuppressFunc behavior | Not portable — see [Diff Suppression Has No Equivalent](#diff-suppression-has-no-equivalent) |
| Field the API accepts but never returns | Fill it in a `readView` override only when the state has no value, so imports don't keep a null and existing state stays untouched |
| OpenAPI default would plan a change against SDKv2 state | Workaround: `dropDefault: true` plus `useStateForUnknown: true`, and send the API default from the create view. Goes away in v5.0.0 with SDKv2 state support |
| Optional string plans `"" -> null` against SDKv2 state, or `""` in the config is inconsistent after apply | Workaround: `emptyIsNull: true`, and keep the prior value in the read when the API has none. Goes away in v5.0.0 with SDKv2 state support |
| Computed value must force replacement | Compute it in `modifyPlan` and call `d.RequiresReplace(name)`; schema `forceNew` runs too early to see it |
| Post-create waiter polls a nested attribute | `Resource.RefreshStateCheck`; `stateAttribute` only accepts top-level attributes |
| Renamed ID field missing in old state | Use `readModifier: true` to extract from composite ID |
| Read fails with 404 after migration | Likely a renamed ID field is empty — use `readModifier` |
| "was null, but now cty.X" error | Add `computed: true` + `useStateForUnknown: true` (see generator skill) |
| Field nested differently in API | Use `expandModifier` and `flattenModifier` (see generator skill) |
| Multiple update operations needed | Override `updateView` via `init()` (see generator skill) |
| Data source lookup key differs | Add a second `read` operation with `datasourceLookup: true` + `resultListLookupKeys`. If the lookup endpoint returns a different shape than the canonical read (e.g. a directory of ids), also set `resultIDField: <GoField>` (see generator skill) |

## Migration-Specific Commands

```bash
# Find SDK resource
find internal/sdkprovider -name "*resource_*.go" | grep -i "name"

# Analyze SDK schema
grep -A 20 "Schema:" internal/sdkprovider/service/resource.go

# Find SDK ID format
grep -A 2 "SetId" internal/sdkprovider/service/resource.go

# Compare implementations
diff internal/sdkprovider/service/resource.go internal/plugin/service/resource/tf/zz_resource.go
# (resource dir name = typeName with "aiven_" stripped and underscores removed,
#  e.g. aiven_my_resource -> internal/plugin/service/myresource)

# Run backward compatibility test
task test-acc -- -run TestAccAivenResource_backwardCompat
```

## After Migration

Once all tests pass and state compatibility is verified:

1. **Remove SDK resource** - Delete from `internal/sdkprovider/` and remove provider registration. If no
   `_test.go` file remains in `internal/sdkprovider/service/<pkg>`, remove its entry from `DefaultSlowTests`
   (`tools/test/matrix.go`); `TestDefaultSlowTestsExist` fails otherwise. Add the new `plugin-service-<pkg>`
   packages only if they're slow and not listed yet: a `/test` comment that selects only slow packages fails its
   summary check.
2. **Update documentation** - Ensure docs reflect the Plugin Framework version
3. **Add migration notes if needed** - Document any unavoidable behavioral differences. Differences every migrated
   resource shares, e.g., removed blocks in the first plan or null in place of zero values, are in the "Plugin Framework
   migration" section of `templates/guides/upgrade-guide-v3-to-v4.md`: link it, don't repeat it
4. **Add changelog entries** — in `.changelog/<branch>.md`, not `CHANGELOG.md`; see [CONTRIBUTING.md — Changelog](../../../../CONTRIBUTING.md#changelog). When the change addresses a GitHub issue, end the bullet with its link, e.g. `([#3082](https://github.com/aiven/terraform-provider-aiven/issues/3082))`.
   ```markdown
   ### Improved

   - `aiven_resource_name`: migrate to the Plugin Framework, see [Plugin Framework migration](https://registry.terraform.io/providers/aiven/aiven/latest/docs/guides/upgrade-guide-v3-to-v4#plugin-framework-migration) in the upgrade guide.
   - `aiven_resource_name`: deprecate `termination_protection`. Instead, use [prevent_destroy](https://developer.hashicorp.com/terraform/tutorials/state/resource-lifecycle#prevent-resource-deletion).
   ```

**Do not maintain both versions** - this creates maintenance burden and user confusion.

## Key Principles

1. **State compatibility first** - Users should not need to recreate resources
2. **Preserve exact behavior** - Match SDK resource behavior precisely
3. **Preserve sensitivity** - All fields that were `Sensitive` in SDK must stay sensitive in Plugin Framework (`sensitive: true`); never expose secrets in plan or state output by omission
4. **Test thoroughly** - All SDK test scenarios must pass with Plugin version; when Update exists, tests must exercise it via an update apply step
5. **Remove SDK version** - Once verified, delete SDK resource to avoid maintenance burden
