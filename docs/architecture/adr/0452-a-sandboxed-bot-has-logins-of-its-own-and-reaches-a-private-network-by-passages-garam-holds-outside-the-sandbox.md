# ADR 0452: A sandboxed bot has logins of its own, and reaches a private network by passages garam holds outside the sandbox

> Status: accepted, not built; adds to ADR-0220, ADR-0324 and ADR-0366
> Date: 2026-12-27

**Only the first step of §Size and order is to be built now.** The
others are the direction, and each is built when there is a use for it.
Facts about this repository were read at
d6da0ccbee3ece0ab5f164daa1f04e9e1dd1d23b.

## Contents
- Context
- Decision
- What each program meets
- What stand-ins do and do not do
- What was tried
- What a deceived bot can still do
- Size and order
- Options considered
- Consequences
- Signs the decision was wrong
- What was settled with the draft
- Sources

## Context

A bot's work on a PC runs in an OS sandbox
([ADR-0220](./0220-a-bots-work-runs-on-the-host-in-an-os-sandbox-by-default-and-a-container-or-a-microvm-is-a-choice.md)).
It sees no login of the owner's and no address that is not public. An
owner who wants a bot to look at a cluster, a database or a machine at
home, or to work with a cloud account, has one choice today: to run the
bot with no sandbox, which gives it all that the owner has.

What is there already:

- A bot has a home folder of its own, which stays between tasks. A
  program's login kept there belongs to that bot alone.
- An HTTP secret reaches a bot as a stand-in the egress gateway swaps
  ([ADR-0324](./0324-a-personal-secret-is-kept-only-in-its-pcs-keychain-and-reaches-a-bot-only-as-a-stand-in-and-the-desktop-reads-an-organizations-api-keys-by-name-alone.md)).
- The sandbox's network has loopback alone. A helper in it joins one
  loopback port to the egress proxy's socket outside.
- The owner can take over a bot's browser, type in it and hand it back
  ([ADR-0366](./0366-a-bot-works-a-browser-a-phone-or-a-desktop-through-one-versioned-set-of-screen-tools-and-this-desktop-is-a-target-its-owner-turns-on-with-a-visible-stop.md)).

## Decision

### Logins

1. **A login is the bot's own.** It is kept in the bot's home folder or
   its browser's profile, apart from every other bot's. garam copies no
   login of the owner's into a sandbox and offers no button for it.
2. **The narrowest way that works is offered first.**
   1. A stand-in, so that the value never enters the sandbox.
   2. A passage's own credential (decision 17), which ends in an hour.
   3. A sign-in by a code the owner approves in their own browser.
   4. A sign-in by the owner in the bot's browser.
