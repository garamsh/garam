# Apps

How every system that connects to garam is registered, reviewed,
installed in an organization and authenticated, and what each app's
settings decide, as the units here meet it
([ADR-0192](./adr/0192-every-system-that-connects-to-garam-is-an-app-installed-in-an-organization-and-each-running-copy-is-an-instance-with-its-own-key.md)).
A connected cluster is one app's instance
([clusters.md](./clusters.md)), and what an instance hosts is the bot
domain's ([bots.md](./bots.md)).

Three specifications are authoritative for the wire, and this document
states only what a client here relies on of them:

- `api/openapi.yaml`, tags `app`, `installation`, `instance` and
  `registry`, for what a person's client calls;
- `bot/api/cluster-connection/v1alpha1/openapi.yaml`, interface 4, for
  an instance's registration and key rotation, which every instance
  reaches;
- `api/machine.yaml`, tag `identity`, for the token exchange.

How garam-server stores, purges and feeds these to the policy service
is garam-server's `apps.md`.

## Current decisions

- **Three resources, under `iam`.**
  - An app, `grn:root/iam/app/<slug>` when the platform registers it
    and `grn:<org>/iam/app/<slug>` when an organization does. A slug is
    unique across every owner and never reused, so a deleted app's
    slug is refused to the next registration. No organization registers
    `garam` or a slug starting `garam-`.
  - An installation, `grn:<org>/iam/installation/<slug>`: one app in
    one organization, at most one per pair, named by the app's slug,
    carrying its scope.
  - An instance, `grn:<org>/iam/instance/<id>`: one running copy,
    garam minting the identifier, its installation its Cedar parent.
    Its kind is a string garam stores and never reads.
  - "Installation" names garam's app's alone. The per-organization
    record of an external service's app garam brokers (garam-bot ADR
    0038) is an external app connection.
- **An app's record carries every difference between apps**, and no
  route answers differently by which app it is:
  - visibility, `private` or `public`, and its review state;
  - requested actions, as single action ids, and whether it asks to
    host bots;
  - instances, `none`, `one` or `many` per installation;
  - delivery, `pull` or `webhook`;
  - up to two public app keys;
  - whether its tokens reach the browser-facing API.

  The platform alone sets four more, which are off or empty for an app
  an organization registered: automatic installation, the machine
  operations its tokens reach, the issuer audiences it may obtain and
  whether it introspects its own, and the fixed policies written with
  each installation.
- **The platform's apps** are `garam-bot-connector`, `codehub` and
  `garam-default-cluster`, set by the deployment and public.
  - `codehub` is installed automatically in every organization with
    its fixed policies ([machine-identity.md](./machine-identity.md)).
  - `garam-default-cluster` (ADR-0246 decision 1) is installed
    automatically in every organization with the fixed policy
    `iam:bot.host`, with its one instance
    ([clusters.md](./clusters.md)).
  - Only a server command revokes an automatic installation, and each
    route that would change a platform app refuses it.
- **Registration and review.** An organization's owner or
  administrator registers, changes and deletes its own apps under
  `iam:app.create`, `.update` and `.delete`; every member reads its
  own and every public app under `iam:app.read`.
  - A registered app starts `private`, installable only in its own
    organization, and needs no review.
  - Asking for `public` makes it `pending` until a platform
    administrator approves or rejects it by a server command. A public
    app's changed requested actions, bot-hosting request or webhook URL
    is a pending revision, and every installation uses the last
    approved one until it is approved. What it drops is not part of the
    wait: it leaves the approved request at once.
  - A review is one numbered submission. A change that asks for
    something else replaces it under the next number, so a replaced
    one is not approved. The owner reads the pending submission and a
    rejection's reason; no other organization does.
  - A public app goes private only while no other organization has it
    installed. Deleting an app, by its owner or by a server command,
    uninstalls it everywhere; an app being deleted is installable
    nowhere, and a delete that failed part way stays so until it is
    asked again.
