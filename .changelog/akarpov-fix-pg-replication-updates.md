### Fixed

- `aiven_pg` allows the service to update an omitted `pg.synchronous_commit` or `synchronous_replication` when you change the other setting.
- `aiven_pg` skips the service update when only removing a creation-time replica integration from state.
- `aiven_pg_user` respects `ignore_changes` on `pg_allow_replication` when confirming an update.
