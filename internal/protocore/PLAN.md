# Plan and changes

What a plan, an update and a read do with each kind of change to a resource field.
`Data` plans, expands and flattens every field; the user config adds its own rules on top.
Every row has an id: a unit test case and an acceptance script step named after it prove the row, see `TestPlanRows`.

Terms: "Sent" is what the update has when the change triggers one, "Remote" is what the API keeps after it.
An update that changes nothing is no API call: the hub doesn't call `Update`, see `IsUnchanged`.
An update for another change sends the configured user config options too, see `KeepConfigured`.

## Resource fields

`Data.Expand` sends the plan. A field removed from the config is planned null, unless it's Computed,
and the update overrides the API value with an empty one where the read can store it back as null.

| Id  | Change                                                     | Plan          | Sent                 | Remote   |
|-----|------------------------------------------------------------|---------------|----------------------|----------|
| R1  | Define or change                                           | the value     | the value            | the value |
| R2  | Remove a string, list, set or map                          | null          | `""`, `[]` or `{}`   | cleared  |
| R3  | Remove a bool or a number                                  | null          | nothing              | kept     |
| R4  | Remove a Computed field, e.g., `compatibility_level`       | no diff       | nothing              | kept     |
| R5  | Remove a field with a minimum, i.e., `ZeroNotAllowed`      | null          | nothing              | kept     |
| R6  | Change a create-only field, i.e., `CreateOnly`             | the value     | on create only       | kept     |
| R7  | Change only the timeouts                                   | the timeouts  | no API call          | the same |
| R8  | A Computed field unknown until apply, nothing else changes | unknown       | no API call          | the same |
| R9  | A write-only value, e.g., `password_wo`                    | null          | with a new version only | the value |
| R10 | A hoisted field, e.g., `pg_allow_replication`              | the value     | in its API object    | the value |
| R11 | Changed outside Terraform                                  | the config value, unless Computed and not configured | the value | restored |
| R12 | The API returns `""` for an optional string                | null          | —                    | —        |
| R13 | The API returns an empty collection the config doesn't have | null         | —                    | —        |
| R14 | A configured empty collection                              | empty         | empty                | empty    |

R3: the read would store `false` or `0` where the plan has null, which Terraform rejects, so nothing is sent.
The API keeps the value, which the read stores against the same null plan: make such a field Computed. Of the fields `Data.Expand`
sends, only write-only versions and create-only fields are optional bools or numbers today.

R6: the state keeps the change; alone it's no API call. A field the API spec marks create-only is ForceNew
instead: changing it replaces the resource.

R10: the update nests the field under its API object, e.g., `access_control`, and the read lifts it out.
A field the API omits keeps its state.

R11: the read stores what the API returns, so the next plan shows the drift of a configured field.

## User config

A user config block, e.g., `pg_user_config`, holds the options the API stores per service or integration.
It differs from the other fields:

| Change                                    | Resource field, see above          | User config option, see below |
|-------------------------------------------|------------------------------------|-------------------------------|
| Remove a string, list, set or map         | sent empty, cleared (R2)           | nothing sent, kept (O3, L4)   |
| Remove a bool or a number                 | nothing sent, kept (R3)            | nothing sent, kept (O3)       |
| Not configured, changed outside Terraform | no diff if Computed (R11)          | no diff (O5)                  |
| Change a create-only field                | the state only (R6)                | replace (O8)                  |

### The API

An update sends the user config, and the API merges it into the stored one:

- An object merges recursively: it keeps the options it doesn't get.
- A list or set, of scalars or objects, is replaced whole.
- An option it never got has the API default, e.g., `producer_request_required_acks = -1`.
  The internal schema has the documented ones, see `protocore.Schema.Default`.

So leaving an option out of an object changes nothing, whereas leaving a field out of a list item resets it.

### The pipeline

