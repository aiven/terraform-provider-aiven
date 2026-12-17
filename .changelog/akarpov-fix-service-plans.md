### Fixed

- `aiven_pg` and `aiven_grafana` keep the existing service when you add empty fork options to a service without a fork source or restore the same source.
- `aiven_pg` and `aiven_grafana` restore existing settings on import so Terraform can apply `ignore_changes` to the first plan.
- `aiven_pg` and `aiven_grafana` avoid powering on a stopped service when only cleaning up state for ignored options or a previously removed encryption key.
- `aiven_pg` keeps connection details known for a running service when only the backup schedule, additional backup regions or logging change.
- `aiven_service_integration_endpoint` skips updates triggered only by ignored settings and a timeout change.
