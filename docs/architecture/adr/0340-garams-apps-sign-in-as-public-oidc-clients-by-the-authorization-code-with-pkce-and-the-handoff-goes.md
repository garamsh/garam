# ADR 0340: garam's apps sign in as public OIDC clients by the authorization code with PKCE, and the handoff goes

> Status: accepted; supersedes
> [ADR-0131](./0131-the-session-cookie-is-host-only-and-the-site-hands-a-sign-in-to-another-app-by-a-one-time-code.md)
> on decisions 3 to 6 and
> [ADR-0135](./0135-the-site-hands-a-sign-in-to-a-fixed-list-of-apps-and-cowork-shares-one-host-split-by-path.md)
> on the handoff's list of apps
> ; superseded in part by
> [ADR-0367](./0367-a-bots-token-is-obtained-by-its-device-and-held-by-its-egress-gateway-a-device-is-a-session-or-an-instance-bound-to-a-key-and-each-bot-has-its-own-gateway-sockets.md)
> (a native client proves a key at the code's redemption and at each
> refresh)
> Date: 2026-12-18

Drafted for #2954. The issuer this extends is
[ADR-0141](./0141-garam-is-an-oidc-issuer-that-exchanges-sessions-for-audience-bound-tokens-and-services-call-the-policy-service-directly.md)'s,
made a standard one by garam-server's ADR 0334 (#3000). The
specification is `api/openapi.yaml`; the server is garam-server's
`platform/internal/identity`.

## Context

- **A person signs in on the site, and the cookie is host-only.**
  ADR-0131 keeps `garam_session` on the host that set it, and hands a
  sign-in to another app by a one-time code the site issues
  (`/v1/auth/handoff`) and that app's server redeems
  (`/v1/auth/handoff/redeem`). ADR-0135 named the apps a fixed list.
- **That handoff is garam's own protocol.** No OpenID Connect client
  speaks it, so "sign in with garam" cannot be a standard client, and
  every app garam adds carries code written for it. The desktop app
  signs in by the CLI's device grant (ADR-0120), which asks the person
  to type a code where a redirect would do.
- **garam is already an OIDC issuer.** It publishes a discovery
  document, a key set and a token endpoint at `GARAM_IDENTITY_ISSUER`,
  the site's origin with the path `/api`, so the site's own cookie
  reaches every request to the issuer.
- **The owner decided to replace the handoff by the standard flow
  (#2954).** Google's and Apple's sign-in and the CLI's device grant
  stay as they are.

## Decision

1. **The issuer serves the authorization code flow.** Beside its
   discovery document, key set and token exchange, the issuer serves
   `/oauth/authorize` and `/oauth/userinfo`, and its token endpoint
   takes `authorization_code` and `refresh_token` besides RFC 8693's
   exchange. The discovery document names both endpoints, `code` as
   the one response type, `S256` as the one challenge method, `openid`
   and `profile` as scopes and `none` as the one client authentication,
   and says the authorization response carries `iss` (RFC 9207).
2. **Every client is public and registered by the deployment.**
   `GARAM_IDENTITY_CLIENTS` is a JSON list of clients, each an `id`, a
   kind and its redirect URIs. No client has a secret, and none is
   ever issued. A `web` client is an app with a server of its own, such
   as the site's and the console's, and registers https redirect URIs.
   A `native` client is the desktop app, and registers loopback
   redirect URIs, `http://127.0.0.1` or `http://[::1]`, never
   `localhost` (RFC 8252 §7.3, §8.3). A redirect URI equals a
   registered one byte for byte, except that a native client's
   loopback URI matches on any port, since the app listens on the port
   the system gives it.
3. **PKCE is required, and only `S256`.** An authorization request
   without `code_challenge`, or with `plain`, is refused. A token
   request carries the verifier, and a wrong one spends the code all
   the same, so a code is guessed at once at most.
4. **The sign-in is the site's browser session.** `/oauth/authorize`
   reads `garam_session` on the issuer's host and never a bearer. With
   no session it sends the browser to the site's `/login`, with the
   authorization request as the path to continue to, and the site
   comes back to it once the person signed in; under `prompt=none` it
   answers `login_required` instead. With a session it redirects to the
   client with a code. No consent is asked: every client is the
   deployment's own.
5. **A code is a minute, one use, and bound.** The issuer stores a
   code's hash with the client, the redirect URI, the challenge, the
   nonce and the sign-in, for 60 seconds. A token request spends the
   row before it checks anything, so a code buys one answer.
6. **What a code opens depends on the client's kind.** A web client
   receives a session that ends with the sign-in it came from, as a
   handed-off session did under ADR-0131 decision 5: signing out of
   either ends both. Its access token is the session's token, which the
   client's server sets as `garam_session` on its own host, so the
   cookie stays host-only (ADR-0131 decision 1 stands). It receives no
   refresh token. A native client receives a session of its own, of
   the CLI's kind, with its access and refresh tokens and their
   lifetimes (ADR-0120), refreshed at the issuer's token endpoint.
7. **Every code answers an ID token.** RS256 under the issuer's key and
   ADR-0138's profile: `iss`, `sub` the person's GRN, `aud` the client,
   `iat`, `exp` 300 seconds on, `jti`, `auth_time` when the sign-in
   was made, `sid` the session opened, and `nonce` where the request
   sent one. `/oauth/userinfo` answers `sub` and `name` for any live
   session's access token presented as a bearer.
8. **The handoff goes.** `/v1/auth/handoff`, `/v1/auth/handoff/redeem`,
   the site's `/handoff` route, the console's handoff route, the list in
   `lib/platform-sdk-ts/src/handoff.ts` and the `session_handoffs` table
   are removed once the site and the console sign in as clients. They
   are called by garam's own apps alone, which a deployment runs at
   one version, and no release has shipped yet, so no user runs a
   deployment that calls them; they are removed without
   [ADR-0327](./0327-the-browser-api-is-served-under-v1-answers-a-refusal-as-an-rfc-9457-problem-and-keeps-a-deprecated-path-answering-ninety-days.md)'s
   deprecation window, and nothing outside the deployment loses a
   path. The column linking a session to its sign-in is renamed for
   what it now records, and its rule is unchanged.

## Alternatives rejected

- **Keeping the handoff beside the standard flow.** Two ways to hand
  a sign-in to an app is two to secure, and nothing but garam's own
  apps would use the second.
- **Confidential clients with secrets.** A secret in the desktop app is
  readable by anyone who has the app, and one in a web app's server
  buys nothing PKCE does not, while it is one more value a deployment
  must keep out of every repository.
- **A refresh token for the console.** Its session already ends with
  the sign-in on the site, and a refresh token would let it outlive the
  sign-out that ADR-0131 promised ends it.
- **A consent screen.** It asks a person to approve garam to garam.
  A third-party client, if one is ever registered, brings this back.

## Consequences

- Any standard OIDC client library signs in to garam with the
  discovery document alone and a client the deployment registered.
- A deployment adds `GARAM_IDENTITY_CLIENTS` beside
  `GARAM_IDENTITY_ISSUER`; with no clients the authorization endpoint
  refuses every request as an unknown client.
- The site keeps one sign-in page, which now continues to an
  authorization request rather than to a handoff.
- The desktop app signs in by a browser redirect to a loopback port
  rather than by typing the device grant's code. The CLI keeps the
  device grant.

## Signs the decision was wrong

- A client cannot sign in without code written for garam, which says
  the issuer departs from the standard somewhere.
- A web client's session outlives a sign-out on the site.
