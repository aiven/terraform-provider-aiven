### Fixed

- `aiven_kafka_user`, `aiven_mysql_user`, `aiven_opensearch_user`, `aiven_pg_user` and `aiven_valkey_user`: changing other fields, e.g. `timeouts`, `valkey_acl_keys`, `pg_allow_replication` or `authentication`, no longer resets an auto-generated password. Removing `password` keeps the current one too.
- `aiven_kafka_user`, `aiven_mysql_user`, `aiven_opensearch_user`, `aiven_pg_user` and `aiven_valkey_user`: a password changed outside Terraform is detected. The refresh kept the old one in the state.
  * A password set directly in PostgreSQL, MySQL or Valkey, e.g. with `ALTER USER`, is unknown to the API, so `password` is null in the state.
- `aiven_kafka_user`, `aiven_mysql_user`, `aiven_opensearch_user`, `aiven_pg_user` and `aiven_valkey_user`: a user whose password the API rejected on create is replaced by the next apply. It failed with `already exists` before.
