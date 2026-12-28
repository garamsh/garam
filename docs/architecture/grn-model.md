# GRN Model

Garam Resource Names — one identifier for every resource in garam.
This document is the single reference for the GRN format.
Implementation:
[`lib/grn/grn.go`](../../lib/grn/grn.go), whose doc
comments are authoritative for constructing, rendering,
parsing and validating a GRN, and for `GRN` being a value type.

The grammar below is
[ADR-0142](./adr/0142-a-grn-names-its-organization-its-service-and-a-path-of-type-and-id-pairs-with-a-locator-the-service-reads.md)'s.
`lib/grn/grn.go` parses and renders it, holds the one map from a type
to its owning service, and refuses the five-segment form of
[ADR-0001](./adr/0001-grn-segments.md).

## Contents
- Format
- Ownership
- Types by owning service
- identifier
- Locator
- Earlier names
- Decided
- Open questions

## Format

```
grn:<org>/<service>/<type>/<id>[/<type>/<id>...][#<locator>]
```

A GRN is an RFC 3986 URI of scheme `grn`: the part before `#` is its
path and the locator is its fragment. Anything that does not start
with `grn:` (e.g. `arn:...`) is not a GRN. The `grn` prefix already
names the vendor (Garam); no segment repeats it.

| Part | Meaning | Constraint |
|------|---------|------------|
| `org` | owning organization | slug; `root` is reserved |
| `service` | the one service that owns the resource | slug; the service's one name |
| `type` | resource kind within that service | slug, from the service's types below |
| `id` | unique id within the type | slug, see §identifier |
| `locator` | a place inside the resource, read by the service | see §Locator |

One grammar: the five-segment form is refused and nothing parses both.
A name of this grammar holds one colon before `#`, a five-segment name
four.

A GRN holds `/`, so one written into a single URL path segment is
percent-encoded as RFC 3986 requires, its `/` as `%2F`. A caller that
builds such a path escapes the name, and a server matches the escaped
path, so the segment arrives as the whole name.

Examples:

| Case | Name |
|------|------|
| a person | `grn:acme/iam/user/alice` |
| a bot | `grn:acme/iam/bot/decl-0a1b2c3d4e5f6071` |
| an organization | `grn:root/iam/org/acme` |
| a project-scoped resource | `grn:acme/docs/project/frontend/doc/readme` |
| a nested resource | `grn:acme/codehub/project/frontend/repo/general` |
| a locator | `grn:acme/codehub/repo/home#section-2` |

