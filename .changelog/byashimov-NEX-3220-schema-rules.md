### Improved

- Plugin Framework resources and data sources: field validation errors share one short wording that names the field, e.g. `plan: length must be at least 1` or `config[0].local_retention_bytes: requires retention_bytes`.
- Plugin Framework resources and data sources: the API's minimum and maximum also apply to decimal fields and to limits of zero or less, so a value out of range, e.g. `request_percentage = 150` in `aiven_kafka_quota`, fails at plan instead of at apply.
