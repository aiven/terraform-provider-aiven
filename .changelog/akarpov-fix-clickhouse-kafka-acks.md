### Fixed

- `aiven_service_integration` keeps Kafka acknowledgement settings with the correct ClickHouse table when you reorder or remove tables. To reset `producer_request_required_acks` without other table changes, set it to `-1` explicitly.
