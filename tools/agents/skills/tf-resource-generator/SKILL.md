---
name: tf-resource-generator
description: Generate new Terraform resources and data sources from YAML definitions and OpenAPI specs. Use when adding resources, creating YAML definitions, working with the Plugin Framework generator, when the API deprecates creating or updating a resource, or when the user asks about code generation.
allowed-tools: Read, Grep, Glob, Bash, Edit, Write, Agent, AskUserQuestion
---

# Terraform Resource Generator Skill

Generate new Terraform resources and data sources by learning from existing patterns in the codebase.

## Tooling Rule (read first)

Always drive generation, formatting, and linting through Task:

- `task generate` — generates code and runs `task fmt` automatically at the end
- `task fmt` — formats Go, Terraform, and whitespace
- `task lint` — runs all linters

Do NOT use `go run ./generators/...`, `go generate`, `gofmt`, `goimports`, `golangci-lint`, or `make` for these workflows. See `AGENTS.md` and `Taskfile.dist.yml` (run `task --list`) for the full command surface.

## Overview

The generator creates Terraform resources by combining:
1. **OpenAPI Spec** (`openapi.json`) - Aiven's API schema
2. **YAML Definitions** (`definitions/aiven_*.yml`) - Configuration for resource generation

**Note**: This skill is the canonical reference for YAML syntax, adapter API, and implementation patterns. The **tf-resource-migration** skill builds on this for migrating existing SDK resources.

**Generated outputs per resource:**
Each package is split in two. The parent is tool-neutral and links no Terraform code, so the CLI and MCP can use it.
The `tf` subpackage holds the Terraform half and imports its parent, never the other way round.
- `<pkg>/zz_view.go` - `typeName`, `Resource`, `DataSource` (`*protocore.Resource`) and the CRUD operation handlers
- `<pkg>/zz_schema.go` - internal (neutral) schemas, `resourceSchemaInternal()`, `datasourceSchemaInternal()`
- `<pkg>/tf/zz_resource.go` / `<pkg>/tf/zz_datasource.go` - Terraform schemas, `ResourceOptions`, `DataSourceOptions`
- `examples/resources/*/import.sh` - Import command examples

**Generated aggregated output:**
- `internal/plugin/zz_provider.go` - Provider resource/datasource registry, imports each `<pkg>/tf` as `<pkg>tf`
- `internal/protocore/registry/zz_registry.go` - `Resources()`, every neutral `Resource` and `DataSource` sorted by type name; links no Terraform code

## User Interaction Pattern

When the user requests a new resource, gather requirements BEFORE starting:

### First Question

Settle which Terraform component is needed before writing YAML:
- **Both resource and data source** - Full CRUD resource + read-only data source (the usual answer)
- **Resource only** - Just the resource (create, read, update, delete)
- **Data source only** - Read-only data source

If the request does not make it obvious, ask with `AskUserQuestion`. When running
without a user to answer (autonomous mode), default to both and
state the assumption in the summary instead of blocking.

### Additional Information to Gather
1. **Resource name** - What API resource/endpoint? (e.g., "MySQL database", "Kafka topic")
2. **Scope** - Project-level, service-level, organization-level?

### Discovery Process
1. **Update OpenAPI spec** first by running `task get-spec` to get the spec matching the pinned `go-client-codegen`
2. **Search OpenAPI spec** for operation IDs
3. **Show the user** what you found and ask for confirmation
4. **Find similar resources** in `definitions/` and show them
5. **Clarify specifics** if needed (composite ID, fields to exclude/rename, custom modifiers)

### When NOT to Ask
These rules skip the discovery questions, not the component question above: a lone read
operation ID still leaves resource-vs-data-source open, so ask (or apply the autonomous default).
- If the user provided specific operation IDs -> proceed
- If the user provided a complete YAML definition -> proceed
- If it's a modification to existing definition -> read the file and proceed

### Confirmation Before Generation
Always summarize what you're about to create before proceeding.

## Learning from Existing Resources

**CRITICAL**: Before creating a new resource, ALWAYS search for similar existing resources to learn patterns:

```bash
# Find all YAML definitions
ls definitions/aiven_*.yml

# Find resources with similar client handlers
grep -l "clientHandler: service" definitions/aiven_*.yml

# Find resources with custom modifiers
grep -l "expandModifier: true" definitions/aiven_*.yml

# Find composite ID examples
grep -l "identityFields:" definitions/aiven_*.yml
```

**Key files to reference:**
- `definitions/.schema.yml` - Complete YAML schema specification
- `definitions/aiven_*.yml` - Real working examples
- Existing generated code in `internal/plugin/service/*/zz_*.go`

## Generation Workflow

### 1. Update OpenAPI Spec

Always start by downloading the API schema. It comes from the `openapi.zip` asset of the `go-client-codegen` release pinned in `go.mod`, so the spec and the client always match. To pick up a newer API, bump the client first (`task update-client`):
```bash
task get-spec
```

### 2. Find the API Operations

Search OpenAPI spec for operation IDs:
```bash
jq '.paths | to_entries[] | .value | to_entries[] | .value.operationId' openapi.json | grep -i "keyword"
```

Common patterns: `ResourceCreate`, `ResourceGet`, `ResourceUpdate`, `ResourceDelete`, `ResourceList`

### 3. Find a Similar Resource

Search `definitions/` for a resource with similar characteristics:
- Same client handler (project, service, organization, etc.)
- Similar ID structure (single vs composite)
- Similar operations (CRUD, list-based reads, etc.)

Read that YAML file to understand the pattern.

### 4. Create Your YAML Definition

File: `definitions/aiven_my_resource.yml`

**IMPORTANT**: Definition files MUST have the `aiven_` prefix. The filename (without `.yml`) becomes the resource name directly: `aiven_my_resource.yml` -> resource `aiven_my_resource`.

The generated package always lives at `internal/plugin/service/<resource-name-minus-aiven-prefix-and-underscores>` — e.g. `aiven_my_resource` -> `internal/plugin/service/myresource`, `aiven_kafka_topic` -> `internal/plugin/service/kafkatopic`. The directory, the Go package name, and the import alias in `zz_provider.go` are all the same string, derived from the filename.

Start minimal:
```yaml
# yaml-language-server: $schema=.schema.yml
operations:
  - id: OperationIDFromOpenAPI
    type: create|read|update|delete
resource:
  description: "..."
identityFields: [field1, field2]
clientHandler: project
```

Use `description` for text that is true for any client, and name other resources in backticks, e.g. `aiven_kafka_acl`, instead of linking the registry. Put Terraform-only text (state, plans, replacement, HCL functions) in `terraformDescription`: the Terraform schema and docs append it, the client-neutral schema leaves it out. `TestSchemaMatchesTerraform` fails on Terraform wording in the neutral schema.

### 5. Reference Fields

