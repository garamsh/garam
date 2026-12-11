# ADR 0063: A workspace binds the daemon's tool sockets through interface 3, and a harness at a PC is answered no model token

> Status: proposed
> Date: 2026-12-11

## Context

ADR 0061 decision 7 has the daemon serve its client's tools on a Unix socket it binds into each workspace, and names the releases of interfaces 2, 7 and 8 that carry it. Interface 3 had no way to bind anything into a workspace, and the two providers a PC runs, the host sandbox of ADR 0220 and the container provider, share the daemon's kernel and can bind a host directory. The daemon's session tokens waited for a model gateway it does not link, so no tool token reached a workspace either, although a harness at a PC reaches its model by the owner's own login (ADR 0056, ADR 0058). Workspaces made before this change hold data a Bot keeps, and the daemon can make one again only by deleting its data volume until garam-bot#1473.

## Decision

1. **Interface 3 binds a host directory into a workspace, read-only, as it stands (release 0.9.0, SOCK-1).** `Spec.SocketDirs` names a host directory and the absolute path it is bound at, and `Capabilities.Sockets` reports an implementation that binds it. The host sandbox binds it with bubblewrap's `--ro-bind` and lets its Landlock rules connect to a socket there; the container provider binds it read-only. The Pod, mvmd and naru Machine providers refuse it with `ErrUnsupported`: their workspaces do not share the caller's kernel. Rejected: binding one socket file, which a daemon that starts again makes as a new file the bind does not follow.
2. **The daemon binds one directory into every workspace it makes, at `/run/garam-tools`, and serves each `garam`-mode entry at `/run/garam-tools/<entry>`.** The directory is `<--tool-socket-dir>/<the first 12 hex digits of the SHA-256 of the workspace's name>`, mode 0755 under a 0711 root, and each socket is mode 0666: the tool token, not the socket, admits a call (interface 8's GARAM-2). Each socket serves `pkg/toolproxy`'s `Garam` at its root alone, and the place issues its tokens with a key made at the daemon's start, so a restart voids the tokens of the one before. An entry declared later is served in the bound directory with no workspace made again; the socket of an entry no longer declared closes, and the directory of a Bot that is gone is removed. Rejected: one socket per Bot serving every entry, which would put the entry in the path that GARAM-2 keeps at the root.
3. **A workspace held from before is kept, and its garam tools are unavailable until it is made again.** A workspace whose spec binds no socket directory keeps its spec and its data, and interface 7 answers its `garam` tools absent, as a tool the place holds unavailable (WS-1). Rejected: making it again for the socket, which deletes the Bot's data volume until garam-bot#1473.
4. **At a PC, the session's tokens name no model token and a token of each `garam` tool the workspace reaches (interface 7 release 0.7.0).** The harness there reaches its model by the owner's login. At a naru host the daemon still answers `waiting_for_gateway`, and a Bot that declares a tool with a `server` still waits at either place: the daemon links no tool proxy.
5. **The desktop app declares the `hub` entry on every Bot it writes,** a `garam`-mode entry naming no server, and its tool server declares it on a Bot it wrote before, by an update after the Bot's current task, when it puts the hub's tool list. It puts the list again every minute, so a Bot made while the app runs lists the hub's tools.

## Consequences

- A Bot of a PC with no network lists and calls the hub's tools; a call no client takes ends with `no_client` (ADR 0061 decision 5).
- Every workspace the daemon makes has an empty directory at `/run/garam-tools` where its Bot declares no `garam` entry.
- A Bot whose workspace was made before this change reaches no `garam` tool until its workspace is made again, by a change of its egress or its deletion.
- A provider that cannot bind (a virtual machine's, a cluster's) serves no `garam` tool, and its places answer them unavailable.
- Interface 7 answers a tool's `socket`, and session tokens with no model, only to clients of release 0.7.0 or later: at a PC its client is the daemon's own host child.

## Signs the decision was wrong

- Bots keep workspaces made before this change long enough that the owner remakes them by hand to reach the hub's tools, and the remake that keeps the data volume (garam-bot#1473) is needed sooner than planned.
- A workspace process other than the harness's calls a `garam` tool with a token it was not given, and the 0666 socket has to be narrowed to the workspace's own user.
- A PC's harness needs a model the owner's login does not reach, and the daemon needs a model token there after all.
