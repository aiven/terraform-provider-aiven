### Fixed

- `aiven_flink_application_deployment` and `aiven_flink_jar_application_deployment`: destroy fails at once with the API's error when reading the deployment fails with anything but a 404, instead of retrying until the delete timeout.
- Plugin Framework resources: the powered-off service error names the project and service to power on.
