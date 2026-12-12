# ADR 0246: Every organization has a default-cluster instance of its own, which one connector run by garam serves, a namespace for each organization

> Status: accepted
> Date: 2026-12-12

Drafted for #2502. The coordinator reserved 0246.

## Context

- **What the owner decided.** Every organization may make bots on garam's
  default bot cluster, free and with a limit
  ([discussion 9](https://github.com/garamsh/discussions/discussions/9),
  "garam 첫 판 범위" item 1, "Store 범위와 기본 봇 클러스터" item 2).
  It starts on the home cluster (aurora). User work runs in mvmd
  microVMs and leaves only over a network apart from the home LAN, and
  that isolation is a condition for completing the first release. The
  AI cost is the organization's own account or key.
- **What exists.** A bot is placed by writing a declaration on an
  instance of `garam-bot-connector` under `iam:bot.place`, and the bot
  is a principal of the organization its instance belongs to
  ([ADR-0192](./0192-every-system-that-connects-to-garam-is-an-app-installed-in-an-organization-and-each-running-copy-is-an-instance-with-its-own-key.md),
  [ADR-0189](./0189-a-bot-garam-declares-is-an-iam-principal-whose-connector-exchanges-for-its-token-and-one-cedar-policy-decides-what-it-may-do.md)).
  An instance's GRN names one organization, and its installation the
  same one (`instances_grn_ownership`, migration 000088). Bot GRNs,
  the identifier check across agent records and declarations
  (`bot_identifier_free`, migration 000100), the bot token's place and
  the service-token audience all read that organization off the
  instance. [ADR-0237](./0237-the-default-bot-cluster-counts-an-organizations-bot-hours-at-the-bot-token-exchange-and-stops-it-at-a-limit-the-deployment-configures.md)
  meters an instance flagged `metered` and leaves open which instance is
  the default cluster.
- **How the desktop relates.** The desktop's hub stays on the PC and
  joins an organization as one record
  ([ADR-0225](./0225-a-pc-joins-an-organization-as-a-record-of-its-hub-and-shows-it-one-representative-bot.md),
  which keeps ADR-0219 decisions 2 and 4). A bot that runs on the
  default cluster is not that hub's: it is the organization's, and is
  reached by mail and chat like another member
  ([ADR-0219](./0219-the-first-release-is-a-local-hub-in-the-desktop-core-that-treats-bots-and-the-owner-as-participants.md)
  decision 3, #2534).
- **Alternatives considered.**
  - One instance in a garam-owned organization that every organization
    places on. It needs a bot whose organization differs from its
    instance's, which changes every check above and the bot's GRN.
  - One connector per organization, installed by garam. It runs a
    process for each organization, most of them idle.

## Decision

1. **Each organization has one default-cluster instance, made by garam
   with the organization.** Creating an organization installs
   `garam-bot-connector` in it with `iam:bot.host` granted and makes an
   instance, flagged `default_cluster` and `metered`. An organization
   that exists is given the same by a command the deployment runs.
   Nothing about a bot's organization, GRN or token changes, so
   placing, availability and ADR-0237's count work as they do.
2. **The organization uses the instance and does not manage it.** It
   places and tombstones declarations on it and reads its reports, with
   the permissions it already has. Updating, deleting or re-registering
   it is refused, since its connector belongs to garam. Deleting the
   organization removes it with the rest.
3. **One connector run by garam serves every default instance.** The
   deployment registers one operator as the default cluster's. That
   operator lists the default instances and obtains a registration
   token for each, and the connector registers one key per instance and
   long-polls each one's declarations as any connector does. No other
   operator, and no person, can read the list or obtain a token. This
   is the only route that reaches across organizations, and it hands out
   registrations, never an organization's data.
4. **Organizations are kept apart on the cluster by a namespace for each
   organization and by the cap the connector enforces.** Declarations
   of an instance apply only in a namespace named from its
   organization's identifier; one naming another is reported
   `conflict`. The connector holds a cap of concurrent bots and of
   workspace storage per organization, reports a declaration past it as
   refused and starts nothing. Time counts as ADR-0237 says.
5. **User work runs in a microVM on a network of its own.** What a bot
   runs for its organization runs in an mvmd microVM (the Workspace
   declaration, #2042, #2304), and that network reaches the internet
   and garam and no address of the home LAN. aurora is changed only by
   a pull request in `garamsh/aurora`. Whether the network holds can be
   seen only on the owner's cluster, so the issue that sets it carries
   `verify-on-pc`.
6. **An organization's AI key stays the organization's.** garam holds
   none and the default cluster has no shared one. How a key reaches
   only that organization's microVM is decided by its own ADR (#2715),
   and until then a default-cluster bot has no engine key of its own.

This amends ADR-0237 in part: the default cluster is the set of
instances flagged `default_cluster`, each metered, and the deployment's
`garam bot-usage meter` stays for any other instance. It leaves
ADR-0219 decisions 2 and 4 and ADR-0225 as they are.

## Consequences

- An organization with no cluster of its own makes a bot and it runs,
  with nothing installed by the organization.
- garam holds one instance and one key for each organization, kept
  small by their number; the list route pages.
- The connector for the default cluster is new code that holds many
  identities in one process, so a defect there is shared by every
  organization; the namespace and cap checks are tested with two.
- A bot on the default cluster has no engine key until #2715, and the
  desktop's chat with an organization's cluster bots (#2534) follows
  the default instance.
- ADR-0237's "which instance is default" is answered.

## Signs the decision was wrong

- Organizations ask to place a bot on another organization's cluster or
  on one shared instance, which means the bot's organization and its
  instance's were wanted apart.
- The count of default instances makes the connector's long polls or
  the list route slow, so one instance for every organization costs
  more than it saves.
- A bot reads or writes another organization's namespace, storage or
  secret on the default cluster.
- A microVM reaches an address of the home LAN.
