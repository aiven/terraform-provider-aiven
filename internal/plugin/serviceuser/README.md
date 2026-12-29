# Service user passwords

What the provider sends and stores for the password of `aiven_kafka_user`, `aiven_mysql_user`,
`aiven_opensearch_user`, `aiven_pg_user` and `aiven_valkey_user`.
`aiven_clickhouse_user` has its own API and rules.

The configuration has `password`, or `password_wo` with `password_wo_version`, or neither.
With neither, the API generates the password.

A unit test case named after each row id proves the row.

## API behavior

- Create accepts no password and generates one.
- A reset (`reset-credentials`) sets the given password, or generates one if none is given.
- The API returns null while its password differs from the one in the service:
  - for a short time after a create or a reset, because they synchronize with a delay
  - after someone sets the password directly in PostgreSQL, MySQL or Valkey, e.g., with `ALTER USER`
- With `AIVEN_INCLUDE_SECRETS=false`, the API returns a redacted password.

## Create

The provider creates the user, then resets the password if the configuration requires it.

| Id | Configuration                             | Reset                              | `password` in the state |
|----|-------------------------------------------|------------------------------------|-------------------------|
| C1 | No password                               | none                               | the generated password  |
| C2 | `password`                                | with `password`                    | the configured password |
| C3 | `password_wo`                             | with `password_wo`                 | null                    |
| C4 | MySQL `authentication` without a password | the API generates another password | the generated password  |

C1, C2, C4: while the API returns null, the read repeats, until the create timeout.

If the reset fails or the read times out, the state has the user as tainted, and the next apply replaces it.
A user that existed before the create isn't stored after a failed reset: it can be someone else's.

## Update

The provider sends a password only with a reset.

| Id | Change                                   | Sent                                              | `password` in the state |
|----|------------------------------------------|---------------------------------------------------|-------------------------|
| U1 | Set or change `password`                 | `password`                                        | the configured password |
| U2 | Set `password_wo`, or change its version | `password_wo`                                     | null                    |
| U3 | Remove `password_wo` and its version     | a reset without a password, the API generates one | the generated password  |
| U4 | Change MySQL `authentication`            | `authentication` and the current password         | unchanged               |
| U5 | Remove `password`                        | nothing, because the field is Computed            | unchanged               |
| U6 | Change any other field, e.g., an ACL     | the changed field, without a reset                | unchanged               |

U1, U3, U4: while the API returns null, the read repeats, until the update timeout.
After a timeout, the state has the planned password, and the next refresh stores what the API returns.

U4: the current password is the configured one, or the one in the state. If there is none, or it is
redacted, the API generates one, which replaces a password set in the service.

U5, U6: without a configured `password`, the provider stores what the API returns, as on refresh.
It doesn't repeat the read on null: the password was set in the service, and the API never returns it.

## Refresh

The first matching row applies.

| Id | Case                                | `password` in the state                           |
|----|-------------------------------------|---------------------------------------------------|
| R1 | The user has `password_wo`          | null                                              |
| R2 | The API returns a password          | the returned password                             |
| R3 | The API returns a redacted password | unchanged, or the redacted value if there is none |
| R4 | The API returns null                | null                                              |

R4: the password was set in the service, so the one in the state no longer works.
The next plan depends on the configuration:

- **`password`:** the plan changes null to the configured password, and the apply resets it (U1).
- **Neither:** the plan doesn't change the user, and the password set in the service keeps working.
  Outputs and resources that used the generated password change to null.
  A string template with the password, e.g., a connection string, fails the plan: Terraform allows no null there.
  To get a known password again, configure `password` or `password_wo` (U1, U2).

With `password_wo`, the state is always null (R1), so Terraform doesn't notice a password set in the service.
To restore the configured one, change `password_wo_version` (U2).
