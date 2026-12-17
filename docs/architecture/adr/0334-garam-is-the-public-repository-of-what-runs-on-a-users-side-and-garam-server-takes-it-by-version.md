# ADR 0334: garam is the public repository of what runs on a user's side, and garam-server takes it by version

> Status: accepted
> Date: 2026-12-17

The owner's decision of 2026-12-16 (sauce), recorded on #3013 and
#3014. #3013 moved the server side into garamsh/garam-server with its
history, where its ADR 0333 records the move from that side; this
record is garam's side of the same boundary. It is numbered 0334 so no
number names two different records across the two repositories. It
replaces the repository boundary of
[ADR-0125](./0125-the-repository-is-a-monorepo-of-services-laid-out-by-responsibility.md)
(one monorepo of every service) and of
[ADR-0218](./0218-garam-absorbs-garam-bot-under-bot-and-the-daemon-boundary-becomes-a-module-boundary.md)
(the server and `bot/` in one tree, kept apart by a check), and keeps
the rest of both records.

## Context

- **Two audiences, one tree.** garam held what runs on a person's
  computer and in their own cluster and what runs only on our servers.
  The first is to be public; the second is not.
- **The server already reached the rest through contracts.** It
  imported `bot/api`, `lib/errorx` and `lib/grn`, served the
  specifications the clients here generate from, and its web apps
  imported `@garam/design` and `@garam/platform-sdk-ts`. Nothing on
  this side imported the server.
- **The specifications sat in the server's folder.** `openapi.yaml` and
  `machine.yaml` lived in `platform/api/` beside the server code
  generated from them, and the return-path vectors the Go and
  TypeScript rules are tested against in `platform/internal/api/`. The
  clients here read them across the folder boundary.

## Decision

1. **garam holds what runs on a user's side.** `garam-desktop/`,
   `garam-cli/`, `bot/` with the operator, `connector/`, `lib/` (bar
   `lib/policy-sdk-go`), `packaging/`, and the specifications under
   `api/`. `platform/`, `platform-web/`, `site-web/`, `policy/`,
   `deploy/` and `lib/policy-sdk-go` are garam-server's and are gone
   from here.
2. **The specifications are garam's, in `api/`.** `api/openapi.yaml`
   (the browser API), `api/machine.yaml` (the machine API) and
   `api/return-path-vectors.json` are the sources. The cluster-connection
   specification stays in `bot/api`. The clients here generate from the
   files in place: `lib/platform-sdk-go`, `lib/platform-sdk-ts` and
   `garam-cli`'s cligen.
3. **`api/` is a Go module.** `github.com/garamsh/garam/api` embeds the
   three files as `api.OpenAPI`, `api.Machine` and
   `api.ReturnPathVectors`, so garam-server takes them by version, as it
   takes `bot/api`, and keeps no copy (garamsh/garam-server#4). Its own
   test holds that each file is embedded whole.
4. **Nothing here names garam-server.** No module requires it, no
   build reads its files, and no public document depends on its text:
   where a document here describes server behaviour, it describes the
   API that `api/` specifies.
5. **A change to a specification lands here first.** A pull request
   here changes `api/` with what this repository generates from it;
   garam-server then moves its pin and lands its side (its ADR 0333,
   decision 5).
6. **The Go tools live in `tooling/go.mod`.** The tool directives every
   module runs through `go tool` (oapi-codegen, goimports, actionlint,
   shfmt) were declared in `platform/go.mod`; they are now a module of
   their own, which go.work makes every module's, and its `go`
   directive is the repository's toolchain floor.

## Rejected alternatives

- **Leave the specifications in garam-server and pin them here.** The
  clients here would depend on the private repository, which decision
  4 forbids, and a fresh clone of garam could not generate.
- **`api/` as plain files without a Go module.** garam-server could not
  take them by version through the module cache, and would keep a copy
  that drifts.

## Consequences

- garam's `make ci` builds and tests what runs on a user's side, with
  no server module, image, chart or stack. The release builds the
  packages alone; the server's images and chart are garam-server's
  release.
- A server ADR stays in this repository's history and in garam-server;
  new server records are written there.
- The return-path vectors move to `api/`, so garam-server's Go rule
  reads them by version too (garamsh/garam-server#4).

## Signs the decision was wrong

- A change here cannot land without a matching change in garam-server
  in the same moment, so the order in decision 5 keeps being broken.
- A document or a build here keeps needing garam-server's text to make
  sense.
