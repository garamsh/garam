# Roadmap

garam is built bottom-up: identity first, authorization second,
workflow last. Each tier depends only on the tier below it.

## Contents
- MVP — Authentication + org permissions (done)
- P1 — authz engine (done, and removed)
- P2 — authz persistence & policy versioning (done, and removed)
- Web console (in progress)
- P3 — Workflow core (not started)
- P4 — Operational (partly done)
- Collaboration platform (decided, not started)
- Sequencing rules

## MVP — Authentication + org permissions (done)

- GRN value type, `errorx`, domain types and `Store` interfaces for
  `org` / `user`.
- garam-server's `platform/internal/authn/` — OAuth provider abstraction
  (OIDC) with Google as the first provider; more providers plug in later
  without touching call sites.
- `org` gains an `Invitation` aggregate: orgs grow by invitation and
  acceptance, not open signup. Minimal org roles (`owner`, `admin`,
  `member`) on membership, expressed as IAM-style policy statements
  and enforced by the authz service (ADR-0002).
- Single cobra CLI (garam-server's `platform/cmd/garam`): `serve api`
  (OpenAPI HTTP) and `serve authz` (gRPC policy engine) run as
  independent packages (ADR-0003).
- The `bot` domain stayed excluded, and was decided after this tier
  (ADR-0012, ADR-0013, ADR-0026, ADR-0033).
- Postgres-backed `Store` implementations via sqlc. No in-memory
  domain stores.
- OpenAPI spec as the source of truth for the HTTP API; server code
  generated from the spec (oapi-codegen, stdlib `net/http`).
- Migrations under garam-server's `platform/migrations/`
  (golang-migrate). Dockerised Postgres for dev; e2e store round-trips
  against real Postgres.

## P1 — authz engine (done, and removed)

The engine this tier built is removed: the policy service replaced it
(ADR-0130) and [ADR-0177](../architecture/adr/0177-the-earlier-policy-engine-its-serve-command-its-protobuf-module-and-its-tables-are-removed.md)
deleted it, its serve command, its protobuf module and its tables.

- IAM-style `Statement` model and native `StatementEvaluator`
  (ADR-0002); org roles evaluated as statements.
- gRPC transport (ADR-0003 stage 2): `garam serve authz` runs the
  engine as a separate process; the api server authorizes through the
  gRPC client only.
- Full wildcard semantics (`*`, `?`) in statement patterns.

## P2 — authz persistence & policy versioning (done, and removed)

The tables and the cache this tier built are removed with the engine
([ADR-0177](../architecture/adr/0177-the-earlier-policy-engine-its-serve-command-its-protobuf-module-and-its-tables-are-removed.md)).

- Postgres `policies` + append-only `policy_versions` (ADR-0002);
  policies became org-managed data the engine owns.
- Evaluation over a per-org parsed statement set, cached in the
  engine and invalidated on policy change (`LISTEN`/`NOTIFY`).
- Policy lifecycle RPCs on the authz service (create, add version,
  list, activate, roll back); every version records its author.
- Statement collection stayed hybrid rather than moving fully
  engine-side: role-derived statements remain caller-supplied and the
  engine unions them with the org's persisted policies (ADR-0007).
- Output: policy state survives restarts; every policy change is
  versioned and auditable.

## Web console (in progress)

Not a tier in the dependency stack — a surface over what P1 and P2
already expose, built in parallel rather than gating P3.

- garam-server's `platform-web/`: Next.js App Router, Tailwind v4,
  shadcn/ui, three test layers (ADR-0009). Its own toolchain and gate,
  garam-server's `make -C platform-web ci`, which `make ci` runs.
- A public landing page at `/`, sign-in at `/login`, and the signed-in
  application under `/console`.
- Sign-in with a username and a password beside Google, registered
  from an invitation (ADR-0041).
- What each section of an organization reads and writes — Teams,
  People, Bots, Projects, Operators, Consents and Permissions — is
  garam-server's `web-app.md` §What it serves.

## P3 — Workflow core (not started)

- `internal/workflow` — workflow definition, state machine, execution.
- Workflows are themselves GRN-addressed resources.
- authz remains the gate at every transition.

## P4 — Operational (partly done)

- Structured logging (`log/slog`) with `trace_id` propagation — done.
  Handlers log the route pattern, never the concrete path, so an
  invitation token cannot reach a log line.
- Prometheus metrics and OpenTelemetry tracing — metrics done for
  `serve api`, on the listener it already runs, and for `serve machine`,
  on its probe port
  ([api-surface.md](../architecture/api-surface.md) §The surfaces).
  Spans are minted and propagated but not exported: there is nowhere to
  ship them yet.
- Container image and a minimal deploy path — built. The images come
  from garam-server's `deploy/local/Dockerfile` and `Dockerfile.web`,
  and the chart at garam-server's `deploy/charts/garam/` is the
  description of a deployment (ADR-0042), checked by garam-server's
  `make -C deploy/charts ci` inside `make ci`. What a deployment must
  plan for is garam-server's `deployment-contract.md`.
  Publishing is built and exercised: `.github/workflows/release.yml`
  publishes the images on a release tag push under the tag rule
  ADR-0039 fixed, which until launch is ADR-0157's, and
  `v0.1.0-dev.1` (then `v0.1.0`) ran it on 2026-09-01. Both
  repositories it then wrote held `0.1.0-dev.1` (then `0.1.0`) when
  ADR-0039's erratum of 2026-09-02 read them, and the release that tag
  created records each image's digest beside it. Each image now has
  one repository, `garam/<image>`, and `release.yml` publishes five
  (ADR-0134); no tag has yet run that version of it. A development
  build goes into the same repository under a commit-derived or
  prerelease tag: `make image-build` builds one locally and a person
  pushes it (ADR-0071, ADR-0134).

## Collaboration platform (decided, not started)

The owner decided on 2026-10-27 that garam grows into a bot-based
collaboration platform: documents, chat and mail
([ADR-0245](../architecture/adr/0245-cowork-is-removed-and-documents-chat-and-mail-take-its-role.md)),
product management, bots working beside people, and organization-level
model configuration. #1655 records the decisions and orders the work.

- The repository becomes a monorepo of services (ADR-0125). #1659
  moves today's tree, #1661 runs CI per affected module, and #1660
  splits the web app into garam-server's `site-web/` and garam-server's
  `platform-web/`.
- Bots reach models through an AI gateway (#1658).
- `ai-gateway/` is filed once that decision is recorded. Product
  management has no design yet.

P3's workflow core is not dropped. Where it lands among these
services is decided when its work starts.

## Sequencing rules

- A later level cannot start until the previous level is green. The web
  console is not a level: it consumes finished tiers and does not gate
  the next one.
- Cross-cutting changes (logging, metrics) enter in P4, not earlier.
- If a level uncovers a design hole, fix it before moving on — no
  exceptions for "we can clean this up later."
