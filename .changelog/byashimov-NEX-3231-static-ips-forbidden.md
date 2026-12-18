### Fixed

- `aiven_grafana`, `aiven_pg`: a token that can't list static IPs, e.g., with `role:project:admin`, can plan and apply a service. The read keeps `static_ips` from the state. An import, the data sources and changes to `static_ips` still need a token that can list static IPs.
