### Action required

- `aiven_kafka_schema` blocks replacements that would permanently delete schema history. If any live version has references, register and verify a new subject separately. Review dependencies before explicitly removing the old subject.

### Fixed

- `aiven_kafka_schema` checks known schemas without references before replacement, using the destination registry when available.
- `aiven_kafka_schema` respects `ignore_changes` on the compatibility level. If an unchanged compatibility override has drifted since planning, create a new plan before registering a version.
- `aiven_kafka_schema_configuration` leaves the global compatibility level unchanged when only a timeout changes.
