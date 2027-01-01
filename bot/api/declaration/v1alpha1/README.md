# Declaration spec v1alpha1

The normative specification of garam-bot's interface 1, the declaration spec, at version `v1alpha1`: the kinds Bot and Workspace, read the same from a Kubernetes API server and from a file. The key words MUST, MUST NOT, SHOULD and MAY are used as RFC 2119 defines them. The conformance tests are `conformance.md` beside this file.

## Contents
- Scope and implementations
- Kinds
- Schema
- Ownership marker
- Secret references
- Tools
- Services
- Internet
- Confined
- Images
- A workspace's start
- A stop
- Working for another Bot
- Plugins
- Screen targets
- Status
- File form
- Versioning and compatibility
- Open questions

## Scope and implementations

An implementation of this interface admits declarations: it takes an object of a declared kind and either holds it as admitted, with the schema's defaults applied, or refuses it. A reader is a program that acts on admitted objects. Reader obligations are marked as such.

The first two implementations, which the conformance suite runs against:

| Implementation | Form | Where |
|---|---|---|
| A Kubernetes API server serving the CustomResourceDefinitions in `crds/` | CRD, written by `kubectl`, GitOps or `garamsh/garam-bot-operator`'s connector | `TestAPIServer` in `conformance/`, on envtest |
| `manifest.Parse` | File, read by garam-bot from a path | `TestFileForm` in `conformance/` |

`crds/` and the Go types in this package are the schema. `crds/` is generated from the types (`make generate`), and `garamsh/garam-bot-operator` installs it from its chart and imports the types from `github.com/garamsh/garam-bot/api/declaration/v1alpha1`.

## Kinds

- **SCH-1.** The kinds are Bot and Workspace, in the API group `bot.garam.sh` at version `v1alpha1`. Each MUST be namespaced. An implementation MUST admit every object the schema admits.
  - **Bot**: who the bot is (`persona`), the agent harness it works with (`agent.harness`), the workspaces it attaches (`workspaces`), what it may do (`permissions`), and where its process runs (`placement`).
  - **Workspace**: one workspace that outlives a session, with the `resources` it asks for, attached to bots by reference.
- A Bot attaches a workspace in one of two ways, as a PersistentVolumeClaim attaches storage: `ref`, an existing Workspace held `Exclusive` (one bot reads and writes it) or `SharedRead` (any number of bots read it); or `template`, a workspace made for that bot alone with the `resources` it asks for, living for one `Session` or for as long as the `Bot` exists.
- A Bot's `placement` is `Shared` by default. `Dedicated`, a pod of its own, is the exception.
- A Bot's `permissions` are `tools`, each `{name}` with its MCP server and the credential it takes (TOOL-1), `secrets`, each a reference (SEC-1), `egress`, each `{host}`, a DNS name whose last label begins with a letter, so never an IP address, and `internet`, whether the bot reaches beyond them (INET-1). Tools and egress are lists of objects keyed by `name` and `host`, so a later release can add a field to one entry.
- **RES-1.** Release 0.18.0. A `template` and a Workspace's `spec` MAY carry `resources`, with any of `cpu`, `memory` and `disk`, each a quantity more than zero. A value stated is what the workspace asks for, and one left out is the place's default. Which workspace provider makes the workspace is the place's to decide. A reader MUST NOT change the disk of a workspace that exists because a default changed.
- **WS-1.** A Workspace is held by at most one Bot with `Exclusive` access, and a Workspace held `Exclusive` is held by no other Bot. A reader that finds a second claim MUST NOT attach the Workspace to the later Bot, by `metadata.creationTimestamp` and then name, and SHOULD report the conflict on that Bot.
- Every kind is namespaced. A program running these kinds in a user's cluster holds namespaced rights only (`garamsh/garam-bot-operator` ADR 0091), and a cluster-scoped kind would need a ClusterRole to read.
- Every reference from one object to another (`ref.name`) names an object in the referring object's own namespace.

## Schema

- **SCH-2.** An implementation MUST refuse an object whose `apiVersion` is not `bot.garam.sh/v1alpha1` or whose `kind` is not one of the four.
- **SCH-3.** An implementation MUST refuse an object carrying a field the schema does not name, in `metadata` or anywhere below `spec`. This is the API server's strict field validation.
- **SCH-4.** An implementation MUST refuse an object that breaks a constraint of the schema: a missing required field, a value outside an enum, a string that breaks its pattern or length, a number outside its bounds, a duplicate in a list of type `set` or `map`, or a CEL rule (`x-kubernetes-validations`) that does not hold. It MUST validate `metadata` as Kubernetes validates an ObjectMeta on a create: a name that is a DNS subdomain, label keys and values, annotation keys and their total size, finalizers and `generateName`, and no `resourceVersion`. The file form requires `metadata.name`, where the API server also takes `generateName` alone.
- **SCH-5.** An implementation MUST apply the schema's defaults before it validates: `placement` is `Shared`, and a `ref`'s `access` is `Exclusive`.
- **SCH-6.** A declaration's `status` is not part of it. An implementation MUST NOT refuse an object for carrying a status whose fields the status schema names, and MUST NOT take that status from the declaration. A status naming a field the schema does not is refused under SCH-3.

