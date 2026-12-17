### Fixed

- `aiven_kafka_topic` waits for deletion before reusing a topic name and keeps the name reserved during a slow create.
- `aiven_kafka_topic` retries updates during synchronization and partition reassignment, reports permanent conflicts promptly and retains the last error on timeout.