3. **garam starts a sign-in by code, and not the bot.** A code can be
   anybody's: an attacker's code, shown by a deceived bot, would sign
   the attacker in as the owner
   ([RFC 8628](https://www.rfc-editor.org/rfc/rfc8628.html) section
   5.4).
   - The owner starts it on the bot's Logins page. garam runs the
     program from the PC's read-only system folders, in a sandbox of its
     own with an empty home and none of the bot's files.
   - That sandbox reaches the hosts of that one sign-in and no other. It
     has no keyring, so the program is told to write its login to a
     file: `gh` with `--insecure-storage`, `aws` as it always does.
   - The page shows the code, and the address only where garam knows it.
     For `gh` it is GitHub's own. For `aws`, run with
     `--use-device-code`, the owner gives the start address and the
     region, and the page shows an address of that start address or of
     AWS's sign-in service in that region and refuses another.
   - The page says: "Approve only a code shown on this page."
4. **The page asks for an account made for the bot.** A login a bot can
   read is one a deceived bot can send away, so what bounds it is what
   the account may do. The page says so before the sign-in, and names
   the narrow kind where the service has one.
5. **Each login is listed and ended by itself.** The page lists what is
   there by the names of its files and never by their contents. "Sign
   out" runs the program's own sign-out in a sandbox given those files
   and nothing else, deletes them, and links the service's page where
   the login is revoked. Where garam cannot tell that the service ended
   it, the page says so.
6. **garam follows no link in the bot's home.** Whatever it puts there,
   lists there or deletes there is done in a sandbox that is given that
   home and nothing else of the owner's, by the rule of
   [ADR-0394](./0394-an-organization-keeps-a-seat-for-a-members-bot-that-either-side-may-start-and-both-agree-to-and-every-bot-shows-which-ai-runs-it-and-where.md)
   for a folder a bot can write.

### Passages

7. **A passage is one name in the sandbox and one address and port
   outside.** The owner adds it for one bot; it is off until they turn
   it on. The address is a literal one, not a name. There is no range,
   no list of ports, no UDP and no lookup of names through it.
8. **The bot has no WireGuard, and no key of one.** In the sandbox each
   passage is a loopback address of its own with the service's real
   port. The sandbox's `/etc/hosts` gives it its name, and `NO_PROXY`
   holds that name. The helper joins it to a Unix socket outside, one
   for each passage. Nothing on that socket names a target, so there is
   nothing to ask for another one. This is simpler than a tunnel to
   garam and does more:
   - no program needs to know a proxy, a route or a tunnel;
   - there is no key in the sandbox to send away;
   - no list of allowed addresses has to be right, because the sandbox
     has no route to the network at all.

   The sockets are in one folder of garam's for each bot, bound
   read-only by the socket directories interface 3 has (`SocketDirs`,
   SOCK-1). That field carries a folder and no more, so the names and
   ports the helper listens at are one new field beside it.
9. **The far end is held by a program of garam's own,** beside the
   daemon and the egress gateway and apart from both. The desktop app
   runs one for each bot and way out, with no privilege, and gives it
   the tunnel's key, where it has one, on standard input from the PC's
   keychain. It parses what another network sends, so it holds no other
   secret, the cluster's among them. The egress gateway is unchanged: it
   works on HTTP, and a passage carries bytes it does not open.
   - The program ends with the app, and no passage is open while the app
     is not running. An update of the app ends it and what is open on
     it. The new version checks each passage as at any connection and
     opens it again; a command that was cut sees a closed connection and
     is not run again by garam. A tunnel of the PC's own is not touched.
10. **There are two ways out, and the owner picks one for each
    passage.**
    - **By a tunnel the PC already has.** Only a tunnel can be picked:
      an interface of the kind `wireguard` or `tun`. garam keeps its
      number, name, kind and addresses, and compares all four at each
      connection. It then binds the connection to the number
      (`SO_BINDTOIFINDEX`) and not the name, which another interface can
      take. Linux allows both to an ordinary program since 5.7.
    - An interface that is down or gone refuses the connection, and
      garam never tries another way.
    - **Made anew:** the number is new each time the PC or the tunnel
      starts. Where the number alone differs, the app binds to the new
      one and checks the other end itself, before any connection of the
      bot's and sending no credential. The certificate must come from
      the authority the owner gave and hold the name kept for the
      passage. Where the owner gave no authority, it must have the
      fingerprint they confirmed. If so garam keeps the new number and
      asks nobody, so a bot that works while nobody is there goes on. If
      nothing answers, the passage stays closed and garam checks again
      at the next connection.
    - **Changed:** where the name, the kind or an address differs, or
      the check finds another certificate, the passage closes and stays
      closed until the owner confirms it. The page shows what changed.
    - **By a tunnel of garam's own.** The owner gives a WireGuard
      configuration made for this bot, or garam makes a key and shows
      its public half. garam runs that end in user space
      (`wireguard-go` with gVisor's network stack). It adds no
      interface, route or name server to the PC and accepts no
      connection from the far side.
11. **A bot's own peer is not a wall.** A peer added to a network's VPN
    often reaches all of that network, and the list of addresses in its
    own configuration limits only the side that keeps it. The wall is
    the passage, which garam holds. The page therefore never gives the
    configuration to the bot, and tells the owner to narrow the peer at
    the far side too where that can be done.
12. **Equal address ranges cannot meet.** The network the PC is on and
    the far one are often both the same private range. A passage's
    connection exists only on its interface or in garam's own stack, so
    the PC's routes never choose. With the tunnel down it fails; it does
    not reach the device near by that has the same address.
13. **The other end proves which it is.** When a passage is turned on
    garam connects once and checks the certificate with the authority
    the owner gave, or shows them its fingerprint. The bot's connection
    file carries that authority, so each connection is checked again by
    the program that makes it. The first step adds passages for TLS
    alone. SSH's host key and PostgreSQL's TLS come with the fourth
    step. A service that proves nothing is refused, with the reason.
14. **Some addresses are never a passage.** An IPv4 address mapped into
    IPv6, or carried under NAT64's well-known prefix, is read as that
    IPv4 address.
    - Unspecified, loopback, link-local, multicast and broadcast, of
      both kinds.
    - The clouds' metadata services outside link-local, such as
      `fd00:ec2::254` and `fd20:ce::254`.
    - By the PC's own tunnel, each address the PC itself has. garam
      reads them at every connection, since they change.
15. **Turning a passage off ends what is open on it,** at once. A new
    passage is seen only once the bot's sandbox is started again, since
    its names and listeners are laid when it starts. garam does that
    between two tasks, keeping the bot's files, and the page says so.
    Turning a passage the sandbox already has on again needs no start.

### A cluster

16. **`kubectl` runs as it is.** garam writes the bot a connection file
    with the passage's name, the certificate's name, the authority and a
    token file. These are in garam's own folder of decision 8 and
    read-only in the sandbox, not in the bot's home. What the bot may do
    is what the Role of its own ServiceAccount says. garam reads no
    command and makes no request in the bot's place.
17. **The bot holds a token of one hour and nothing that renews it.**
    The desktop app asks the cluster for it (`TokenRequest`), as a
    client of the same passage. It checks the certificate itself, so the
    program outside the sandbox sees neither credential.
    - It names the API server's own audience, which the owner's file
      gives, and an hour. The cluster may answer a shorter life, so
      garam reads when the token really ends from the answer.
    - It writes the file anew when two thirds of that life are gone, by
      the clock on the wall and not by a timer, which stops while the PC
      sleeps. It looks again when the PC wakes. While the passage is
      closed it asks for none.
    - It asks with an issuer: another ServiceAccount, which may do
      nothing but make tokens for that one account. Its credential lasts
      90 days at most and is in the PC's keychain. The owner makes both
      accounts with a file garam shows, by their own login, which garam
      does not see.
    - Turning the passage off ends the token's use from this PC at once.
    - **If the issuer's credential gets out,** whoever has it and
      reaches the cluster can ask for tokens of the bot's account that
      last longer than an hour, as long as the cluster allows, and for
      another audience: a Role limits neither. Deleting the issuer
      leaves those tokens good. So the page says to delete both
      accounts, and the bot's own is what ends its tokens.
18. **The Role garam suggests** reads the state of workloads and their
    logs in the namespaces the owner names. It leaves out Secrets,
    `exec`, `attach`, `portforward`, `proxy` and the making of tokens:
    the last five turn one port into many. The owner may write another
    Role; garam shows which of these it holds.

### Whose work may use them

19. **Which turn opens a passage** follows
    [ADR-0450](./0450-a-change-in-a-bots-inbox-or-the-end-of-a-wait-wakes-it-with-one-line-and-work-that-began-in-outside-words-stays-restricted.md),
    decision 26. garam decides it outside the sandbox.

    | Turn | Opens |
    |---|---|
    | Begun by the owner's own words | the passages that are on |
    | Begun by garam, for a message, a due time, a wait or a meeting | only those the automation or rule that woke it names |
    | A restricted task, or a turn marked as outside work | none |

    - A passage is the sandbox's and not one turn's. While a turn that
      may not use it runs there, it is closed.
    - **Closed first, then told.** When a hub tool is about to give a
      turn outside content, garam closes the passages and ends what is
      open on them, and gives the content only once that is done.
    - **Opened only in a sandbox with nothing left in it.** After a
      marked turn garam ends every process of that sandbox, and only
      then may a passage open for a later turn. A program left behind
      would otherwise wait for it.
    - **This holds for passages and not for logins.** A login file the
      bot can read cannot be taken back from a turn that reads outside
      content. A restricted task has none, since it runs where there is
      no file of the bot's. An ordinary turn that becomes marked has
      them, and the Logins page says so. The same turn can read the
      cluster's token too, which is of use only where the cluster can be
      reached.
20. **They are for the owner's personal bots in the sandbox.** A bot
    registered with an organization has neither logins of this kind nor
    passages: its networks and accounts are the organization's to give,
    by a decision of its own. A bot on a cluster, a confined bot and an
    errand's bot have none. A bot that runs without isolation (ADR 0451,
    garamsh/garam#3709) needs none.
21. **Docker, virtual machines, and this PC's packages and settings are
    not reached this way.** No passage leads to a socket of the PC's.

### A bot deleted or moved

22. **Deleting a bot ends all of it.** Its passages close, their
    programs end, and the tunnel's key and the issuer's credential leave
    the keychain. Its login files are removed for good and not put in
    the trash, by the one list that does it today (bot ADR 0116). The
    page that confirms it lists each login and peer to revoke at its
    service, with the links.
23. **Nothing moves with a bot.** A copy, another PC, an organization or
    a cluster starts with no login and no passage.

### Where a runner would attach

24. A passage's far end is a socket garam serves outside the sandbox. A
    later decision could put a fixed program there in place of an
    address: the bot asks for one of the commands the owner set, and
    gets its result. The name, the switch, the rule of decision 19 and
    the way it ends would be the same. This ADR leaves the room and
    nothing else. Whether there is to be such a runner is decided after
    ADR 0451 and the first step here have been used.

### Beside ADR 0448

25. ADR 0448, proposed in garamsh/garam#3701, has garam make each
    request in the bot's place. It stays a candidate for after the first
    release. This one asks less of garam and leaves the limits to the
    account.

## What each program meets

| Program | Public address | Passage |
|---|---|---|
| Knows a proxy: `kubectl`, `gh`, `aws`, git over HTTPS | the egress proxy, for the bot's allowed sites | straight to the name, since `NO_PROXY` holds it |
| Knows none: `ssh`, git over SSH, `psql` | not reached, as today | straight to the name |

- A certificate rarely holds the passage's name. `kubectl` takes
  `tls-server-name`. The owner may instead name the passage as the
  service names itself, which `psql` with `verify-full` needs.
- Git over SSH to a public service stays closed. Git over HTTPS with a
  stand-in does the same work.

## What stand-ins do and do not do

A stand-in works where the program sends the secret as it is, in an HTTP
header to a public site.

| Login | Stand-in | Else |
|---|---|---|
| A token for `gh`, git over HTTPS, an API key | yes | |
| An app connected in garam (ADR-0346) | yes | |
| AWS | no: the program signs with the key | a sign-in by code, whose keys end by themselves |
| An SSH key | no | a key made in the bot's home, for the bot alone |
| A database password | no: it is proved and not sent | a database account of the bot's own |
| A client certificate | no | not in the first release |
| A cluster's token by a passage | no: the gateway does not see inside | the token of one hour |
| A site signed in by a page | no | the bot's browser |

**The bot's browser.** The screen for the owner's sign-in is built: take
over, click, type, with a hidden field for a password, hand back, and
clear the profile. Three things bound it:

- The browser reaches the sites of its own list alone, so the hosts of
  the sign-in service must be on it.
- It signs in the browser and not the programs of the shell.
- Whether each service lets a browser of this kind sign in, and how a
  passkey would work, has not been measured.

## What was tried

One script, in a network namespace of its own with no way out, touching
no tunnel, cluster or login of a real person. A Kubernetes API server
(envtest 1.36.2) stood behind a second user-space WireGuard end. A
neighbour on the near network had the same address. The sandbox was made
by `bwrap` with loopback alone and no capability, as garam's is; it was
not garam's own. `kubectl` was 1.37.4, OpenSSH 10.6, Linux 7.3.9. All 31
checks passed in the last run.

| Question | Seen |
|---|---|
| `kubectl` by garam's own tunnel | reads the workloads; Secrets, deletes and other namespaces are refused by the Role |
| The token | 3600 seconds, asked for through the passage by an issuer that can do only that |
| `ssh`, which knows no proxy | works by its name, the host key checked |
| The name left out of `NO_PROXY` | `kubectl` asks the proxy and fails |
| The allowed address itself, another port of it, another address, the tunnel's own port | none is reached from the sandbox |
| The tunnel's key and the issuer's credential | not found in the sandbox; the same search finds the hour's token |
| A bot with no passage | reaches none |
| The neighbour with the same address | reached 0 times; a plain connection from the PC reaches it |
| Connections from the far side back into the PC, three ports | refused |
| Turned off while in use | the open connection ends and the next is refused |
| The far end gone | fails; the neighbour is not reached |
| By the PC's own tunnel, bound to it, without privilege | `kubectl` reads |
| That tunnel down, then deleted | fails; a connection not bound reaches the neighbour |
| Another device behind the same way | refused by its certificate |

The program outside used 14 MB of memory with one tunnel and two
passages. The tunnel of the PC's own was a pair of virtual interfaces
and not a WireGuard one. The trial was made before this text was
settled and differs in two things: it bound to the interface by its
name, and the program outside asked for the token.

**Tried apart:** an ordinary program on the same Linux binds a socket to
an interface's number, and cannot then bind it to another.

**Not tried:** the rest of decisions 10 and 19, `psql`, IPv6, a tunnel
through a real router, a PC that sleeps, speed, a sign-in by code to a
real service, garam's own sandbox with its Landlock rules, and a real
cluster.

## What a deceived bot can still do

- **Use what it has.** Within a passage and a login it can do all the
  account may. The Role and the account are the limits.
- **Send away what it can read.** That is a login file, or an answer of
  the cluster. Three things bound it: the sites the bot may reach, that
  a token for a private address is of no use elsewhere, and that a token
  ends in an hour. A login for a public service has only the first and
  its own narrowness.
- **Go further from the far end.** An SSH account can open connections
  from its own machine, and a cluster Role with `portforward` can too.
  The page says so for SSH, and advises an account that cannot.
- **Be deceived in the owner's own turn.** A web page or an issue the
  bot reads with its shell carries no mark, so decision 19 does not see
  it.
- **Leave something for later.** A marked turn can write a file in the
  bot's folder that a later turn, with a passage open, runs.

**What is not in a sandbox is not held by any of this.** A bot that runs
without isolation, and any other program of the owner's account on the
PC, can connect to a passage's socket and read the issuer's credential
and the tunnel's key from the keychain. The sandbox keeps isolated bots
from them and nothing keeps that account from its own. So the page of a
passage names each bot of this PC that is not isolated and says that it
can use the passage too, and the screen that turns isolation off says
the same.

## Size and order

**Step 1 is what is built now:** passages by the PC's own tunnel, for a
cluster. It has the program outside, the helper's listeners and names,
the page and the token.

- **It waits for the marks of ADR-0450.** Without them garam cannot tell
  which turn may open a passage.
- The new field of interface 3 (decision 8) is decided by an ADR of
  `bot/`.
- The program made for the trial, both ends and its fakes, is 323 lines.
  The product's part of it is the smaller one, and the page, the checks
  of decision 10, the order of decision 19 and the tests are the work.
- **It is done when** all of these are seen in garam's real sandbox and
  with a real cluster, by an account that can only read:
  - `kubectl` reads the state of workloads through the passage;
  - Secrets and every write are refused by the cluster;
  - an address and a port no passage names are not reached;
  - the tunnel down refuses the passage;
  - the tunnel made anew opens it with nobody asked, once the other end
    has proved the same;
  - another end behind the new tunnel, or a changed address of it,
    closes the passage and asks the owner;
  - a turn that reads outside content has lost the passage before it
    has the content;
  - the token is renewed after the PC has slept.

**The rest is built when there is a use for it,** each apart:

- Step 2, garam's own tunnel. It adds `wireguard-go` (MIT) and gVisor
  (Apache-2.0) to that one program and to nothing else.
- Step 3, the Logins page, with `gh` and `aws`.
- Step 4, SSH and PostgreSQL passages, with the checks of who answers.

## Options considered

- **A WireGuard end in the sandbox, with garam as its only peer.** It
  is also safe, since garam would narrow it. Rejected: it needs a second
  tunnel, a user-space network stack in each sandbox and a way for each
  program into it, and ends at the same address and port.
- **The bot as a peer of the owner's own VPN.** Rejected: it reaches the
  whole network, and its key is where the bot can read it.
- **A SOCKS or HTTP proxy for private addresses.** Rejected: `ssh`,
  `psql` and git over SSH need a setting each, and the bot would name
  the target, so a list would have to be right.
- **Routes or an interface on the PC.** Rejected: they need root, and
  equal ranges would meet.
- **The tunnel in the egress gateway.** Rejected: that program holds the
  secrets of every bot, and would parse another network's packets.
- **The tunnel in the daemon.** Rejected for the same reason; a fault
  there would also stop every bot.
- **A copy of the owner's logins.** Rejected: it has all the owner's
  rights and cannot be ended for the bot alone.
- **A cluster token that does not end.** Rejected: a copy that got out
  would stay good.
- **An issuer credential held by the bot.** Rejected: the bot would hold
  what makes tokens, which is a login that lasts.

## Consequences

- An owner sets up an account and a passage for each bot. That is more
  work than a bot without isolation, and garam can shorten it with a
  file to apply and a check.
- From step 2 garam has a program that holds tunnel keys, to be kept up
  to date with its two libraries.
- A tunnel made anew asks the owner nothing while the other end proves
  the same. One whose addresses change each time asks each time.
- A service whose address changes stops working until the owner edits
  the passage.
- [desktop-hub.md](../desktop-hub.md) lists this among its decisions as
  not built. The pull request that builds step 1 writes there what is
  built, and adds the part outside the sandbox to
  `bot/docs/architecture/security.md`.
- [screen-targets.md](../screen-targets.md) still says that the
  desktop's Screen tab is not built. That is for a change of its own.

## Signs the decision was wrong

- Owners turn a bot's isolation off for work a passage was for.
- A bot reaches an address no passage names, or a device near by that
  has the same address.
- Owners give a bot their own administrator's account, because making a
  narrow one is too much work.
- Owners are asked often about a changed tunnel, and confirm it without
  reading.
- An owner approves a code that garam's page did not show.
- More than a few services need a range or UDP.

## What was settled with the draft

The choices the draft left open were settled on 2026-12-27.

| Question | Settled | Not taken |
|---|---|---|
| What is built | step 1; the rest when there is a use | all four steps |
| The first way out | the PC's own tunnel | both at once |
| Services that prove nothing, such as plain HTTP at home | refused | allowed with a warning |
| An SSH key for the bot, with step 4 | a file in its home, made for it alone | an agent outside the sandbox that signs, which is better and more work |
| A turn garam started | the passages its rule names (ADR-0450 decision 26) | all that are on |
| The issuer's credential | 90 days at most | a shorter time |
| A runner of set commands | the room for it alone | a design here |

## Sources

- [WireGuard](https://www.wireguard.com/), and its user-space network
  stack,
  <https://pkg.go.dev/golang.zx2c4.com/wireguard/tun/netstack>
- Linux: `SO_BINDTOIFINDEX`, commit
  f5dd3d0c9638a9d9a02b5964c4ad636f06cf7e2c, and binding to an interface
  without privilege, commit c427bfec18f2190b8f4718785ee8ed2db4f84ee6
- Metadata by IPv6:
  [AWS](https://docs.aws.amazon.com/AWSEC2/latest/UserGuide/instancedata-data-retrieval.html)
  and
  [Google Cloud](https://docs.cloud.google.com/compute/docs/metadata/querying-metadata)
- [RFC 8628](https://www.rfc-editor.org/rfc/rfc8628.html), sign-in by a
  code
- Kubernetes: TokenRequest,
  <https://kubernetes.io/docs/reference/kubernetes-api/authentication-resources/token-request-v1/>,
  [ServiceAccounts](https://kubernetes.io/docs/reference/access-authn-authz/service-accounts-admin/)
  and
  [good practice for Roles](https://kubernetes.io/docs/concepts/security/rbac-good-practices/)
- [`gh auth login`](https://cli.github.com/manual/gh_auth_login) and
  [`gh auth logout`](https://cli.github.com/manual/gh_auth_logout),
  which revokes the one token
- AWS's sign-in for its command line, with `--use-device-code`,
  <https://docs.aws.amazon.com/cli/latest/userguide/cli-configure-sso.html>
- PostgreSQL's checks of a certificate,
  <https://www.postgresql.org/docs/current/libpq-ssl.html>
