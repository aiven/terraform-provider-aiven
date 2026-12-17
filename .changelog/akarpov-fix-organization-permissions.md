### Action required

- `aiven_organization_permission` requires one `permissions` block per user or group. Combine all grants for each principal. After a successful write followed by a failed read, verify and import the grants before retrying.

### Fixed

- `aiven_organization_permission` prevents two resources from claiming the same set of grants in one apply. A failed confirmation no longer schedules a replacement that would revoke all direct grants.
