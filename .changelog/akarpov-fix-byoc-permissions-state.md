### Fixed

- `aiven_byoc_permissions` (beta) keeps permissions in Terraform state after a successful write so that `destroy` can revoke them. Terraform warns if it cannot confirm the requested accounts and projects.