Add `ref:` to every field that references another resource, see [Field References](#field-references).
Check other definitions too: a new resource can be the better target for their fields.

### 6. Generate and Iterate

```bash
task generate       # Generate code
task build          # Build to check for errors
task lint           # Check code quality
```

Review generated `zz_*.go` files. Refine YAML definition as needed.

## YAML Definition Reference

### Top-Level Fields

**IMPORTANT**: Always check `definitions/.schema.yml` for the complete, authoritative schema specification.

Common fields:
- `operations` - Array of CRUD operations (id, type, resultKey, etc.)
- `resource` / `datasource` - Configuration metadata
- `identityFields` - Fields that compose the ID (e.g., `[project, service_name]`)
- `clientHandler` - API client type: `project`, `service`, `organization`, `organizationbilling`, etc.
- `remove` - Fields to exclude from schema (exact paths or glob patterns)
- `rename` - Field name mappings (API field -> Terraform field)
- `hoist` - Lifts the children of a root API object to top-level attributes, e.g. `hoist: {access_control: ["*"]}`. Values are glob patterns of child names. A hoisted field's path is `access_control/<child>` for `remove`, and it can't be renamed. The internal schema marks each hoisted field with `HoistedFrom: "access_control"`. `d.Expand` nests the marked fields after the modifiers, and `d.Flatten` lifts them before the modifiers, so the views and modifiers work with root fields only. `d.HasChangeHoisted("access_control")` reports a change of any of them. A child the API omits keeps its state, like a root field, so zero it in `flattenModifier` if that hides drift (see `aiven_valkey_user`). Cross-group pruning applies, e.g. `valkey_*` children are dropped from `aiven_pg_user`. Only root objects can be hoisted. A hoisted array is a set unless the schema sets `type: arrayOrdered`. A child that no declared update operation accepts is force-new: declare the update operation, even with `disableView: true`, and send the whole object (e.g. `serviceuser.Update`), so new children are updatable.
- `schema` - Schema customizations (types, validation, behavior)
- `expandModifier` / `flattenModifier` / `readModifier` - Enable custom Go modifiers
- `version` - Schema version, the SDK `SchemaVersion` of a migrated resource (no state upgraders)
- `beta` - Mark resource as beta (requires `PROVIDER_AIVEN_ENABLE_BETA` env var)
- `limitedAvailability` - Mark resource as limited availability
- `legacyTimeouts` - Enable SDK v2-style timeout blocks
- `requireServiceReady` - List of accepted service types; gate CRUD on type and power state (see [Service Readiness Gating](#service-readiness-gating))
- `userConfigDiscriminator` - Split a `oneOf` user config into a block per type (see [User Configs](#user-configs))

### Resource Configuration

```yaml
resource:
  description: "..."
  deprecationMessage: "..."
  terminationProtection: true # Check field before delete
  stateAttribute: state # Terraform attribute polled after Create/Update/Delete
  refreshState:
    desired: [ACTIVE, PENDING_PEER] # Call Read after Create/Update and wait for state convergence
    failed: [ERROR, DELETED]
    delay: "15s" # Wait before Read
  removeMissing: true # Remove from state on 404
  deleteState:
    desired: [DELETED] # Poll Read after Delete until the resource reaches its terminal state
```

`identityFields` fields compose the string ID and are also the resource identity
(Terraform 1.12+). Each must be a top-level string attribute, and `Read` must rebuild state
from them. `identityFieldsOptional` lists the trailing `identityFields` not required for identity import;
unset ones are left out of the resource and data source string IDs (`foo/bar` instead of `foo/bar/baz`). The generator validates these fields and documents
identity import for every resource. String import examples use the full ID, including optional fields.

For a custom import handler that accepts additional string ID formats, set `resource.importExample`
to a multiline shell example. It is used in both `examples/resources/<type>/import.sh` and the resource
documentation. Keep alternative commands commented so copying the example imports the resource only
once. This overrides documentation only; `identityFields` still defines the resource ID and identity import.

Every resource reads after Create, and after an Update that sends changes; the Read completes on its
first success, retrying transient 404/403 errors. `disableRefreshState: true` skips it, and the
generator rejects it together with `refreshState`. To also wait for an attribute value,
set `stateAttribute` and a `refreshState` block with `desired` and optional `failed`. Values within each list use OR semantics. A desired value completes the refresh, and
any failed value stops it immediately. Values in neither list are treated as pending and retried
until the operation timeout. If the refresh after Update fails, the state keeps the updated values.

`stateAttribute` names a **top-level** computed-only attribute; the generator rejects anything else.
When the value to wait for lives elsewhere — nested in a collection, spread over several attributes,
or derived — set `Resource.RefreshStateCheck` in `init()`. It
runs after each Read of the post-Create/Update refresh only (never during plain Read,
import, or a data source read), and its error decides what happens next: an error wrapping
`protocore.ErrRefreshStateDesired` polls again with the same backoff as a transient Read error, and any
other error, e.g. `protocore.ErrRefreshStateFailed`, stops the refresh. With `refreshState.desired`, it
runs only once the attribute has a desired value.

Each sentinel error works only in its own hook: `Read` during the refresh and `RefreshStateCheck`
return `ErrRefreshStateDesired` or `ErrRefreshStateFailed`, `Update` returns `ErrNoChanges`, and
`Delete` returns `ErrDeleteStateFailed`. Anywhere else it's a plain error.

```go
// The status lives inside a nested collection, out of reach of the declarative condition.
// Do not index with Get("file_info.0.file_status"): Get panics when the list is still empty.
func init() {
    Resource.RefreshStateCheck = fileIsReady
}

func fileIsReady(d protocore.ResourceData) error {
    list, _ := d.Get("file_info").([]any)
    if len(list) == 0 {
        return fmt.Errorf("%w: jar file status is not ready: %q", protocore.ErrRefreshStateDesired, "")
    }
    info, _ := list[0].(map[string]any)
    status, _ := info["file_status"].(string)
    switch status {
    case "READY":
        return nil
    case "FAILED":
        return fmt.Errorf("%w: jar file verification failed", protocore.ErrRefreshStateFailed)
    }
    return fmt.Errorf("%w: jar file status is not ready: %q", protocore.ErrRefreshStateDesired, status)
}
```

Prefer the declarative form: reach for `RefreshStateCheck` only when the condition cannot be
expressed as desired/failed values of one top-level attribute. See
`internal/plugin/service/flinkjarapplicationversion/jarversion.go` and `internal/plugin/serviceuser` for
reference implementations.

`deleteState: true` enables the delete poller and completes when Read returns 404. A `deleteState`
block with `desired` waits until `stateAttribute` matches any listed value; a 404 also completes
(gone is implied). Delete is re-issued while it errors (for example 409 from dependents still
detaching); once Delete succeeds, only Read is polled. Omit it to delete without polling.

Values are validated against the field's enum when one is declared. `stateAttribute` is required
when `refreshState.desired` or `deleteState.desired` is set.

Examples:

```yaml
# Wait until the API 404s; no observable terminal state (e.g. aiven_azure_privatelink).
deleteState: true
```

```yaml
# Soft-delete API reports state: DELETED, and dependents may still be detaching
# (e.g. aiven_project_vpc, aiven_organization_vpc).
stateAttribute: state
deleteState:
  desired: [DELETED]
```

Prefer `deleteState: true` or `deleteState.desired` over a hand-written delete `disableView` +
custom poller whenever the terminal condition is "gone (404)" and/or a fixed attribute value.
Keep a custom delete view only for genuinely bespoke flows (e.g. a cancel-then-delete state
machine).

### Datasource Configuration

```yaml
datasource:
  description: "..."
  deprecationMessage: "..."
```

For alternative lookup keys (e.g. look up by `name` instead of `id`), see [Data Source with Alternative Lookup Key](#data-source-with-alternative-lookup-key) below.

### Service Readiness Gating

Service-scoped resources (users, databases, ACLs, topics, etc.) should fail fast when the parent
service is powered off or is the wrong type instead of letting the operation surface as an opaque
503. Set `requireServiceReady` to one or more accepted service types:

```yaml
requireServiceReady: [pg]
```

Listing several types (e.g. `kafka` and `kafka_connect` on `aiven_kafka_user`) accepts any of
them. Each entry must be one of the enum members in `.schema.yml` (`pg`, `cassandra`, `opensearch`, `grafana`, `mysql`, `kafka`, `kafka_connect`,
`kafka_mirrormaker`, `flink`, `clickhouse`, `thanos`, `valkey`) and the resource
schema must expose top-level string attributes named `project` and `service_name`. The generator
fails at generation time if either precondition is missing.

Behavior:
- Create, Read, and Update call `schemautil.CheckServiceReady` before issuing the resource's own
  API request.
- Read (resource and data source) retries a 404 twice, 5s apart: right after creation, the API
  may not return the resource yet due to eventual consistency. Post-Create/Update refresh and
  delete polling are unaffected.
- The precheck returns `schemautil.ErrServicePoweredOff` when the service is in `POWEROFF` state,
  `schemautil.ErrServiceTypeMismatch` when the service exists but matches none of the listed types, and
  `schemautil.ErrInvalidServiceType` when a listed type is not a known type code.
- Delete is **not** gated — Terraform must still be able to remove the resource from state when
  the parent service has already been torn down.

The ServiceType* enum lives in `internal/schemautil/service.go` next to a `validServiceTypes()`
helper that mirrors the YAML enum. When adding a new service type, update both the YAML enum in
`.schema.yml` and the const + helper in `service.go`.

### Operations Configuration

Each operation maps a Terraform action to an OpenAPI operation ID:

```yaml
operations:
  - id: OperationIDFromOpenAPI
    type: create|read|update|delete
    disableView: true               # Don't generate view function (for custom override)
    datasourceLookup: true          # Inline this read op as readView's id-empty branch on
                                    # the data source (requires resultListLookupKeys).
                                    # See "Data Source with Alternative Lookup Key" below.
    resultIDField: OrganizationId   # Go field on the lookup result that holds the
                                    # primary id. When set, the lookup only resolves
                                    # the id, then control falls through to the canonical
                                    # read body in the same readView. Requires
                                    # datasourceLookup + resultListLookupKeys.
    resultKey: nested_field          # Extract from response.nested_field (schema/JSON path,
                                     # used at generation time to scope the OpenAPI schema)
    resultKeyField: GoField          # Go field name on the client response to drill into at
                                     # runtime, e.g. d.Flatten(rsp.GoField). Use when the Go
                                     # client doesn't strip an extra wrapper exposed by the API
                                     # (response is {accessors: {aws: {...}}} but the client
                                     # returns *CMKAccessorsListOut, so set resultKeyField: Aws).
                                     # When combined with resultListLookupKeys, points at the
                                     # list to search (e.g. resultKeyField: ConnectionPools).
    resultToKey: wrapper_key         # Wrap response as {wrapper_key: ...}
    resultListLookupKeys:            # For list responses
      APIField: terraform_field      # Match items by field
    fixedValues:                     # Request fields always sent with these values (create only),
      cloud_provider: azure          # rendered as terraform.SetFixedValues(map[string]string{"cloud_provider": "azure"}) in Expand
    queryParams:                     # Query parameters sent with every call of the operation,
      include_secrets: "true"        # rendered as [2]string{"include_secrets", "true"} client args
    pagination:                      # Read only: follow nextField until it's empty, merge the pages.
                                     # The response must have one list besides nextField;
                                     # put other cursor fields, e.g. `prev`, in `remove`.
      nextField: next                # The response field with the next page cursor
      cursorParam: cursor            # The query parameter that takes nextField
      pageSizeParam: limit           # Optional: omit when the API rejects it
      pageSize: 100                  # Optional: defaults to the param's maximum, else its default
```

**Find examples**: `grep -A 5 "operations:" definitions/aiven_*.yml`

### User Configs

Some endpoints take a `user_config` whose schema depends on a type attribute, e.g. `endpoint_type`.
The spec types it as a `oneOf` of one schema per value. `userConfigDiscriminator` names that attribute and turns
the field into one optional `<value>_user_config` block per schema, as SDKv2 user configs are:

```yaml
userConfigDiscriminator: endpoint_type
rename: # Legacy SDKv2 names, hardcoded in terraform.userConfigBlock: never add more
  external_postgresql_user_config: external_postgresql
```

- The schemas are matched to the attribute's enum by name, e.g. `IntegrationEndpointDatadogUserConfig`
  is `datadog`. Values without a schema, or with a schema without properties, get no block.
- A fixed value of the attribute limits the blocks to it. A service resource has one type:
  `fixedValues: {service_type: pg}` on the create operation gets `pg_user_config` only.
- The `oneOf` field must be `user_config`. Expand sends the block of the attribute's value as `user_config`,
  or `{}` without the block, as SDKv2 does. Flatten sets it back. See `terraform.ExpandUserConfig`
  and `terraform.FlattenUserConfig`. A block of another value fails the config validation, see
  `terraform.ValidateUserConfig`.
- The API returns the defaults too. For resources, Flatten keeps only the options set in the plan or the state,
  and no block when none is set. The objects of a list are matched by index, the objects beyond the plan
  or the state are dropped, e.g. a default list item. On Read, a nonempty list keeps them, so the plan shows
  the objects added outside of Terraform. Data sources keep all the options. Import sets no user config.
- The blocks are computed: the API keeps the options removed from the config, so the options are
  Optional + Computed with `UseStateForUnknown`. The resource blocks get `IsUserConfig`, so removing every block
  of an option changes only the state, see `withoutRemovedBlocks`. The options of list objects don't keep their state:
  the framework matches list objects by index, so removing one would pass its state to the next one.
  API defaults go to the docs only.
- Field names and types match SDKv2, so its state still decodes:
  - Arrays are lists, except the top-level `ip_filter` fields, which are sets.
  - An array of mixed item types, e.g. `ip_filter` of strings and objects, gets a field per type:
    `ip_filter_string` and `ip_filter_object`. `ip_filter` keeps the strings, deprecated.
  - Dots in names become `_`, except the `pg_partman_bgw.*` and `pg_stat_*` options: `__dot__`.
  - `*_version` enums are documented, not validated, so an older provider can set a newer version.
  - Only the `x-_secure` options are sensitive. Names like `access_key` aren't, unlike outside user configs.
  - An integer or number option is a number. Options without a type are skipped, and so are the objects
    that require them.
- Without `userConfigDiscriminator`, a `oneOf` field is a free-form map.
- While SDKv2 still has a resource or a data source of the same name, the generator writes no docs or
  examples for it.

### Removing Fields

`remove` drops attributes the resource should not expose. Entries are matched against the
attribute's OpenAPI path, where nested attributes are slash-separated:

```yaml
remove:
  - update_time # top-level attribute
  - plans/node_count # attribute nested under "plans"
```

**For service / cloud cross-group fields, let the generator do it (preferred).** When a resource's
`typeName` matches a service group (`pg`, `kafka`, `mysql`, ...) or a cloud group (`aws`, `gcp`,
`azure`, ...), the generator detects root attributes whose name tokens belong to a *different*
group — `mysql_grants` on an `aiven_pg_user`, `azure_subnet` on `aiven_byoc_aws_entity` — appends
them to this `remove:` list in the YAML, and attaches the field's description as a trailing
comment. The first `task generate` writes the missing entries; subsequent runs are idempotent.
Group membership is defined by `serviceTypes` and `cloudTypes` in `generators/plugin/main.go`;
see `definitions/aiven_byoc_aws_entity.yml` for the result. Prefer this over hand-rolled globs:
the generator keeps the list exhaustive and self-updating as the API grows new fields.

**Use globs for cases the group tables do not cover.** Entries are glob patterns, so `*` and `?`
match within a single path segment, `**` matches across segments, and a pattern with no wildcards
is an exact match:

```yaml
remove:
  - "peer_azure_*"  # prefix the group tables do not include
  - "state_info/*"  # sweep an entire nested mapping
  - "**/errors"     # "errors" at any depth
```

Reach for a glob when:

- the resource's `typeName` matches no service or cloud group (so auto-detection does nothing) —
  see `definitions/aiven_transit_gateway_vpc_attachment.yml`,
- the fields live under a nested path (auto-detection only looks at top-level `root.Properties`), or
- the shared prefix / suffix is not a service or cloud token (`peer_azure_`, `*_time`, ...).

Quote glob patterns — an unquoted leading `*` is a YAML alias reference and fails to parse. Globs
only match attribute names, not descriptions or enum values, so a `cloud_provider` attribute whose
enum lists `azure` is unaffected by `"*azure*"`.

### Schema Customization

Override generated schema fields:

```yaml
schema:
  field_name:
    type: string|integer|number|boolean|array|arrayOrdered|object
    description: "..."
    terraformDescription: "..." # Terraform-only text appended to `description` in Terraform schemas and docs; resources only on fields
    required: true|false
    computed: true|false
    sensitive: true|false
    writeOnly: true|false
    forceNew: true|false           # Triggers replacement
    useStateForUnknown: true|false # Preserve prior state during planning
    enum: [val1, val2]             # Replaces the OpenAPI enum
    enumExclude: [val3]            # Removes values from the OpenAPI enum; each must be in it
    minimum: 1
    maximum: 100
    format: uuid|cidr|ipv4|ipv4-cidr # String validator, see Formats
    example: value                 # Doc example; ignored with a declared format
    conflictsWith: [other_field]
    exactlyOneOf: [field_a, field_b]
    atLeastOneOf: [field_a, field_b]
    alsoRequires: [other_field]
    default: value
    dropDefault: true              # Migration workaround, see tf-resource-migration. Drops the OpenAPI default
    emptyIsNull: true              # Migration workaround, see tf-resource-migration. A string's null and "" are unset
    createOnly: true               # Root field sent on create only, changing it updates only the state
    deprecationMessage: "..."      # Also set by a "DEPRECATED: ..." OpenAPI description, its title becomes the description
    ref: aiven_kafka.service_name  # Docs only, see Field References
    disableExample: true           # Keeps the field out of the generated examples, e.g. a block the service rejects
    minimalExample: true           # Renders only the required fields of the block, or nothing without them
```

The service definitions set `minimalExample` on their user config blocks (e.g. `pg_user_config`) for now.

**Keep overrides minimal.** The generator derives the attributes from the operations: a path parameter or a field
required in the create body is `required`, any other request field is optional, a create field missing from the
update body is `forceNew`, and a response-only or defaulted field is `computed`. Descriptions and examples come
from the spec. Override only what that gets wrong, then challenge each override: remove it, run `task generate`,
and keep it only if the `zz_` files or the docs change (`ref` changes the docs only). The response's top-level
`errors` and `message` are dropped without a `remove`.

Put a one-line `#` comment above each override that isn't obvious, saying why the derived value is wrong:

```yaml
schema_type:
  # Update reuses the create call, so the type looks updatable. A new type is rarely compatible
  # with the current version, and updateView registers a new version only for a schema change.
  forceNew: true
compatibility_level:
  # Read sets the subject's level when it's not configured. Removing it keeps the current one.
  computed: true
  useStateForUnknown: true
```

Don't add `useStateForUnknown` to a computed attribute that an update can change, e.g. a version: the plan would
promise the old value.

**Important**: Use `arrayOrdered` (list) for complex objects, not `array` (set). Sets cause performance issues.

**Formats**: set `format: uuid` on string fields that hold a UUID instead of writing a UUID `example`.
It emits `validators.UUID()` and the doc example always uses the UUIDv4 `1a2b3c4d-5e6f-4a8b-9c0d-1e2f3a4b5c6d`.
Resource docs get a "Must be a valid UUID." hint unless the description already mentions UUID.
Prefer the OpenAPI description; override it only when the spec text is wrong for the field (e.g. renamed generic fields).
Typical fields: VPC, billing group, Flink application/version, and BYOC environment IDs, Azure subscription/tenant/app IDs.
Skip prefixed IDs (`org…`, `u…`, `ug…`, `acl…`, `addr…`, `pm…`), composite IDs (`project/vpc_id`), and computed-only
fields, which get no validators. `format: cidr` emits `validators.CIDR()`; resource docs get a CIDR example hint unless
the description has an IP example.
`format: ipv4-cidr` emits `validators.IPv4CIDR()`, which rejects IPv6.
`format: ipv4` emits `validators.IPv4()`, which accepts dotted-quad IPv4 addresses, including public
addresses, and rejects IPv6 and CIDR notation. Prefer the API's `format` over a resource override when available.
When unset, the format is guessed: `uuid` for fields named `uuid`, `cidr` for fields named `*cidr*`, `ipv4-cidr` when
such a field also has `maxLength: 18`. A guessed format keeps the field's own example and only fills in a missing one;
declare it to replace a bad one.
Any format replaces the length validators and hints. Validators apply to scalar strings only, not list or set items.

**Item enums**: an `enum` on the items of a scalar list or set validates each item, e.g.
`listvalidator.ValueStringsAre(stringvalidator.OneOf(...))`. Other item constraints are not validated.

**Fixed request values**: to pin a request field to one value, set it with the create operation's
`fixedValues` instead of asking the user for it with a one-value `enum`. Either `remove:` the field,
or keep it to read it back: it becomes computed-only with `UseStateForUnknown`, e.g. a service's `service_type`.
The generator fails if a `fixedValues` field is not a string field of the operation's request body,
is outside its enum, or is optional or required.

**Blocks vs attributes**: a nested collection of objects renders as a **block**, unless it is
read-only all the way down — then it renders as a **computed nested attribute**
(`Item.RendersAsAttribute`). Blocks cannot be computed, so a read-only block could never hold
the values the API returns without diffing forever. Making a single nested field `optional`
flips the whole collection back to a block, which changes the syntax users must write, so do
that deliberately. Data sources always use blocks.

An `object` is a one-element list in either form (`Item.TFType`), which is the SDKv2 state
shape. **Due for removal in v5.0.0**: an object becomes a single nested value, dropping the
`SizeAtMost(1)` validator, the `Max: 1` label and `.0` indexing. The sites carrying it are
marked `todo: ... v5.0.0`. Generated examples use attribute assignment
(`file_info = [{ ... }]`) for computed nested attributes, not block syntax.

**Find examples**: `grep -A 10 "schema:" definitions/aiven_*.yml`

### Field References

`ref: <resource type>.<attribute>` marks a scalar field whose value usually comes from another resource.
The resource doc example renders the resource first, then the resources it references (dependents before
their dependencies). Fields with a `ref` point to the target attributes, with the literal example kept as a comment:

```terraform
service_name = aiven_kafka.example.service_name // e.g. "my-kafka". Force new
```

Refs are written by hand in the YAML. The generator only renders them; it never infers a ref.
Decide each one by reading the target resource's schema (`docs/resources/<name>.md`), not by field name alone.

Add a ref to every field that takes another resource's attribute: `project`, `service_name`, `organization_id`,
and `*_id`/`*_name` fields naming another resource (`group_id`, `database_name`, `application_id`, ...).
Choosing the target:

1. **Service-scoped resources**: reference both `project` and `service_name` to the service resource
   (`aiven_pg.project`, `aiven_pg.service_name`), so they reference the same block.
2. **Newest, non-deprecated wins.** When several resources fit, pick the newest one that isn't deprecated.
   Organization resources (`aiven_organization_*`) are the newest:
   - `project` → `aiven_organization_project.project_id`, not `aiven_project.project`
   - billing group → `aiven_organization_billing_group`, not `aiven_billing_group`
   - user group → `aiven_organization_user_group`, not `aiven_account_team`
3. **Stay consistent with the chain.** If a referenced resource already provides the value, reuse it:
   `aiven_organization_application_user_token.organization_id` → `aiven_organization_application_user.organization_id`.
4. **Skip ambiguous fields**: values that can be any service type (privatelink `service_name`), patterns
   (Kafka ACL `topic = "top*"`), or polymorphic IDs (`aiven_organization_permission.resource_id`).
5. **Check the target example.** Omit the ref if the shared example uses an incompatible cloud or service.
   Keep literal examples, or use `disableExample: true` with a hand-written example for a complete configuration.
6. **Look up what exists before the apply.** Reference the data source with `ref: data.<type>.<attribute>`
   when the object is never created next to the resource: `organization_id` → `data.aiven_organization.id`.
7. **Reference the single ID attribute.** A composite `id` fails a field that takes one ID:
   `aiven_organization_billing_group.id` is `ORG_ID/BILLING_GROUP_ID`, so a `billing_group_id` field
   references `aiven_organization_billing_group.billing_group_id`. The same applies to examples in guides.

How the example is assembled:

- A referenced definition contributes its generated block with **required fields only**, with its own refs resolved recursively.
  Shared dependencies are rendered once.
- SDK resources and definitions with `disableExample` contribute the first matching `resource` block of their
  hand-written `examples/resources/<type>/resource.tf`, with its label (e.g. `example_kafka`).
  It is reduced to required top-level fields too, per the plugin schema or, for SDK resources, the SDK schema.
- A `data.` ref contributes a `data "<type>" "example"` block that sets the data source's required fields,
  then its lookup keys (`resultListLookupKeys`), e.g. `name` for `aiven_organization`.
  Only generated data sources are supported.
- `examples/resources/<type>/resource.tf` stays a single block with literals, because `examples_tests` plans it
  with a provider that serves Plugin Framework resources only. Only the doc page shows the example with refs.
- Resources with a doc template override (`templates/resources/<name>.md.tmpl`) don't render it.
- `resource.refDepth: N` keeps N blocks along each ref chain, the resource included; the last block renders
  its refs as literals. It also caps the resource's block in dependents' examples.

Stop project-scoped chains before the project (`aiven_organization_project`) and anything it leads to:
set `refDepth` to the depth of the last block before it, so refs to it render as literals.
`refDepth: 2` stops a VPC peering example at `aiven_project_vpc`; `refDepth: 1` renders `aiven_project_vpc` alone.
Organization-scoped resources look up `data.aiven_organization`, their natural parent.

`task generate` fails on a malformed ref, a self-reference, a cycle, an unknown target or attribute
(checked against the SDK schema for SDK resources), or a YAML target that is deprecated or has no resource
(no data source for `data.` refs).
SDK deprecation isn't checked, so verify it in `docs/resources/<name>.md`.

## Generated View Structure

The generator splits each package. The parent gets `zz_view.go` with the neutral half:

```go
const typeName = "aiven_my_resource"

var Resource = &protocore.Resource{
    Create:         createView,
    Delete:         deleteView,
    IdentityFields: []string{"project", "service_name", "resource_name"},
    Read:           readView,
    RefreshState: &protocore.RefreshStateOptions{
        Attribute: "state",
        Delay:     protocore.MustParseDuration("15s"),
        Desired:   []string{"ACTIVE", "PENDING_PEER"},
        Failed:    []string{"ERROR", "DELETED"},
    },
    RemoveMissing: true,
    Schema:        resourceSchemaInternal(),
    TypeName:      typeName,
}

var DataSource = &protocore.Resource{
    DataSource:     true,
    IdentityFields: []string{"project", "service_name", "resource_name"},
    Read:           readView,
    Schema:         datasourceSchemaInternal(),
    TypeName:       typeName,
}
```

`zz_schema.go` holds `resourceSchemaInternal()` and `datasourceSchemaInternal()`.

The `tf` subpackage gets `zz_resource.go` and `zz_datasource.go` with the Terraform schemas and options:

```go
package tf

var ResourceOptions = terraform.ResourceOptions{
    Resource: mypkg.Resource,
    Schema:   resourceSchema,
}

var DataSourceOptions = terraform.DataSourceOptions{
    Resource: mypkg.DataSource,
    Schema:   datasourceSchema,
}
```

`ResourceOptions` embeds `*protocore.Resource`, so it shares the parent's `Resource`.
Set the protocore fields (`Create`, `RefreshStateCheck`, `ModifyPlan`, ...) in the parent's `init()` as `Resource.X`.
Put Terraform-only code (`ImportState`, `ConfigValidators`, framework types, sweepers) in `tf/`
and set `ResourceOptions.X` in a `tf` `init()`.
The parent must not import `tf` or any package that links Terraform libraries; `TestBulkhead` in `internal/protocore` enforces it.
A test that needs `ResourceOptions` or `resourceSchema` lives in `tf/` and reaches the parent through its exported names,
e.g. `mypkg.Resource.Create`.

**CRUD function signature** (all views follow this pattern):
```go
func createView(ctx context.Context, client avngen.Client, d protocore.ResourceData) error
func readView(ctx context.Context, client avngen.Client, d protocore.ResourceData) error
func updateView(ctx context.Context, client avngen.Client, d protocore.ResourceData) error
func deleteView(ctx context.Context, client avngen.Client, d protocore.ResourceData) error
```

### ResourceOptions Additional Fields

Beyond basic CRUD, `Resource` and `ResourceOptions` support:
- `ModifyPlan` — implements `resource.ResourceWithModifyPlan`
- `ValidateConfig` — implements `resource.ResourceWithValidateConfig`
- `ConfigValidators` — Terraform only, set on `ResourceOptions` in `tf/`
- `ImportState` — Terraform only, set on `ResourceOptions` in `tf/`; overrides string-ID import, for example to normalize legacy IDs before Read
- `IdentityFieldsOptional` — generated from top-level `identityFieldsOptional` in the definition YAML
- `MutableIdentity` — inferred when an identity field is sent in the Update request body
- `RefreshStateCheck` — post-Create/Update convergence check that `refreshState` can't express (see [Resource Configuration](#resource-configuration))
- `AlreadyExists` — generated from `alreadyExists: conflict` / `adopt` / `upsert`; `conflict` is the default for an identity the user sets (see [Existing resources](#existing-resources))

## ResourceData Interface

All views and modifiers interact with Terraform state through `terraform.ResourceData`:
```go
type ResourceData interface {
    Get(key string) any              // Plan, plus config for write-only fields; without a plan, config, then state
    GetOk(key string) (any, bool)    // Get with existence check
    GetState(key string) any         // Get specifically from state
    GetStateOk(key string) (any, bool) // Get only from prior state; false when absent, including during Create
    HasChange(key string) bool       // Plan value differs from state
    Set(key string, value any) error // Set a value in current state
    SetUnknown(keys ...string) error // Let apply determine computed attributes (ModifyPlan only)
    SetID(parts ...string) error     // Set composite ID
    ID() string                      // Get the "id" field
    IsNewResource() bool             // True if ID is empty
    RequiresReplace(keys ...string)  // Force replacement over attributes (ModifyPlan only)
    Schema() *Schema                 // Access internal schema
    Expand(out any, modifiers ...MapModifier) error   // Plan -> API request
    Flatten(in any, modifiers ...MapModifier) error    // API response -> state
}
```

### Behavior by Operation

**CRITICAL**: `ResourceData` behaves differently depending on the CRUD operation:

- **Create**: `d.Get()` reads from plan, then config for write-only fields. No state available.
- **Update**: `d.Get()` reads from plan, then config for write-only fields, then state (for ID fields only). `d.GetState()` reads from prior state. `d.HasChange()` compares plan vs state.
- **Read/Delete**: `d.Get()` reads from state. No plan available.

This matters when writing modifiers:
- In `flattenModifier`, `d.Get("field")` returns the **current state** value (from plan during Create/Update, from state during Read)
- In `expandModifier`, `d.Get("field")` returns the **plan** value, including values kept by `lifecycle.ignore_changes`. With a plan, `d.Get()` reads the config only for write-only fields. Use `d.GetConfigOk("field")` when you need to know whether the configuration sets an option.
- Use `d.HasChange("field")` to detect if a field was modified (Update only)

## Custom Modifiers

For complex data transformations, enable modifiers in YAML:

```yaml
expandModifier: true      # TF state -> API request
flattenModifier: true     # API response -> TF state
readModifier: true        # Pre-process state before read API call
```

Then implement functions in a `.go` file in the resource package.

### expandModifier / flattenModifier

Transform data between Terraform state and API request/response formats.

**Signature:**
```go
func expandModifier(ctx context.Context, client avngen.Client) terraform.MapModifier
func flattenModifier(ctx context.Context, client avngen.Client) terraform.MapModifier
```

Where `MapModifier` is:
```go
type MapModifier func(d ResourceData, dto map[string]any) error
```

- `d` — the `terraform.ResourceData` interface for accessing plan/state/config values
- `dto` — the raw map being sent to or received from the API

Nested API fields exposed top-level in TF need no modifier: use `hoist`, e.g. `access_control` in `.service_user.yml`.

**Composing multiple modifiers** with `terraform.ComposeMapModifiers()`:
```go
func expandModifier(ctx context.Context, client avngen.Client) terraform.MapModifier {
    return terraform.ComposeMapModifiers(
        getFullCardID(ctx, client),
        expandParentID(ctx, client),
        ExpandEmails("billing_emails"),
    )
}
```

**Find examples**: `grep -l "flattenModifier\|expandModifier" internal/plugin/service/**/*.go`

### readModifier

Runs at the start of the generated `readView`, **before** the API call. Use it to pre-process or fix up state so the read has all the data it needs.

**Signature:**
```go
func readModifier(ctx context.Context, client avngen.Client, d terraform.ResourceData) error
```

**When to use:**
- A renamed ID field (`rename: {id: deployment_id}`) isn't in old SDK state — extract it from the composite `id`
- A field needs to be resolved before the read (e.g., name -> ID lookup via API)
- Any state pre-processing required before the generated read API call

**How it works:** Setting `readModifier: true` in YAML causes the generator to insert `readModifier(ctx, client, d)` at the top of `readView`:
```go
// generated readView
func readView(ctx context.Context, client avngen.Client, d terraform.ResourceData) error {
    err := readModifier(ctx, client, d)  // <-- inserted by generator
    if err != nil {
        return err
    }
    // ... API call using d.Get() fields
}
```

**Reference implementations:**
- `internal/plugin/service/billinggroup/billinggroup.go` — extracts `billing_group_id` from composite `id` for SDK backward compat
- `internal/plugin/service/flinkapplicationdeployment/deployment.go` — extracts `deployment_id` from composite `id` for SDK backward compat

For name -> ID resolution in data sources, use the generated `datasourceLookup` pattern instead of a hand-written `readModifier`. See [Data Source with Alternative Lookup Key](#data-source-with-alternative-lookup-key).

### modifyPlan

`resource.modifyPlan: true` wires the package's `modifyPlan` function as the resource's `ResourceWithModifyPlan` handler, which the framework calls on **every** plan (except a destroy plan).

**Signature:**
```go
func modifyPlan(ctx context.Context, client avngen.Client, d terraform.ResourceData) error
```

**When to use:**
- Plan-time checks that need prior state, e.g. forbidding a decrease in a numeric attribute (`d.GetState` vs `d.Get`)
- Computing a plan value the configuration cannot express, e.g. hashing a file the resource uploads

Whatever `modifyPlan` writes with `d.Set` becomes the planned value, which is the equivalent of SDKv2's `CustomizeDiff` + `SetNew`. Only computed attributes may be written: Terraform rejects a plan whose value for a configured attribute differs from the configuration.

`d.RequiresReplace("attr")` marks attributes whose planned value forces the resource to be replaced. Schema plan modifiers (`forceNew: true` -> `RequiresReplace()`) run **before** `modifyPlan`, so they compare a value it has not written yet: a computed value produced here needs `d.RequiresReplace` to have any effect. Marking an unknown attribute panics.

Values unknown until apply, e.g. `version = aiven_kafka_schema.ref.version`, read as zero or missing, at the top
level and inside lists, sets and objects; an ID field reads its prior state instead. Neither is the final value. At
the top level, use `d.HasChange`, which counts an unknown value as a change. Inside lists, sets and objects, treat a
zero or missing value as "changed". To unit-test it, build the data with `terraform.WithPreservePlanValues()` and put
`tftypes.NewValue(tftypes.Number, tftypes.UnknownValue)` in `WithTestPlan`.

```go
// A version is immutable, so edited file content can only go into a new one. The shared helper
// hashes the file at d.Get("source"), compares against the sha stored in state under
// fileSha256Field, and triggers RequiresReplace when they differ.
func modifyPlan(_ context.Context, _ avngen.Client, d terraform.ResourceData) error {
    return fileupload.ModifyPlan(d, "source", fileSha256Field)
}
```

**Reference implementations:**
- `internal/plugin/service/kafkatopic/topic.go` — plan-time checks against prior state
- `internal/plugin/service/flinkjarapplicationversion/jarversion.go` — computed checksum that drives replacement

## Custom View Overrides

The generator produces standard CRUD views, but you can override **any** of them via `init()` when the generated logic is insufficient. Common reasons:

- **Create** needs extra steps (e.g., reset password after user creation)
- **Update** touches multiple API operations for different fields
- **Delete** requires a multi-step state machine (e.g., cancel then delete)
- **Read** needs post-processing not expressible via modifiers

Two ways to plug a handwritten view in; pick one per operation:

- **Keep the generated view, override in `init()`** — the generated `<op>View` stays (possibly unused),
  your function can have any name. Used by `pgdatabase` for `read`.
- **`disableView: true` on the op** — the generator omits `<op>View` but still emits `<Op>: <op>View` in
  `Resource`/`DataSource`, so you **must** define a function with exactly that name
  (`createView`, `readView`, ...) or the package does not compile. No `init()` assignment needed.
  Used by `pg_user` for `create`.

**Override pattern (first way):**
```go
func init() {
    Resource.Create = createView   // Custom create
    Resource.Update = updateView   // Custom update
    Resource.Delete = deleteView   // Custom delete
}
```

**Example — custom update with multiple API operations** (`mysql_user`, see `serviceuser.UpdateWith`):
```go
func updateView(ctx context.Context, client avngen.Client, d terraform.ResourceData) error {
    // Sends access_control if a hoisted field changed, then resets the password
    return serviceuser.UpdateWith(ctx, client, d, resetPassword)
}
```

**Example — custom delete with state machine** (`flink_application_deployment`):
```go
func deleteView(ctx context.Context, client avngen.Client, d terraform.ResourceData) error {
    project := d.Get("project").(string)
    serviceName := d.Get("service_name").(string)
    applicationID := d.Get("application_id").(string)
    deploymentID := d.Get("deployment_id").(string)

    for {
        _, err := client.ServiceFlinkGetApplicationDeployment(ctx, project, serviceName, applicationID, deploymentID)
        if avngen.IsNotFound(err) {
            return nil
        }
        _, err = client.ServiceFlinkCancelApplicationDeployment(ctx, project, serviceName, applicationID, deploymentID)
        if err != nil {
            _, _ = client.ServiceFlinkDeleteApplicationDeployment(ctx, project, serviceName, applicationID, deploymentID)
        }
        select {
        case <-ctx.Done():
            return fmt.Errorf("can't delete: %w", ctx.Err())
        case <-time.After(time.Second):
            continue
        }
    }
}
```

**Reference**: See `internal/plugin/service/flinkapplicationdeployment/deployment.go` and `internal/plugin/service/pguser/user.go`.

### API-deprecated create and update

Some resources are deprecated by the API: it no longer creates or updates them, but still serves
Get and Delete. The spec drops the create and update request bodies, and the codegen client drops
the `<Op>In` structs. The generated create and update views then fail to compile. The resource
keeps read and delete for existing state. Import may break: fields the API doesn't return are empty
after an import, so the next plan has an update that fails. That's acceptable, because users
migrate by removing the resource from the state.

The schema must not change. A changed flag fails existing configurations at plan time, and a
changed type fails to decode existing state. Keep every attribute, its type (set or list, element
type) and its required, optional, computed and use-state-for-unknown flags. Drop force-new: a
replacement deletes the resource, and then Create fails.

1. Keep the `create` and `update` operations with `disableView: true` and their `resultKey`.
   Without `resultKey`, the generator adds the response wrapper to the schema as a nested attribute.
2. Return an error from hand-written `createView` and `updateView`:
   ```go
   var errReadOnly = errors.New(
       "aiven_billing_group can't be created or updated: use aiven_organization_billing_group instead",
   )

   func createView(context.Context, avngen.Client, terraform.ResourceData) error {
       return errReadOnly
   }

   func updateView(context.Context, avngen.Client, terraform.ResourceData) error {
       return errReadOnly
   }
   ```
3. Declare the fields the request bodies defined in `schema:` with the bare minimum: `type` for
   fields missing from the response, `required` or `optional`, and `computed: false` or
   `useStateForUnknown` where the old schema had them. Skip `forceNew` and validators like `format`
   and `maxLength`: nothing is sent to the API. The response has no examples, so the generated
   example uses placeholders like `"foo"`. Set `example` where a validator from the response rejects
   the placeholder, e.g. `example: FI` for a `country_code` limited to two characters.
4. Remove `expandModifier` and the helpers only it calls. Keep the read and flatten modifiers that
   keep old state compatible, e.g. one that turns an SDK `""` into null. Any diff runs Update, which
   now fails the apply.
5. Don't patch the OpenAPI spec or change the adapter. `NewResource` panics without `Create`, and a
   nil `Update` saves the plan without calling the API.
6. Compare the flags and nesting with the schema on `main`. Both diffs may only remove
   `RequiresReplace`:
   ```bash
   flags() { sed -n "/^func $2Schema(/,/^func $2SchemaInternal/p" "$1" |
     rg -o '^\s*"[a-z0-9_]+": schema\.\w+|ElementType:\s+\S+|(Computed|Optional|Required):\s+true|RequiresReplace|UseStateForUnknown'; }
   base=$(git merge-base origin/main HEAD)
   pkg=internal/plugin/service/billinggroup
   diff <(git show "$base:$pkg/zz_resource.go" | flags /dev/stdin resource) <(flags $pkg/tf/zz_resource.go resource)
   diff <(git show "$base:$pkg/zz_datasource.go" | flags /dev/stdin datasource) <(flags $pkg/tf/zz_datasource.go datasource)
   ```
7. Set the resource `description` to what it still does, e.g. "Reads and deletes existing
   ...", and add "This resource can't be created or updated" to its `deprecationMessage`.
8. Delete the acceptance tests that create the resource. Move tests of other resources that create
   it to the replacement resource. Remove sweepers and code paths that call the deprecated endpoints.
   Point examples in `templates/guides/` that reference the resource to the replacement, using its
   single ID attribute (see Field References).
9. Under `### Action required` in `.changelog/<branch>.md`, say that the API deprecated the resource, and give
   the migration steps. Removing the resource from the configuration before the state deletes it:
   ```markdown
   - `aiven_billing_group`: the API deprecated billing groups and no longer creates or updates them, so an apply that creates or changes the resource fails. Existing billing groups can still be read and deleted. To migrate, import each billing group as `aiven_organization_billing_group`, then run `terraform state rm` on the `aiven_billing_group` resources before you remove them from the configuration: removing them from the configuration first deletes the billing groups. See [Migrate to `aiven_organization_billing_group`](https://registry.terraform.io/providers/aiven/aiven/latest/docs/guides/update-deprecated-resources#migrate-to-aiven_organization_billing_group).
   ```

**Reference**: `definitions/aiven_billing_group.yml` and `internal/plugin/service/billinggroup/billinggroup.go`.

### Paginated list reads

Set `pagination` on the read op (see Operations Configuration). The generator emits
`pageView(ctx, client, d)`, which returns the fetch for `protocore.Paginate`, and, when
`resultListLookupKeys` is set, `pageMatch(d)`, which returns the predicate for
`protocore.PaginateFind`. Only one operation per definition can be paginated.

The spec doesn't say which service types an endpoint paginates. `ServiceDatabaseList` paginates
PostgreSQL only, `maxItems` included, so `aiven_mysql_database` sets no `pagination`.

**Reference**: `definitions/aiven_pg_database.yml`.

### Existing resources

`resource.alreadyExists` sets what Create does when the resource exists. Omitted, it is `conflict`
for a resource whose user sets the identity and Update can't change it; other resources fail on
the API's 409.

- `conflict`: Create fails if a Read finds the resource, unless it's in a `deleteState` state, or if
  a second resource of the type with the same identity in the same run claimed it. A failed Create
  keeps the claim, as it may have made the resource. Delete releases it, as does a Read that finds a
  `removeMissing` resource gone. After the check, a 409 "already exists" (in any case) adopts the
  resource: the API applied the Create and the client's retry got the 409, or another client made it
  in between, as there is no guard against other clients (see `PROTOCORE.md`).
- `upsert`: Create sets something that always exists, so a Read would find it.
- `adopt`: an idempotent Create adopts an existing resource on any 409. A 409 returns no ID, so Read
  must find the resource by identity fields from the configuration.

**Caveat**: a custom `createView` that calls several endpoints adopts on an "already exists" 409 from
_any_ of them, and skips the calls after it. Have the view continue past such a 409 instead, as
`serviceuser.CreateUser` does so the password reset still runs. Leaving it to the next plan's diff works only if the Read
returns what the skipped calls set.

An adopting Create always reads the resource, even with `disableRefreshState: true`. `adopt` and
`upsert` claim nothing, and a failed Create or refresh leaves no state, so a replacement can't
delete what the resource didn't make.

**Reference**: `definitions/.service_database.yml` (the default `conflict`), `definitions/aiven_byoc_aws_provision.yml` (`adopt`), `definitions/aiven_kafka_schema.yml` (`upsert`).

## Write-Only Fields

Write-only fields are values sent to the API but **never stored in Terraform state**. Use `writeOnly: true` in YAML for any field where persisting the value in state is undesirable — passwords, tokens, API keys, configuration payloads, etc.

**How it works:**
- Write-only fields are automatically excluded from data sources
- `ResourceData.Get()` reads write-only fields from **config** (not plan or state, since they're never stored)
- The generator marks them with `WriteOnly: true` in the Plugin Framework schema

**YAML:**
```yaml
schema:
  my_secret:
    type: string
    optional: true
    writeOnly: true
    sensitive: true
```

### Write-Only with Stored Variant

A common pattern offers both a regular field (stored in state) and a write-only variant (not stored), letting users choose. Applicable to passwords, tokens, or any sensitive credential.

**YAML:**
```yaml
schema:
  password:
    type: string
    optional: true
    computed: true
    sensitive: true
    conflictsWith: [password_wo]

  password_wo:
    type: string
    optional: true
    writeOnly: true
    sensitive: true
    conflictsWith: [password]
    alsoRequires: [password_wo_version]

  password_wo_version:
    type: integer
    optional: true
    alsoRequires: [password_wo]
    description: Increment to rotate password_wo.
```

**Key points:**
- `conflictsWith` ensures the user picks one approach or the other
- `password_wo_version` acts as a trigger — incrementing it forces a change even though the write-only value itself isn't tracked in state
- In `flattenModifier`, clear the regular field from state when the write-only variant is active
- In create/update logic, read the write-only field via `d.Get()` (falls through to config)

**Reference**: See `internal/plugin/service/pguser/user.go` for a complete implementation.

## Data Source with Alternative Lookup Key

When a data source should look up by a field that's NOT in `identityFields` (e.g., lookup by `name` but resource ID uses `application_id`), add a second `read` operation marked `datasourceLookup: true` with `resultListLookupKeys`. The generator inlines the lookup body into `readView` as an id-empty branch:

```go
func readView(ctx context.Context, client avngen.Client, d terraform.ResourceData) error {
    // readModifier (if enabled) runs first
    if d.Get("<id-attr>").(string) == "" {
        // ... datasourceLookup list call + FindOne by resultListLookupKeys ...
        return d.Flatten(&match, ...)         // default: flatten match into state and return
        // OR (when resultIDField is set):
        // d.Set("<id-attr>", match.<resultIDField>)  // resolve id, fall through to canonical read
    }
    // ... canonical read API call by id ...
}
```

The data source uses the same `readView` directly — no separate `dataReadView` is generated. The generator also wires `ExactlyOneOf(id, alt_field...)` (and `RequiredTogether` when `composedOf` has more than one field) on the data source config validators, and marks the alternative fields as optional in the data source schema.

**YAML:**
```yaml
clientHandler: flinkapplication
identityFields: [project, service_name, application_id]
rename:
  id: application_id
operations:
  - id: ServiceFlinkCreateApplication
    type: create
  - id: ServiceFlinkGetApplication
    type: read
  - id: ServiceFlinkListApplications
    type: read
    datasourceLookup: true
    resultKey: applications        # Unwrap the response: rsp.applications -> []Application
    resultListLookupKeys:
      Name: name                   # API field "Name" matches TF attribute "name"
  - id: ServiceFlinkDeleteApplication
    type: delete
  - id: ServiceFlinkUpdateApplication
    type: update
```

The `rename` map (e.g. `id: application_id`) is forwarded to the lookup branch's `Flatten` call when the API field exists in the lookup response, so the resource id attribute is populated correctly from the list item.

**Multi-field composite lookup**: if `resultListLookupKeys` declares more than one mapping, the data source requires either the id attribute OR all alternative fields together. Example (`aiven_kafka_schema_registry_acl`):
```yaml
resultListLookupKeys:
  Permission: permission
  Resource: resource
  Username: username
```

### `resultIDField` — id resolution only

Set `resultIDField` to the Go field name on the lookup result item that holds the primary id when the lookup endpoint and the canonical read endpoint return _different_ shapes (the list response is just a directory of ids; the actual payload comes from the canonical read). With `resultIDField` set, `readView`'s id-empty branch:

1. Calls the `datasourceLookup` list op.
2. Finds the matching item by `resultListLookupKeys`.
3. Sets the resolved id on state via `d.Set(<id-attr>, match.<resultIDField>)`.
4. Falls through to the canonical read body in the same `readView` (no recursive call).

The lookup response is _not_ merged into the data source schema, so leaked fields from the directory endpoint cannot pollute it.

`resultIDField` requires `datasourceLookup: true` and `resultListLookupKeys` (enforced by `.schema.yml` `dependencies`).

```yaml
operations:
  - id: OrganizationUserList         # canonical read, fetches the actual payload
    type: read
    resultToKey: users
  - id: UserOrganizationsList        # directory used only to resolve the id
    type: read
    datasourceLookup: true
    resultIDField: OrganizationId    # Go field on the list item holding the id
    resultKey: organizations
    resultListLookupKeys:
      OrganizationName: name
rename:
  organization_id: id
```

**No `readModifier` needed**: both patterns fully replace the previous `datasource.exactlyOneOf` + custom `readModifier` approach.

**Reference implementations**:
- `definitions/aiven_flink_application.yml` — single-field name lookup (flatten match into state)
- `definitions/aiven_kafka_schema_registry_acl.yml` — three-field composite lookup
- `definitions/aiven_organizational_unit.yml` — name lookup with field renames
- `definitions/aiven_organization_user_list.yml` — `resultIDField`, lookup resolves id then falls through to the canonical read body

## Computed + Optional Pattern

Use `computed: true` + `optional: true` when the API always returns a value for a field, even when not configured. Without `computed`, you'll get:
```
Error: Provider produced inconsistent result after apply
.field_name: was null, but now cty.False
```

**Solution:**
```yaml
schema:
  field_name:
    type: boolean
    optional: true
    computed: true
    useStateForUnknown: true  # Preserves prior state during planning
```

**Trade-off**: Users who didn't configure the field will see a one-time cosmetic diff on upgrade (`null -> false`), but no resource recreation.

## Common Resource Patterns

Search the codebase for similar patterns:

| Pattern | Search Command |
|---------|---------------|
| Data source (list) | `grep -l "datasource:" definitions/aiven_*.yml \| xargs grep -l "resultToKey"` |
| Composite ID | `grep -l "identityFields:" definitions/aiven_*.yml \| head -3` |
| Custom modifiers | `grep -l "expandModifier: true" definitions/aiven_*.yml` |
| Field renaming | `grep -l "rename:" definitions/aiven_*.yml` |
| Alt data source lookup key | `grep -l "datasourceLookup: true" definitions/aiven_*.yml` |

**Best approach**: Find a similar resource, read its YAML definition, understand the pattern, adapt to your needs.

## Troubleshooting

| Error | Solution |
|-------|----------|
| `operationID X not found` | Search OpenAPI: `jq '.paths \| to_entries[] \| .value \| to_entries[] \| .value.operationId' openapi.json \| grep -i X` |
| `no 'id' field found` | Add `identityFields: [field1, field2]` to YAML |
| `ID field "X" not found` | Verify field exists in API response, check `rename` mappings |
| Generation fails | Run `task get-spec`, validate YAML syntax, check operation IDs |
| Infinite plan changes | Use `arrayOrdered` not `array`, ensure `identityFields` fields are stable |
| "was null, but now cty.X" | Add `computed: true` + `useStateForUnknown: true` to field |

## Reference Implementations

| Resource | Patterns Demonstrated |
|----------|----------------------|
| `pg_user` | Nested API fields, computed+optional, custom create/update, write-only fields, expand/flatten modifiers |
| `mysql_database` | Simple CRUD, list-based read with lookup, termination protection |
| `billing_group` | readModifier, `ComposeMapModifiers`, card ID resolution, organization ID conversion |
| `flink_application` | Alt data source lookup key via `datasourceLookup` read op, field rename |
| `flink_application_deployment` | Renamed ID field, readModifier for backward compat, custom delete with state machine |
| `kafka_schema_registry_acl` | Composite alt data source lookup (multi-field `datasourceLookup` + `resultListLookupKeys`) |
| `organizationalunit` | Alt data source lookup via `datasourceLookup` read op, expand/flatten for parent ID |
| `service_integration_endpoint` | `oneOf` user config split by `userConfigDiscriminator`, `queryParams`, Read wrapped in `init()` |
| `service_integration` | `userConfigDiscriminator`, renamed path parameter, Create/Update waiters wrapped in `init()` |
| `flinkjarapplicationversion` | Attributes the API doesn't have, `modifyPlan` computing a checksum that drives replacement, `RefreshStateCheck`, custom create that uploads a file |

## Testing Requirements

**CRITICAL**: Every generated resource MUST have acceptance tests covering:

### For Resources
1. **Create** - Basic resource creation
2. **Read** - Verify attributes are read correctly
3. **Update** - Modify attributes, verify changes
4. **Delete** - Implicit in test cleanup
5. **Import** - Test `terraform import` with correct ID format

Write them as scripts: `testdata/*.md` files, run by one Go test per package against one shared
service. The format is in the `internal/acctest/script` package doc; see
[CONTRIBUTING.md — Script tests](../../../../CONTRIBUTING.md#script-tests) for recording and running them.

```go
func TestAccAivenMyResource(t *testing.T) {
    project := acc.ProjectName()
    service := acc.RandName("pg")
    ready := acc.CreateTestService(t, project, service, acc.WithServiceType("pg"))
    require.NoError(t, <-ready)

    script.RunDir(t, "testdata", script.Options{
        Vars: map[string]string{"project": project, "service": service},
        Mask: []string{"my_generated_id"}, // server-assigned IDs, printed as <masked-N>
    })
}
```

````markdown
# `aiven_my_resource`: basic

Created, read back by the data source, updated in place and imported.

1. [Create](#1-create)
2. [Change the field](#2-change-the-field)
3. [Import it](#3-import-it)
4. [Destroy](#4-destroy)

## 1. Create

```console
$ terraform apply
```

```hcl
resource "aiven_my_resource" "foo" {
  project      = "${project}"
  service_name = "${service}"
  name         = "${name}"
  field        = "value1"
}

data "aiven_my_resource" "foo" {
  project      = aiven_my_resource.foo.project
  service_name = aiven_my_resource.foo.service_name
  name         = aiven_my_resource.foo.name
}
```

## 2. Change the field

```console
$ terraform apply
```

```diff
 resource "aiven_my_resource" "foo" {
   project      = "${project}"
   service_name = "${service}"
   name         = "${name}"
-  field        = "value1"
+  field        = "value2"
 }

 data "aiven_my_resource" "foo" {
   project      = aiven_my_resource.foo.project
   service_name = aiven_my_resource.foo.service_name
   name         = aiven_my_resource.foo.name
 }
```

## 3. Import it

```console
$ terraform import aiven_my_resource.foo
```

## 4. Destroy

```console
$ terraform destroy
```
````

Give each behavior its own script, named after it:

| Script | Steps |
|---|---|
| `basic.md` | Create with every field set, read back by the data source, import |
| `lifecycle.md` | An update in place, a change that forces a replacement, a change the plan rejects |
| `validation.md` | Plans that fail before any API call; a script that doesn't apply needs no destroy |
| `recreate_missing.md` | An `api DELETE` behind Terraform's back, then a plan that recreates the resource |
| `backward_compat.md` | An apply with `-provider=latest`, then with the current provider (see the migration skill) |

Draft a script with the headings, commands and configs only: any step numbers, no contents, no
`diff output` blocks. `SCRIPT_UPDATE=1` writes them; their `diff` highlights the `-` and `+`
lines. Then:

- Write the `error:` lines by hand: they're matched, not recorded. Copy the error's own message,
  e.g. `Topic not found`, not a config line that Terraform prints with it. So is a plan's
  `plan: no changes`: a plan without it expects changes.
- Change the config with a `diff` block, so the step shows only what changes.
- Describe the behavior under the title. Add prose to a step only when its title doesn't explain
  the outcome, e.g. why the plan fails.
- Use placeholders, e.g. `${name}`, for every name: each gets a random value per run.
- Mask server-assigned IDs with `Mask`. Mask only the ID itself: a composite ID prints with the ID
  masked inside. Sensitive and write-only values print as `<sensitive>`, by the provider schema.
  `Hide` a service's values, and use `-summary` for a config with `count`.

The recorded outputs are what the test asserts, so review them in the diff:

- An update plans `~ update`, not `-/+ replace`.
- Each step makes only the API writes you expect, with the fields you expect. Only the current
  provider's Plugin Framework writes are recorded: a `-provider=` step's and an SDK resource's
  don't show.
- An apply ends with an empty plan, or the step fails. `-expect-changes` is for the rare apply that
  can't, e.g. one that makes the resource unreadable.
- The first apply prints the whole state, the next ones only what changed since the last apply
  that succeeded, as a diff: `- version = "1"`, `+ version = "2"`. A config change shows its
  effect there; an unchanged resource prints nothing. `-state=full` prints an apply's whole
  state.

`task test-unit` checks the format of every script without the API. Keep Go tests for what scripts
can't express, e.g. a mock client that injects API failures.

**Find test examples**: `ls internal/plugin/service/kafka*/testdata/`

## Commands

```bash
task get-spec                          # Download OpenAPI spec for the pinned go-client-codegen
task generate                          # Download spec and generate code
task generate no_spec=true             # Generate from the local openapi.json
task build                             # Build provider
task lint                              # Run linters
task test-unit                         # Unit tests (no API)
task test-acc -- -run TestName         # Specific acceptance test
```

## Key Principles

1. **Learn from existing code** - Always find and read similar resources in `definitions/`
2. **Start minimal** - Basic YAML first, add complexity incrementally
3. **Use arrayOrdered** - For complex/large nested objects, always use `arrayOrdered` (list) not `array` (set) for performance
4. **Mark sensitive fields** - Use `sensitive: true` for passwords, tokens, API keys, credentials
5. **Follow conventions** - Match patterns from existing resources (naming, structure, etc.)
6. **Don't edit `zz_*` files** - These are generated. Custom logic goes in separate `.go` files

## Important Notes

- New resources go in `internal/plugin/` (Plugin Framework), NOT `internal/sdkprovider/` (legacy)
- Generated files have `zz_` prefix - never edit them manually
- Custom logic goes in separate `.go` files in the same package (e.g., `billinggroup.go`)
- Run `task lint` before committing
- Definition files MUST have `aiven_` prefix: `definitions/aiven_my_resource.yml` -> resource `aiven_my_resource`
- Files without `aiven_` prefix in `definitions/` are ignored by the generator

## Migrating Existing Resources

**If you need to migrate an existing SDK resource** from `internal/sdkprovider/` to Plugin Framework, use the **tf-resource-migration** skill instead. That skill covers:
- Analyzing existing SDK code
- SDK type -> YAML type mapping
- Preserving state compatibility
- Backward compatibility testing
- Deprecation strategy
