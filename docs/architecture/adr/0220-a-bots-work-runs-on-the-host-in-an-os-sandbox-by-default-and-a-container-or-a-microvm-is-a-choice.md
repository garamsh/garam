# ADR 0220: A bot's work runs on the host in an OS sandbox by default, and a container or a microVM is a choice

> Status: accepted
> Date: 2026-12-11

Drafted for #2402, which reserves 0220.

## Context

- **Where a bot's work runs at a Linux PC today.** The daemon runs
  each Bot's workspace through a provider of interface 3
  ([bot ADR 0034](../../../bot/docs/architecture/adr/0034-the-workspace-provider-is-a-go-driver-interface-that-an-execution-place-links-and-a-naru-machine-is-its-first-production-implementation.md)):
  a container of Docker or Podman, and mvmd where the PC has KVM
  ([bot ADR 0039](../../../bot/docs/architecture/adr/0039-garam-bot-daemon-is-the-connector-of-a-pc-and-a-naru-host-running-several-bots-and-the-pc-app-shows-it.md)).
  Only the container provider is linked; the mvmd provider is not
  (`bot/docs/architecture/bot-system.md` §Goals ④ and ⑤, 5.4).
  sauce's direction of 12-06 (#2262) made Docker the PC's default now
  and a microVM the default once mvmd is ready on a PC.
- **What the container path costs the first release** (#2343, a
  releasable service fast):
  - an image for the bot's work, built, shipped and kept current;
  - the daemon runs in the `docker` group, which can act as root on
    the machine (bot ADR 0039 item 5);
  - the owner's Claude login reaches a workspace only through a folder
    signed in for it and mounted
    ([bot ADR 0056](../../../bot/docs/architecture/adr/0056-a-pc-workspace-gets-the-users-login-from-a-folder-of-its-own-mounted-read-and-write.md),
    bot ADR 0058), and the sign-in itself runs in a container.
- **What running on the host costs.** A host process uses the host's
  tools and the owner's Claude login as they are, with no image. Left
  unconfined it reaches every file the owner's account reaches, and the
  claude-code adapter runs the harness with `--permission-mode
  bypassPermissions` (`bot/internal/claudeadapter/adapter.go`). Bots on
  the host share its kernel, which isolates them less than a container
  and much less than a microVM.
- **The network.** A container workspace's network is off by default
  and, when the place turns it on, filtered in the container's own
  namespace
  ([bot ADR 0055](../../../bot/docs/architecture/adr/0055-pc-workspace-network-is-opt-in-and-filtered-in-its-namespace.md)).
  That filter is a container's: a holder container with
  `CAP_NET_ADMIN` installs it. A host process has no such namespace of
  its own.
- **Prior art.** sauce's analysis of workspace isolation, kept outside
  this repository, compares Paperclip, whose structure #2402 records as
  the same: running locally is the default, bubblewrap is opt-in, and
  an agent's environment falls back to the instance's default.
- sauce decided on 2026-12-11 (#2402).

## Decision

1. **A bot's work runs on the host inside an OS sandbox by default.**
   On Linux the sandbox is bubblewrap with Landlock:
   - a bot writes only in its own work folder;
   - every other host path is hidden or read-only;
   - its network opens only through a proxy with an allow-list.
2. **Three choices of where a bot's work runs:** the host sandbox, the
   default; a container; and a microVM (mvmd), where the PC has KVM.
   The microVM choice can be switched on and off.
3. **The daemon holds the default, and each bot can override it.**
4. **Host execution without a sandbox is allowed only in an explicit
   developer mode.**
5. **The host sandbox is one more provider of interface 3** (bot ADR
   0034), beside the container, mvmd and naru Machine providers.
6. **The login folder is bound read-only into the host sandbox,** as
   bot ADR 0056 and bot ADR 0058 bind it into a container workspace.

This changes #2262's direction for the PC's default from Docker, and
later a microVM, to the host sandbox. Docker leaves the default path.

Rejected:

- **A container as the default,** as today. It needs an image for the
  first release and keeps the daemon in the `docker` group.
- **A microVM as the default.** The mvmd provider is not linked at a
  PC, and a PC without KVM has no microVM; it stays the choice for the
  kernel isolation the host sandbox lacks.
- **The host without a sandbox as the default.** Every file the
  owner's account reaches would be open to a harness that bypasses its
  permission prompts. It stays only as developer mode.

## Consequences

- The first release runs a bot's work with no image: the host's tools
  and the owner's Claude login as they are.
- Bots in the host sandbox share the host's kernel. A bot that escapes
  the sandbox reaches what its host process's account reaches. Where
  that matters, the owner picks the microVM.
- Bot ADR 0055's filter stays the container's. The host sandbox's
  network is the allow-list proxy. As bot ADR 0055 says of a proxy,
  what ignores proxy settings reaches nothing; in the sandbox that
  fails closed, since the proxy is its only way out.
- Building it is new work after this ADR merges: the host sandbox
  provider, the daemon's default and the bot's override, and developer
  mode, each its own issue.
- Still open:
  - the sandbox mechanism on macOS and on Windows;
  - where the proxy's allow-list comes from.
- Bot ADR 0034, bot ADR 0039, bot ADR 0055, bot ADR 0056 and
  [ADR-0219](./0219-the-first-release-is-a-local-hub-in-the-desktop-core-that-treats-bots-and-the-owner-as-participants.md)
  carry a status line naming this ADR.

## Signs the decision was wrong

- Owners turn on developer mode to get ordinary work done, because the
  sandbox hides paths or the allow-list refuses hosts a bot's work
  needs.
- The PCs the `garam` package installs on refuse what bubblewrap or
  Landlock needs, so most bots run in a container or unsandboxed.
- A bot reaches a file outside its work folder, or a host the
  allow-list does not name, through a path the sandbox did not close.
- Owners who share a PC between bots they do not trust pick the
  microVM so often that it is the default in practice.