| Step   | Code                                                                                                        |
|--------|-------------------------------------------------------------------------------------------------------------|
| Plan   | Options are Optional and Computed with `UseStateForUnknown`, except list items and conflicting options.      |
|        | `UserConfigItemsPlanModifier` plans lists and sets of objects, `IPFilterPlanModifier` plans `ip_filter*`.   |
|        | `Data.UserConfigChanges` tells the update which options change.                                              |
| Update | `modifiers.ExpandUserConfig`: `protocore.KeepConfigured` sends the configured options only, every time.     |
|        | Create-only options are dropped, an empty block isn't sent, an empty `ip_filter` needs a confirmation.       |
| Read   | `modifiers.FlattenUserConfig`: the state gets the API value of each field the plan or state has.            |
|        | A list item keeps those fields only, a set item and a list of scalars are kept whole.                        |

Terms: an option is a field of the user config object or of a nested object block.
An item is an element of a list or set of objects, e.g., a `tables` block. Unset means zero, i.e., `""`, `0`,
`false` or `[]`, or the API default. "Remote" is what the API keeps after the update.

### Options

| Id  | Change                                               | Plan                   | Sent             | Remote           |
|-----|------------------------------------------------------|------------------------|------------------|------------------|
| O1  | Define, e.g., `foo = true`                           | the value              | the value        | the value        |
| O2  | Change, e.g., `true -> false`, `5 -> 0`, `"a" -> ""` | the value              | the value        | the value        |
| O3  | Remove, any value, the API default or not            | no diff                | nothing          | kept             |
| O4  | Configured, changed outside Terraform                | the config value       | the value        | restored         |
| O5  | Not configured, changed outside Terraform            | no diff, the new value | nothing          | kept             |
| O6  | Unknown, e.g., another resource's attribute          | unknown                | the value        | the value        |
| O7  | Never set, another option changes                    | unknown                | nothing          | kept             |
| O8  | Create-only, e.g., `admin_password`, changed         | replace                | on create only   | the new resource |
| O9  | Create-only, removed                                 | no diff                | nothing          | kept             |
| O10 | Dotted API name, e.g., `pg_stat_statements__dot__track` | the value           | `pg_stat_statements.track` | the value |
| O11 | Remove the whole block, e.g., `pg_user_config`       | the state drops it     | nothing          | kept             |
| O12 | Changed under `ignore_changes`                       | no diff                | the state value  | kept             |

O3: SDKv2 did the same. Its schema descriptions warn: "Options that you add cannot be removed later".
To reset an option, set it to the API default explicitly.

O7: `UseStateForUnknown` keeps a null state as unknown, so an update plans the options the state never had as
"known after apply". The read leaves them null: the state doesn't have them.

O12: the edit alone plans nothing. The apply for another change gets the raw config with the edit, but only
an option that differs in the plan is a change: a state-only change, e.g., the timeouts, is no API call,
and an update sends the planned value.

### Nested object blocks

| Id  | Change                                  | Plan               | Sent           | Remote |
|-----|-----------------------------------------|--------------------|----------------|--------|
| N1  | Remove, e.g., `public_access`           | the state drops it | nothing        | kept   |
| N2  | Empty, e.g., `public_access {}`         | the empty block    | nothing        | kept   |
| N3  | An option of the block                  | as the options     | the block's configured options | merged |

### Lists and sets of scalars

| Id  | Change                       | Plan          | Sent     | Remote   |
|-----|------------------------------|---------------|----------|----------|
| L1  | Define or change             | the value     | the list | replaced |
| L2  | Reorder a list               | the new order | the list | replaced |
| L3  | Reorder a set                | no diff       | nothing  | kept     |
| L4  | Remove                       | no diff       | nothing  | kept     |
| L5  | Set to `[]`                  | `[]`          | `[]`     | cleared  |

### IP filters

`ip_filter`, `ip_filter_string` and `ip_filter_object` set the same API field.

| Id  | Change                                                  | Plan                          | Sent            | Remote  |
|-----|---------------------------------------------------------|-------------------------------|-----------------|---------|
| F1  | Remove the default list, `0.0.0.0/0` with or without `::/0` | no diff, a block: dropped | nothing         | kept    |
| F2  | Remove another list                                     | `[]`, a block: dropped        | `ip_filter: []` | cleared |
| F3  | F2 without `AIVEN_ALLOW_IP_FILTER_PURGE`                | as F2                         | the apply fails | kept    |
| F4  | Switch `ip_filter_string` to `ip_filter_object`         | the new option, the old one unknown unless it has the same networks | the new option only | replaced |

