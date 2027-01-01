# Structure

The shape garam is partitioned into, what may reference what, and when a
new boundary is earned.

garam is the repository of what runs on a user's side: the desktop app,
the client CLI, garam-bot and its operator, the connectors, the API
specifications and the libraries they share
([ADR-0334](./adr/0334-garam-is-the-public-repository-of-what-runs-on-a-users-side-and-garam-server-takes-it-by-version.md)).
The server, its console and its deployment are the private repository
garamsh/garam-server, which takes `api/` and the libraries here by
version; this document describes neither its tree nor its rules.

## Contents
- The shape
- The tree
- Boundaries and dependency direction
- Where the composition root lives
- When a new boundary is earned
- Decisions this rests on
- Open questions

## The shape

garam is divided by subject matter — one folder per domain, feature or
bounded context. What composes several boundaries is not itself one of
them.

The division is what *Fundamentals of Software Architecture* (Richards
and Ford, 2020) calls domain partitioning, against the technical
partitioning a layered system uses. *Domain-Driven Design* (Evans, 2003)
names the same boundary Bounded Context.

Nothing here states what goes *inside* a boundary, or how the system is
deployed. The first divides by stack, not by architecture, and a
boundary owns whichever parts it needs; the second is a separate
decision, and the same partitioning serves one deployable or many.

## The tree

**The tree is laid out as this section states**
([ADR-0125](./adr/0125-the-repository-is-a-monorepo-of-services-laid-out-by-responsibility.md),
[ADR-0132](./adr/0132-a-root-folder-is-an-executable-unit-named-service-surface-and-code-libraries-sit-under-lib.md)).
`tooling/ci/modules` lists every module `make` runs a verb in.

- **`api/`**, the API specifications garam-server serves and the
  clients here are generated from: `openapi.yaml` (the public and
  management API), `machine.yaml` (the machine listener) and the
  return-path vectors, one Go module so garam-server takes them by
  version ([api-surface.md](./api-surface.md), ADR-0334).
- **`garam-desktop/`**, the Linux desktop app: its Go core, its page
  (`frontend/`) and the engine bundle its core embeds (`engine/`)
  ([desktop-app.md](./desktop-app.md),
  [desktop-hub.md](./desktop-hub.md),
  [ADR-0202](./adr/0202-the-desktop-app-is-a-wails-application-in-garam-desktop-with-a-go-core-and-two-clients-that-never-meet.md)).
- **`garam-mobile/`**, the app for iPhone and Android, in Flutter
  ([mobile-app.md](./mobile-app.md),
  [ADR-0458](./adr/0458-the-phone-app-is-a-flutter-app-in-garam-mobile.md)).
- **`garam-cli/`**, the one client CLI, the `garam` binary
  ([cli.md](./cli.md),
  [ADR-0133](./adr/0133-garam-is-the-one-client-cli-and-carries-every-services-commands-from-garam-cli.md)).
- **`garam-launch/`**, the program the `garam` package installs as
  `/usr/bin/garam-desktop` and `/usr/bin/garam-bot`, which starts the
  version in turn and goes back from one that fails
  ([desktop-update.md](./desktop-update.md),
  [ADR-0395](./adr/0395-garam-updates-inside-the-app-with-each-bots-workspace-in-a-unit-of-its-own-that-a-new-daemon-takes-over-and-a-launcher-that-falls-back.md)).
