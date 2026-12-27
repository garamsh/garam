# ADR 0452: A sandboxed bot has logins of its own, and reaches a private network by passages garam holds outside the sandbox

> Status: proposed, not built; adds to ADR-0220, ADR-0324 and ADR-0366
> Date: 2026-12-27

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
- Open questions
- Sources

## Context

A bot's work on a PC runs in an OS sandbox
([ADR-0220](./0220-a-bots-work-runs-on-the-host-in-an-os-sandbox-by-default-and-a-container-or-a-microvm-is-a-choice.md)).
It sees no login of the owner's and no address that is not public. An
owner who wants a bot to look at a cluster, a database or a machine at
home, or to work with a cloud account, has one choice today: developer
mode, which gives the bot all that the owner has.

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
   2. A passage's own credential (decision 15), which ends in an hour.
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
   - The page shows the address, which must be the one garam knows for
     that program, and the code. The files the program then wrote go to
     the bot's home.
   - The page says: "Approve only a code shown on this page." The first
     programs are `gh` and `aws`.
4. **The page asks for an account made for the bot.** A login a bot can
   read is one a deceived bot can send away, so what bounds it is what
   the account may do. The page says so before the sign-in, and names
   the narrow kind where the service has one.
5. **Each login is listed and ended by itself.** The page lists what is
   there by the names of its files and never by their contents. "Sign
   out" runs the program's own sign-out, deletes the files, and links
   the service's page where the login is revoked. Where garam cannot
   tell that the service ended it, the page says so.

### Passages

6. **A passage is one name in the sandbox and one address and port
   outside.** The owner adds it for one bot; it is off until they turn
   it on. The address is a literal one, not a name. There is no range,
   no list of ports, no UDP and no lookup of names through it.
7. **The bot has no WireGuard, and no key of one.** In the sandbox each
   passage is a loopback address of its own with the service's real
   port. The sandbox's `/etc/hosts` gives it its name, and `NO_PROXY`
   holds that name. The helper joins it to a Unix socket in a folder
   mounted read-only, one socket for each passage. Nothing on that
   socket names a target, so there is nothing to ask for another one.
   This is simpler than a tunnel to garam and does more:
   - no program needs to know a proxy, a route or a tunnel;
   - there is no key in the sandbox to send away;
   - no list of allowed addresses has to be right, because the sandbox
     has no route to the network at all.
8. **The far end is held by a program of garam's own,** beside the
   daemon and the egress gateway and apart from both. The desktop app
   runs one for each bot and way out, with no privilege, and gives it
   its key on standard input from the PC's keychain. It parses what
   another network sends, so it holds no other secret. The egress
   gateway is unchanged: it works on HTTP, and a passage carries bytes
   it does not open.