### Lists and sets of objects

Removing the last block of a list drops it from the state and sends nothing: the remote keeps the list.
The update sends every configured list whole, so an item without a removed field changes the remote.

| Id  | Change                                                        | Plan                         | Sent                | Remote        |
|-----|---------------------------------------------------------------|------------------------------|---------------------|---------------|
| B1  | Remove every block, e.g., `tables`                            | the state drops it           | nothing             | kept          |
| I1  | Add an item                                                   | the config                   | the list            | replaced      |
| I2  | Remove a field set in the state, e.g., `description = "office"` | unknown                    | the item without it | the default   |
| I3  | Remove a field the state has unset                            | no diff                      | the state value     | the same      |
| I4  | I3 with a zero that isn't the API default, the item changes   | unknown                      | the item without it | the default   |
| I5  | Another item changes                                          | this item as unchanged       | the list            | the same item |
| I6  | List: an item moves                                           | its own state                | the list            | replaced      |
| I7  | Set: reorder                                                  | no diff                      | nothing             | kept          |
| I8  | Unknown field                                                 | unknown                      | the value           | the value     |
| I9  | Unknown match: a list item's required scalar, a set item's scalar | the removed fields unknown if a state item is left | the item | the value |
| I10 | A nested list or object of the item loses a field             | unknown                      | the item without it | the default   |
| I11 | Remove a nested block of the item                             | null                         | the item without it | cleared       |
| I12 | A field the state has, changed outside Terraform              | the config, or unknown if removed | the item       | restored      |
| I13 | A field the state doesn't have, changed outside Terraform: list | no diff                    | nothing             | kept          |
| I14 | A field the state doesn't have, changed outside Terraform: set  | unknown                    | the item without it | the default   |
| I15 | An item added outside Terraform                               | the item removed             | the list            | replaced      |
| I16 | An item removed outside Terraform                             | the item added               | the list            | restored      |

I3: SDKv2 stored a zero or the API default for an unset field. Keeping it avoids a diff after the upgrade.
The update sends it, so the API keeps its value, or rejects a zero below a minimum.

I4: `producer_request_required_acks = 0` turns off acknowledgements, the default `-1` turns them on.
The plan can't tell a removed explicit zero from one SDKv2 stored, so it keeps the zero until the item changes:
then the update sends the item anyway, and leaving the zero out restores the default.
After a refresh the state zero is the API value, so it's a removed explicit zero, or the API's own.

I5: the update sends an unchanged item as its state, which the API already has.

I6: a list item gets the first state item left with its required scalars, e.g., a table's `name`, `group_name` and
`data_format`. An item without a match, e.g., a renamed table, is new, see I1. Items without required scalars match
by index.

I7, I9: a set item gets the first state item with its known configured scalars, preferably one without a removed
field. With an unknown scalar, apply may match any state item or none.

I13, I14: a read keeps the fields the state has. A list item drops the others, a set item keeps them all.
An item upgraded from SDKv2 has every field, so I12 applies to it. In I13, the next update of the list sends the
item without the field, which restores the default.

I15, I16: a read keeps the items the API returns, so the plan shows the difference with the config.

### Create, import and upgrade

| Id  | Case                 | Plan                               | Sent                       |
|-----|----------------------|------------------------------------|----------------------------|
| C1  | Create               | the config, the unset options unknown | the config, create-only options too |
| C2  | Import               | the configured options, as added   | the configured options     |
| C3  | Upgrade from SDKv2   | no diff, a block the config doesn't have: dropped | nothing     |

C3: SDKv2 stored every option the API returned, the defaults too, and zeros for unset item fields.
O5 and I3 keep them, so they have no diff. Blocks can't be Computed: the first plan drops the ones SDKv2 stored
and the config doesn't have, a change of the state only, see N1 and O11. An item field with an undocumented API
default would plan unknown, see I2: add the default to the definition.

### SDKv2

SDKv2 built the update from the config only, and stored every option the API returned.
Its diff suppressor hid a removed option's zero, so a removal was neither planned nor sent.
It sent every configured list on each update, so a field removed from an item reset on the next update of
anything, without a diff. This provider resets it with a diff, when the item changes, see I4.
