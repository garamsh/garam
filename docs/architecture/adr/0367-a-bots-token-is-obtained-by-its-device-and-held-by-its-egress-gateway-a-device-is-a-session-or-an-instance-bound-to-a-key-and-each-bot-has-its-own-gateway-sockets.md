# ADR 0367: A bot's token is obtained by its device and held by its egress gateway, a device is a session or an instance bound to a key, and each bot has its own gateway sockets

> Status: accepted
> Date: 2026-12-21

Decision (sauce, 2026-12-21, cupa summary). A bot's authority is
delegation: its token names its owner as `sub` and the bot as `act`,
for one audience and ten minutes at most. The owner authenticates
once. The refresh token is bound to a key and kept in the keychain,
each device is registered apart, the way from a bot to what obtains
its tokens is the bot's own, a bot is declared without the person
doing it, and a sign-in unused for 90 days ends. Three switches stop
a bot: the owner, the device, the one bot.

The same day's correction (sauce, 2026-12-21, cupa summary) names
three places. The owner is a person or an organization. The device is
where the owner authenticated once and which obtains tokens: a
desktop or a cluster. The bot is `act`. A cluster is never an owner.

Confirmed the same day (cupa): the token's `cnf` is a key the egress
gateway holds in memory for each bot, on a desktop as on a cluster; a
gateway that starts again has new keys, so the broker takes a new key
for the same bot at any time.

Decided the same day (cupa): a cluster's device authenticates by a
SPIFFE SVID or by a projected ServiceAccount token. garam takes both,
and the operator's default is the projected token.

What garam's issuer signs and checks is garam-server ADR-0362. This
record is the side of the programs in this repository: the desktop,
the cluster's connector, the bot's runtime and the daemon. The draft
standard is garamsh/specs `bot-identity/` (garamsh/specs#1).

## Contents
- Context
- Decision
- Rejected alternatives
- Consequences
- Signs the decision was wrong

## Context

- **A cluster's bot token names the bot as `sub`.** The connector
  exchanges its own token as the actor for a token of the bot as the
  subject (`bot/operator/internal/bottoken/exchange.go`), and the
  bot's process exchanges that again for a JWT of codehub's audience,
  bound to no key, which it writes into a file of the workspace
  (`bot/internal/bot/exchange.go`, bot ADR 0054).
- **A PC's bot holds no token of garam.** The desktop's hub calls
  garam for it: with the person's session for a personal bot, so garam
  records the person alone, and with the registered bot's credential,
  a bearer value with no end kept in the keyring under
  `registered-bot/<id>`, for a bot registered with an organization
  ([ADR-0346](./0346-a-pcs-desktop-is-its-egress-gateways-token-broker-and-asks-garam-for-each-app-connection-token-with-the-registered-bots-own-credential.md)).
- **The person's session is a file.**
  `~/.config/garam/desktop/credentials`, mode 0600, holds the access
  token and the refresh token as they are (`lib/session/store.go`).
  The keyring holds connectors' tokens, personal secrets and
  registered bots' credentials, and not the session.
- **The daemon knows no garam.** `garam-bot daemon` is the signed-in
  person's service and serves any client of its local API (bot ADR
  0051, bot ADR 0100), and `tooling/ci/bot-boundary.sh` keeps `bot/`
  from importing garam. What speaks to garam on a PC is the desktop's
  core, which also starts the egress gateway and answers its token
  broker (ADR-0346, bot ADR 0096).
- **Each bot already has gateway sockets of its own on a PC.**
  `bot/api/egresssocket` names a proxy socket and an LLM socket per
  bot, and the daemon's host sandbox forwards a bot's traffic to its
  own pair (`bot/pkg/hostworkspace/egress.go`). The broker's socket is
  bound into no workspace.
- **A PC is not a place of an organization**
  ([ADR-0331](./0331-a-pc-is-not-a-place-garam-places-an-organizations-bots-on-and-garam-ships-no-host-connector.md)).
  Its host connector, with a key and a registration of its own, was
  removed.
- **No token or key may enter a workspace.** A snapshot copies its
  memory and disk, and on a cluster the engine runs inside it (mvmd
  ADR 0187, ADR 0123). The gateway asks its broker for a token per
  workspace and connection and puts it into the request (sluice ADR
  0008).

## Decision

1. **The device obtains a bot's token and the bot never holds it.** The
   party that answers the gateway's
   `sluice.token.v1.TokenBroker/IssueToken` makes the RFC 8693 exchange
   of garam-server ADR-0362: the connector on a cluster, the desktop's
   core on a PC. It sends its own access token as the subject and, as
   the actor, a bot assertion it signs with the device's key, which
   names the bot's GRN and carries the public JWK the gateway sent; it
   names one audience and the scope. It answers the gateway the token,
   whether to send it as `DPoP` with a proof or as `Bearer`, and a
   `user_agent_comment`. A token for garam's own audience, for codehub's
   and for an app connection are all obtained this way.
2. **The key is the gateway's, one for each bot, in memory alone.** It
   is in no workspace, no file, no log and no answer of a control API.
   The broker pins no bot to a key: it signs whichever JWK the gateway
   sends into the next assertion, so a gateway that starts again goes on
   working with its next request. The bot's runtime, `garam-bot run`, is
   outside the workspace and keeps the proof of its own process's key
   for the calls it makes to garam itself.
