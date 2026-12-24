### Fixed

- Plugin Framework resources without an update API: changing only `timeouts` no longer runs an update, it only saves the new values in the state. The update read the resource again and lost the values the API returns only on create, e.g. `full_token` of `aiven_organization_application_user_token`.