- **`bot/`**, garam-bot's tree, merged with its history
  ([ADR-0218](./adr/0218-garam-absorbs-garam-bot-under-bot-and-the-daemon-boundary-becomes-a-module-boundary.md)):
  the runtime and `garam-bot daemon` (the root module
  `github.com/garamsh/garam/bot`, interface 12's server), the published
  interfaces (`bot/api`, tagged `bot/api/vX.Y.Z`) and the Kubernetes
  operator and cluster connector (`bot/operator`, tagged
  `bot/operator/vX.Y.Z`). It keeps its own `AGENTS.md`, its own `docs/`
  and its own workflows, imports no garam package outside `bot/`, and
  is imported by garam through `bot/api` alone.
- **`lib/`**, the code libraries:
  - `lib/errorx/` and `lib/grn/`, a library module each
    ([grn-model.md](./grn-model.md));
  - `lib/card/`, the card a bot asks a person with: its limits, which
    answer it takes and the digest a press names, for the platform and
    the desktop app
    ([ADR-0432](./adr/0432-a-bot-asks-in-a-chat-with-one-card-whose-effect-is-set-by-what-garam-checked-and-a-persons-press-goes-on-at-once.md));
  - `lib/contacts/`, how a contact is found by its name or its work and
    in what order, for the platform and the desktop app
    ([ADR-0396](./adr/0396-each-bot-has-contacts-that-are-its-teams-members-and-the-other-teams-addresses-the-rest-is-searched-and-a-team-is-written-to-at-an-address-that-outlives-who-answers.md));
  - `lib/skilltext/`, the rules of a skill's text: how a `SKILL.md` is
    read and which texts no bot is given
    ([ADR-0431](./adr/0431-a-skill-reaches-a-bot-through-hub-a-persons-own-are-kept-on-their-pc-and-a-public-one-is-text-pinned-to-the-version-a-person-added.md));
  - `lib/cowork/`, the rules of a Cowork page the platform and the
    desktop app's personal store both apply: the kinds of a property
    and their checks, a page's sheet, which sheets make a page a folder
    ([ADR-0410](./adr/0410-a-cowork-sheets-views-do-not-change-what-its-page-is-and-a-to-do-or-a-schedule-is-never-marked-a-drawer.md)),
    what a page's values name (what its parent defines and what it
    defines for itself,
    [ADR-0409](./adr/0409-a-cowork-page-has-properties-of-its-own-beside-those-its-parent-gives-kept-in-its-sealed-sheet.md)),
    the filter, sort and grouping
    of its views, the roles a share names
    ([ADR-0363](./adr/0363-cowork-pages-are-served-by-a-page-family-of-operations-beside-the-deprecated-node-one-and-lib-cowork-holds-the-kinds-checks-and-view-rules.md)),
    a task's stages, moves and questions, until the old operations go
    ([ADR-0377](./adr/0377-a-task-is-a-cowork-page-with-an-assignee-that-reaches-their-inbox-by-reference-its-moves-follow-one-rule-in-lib-cowork-and-no-task-wakes-a-bot.md)),
    and where a comment's words stand in a page's body
    ([ADR-0379](./adr/0379-everything-said-about-a-cowork-page-is-a-comment-in-a-conversation-held-to-its-words-beside-the-body-and-no-comment-wakes-a-bot.md));
  - `lib/task/`, the rules of a task the platform and the desktop app
    apply: its stages, moves and parties, its questions, comments,
    errand, origin and limits. It imports neither `lib/cowork/` nor a
    client, and nothing imports it yet
    ([ADR-0475](./adr/0475-a-task-its-questions-and-the-inbox-are-garams-own-cowork-is-the-first-service-over-them-and-a-task-holds-a-page-by-a-link-alone.md));
  - `lib/platform-sdk-go/`, the Go client generated from
    `api/openapi.yaml`, with `lib/platform-sdk-go/machine` generated
    from `api/machine.yaml` for a caller of the machine listener;
  - `lib/platform-sdk-ts/`, the TypeScript client generated from
    `api/openapi.yaml`;
  - `lib/remote/`, what an owner's devices sign, seal and approve, for
    the platform and the desktop app: the Go form of
    `specs/remote-devices/`, held to its test vectors, which that
    folder also gives as a Go module for tests alone
    ([ADR-0459](./adr/0459-what-an-owners-devices-exchange-is-fixed-in-a-public-spec-as-one-form-of-json-that-gives-the-same-bytes-in-every-language.md));
  - `lib/session/`, the person's session with garam-server: the
    credentials file, the device grant, the authorization code with
    PKCE the desktop app signs in by (ADR-0340) and the refresh, which
    `garam-cli/` and `garam-desktop/` both link
    ([ADR-0120](./adr/0120-a-person-signs-the-cli-in-by-the-device-grant-and-holds-a-server-side-session-as-a-bearer.md),
    ADR-0202);
  - `lib/pluginregistry/`, which reads a workspace plugin's versions
    from its OCI registry and holds garam's default plugin list
    (garam#3002, garam-bot ADR 0098);
  - `lib/versions/`, what a version of garam says of itself, how its
    signature and files are checked and how two versions compare, for
    the launcher and the desktop app (ADR-0395);
  - `lib/design/`, the design package the web pages share, and under
    `src/cowork/` the Cowork screens the console and the desktop
    both mount, reaching their data through one `CoworkPort`
    ([ADR-0370](./adr/0370-the-cowork-screens-live-in-lib-design-and-reach-their-data-through-one-coworkport-which-the-console-and-the-desktop-each-implement.md)). Under
    [ADR-0476](./adr/0476-the-web-keeps-the-console-alone-of-its-screens-for-work-and-an-organization-is-managed-there-alone.md)
    the console's mount goes, and the desktop's stays.
- **`packaging/`**, the one install, the `garam` package carrying the
  desktop app and garam-bot's daemon together
  ([ADR-0217](./adr/0217-one-garam-package-carries-the-desktop-app-the-connector-and-the-daemon.md),
  `packaging/README.md`). `packaging/linux-system/` makes the Linux that
  bots work in on macOS and Windows, which its own workflow builds
  ([ADR-0477](./adr/0477-on-macos-and-windows-garams-bots-work-in-a-linux-of-garams-own-on-the-pc-which-runs-the-linux-daemon-as-it-is.md),
  `packaging/linux-system/README.md`).
- **`skills/`**, garam's list of public skills as it is published
  (`skills/catalog/README.md`,
  [ADR-0431](./adr/0431-a-skill-reaches-a-bot-through-hub-a-persons-own-are-kept-on-their-pc-and-a-public-one-is-text-pinned-to-the-version-a-person-added.md)),
  and in `skills/roles/` the texts garam writes for the roles a bot is
  made with, under the license in that folder alone
  ([ADR-0494](./adr/0494-the-texts-of-the-roles-skills-are-published-under-mit-and-the-rest-of-what-garam-wrote-carries-no-license.md)).
- **`tooling/`**, the repository's Go tools and scripts, and
  **`docs/`**.
- **`go.work`** and **`pnpm-workspace.yaml`** at the root, naming every
  Go module and every web package. The root holds no Go package.

The rules the tree keeps:

- **A top-level folder is one responsibility**, of one of two kinds
  here (ADR-0132): an executable unit (`garam-desktop/`,
  `garam-mobile/`, `garam-cli/`, `garam-launch/`, `bot/`), or a supporting responsibility (`api/`,
  `lib/`, `packaging/`, `skills/`, `tooling/`, `docs/`).
- **`lib/` holds code libraries, and no binary.** Each package in it is
  named for what it is. A Go library is a module of its own, its
  package at the module root, as `docs/convention/stack-go.md` §1 lays
  out a module that ships no binary. No folder is a catch-all: there is
  no `shared/`, `utils/` or `common/`.
- **A client is generated from the published API**, and a unit here
  reaches garam-server only through it: `lib/platform-sdk-go/`,
  `lib/platform-sdk-ts/` or a client the unit generates from `api/`.
- **A unit's folder is created by its first pull request**, and not
  before.

## Boundaries and dependency direction

- **A boundary is the unit.** A boundary is a part of the system with
  its own identity: a domain, a feature, a bounded context. It owns one
  folder, named for its subject matter and never for a technical role,
  and that folder holds everything the boundary needs and nothing
  another boundary needs.
- **A boundary is reached only through what it declares public.**
  Everything else inside it is private, whether or not the language
  enforces it.
- **Reaching past the declared surface is a defect**, even where the
  language permits it and even where it works.
- **A boundary reaches a sibling directly, through the surface that
  sibling declares**
  ([ADR-0047](./adr/0047-a-domain-reaches-a-sibling-through-its-declared-surface.md)).
  Nothing has to be lifted below both to let one reach the other, and a
  reference the sibling's surface does not name is the defect above
  however it is routed.
- **A decision of its own can still refuse one edge.** The permission
  above is general; where two boundaries are to stay independent of each
  other, an ADR says so and names them.
  One is decided and not built: a task and a page. Whatever keeps or
  shows tasks, questions or the Inbox imports nothing of Cowork's
  documents, and holds a page by its GRN alone
  ([ADR-0475](./adr/0475-a-task-its-questions-and-the-inbox-are-garams-own-cowork-is-the-first-service-over-them-and-a-task-holds-a-page-by-a-link-alone.md)).
- **Boundaries cooperate through `grn.GRN`, never through each other's
  concrete types.** Every boundary, and not only the ones that are
  domains
  ([ADR-0054](./adr/0054-the-concrete-types-rule-binds-every-boundary-not-only-a-domain.md)).
  A composing layer is outside it (§The shape) and holds the concrete
  types of what it composes.
- **Inside a boundary, declarations come first** and implementations
  depend on them — never the reverse. A file declaring a contract does
  not import the file that satisfies it.
- **Across boundaries, imports run from the specific to the general**: a
  composing layer imports the boundaries it composes, a boundary imports
  shared code, and neither direction reverses.
- **Composition stacks.** What composes several boundaries can itself be
  composed by something above it, and that does not make it a boundary
  reaching upward. The rule fixes the direction, not the number of
  layers.
- **Shared code sits below every boundary, never beside one.** What is
  extracted is extracted below the boundaries that need it; it never
  becomes a sibling folder no boundary owns.
- **A cycle between two boundaries means the split is wrong**, and so
  does a file that belongs in two of them. Break it by inverting one
  direction — the side that needs the behaviour declares the contract
  and the other implements it — or by merging them, or by extracting
  what both need into a third
  ([ADR-0047](./adr/0047-a-domain-reaches-a-sibling-through-its-declared-surface.md)).

## Where the composition root lives

- **Each binary has one composition site.** It is the one place that
  constructs concrete implementations, and it decides which
  implementation each declared abstraction receives.
- **Every other unit receives what it depends on and constructs none of
  it**, whatever the shape makes the unit — a domain, a layer, or an
  adapter.
- **The composition site stays thin.** It constructs and passes; it
  decides nothing else.

`docs/convention/stack-go.md` §Project envelope states which Go file
the site takes: `cmd/<binary>/main.go`, unless a test outside it has to
reach the site, and then a package `main.go` calls
([ADR-0094](./adr/0094-structural-rules-yield-only-to-what-a-framework-imposes.md),
[ADR-0098](./adr/0098-garam-syncs-the-convention-template-to-b29f0f1.md)).

- **`garam-cli/`**: `garam-cli/internal/cli`, whose tree
  `garam-cli/cmd/garam/main.go` executes.
- **`garam-desktop/`**: `garam-desktop/cmd/garam-desktop/main.go`.
  `cmd/release-facts` beside it prints what a release says of the app
  and is no part of one.
  `cmd/garam-linux-bridge` is the end of the app's bridge in a Linux of
  garam's own on a PC (ADR-0477), which nothing ships yet. Both ends are
  in `internal/bridge`: on the PC, whoever holds the bridge gives the app
  the Linux's daemon and gateway as sockets of a folder of the person's,
  and tells the Linux the PC's addresses and memory, 30 seconds at a
  time. `internal/holder` holds that Linux on macOS, in a virtual machine
  of Virtualization.framework: it starts it, joins the bridge again and
  again, takes the PC's addresses back before a sleep, and turns it off
  in order. One runs at a time, by `linux.lock` in that folder and by the
  machine's own lock of the disk of the work, and the Linux is off once
  both are free. macOS caches the disks, since uncached reads can give a
  Linux wrong bytes while memory is short. It makes the disks of the work
  and of the logins, and gives the Linux the key of the second once in a
  start.
  `internal/update` brings the Linux's system by the signed list
  (ADR-0487), keeps the one before, and starts it from copies of the
  kernel and the initial RAM disk that it made as it checked them.
  `internal/thispc` reads the addresses and the memory.
  `cmd/garam-linux-holder` is the program that holds it, which nothing
  starts yet; a second one ends at once. It holds a system to the packages
  key that is built into it, since a file beside a program is not checked
  against its signature as it is read. Its disks and systems are under the app's data folder in
  `linux`, the bridge's folder is the short
  `~/Library/Application Support/garam/bridge`, and its log
  `~/Library/Logs/garam/linux-holder.log`. A start that fails is tried
  once more, unless the machine could not be stopped. While there is a
  system to go back to, a new one that does not start is left for it; once
  a daemon has answered from the disk of the work, so is one whose daemon
  did not answer 3 minutes after the disk of the logins opened. A system
  that was left so is passed over until a newer list or another app, and
  one whose files were changed gives way to the one before. A system that
  runs is not removed. The key of the logins is an item of the data
  protection keychain, in an access group that the program's signature
  names; a program without that group gets an error and makes no key. A
  disk of the logins that the key does not open is renamed, never removed,
  and a new one is made in its place, where there is surely no system left
  to go back to.
- **`garam-launch/`**, the program the `garam` package installs as
  `/usr/bin/garam-desktop` and `/usr/bin/garam-bot`, which starts the
  version in turn and goes back from one that fails
  ([desktop-update.md](./desktop-update.md),
  [ADR-0395](./adr/0395-garam-updates-inside-the-app-with-each-bots-workspace-in-a-unit-of-its-own-that-a-new-daemon-takes-over-and-a-launcher-that-falls-back.md)).
- **`bot/`**, garam-bot's tree, merged with its history
  ([ADR-0218](./adr/0218-garam-absorbs-garam-bot-under-bot-and-the-daemon-boundary-becomes-a-module-boundary.md)):
  the runtime and `garam-bot daemon` (the root module
  `github.com/garamsh/garam/bot`, interface 12's server), the published
  interfaces (`bot/api`, tagged `bot/api/vX.Y.Z`) and the Kubernetes
  operator and cluster connector (`bot/operator`, tagged
  `bot/operator/vX.Y.Z`). It keeps its own `AGENTS.md`, its own `docs/`
  and its own workflows, imports no garam package outside `bot/`, and
  is imported by garam through `bot/api` alone.
- **`lib/`**, the code libraries:
  - `lib/errorx/` and `lib/grn/`, a library module each
    ([grn-model.md](./grn-model.md));
  - `lib/card/`, the card a bot asks a person with: its limits, which
    answer it takes and the digest a press names, for the platform and
    the desktop app
    ([ADR-0432](./adr/0432-a-bot-asks-in-a-chat-with-one-card-whose-effect-is-set-by-what-garam-checked-and-a-persons-press-goes-on-at-once.md));
  - `lib/contacts/`, how a contact is found by its name or its work and
    in what order, for the platform and the desktop app
    ([ADR-0396](./adr/0396-each-bot-has-contacts-that-are-its-teams-members-and-the-other-teams-addresses-the-rest-is-searched-and-a-team-is-written-to-at-an-address-that-outlives-who-answers.md));
  - `lib/skilltext/`, the rules of a skill's text: how a `SKILL.md` is
    read and which texts no bot is given
    ([ADR-0431](./adr/0431-a-skill-reaches-a-bot-through-hub-a-persons-own-are-kept-on-their-pc-and-a-public-one-is-text-pinned-to-the-version-a-person-added.md));
  - `lib/cowork/`, the rules of a Cowork page the platform and the
    desktop app's personal store both apply: the kinds of a property
    and their checks, a page's sheet, which sheets make a page a folder
    ([ADR-0410](./adr/0410-a-cowork-sheets-views-do-not-change-what-its-page-is-and-a-to-do-or-a-schedule-is-never-marked-a-drawer.md)),
    what a page's values name (what its parent defines and what it
    defines for itself,
    [ADR-0409](./adr/0409-a-cowork-page-has-properties-of-its-own-beside-those-its-parent-gives-kept-in-its-sealed-sheet.md)),
    the filter, sort and grouping
    of its views, the roles a share names
    ([ADR-0363](./adr/0363-cowork-pages-are-served-by-a-page-family-of-operations-beside-the-deprecated-node-one-and-lib-cowork-holds-the-kinds-checks-and-view-rules.md)),
    a task's stages, moves and questions, until the old operations go
    ([ADR-0377](./adr/0377-a-task-is-a-cowork-page-with-an-assignee-that-reaches-their-inbox-by-reference-its-moves-follow-one-rule-in-lib-cowork-and-no-task-wakes-a-bot.md)),
    and where a comment's words stand in a page's body
    ([ADR-0379](./adr/0379-everything-said-about-a-cowork-page-is-a-comment-in-a-conversation-held-to-its-words-beside-the-body-and-no-comment-wakes-a-bot.md));
  - `lib/task/`, the rules of a task the platform and the desktop app
    apply: its stages, moves and parties, its questions, comments,
    errand, origin and limits. It imports neither `lib/cowork/` nor a
    client, and nothing imports it yet
    ([ADR-0475](./adr/0475-a-task-its-questions-and-the-inbox-are-garams-own-cowork-is-the-first-service-over-them-and-a-task-holds-a-page-by-a-link-alone.md));
  - `lib/platform-sdk-go/`, the Go client generated from
    `api/openapi.yaml`, with `lib/platform-sdk-go/machine` generated
    from `api/machine.yaml` for a caller of the machine listener;
  - `lib/platform-sdk-ts/`, the TypeScript client generated from
    `api/openapi.yaml`;
  - `lib/remote/`, what an owner's devices sign, seal and approve, for
    the platform and the desktop app: the Go form of
    `specs/remote-devices/`, held to its test vectors, which that
    folder also gives as a Go module for tests alone
    ([ADR-0459](./adr/0459-what-an-owners-devices-exchange-is-fixed-in-a-public-spec-as-one-form-of-json-that-gives-the-same-bytes-in-every-language.md));
  - `lib/session/`, the person's session with garam-server: the
    credentials file, the device grant, the authorization code with
    PKCE the desktop app signs in by (ADR-0340) and the refresh, which
    `garam-cli/` and `garam-desktop/` both link
    ([ADR-0120](./adr/0120-a-person-signs-the-cli-in-by-the-device-grant-and-holds-a-server-side-session-as-a-bearer.md),
    ADR-0202);
  - `lib/pluginregistry/`, which reads a workspace plugin's versions
    from its OCI registry and holds garam's default plugin list
    (garam#3002, garam-bot ADR 0098);
  - `lib/versions/`, what a version of garam says of itself, how its
    signature and files are checked and how two versions compare, for
    the launcher and the desktop app (ADR-0395);
  - `lib/design/`, the design package the web pages share, and under
    `src/cowork/` the Cowork screens the console and the desktop
    both mount, reaching their data through one `CoworkPort`
    ([ADR-0370](./adr/0370-the-cowork-screens-live-in-lib-design-and-reach-their-data-through-one-coworkport-which-the-console-and-the-desktop-each-implement.md)). Under
    [ADR-0476](./adr/0476-the-web-keeps-the-console-alone-of-its-screens-for-work-and-an-organization-is-managed-there-alone.md)
    the console's mount goes, and the desktop's stays.
- **`packaging/`**, the one install, the `garam` package carrying the
  desktop app and garam-bot's daemon together
  ([ADR-0217](./adr/0217-one-garam-package-carries-the-desktop-app-the-connector-and-the-daemon.md),
  `packaging/README.md`). `packaging/linux-system/` makes the Linux that
  bots work in on macOS and Windows, which its own workflow builds
  ([ADR-0477](./adr/0477-on-macos-and-windows-garams-bots-work-in-a-linux-of-garams-own-on-the-pc-which-runs-the-linux-daemon-as-it-is.md),
  `packaging/linux-system/README.md`).
- **`skills/`**, garam's list of public skills as it is published
  (`skills/catalog/README.md`,
  [ADR-0431](./adr/0431-a-skill-reaches-a-bot-through-hub-a-persons-own-are-kept-on-their-pc-and-a-public-one-is-text-pinned-to-the-version-a-person-added.md)),
  and in `skills/roles/` the texts garam writes for the roles a bot is
  made with, under the license in that folder alone
  ([ADR-0494](./adr/0494-the-texts-of-the-roles-skills-are-published-under-mit-and-the-rest-of-what-garam-wrote-carries-no-license.md)).
- **`tooling/`**, the repository's Go tools and scripts, and
  **`docs/`**.
- **`go.work`** and **`pnpm-workspace.yaml`** at the root, naming every
  Go module and every web package. The root holds no Go package.

The rules the tree keeps:

- **A top-level folder is one responsibility**, of one of two kinds
  here (ADR-0132): an executable unit (`garam-desktop/`,
  `garam-mobile/`, `garam-cli/`, `garam-launch/`, `bot/`), or a supporting responsibility (`api/`,
  `lib/`, `packaging/`, `skills/`, `tooling/`, `docs/`).
- **`lib/` holds code libraries, and no binary.** Each package in it is
  named for what it is. A Go library is a module of its own, its
  package at the module root, as `docs/convention/stack-go.md` §1 lays
  out a module that ships no binary. No folder is a catch-all: there is
  no `shared/`, `utils/` or `common/`.
- **A client is generated from the published API**, and a unit here
  reaches garam-server only through it: `lib/platform-sdk-go/`,
  `lib/platform-sdk-ts/` or a client the unit generates from `api/`.
- **A unit's folder is created by its first pull request**, and not
  before.

## Boundaries and dependency direction

- **A boundary is the unit.** A boundary is a part of the system with
  its own identity: a domain, a feature, a bounded context. It owns one
  folder, named for its subject matter and never for a technical role,
  and that folder holds everything the boundary needs and nothing
  another boundary needs.
- **A boundary is reached only through what it declares public.**
  Everything else inside it is private, whether or not the language
  enforces it.
- **Reaching past the declared surface is a defect**, even where the
  language permits it and even where it works.
- **A boundary reaches a sibling directly, through the surface that
  sibling declares**
  ([ADR-0047](./adr/0047-a-domain-reaches-a-sibling-through-its-declared-surface.md)).
  Nothing has to be lifted below both to let one reach the other, and a
  reference the sibling's surface does not name is the defect above
  however it is routed.
- **A decision of its own can still refuse one edge.** The permission
  above is general; where two boundaries are to stay independent of each
  other, an ADR says so and names them.
  One is decided and not built: a task and a page. Whatever keeps or
  shows tasks, questions or the Inbox imports nothing of Cowork's
  documents, and holds a page by its GRN alone
  ([ADR-0475](./adr/0475-a-task-its-questions-and-the-inbox-are-garams-own-cowork-is-the-first-service-over-them-and-a-task-holds-a-page-by-a-link-alone.md)).
- **Boundaries cooperate through `grn.GRN`, never through each other's
  concrete types.** Every boundary, and not only the ones that are
  domains
  ([ADR-0054](./adr/0054-the-concrete-types-rule-binds-every-boundary-not-only-a-domain.md)).
  A composing layer is outside it (§The shape) and holds the concrete
  types of what it composes.
- **Inside a boundary, declarations come first** and implementations
  depend on them — never the reverse. A file declaring a contract does
  not import the file that satisfies it.
- **Across boundaries, imports run from the specific to the general**: a
  composing layer imports the boundaries it composes, a boundary imports
  shared code, and neither direction reverses.
- **Composition stacks.** What composes several boundaries can itself be
  composed by something above it, and that does not make it a boundary
  reaching upward. The rule fixes the direction, not the number of
  layers.
- **Shared code sits below every boundary, never beside one.** What is
  extracted is extracted below the boundaries that need it; it never
  becomes a sibling folder no boundary owns.
- **A cycle between two boundaries means the split is wrong**, and so
  does a file that belongs in two of them. Break it by inverting one
  direction — the side that needs the behaviour declares the contract
  and the other implements it — or by merging them, or by extracting
  what both need into a third
  ([ADR-0047](./adr/0047-a-domain-reaches-a-sibling-through-its-declared-surface.md)).

## Where the composition root lives

- **Each binary has one composition site.** It is the one place that
  constructs concrete implementations, and it decides which
  implementation each declared abstraction receives.
- **Every other unit receives what it depends on and constructs none of
  it**, whatever the shape makes the unit — a domain, a layer, or an
  adapter.
- **The composition site stays thin.** It constructs and passes; it
  decides nothing else.

`docs/convention/stack-go.md` §Project envelope states which Go file
the site takes: `cmd/<binary>/main.go`, unless a test outside it has to
reach the site, and then a package `main.go` calls
([ADR-0094](./adr/0094-structural-rules-yield-only-to-what-a-framework-imposes.md),
[ADR-0098](./adr/0098-garam-syncs-the-convention-template-to-b29f0f1.md)).

- **`garam-cli/`**: `garam-cli/internal/cli`, whose tree
  `garam-cli/cmd/garam/main.go` executes.
- **`garam-desktop/`**: `garam-desktop/cmd/garam-desktop/main.go`.
  `cmd/release-facts` beside it prints what a release says of the app
  and is no part of one.
  `cmd/garam-linux-bridge` is the end of the app's bridge in a Linux of
  garam's own on a PC (ADR-0477), which nothing ships yet. Both ends are
  in `internal/bridge`: on the PC, whoever holds the bridge gives the app
  the Linux's daemon and gateway as sockets of a folder of the person's,
  and tells the Linux the PC's addresses and memory, 30 seconds at a
  time. `internal/holder` holds that Linux on macOS, in a virtual machine
  of Virtualization.framework: it starts it, joins the bridge again and
  again, takes the PC's addresses back before a sleep, and turns it off
  in order. One runs at a time, by `linux.lock` in that folder and by the
  machine's own lock of the disk of the work, and the Linux is off once
  both are free. macOS caches the disks, since uncached reads can give a
  Linux wrong bytes while memory is short. It makes the disks of the work
  and of the logins, and gives the Linux the key of the second once in a
  start.
  `internal/update` brings the Linux's system by the signed list
  (ADR-0487), keeps the one before, and starts it from copies of the
  kernel and the initial RAM disk that it made as it checked them.
  `internal/thispc` reads the addresses and the memory.
  `cmd/garam-linux-holder` is the program that holds it, which nothing
  starts yet; a second one ends at once. It holds a system to the packages
  key that is built into it, since a file beside a program is not checked
  against its signature as it is read. Its disks and systems are under the app's data folder in
  `linux`, the bridge's folder is `~/Library/Caches/garam/linux`, and its
  log `~/Library/Logs/garam/linux-holder.log`. A start that fails is
  tried once more. While there is a system to go back to, one whose
  daemon did not answer 3 minutes after the disk of the logins opened is
  ended, and the one before started. The key of the logins is an item of
  the data protection keychain, which a program that is not signed for it
  cannot keep, so an unsigned holder starts nothing. A disk of the logins
  that the key does not open is renamed, never removed, and a new one is
  made in its place, once no system is left to go back to.
- **`garam-launch/`**: `garam-launch/cmd/garam-launch/main.go`.
- **`garam-mobile/`**: `garam-mobile/lib/main.dart`.
- **`bot/`**: each binary under `bot/cmd/`, and the operator's under
  `bot/operator/cmd/`, as garam-bot's own documents state.

## When a new boundary is earned

A concept earns its own boundary when all three hold:

- It has its own lifecycle, identity and vocabulary.
- Something outside it needs to depend on it.
- It has a surface that can stay stable while its inside changes.

A concern shared by three or more boundaries is extracted. One shared by
two stays with the boundary that owns it and is reached through its
declared surface — unless a boundary may not reach a sibling at all, in
which case it is extracted too. garam's side is the bullet above, so the
clause after the dash does not fire here: a concern shared by two is not
extracted on that ground. The boundary that owns a concern is the one
whose subject matter it is, and not the one the concern was extracted
from
([ADR-0052](./adr/0052-a-concern-is-owned-by-the-boundary-whose-subject-matter-it-is.md));
where no boundary's subject it is, the destination names nothing and the
concern stays below them.

A conversion to a wire format the boundaries already share is not a
shared kernel: a package holding it is depended on for the format, not
for each other's behaviour, so it does not couple the boundaries that
import it. What the format names — a wire type and the two directions of
its conversion — belongs to that package; anything that would choose a
behaviour rather than convert one does not.

## Decisions this rests on

- [ADR-0334](./adr/0334-garam-is-the-public-repository-of-what-runs-on-a-users-side-and-garam-server-takes-it-by-version.md)
  — garam holds what runs on a user's side, and garam-server takes it
  by version. It is why this document names no server folder.
- [ADR-0047](./adr/0047-a-domain-reaches-a-sibling-through-its-declared-surface.md)
  — domain partitioning is the shape garam takes, and a boundary
  reaches a sibling through the surface that sibling declares.
- [ADR-0052](./adr/0052-a-concern-is-owned-by-the-boundary-whose-subject-matter-it-is.md)
  — a concern is owned by the boundary whose subject matter it is.
- [ADR-0054](./adr/0054-the-concrete-types-rule-binds-every-boundary-not-only-a-domain.md)
  — the concrete-types rule binds every boundary and not only a domain.
- [ADR-0094](./adr/0094-structural-rules-yield-only-to-what-a-framework-imposes.md)
  — this document's rules yield to a stack file only where the stack's
  framework imposes the case, and the composition-site rule is
  adopted from the conventions template.
- [ADR-0098](./adr/0098-garam-syncs-the-convention-template-to-b29f0f1.md)
  — the composition-site rule is this document's, and
  `docs/convention/stack-go.md` keeps only the Go path of the site.
- [ADR-0125](./adr/0125-the-repository-is-a-monorepo-of-services-laid-out-by-responsibility.md)
  and
  [ADR-0132](./adr/0132-a-root-folder-is-an-executable-unit-named-service-surface-and-code-libraries-sit-under-lib.md)
  — a root folder is one responsibility and shared code libraries sit
  under `lib/`; §The tree carries their rules.

## Open questions

- **What owns a concern once it is extracted below the boundaries.** The
  threshold above says when a concern leaves the boundary that held it.
  Nothing here says what owns it afterwards, or what admits the next one
  beside it, and no decision recorded above settles either. Until one
  does, this binds nothing.
