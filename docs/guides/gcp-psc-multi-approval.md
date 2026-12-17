---
page_title: "GCP PSC multi-approval"
---

# GCP PSC multi-approval

We recommend setting `psc_connection_id` on `aiven_gcp_privatelink_connection_approval`
even if you expect only one Google Private Service Connect (PSC) endpoint. The ID selects
which connection to approve in Aiven. The IP address alone cannot identify it.

For example, you create a new endpoint while an older request is still pending.
Until the new endpoint appears in the connection list, the older request is the only
one visible. Without the ID, Terraform could approve the older request with the new
endpoint's IP address.

## Approve one connection

Use the PSC connection ID from the consumer's forwarding rule and the internal IPv4
address reserved for that rule. The reference to the rule creates the Terraform
dependency, so you don't need an explicit `depends_on`.

```hcl
resource "aiven_gcp_privatelink_connection_approval" "approval" {
  project           = var.aiven_project
  service_name      = aiven_kafka.kafka.service_name
  psc_connection_id = google_compute_forwarding_rule.endpoint.psc_connection_id
  user_ip_address   = google_compute_address.endpoint.address
}
```

If another team manages the forwarding rule, ask them for its PSC connection ID
and internal IPv4 address. You can pass both as input variables.

## Approve multiple connections

Create one approval per endpoint. In this example, the forwarding rules and reserved
addresses use the same `for_each` keys so each ID is paired with its own IP address.

```hcl
resource "aiven_gcp_privatelink_connection_approval" "approval" {
  for_each = google_compute_forwarding_rule.psc

  project           = var.aiven_project
  service_name      = aiven_kafka.kafka.service_name
  psc_connection_id = each.value.psc_connection_id
  user_ip_address   = google_compute_address.psc[each.key].address
}
```

## What happens without a PSC connection ID

For a new approval, Terraform warns during planning if you omit `psc_connection_id`
or set it to `null` or `""`. If the ID depends on a forwarding rule being created
in the same apply, Terraform waits for the value before deciding whether to warn.

If the list contains multiple connections, Terraform stops and asks you to set
`psc_connection_id`. If the only entry is a pending connection, the provider
rechecks the list for at least 10 seconds. It approves the connection only if
every check returns the same single entry.

**The delay reduces the risk but cannot guarantee the right choice.** A new endpoint
can take longer than 10 seconds to appear. Set the ID to have the provider wait for
the intended connection.

## Approval lifecycle

Creation completes when Aiven has saved the approval and endpoint IP (`user-approved`). GCP acceptance,
DNS updates, and service configuration happen asynchronously. Terraform reads Aiven's saved connection
state. A read does not request a cloud refresh, which requires write permissions.

The Google API cannot change an endpoint IP after approval or set the IP of a connection already accepted
by GCP without an Aiven approval. To change the IP, recreate the consumer forwarding rule and pass its new
`psc_connection_id` to the approval resource. Replacing only the approval resource is insufficient.

Destroying the approval resource removes it from Terraform state only. To remove one connection,
delete its consumer forwarding rule. Deleting the parent `aiven_gcp_privatelink` resource removes
service-level PrivateLink and can disrupt other PSC connections for the service.

GCP acceptance is scoped to the consumer project. If several endpoints from the same project are pending,
GCP can accept a different endpoint from the one approved in Aiven. If a connection appears as
`connected` without an IP, recreate its consumer forwarding rule to approve it with an IP.

## Importing existing approvals

Include the PSC connection ID to select a specific connection. This is required
when the service has multiple connections.

```bash
terraform import aiven_gcp_privatelink_connection_approval.approval "<project>/<service_name>/<psc_connection_id>"
```

With `for_each`, include the endpoint key in the resource address. This command
imports the approval for the `orders` endpoint.

```bash
terraform import 'aiven_gcp_privatelink_connection_approval.approval["orders"]' "<project>/<service_name>/<psc_connection_id>"
```

For a single connection, you can also use `<project>/<service_name>` or import by
identity with `project` and `service_name`. The Terraform resource ID is always
`<project>/<service_name>`, with the PSC connection ID stored separately.

If approval is still pending, the provider honors the ID you specified during import.
If you imported the connection before upgrading and the service has multiple connections,
set `psc_connection_id` in your configuration before approving it. Already approved
connections need no changes.

## Troubleshooting

If Terraform reports `multiple privatelink connections found` or
`could not confirm a single GCP Private Service Connect connection`, check which
connections are visible in Aiven and match the ID to the intended Google forwarding rule.

```bash
avn service privatelink google connection list --project my-project my-service
```

Use the `psc_connection_id` column. The `privatelink_connection_id` column contains
Aiven's own identifier.
