# Roadmap

What garam, the user's side of the product, builds toward and in which
order. The server's own plan is garam-server's; this one names the
server only where a unit here waits on it through `api/`.

The order of the work is not kept here. Two artifacts hold it, and this
file routes to them rather than copying them, since a copy goes stale
the first time either moves:

- **The board**, issue garamsh/garam#2343, orders the open work in its
  table and says what each line waits on (its "먼저" column).
- **The milestones** say when: `첫 판` is the first release, v0.1.0,
  and `다음 판` is what comes after it, which nobody picks up now.

## Contents
- The first release
- After the first release
- Sequencing rules

## The first release

v0.1.0 ships what runs on a user's side as one install, on Linux only.

- **One package.** `make package` builds the `garam` package carrying
  the desktop app and garam-bot's daemon, with sluice, as deb, rpm and
  Arch packages
  ([ADR-0217](../architecture/adr/0217-one-garam-package-carries-the-desktop-app-the-connector-and-the-daemon.md),
  `packaging/README.md`), signed with the garam packages key
  ([ADR-0322](../architecture/adr/0322-release-packages-are-signed-with-the-garam-packages-key-a-release-without-the-secret-ships-nothing-and-key-rotation-issues-a-new-subkey-under-the-same-primary.md)).
- **A person's own bots on their PC.** A desktop bot runs its engine
  unmodified on the PC's own login, the whole process in an OS sandbox,
  and reaches the network and its secrets through sluice (garam-bot's
  [ADR 0099](../../bot/docs/architecture/adr/0099-a-desktop-bots-engine-runs-unmodified-on-the-pcs-own-login-with-the-whole-process-in-an-os-sandbox.md)
  and [ADR 0100](../../bot/docs/architecture/adr/0100-the-pc-daemon-runs-as-the-signed-in-users-own-service.md),
  [desktop-app.md](../architecture/desktop-app.md)). A microVM on the
  PC waits for a later release.
- **The desktop's own records.** Chat, the Inbox and Cowork are kept by
  the desktop's hub for one person and their bots
  ([desktop-hub.md](../architecture/desktop-hub.md)).
- **An organization's bots on its own cluster.** An organization runs
  its bots on a cluster it registers and operates
  ([ADR-0325](../architecture/adr/0325-garam-sh-offers-no-bot-cluster-in-the-first-release-and-an-organization-runs-its-bots-on-a-cluster-it-registers-and-operates.md)),
  through the operator it installs there
  ([operators.md](../architecture/operators.md),
  [clusters.md](../architecture/clusters.md)). A PC is not such a
  place
  ([ADR-0331](../architecture/adr/0331-a-pc-is-not-a-place-garam-places-an-organizations-bots-on-and-garam-ships-no-host-connector.md)):
  an owner applies to register a bot of their own and an administrator
  approves
  ([ADR-0335](../architecture/adr/0335-an-organization-asks-no-member-for-a-bot-and-an-owner-applies-to-register-their-own.md)).
- **The contract.** `api/openapi.yaml` and `api/machine.yaml` are what
  the desktop, the CLI, the connector and garam-bot call, and what
  garam-server takes by version
  ([ADR-0334](../architecture/adr/0334-garam-is-the-public-repository-of-what-runs-on-a-users-side-and-garam-server-takes-it-by-version.md),
  [api-surface.md](../architecture/api-surface.md)). What is hard to
  change after a release (the public specifications, names,
  authentication and storage formats) is settled before v0.1.0.

## After the first release

Deferred by decision, under the `다음 판` milestone: a microVM for a
desktop bot, macOS, and a bot cluster garam.sh runs for organizations.

## Sequencing rules

- A change that touches the whole repository (a rename, a move of
  modules) goes before the work that would conflict with it; the board
  lists those first.
- Lines with nothing left to wait on may run side by side.
- Each change merges with the tests and build of what it changed; the
  whole CI and the checks on a real PC run once, before the release.