3. **Nothing of garam's is written into a workspace.** The token file
   `ch` reads goes (bot ADR 0054). A workspace reaches codehub through
   a connection of its gateway, as it reaches an app.
4. **On a PC the device is the desktop's session, bound to a key.**
   The desktop makes a key at sign-in, proves it at the code's
   redemption and at each refresh (RFC 9449), and keeps the key and
   the refresh token in the Secret Service keyring and in no file. A
   PC where no keyring answers keeps the session in memory and signs
   in again at each start. The session is the device: its name is the
   PC's, the person sees it in their list of sessions, and revoking it
   cuts that PC and no other. It lapses after 90 days unused. This is
   not ADR-0331's host connector: the session is the person's, and no
   organization places anything on it.
5. **On a cluster the device is the connector's instance**, registered
   once with a one-time token (garam-server ADR-0184). It proves itself
   to garam at an exchange by a workload identity of its cluster, one of
   two: its projected ServiceAccount token, checked against the
   cluster's own OIDC issuer, which is what the operator sets up by
   default; or its SPIFFE SVID, where the installation has SPIFFE. The
   registration names which, with the issuer's address or the trust
   domain's bundle. It proves that a Sandbox is bot X by what the
   cluster gives it: the Sandbox's uid and its principal annotation,
   which the connector sets to the bot's GRN, and the gateway's own
   projected ServiceAccount token. garam is shown none of those three
   and trusts the instance for the bots declared on it.
6. **Each bot's way to its gateway is its own.** On a PC the daemon
   gives each bot the proxy and LLM sockets of that bot alone and
   binds no other bot's and never the broker's. The desktop names
   every bot's workspace in the gateway's table, a personal bot's as a
   registered one's, and the broker reads the bot from that record and
   never from what a request claims.
7. **The desktop declares a bot when it makes one.** A personal bot
   gets its record and GRN from garam with the person's session, with
   no step the person takes. A bot made while garam cannot be reached
   is declared at the next call that needs a token.
8. **Three switches, and where each is.**
   - The owner: garam's, for a person's account or an organization.
   - The device: revoking the session, from the desktop's own
     "this PC" or the list of sessions; for a cluster, withdrawing the
     instance.
   - One bot: a switch on the bot, in the desktop and the console,
     kept by garam. It is apart from the daemon's stop flag, which
     stops the bot's process on that PC and is not known to garam.

   After a switch the broker is refused its next exchange. A token
   already out lives ten minutes at most, and a gateway may reuse one
   it holds for five.
9. **A registered bot's credential goes.** Its mail, its trace, its
   Cowork calls and its connection tokens are asked with a token whose
   `sub` is the member who registered it and whose `act` is the bot.
   The keyring's `registered-bot/<id>` entries are deleted.
10. **The comment names the bot and its owner by GRN.** The broker's
    `user_agent_comment` is `bot <bot's GRN>; owner <owner's GRN>`,
    which the gateway appends to the requests it puts that token into.
    The text is garam's and the gateway reads nothing in it.

## Rejected alternatives

- **Have the daemon hold the session and make the exchange.** The
  owner's decision says "the daemon". Here that is two programs, and
  the one that may know garam is the desktop's core: giving the daemon
  garam's endpoints and the person's refresh token would end bot ADR
  0051 and the boundary check, for a daemon that also serves clients
  that have no garam account.
- **Give each bot a key of its own inside the workspace.** A snapshot
  copies it and the engine reads it.
- **Bring back a host connector with its own registration.** ADR-0331
  removed it. The person's session already names the PC and can be
  revoked alone.
- **Keep the registered bot's credential beside the new token.** It is
  the one secret with no end a bot has, and two ways to be the same
  bot.
- **Keep the session file and encrypt it.** The key to it would be in
  another file of the same person.

## Consequences

- This supersedes in part:
  - ADR-0346 decisions 2 and 3: every bot is named in the table, and
    garam is asked with an exchanged token.
  - ADR-0340: a native client proves a key at the code's redemption
    and at each refresh.
  - bot ADR 0042 and bot ADR 0054, which `bot/`'s own records
    supersede with the change that builds this: `bot/` follows
    `bot/docs/convention/` and its ADRs are written there.
- `api/machine.yaml` §exchangeClientAssertion and interface 4's
  connection-token call change form, and the first carries the
  exchange before garam-server builds it.
- A person who signs in on a PC with no keyring signs in at each
  start.
- A bot whose gateway is not running obtains nothing: nothing else on
  the device holds a key to bind.
- The requests a gateway only tunnels carry no comment, and an
  intercepted host speaks HTTP/1.1 alone (sluice `egress.md`).
- sluice must name the workspace in a broker request, send the
  gateway's JWK, add the proof and append the comment before the
  desktop's and the connector's brokers can use them.
- A commit is not marked by this: neither the gateway nor garam sees
  one. The record of who pushed is the `act` of the token the push
  carried.

## Signs the decision was wrong

- Bots must work while the desktop is closed, so the device has to be
  a program that stays up, which the daemon is and the desktop is not.
- People without a keyring are many, and signing in at each start
  drives them to another client.
- An external service treats the owner's GRN in a `User-Agent` as
  something it should not have been sent.
- A second process of the same person reaches the broker's socket or
  another bot's pair, so the folder's mode is not the wall it is taken
  for.
- The five minutes a gateway may reuse a token is longer than a switch
  is expected to take.
