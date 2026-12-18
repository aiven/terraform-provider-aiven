### Fixed

- `aiven_grafana`, `aiven_pg`: a token that can't list static IPs, e.g., with `role:project:admin`, can plan and apply a service without `static_ips`. The read lists static IPs only when the state has some, or on an import, so it doesn't detect static IPs associated outside Terraform with a service that has none.
