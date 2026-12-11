### Improved

- Most Plugin Framework resources whose identity is set in the configuration, e.g. `aiven_pg_user`, `aiven_kafka_topic` and `aiven_organization_user_group_member`: creating one that already exists, or a second one with the same identity in one configuration, fails with an "already exists" error before it changes anything. When the read finds nothing and the create still returns "already exists", e.g. on a retried request, the resource counts as created.