- **Installation.**
  - The install screen lists each requested action and asks for the
    scope: the whole organization or chosen projects. An install
    accepts the set whole and writes one `permit` per action on the
    installation, its resource in that scope, as the owner who
    installed.
  - Because it writes `permit`s, `iam:installation.create` and
    `.update` are the owner's; the administrator holds `.delete`, and
    every role `.read`.
  - An action an approved revision adds waits for each owner to accept
    it with `acceptInstallationActions`, under
    `iam:installation.update`, which names the app's whole approved
    request; one it drops is withdrawn at once. Repeating an
    acceptance completes one that failed part way.
  - An install that fails part way uninstalls and answers the failure,
    so a failed install holds fewer grants than it requested, never
    more; its owner repairs it by uninstalling and installing again.
  - Uninstalling removes every policy naming the installation or one
    of its instances, whoever wrote it, so a reinstall inherits
    nothing, and deletes the instances with their keys and tokens.
- **Bot hosting is the owner's grant, apart from the requested
  actions** (ADR-0192 decision 10). The install screen shows it apart
  and unselected.
  - `grantInstallationBotHosting` writes a `permit` of `iam:bot.host`
    on the installation itself; `withdrawInstallationBotHosting`
    removes it whatever the app now asks, and then revokes the bot
    tokens minted for the installation's instances. The declarations
    placed on them stay until the organization tombstones them.
  - Both are `iam:installation.update`, and a grant for an app that
    does not ask to host bots is answered 400. A broader permit an
    owner writes hosts no bots for an app that does not ask to.
  - An installation's `botHosting` is the policy service's answer to
    whether it hosts bots. What the grant opens is
    [bots.md](./bots.md)'s.
  - A client shows it on the installed app's page where the app asks
    to host bots or the installation holds the grant: its state, and,
    for a caller allowed `iam:installation.update`, a control to grant
    or withdraw it. Installing grants nothing, and the withdrawal says
    first that the live bot tokens are revoked and the declarations
    stay.
- **An installation and an instance are an organization's alone**
  ([ADR-0323](./adr/0323-a-personal-bot-runs-only-on-its-owners-pc-and-servers-and-clusters-hold-an-organizations-things-alone.md)).
  No person installs an app or holds an instance, so there is no route
  under `/v1/me` for either.
