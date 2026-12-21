### Fixed

- `aiven_kafka_topic`: recreating a topic under the same name now waits for the old topic to disappear and avoids a timeout if the client retries a successful create request.
- `aiven_kafka_topic`: an update that times out on a conflict reports the conflict.
