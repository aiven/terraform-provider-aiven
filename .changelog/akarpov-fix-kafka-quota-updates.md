### Action required

- `aiven_kafka_quota` checks limits during planning. Omit an unused `client_id`. Use a non-empty ID when specified, non-negative byte rates and a `request_percentage` from 0 to 100. At least one rate must be positive.

### Fixed

- `aiven_kafka_quota` rejects imports without a user or client ID. A missing Kafka service no longer blocks refresh. Retrying an unconfirmed write updates the quota in place without deleting it first.
