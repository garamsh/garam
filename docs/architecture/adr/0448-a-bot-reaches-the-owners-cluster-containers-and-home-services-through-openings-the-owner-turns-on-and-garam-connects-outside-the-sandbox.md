# ADR 0448: A bot reaches the owner's cluster, containers and home services through openings the owner turns on, and garam connects outside the sandbox

> Status: proposed, not built; adds to ADR-0220, ADR-0393 and ADR-0432
> Date: 2026-12-27

## Context

- **What the sandbox closes.** A bot's work on a PC runs in an OS
  sandbox
  ([ADR-0220](./0220-a-bots-work-runs-on-the-host-in-an-os-sandbox-by-default-and-a-container-or-a-microvm-is-a-choice.md)).
  It sees no file of the owner's home, no socket of the host's and no
  address that is not public. So a bot cannot look at the owner's
  cluster, build or run a container, or read a service on the home
  network.
- **The one way round is too wide.** Developer mode
  ([bot ADR 0078](../../../bot/docs/architecture/adr/0078-the-place-answers-whether-the-host-sandbox-runs-in-developer-mode-and-an-administrator-sets-it-through-a-polkit-action-of-its-own.md))
  takes the sandbox away for every bot of the PC. A bot then has every
  file and key the owner has.
- **The pattern exists.** A bot never holds a secret: it holds a
  stand-in, and a process outside the sandbox puts the value in
  ([ADR-0324](./0324-a-personal-secret-is-kept-only-in-its-pcs-keychain-and-reaches-a-bot-only-as-a-stand-in-and-the-desktop-reads-an-organizations-api-keys-by-name-alone.md)).
  A connector's tool is called by the hub, which checks each call
  ([ADR-0223](./0223-a-bot-lists-the-tools-of-each-connector-it-was-given-under-the-connectors-name-and-the-hub-checks-every-call.md)).
- **What was settled before this draft:**
  - each bot and each thing opened is turned on by the owner, and all
    are off at first;
  - no key and no connection file is shown to a bot;
  - the Docker socket is not passed on, and no container is privileged;
  - what was done is recorded.