9. **There are two ways out, and the owner picks one for each
   passage.**
   - **By a tunnel the PC already has.** garam binds the connection to
     that network interface (`SO_BINDTODEVICE`), which Linux allows an
     ordinary program since 5.7. An interface that is down, gone or not
     the one the owner picked refuses the connection. garam never tries
     another way.
   - **By a tunnel of garam's own.** The owner gives a WireGuard
     configuration made for this bot, or garam makes a key and shows its
     public half. garam runs that end in user space (`wireguard-go` with
     gVisor's network stack). It adds no interface, route or name server
     to the PC and accepts no connection from the far side.
10. **A bot's own peer is not a wall.** A peer added to a network's VPN
    often reaches all of that network, and the list of addresses in its
    own configuration limits only the side that keeps it. The wall is
    the passage, which garam holds. The page therefore never gives the
    configuration to the bot, and tells the owner to narrow the peer at
    the far side too where that can be done.
11. **Equal address ranges cannot meet.** The network the PC is on and
    the far one are often both the same private range. A passage's
    connection exists only on its interface or in garam's own stack, so
    the PC's routes never choose. With the tunnel down it fails; it does
    not reach the device near by that has the same address.
12. **The other end proves which it is.** When a passage is turned on
    garam connects once and shows the owner the certificate's or SSH
    host key's fingerprint, or checks it with the authority they gave.
    The bot's connection file carries that authority, so each connection
    is checked again by the program that makes it. The first release
    adds passages for TLS, SSH and PostgreSQL's TLS alone; a service
    that proves nothing is refused, with the reason.
13. **Some addresses are never a passage:** loopback, link-local with
    the clouds' metadata addresses, multicast, and by the PC's own
    tunnel each address of the PC itself.
14. **Turning a passage off ends what is open on it,** at once. Turning
    one on for the first time takes effect at the bot's next task.

### A cluster

15. **`kubectl` runs as it is.** garam writes the bot a connection file
    with the passage's name, the certificate's name, the authority and a
    token file. What the bot may do is what the Role of its own
    ServiceAccount says. garam reads no command and makes no request in
    the bot's place.
16. **The bot holds a token of one hour and nothing that renews it.**
    garam asks the cluster for it (`TokenRequest`) through the same
    passage and writes the file anew before it ends, only while the
    passage is on.
    - garam asks with an issuer: another ServiceAccount, which may do
      nothing but make tokens for that one account. Its credential lasts
      90 days at most and is in the PC's keychain. The owner makes both
      accounts with a file garam shows, by their own login, which garam
      does not see.
    - Deleting the bot's ServiceAccount ends every token of it. Turning
      the passage off ends their use from this PC at once.
17. **The Role garam suggests** reads the state of workloads and their
    logs in the namespaces the owner names. It leaves out Secrets,
    `exec`, `attach`, `portforward`, `proxy` and the making of tokens:
    the last five turn one port into many. The owner may write another
    Role; garam shows which of these it holds.

### Whose work may use them

18. **Work that began in outside words uses neither**
    ([ADR-0450](./0450-a-change-in-a-bots-inbox-or-the-end-of-a-wait-wakes-it-with-one-line-and-work-that-began-in-outside-words-stays-restricted.md)).
    - A restricted task runs where there is no shell, no file of the
      bot's and no passage.
    - garam also opens a passage only while a task runs that carries no
      mark of outside work, and closes it for the rest of a turn that a
      hub tool gave outside content. It decides this outside the
      sandbox.
19. **The first release is for the owner's personal bots in the
    sandbox.** A bot registered with an organization has neither logins
    of this kind nor passages: its networks and accounts are the
    organization's to give, by a decision of its own. A bot on a
    cluster, a confined bot and an errand's bot have none. A bot in
    developer mode needs none.
20. **Docker, virtual machines, and this PC's packages and settings are
    not reached this way.** No passage leads to a socket of the PC's.

### A bot deleted or moved

21. **Deleting a bot ends all of it.** Its passages close, their
    programs end, and the tunnel's key and the issuer's credential leave
    the keychain. Its login files are removed for good and not put in
    the trash, by the one list that does it today (bot ADR 0116). The
    page that confirms it lists each login and peer to revoke at its
    service, with the links.
22. **Nothing moves with a bot.** A copy, another PC, an organization or
    a cluster starts with no login and no passage.

### Where a runner would attach

23. A passage's far end is a socket garam serves outside the sandbox. A
    later decision could put a fixed program there in place of an
    address: the bot asks for one of the commands the owner set, and
    gets its result. The name, the switch, the mark of decision 18 and
    the way it ends would be the same. This ADR leaves the room and
    decides nothing else about it.

### Beside ADR 0448

24. ADR 0448, proposed in garamsh/garam#3701, has garam make each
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
and not a WireGuard one.

**Not tried:** `psql`, IPv6, a tunnel through a real router, a PC that
sleeps, speed, a sign-in by code to a real service, garam's own sandbox
with its Landlock rules, and a real cluster.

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
  bot reads with its shell carries no mark, so decision 18 does not see
  it.

## Size and order

Each step is of use alone.

1. **Passages by the PC's own tunnel, with a cluster.** The program
   outside, the helper's listeners, the names, the page, the token. The
   daemon's interface gains a field, by an ADR of `bot/`. The program
   made for the trial, both ends and its fakes, is 323 lines; the
   product's part of it is the smaller one, and the page, the keychain
   and the tests are the work.
2. **garam's own tunnel.** It adds `wireguard-go` (MIT) and gVisor
   (Apache-2.0) to that one program and to nothing else.
3. **The Logins page,** with `gh` and `aws`.
4. **SSH and PostgreSQL passages.**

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
  work than developer mode, and garam can shorten it with a file to
  apply and a check.
- garam gains a program that holds tunnel keys, to be kept up to date
  with its two libraries.
- A service whose address changes stops working until the owner edits
  the passage.
- While this is proposed, [desktop-hub.md](../desktop-hub.md) lists it
  as an open question. The pull request that accepts it moves it to that
  document's decisions and adds the part outside the sandbox to
  `bot/docs/architecture/security.md`.
- [screen-targets.md](../screen-targets.md) still says that the
  desktop's Screen tab is not built. That is for a change of its own.

## Signs the decision was wrong

- Owners go on turning on developer mode for work a passage was for.
- A bot reaches an address no passage names, or a device near by that
  has the same address.
- Owners give a bot their own administrator's account, because making a
  narrow one is too much work.
- An owner approves a code that garam's page did not show.
- More than a few services need a range or UDP.

## Open questions

The owner decides these. The first of each is what this draft proposes.

1. **The first way out:** the PC's own tunnel first and garam's own
   after it, or both at once.
2. **Services that prove nothing,** such as plain HTTP at home: refused
   at first, or allowed with a warning.
3. **An SSH key for the bot:** a file in its home that it can read, or
   an agent outside the sandbox that signs and never shows it. The agent
   is better and is more work.
4. **Automations of the owner's:** may use a passage as other unmarked
   work does, or only where the automation says so.
5. **The issuer's credential:** renewed by the owner every 90 days, or a
   shorter time.

## Sources

- [WireGuard](https://www.wireguard.com/), and its user-space network
  stack,
  <https://pkg.go.dev/golang.zx2c4.com/wireguard/tun/netstack>
- `SO_BINDTODEVICE`:
  [socket(7)](https://man7.org/linux/man-pages/man7/socket.7.html), and
  Linux commit c427bfec18f2190b8f4718785ee8ed2db4f84ee6, which allows it
  without privilege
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