## Ownership marker

Each object has exactly one owner: the execution place itself, marked `cluster`, or a controller that applied it through one of the place's controller bindings, marked with the binding's name (garam-bot ADR 0051 decision 2, ADR 0101). The marker is metadata:

| Key | Kind | Value |
|---|---|---|
| `bot.garam.sh/managed-by` | label | `cluster`, or the name of a controller binding: a DNS label (RFC 1123) other than `cluster` |
| `bot.garam.sh/source` | annotation | the object's record at its controller: 1 to 256 visible ASCII characters, opaque to the place |
| `bot.garam.sh/source-generation` | annotation | the generation of that record, a decimal integer from 1 with no sign or leading zero |

- **OWN-1.** An object without the `bot.garam.sh/managed-by` label, or with the value `cluster`, is the execution place's own, whatever kind of place it is: the cluster's at a cluster, the computer's at a PC, the host's at a mvmd-host place. The value stays `cluster` at every kind of place. Any other value that is a DNS label names the controller binding that owns the object, whether or not the place holds that binding. Any other value is malformed.
- **OWN-2.** A controller-owned object MUST carry both annotations, each in the form above. The place reads `bot.garam.sh/source` as an opaque string: it compares it and passes it to the binding's controller, and never parses it. What it names is the controller's own.
- **OWN-3.** A cluster-owned object MUST NOT carry either annotation.
- **OWN-4.** Admission does not check the marker: a CEL rule cannot read labels or annotations. An implementation MUST admit an object whose marker is malformed if the rest of it is admissible. A reader that acts on ownership MUST NOT act on an object with a malformed marker as if it had any owner. `ManagementOf` in this package is the parser, and `MarkControlled` writes the marker.

A controller MAY keep annotations of its own beside the marker, under a domain it holds. Non-normative: garam's connector applies objects as the binding `garam`, with `bot.garam.sh/source` the object's record at garam, `grn:<org>/iam/<kind>/<declaration id>`, and the annotation `garam.sh/cluster` naming its cluster record (interface 2's DECL-11).

## Secret references

- **SEC-1.** A secret appears in a declaration only as a reference, `<secret-name>/<key>`: a Secret's name, which is a DNS subdomain of at most 253 characters, then one data key of it, `[-._a-zA-Z0-9]+`, of at most 253 characters and neither `.` nor `..`. An implementation MUST refuse any other form, including one naming a namespace. No field holds a secret value. `ParseSecretKeyRef` in this package splits a reference.
- **SEC-2.** A reader MUST resolve a reference in the namespace of the object that holds it, and nowhere else.

## Tools

A tool is an MCP server outside the workspace. The place adds the tool's own credential to each call, and the credential never enters a workspace (`api/agent/v1alpha1/` CRED-1).

- **TOOL-1.** A `tools` entry MAY name these fields beside `name`:
  - **`server`**: the tool's MCP server, over MCP's Streamable HTTP transport. It is an `https` URL of at most 2048 characters, with no credentials, no query and no fragment.
    - **Its host** takes an `egress` host's rule: a DNS name of lowercase labels, none empty, whose last label begins with a letter, so it is never an IP literal.
    - **No host of the place's own network.** It is not `localhost` or below it, and not below `svc`, `cluster.local` or `internal`, which name a cluster's Services and a cloud's internal hosts. A reader still checks the address it dials (interface 8's SEC-3), since a public name can resolve to a private address.
    - **Its port**, where it names one, is 1 to 65535.
  - **`secretRef`**: a reference (SEC-1) to the bearer token the place sends the server. It MUST also be one of `permissions.secrets`, so a bot's Secrets are all listed in one place.
  - **`federated`**: an RFC 8693 exchange at the tool's own issuer, which gives the token the place sends the server:
    - `tokenURL`: the issuer's token endpoint, an `https` URL in the form of `server`;
    - `audience`: what the bot's token is issued for, and the audience the exchange names, of 1 to 253 visible ASCII characters;
    - `scope`: optional, space-separated scope tokens as RFC 6749 spells them.

  An implementation MUST refuse an entry with both `secretRef` and `federated`, or with either and no `server`. An entry with neither is the controller mode: the Bot's controller, the one its marker names (OWN-1), issues the tool's token. A Bot of the place's own has no controller, so a reader holds such a tool of one unavailable. Non-normative: garam's broker is one controller's case (`docs/architecture/bot-system.md` §External apps).
