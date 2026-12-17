# ADR 0331: A PC is not a place garam places an organization's bots on, and garam ships no host connector

> Status: accepted
> Date: 2026-12-17

Drafted for #3017. The decision is sauce's of 2026-12-16, recorded on
#2794: every bot an organization makes runs on the organization's
cluster, and a desktop bot is one its owner makes on their own PC and
then asks to register with an organization. It supersedes
[ADR-0210](./0210-the-host-connector-starts-the-module-connector-before-the-import-on-garam-bots-cluster-connection-release.md)
and
[ADR-0213](./0213-the-host-connector-serves-bot-tokens-on-one-loopback-address-under-a-root-it-makes-per-start-for-the-audience-garam-connector.md)
in full, and
[ADR-0212](./0212-the-desktop-packages-recommend-the-daemons-and-the-connectors-packages-and-do-not-depend-on-them.md)
and
[ADR-0217](./0217-one-garam-package-carries-the-desktop-app-the-connector-and-the-daemon.md)
in part, as §Decision names.

## Context

`connector/cmd/host` registered a PC with garam as an instance of the
`garam-bot-connector` app of kind `pc` (ADR-0192), long-polled the
declarations garam placed on that record into the PC's daemon as
objects owned by `garam`, reported the place, and served those bots'
tokens to the daemon's host child (ADR-0213). The desktop's Connect
dialog created the instance and handed its one-time token to the daemon
for the connector to claim. The `garam` package carried the connector,
its system account `garam-connector` and its system service.

Its every function serves a bot garam declares onto a PC, which is an
organization's bot. A personal bot is declared by the desktop as the
daemon's own object, and a personal bot registered with an organization
holds its own credential in the keyring (ADR-0249, ADR-0251); neither
goes through the connector, `docs/architecture/clusters.md` names
nothing else it carries, and the daemon became each person's own user
service, which a system account does not reach (bot ADR 0100). With an
organization's bots on its cluster alone
([ADR-0325](./0325-garam-sh-offers-no-bot-cluster-in-the-first-release-and-an-organization-runs-its-bots-on-a-cluster-it-registers-and-operates.md))
and a personal bot on its owner's PC alone
([ADR-0323](./0323-a-personal-bot-runs-only-on-its-owners-pc-and-servers-and-clusters-hold-an-organizations-things-alone.md)),
nothing is left for it to do.

## Decision

1. **garam ships no host connector.** `connector/cmd/host`, its
   packaging and the connector packages only it used
   (`internal/bottoken`, `internal/handover`, the declaration and report
   services) are removed. `connector/` keeps the default cluster's
   connector, `cmd/default`, and what it uses. ADR-0210 and ADR-0213
   are superseded in full.
2. **The desktop does not connect a PC to an organization as a place.**
   The Connect dialog, `internal/registration`, the registration's
   service and the account client's `HostOrgs` and `CreatePlace` are
   removed. Signing in, joining an organization and registering a
   personal bot with one stay.
3. **The `garam` package carries the desktop app and the daemon.** It
   carries no connector binary, unit, account, settings file or server
   root, and still replaces and conflicts with `garam-connector`, so a
   host connector left installed is removed with it. An upgrade stops
   the old service and drops its enablement. What ADR-0217 says of the
   connector is superseded; the rest stands.
4. **`garam-desktop` recommends the daemon's package alone.** ADR-0212
   decision 1's `garam-connector` and decision 2 are superseded, since
   no such package is built.
5. **A PC place on the server is not removed here.** The routes and the
   instance kind the Connect dialog used are the platform's, listed on
   #3017 and carried by an issue of garam-server.
6. **The cluster's connector, `bot/operator/cmd/connector`, is
   unchanged,** and so is the audience `garam-connector` it serves bot
   tokens for.

## Rejected alternatives

- **Let the host connector reach each person's daemon socket** (what
  #3017 first asked). It opens a path for another account to the
  daemon, which bot ADR 0100 decision 2 closes, to carry bots no
  decision places on a PC any more.
- **Keep the connector and its package unused.** A system service that
  registers nothing still runs as its own account on every PC that
  installs `garam`, and the Connect dialog would still create instances
  no connector claims.

## Consequences

- A fresh install makes no system account and starts no system service;
  the daemon is the person's own user service, which the desktop
  starts.
- An upgrade from a release that carried the connector leaves its
  account `garam-connector`, its state in `/var/lib/garam-connector`
  and an edited `/etc/garam/connector.env`; `packaging/README.md` says
  how to remove them.
- `cmd/default` no longer defaults its CA to the root the host package
  shipped: a deployment names its root with
  `GARAM_CONNECTOR_SERVER_CA_FILE` or trusts the system's.
- Instances of kind `pc` created by the Connect dialog stay in their
  organizations until the platform removes them.
- The removed code stays in git history.

## Signs the decision was wrong

- An organization needs its own bot on a member's PC, and neither its
  cluster nor a registered personal bot serves it.
- A personal bot turns out to need garam to declare or report it
  through the PC.
