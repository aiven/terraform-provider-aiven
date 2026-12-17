### Fixed

- `aiven_organization_application_user_token` keeps the token prefix and the one-time token value when a timeout changes, even if the subsequent read fails.
- `aiven_governance_access` (beta) applies timeout changes without reading the access request again.