- **A bot can be deceived.** It reads pull requests, issues, mail and
  pages others wrote. Quoting them as material lowers the chance that it
  obeys and is no boundary (ADR-0393, "What a deceived bot can still
  do"). So each opening is judged by the most a deceived bot can do with
  it.

## Decision

### An opening

1. **An opening is one named thing outside the sandbox that one bot may
   use, at one level.** "This cluster, these namespaces, see state" is
   one. It is made and turned on by the owner, in the bot's profile, as
   a grant in `hub.db` that `internal/permission` answers. A level that
   does more is another switch, off at first.
2. **The sandbox does not change.** No path, socket, address or
   credential is added to it. The bot asks, by a tool of `hub` or by the
   proxy it already has, and a process of the owner's outside the
   sandbox decides, connects and answers. Every request is checked when
   it is made, so turning an opening off stops the next one and ends
   connections that are open.
3. **Only a person turns one on.** No tool of a bot makes, widens or
   gives an opening, whatever ADR-0393's switches say. An opening is one
   of the things its decision 8 does not weigh: no bot changes the
   instructions of a bot that has one, unless the seventh switch there
   is on, and the screen says so where both would be on.
4. **It is for a personal bot in the host sandbox.** A registered bot,
   an errand's Bot, a confined Bot (bot ADR 0115), one that reads an
   outside request (ADR-0428) and a bot on a cluster are served none. In
   developer mode openings do nothing, since nothing there would hold a
   bot to them.
5. **The switch says the end of it in one line,** the line of §The most
   a deceived bot can do, before it is turned on. An opening with no
   such line is not built.
6. **What a bot reads can leave by its own internet access.** Turning
   the first opening on therefore proposes to hold that bot to named
   sites (`permissions.egress`), chosen already, and the owner may
   decline. The line shown says which of the two holds. The hosts of the
   bot's engine stay open in both.

### A cluster

7. **Kubernetes holds the bot, and garam narrows it further.** The wall
   to rely on is a ServiceAccount of the bot's own whose Role allows
   only what the level needs. garam's own check is a second wall and is
   never the only one: a request Kubernetes would allow and the level
   does not is a fault of the level, and the opening is refused.
   - garam writes the ServiceAccount, Roles and bindings as text. The
     owner reads and applies them. garam changes no permission of a
     cluster.
   - Outside the sandbox, garam has the owner's own `kubectl` ask for a
     token of that ServiceAccount, by the context the owner chose, for
     one hour. The token is in memory alone. The owner's login is used
     for that and for no request of a bot's.
   - With each new token garam asks the cluster what it may do
     (`SelfSubjectAccessReview`) for every row of decision 9. One that
     is allowed closes the opening and says which.
   - A cluster whose certificate is not checked is refused.
   - The Roles are listed out by garam. The cluster's `view` is not
     used, since what is installed in a cluster can add to it.
8. **Four levels, each a switch of its own.**

   | Level | What the bot can do | Where |
   |---|---|---|
   | See state | names, images, counts, conditions and events of workloads, Services and, where chosen, nodes | namespaces the owner lists |
   | Read logs | the logs of Pods | the same |
   | Restart and scale | evict a Pod so that its controller makes another; set a named workload's count within bounds the owner set | workloads the owner lists |
   | Work in its own namespace | make, change and delete workloads, ConfigMaps and Services | one namespace set apart for bots |

   - **See state** answers fields garam chose and not the object.
     Environment values, arguments and annotations are left out, since
     people keep passwords there. ConfigMaps and custom resources are
     not read.
   - **Restart and scale** gives the account `pods/eviction` in the
     namespace and `deployments/scale` or `statefulsets/scale` by name.
     It gives no `patch` of a workload: whoever may change a workload
     may have it mount any Secret of its namespace and run as any
     ServiceAccount there. Kubernetes' guide says so of creating one
     ([RBAC good practices, v1.36](https://v1-36.docs.kubernetes.io/docs/concepts/security/rbac-good-practices/)).
   - **Its own namespace** is for that reason one that holds nothing
     else. garam refuses to turn the level on unless the namespace
     enforces the `restricted` Pod Security Standard, has a quota that
     allows no NodePort and no load balancer, denies traffic to private
     addresses but for name lookup by a NetworkPolicy, and has no
     ServiceAccount with rights. The owner is told that a cluster whose
     network plugin ignores NetworkPolicy does not hold the last.
     A program there has the cluster's way to the internet, so holding
     the bot to named sites does not hold it, and the switch says so.
   - A change to what runs elsewhere goes through a pull request to
     whatever deploys it, which a person merges.
9. **Never, at any level and with no card:**

   | Refused | Why |
   |---|---|
   | reading a Secret: `get`, `list` or `watch` | a list answers the contents too |
   | `exec`, `attach`, `cp`, ephemeral containers | a shell with that Pod's files, keys and network |
   | port-forward, and `proxy` of a Pod, Service or node | a way round decision 13; `get` on `nodes/proxy` runs commands |
   | a token of any ServiceAccount, `impersonate` | acting as someone else |
   | Roles, bindings, `escalate`, `bind` | widening itself |
   | namespaces, nodes, webhooks, resource definitions, certificate requests, volumes of the cluster | cluster-wide effect |
   | `*` as a verb, resource or group | what it holds grows by itself |

10. **Tools first, `kubectl` for the bot's own namespace alone.**
    - The first three levels are tools of `hub` with typed arguments.
      The hub makes the request, so there is no path or header of the
      bot's to misread, and it can leave fields out of an answer.
    - In its own namespace a bot needs the usual programs. There garam
      serves the cluster's API at a reserved name of the bot's proxy.
      The connection file in the sandbox names that address and holds no
      credential. garam drops any credential or impersonation header the
      bot sends, puts the token in and refuses an upgraded connection.
      Kubernetes' Role is what holds it.

### Containers

11. **What needs a container engine is building an image, and running
    services and tests in containers.** Seeing what runs on the owner's
    own engine is not part of this, and nothing here reaches that
    engine.
12. **They run in a small virtual machine of the bot's own, made by
    [MICA](https://github.com/garamsh/mica), and the bot works in it
    through tools.** The bot stays in the host sandbox.
    - Four tools: start it, copy files between `/workspace` and it, run
      a command in it, throw it away. The engine and its usual commands
      are inside, so `compose` and tests that start containers work as
      they are, and no socket and no port is passed to the sandbox.
    - **No folder of the PC is attached**, `/workspace` included. garam
      never asks MICA for one. The host's network is not there to join:
      a container's "host" is the machine.
    - **The engine is rootless inside, for a user with no rights in the
      machine,** and garam asks for no privileged container. A bot that
      writes `--privileged` itself gets no more than that user has. The
      wall is the machine and not a check of that word.
    - Its network is public addresses alone, by MICA's policy and not by
      a setting inside. No opening, secret or stand-in reaches it. Where
      the bot is held to named sites, so is the machine, with the image
      registries the owner adds.
    - It has limits of processors, memory and disk. It ends after an
      hour without a command, and its disk goes with it. One runs for a
      bot at a time.
    - A PC without MICA is told what to install, by the owner. garam
      installs none and asks for no administrator's password for it.

    | Way | Folders of the PC, privileged, host network | Verdict |
    |---|---|---|
    | The PC's Docker socket | all open: it is root on the PC | no |
    | A proxy that filters that socket | closed as far as it knows every field | no, below |
    | Rootless Podman as the owner | not root, and still every file of the owner's | no |
    | Rootless engine in the sandbox | the sandbox would have to allow new namespaces and mounts | no |
    | Rootless BuildKit as another user | builds only; its steps share its network, which must be closed apart; the kernel is the PC's | not enough |
    | The whole bot in a microVM | closed | the better end, later: the engine's login and every tool must move too |
    | A MICA machine beside the bot | closed by a kernel of its own | **yes** |

    **Why no filtering proxy.** The request that makes a container has
    many fields that reach the host: binds, mounts, volume options,
    devices, capabilities, namespaces, runtimes, another container's
    volumes. A list of what to refuse is wrong with each version that
    adds one. A list of what to allow breaks the tools it was for. The
    filter and the engine must also read each request the same way, and
    [CVE-2024-41110](https://nvd.nist.gov/vuln/detail/CVE-2024-41110)
    was that: an engine passed an authorization plugin a request without
    its body. A miss there is root on the PC.

### The home network

13. **One opening is one web service: a scheme, a name or address, one
    port, and "read" or "read and change".** Never a range, a wildcard
    or a network, and no raw connection: one could carry a shell or a
    database, which garam could neither check nor describe.
    - The PC's egress gateway makes the connection. It already reaches a
      named destination at an internal address for a secret's site
      ([ADR-0442](./0442-a-clusters-administrator-declares-a-model-provider-and-a-trust-policy-garam-declares-bots-and-workspaces-and-a-cluster-bot-reaches-the-internet-but-never-the-clusters-own-network.md)
      decision 13). The fixed address, the methods and the check of the
      network below are new in it.
    - "Read" passes `GET` and `HEAD`. A service that changes something
      on a `GET` is one the owner is told not to open.
    - **The address is fixed when the owner turns it on.** garam looks
      the name up once, shows the address, and keeps it. A request that
      names exactly this service goes to that address, and no name is
      looked up for it again, so a name that comes to answer another
      address leads nowhere. A new address is the owner's to confirm.
    - For `https` the certificate's key is kept too, and another one
      closes the opening until the owner looks. For `http` nothing
      proves which device answers, and the screen says so.
    - **It holds on the network it was made on.** On another network the
      same private address is somebody else's device. garam keeps what
      identifies the network's router and closes the opening elsewhere.
      This stops a mistake, and not someone who copies that router.
    - A redirect is answered to the bot and not followed. What it names
      is a new request, checked as any other.
    - A login of the service is a secret given to the bot by its
      stand-in and is not part of the opening.
14. **Refused whatever the owner writes,** checked when it is turned on
    and at each connection:
    - loopback, every address of the PC, and the networks that exist
      only inside it, such as its container bridges;
    - link-local, where clouds serve metadata, and the clouds' other
      metadata and platform addresses, by the list the egress gateway
      keeps;
    - the network's router and its name servers, as the PC knows them
      then;
    - unspecified, multicast, broadcast and shared (`100.64.0.0/10`)
      addresses, and an IPv6 address that carries one of these;
    - a cluster's API or a container engine's port, which have openings
      of their own or none.

### Asking

15. **An act that reaches what people rely on is asked, and the rest is
    not.**

    | Act | Asked |
    |---|---|
    | See state, read logs, "read" at home | no |
    | Anything in the bot's own namespace or machine | no |
    | Restart and scale | each time |
    | A change at a home service | each time |
    | Decision 9 and 14 | refused, never asked |

    - The question is a card of ADR-0432 of a new kind, `act`. garam
      draws the target, the act and the state it read; the bot's reason
      stands apart, marked as the bot's. The press does that one act
      once. There is no "allow from now on".
    - garam reads the target again at the press. Where it changed, the
      card is drawn anew.
    - Ten acts an hour for a bot at most, asked ones included.
16. **When the owner is away, nothing more is allowed.**
    - A card waits, and no time answers it. After 24 hours it lapses as
      not done. The bot goes on with other work.
    - A turn no person started (an automation, or a message, task or
      event that woke the bot) uses an opening only where the automation
      or the rule that woke it names that opening, and then only the
      acts that are not asked. An asked act leaves a card.
    - An automation that allows every tool allows no opening.

### The record

17. **Every request is recorded, before it is sent.** Where it cannot be
    recorded it is refused.
    - Kept: when, which bot, which conversation or automation, which
      opening, the act and its target, whether it was allowed, refused
      or asked and who pressed, and how it ended, with the size and
      time.
    - Not kept: an answer, a log's text, a body, a query, a header, a
      command's output or a secret.
    - It is a table of `hub.db`, which no sandbox reaches, for 90 days
      and 100,000 rows. It is shown on the bot's page. A bot has no tool
      to read or change it. garam.sh is sent none of it.
    - In the cluster, the bot's own ServiceAccount names it in the
      cluster's audit log too, where one is kept.

## The most a deceived bot can do

The line shown at each switch. "Send out" is by the bot's own internet
access (decision 6).

| Opening | The most |
|---|---|
| Cluster, see state | It can send out what runs in these namespaces, and change nothing. |
| Cluster, read logs | It can send out everything these logs hold, passwords printed there included. |
| Cluster, restart and scale | It can ask you to restart or resize these workloads, and does so only when you press. |
| Cluster, its own namespace | It can run any program there within the quota, with the internet, and delete all that is in it. |
| Containers | It can run any program in a throwaway machine that reaches the internet and nothing of yours. |
| Home, read | It can send out everything this one service shows. |
| Home, read and change | It can also ask you for a change at this service, and makes it only when you press. |

What no opening changes: a bot can write a false reason on a card, and
two openings of one bot add up. A fault in the kernel, in MICA, in
Kubernetes or in garam itself is outside these lines.

## Order

Each step is of use alone, and the next is not promised by it.

1. **See the state of one cluster**, from the owner's chat alone: the
   opening and its screen row, the record, the three tools, the
   ServiceAccount's text, the token and its check. It changes nothing
   anywhere, answers no log and no environment value, and needs no
   card. Everything later stands on its parts.
2. Logs, and openings named by an automation.
3. Home, read.
4. The card `act`, with restart and scale, and then changes at home.
   ADR-0432's cards come first.
5. The container machine, once MICA releases a machine garam can make on
   one host. At
   garamsh/mica@8b1b2c0b6b5c67d2605533fe23ef3fbc6ddcff57 it needs KVM
   and a daemon that runs as root, and its `docker` plugin runs the
   engine as the machine's root, so a rootless one is to be made.
6. The bot's own namespace, with `kubectl`.

## For the owner to decide

- Which of the openings are wanted at all, and whether step 1 is the
  first.
- Whether holding a bot with an opening to named sites is proposed, as
  here, or required.
- Whether restart and scale is asked each time. ADR-0393 turned such
  cards down for what a bot does to other bots. The draft asks here
  because the effect is outside garam and garam cannot put it back.
- Whether an owner's PC may be asked to carry MICA for containers, or
  that work waits until a whole bot runs in a microVM.

## Consequences

- The work that needed developer mode is cut into parts that each have a
  bound. Some of it stays out: an interactive shell in a Pod, a raw
  connection at home, and anything that needs the PC's own engine.
- The owner has to apply a text to the cluster once for each bot, and
  again for each level.
- A bot's own namespace and its machine cost the owner's resources.
- The hub, the egress gateway and MICA each gain a duty. The first
  security review is due at each step and not at the end.
- While this is proposed, [desktop-hub.md](../desktop-hub.md) lists it
  as an open question. The pull request that accepts it moves it to that
  document's decisions and adds the gateway's part to
  `bot/docs/architecture/security.md`.

## Signs the decision was wrong

- Owners go on turning on developer mode for work an opening was for.
- Owners press `act` cards without reading, or ask to have them off,
  more often than they refuse one.
- A bot reaches a Secret, a host folder or an address no opening names.
- Openings are left on for bots that have not used them in a month.
- The fields of "see state" are so few that every bot is given logs too.

## Options considered

- **Developer mode for the bots that need it.** Rejected: it has no part
  between nothing and everything the owner has.
- **The owner's own cluster login behind a filter of garam's.**
  Rejected: each miss of the filter would be an administrator's request.
  With an account of the bot's own a miss reaches what its Role allows.
- **`kubectl` everywhere, by a proxy.** Rejected for what others' work
  runs in: an answer is then the whole object, environment values
  included.
- **An address range or "my home network" as one opening.** Rejected:
  nobody can say in a line what it reaches, and it grows with each
  device.
- **Asking for each read.** Rejected: people learn to press, and the
  card stops being a check.
- **An allow that lasts an hour for asked acts.** Rejected for now: it
  is the hour a deceived bot would wait for.
