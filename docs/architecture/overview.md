# Architecture Overview

What garam is, the units it ships, what each reaches, and what it
leaves to garam-server.

garam is what runs on a user's side of a workflow management product in
which people and autonomous bots work on a shared plan: the desktop
app, the client CLI, the runtime that runs bots, the connectors that
place them, and the API specifications and libraries those share
([ADR-0334](./adr/0334-garam-is-the-public-repository-of-what-runs-on-a-users-side-and-garam-server-takes-it-by-version.md)).
The server that holds identity, organizations, authorization and the
message queue, its web console and its deployment are the private
repository garamsh/garam-server, which takes `api/` and the libraries
here by version.

## Contents
- In scope
- Out of scope
- The base and its services
- Units
- Core abstractions
- Decisions
- Non-functional goals

## In scope

- **A person's PC running their bots.** The desktop app holds the
  records one person and their bots share on one computer, wakes a bot
  and checks every message it passes
  ([desktop-hub.md](./desktop-hub.md),
  [ADR-0219](./adr/0219-the-first-release-is-a-local-hub-in-the-desktop-core-that-treats-bots-and-the-owner-as-participants.md)),
  and reaches garam-bot's daemon on the PC and the person's account on
  garam-server by two paths that never meet
  ([desktop-app.md](./desktop-app.md),
  [ADR-0202](./adr/0202-the-desktop-app-is-a-wails-application-in-garam-desktop-with-a-go-core-and-two-clients-that-never-meet.md)).
- **A person, or a bot, using garam-server from a terminal.** The one
  client CLI signs a person in by the device grant and derives its
  commands from `api/openapi.yaml` ([cli.md](./cli.md),
  [ADR-0133](./adr/0133-garam-is-the-one-client-cli-and-carries-every-services-commands-from-garam-cli.md),
  [ADR-0120](./adr/0120-a-person-signs-the-cli-in-by-the-device-grant-and-holds-a-server-side-session-as-a-bearer.md)).
- **Running a bot.** garam-bot, under `bot/`, runs a bot with a
  harness (Claude Code, Codex) in an isolated workspace, from files or
  Kubernetes objects, with or without garam-server; its operator runs
  bots on a cluster
  ([ADR-0218](./adr/0218-garam-absorbs-garam-bot-under-bot-and-the-daemon-boundary-becomes-a-module-boundary.md),
  [ADR-0179](./adr/0179-garam-renames-agent-to-bot-and-agent-means-the-harness.md),
  `bot/README.md`).
- **Placing an organization's bots.** An organization's bots run on a
  cluster it registered, by garam-bot's connector
  `bot/operator/cmd/connector`; garam runs no cluster for it
  ([ADR-0350](./adr/0350-garam-ships-no-default-bot-cluster-and-no-connector-module.md), [adapter.md](./adapter.md), [bots.md](./bots.md)).
- **The API contract.** `api/openapi.yaml` and `api/machine.yaml` are
  the source of truth for every operation garam-server serves, and the
  clients here generate from them
  ([api-surface.md](./api-surface.md),
  [ADR-0004](./adr/0004-openapi-first-api.md),
  [ADR-0019](./adr/0019-machine-openapi-spec.md)).
- **One identifier across every resource**, the GRN, in `lib/grn/`
  ([grn-model.md](./grn-model.md)).
- **One install.** `make package` builds the `garam` package carrying
  the desktop app and garam-bot's daemon together
  ([ADR-0217](./adr/0217-one-garam-package-carries-the-desktop-app-the-connector-and-the-daemon.md),
  `packaging/README.md`).

## Out of scope

- **The server.** Sign-in, users, organizations, authorization, the
  message queue, audit, the machine listener's implementation, the
  model gateway's implementation, the web console and the site are
  garam-server's, and so are their documents. A document here states
  what a unit here relies on of them through `api/`, and nothing of
  how garam-server implements it.
- **garam's deployment.** The chart, the local stack and the images
  garam-server runs are garam-server's.
- **A PC connector.** garam ships none: a PC is not a place garam
  places an organization's bots on
  ([ADR-0331](./adr/0331-a-pc-is-not-a-place-garam-places-an-organizations-bots-on-and-garam-ships-no-host-connector.md)).
- **The cluster's connector** is garam-bot's,
  `bot/operator/cmd/connector`; garam has none of its own.

## The base and its services

