# ADR 0106: A Bot declares its screen targets with hosts of their own, and the daemon serves their tools and the Screen tab at its own socket

> Status: accepted
> Date: 2026-12-21

Drafted for garamsh/garam#3230, the bot domain's half of garam ADR 0366, in the same pull request. 0105 is held by garamsh/garam#3231, so this takes 0106. Decided, not built: the releases of interface 1 and interface 12 that carry it come with the first edition's work.

## Context

- garam ADR 0366 gives a bot targets with a screen (a browser, an Android or iOS phone, a desktop) behind one MCP server, `screen`, and leaves to the bot domain how a Bot declares a target, where the browser's host list comes from, how the daemon serves the tools, and how the desktop app watches and takes over a target. Its first edition is the browser on the PC and the Screen tab.
- `spec.plugins` (PLUG-1, ADR 0098) declares devcontainer Features that mvmd builds into layers, pinned by digest, and the connector writes them to a Sandbox's annotation. A screen target is no layer: on a PC it is a sandbox the daemon makes, and on a cluster a Sandbox of its own.
- `permissions.egress` is the engine's host list, which the desktop narrows by the organization's site-reach decisions (ADR 0083). garam ADR 0366 keeps the browser's list apart from it, so that a host the browser may reach is not one the engine reaches.
- The daemon serves controller-mode tools at Unix sockets in a socket directory the workspace sees (interface 3's SOCK-1), and its own socket answers only its account (ADR 0100 decision 2).

## Decision

1. **`spec.screenTargets` declares a Bot's targets (interface 1, a release of `v1alpha1`).** Each entry has:
   - `kind`: `browser`, `android`, `ios` or `desktop`;
   - for `desktop`, `placement`: `virtual` or `thisDesktop`;
   - `hosts`: the target's own egress list, in `permissions.egress`'s grammar;
   - `enabled`.
   The settings form shows an entry as a plugin the owner installs, as garam ADR 0366 decision A.8 names it. A reader of an earlier release refuses a manifest that carries the field, as it refuses any unknown field (SCH-3).
2. **The desktop narrows each target's `hosts` in the same round as `permissions.egress`, by the same rules** (ADR 0083 decisions 2 to 7). It asks the organization's site-reach decision for each host, declares the hosts the organization allows, and keeps the owner's in the annotation `garam.sh/declared-screen-egress`. A decision that cannot be read declares no host. A registered bot's target declares none until the round has run. A personal bot's is not touched.
3. **The daemon serves `screen` per Bot at a Unix socket in the Bot's socket directory (SOCK-1)**, never on a TCP port. The engine receives it as one of its MCP servers, as it receives the daemon's other controller-mode tools. The adapter behind it holds each target's raw endpoint, and the engine holds none. The socket is mode 0600 and the daemon checks each peer's uid; each call is put to the organization's decision, which reaches the daemon as the declaration annotation `bot.garam.sh/tool-call-forbidden`, and none is answered for a task its owner has not confirmed (the owner's confirmation, SCREEN-10 of interface 12, which the access server's `ConfirmScreenTask` also takes), but for one the person started at the PC (a message that says so, ADR 0156).
4. **The browser target on a PC is a sandbox of `pkg/hostworkspace`'s own kind.**
   - It is built as a workspace is: the outer bubblewrap, the helper's `net` stage, the inner bubblewrap, and the helper's Landlock domain.
   - Landlock lets it write the Bot's browser profile (a folder of the Bot's state, which the workspace does not see), `/tmp` and `/workspace/downloads` alone.
   - It has an egress socket of its own carrying the target's narrowed `hosts`, with no secret bound, no login host and no trust bundle.
   - It starts `chrome-headless-shell` from the signed pin of garam ADR 0366 §2, with `--remote-debugging-pipe`, `--disable-dev-shm-usage`, and `--proxy-server` with `--proxy-bypass-list=<-loopback>`.
   - Where the place's workspaces are units of their own (garam ADR-0395), so is each browser, whose runner holds its pipe: the browser, its tabs, a take over and the confirmation of a task last over a restart of the daemon. Elsewhere the browser is the daemon's child and ends with it.
   - The daemon fetches the build when the target is installed and checks the pin's sha256. The daemon reads the pin once a day.
5. **Interface 12 carries the Screen tab, for the socket's own account alone** (a release of `v1alpha1`). It has calls to:
   - list a Bot's targets with their state;
   - watch a target as a stream of frames;
   - take it over and hand it back;
   - send the person's input while it is held;
   - clear the browser profile when the Bot holds no task.
   Nothing of a stream leaves the PC. A take over answers the Bot's tool calls on that target `taken-over` until the hand back.
6. **`screen_read` answers a flat list of elements in document order.** Each element has a `ref`, a `role` from the WAI-ARIA vocabulary (an Android class name is mapped to it), a `name`, a `value` (never a password field's), its `bounds` and its `depth`. The list holds at most 500 elements, and `truncated` says when more were left out. The answer names its source host or app. The shape is versioned under the `screen` server's rule (garam ADR 0366 §1).

## Consequences

- Interface 1 gains `spec.screenTargets` and interface 12 the Screen tab's calls, each in a release with its conformance cases. The reference implementations take them, as `docs/convention/interfaces.md` requires.
- The desktop's narrowing round reads one more list per Bot, and a target's hosts reach the browser only after the round, as a registered bot's egress does.
- `pkg/hostworkspace` gains a second sandbox kind, and its tests hold the browser to its writable folders and its own egress socket.
- The `.deb` carries no browser. Whether Ubuntu's AppArmor lets the downloaded browser make its user namespaces is measured before the work is handed out (garam ADR 0366, open question 2). If it does not, the browser moves into a package at a fixed path, and decision 4's fetch changes with it.

## Signs the decision was wrong

- Owners give a target the same hosts as `permissions.egress` nearly every time, which would mean the two lists are one in practice.
- The 500-element limit truncates the pages bots work on often enough that they fall back to screenshots.
- The Screen tab needs a path that interface 12's own account cannot give, such as a second person at the same PC.

## Options considered

- **A well-known entry of `spec.plugins`.** Rejected: a cluster would hand it to mvmd as a layer, and PLUG-1's digest and options mean nothing for a target.
- **The browser on `permissions.egress`.** Rejected: the engine would reach every host the browser may, and garam ADR 0366's sign "the engine reaches a host only its browser was meant to reach" could never be seen.
- **The Screen tab over garam's server for a PC bot.** Rejected: a PC's screen would leave the PC for people the owner did not choose, and garam ADR 0366 §3 keeps a PC's target to that PC.
