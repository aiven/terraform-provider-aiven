### Fixed

- `aiven_service_integration`: a field removed from a list block, e.g., `producer_request_required_acks = 1` from a `clickhouse_kafka_user_config` table, returns to the API default. The plan showed no change, and the API kept the value. A removed `0` still shows no change until its table changes otherwise: to reset it alone, set it to `-1`.
- `aiven_byoc_aws_entity`: removed `tags` are cleared, the API kept them.
- `aiven_service_integration`: a `databases` block added to or removed from `clickhouse_postgresql_user_config` is applied when every block left is empty, e.g., `databases {}`. The apply sent nothing, and the next plan showed the change again.
- A user config option edited under `ignore_changes` no longer causes an API call when the apply changes only the `timeouts`.