**Decided, not built**
([ADR-0475](./adr/0475-a-task-its-questions-and-the-inbox-are-garams-own-cowork-is-the-first-service-over-them-and-a-task-holds-a-page-by-a-link-alone.md)).
garam is the base and every organization has it: people, bots,
permissions, chat, tasks, questions, the Inbox, approvals, automations
and connectors. A service is what an organization turns on over it, and
Cowork is the first, which every organization has
([ADR-0521](./adr/0521-a-task-has-up-to-five-helpers-who-never-finish-it-a-documents-readers-see-the-line-of-a-task-made-in-it-and-every-organization-has-cowork.md)).
Until this is built a task is a Cowork page.

## Units

The layout is [structure.md](./structure.md)'s; this names what each
unit is responsible for.

- `api/` — the specifications and the return-path vectors.
- `garam-desktop/` — the desktop app: its Go core, its page and the
  engine bundle its core embeds.
- `garam-cli/` — the `garam` binary.
- `bot/` — garam-bot: the runtime and `garam-bot daemon`, its published
  interfaces under `bot/api`, and its operator under `bot/operator`.
- `lib/platform-sdk-go/` and `lib/platform-sdk-ts/` — the clients
  generated from `api/`.
- `lib/session/` — the person's session the CLI and the desktop app
  share.
- `lib/skilltext/` — the rules of a skill's text.
- `lib/grn/` and `lib/errorx/` — the identifier and the typed errors.
- `lib/pluginregistry/` — a workspace plugin's versions and garam's
  default plugin list.
- `lib/design/` — the design package the web pages share, and the
  Cowork screens both apps mount.
- `skills/` — garam's list of public skills.
- `packaging/` — the `garam` package.

## Core abstractions

| Type | Package | Responsibility |
|------|---------|----------------|
| `grn.GRN` | `lib/grn` | resource identifier (value type) |
| `errorx.Error` | `lib/errorx` | typed error with kind |

Every other type a unit declares is that unit's, and its own document
names the ones it rests on.

## Decisions

| Decision | Where |
|----------|-------|
| garam holds what runs on a user's side; garam-server takes it by version | [ADR-0334](./adr/0334-garam-is-the-public-repository-of-what-runs-on-a-users-side-and-garam-server-takes-it-by-version.md) |
| The OpenAPI specification is the API's source of truth | [ADR-0004](./adr/0004-openapi-first-api.md) |
| The machine listener has a specification of its own | [ADR-0019](./adr/0019-machine-openapi-spec.md) |
| `garam` is the one client CLI | [ADR-0133](./adr/0133-garam-is-the-one-client-cli-and-carries-every-services-commands-from-garam-cli.md) |
| The CLI signs in by the device grant and holds a session as a bearer | [ADR-0120](./adr/0120-a-person-signs-the-cli-in-by-the-device-grant-and-holds-a-server-side-session-as-a-bearer.md) |
| A bot is the execution unit; an agent is the harness it uses | [ADR-0179](./adr/0179-garam-renames-agent-to-bot-and-agent-means-the-harness.md) |
| The desktop app is a Wails application with two clients that never meet | [ADR-0202](./adr/0202-the-desktop-app-is-a-wails-application-in-garam-desktop-with-a-go-core-and-two-clients-that-never-meet.md) |
| One `garam` package carries the desktop app and the daemon | [ADR-0217](./adr/0217-one-garam-package-carries-the-desktop-app-the-connector-and-the-daemon.md) |
| garam-bot is merged under `bot/` | [ADR-0218](./adr/0218-garam-absorbs-garam-bot-under-bot-and-the-daemon-boundary-becomes-a-module-boundary.md) |
| The first release is a local hub in the desktop core | [ADR-0219](./adr/0219-the-first-release-is-a-local-hub-in-the-desktop-core-that-treats-bots-and-the-owner-as-participants.md) |
| garam is the base, and Cowork the first service over it (not built) | [ADR-0475](./adr/0475-a-task-its-questions-and-the-inbox-are-garams-own-cowork-is-the-first-service-over-them-and-a-task-holds-a-page-by-a-link-alone.md) |
| garam ships no default cluster and no `connector/` module | [ADR-0350](./adr/0350-garam-ships-no-default-bot-cluster-and-no-connector-module.md) |
| A PC is not a place, and garam ships no host connector | [ADR-0331](./adr/0331-a-pc-is-not-a-place-garam-places-an-organizations-bots-on-and-garam-ships-no-host-connector.md) |

## Non-functional goals

- **Transport-agnostic errors** — `errorx` flows over HTTP, gRPC and
  the CLI without translation at the source.
- **Testable in isolation** — a boundary declares what it depends on,
  and unit tests substitute at module boundaries.
- **Reproducible generation** — generated code is committed; each
  module that generates answers `make gen` and `make check-gen`, and CI
  fails on drift.
