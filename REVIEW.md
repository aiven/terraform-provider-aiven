# Review guidelines

Rules for reviewers, human or AI. Check a finding against them before posting it.

## No guard against other clients

The provider guards races inside one process only: with `alreadyExists: conflict`, two Terraform
resources with the same identity conflict. It ignores other clients doing the same thing at the same time, e.g. another
Terraform run, the Console or the CLI creating the same topic. Calls take time, and caches and
eventual consistency hide changes, so such a race can't be detected reliably. See
[Design decisions](PROTOCORE.md#design-decisions).

Don't flag a race that needs another client to act between two calls of one operation, e.g.:

- Create reads the resource, finds nothing, then gets "already exists": it adopts the resource
  as its own, even if another client made it in between.
- The calls of Create after that 409, e.g. a password reset, change the adopted resource.
- An adopted resource is saved like a created one, also when the refresh after it fails.

Do flag a race between two `conflict` resources with the same identity in one configuration,
or one caused by the provider's own retry.
