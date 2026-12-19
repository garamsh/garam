# ADR 0343: A bot workspace's guest port is previewed at its own subdomain, by a member who may read the bot, under a session of that subdomain alone

> Status: accepted
> Date: 2026-12-18

Drafted for #3010. The issue asked for a section added to the live
channel's root record, ADR-0338; that record is merged and frozen, so
this is the new record it names for that case. The node's side is
mvmd#1136; the wire is `bot/api/cluster-connection/v1alpha2/README.md`
release 0.2.0; how garam-server holds the channel and serves the
preview host is garam-server's `clusters.md`.

## Context

- **A bot runs a development server in its workspace and a person wants
  to see it.** mvmd's node API exposes a guest port, lists and closes
  them, and passes HTTP and WebSocket requests to an exposed one at its
  port proxy (mvmd#1136, mvmd ADR 0123 and 0124). The node is reached
  only by the connector, over the live channel garam holds (ADR-0338).
- **A preview runs code garam did not write, in the person's browser.**
  Whatever it serves runs with the origin it is served from: on garam's
  own host it would read garam's cookies and storage, and two previews
  on one host would read each other's.
- **The address format is agreed with mvmd** (mvmd#1136):
  `https://{port}-{sandbox}.preview.<host>/`, `{sandbox}` being the
  Sandbox's UID without its hyphens, so the node agent and garam name
  the same address.
- **HTTP/2 carries no protocol upgrade**, and the channel is HTTP/2.
  RFC 8441's extended CONNECT would carry a WebSocket, but Go's HTTP/2
  server, which the connector runs, sends `SETTINGS_ENABLE_CONNECT_PROTOCOL`
  only in a process started with `GODEBUG=http2xconnect=1`
  (golang/go#71128), a setting of the whole process that its tests
  cannot set.

## Decision

1. **Each guest port of each Sandbox is its own origin.** garam serves a
   preview at `https://{port}-{sandbox}.preview.<host>/`, `<host>` a
   setting of the deployment. Without the setting garam answers no
   preview address and serves no preview host.
2. **Only a member who may read the bot opens a preview.** Knowing the
   address opens nothing: the preview host answers a request only in a
   preview session, and a session is started only by a code garam's
   browser API answers to a person allowed `iam:bot.read` on the bot,
   taken once, within a minute, at that one host. The session is a
   host-only cookie of that subdomain alone, lasting an hour, and garam
   asks again whether its person may read the bot at least once a
   minute while it is used. There is no public preview.
3. **Nothing of garam's credentials reaches the workspace.** garam's
   session cookie is host-only on garam's own host and never sent to a
   preview host; the preview session's cookie and every
   `Authorization` header are taken off a request before it is sent on
   the channel, and the connector puts its own node API credential in
   their place, which the node does not pass to the guest.
4. **Opening and closing a port is a person's act on the bot's page**,
   through the browser API, authorized as `iam:bot.configure` on the
   bot; listing the open ports and their addresses as `iam:bot.read`.
   Each is the node API's call of the same name on the live channel of
   the record the bot is placed on.
5. **A preview's requests travel the live channel, a WebSocket
   included.** A request is the port proxy call; a WebSocket opening
   handshake is the socket call (CH-13), which carries the WebSocket's
   bytes in an ordinary HTTP/2 call's two bodies, answered 200 once the
   guest switched protocols. garam answers the browser's handshake 101
   only on that 200.
6. **The connector names the Sandbox on every answer it relays**
   (CH-14). garam builds the address from it and takes a preview's
   answer only from the Sandbox its address names, so an address of a
   workspace that was made again reaches nothing. The connector needs
   no address template: garam, which serves the address, builds it.

## Consequences

- garam's browser API has `listBotWorkspacePorts`,
  `openBotWorkspacePort`, `closeBotWorkspacePort` and
  `openBotWorkspacePortPreview`; a bot whose cluster holds no channel
  answers 503 `bot_not_connected`, and a garam with no preview host
  answers `openBotWorkspacePortPreview` 409 `preview_unconfigured`.
- A link to a preview copied from the bot's page opens only for a
  person who already holds a session at that host; anyone else opens
  it from the bot's page.
- The node agent's own URL template is not read by garam. A cluster
  whose node agent names another template shows that address in mvmd's
  own answers alone.
- DNS for `*.preview.<host>` and its wildcard certificate are the
  deployment's (aurora's), not garam's.
- v1alpha2 is release 0.2.0; a connector of 0.1.0 answers the socket
  call `unknown-call` and its workspaces' ports list without an
  address.

## Rejected

- **One preview host with the port and Sandbox in the path.** Every
  preview would share one origin's cookies and storage.
- **garam's own session on the preview host**, by a cookie of the
  parent domain. Every preview would receive garam's session.
- **A public or signed link that opens without a session.** It opens
  for whoever holds it, which #3010 rules out.
- **Extended CONNECT (RFC 8441) for the WebSocket.** It needs a
  process-wide `GODEBUG` in the connector and cannot be tested in its
  package; the socket call gives the same two streams with no setting.
- **garam passing the connector an address template when the channel
  opens.** The connector would build an address garam serves and must
  parse back; naming the Sandbox keeps the address garam's alone.
