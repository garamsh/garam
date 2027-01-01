# github.com/garamsh/garam/bot/api

garam-bot's public interfaces: the boundaries that implementations outside this repository take, each a versioned specification with a conformance suite (ADR 0031, ADR 0032).

This directory is a Go module of its own, so a consumer imports an interface without importing garam-bot. Each interface has its own directory and each version its own directory inside it, holding the normative specification (`README.md`), the conformance test list (`conformance.md`), and the schemas, Go types and conformance harness the specification names.

| Interface | Directory | Versions |
|---|---|---|
| 1. Declaration spec: Bot, Workspace | `declaration/` | `v1alpha1` |
| 2. Agent: the protocol between a bot's process and the adapter running its harness in the workspace | `agent/` | `v1alpha1` |
| 3. Workspace provider: the driver a program at an execution place makes and reaches workspaces through | `workspace/` | `v1alpha1` |
| 4. Control connection protocol: between garam's connection service and the connector a user's cluster runs | `cluster-connection/` | `v1alpha1`; `v1alpha2` adds the live channel |
| 5. Model gateway: retired (bot ADR 0096); a workspace reaches its model at its place's egress gateway, as interfaces 2 and 7 state | none | none |
| 6. Bot token: how a bot's process obtains its garam token from its place's connector | `bot-token/` | `v1alpha1` |
| 7. Workspace access: how a bot's process acquires its workspace, writes its token files and dials its adapter through its place's connector | `workspace-access/` | `v1alpha1` |
| 8. Tool proxy: how a workspace's harness calls a bot's MCP servers through its place's tool proxy with a short-lived token for each tool, and how the place's issuer obtains those tokens | `tool-proxy/` | `v1alpha1` |
| 9. Hosting: how a host of Bots takes the Bots its place assigns it and reports each one's availability and tasks | `hosting/` | `v1alpha1` |
| 12. Daemon local API: how a program on the same computer reads and drives `garam-bot daemon`'s place, over a Unix socket (ADR 0053) | `daemon/` | `v1alpha1` |

`publicaddr/` is no interface and states no requirement: it is the function that decides whether an address is a public destination, which implementations of interface 3's NET-1 and interface 8's SEC-4 in garam-bot decide it with.

`engineprograms/` is no interface and states no requirement either: it is the programs of the PC an engine's Bot runs from in the host sandbox and the folders it looks them up in, Claude Code's installer link below a home among them, which the daemon and the desktop app both decide what is installed with.

`tasktool/` is no interface and states no requirement either: it is the task tools a bot is served (garam ADR-0377 decision 13), their names, schemas, calls and the form of their answers, which each program that serves a bot its tools calls with the tasks of its own Cowork. `hubtool/` is the same for the tools beside them, for messages, the Cowork, comments and a bot's memory, with the words a refusal is told in (garam ADR-0389), and for those of an organization's connections how they are listed and what a bot is told of each end of a call (garam ADR-0483).

