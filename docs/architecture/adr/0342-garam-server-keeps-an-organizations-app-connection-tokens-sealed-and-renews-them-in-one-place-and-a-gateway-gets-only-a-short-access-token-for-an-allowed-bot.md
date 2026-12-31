# ADR 0342: garam-server keeps an organization's app connection tokens sealed and renews them in one place, and a gateway gets only a short access token for an allowed bot

> Status: accepted; decisions 6 and 7 amended by
> [ADR-0483](./0483-a-bot-uses-a-connector-at-once-or-by-a-persons-press-for-the-one-call-shown-and-an-organizations-connection-is-called-by-garam-itself.md)
> (the list says which bots may be given a connection, and one with tools
> hands no token to a gateway; not built)
> Date: 2026-12-18

Drafted for #3120, on the owner's decision of 2026-12-18 in #2991
(which replaced the option of keeping an organization's OAuth tokens on
its cluster). The gateways that use it are the PC's (#2991) and the
cluster's sluice (#3121, garamsh/mvmd#1227); the issuing call is
sluice's `tokenapi` module, `sluice.token.v1.TokenBroker/IssueToken`
(mvmd ADR 0174). How garam-server stores and serves it is
garam-server's `clusters.md`.

## Context

- **An organization signs in to an app once and many places use it.**
  Its bots run on several clusters it registered and on PCs its members
  enrolled (ADR-0325, ADR-0328). An app it connects by OAuth (an issue
  tracker, a mail or file service) answers garam's redirect, and its
  refresh token can be renewed safely in one place only: many providers
  rotate it on every renewal and revoke the whole grant when an old one
  is used again.
- **A bot must not hold the token.** A secret a bot can read leaves with
  anything the bot sends. The egress gateway in front of a bot already
  puts an HTTP secret into a request to its allowed hosts (ADR-0324 on
  a PC, mvmd's egress substitution on a cluster).
- **Servers and clusters hold an organization's things, and a PC holds
  only its owner's** (ADR-0323). An organization's secret value does not
  go to a PC (#2481, decision 4 of 2026-12-16), and its model API keys
  stay on its cluster, sealed to the cluster's gateway (ADR-0307,
  #2715): an API key has no short-lived form, so a copy at garam would
  be a second home for it, and model calls are too many to pass through
  garam.
- **garam-server already seals at rest.** A plugin registry credential
  is sealed with `internal/ca`'s AES-256-GCM `Sealer` under a key of its
  own, bound to the organization and host (garam-server ADR 0335).

## Decision

1. **garam-server holds an organization's app connections.** A
   connection is a name in its organization (1 to 63 lower-case
   letters, digits and hyphens, as a gateway names it), a provider, the
   scopes granted, the person who connected it, a status `connected` or
   `reconnect_needed`, and an allow list. An organization holds at most
   100. The browser API's `listConnectionProviders`, `listConnections`,
   `startConnection`, `completeConnection`, `deleteConnection` and
   `putConnectionAllowList` serve them (tag `connection`); the lists
   take `iam:org.read` and every change `iam:org.update`, as the plugin
   registry credentials do.
2. **The deployment names the providers.** `serve api` reads them from
   the file `GARAM_CONNECTION_PROVIDERS_FILE` names: each provider's id,
   name, authorization, token and, where it has them, revocation and
   registration endpoints, its client, the scopes asked for by default,
   the hosts its access token is sent to and the header it is sent in.
   A provider with a registration endpoint and no client is registered
   once per connection by RFC 7591. An organization names no endpoint,
   so garam calls no address a person entered.
3. **Connecting is the authorization code with PKCE.** `startConnection`
   answers the provider's authorization URL with `S256` and a `state`
   held ten minutes for the person who started it; the provider sends
   the browser back to `/v1/connections/callback`, where garam spends the
   state, checks the person still holds `iam:org.update`, exchanges the
   code and redirects to the console. Connecting a name again, with the
   same provider, replaces its tokens and keeps its allow list.
4. **Every token is sealed at once and the refresh token never leaves
   garam-server.** The refresh token, the current access token, a
   registered client's secret and a flow's PKCE verifier are sealed with
   the AES-256-GCM `Sealer` under the key `GARAM_CONNECTION_KEY_FILE`
   names, a key of their own that is neither `GARAM_CA_KEY_FILE` nor the
   registry credentials' key, each bound to the organization, the
   connection and what it is, so bytes moved to another row do not open.
   No table, answer, log line or audit event holds a token, code or
   verifier in the clear. Unset, the connection routes answer 503.
5. **garam-server renews in one place.** An access token due within a
   minute is renewed with the refresh token under the connection's row
   lock, so two replicas never renew one grant twice. A provider that
   refuses the renewal (`invalid_grant`, or a 400 or 401) sets the
   status `reconnect_needed`, from which nothing is issued until a
   person connects it again; a provider that cannot be reached leaves
   the status and refuses that one request as unavailable.
6. **A bot is allowed by name.** The allow list is every bot of the
   organization, or the bots it names by GRN, each one the organization
   holds and dropped when the bot goes. A new connection allows none.
7. **A gateway gets only a short access token, for an allowed bot.**
   garam-server answers `TokenBroker/IssueToken` for the connection a
   gateway names, coming from a cluster's connector over its live
   channel (ADR-0338) or from a PC's daemon under its enrollment
   (ADR-0249, ADR-0251). It does not take the request's `principal` on
   trust: it decides which bot is asking from the caller's credential
   and its own placement records (this cluster's Sandbox is this bot;
   this PC enrolled this bot), refuses a bot the credential cannot stand
   for, then checks the allow list and the status. It answers the
   provider's access token, its expiry, the provider's hosts and header,
   or `PermissionDenied` (not allowed), `NotFound` (no such
   connection), `FailedPrecondition` (`reconnect_needed`) or
   `Unavailable`. A gateway keeps the token in memory until it lapses,
   at most five minutes in sluice; there is no push, so a revocation
   takes effect by refusing the next issue. This call is built once
   sluice tags `tokenapi`.
8. **Every change is an audit event, with no secret in it.** Connected,
   connected again, disconnected, allow list changed and reconnect
   needed are each recorded with the organization, the connection, the
   person where one acted, and the time; issuance adds its own events
   with the call.
9. **Disconnecting revokes where the provider can.** Where it names a
   revocation endpoint garam asks it to revoke the refresh token first
   (RFC 7009); a refusal or an unreachable provider does not keep the
   connection.

## Relation to ADR-0323 and ADR-0324

garam-server holds an organization's OAuth refresh tokens and nothing
else of its secrets: no model or other API key reaches it, and those
stay sealed to the organization's cluster (ADR-0307). A PC holds no
refresh token and no secret value of an organization; its gateway holds
a short access token in memory for a request, as a cluster's does. A
personal secret stays in its PC's keychain (ADR-0324), untouched.

## Consequences

- An organization connects an app once in the console and every
  cluster and enrolled PC of its allowed bots uses it.
- A deployment that offers app connections provisions a key file and a
  providers file for `serve api`. Replacing the key leaves every
  connection unopenable: each is connected again.
- Each issue of a token costs garam-server a query, and a renewal a
  call to the provider under a row lock held at most the call's
  timeout.
- The issuing call and its audit events wait on sluice's `tokenapi`
  tag; until then a connection is kept, renewed and listed, and no
  gateway uses it.

## Signs the decision was wrong

- Organizations need a provider the deployment does not list, often
  enough that a per-organization provider becomes the common case.
- Renewing under the row lock shows as latency or lock waits on
  issuance.
- A provider's access tokens live long enough that the five-minute
  cache is too slow a revocation, and garam needs to push one.
