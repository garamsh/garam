# garam

What runs on a person's computer and in their own cluster to work with
garam: the desktop app, the `garam` CLI, garam-bot with its operator,
the connectors, and the API specifications all of them speak. The
servers they talk to are built from the private repository
garamsh/garam-server, which takes this one by version and never the
other way round
([ADR-0334](./docs/architecture/adr/0334-garam-is-the-public-repository-of-what-runs-on-a-users-side-and-garam-server-takes-it-by-version.md)).

Documentation lives in [`docs/`](./docs/).

The MIT license in [`skills/roles/LICENSE`](./skills/roles/LICENSE)
applies to the texts in `skills/roles/` alone. The rest of what garam
wrote here, code and documents, carries no license, and what others made
keeps its own license.

- [docs/README.md](./docs/README.md) — start here
- [docs/architecture/overview.md](./docs/architecture/overview.md) —
  what garam is and is not
- [docs/plans/roadmap.md](./docs/plans/roadmap.md) — where it is going
- [docs/convention/](./docs/convention/) — how we write code here

## Download

Released garam packages (`.deb`, `.rpm`, Arch), the desktop app
included, are downloaded from [garam.sh/download](https://garam.sh/download),
with the signing key's fingerprint and how to check a download. Releases
are not published on GitHub Releases (ADR-0231). The first release
runs on Linux only.

To install the app and use it:
[docs/guides/desktop-app.md](./docs/guides/desktop-app.md).

## Contents
- Repository layout
- Build and test
- Searching this repository
- The garam CLI
- Packages
- Development model

## Repository layout

Each root folder is an executable unit or what supports one
([ADR-0132](./docs/architecture/adr/0132-a-root-folder-is-an-executable-unit-named-service-surface-and-code-libraries-sit-under-lib.md)):

- `api/` — the API specifications: `openapi.yaml`, the browser API, and
  `machine.yaml`, the machine API, with the return-path test vectors.
  The clients here generate from them, and garam-server serves them
  (ADR-0334);
- `specs/` — the neutral, versioned public specs (`bot-identity`,
  `sandbox-capabilities`) that garam, mvmd and other implementations
  follow ([specs/README.md](./specs/README.md));
- `garam-desktop/` — the Linux desktop app;
- `garam-cli/` — `garam`, the one client CLI
  ([ADR-0133](./docs/architecture/adr/0133-garam-is-the-one-client-cli-and-carries-every-services-commands-from-garam-cli.md));
- `garam-launch/` — the program that starts the installed version of the
  app and the daemon, and goes back from one that fails
  ([ADR-0395](./docs/architecture/adr/0395-garam-updates-inside-the-app-with-each-bots-workspace-in-a-unit-of-its-own-that-a-new-daemon-takes-over-and-a-launcher-that-falls-back.md));
- `bot/` — garam-bot, the daemon that runs bots, with the operator under
  `bot/operator/` ([bot/README.md](./bot/README.md));
- `lib/` — the code libraries more than one of them links, and the API
  clients `lib/platform-sdk-go` and `lib/platform-sdk-ts`;
- `packaging/`, `tooling/` and `docs/` — what supports the rest.

[docs/architecture/structure.md](./docs/architecture/structure.md)
§Services states the rules the layout follows.

## Build and test

Every module has a `Makefile` answering the same verbs, so
`make -C <module> ci` is that module's gate and `make ci` runs every
module's. `make affected BASE=origin/dev` prints what CI runs for a
change, the slow checks its paths reach included. See
[docs/convention/ci.md](./docs/convention/ci.md). `bot/` keeps its own
gate and workflows (`.github/workflows/bot-*`, `operator-*`).

```sh
make affected BASE=origin/dev   # what CI runs for this branch
make -C garam-cli ci            # one module's gate
make ci                         # every module's — run it before you push
```

## Searching this repository

This repository hard-wraps its prose and its Go comments, so a phrase
longer than a few words often straddles a line break and sits on no
single line. `grep`, `git grep` and `grep -z` all report zero hits for
such a phrase, and that zero reads exactly like absence (#624).

Search with [ripgrep](https://github.com/BurntSushi/ripgrep) across
lines, joining the words of the phrase with a class that takes in the
line break and the next line's comment or quote marker:

```sh
rg -niU --hidden -g '!.git' 'the[\s#/>]+phrase[\s#/>]+to[\s#/>]+look[\s#/>]+for'
```

`-U` lets the class cross lines, and `--hidden` reaches `.github/`. A
character the expression language reads, such as `.` or `(`, is written
with a `\` before it.

## The garam CLI

`garam-cli/` builds the `garam` a person or a program administers
garam and works in its services with
([docs/architecture/cli.md](./docs/architecture/cli.md)), a client
binary apart from the servers' (ADR-0132, ADR-0133).

```sh
garam login --endpoint https://garam.example   # device grant (ADR-0120)
garam orgs use acme                            # the org later commands act in
garam operators list -o json                   # the API's own answer
garam operators keys issue hosted --rotation planned --out hosted-key.json
```

Every browser API operation becomes a command derived from its
specification by
`go run ./internal/cli/cligen` in `garam-cli/`, which `make gen` runs
(ADR-0122). An answer carrying a
secret, such as an issued key, is written to the file `--out` names at
mode 0600 and never printed.

## Packages

`make package` builds the one `garam` package, the desktop app and
garam-bot's daemon together, as `.deb`, `.rpm` and Arch into
`packaging/out/dist/` (ADR-0217); [packaging/README.md](./packaging/README.md)
says what it holds. `make test-package-arch` and `make test-packages`
install it in unprivileged containers. The operator's image and chart
are built and released from `bot/operator/`.

## Development model

This repository is developed by AI agents under the roles and rules in
[AGENTS.md](./AGENTS.md).