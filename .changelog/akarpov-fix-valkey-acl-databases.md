### Action required

- `aiven_valkey_user` preserves an existing user's database access when you omit `valkey_acl_databases`. To remove the restriction, set `valkey_acl_databases = []` explicitly.

### Fixed

- `aiven_valkey_user` updates only the access control lists that changed.