A GRN is also the `sub` of a token garam issues for a machine: a bot's
token exchange resolves the bot's GRN to the token's subject
([machine-identity.md](./machine-identity.md)), and
[garamsh/mvmd#1071](https://github.com/garamsh/mvmd/issues/1071) is
the mvm-side design where a node API verifies caller tokens against
garam as issuer.

## Ownership

The organization is first, and everything after it is the owning
service's, so no service's grammar can name a resource outside the
organization. Tenancy is structural, not a flag.

- **The service segment is the service's one name:** its token
  audience and its name in the policy service's caller list where it
  has them. The platform's types sit under `iam`. The policy service's
  caller list names the platform `platform` (ADR-0140), which owns the
  `iam` service.
- **A resource's parent is its name with the last pair removed.** A
  name of one pair has no parent in the name; its owner is its
  organization. Where only the first `project/<id>` pair is left, that
  pair names the platform's project and no entity of the service
  holding it, so the parent is the project's own name,
  `grn:<org>/iam/project/<id>`: the parent of
  `grn:acme/codehub/project/web/repo/general` is
  `grn:acme/iam/project/web`. `GRN.Parent()` answers it, and every
  parent it answers parses.
- **A project-scoped resource begins with `project/<id>`** after the
  service. The `default` placeholder of the earlier form is gone: an
  organization-level resource has no project pair. A first
  `project/<id>` pair names the project of that id, in any service;
  the platform's own entity is `grn:<org>/iam/project/<id>`.
- **`root` owns what no organization owns.** Organizations are
  `grn:root/iam/org/<slug>`, and `root` may not be a real
  organization's identifier. An `org` entity's `resource.org` is
  itself (ADR-0137), so for that type the first segment is `root` and
  is not `resource.org`.
- **A short form** drops `grn:<org>/` in one place: the route of an
  operation whose path carries `/v1/orgs/{org}`, and the names in a
  request to it. The name is expanded before it is stored, compared,
  signed or sent, so every stored or transmitted name is the full
  form.

## Types by owning service

This table is the catalogue. Adding or renaming a type changes it here,
and nowhere else. The owning service is the `service` segment of the
type's names.

| Service | Type | Domain | Example |
|---------|------|--------|---------|
| `iam` | `user` | person identity | `grn:acme/iam/user/alice` |
| `iam` | `org` | organization, owned by `root` | `grn:root/iam/org/acme` |
| `iam` | `group` | user/bot bundle | `grn:acme/iam/group/eng` |
| `iam` | `project` | unit of work | `grn:acme/iam/project/frontend` |
| `iam` | `operator` | provisions bots from outside (ADR-0012); registered by its organization, which supplies the identifier (ADR-0045) | `grn:acme/iam/operator/field-one` |
| `iam` | `app` | a system that connects to garam, registered by the platform under `root` or by an organization, its identifier a slug unique across every owner (built, garam-server's `platform/internal/app`, ADR-0192; registration by an organization planned, #2083) | `grn:root/iam/app/garam-bot-connector` |
| `iam` | `installation` | one app installed in one organization, its identifier the app's slug; the principal of the grants its install wrote (the record built, garam-server's `platform/internal/app`; its grants planned, ADR-0192) | `grn:acme/iam/installation/garam-bot-connector` |
| `iam` | `instance` | one running copy of an installation's app, registered with a one-time token and a key it generated; garam mints the identifier, and its installation is its parent in policy (built, garam-server's `platform/internal/app`, ADR-0192) | `grn:acme/iam/instance/5f60710a1b2c3d4e` |
| `iam` | `bot` | a bot garam declares, its identifier the declaration's; the bot records ADR-0179 renamed, which share its identifier space (its token exchange built, garam-server's `platform/internal/bot/bot.go`; the bot records moved here by migration 000100, ADR-0203) | `grn:acme/iam/bot/decl-0a1b2c3d4e5f6071` |
| `iam` | `policy` | stored policy document | `grn:acme/iam/policy/a1b2c3d4` |
| `iam` | `document` | a document of an organization; `grn:root/iam/document/<id>` names the copy of a personal page its owner shared, by the ID the server gave the copy, which its owner and those it is shared with alone read: the policy service is not asked of it, no list of an organization's documents holds it and no task links it (planned) | `grn:acme/iam/document/doc-0a1b2c3d` |
| `iam` | `task` | a task of garam's, which is no document; no decision names one and no task is told to the policy service (declared, [ADR-0475](./adr/0475-a-task-its-questions-and-the-inbox-are-garams-own-cowork-is-the-first-service-over-them-and-a-task-holds-a-page-by-a-link-alone.md)) | `grn:acme/iam/task/a1b2c3d4` |
| `codehub` | `repo` | a repository codehub stores, owned by an organization, or by a project as `project/<id>/repo/<id>` once that step is taken (ADR-0141, ADR-0149; declared by the `Codehub` manifest) | `grn:acme/codehub/repo/4821` |

