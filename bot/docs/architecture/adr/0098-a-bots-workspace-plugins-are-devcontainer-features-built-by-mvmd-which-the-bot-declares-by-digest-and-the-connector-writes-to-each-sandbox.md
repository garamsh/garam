# ADR 0098: A Bot's workspace plugins are devcontainer Features built by mvmd, which the Bot declares by digest and the connector writes to each Sandbox

> Status: accepted
> Date: 2026-12-17

Decided for garam#3001 by sauce on 2026-12-16, relayed by cupa, with the lead's decisions on the issue. mvmd's side is mvmd ADR 0122.

## Context

- A workspace's tools were whatever its image held. sauce decided that a workspace's tools are plugins in the first version: a small base image, and versioned extension layers chosen in a Bot's settings ("install plugin") and turned on and off while it runs.
- Workspaces with plugins are an organization's Bots on its cluster, in mvmd microVMs (bot ADR 0095). A desktop Bot runs in the PC's OS sandbox (ADR 0099) and uses the PC's own tools, so it has none.
- mvmd ADR 0122 makes a plugin an OCI artifact built from a devcontainer Feature, chosen by an annotation on the agent-sandbox `Sandbox`, with each plugin's state and the restart's word in annotations beside it.

## Decision

1. **A Bot declares its plugins in `spec.plugins`** (interface 1 release 0.15.0, PLUG-1): each entry a Feature's id as `name`, the built plugin's OCI reference pinned by digest as `ref`, the tag chosen as `version`, the Feature's `options`, and `enabled`. The user's form is devcontainer Features' (containers.dev): `ghcr.io/devcontainers/features/node:1` is a Feature reference and a version.
2. **The tag is resolved when the Bot is saved.** What saves the Bot reads the registry and writes the digest, keeping the tag in `version`, so a cluster never resolves a tag and a moved tag changes no running Bot.
3. **garam never pulls, builds or verifies a layer.** The connector writes the Bot's whole list, the entries that are off included, to the annotation `mvmd.garam.sh/plugins` of each of the Bot's Sandboxes, when it acquires the workspace and on a pass every 15 seconds; mvmd's node agent does the rest. Turning a plugin off, or leaving it out, takes it off. A plugin baked into the template image is left out of the list or kept on, since turning one off asks mvmd for a restart.
4. **Each plugin's state is mvmd's**, read from `mvmd.garam.sh/plugins-status` and written to the Bot's `status.plugins` by attachment (PLUG-2), from which the report reaches garam as display data (cluster-connection REP-9).
5. **A restart is asked for, never taken.** A plugin that needs hardware a running VM cannot be given is `RestartRequired`. Only `spec.workspaceRestart`, written on the word of someone answerable for the Bot, makes the connector write `mvmd.garam.sh/restart-requested`, once for each value; the workspace's disk is kept, and `status.workspaceRestartObserved` says when every workspace restarted for it (PLUG-3).
6. **The connector reaches the Sandboxes through the agent-sandbox provider** (`pkg/sandboxworkspace`), as a place's `PluginHost`, and not through interface 3: plugins are mvmd's, and a place with another provider carries none.
7. **Trusted signers are the organization's setting, handed to mvmd as its `TrustPolicy`** and enforced by mvmd, which refuses a layer whose signature does not match and says so in its state. The connector writes it only where the cluster's operator gave it the right, and reports which right it holds; that path is its own issue.

## Consequences

- interface 1 is release 0.15.0: `plugins`, `workspaceRestart`, `status.plugins` and `status.workspaceRestartObserved`. A cluster whose definitions are older refuses a Bot that names them (SCH-3), so garam names them only for a cluster that carries 0.15.0.
- The connector's account may patch `bots/status`, and patches the Sandboxes' annotations under the rights it already holds on them.
- A raw Feature, built on the node on demand, is mvmd's next version (mvmd#1132); until then a Bot names built plugins only.