- **TOOL-2.** A reader MUST add a tool's credential only to calls to that tool's `server`, and MUST NOT write it into a workspace.
  - **`secretRef`** is resolved at the place, as SEC-2 says, and only from a Secret that opts in to that tool and that bot.
    - **Opting in.** The Secret carries two annotations, both required:
      - `bot.garam.sh/tool-server`, whose value is exactly the tool's `server`;
      - `bot.garam.sh/tool-bots`, a comma-separated list of the names of the Bots of its namespace that may use it, which names the Bot.

      A reader MUST hold the tool unavailable where either annotation is missing, or its value does not match.
    - **Why.** A bot may name any Secret of its namespace in `permissions.secrets`. Without the opt-in, a Bot that named a Secret beside a server of its own choosing would have the place send that Secret's value there, and any Bot of the namespace could use a Secret meant for another. The opt-in is the Secret owner's statement of where its value may go, and for whom. It starts strict, since loosening it later is a release, and tightening it would need a new version (§Versioning and compatibility).
  - **`federated`** presents a token of the bot's own identity at the place, issued for `audience`, as the subject token, and asks for `audience` and `scope`.
    - **The place's own audiences.** A reader MUST NOT issue a subject for an audience any service of its own place accepts, and MUST hold such a tool unavailable. At a cluster those are:
      - `garam-workspace` (interface 7), `garam-connector` (interface 6) and `garam-tool-proxy` (interface 8); the model gateway's `garam-model-gateway` left the list with interface 5, since no service of the place accepts it (bot ADR 0096);
      - the Kubernetes API server's own audiences, its `--api-audiences`, which default to its service account issuer.

      Otherwise a Bot could name one of them and have the place hand its own credential, or a token the API server takes, to the tool's issuer.
  - **The controller mode.** A reader that does not serve it MUST hold the tool unavailable, and MUST NOT reach the server with any other credential.

## Services

A service is reached by the bot's workspace directly, with the service's own client, not as an MCP tool, under the bot's own identity (ADR 0054). Release 0.6.0.

- **SVC-1.** A `services` entry names four fields, all required, and no two entries share a `name` (`scope` from release 0.18.0):
  - **`name`**: the service, one of `codehub`, which says how the workspace presents it (`api/agent/v1alpha1/` SVC-1);
  - **`server`**: the service's deployment, an `https` URL in the form of a tool's `server` (TOOL-1), its host rules included;
  - **`audience`**: the audience the deployment accepts, of 1 to 253 visible ASCII characters;
  - **`scope`**: the scope the place's exchange asks for, a list of 1 to 32 scope tokens (RFC 6749), each once and of 1 to 128 characters.

  An implementation MUST refuse an entry that breaks any of these.
- **SVC-2.** A reader that serves a service reaches it through its egress gateway, not with a token it holds: the bot's workspace sends a placeholder where the service's client takes a token, and the gateway replaces it with the bot's own token for the service, which its token broker obtains from the service's `audience` (bot ADR 0108). The placeholder is the place's: at the desktop `{{connection:<name>}}`, and at a cluster `{sandbox-route:<name>}`, the placeholder of the app connection of the service's name in the workspace's `EgressPolicy`, whose token the cluster's token broker obtains for the `audience`, `scope` and host of `server` the declaration garam sent names, and for nothing the workspace, its `EgressPolicy` or the request says.
  - **A reader MUST hold the service unavailable** where it has no gateway route for it: a cluster where a `ModelProvider` has the service's name, a place with no egress gateway, and an `audience` that a service of the place's own accepts: those TOOL-2 lists for `federated`, garam's issuer identifier, and at a cluster the audiences of its token broker, its usage receiver and its node API. An unavailable service is presented to the harness by no placeholder, no file and no token, and the reader reports why in the bot's status (`servicesUnavailable`, and at a cluster the Bot's `ServicesAvailable` condition, STA-3), so a bot that declares it does not send a request that fails with a 401 unexplained.
  - **A reader MUST NOT write any credential for the service** into a workspace, nor send a token for it anywhere. A token file, a token or a dummy value in its place is not allowed.
  - **The gateway and the deployment decide what is issued.** Whether the token broker issues a token for `audience`, and what the deployment allows the bot, is theirs, not this declaration's.

## Internet

`permissions.internet` says whether a Bot reaches beyond the hosts it names (garam ADR 0442). Release 0.18.0.

- **INET-1.** `internet` is `Open` or `Listed`, and an implementation MUST keep an absent one absent.
  - **`Open`**: the Bot reaches every public address its place opens, beside `permissions.egress`.
  - **`Listed`**: the Bot reaches the hosts of `permissions.egress` alone, and none where `egress` is empty or absent. A reader reads `internet` before `egress`, so an absent list under `Listed` is not one that narrows nothing.
  - **Absent**: at a cluster that serves open egress it means `Open`, and elsewhere what `permissions.egress` means without the field.
  - **A confined Bot (CONF-1) reaches the hosts it names alone**, whether its `internet` is `Listed` or absent, and none where it names none. An implementation MUST refuse one whose `internet` is `Open`.
  - Neither value opens an address of the place's own network. Only its administrator does.

## Definition

`spec.persona` is the Bot's whole definition: its `role`, its `instructions`, and, from release 0.9.0, its `soul` and its harness's `config` (ADR 0074). A reader that runs a Bot writes the definition into its home at every task's start (interface 2's HOME-1).

