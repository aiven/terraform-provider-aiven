### Fixed

- `terraform show -json` can read older `aiven_pg` resource and data source state containing `pg_qualstats` before the first refresh. The field remains read-only.
