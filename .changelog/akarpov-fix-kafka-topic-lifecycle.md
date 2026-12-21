### Fixed

- `aiven_kafka_topic`: recreating a topic under the same name now waits for the old topic to disappear.
- `aiven_kafka_topic`: an update that times out on a conflict reports the conflict.