- **DEF-1.** `soul` is the Bot's identity and way of working, at most 64 KiB of UTF-8 and holding no control character but tab, line feed and carriage return, and `instructions` its standing instructions, at most 65536 characters. A reader MUST give both to the harness as the declaration states them, the SOUL first, and MUST NOT take either from anywhere but the declaration.
- **DEF-2.** `config` is at most 64 files of the declared harness's own configuration, each a `path` relative to that harness's configuration folder, unique, at most 256 characters of components that do not start with `.`, and a `content` of at most 64 KiB of UTF-8 holding no control character but tab, line feed and carriage return; the contents together hold at most 192 KiB of UTF-8. The files are in the format of the harness `agent.harness` names, and a reader MUST NOT translate them for another harness. Admission checks a path's form alone: whether the declared harness takes it is the harness's adapter's to answer when the session opens. A reader whose adapter for the harness writes no configuration MUST fail the Bot's session rather than run it without the files.

## Model

`spec.agent.model` names the model the harness runs (ADR 0067). Release 0.7.0.

- **MODEL-1.** An empty or absent `model` means the harness's own default. A reader MUST pass a non-empty `model` to the harness as the session's model name, and MUST refuse to start a session whose harness cannot choose a model, with an error naming the harness, rather than run on another model or ignore the field.
- **MODEL-2.** The declaration does not list the models a harness knows. A model the harness does not accept fails when the session starts, with the harness's own error.

## Worker model

`spec.agent.workerModel` names the model the harness runs for a task, the one a worker starts (ADR 0071). Release 0.8.0.

- **WMODEL-1.** An empty or absent `workerModel` means a task runs on the session's model (MODEL-1). A reader MUST pass a non-empty `workerModel` to the harness as the model of each task it gives, and MUST NOT give it to an adapter that takes no task model, the task being rejected rather than run on another model. A harness that cannot choose a model refuses the task, with an error naming the harness and the model.

## Accounts

`spec.agent.accounts` and `spec.agent.paidKeys` choose which of the place's AI accounts a Bot's harness uses (ADR 0070). Release 0.8.0.

- **ACCT-1.** `accounts` lists, in order, the ids of the place's accounts for the harness (at most 16, each a DNS label). Empty or absent means every account of the place, in the place's order. A reader that keeps accounts MUST NOT use one that is not listed. A place of interface 12's release 0.34.0 or later MUST use the account the place has in use (ACCT-10 there) where the list is empty or names it, in any place of it, and else the first listed account the place holds; where that one rests at a usage limit it goes on with the next only where the place's switch for the harness is on (ACCT-11). An earlier one used the first in that order that was usable. A reader ignores a listed id the place does not hold. The declaration carries ids and never a credential.
- **ACCT-2.** `paidKeys` is false when absent. A reader MUST NOT use an account that is a paid API key for a Bot whose `paidKeys` is not true, whatever its list names.
- **ACCT-3.** A reader that keeps no accounts for the harness ignores both fields.

## Auth

`spec.agent.auth` says how a Bot's harness reaches its model (ADR 0081). Release 0.10.0.

- **AUTH-1.** `auth` is `subscription`, a login of an account the person signed in, or `apiKey`, a key the place holds; absent means the place decides from its own login for the harness. A reader that reports how a Bot reaches its model, and the daemon's `authKind` is one (interface 12 OBJ-9), MUST report `subscription` for a Bot that declares `subscription`, whether or not the place keeps a login for its harness, since a Bot may sign its harness in inside its own workspace (ADR 0079). It MUST NOT report `apiKey` for a Bot only because it declares `apiKey`: where the place keeps the harness's login the Bot may use it, and what cannot be told is `subscription` (ADR 0058 decision 6). An organization's Bot is made with `apiKey`, and on its cluster an absent `auth` means `apiKey`: the egress gateway puts in the key the cluster holds, and no subscription token is kept anywhere (ADR 0097). The operator does not read the field, so a Bot there reaches its model with an API key whatever it declares.

## Confined

`spec.agent.confined` keeps a Bot that reads what others wrote from doing anything but calling its tool servers (bot ADR 0115). Release 0.17.0.

