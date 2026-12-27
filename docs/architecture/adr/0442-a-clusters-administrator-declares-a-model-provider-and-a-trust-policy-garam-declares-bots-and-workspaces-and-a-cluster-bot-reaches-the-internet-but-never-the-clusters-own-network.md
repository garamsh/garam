# ADR 0442: A cluster's administrator declares a model provider and a trust policy, garam declares bots and workspaces, and a cluster bot reaches the internet but never the cluster's own network

> Status: accepted; superseded in part by
> [operator ADR 0135](../../../bot/operator/docs/architecture/adr/0135-read-past-the-workspace-class-an-earlier-garam-server-writes-so-each-step-of-the-upgrade-keeps-every-bot-running.md)
> where decision 16's step 5 has a bot wait, and by
> [ADR-0449](./0449-a-name-a-bots-secret-or-service-goes-to-is-reached-inside-a-network-only-at-the-addresses-the-owner-confirmed.md)
> where a PC reaches a site its owner named exactly on their own
> network (decision 13); supersedes in part
> [ADR-0341](./0341-an-organizations-model-routes-and-keys-are-registered-on-its-cluster-and-garam-knows-each-route-by-name-and-state-and-seals-no-key.md)
> where it names the `EgressRoute` as the route's object (decisions 2
> and 6) and puts a limit on the route (decision 5's last sentence), bot
> ADR 0108 decision 5 and the chart's `tokenBroker.services` of its
> decision 1, operator ADR 0120 decisions 1 to 3 where they name the
> `EgressRoute`, operator ADR 0099 decision 1 where garam is on, and bot
> ADR 0047 where it names the `BotPool`, and bot ADR 0115 decision 5
> where it refuses a confined bot that names no host
> Date: 2026-12-26

garam-server ADR 0431 decides garam-server's part. The wire is
`specs/sandbox-capabilities` 1.0.0-rc.7 and interface 1 (declaration)
release 0.18.0.

## Context

- A cluster of an organization carries eight kinds of ours:
  `EgressRoute`, `EgressPolicy`, `SandboxSnapshot`, `TrustPolicy`,
  `Bot`, `Workspace`, `WorkspaceClass` and `BotPool`. They do not say
  who writes them. One, `EgressRoute`, is a model API with its key for
  one reader and an app connection's hosts for another.
- What the administrator of a cluster decides is small: which model APIs
  its bots may use and with which key, and whose signatures it trusts.
  Everything about a bot is decided in garam by whoever holds the right
  there.
- A bot that can reach only named hosts cannot do ordinary work: it
  cannot read a page, fetch a package or clone a repository nobody
  listed. What must stay closed is the network the cluster stands in.
- A bot's files are a volume its `Sandbox` owns. Deleting the `Sandbox`,
  or making it again under another name, deletes them. The name is made
  from the release, the Bot's namespace, name and UID, and the
  attachment's name. No class, template or provider is in it.
- `EgressPolicy` is replaced in the next round of the sandbox work, so
  it gains as little as possible here.

## Decision

### The kinds

1. **Six kinds, each with one writer.**

   | Writer | Kind | Group |
   |---|---|---|
   | The cluster's administrator | `ModelProvider`; `TrustPolicy`, optional | `sandbox.garam.sh` |
   | garam | `Bot`, `Workspace` | `bot.garam.sh` |
   | The operator and the sandbox implementation | `EgressPolicy`, `SandboxSnapshot` | `sandbox.garam.sh` |

   `EgressRoute`, `WorkspaceClass` and `BotPool` are removed. The groups
   and versions stay. The two internal kinds say so in the first
   sentence of the CRD's description, in the CRD annotation
   `sandbox.garam.sh/internal: "true"` and in the operator's guide, and
   no guide shows how to write one.
2. **On a cluster an old kind or field is not read.** No code of the
   operator, garam-server or the sandbox implementation accepts one
   beside the new. A PC is decision 13's.

### Model providers

3. **`ModelProvider` is one model API and its key.** It is
   cluster-scoped, and its name is a DNS label.

   | `spec` | |
   |---|---|
   | `provider` | `anthropic` or `openai`: the API's form. Required |
   | `host` | One DNS name, `:<port>` for a port other than 443, no wildcard. Required |
   | `basePath` | The path below which the API is; absent, the root |
   | `secretRef` | `{name, key}` of a `Secret` of the gateway's namespace. Required |
   | `allowedModels` | 1 to 64 model names. Required |
   | `keyHeader` | `x-api-key` or `authorization`; absent, the provider's own |
   | `remoteTools` | `allow` or `deny`, as `EgressRoute` had it; absent, `allow` |

   `status.conditions` has `Ready`: `True` with `Accepted`, or `False`
   with `KeyMissing` or `Rejected`. No condition holds a value or a part
   of one. It has no `limits`: what an organization's bots may use is
   garam's to decide, and the gateway goes on counting and reporting. It
   has no `connection` and no `pathPrefix`.
4. **What a bot may use is held at the gateway's LLM listener, whatever
   else it may reach.** The listener puts a provider's key in only for a
   workspace whose `EgressPolicy` names that provider in `routes`, for a
   model of `allowedModels`, and refuses any other request. The key goes
   in nowhere else: a request a workspace sends to the provider's host
   directly carries no key of ours. The policy's `routes` come from
   `spec.agent.accounts` alone. Naming a provider in `routes` does not
   let the workspace reach the provider's host: that adds nothing to its
   `hosts`, and a model is reached at the LLM listener alone. A bot that
   brings a key of its own from elsewhere is not stopped from using it.
5. **`EgressPolicy.spec.routes` and the placeholder
   `{sandbox-route:<name>}` keep their names** and mean the
   `ModelProvider` of that name. A provider made under its route's name
   changes nothing in a running workspace. The report's `routes`
   (REP-15), `agent.accounts` and `GET /v1/orgs/{org}/model-routes` keep
   their shape: a route in them is a `ModelProvider`, with its one host
   in `hosts`.

### Reaching the internet

6. **`EgressPolicy` gains `internet`, a boolean, absent false.** With
   `true` the workspace reaches any public address beside its `hosts`.
   Reaching only named hosts is leaving it out. A bare `*` in `hosts`
   stays refused: an implementation that does not know a field drops it
   and stays closed, while one that refuses a value refuses the policy.
7. **What is refused is decided by the address connected to.** The
   gateway resolves a name once, checks each address, and connects to
   the address it checked. A name's text, an earlier answer and the
   workspace's own resolver decide nothing, so a name that later answers
   another address reaches nothing. Refused, in every policy:
   - loopback, unspecified, link-local with the metadata services,
     multicast and broadcast;
   - private `10.0.0.0/8`, `172.16.0.0/12` and `192.168.0.0/16`, shared
     `100.64.0.0/10`, and IPv6 `fc00::/7`, `fe80::/10` and `fec0::/10`;
   - the special-purpose ranges of interface 8's SEC-4;
   - an IPv4 address carried in IPv6, checked as the IPv4 address:
     mapped, compatible, and NAT64's `64:ff9b::/96` and
     `64:ff9b:1::/48`; 6to4 and Teredo are refused whole;
   - the ranges the installation gives as its own: Services, Pods,
     nodes, and any public range the cluster's own network uses.
8. **Two ways lead inside, and the administrator opens both.**
   - An installation value of the sandbox implementation lists
     `<name>:<port>` destinations that may be internal. A workspace
     reaches one only where its policy's `hosts` names the same
     destination exactly. A wildcard or `internet` does not. This is how
     a bot reaches garam's tool proxy. A host an organization lists and
     the installation does not stays refused where it resolves inside.
   - A `ModelProvider`'s host may be internal, for the LLM listener
     alone. A workspace does not reach that host itself.

   **Both ways open private ranges and the installation's own ranges,
   and no other.** Loopback, link-local with the metadata services,
   unspecified and multicast addresses, the node the gateway itself runs
   on, and the address of another workspace stay closed on both ways,
   whatever the list or the provider names.
9. **With `internet`, TCP goes to every port of a public address except
   25.** The rule of decision 7 holds for each connection on every port,
   whatever name or literal address it was made with. UDP, ICMP and IPv6
   out of the sandbox stay dropped, and DNS is answered by the gateway.
   An implementation that cannot hold decision 7 on other ports opens 80
   and 443 alone and says so in its documentation; `git` works over
   HTTPS there.
10. **The connector writes `internet: true` only where the cluster
    announces `internet-egress/v1`.** The capability is new, and its
    guarantees are decisions 6 to 9. A cluster that does not announce it
    keeps each bot at its named hosts, and the connector logs why.
    `egress/v1` changes in place, as the spec is before its first
    release: a caller of rc.6 that writes `routes` and `hosts` keeps
    working. EGR-3 and EGR-4 are retired with the `EgressRoute` and
    their numbers are not used again.
11. **An organization turns on "only named hosts" in garam.** It is a
    setting of the organization, off by default, changed by whoever
    holds `iam:org.update`, with the hosts beside it. garam puts it in
    each Bot it hands to a cluster, as `permissions.internet: Listed`
    with the hosts in `permissions.egress`; the connector then writes
    `hosts` and leaves `internet` out. `Listed` with no host is a bot
    that reaches none. An absent `permissions.internet` is open at a
    cluster, and is what `permissions.egress` said before at a PC.
    A confined bot (bot ADR 0115) reaches the hosts it names alone,
    whatever the setting, and one declared `Open` is refused.

### A client that is not an MCP tool

12. **garam names a service's connection, and the bot's workspace never
    holds its token.** A client such as codehub's `ch` is a
    `permissions.services` entry `{name, server, audience, scope}`. On a
    Bot an organization's garam holds, garam writes `server`, `audience`
    and `scope` from its own record of where the app runs, and refuses
    others.
    - The connector writes one `EgressPolicy` `connections` entry for
      it, `{name, hosts, pathPrefix}`: the service's name and the host
      of `server`. `connections` is where the `EgressRoute`'s
      `connection`, `hosts` and `pathPrefix` went. A workspace reaches
      those hosts whatever `internet` is.
    - The workspace sends `{sandbox-route:<name>}` where the client
      takes a token. The gateway asks the connector, as its token
      broker, and puts the token in only on a request to a host that is
      both in the broker's answer and in that connection's `hosts`.
      `internet` widens neither.
    - The broker decides the audience, the scope and the hosts from the
      declaration garam sent it, never from the `EgressPolicy`, the Bot
      object or the request. It obtains the token by the exchange of
      garam-server ADR-0362: the bot's own identity, ten minutes at
      most, bound to a key the gateway holds. codehub still decides each
      call for the owner and the bot.
    - A name that is both a provider and a connection of one policy has
      nothing put in.
    - The chart's `connector.tokenBroker.services` is removed. A
      connection an organization signed in to by OAuth (ADR-0342) stays
      asked of garam by CTOK-1.

### What the class and the pool held

13. **Each value goes to whoever decides it.**

    | It was | It is |
    |---|---|
    | `WorkspaceClass.resources` | `resources` `{cpu, memory, disk}`, each optional, on a Bot's `workspaces[].template` and on `Workspace.spec`; a setting of the bot in garam |
    | a value nobody stated | the installation's default, a chart value; on a PC, the daemon's |
    | `WorkspaceClass.provider` | an installation value: the place new workspaces are made at |
    | `WorkspaceClass.idle.sleepAfter` | the sandbox implementation's own idle setting. The Bot gets no field until a place reads one |
    | the image | the installation's image of the harness, as before |
    | `BotPool.maxBotsPerPod`, `Bot.spec.pool` | nothing, until an operator runs several bots in a Pod; that work adds the installation value it reads |

    **A disk nobody stated never changes a disk that exists.** The
    connector asks for the volume the workspace has, so a new default
    reaches new workspaces alone, and an existing one is never refused
    or remade for it. A stated disk that differs is handled as before
    (interface 3 LIFE-7 and LIFE-8).

    **A PC's daemon keeps each bot where it is.** Its state and its API
    change over two releases, as ADR-0395 has every form change. The
    first release reads the old form and the new, takes from each Bot's
    class its provider and sizes, holds them for that Bot, and goes on
    writing and answering the old form, so the version before can take
    over again with every bot. The second writes the new form. A Bot
    whose class cannot be found keeps its place in the list and its
    files, runs no workspace, and says why; no provider is guessed for
    it, since a bot moved to another provider leaves its files behind.

    **On a PC its owner is the administrator.** The desktop lists for
    its gateway, as a destination that may be internal, each one the
    owner wrote by exact name and port in that bot's secrets or app
    connections. The values are the owner's, and no screen or setting is
    added. A wildcard is not listed, and what decision 8 keeps closed
    stays closed on a PC. The gateway's version in the desktop and this
    list change together, neither without the other.

### Who makes a bot

14. **On a cluster connected to garam, garam alone makes bots.** With
    `connector.garamURL` set, a Bot that does not carry garam's complete
    marker for that record is not run: the operator starts no process
    and serves it no workspace. It is reported and shown as a bot garam
    did not make, and its `Available` condition is `False` with the
    reason `NotFromGaram`. Nothing of it is deleted. Without garam, a
    Bot written by hand runs as before.

### A bot's files

15. **No step of an upgrade deletes a file.** No chart deletes a CRD, on
    an upgrade or an uninstall: a removed kind's CRD leaves the chart
    and stays on the cluster until its administrator deletes it. The
    CRDs `bots`, `workspaces`, `sandboxes` and the claims' are never
    deleted or made again. A Bot is updated in place and keeps its UID
    and its attachment's name. No object of a removed kind owns a
    `Sandbox` or a claim, so deleting the kind deletes only itself. A
    test holds each: the name of a workspace for fixed inputs, a chart
    that renders no deletion, and an upgrade on a real API server after
    which every `Sandbox` and claim has the UID it had.

### The order

16. **One change, in an order each step of which can be undone.**
    1. The spec, released.
    2. The `ModelProvider` CRD and objects, installed by themselves
       beside the `EgressRoute`s, under the same names.
    3. The new gateway and sandbox implementation, which read
       `ModelProvider` and announce `internet-egress/v1`. The old
       operator goes on working with them.
    4. The capability's guarantees are checked on the cluster from
       inside a workspace.
    5. The new operator with its `Bot` and `Workspace` CRDs, then at
       once garam-server and the console. Between the two, a declaration
       still in the old form is refused and its bot's process waits.
    6. The administrator deletes the `EgressRoute`s, the
       `WorkspaceClass`es and then the three CRDs, after the new
       versions have run.

    A step is undone by putting its earlier version back, the last
    first: until step 6 the old objects are there and the old versions
    read them.

## Consequences

- An administrator's guide is one object and one `Secret` for each model
  API, and optionally a `TrustPolicy`.
- A bot does ordinary work on the internet without anyone listing hosts.
  What it reads can leave to any public address, unless its organization
  turned the setting on. The gateway still holds every credential.
- The cluster's administrator no longer bounds the size of a workspace
  by the classes they wrote. Kubernetes' `ResourceQuota` and
  `LimitRange` on the workspaces' namespace are that bound.
- No limit on model use is enforced at the gateway. garam shows the use
  and holds no limit until it builds one.
- A service on the cluster's own network is out of a bot's reach unless
  its administrator lists the destination.
- An upgrade replaces each running workspace's workload once, as a new
  image always does, and keeps its volume.
- garam, garam-server, the operator, the gateway and the sandbox
  implementation change together. An operator of 0.18.0 does not work
  with a garam-server before ADR 0431, or the other way round.
- The daemon carries the old form for one release more than the cluster.

The refusal of decision 7 is held by tests that fail without it. Each
destination runs a listener that answers, and the test first shows that
it is reached with the check off: every refused range as a literal
address and behind a name, IPv4 carried in IPv6, a resolver that answers
a public address first and a private one next, a redirect to an internal
address, and ports 80, 443 and another. The same run shows that the tool
proxy is reached, that a name an organization listed is refused where it
resolves inside, that an internal provider answers at the LLM listener
and nowhere else, and that an address decision 8 keeps closed stays
closed when the installation lists it or a provider names it.

## Signs the decision was wrong

- Administrators write an `EgressPolicy` by hand, or ask how to:
  something they decide has no kind of theirs.
- Organizations turn "only named hosts" on as a matter of course.
- Installations list many internal destinations, so the list has become
  an access rule nobody reviews.
- A second service needs hosts or a path that `server` does not give.
- Organizations ask for named sizes, having typed the same three numbers
  into every bot.
- A default size changes and workspaces that exist change with it.

## Options considered

- **Keep `EgressRoute` and hide its other half.** One object would still
  be two things, and its name says neither.
- **`"*"` in `hosts`.** Refused by the grammar today, so an
  implementation that does not know it takes every path from the bot.
- **`egress/v2`.** A connector that knows only v1 would bind no provider
  the moment a cluster announced v2 alone. A capability of its own
  leaves every older pair working.
- **Rename `routes` and the placeholder.** Every running workspace would
  be remade for a name that leaves in the next round.
- **An idle time on the Bot now.** No place on a cluster reads one, and
  a setting that does nothing is worse than none.
- **Refuse a hand-written Bot at admission.** It needs a cluster-wide
  right the connector does not hold, and hides the object from whoever
  wrote it.
- **Accept `template.class` on a cluster for one release.** It closes
  step 5's wait and leaves the removed name in the CRD, which decision 2
  rules out.

## Errata

- 2026-12-26 — decision 7's list of ranges was not whole when written,
  and it reads `64:ff9b:1::/48` by the IPv4 address it carries, whose
  place in that range each network chooses (RFC 8215). The table of
  `specs/sandbox-capabilities/capabilities.md`, §internet-egress, names
  the exact ranges, and `64:ff9b:1::/48` is refused whole.
