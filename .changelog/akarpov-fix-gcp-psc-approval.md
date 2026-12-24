### Action required

- `aiven_gcp_privatelink_connection_approval` imported before upgrading needs `psc_connection_id` in the configuration if approval is still pending and the service has multiple connections. Use the ID from the intended Google forwarding rule. Existing approvals need no changes.

### Fixed

- `aiven_gcp_privatelink_connection_approval` now warns and rechecks the connection list for at least 10 seconds before approving without an explicit PSC connection ID. This reduces the risk of approving the wrong endpoint while a new connection is becoming visible.