- **CONF-1.** `confined` is false when absent. For a Bot whose `confined` is true a reader MUST have the harness work with the Bot's tool servers and its skills alone: it offers the model no built-in tool that runs a program, reads or writes a file or reaches the web, runs no hook and no command of the Bot's configuration or of a skill, and gives and keeps no memory. The Bot's tasks are the turns of one conversation. A reader that cannot hold the harness to all of it MUST run no session of the Bot. An implementation MUST refuse such a Bot that names `screenTargets`. It MUST refuse a change of an object that would change whether its Bot is confined, since what the Bot's workspace holds from before would run in it: a writer makes another Bot. A manifest reader that keeps no object has none to compare with.
  - **The hosts it reaches.** Such a Bot reaches the hosts of `permissions.egress` alone, and none where `egress` is empty or absent. A reader reads `confined` before `egress`, so an absent list is not one that narrows nothing, and at any place, a PC's among them, the Bot's workspace then has no network but the way to its model, its tool servers and the services it declares. Until release 0.18.0 such a declaration was refused.

## Images

- **IMG-1.** No field of any kind names a container image, and an implementation MUST refuse an object that carries one (SCH-3 refuses it as an unknown field). Which images run is the configuration of what runs the objects, not of the declaration (`garamsh/garam-bot-operator` ADR 0091).

## A workspace's start

`spec.workspaceStart` carries the word of someone answerable for a Bot that its workspace run again after its place stopped it on its own (bot ADR 0093). Release 0.13.0.

- **START-1.** `workspaceStart` is a time, RFC 3339, when the word was given. A reader that holds a Bot's workspace its place stopped on its own (interface 3's LIFE-6) MUST NOT start it on its own, and MUST start it once where `workspaceStart` is after the time the place stopped it, and never where it is absent or not after: the stop stays where it came after the word, and a word is not acted on twice since the start clears the stop. What writes the Bot sets it only on the word of someone answerable for the Bot, and a writer that does not name it on a later write of the Bot keeps the value it held, so a write by another hand does not drop a word not yet acted on. A reader that holds no such workspace ignores it.

## A stop

`spec.workspaceStop` carries the word of someone answerable for a Bot that it stop, and `spec.workspaceStart` the word that it run again (bot ADR 0154). Release 0.20.0.