The table holds exactly the types the catalogue declares, so a type
is added here when a manifest declares one. Types the documents name
but no manifest declares keep their status here: `cluster` is
retired — a connected cluster's record is an `instance` of the
connector app (ADR-0192, #2081) — and so is `supervisor`, which ran
one bot on a standalone host until garam kept none
([ADR-0337](./adr/0337-garam-keeps-no-standalone-hosts-supervisor-and-its-approvals-and-routes-go-with-no-alias.md));
the manifests dropped it with #3081, so a stored
`iam/supervisor` name is refused as undeclared. `tool`,
`model-provider` and `workspace` are planned under `iam` (ADR-0189,
ADR-0180).
The owner of `doc` and `secret` is not decided (both
planned; a `secret` is a reference to a value an external store holds,
never the value, ADR-0036), so any service name written for them is
illustrative.

**Built, and not built.**
[ADR-0143](./adr/0143-a-service-is-declared-by-one-manifest-that-is-its-cedar-schema-and-garam-serves-what-the-manifests-say.md)
makes a service's Cedar schema file its manifest, and a type's GRN
type its `@grn` annotation there. Built: `policy/schema/iam.cedarschema`
and `codehub.cedarschema` are the manifests, and the catalogue in
`lib/grn` is `catalogue_gen.go`, written by garam-server's `make -C policy gen` from
them with each type's qualified entity type, its parents and each
action with the types it applies to, and held to them by `make -C
policy check-gen`. A type is therefore added in a manifest, and this
table describes what they declare. `codehub.cedarschema` declares
`repo` (#1815), so `lib/grn` accepts a name of `codehub`, and its id
is codehub's immutable one. A caller of the policy service's HTTP
binding may send the type `grn` and have this table's entity type read
from the id.
Built (#1788): `GET /v1/registry` answers the services with their types
and actions, and `GET /v1/registry/grn?grn=<name>` answers a name's
service, type, entity type, parent, locator and the actions that apply
to its type, both from the catalogue alone and reading no entity.

## identifier

Lowercase letters, digits, `-`. Length ≤ 64. Slug over UUID. Never
expose a transient ID where a stable one is expected.

An identifier is immutable and is not reused after its resource is
deleted, so a name another service or an audit record stored never
resolves to a different resource than it did. What enforces that rule
is not yet decided.

One prefix is reserved. A `user` identifier beginning `local-` names an
account garam minted from a username and a password, and no sign-in
provider's subject may claim one: a provider that asserts such a
subject is refused rather than handed the account it names
([ADR-0041](./adr/0041-a-password-is-garams-own-credential-verified-by-argon2id.md)).
The prefix is what keeps the two kinds of account in disjoint spaces,
so neither can ever resolve to the other's row.

Decided, not built: a new account's identifier is drawn at random and
neither a username nor a provider's subject is in it, so an account made
again after a deletion is another identifier. Accounts made before keep
theirs, and `local-` marks those alone
([ADR-0421](./adr/0421-a-mailed-code-proves-an-address-and-then-sets-a-password-which-makes-and-recovers-an-email-account-and-an-accounts-identifier-is-drawn-and-never-derived.md)).

The same character rule binds every segment before `#`, the service
and the `type` segments included. Everything before `#` is at most 512
characters: the platform keys `text` columns by a GRN and a table by
two, and a PostgreSQL btree entry is bounded near 2.7 kB at the
default page size (ADR-0142 item 4 holds the reasoning and says what
was not measured). A segment that can hold a `/` or a colon would
re-associate the rest of the name on the way back in, so the
character rule is what keeps a GRN meaning one thing; the catalogue
constrains which types exist.

## Locator

`#<locator>` names a place inside a resource that the owning service
reads, such as a ref and a file path in a repository. It is not an
entity: it is never fed to the policy service and never an entity
identifier there, and two names equal before `#` are one entity. A
policy reaches it as a context value. Escaping is RFC 3986's: a `#`
inside a locator is `%23`. No platform table keys on a locator, and
none is bounded here.

`lib/grn/grn.go` parses and renders a locator and nothing else reads
one yet. codehub sends a path as the context key `path` and no
locator (ADR-0149), so a repository's GRN carries none.

## Earlier names

ADR-0001's form had five colon-separated segments, with `project`
`default` when the resource was organization-level. No code writes or
accepts it. A stored row that still holds one keeps its text: no
migration rewrites one, and the stores, the policy service and the
evaluator refuse to parse it. The earlier names read in the new
grammar as follows.

| Earlier | Decided |
|---------|---------|
| `grn:<org>:default:<type>:<id>` | `grn:<org>/<service>/<type>/<id>` |
| `grn:<org>:<project>:<type>:<id>` | `grn:<org>/<service>/project/<project>/<type>/<id>` |
| `grn:root:default:org:<slug>` | `grn:root/iam/org/<slug>` |

The `agent` type is renamed `bot`
([ADR-0203](./adr/0203-the-agent-to-bot-rename-rewrites-stored-grns-and-keeps-old-names-only-where-another-repository-reads-them.md)):
platform migration 000100 and policy migration 000005 rewrite every
stored `iam/agent` name to `iam/bot`, and the old name is refused
after them. No manifest declares the type, so neither the platform nor
the policy service reads one.

## Decided

Each item names the ADR that decides it.

- **The per-service manifest and the served registry of types** are
  built: a service's Cedar schema file is its manifest, the catalogue
  in `lib/grn` is generated from them, and `GET /v1/registry` serves
  both (ADR-0143, #1788).
- **How an action's name reads once types belong to services:**
  `<service>:<type>.<verb>` (ADR-0145, which replaced ADR-0143's
  hyphen), so an action's name does change.
- **The policy service's caller name and the feed's `sub`** stay
  `platform`: the caller list is closed, and `platform` alone until
  cowork calls (ADR-0140).
- **A Cedar entity identifier is the whole name before `#`**
  (ADR-0143, on ADR-0142's settled identifier), which answers the
  derivation from a nested name ADR-0142 left open.

## Open questions

- A service an organization defines, and a served registry of locator
  shapes (left open by ADR-0143).
- Whether an organization is better named inside itself than by
  `root` (ADR-0142).
- The context key a locator arrives under (ADR-0142); codehub's
  `path` is settled (ADR-0149).
- How a `*` in a policy pattern treats `/` and `#` (ADR-0142 leaves
  both open; an organization's scope is written `grn:<org>/*`, and
  ADR-0145 names `/` only as a premise of its reasoning).
- Which service owns `doc` and `secret` (ADR-0142).
- What keeps an identifier from being reused (ADR-0142).
- Whether the caller name `platform` follows the service name `iam`
  (left open by ADR-0142 item 2, restated by ADR-0143).
