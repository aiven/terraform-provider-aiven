### Fixed

- Plugin Framework resources: changing only `timeouts` no longer triggers an update, it only saves the new values in the state. The update could lose the values the API returns only on create, e.g. `full_token` of `aiven_organization_application_user_token`.