- **PAUSE-1.** `workspaceStop` is a time, RFC 3339, when the word was given. A Bot is **paused** where `workspaceStop` is not before `workspaceStart`, or where it names a stop and no start; `BotSpec.Paused` computes it. Neither word is removed for the other.
  - What runs a paused Bot MUST have it take no new work, MUST let the task in hand go on up to the limit its place has for it (at a cluster the time the bot's Pod has to end, at a PC the task's own end, as interface 12's `after-current`), and MUST then stop the Bot's workspaces, keeping their data. It MUST NOT start the process or a workspace of a paused Bot, whatever asks for one: a message, a schedule, the restart of the reader, or a program of the Bot that acquires its workspace.
  - A message given to a paused Bot stays with its source, and the Bot takes it once it runs again.
  - Where the Bot is no longer paused, the reader runs it again. A workspace its place stopped on its own before the start is started by the same word (START-1).
  - `Available` is `False` with reason `Paused` from the word on, whether or not a process is left, and `Running` is `False` with reason `Paused` once none is.
  - A writer sets `workspaceStop` only on the word of someone answerable for the Bot, names it only for a place whose definitions carry 0.20.0, and a writer that does not name it on a later write of the Bot keeps the value it held, as START-1 has it for `workspaceStart`.

## Working for another Bot

`spec.worksFor` names the Bot of its place that a Bot does one piece of work for (bot ADR 0158). Release 0.21.0.

- **WORK-1.** `worksFor` has `bot`, that Bot's name, and `as`, `Chat` for another conversation of that Bot, which shares its home, or `Worker` for work handed over, with a home of its own. It is the same from the Bot's first declaration to its last, and a change that adds, removes or alters it is refused.
  - A Bot that works for another is run, paused, stopped and deleted with it, and what calls of tools are forbidden that one are forbidden it.
  - What runs Bots MUST refuse a Bot, or not run it, where `bot` is a Bot it does not have, one of another owner, or one that works for another itself; where it is a `Chat` and no workspace of it can share a home; or where it is a `Worker` that does not ask for a sandbox in a place that runs Bots with none. Interface 12's OBJ-13 says how a PC's daemon does.
  - A cluster runs none. Its connector reports such a declaration invalid, and its manager runs no process for such a Bot and says `Stopped`.
  - A writer names it only for a place whose definitions carry 0.21.0.

## Plugins

`spec.plugins` are the extension layers a Bot's workspaces carry over their image, and `spec.workspaceRestart` the word to restart them so a plugin that needs it is applied (bot ADR 0098). A plugin is a devcontainer Feature (containers.dev) built into an mvmd plugin artifact (mvmd ADR 0122). Release 0.15.0.

- **PLUG-1.** Each entry names a plugin once by `name`, the Feature's id as the plugin's config blob gives it; `ref`, its OCI reference pinned by digest, `<registry>/<repository>@sha256:<digest>`; `version`, the tag the digest was resolved from; `options`, the Feature's option values; and `enabled`, whether it is on. A writer resolves a chosen tag to its digest when it saves the Bot, and keeps the tag in `version`. A reader that runs the Bot's workspaces on a place that carries plugins MUST give every workspace of the Bot the whole list, the entries off included, and MUST take a plugin off a workspace whose Bot turns it off or leaves it out. It never pulls, builds or verifies a layer itself: the place does. A reader whose place carries no plugins ignores the list.
- **PLUG-2.** Such a reader MAY write `status.plugins`, one entry for each plugin in each workspace by its attachment, with the place's `state` (`Pulling`, `Applied`, `Disabled`, `RestartRequired`, `Failed`), `digest`, `reason`, `message` and `since`. A release may add a state, and a reader that does not know one shows it as it is.
- **PLUG-3.** A plugin that needs what a running workspace cannot be given, such as nested virtualization, a GPU or more memory, is `RestartRequired` until its workspace restarts. A reader MUST NOT restart a workspace for it on its own. `workspaceRestart` is a time, RFC 3339, when someone answerable for the Bot asked for the restart; a reader restarts each of the Bot's workspaces once for each value, keeping its data, and writes `status.workspaceRestartObserved`, the latest value every workspace restarted for. What writes the Bot sets `workspaceRestart` only on such a word.

## Screen targets

`spec.screenTargets` are the screens a Bot works through the daemon's `screen` tools: a browser, a phone or a desktop (garam ADR 0366, bot ADR 0106). Release 0.16.0.

- **SCREEN-1.** Each entry has `kind` (`browser`, `android`, `ios` or `desktop`); `placement`, `virtual` or `thisDesktop`, which a `desktop` entry names and no other entry does; `hosts`, the target's own egress list in the grammar of `permissions.egress`, each named once, at most 64, with no bare `*` and no IP literal; and `enabled`, whether the target is on. A kind and placement is named once, and a Bot names at most 8 targets. The hosts are the target's and are not `permissions.egress`: a reader MUST NOT let the Bot's engine or workspace reach a host only because a target names it, and MUST let a target's traffic reach no host its own list does not name. A target with no hosts reaches none. A reader whose place serves no such target ignores the entry.

## Status

Bot and Workspace have a status subresource, written by what runs them: `observedGeneration` and `conditions`.

- **STA-1.** What runs a Bot MUST set its condition `Running` to `True` while the bot's process runs, and to `False` otherwise. Release 0.4.0: the condition's own `observedGeneration` MUST be the generation of the spec it was computed from, the generation run, as Kubernetes conditions carry it, and `status.observedGeneration`, the object's, MUST be that generation too. A reader that acts on a condition reads the condition's, and one that asks whether the status is current reads the object's. A writer that set one of the two alone met the earlier text. The reader suite's STA-1 case holds both, and the cluster's reconciler sets both (`operator/internal/controller/bot_status.go`).
- **STA-2.** Release 0.3.0 (garam-bot ADR 0046). What runs a Bot MAY set its condition `Available`, and one that sets it MUST set it as follows:
  - `True`, with reason `Available`, while the bot can take a message, working on one included;
  - `False` while it cannot, with one of these reasons:
    - `Starting`: the process runs and names no reason yet;
    - `WaitingForWorkspace`, `WaitingForGateway`, `HarnessMismatch`, `AdapterUnavailable` or `MessageSourceUnavailable`: what keeps the process from running a task;
    - `NoWorkspace`: the Bot has no attachment;
    - `NoMessageSource`: the bot has no source of messages;
    - `Stopped`: the process stopped, or nothing runs the Bot;
    - `BotInvalid` or `Failed`: the process's start failed;
    - `Unresponsive`: the process stopped reporting it runs;
    - `NotReady`: the writer sees that the bot cannot take a message, and cannot see why;
    - `EgressLimit`: the place stopped the Bot's workspace on its own for its egress, as a Machine's host does past its egress limit, and it stays stopped until someone answerable for it starts it (interface 3's LIFE-6, interface 7's WS-1). Release 0.11.0;
    - `Queued`: the Bot waits until its cluster has room for its workspace, which is a queue the place holds it in, as the default cluster does past its cap of machines, the cluster's refusal of the workspace's create at its cap, which the runtime retries on its back-off (interface 7's `machine_limit`), or, from release 0.19.0, a workspace the cluster made and finds no node for (interface 3's `no-room`). Where the place keeps a queue, the condition's `message` carries the Bot's place as `position N of M`, N its place and M the Bots that wait; where it keeps none, the message names no place, no node and no count, and a reader shows the wait without one. Release 0.12.0;
    - `DiskFull`: the place stopped the Bot's workspace because its data volume has no room left, as the default cluster's manager does when a bot fills the disk its organization's plan gives it, and it stays stopped until someone answerable for it starts it. Release 0.12.0;
    - `NotFromGaram`: the place runs garam's Bots alone and garam did not declare this one, so nothing runs it and nothing of it is deleted. Release 0.18.0;
    - `Paused`: someone answerable for the Bot had it stop, and it stays so until someone has it start (PAUSE-1). It is no fault. Release 0.20.0.

  Its `observedGeneration`, the condition's own, is the generation of the spec run. Its `message` is display text. A release may add a reason, and a reader that does not know one acts on the condition's `status` alone (VER-2).

- **STA-3.** Release 0.16.0 (bot ADR 0108). What runs a Bot MAY set its condition `ServicesAvailable` while the Bot declares `permissions.services`, and MUST remove it where the Bot declares none. A reader that sets it MUST set it as follows:
  - `True`, with reason `Reached`, while the place holds a route for every declared service in every workspace of the Bot;
  - `False` while it holds none for one, with reason `NoRoute`, or `RoutesUnreadable` where the place binds a route it must list and may not list it. The condition's `message` names the services, and one whose name a `ModelProvider` of the cluster has as such.

  A reader that does not know the condition ignores it (VER-2).

No Workspace condition is defined yet. ADR 0050 decides the condition `Ready`, which a release after `0.3.0` writes here (garam-bot#1361).

## File form

The file form is one object in one file, as YAML or JSON, with the same schema as the CRD form. A file needs no `metadata.namespace`. A reader running it places it in a namespace of its own choosing, in which SEC-2 resolves.

- **FILE-1.** A file MUST hold exactly one YAML or JSON document. An implementation MUST refuse a file holding none, more than one, or a document that is not one object, and MUST refuse a mapping that repeats a key.

## Versioning and compatibility

- **A release of `v1alpha1` may add** an optional field, a kind, a value to an enum, or a reader obligation that every conforming reader already meets. Each leaves every object admitted before admitted, with the same meaning. A `tools` entry's `server`, `secretRef` and `federated` are such fields (release 0.2.0): TOOL-1's rules bind only an entry that names them. So is `permissions.services` (release 0.6.0): SVC-1's rules bind only an entry of it. So is `agent.model` (release 0.7.0): MODEL-1 binds only a Bot that names it. So are `agent.accounts` and `agent.paidKeys` (release 0.8.0): ACCT-1 and ACCT-2 bind only a Bot that names them. So is `agent.workerModel` (release 0.8.0): WMODEL-1 binds only a Bot that names it. So are `persona.soul` and `persona.config` (release 0.9.0): DEF-1 and DEF-2 bind only a Bot that names them. So is STA-2's reason `EgressLimit` (release 0.11.0): a reader of an earlier release acts on its condition's `status` alone (VER-2). So are STA-2's reasons `Queued` and `DiskFull` (release 0.12.0), the same way. So is `workspaceStart` (release 0.13.0): START-1 binds only a Bot that names it, and a reader of an earlier release refuses a manifest that carries it as an unknown field (SCH-3), so a writer names it only for a cluster whose definitions carry 0.13.0. So are `plugins`, `workspaceRestart`, `status.plugins` and `status.workspaceRestartObserved` (release 0.15.0): PLUG-1 to PLUG-3 bind only a Bot that names them, and a writer names them only for a cluster whose definitions carry 0.15.0. So is `screenTargets` (release 0.16.0): SCREEN-1 binds only a Bot that names it, and a reader of an earlier release refuses a manifest that carries it as an unknown field (SCH-3), so a writer names it only for a cluster whose definitions carry 0.16.0. So are `resources`, `permissions.internet`, a `services` entry's `scope` and STA-2's reason `NotFromGaram` (release 0.18.0), which RES-1, INET-1 and SVC-1 bind the same way. A `services` entry without a `scope` is refused from that release, and a confined Bot that names no host is admitted from it (CONF-1), so a writer sends one only to a place of that release.
- **Release 0.14.0, a change before the first release** (garamsh/garam#2277, ADR 0101). The ownership marker names a controller binding in place of `garam`, and `bot.garam.sh/source` and `bot.garam.sh/source-generation` replace `bot.garam.sh/cluster`, `bot.garam.sh/declaration` and `bot.garam.sh/declaration-generation`; TOOL-1's `garam` mode is the controller mode. This is a change a release does not admit, made once before any place installed `v1alpha1`, so no reader or writer keeps the earlier names.
- **A new version is required** to remove or rename a field or a kind, make an optional field required, tighten a constraint, change a default, or change what a field means.
- **VER-1. Releases are numbered per version and visible.** Each release of `v1alpha1` has a number, `SpecRelease` in this package, from `0.1.0`. Each CustomResourceDefinition MUST carry it under a key of this version's own, `bot.garam.sh/spec-release.v1alpha1`, so a definition that also serves a later version carries that version's release under its own key beside it. The `api/` module's tag, `api/vX.Y.Z`, is the module's own semver: every release of any version package in it moves the tag, and the tag equals no one version's release.
- **Skew between a writer and what a cluster installed.** The group and version string is the same across releases, so it does not tell a writer which release a cluster serves:
  - A writer MUST apply under strict field validation (`fieldValidation=Strict`), so a field the installed release does not name is refused rather than pruned. Pruned, a field that restricts a bot would leave it running with more than was declared.
  - A writer MUST NOT write a field newer than the `bot.garam.sh/spec-release.<version>` the target cluster's definitions carry for the version it writes.
- **VER-2.** A reader MUST NOT act on an object carrying an enum value it does not know, as if it carried a value it does know. This is what makes adding an enum value a compatible release.
- **The next version.** No program serving these kinds runs a conversion webhook (`garamsh/garam-bot-operator` ADR 0091), so a definition serving two versions uses `conversion: None`, which converts nothing but `apiVersion`.
  - **`v1beta1` beside `v1alpha1`.** `v1beta1` is served beside `v1alpha1` only while every `v1alpha1` object is also a valid `v1beta1` object with the same meaning: additive changes only. A writer on the older version MUST change an object by patch (server-side apply or a merge patch), never by replacing it: a replace prunes the fields only the newer version names.
  - **A change that needs conversion** (a rename, a type change, a tightened constraint) is a drop and rewrite:
    1. the new version is served beside the old, and becomes the storage version;
    2. writers rewrite every object to it;
    3. the old version leaves `status.storedVersions` of the definition;
    4. only then is the old version removed.
  - The next alpha is `v1alpha2`, by the same drop and rewrite.
- **Release 0.18.0 removes and tightens, once** (garam ADR 0442 decisions 1 and 2). The kinds WorkspaceClass and BotPool, a template's and a Workspace's `class` and a Bot's `pool` are gone, and a `services` entry's `scope` is required, with the version unchanged and nothing deprecated first. A declaration of the old form is refused under SCH-2, SCH-3 or SVC-1, so the readers and writers of a place change together. A definition of a removed kind, and its objects, stay on a cluster until its administrator deletes them, and nothing reads them.
- **Release 0.19.0** (bot ADR 0143) widens when STA-2's `Queued` is written to a workspace the cluster finds no node for. The reason and the schema are as they were, so a reader of an earlier release shows it as it shows any `Queued`. The reader suite's `Readers.SetsAvailable` holds a writer that says it sets `Available` to setting it.
- **Release 0.20.0** (bot ADR 0154) adds `workspaceStop` and STA-2's reason `Paused`. PAUSE-1 binds only a Bot that names a stop. A reader of an earlier release refuses a manifest that carries it as an unknown field (SCH-3), so a writer names it only for a place whose definitions carry 0.20.0, and says that an earlier place cannot stop the Bot rather than that the Bot stopped. The release also adds the writer suite, `conformance/writer/`, which holds a writer to keeping each word a write does not name.
- **Release 0.21.0** (bot ADR 0158) adds `worksFor`. WORK-1 binds only a Bot that names it. A reader of an earlier release refuses a manifest that carries it as an unknown field (SCH-3).
- **A deprecated element** is marked deprecated in this specification and in its Go doc comment, stays in its version, and is removed only by a new version.
- **The first stable version, `v1`,** needs two production implementations passing the conformance suite.
- `garamsh/garam-bot-operator`'s `interfaces/cluster-connection` carries these kinds at this version. A new version of this interface reaches that protocol as its own rules state.

## Open questions

These are not decided here.

- **Triggers.** What starts a bot's work (mail, a schedule, an event), and whether the Bot declares it.
- **Egress beyond host names.** Ports, protocols, wildcards and address ranges. Each adds a field to an `egress` entry.
- **Workspace conditions.** Decided in ADR 0050: `Ready`, with `Asleep` among its reasons. Written here by garam-bot#1361's release.
- **A person's use of a Workspace.** Whether a person, with no Bot, gets exec or files in a Workspace through an authenticated surface (ADR 0050 decision 5).
- **Model selection.** Whether a Bot names a model or a model gateway, which is interface 5's.
- **Handover.** Decided in ADR 0050: one `Exclusive` holder's release and the next one's `ref`, with the workspace stopped and started between them. Written here by garam-bot#1361's release.
- **Density targets.** How many bots one pod and workspaces one host run. `maxBotsPerPod` bounds it at 1000 for now.
- **A subject's audience and the exchange's.** A `federated` tool's `audience` is both the `aud` of the bot's token the place presents and the `audience` parameter of the exchange. An issuer that names its target service apart from the audience it takes subjects for needs the two apart, which a later release can add as a field.
- **Terms of service.** Whether wrapping each agent harness is allowed; that is interface 2's question, recorded here because the harness is named in a Bot.
