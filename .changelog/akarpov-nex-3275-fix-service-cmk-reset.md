### Fixed

- `aiven_grafana` and `aiven_pg` now record the all-zero UUID for `cmk_id` in Terraform state when no customer-managed key is attached. If this is the only planned change, a stopped service stays off.