- **Authentication is `private_key_jwt` under `machine-token.v2`, two
  ways.**
  - An instance's key: a one-time registration token, a key the
    instance generated, one-hour tokens read on every request,
    rotation under the current key and revocation per instance, on the
    terms [clusters.md](./clusters.md) states for a cluster. Every
    instance reaches its registration, exchange and rotation.
  - An app key: an assertion with `client_id`, `iss` and `sub` the
    installation's GRN and `aud` the issuer identifier, exchanged for
    a token of that installation. A platform app's keys are the
    deployment's; a registered app's owner sets the public halves, at
    most two RSA keys, each named by its RFC 7638 thumbprint, and a JWK
    sent with another `kid` is refused.
  - A platform app's installation may name an audience its record
    lists and is answered the issuer's JWT of that audience, `sub` the
    installation. A registered app's assertion names none and is
    answered a `garam_it_` token, read on every use, so withdrawing the
    key, uninstalling and deleting the app refuse the next one. No
    route accepts that token yet: the event log that does is unbuilt
    (#2083).
- **No app can widen a grant.** No app may request an action that
  grants, delegates or changes membership, roles, invitations,
  policies, consent, a principal's credentials or the organization
  itself. ADR-0192 decision 6 lists today's members, among them the
  group and project membership actions, `iam:org.invite` and the
  actions it is divided into (garam-server ADR-0473),
  `iam:operator.delegate`, every policy write and `iam:bot.host`; a
  registration requesting one is refused
  ([ADR-0193](./adr/0193-the-floor-is-held-in-an-apps-requested-set-and-not-in-the-schema-and-an-instances-last-contact-stays-the-app-systems.md)).
  An instance holds what its installation holds and nothing of its
  own, and no grant crosses the organization.
- **Where a platform app runs is configuration, not a record**
  ([ADR-0207](./adr/0207-where-an-app-runs-is-the-platforms-configuration-read-through-each-installation.md)).
  The deployment names, by app slug, one server URL and the audience
  of its tokens, and no organization writes one. A deployment counts in
  an organization while it holds an installation of that app. A bot's
  exchange for a service token asks that audience
  ([ADR-0209](./adr/0209-a-bots-token-for-an-apps-deployment-is-an-unbound-jwt-of-garams-issuer.md),
  [machine-identity.md](./machine-identity.md) §A declared bot's
  token).
- **A token reaches** the app system's own machine routes, the machine
  operations its record lists and nothing else on that listener, and
  is answered 401 everywhere else; the issuer's exchange and
  introspection as its record lists them; the browser-facing API only
  where the record says so; and the bot-token exchange only for an
  instance whose installation holds `iam:bot.host`. The list is read
  on every request. garam-bot-connector's is the cluster-connection
  declarations and reports routes.
- **Delivery.** `pull` reads a per-installation event log by long
  poll, kept 30 days. `webhook` posts each event as a JWS under
  garam's issuer key, `typ` `garam-event+jwt` and `aud` the app's GRN,
  only to an address that resolves outside loopback, private,
  link-local, unique-local and metadata ranges at that attempt, with
  no redirect followed. It is retried for 24 hours and then recorded
  as failed. An app's own protocol, such as the connector's
  declarations feed, stays its own routes.
- **Actions** replace `iam:cluster.*`: `iam:app.*`,
  `iam:installation.*` and `iam:instance.register`, `.read`,
  `.update`, `.reissue` and `.delete`, each named and none granted by
  wildcard.
  - `iam:app.read` is decided on the reader's organization, and
    `iam:app.create`, `.update` and `.delete` on the owning
    organization.
  - The instance actions are decided on the installation, so a grant
    on one installation reaches its instances and no other's.
  - Every role holds the three `.read`s, the owner alone
    `iam:installation.create` and `.update`, and the owner and the
    administrator the rest.
  - Placing a declaration on an instance is the bot domain's
    `iam:bot.place` ([bots.md](./bots.md)).
- **The routes** are `listApps`, `getApp`, `createApp`, `updateApp`,
  `deleteApp`, `listAppKeys`, `addAppKey`, `deleteAppKey`,
  `acceptInstallationActions`, `createInstallation`,
  `listInstallations`, `getInstallation`, `deleteInstallation`,
  `grantInstallationBotHosting`, `withdrawInstallationBotHosting`, and
  the instance routes under
  `/v1/orgs/{org}/installations/{installation}/instances`; the bot
  domain's declarations and report hang from an instance there
  ([bots.md](./bots.md)). An instance of another installation is
  answered 404, as one that is not there is. An app the organization
  may not install is answered as one it cannot see.
- **Registration is throttled per source address**, answered 429 past
  the deployment's bound, on the terms [clusters.md](./clusters.md)
  states for a cluster.

## Rationale

- Why one system and not a kind per connected thing, and why the
  connector is an ordinary app: the owner's direction recorded in
  ADR-0192 §Context.
- Why an installation is named by its app's slug, with a project
  scope rather than more installations: a service derives its
  principal from the organization with no lookup, as ADR-0129's did.
- Why installing is the owner's: an install writes `permit`s
  (ADR-0145 item 4).
- Why registration by organizations is built now: the owner's
  direction; why public apps are reviewed: the PM's decision (ADR-0192
  §Context).
- Why the floor is a list the requested-set check reads rather than a
  manifest check, and why an instance's last contact stays the app
  system's and not the bot domain's: ADR-0193.
- Why webhooks are signed by the issuer key under a type of their own:
  garam already publishes that key set (ADR-0141), and a distinct
  `typ` and audience keep an event from being taken for a token.

## Open questions

- Not yet served, each its own issue: the events feed, webhooks and
  their URL (#2083); the cluster-connection split (#2084).
- No route changes an installation's scope, and no setting for the
  browser-facing API is written for a registered app.
- Deleting an organization deletes its apps, so another
  organization's installation of one goes without its policies being
  removed.
- `GET /v1/registry` serves no description per action, so a client's
  install screen lists each requested action by its id. Closing it
  takes a description in the registry's answer, a change to
  `api/openapi.yaml` and garam-server.
- An instance has no rename: a client reads an instance's kind, last
  contact, declared bots ([bots.md](./bots.md)) and keys, and creates,
  reissues, revokes and deletes.
