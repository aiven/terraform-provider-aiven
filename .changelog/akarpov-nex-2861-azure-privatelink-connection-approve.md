### Action required

- `aiven_azure_privatelink_connection_approval` no longer trusts certificates configured only through `AIVEN_CA_CERT`. If you rely on it, add the CA to the system trust store where Terraform runs before upgrading. On Linux, you can also point `SSL_CERT_FILE` to a CA bundle that includes it.

### Improved

- `aiven_azure_privatelink_connection_approval` now uses the Plugin Framework. The import ID remains `PROJECT/SERVICE_NAME`. See [Plugin Framework migration](https://registry.terraform.io/providers/aiven/aiven/latest/docs/guides/upgrade-guide-v3-to-v4#plugin-framework-migration) in the upgrade guide.
  * `private_endpoint_id` is optional. Set it to the ARM ID of the intended Azure private endpoint. Discovery, import and writes still require exactly one connection. Without the ID check, Terraform can approve the wrong endpoint if it is the only one Aiven lists.
  * You can now change `endpoint_ip_address` in place on an `active` connection managed by this resource. Creating an approval cannot overwrite an active connection's IP. Omitting the address keeps the current IP.
  * Approval and activation require a private IPv4 address (RFC 1918). Terraform now validates new or changed addresses before approval, even if they become known only during apply. Unchanged values retained by `ignore_changes` are not revalidated.
  * A different endpoint requires a new approval. Set both `private_endpoint_id` and `endpoint_ip_address` from the new endpoint. Once Aiven lists only that endpoint, run `terraform apply -replace=ADDRESS` for the approval resource.
  * An endpoint recreated under the same name can retain its previous IP. [Synchronize Aiven with Azure](https://registry.terraform.io/providers/aiven/aiven/latest/docs/resources/azure_privatelink_connection_approval). If Aiven reports `pending-user-approval` with the previous IP, Terraform can warn and plan no changes. Verify the endpoint and set its IP before replacing the approval. Changing the IP of a pending connection can also trigger approval.
  * During creation, the provider requests discovery immediately and then about once a minute while waiting for the endpoint. SDKv2 requested it on every poll. Short `create` timeouts may expire before the next request.
