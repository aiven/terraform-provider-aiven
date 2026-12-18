### Improved

- `aiven_clickhouse_role`, `aiven_clickhouse_grant`: a token with the `read_only` permission can run `terraform plan`, without `service:data:write`.

### Fixed

- `aiven_clickhouse_role`: a role deleted outside Terraform is removed from the state.
- `aiven_clickhouse_role`, `aiven_clickhouse_grant`: a deleted service removes them from the state instead of failing the refresh.
