# ProtoCore: one manifest for Terraform, the CLI and MCP

Status: draft. Ticket: NEX-3144.

One manifest per resource (`definitions/*.yml`) drives three tools: the Terraform provider,
the `aiven` CLI and an MCP server. The CLI and MCP are agent tooling: built for AI agents
first, and secure by default. This document describes the architecture they share. The CLI
and MCP designs follow in their own documents.

## Terminology

```
                  ╭─ adapters ─────────╮   ╭─ protocore ────────────────╮
                  │  ╭───────────╮     │   │                            │
               ╭──┼─▶│    cli    │──╮  │   │               ╭─────────╮  │
╭───────────╮  │  │  ╰───────────╯  │  │   │  ╭───────╮    │ • kafka │  │   ╭──────────────╮
│     ai    │──┤  │  ╭───────────╮  ├──┼───┼─▶│  hub  │◀───│ • pg    │◀─┼───│ openapi.json │
╰───────────╯  ╰──┼─▶│    mcp    │──┤  │   │  ╰───────╯    │ • mysql │  │   ╰──────────────╯
                  │  ╰───────────╯  │  │   │               ╰─────────╯  │
╭───────────╮     │  ╭───────────╮  │  │   │                            │
│ terraform │─────┼─▶│ terraform │──╯  │   ╰────────────────────────────╯
╰───────────╯     │  ╰───────────╯     │
                  ╰────────────────────╯
```

- **ProtoCore** is what every tool shares. It imports no tool's code, and has two parts:
  - The **resources** are generated from `openapi.json` and the definitions: a package
    per resource, e.g. `kafka_topic`, with its schema, views, hooks and behavior.
  - The **hub**, `protocore.Hub` in `internal/protocore`, is what every adapter
    connects to. It runs the resources for a tool: the lifecycle, resource data, waits,
    conflicts and errors.
- **Adapters** connect a tool to ProtoCore: the CLI, MCP and Terraform are adapters. They
  turn the tool's input into resource data, and the hub's results and errors into the
  tool's output, e.g. `internal/adapters/terraform` for plans, state and diagnostics.

## Goals

- One manifest gives the Terraform resource, the CLI commands and the MCP tools.
- The same input gets the same validation verdict in all three tools.
- Terraform behavior is unchanged: same attributes, types, plans and state. Only
  descriptions change.
- The CLI and MCP link no Terraform code. Of HashiCorp's modules, only `go-retryablehttp`
  and `go-cleanhttp` are allowed: the Aiven Go client uses them.

## Non-goals

- A server or daemon between the CLI and the Aiven API.
- Replacing the `avn` CLI.
- SDKv2 resources in the CLI and MCP.

## Architecture

```
definitions/*.yml + OpenAPI
        │ task generate
        ▼
internal/plugin/service/<name>      schemas, views, hand-written hooks
internal/plugin/modifiers           request and response modifiers
        │
        ▼
internal/protocore                  the hub, schema, resource data, lifecycle, waits, errors
   └─ internal/adapters/terraform   Terraform types, diagnostics, plan, state, import
```

Imports point down only. `internal/protocore` imports no tool's code, so a tool other than
Terraform can run the resources without linking Terraform.

The move is incremental, and Terraform behavior stays the same at each step:

1. **Packages.** The files of `internal/plugin/adapter` that import no Terraform code, the
   schema, the API errors and pagination, move to `internal/protocore`; the rest moves to
   `internal/adapters/terraform`. Code moves without changes.
2. **Lifecycle.** Create, read, update, delete and their waits move from the Terraform
   adapter into the hub, on Terraform-free resource data. The adapter converts Terraform's
   plan and state to it. The modifiers move to `internal/plugin/modifiers` with it: they
   take resource data, which imports Terraform until this step.
3. **Terraform-only code.** Each service package keeps its neutral half; its Terraform
   schema, options and hooks move to a `tf/` subpackage. A test checks that the neutral
   packages link no Terraform code.

TODO: move `internal/plugin/service` and `internal/plugin/modifiers` to `protocore`. "Plugin"
names the Terraform plugin, which they no longer are.

## Design decisions

Check every design against these.

- **One tool per process.** A process runs as the Terraform provider, the CLI or the MCP
  server, never two of them. The tool builds one hub, which every resource shares with
  its client and cache. Process-wide state belongs to that one tool.
- **One credential per process.** The process-wide state assumes one API token. A hosted
  MCP over HTTP with OAuth serves many users and breaks this. A hub built per call, with
  the caller's API client, keeps that state per credential.
- **Caches live as long as a hub:** a Terraform run, a CLI command or an MCP tool call.
  A test binary runs many Terraform runs in one process. Services are the exception: a
  running one is trusted for 30 seconds, and a powered-off one isn't cached, so powering it
  on takes effect at once.
- **No guard against other clients.** From its start to its end, a process ignores anyone
  else doing the same thing, e.g. creating the same topic. Calls take time, and caches and
  eventual consistency hide changes, so such a race can't be detected reliably. Races
  inside the process are guarded: two Terraform resources with the same identity conflict.
- **The manifest is the only source of behavior.** A tool adds no rules of its own, so the
  same input gets the same verdict everywhere.
