# Architecture

Current architecture of the system and the decisions behind it. This
file is the index; workers read it before touching code, the PM keeps it
honest.

The system here is garam, what runs on a user's side
([ADR-0334](./adr/0334-garam-is-the-public-repository-of-what-runs-on-a-users-side-and-garam-server-takes-it-by-version.md)).
The server, its console and its deployment are the private repository
garamsh/garam-server, whose own `docs/architecture/` describes them;
the documents here describe garam-server only as far as a unit here
relies on it through `api/`.

## Structure

- **Responsibility documents** (one `.md` per domain or concern, e.g.
  `memory.md`, `gateway.md`) — the single source of truth for how the
  system is shaped *now*. To know the current state, read only these:
  what one of them does not hold itself, rule 1 requires it to route to.
- **`adr/`** — the record of individual decisions: direction taken,
  context, rejected alternatives. It also holds the decisions taken
  before ADR-0334 that bind garam-server alone; §Index marks each of
  them `server-side`, and garam-server's copy of the record is where
  such a decision is current.
- **This file** — the index, and not one of those documents: §Index
  names every file that is one, and the current state stated here is
  this repository's own rather than the system's — where its checks run
  (§Operation) and what its record has no detection for
  (§What nothing detects).

## Rules

1. **Responsibility document skeleton**: current decisions
   (consolidated) / rationale summary with links to the relevant ADRs /
   open questions. Do not copy ADR content — synthesize the present
   state. **Current state a working artifact carries and enforces stays
   in that artifact, and the document that owns the concern routes to
   it** — naming the artifact, the section of it, and what that section
   is authoritative for. That route is what lets §Structure promise the
   current state to a reader of these documents alone: either the state
   is in these documents, or the route to it is. A boundary saying only
   what a document will not restate is not one, because a reader meets
   the refusal and learns neither that the state exists nor where to
   reach it — which is how the chart version rule came to sit in no
   responsibility document at all
   ([ADR-0058](./adr/0058-a-responsibility-document-routes-to-the-artifact-that-enforces-a-rule.md)).
   [api-surface.md](./api-surface.md) routes that way to `api/` for
   every operation garam-server serves.
2. **ADRs are append-only.** Once merged, the body is frozen.
   Exceptions: updating the status field (`accepted` → `superseded by
   ADR-XXXX`), fixing typos or broken links, and appending a dated entry
   under `## Errata` when a decision stands but a fact supporting it was
   wrong — the erratum names what falsified the fact, or where the fact
   was wrong when written, what it was wrong about, and the original
   text stays intact. A changed decision means a new ADR that supersedes
   the old one — never an edit.
3. **Decisions land in pairs.** A PR that adds or supersedes an ADR
   must update the affected responsibility documents in the same PR. A
   PR with only one of the two is rejected — the final state lives
   outside the ADR, in the document a reader of the present state
   opens. **Where the decision is a rule of this index, that document
   is this index**
   ([ADR-0062](./adr/0062-an-adr-deciding-a-rule-of-the-index-pairs-with-the-index.md)).
   The rules this index carries are written in it and in no
   responsibility document, so such an ADR affects none and still lands
   its final state in the same PR, in the rule it changes: the pairing
   is performed against the index rather than waived, which is what
   holds this apart from the exemption below. ADR-0060 and ADR-0061
   each landed in rule 4 that way. An ADR whose decision is anything
   else is outside this line and owes the responsibility documents it
   affects.
   **One ADR pairs with nothing: the one that confirms a decision
   already in the record.** It settles which reading of an existing ADR
   was right, leaves that ADR `accepted` with its decision standing
   unqualified, and moves no current state — so nothing a
   responsibility document says becomes wrong or incomplete when it
   merges, and there is no affected document to update. For that ADR
   the final state stays where the confirmed decision already put it,
   which is why this is an exemption from the pairing and not from rule
   1. An author tells the two apart before writing a line, and an ADR
   that supersedes, or that decides anything the record did not already
   hold, is not this case whatever it says about itself.
   [ADR-0057](./adr/0057-a-template-edit-moves-the-chart-version-and-a-reviewer-is-what-checks-it.md)
   is one, confirming
   [ADR-0042](./adr/0042-a-chart-is-the-description-of-a-garam-deployment.md)'s
   version rule; both are server-side now, and the chart that carries
   the rule is garam-server's.
   **A pairing that arrives in a later pull request is a breach, and
   the pull request that performs it is where the breach is
   recorded.** By the time anyone can see the pairing did not come,
   the ADR's own pull request is merged and rejecting it reaches
   nothing; the later one is what a reviewer still holds, and it names
   the ADR it is pairing and the commit that added it. That puts both
   ends of the window in the record. Without it a late pairing and a
   performed one are the same diff. It is a breach and not a bound,
   because what decides how long a window stays open follows the ADR's
   merge, so a permission conditioned on the follow-up admits a long
   window on the terms that admit a short one
   ([ADR-0063](./adr/0063-a-late-pairing-is-a-breach-and-the-pull-request-that-performs-it-records-the-window.md)
   records the four late pairings that show it).
4. Keep this index current: every responsibility document and every ADR
   is listed here. `structures/` is not — bootstrap deletes it, and an
   entry for a file that is about to go leaves the index wrong. An ADR
   covers a decision about garam itself — what the system is, how it is
   partitioned, what it serves, and what this repository publishes —
   which is the ground the responsibility documents beside this index
   describe. A rule in `docs/convention/` is not on that ground and
   earns no ADR however much it binds: those files govern how the
   project writes code, tests, commits and documents, whatever system
   they are written for. That line divides which changes this track
   records, not which rule governs where a convention file and a
   structural rule reach one case — rule 8 decides that. A settled
   choice that changes nothing on the ground this track covers does not
   earn one either. A change to `docs/architecture/` itself is on
   neither ground: these rules, and the shape they give the documents
   under them, govern how the record is written rather than what the
   system is. Such a change decides what counts as a defect, and earns
   an ADR, unless both arms hold — no passage that had passed review is
   in violation after it, and the record it writes down was undivided,
   every case in it already sorted the way the change sorts it. Either
   arm alone can be passed by drafting, which is why both are asked
   ([ADR-0060](./adr/0060-a-rule-change-under-docs-architecture-owes-an-adr-unless-the-record-was-undivided.md)).
   #946 rewrote this rule and rule 3, put no passage in violation and
   sorted 40 of 40 the way the history already had, so it earned none.
   #953 put
   garam-server's `deployment-contract.md` §What it is in
   violation until the same pull request repaired it, and
   [ADR-0058](./adr/0058-a-responsibility-document-routes-to-the-artifact-that-enforces-a-rule.md)
   was owed. This paragraph earned ADR-0060 on the second arm alone: it
   puts no passage in violation, and #946 and #953 had answered its
   question opposite ways with both merged. Where a rule was first
   decided is no part of this test: what binds a contributor here is
   this project taking a rule in, so an adoption is read by the same two
   arms as any other change — and the ADR one owes records the taking
   in, routing to the template commit rather than restating the rule.
   The test binds only what is written after it
   ([ADR-0061](./adr/0061-adopting-a-rule-the-template-decided-is-a-decision-taken-here.md)
   records the adoptions that divided the record).
5. **Every domain or concern has a responsibility document.** The PR
   that introduces one adds its document; the PR that removes one
   deletes it. A system with no code yet has no more than `structure.md`
   (rule 6), and that is the correct state.
6. **Structural rules live in `structure.md`.** The shape chosen at
   bootstrap imposes rules — what the unit is, what may reference what,
   when a new one is earned — and they belong in the responsibility
   document for that concern, where a reviewer cites one by line and a
   correction is an ordinary edit. Not the ADR: rule 2 freezes that
   body, so superseding the choice of shape would be the price of fixing
   a rule's wording.
7. **A point the structural rules leave to the project is settled in an
   ADR** — the one recording the shape where the question is met at
   bootstrap, a later one where it is met later. Which side is taken
   decides what counts as a defect, so it is a decision under rule 4,
   and the ADR still holds the record after bootstrap. Nothing obliges a
   project to settle a question it has not met: until then the point
   waits under `structure.md`'s open questions, where it binds nothing,
   and moves into that document's current decisions when the project
   takes a side.
8. **Structural rules yield only to what a framework imposes.** Where
   `structure.md` and a convention file decide the same case
   differently, `structure.md` governs, unless the stack-specific file
   that applies decides it as its framework imposes it — the alternative
   fails to build or run, so the project cannot restate it. A stack
   file's spelling of a structural rule is not that: the rule it spells
   is `structure.md`'s. The shape chosen at bootstrap is this project's
   own refinement of what a stack-neutral file states for every project.
   A project with no `structure.md` meets no such conflict, and this
   rule asks nothing of it.
9. **A responsibility document says a mechanism is unbuilt before it
   describes it.** A section describing a mechanism nothing implements,
   or one built in part, opens with that fact; underneath the
   description it reaches a reader who has already believed the
   mechanism is there.
   [adapter.md](./adapter.md) §Readiness and §Subscriptions open that
   way. A document with no `##` heading is one
   section: the fact opens its body, below the line naming what the
   document governs, as garam-server's `messaging.md` does. An ADR is
   outside this: a decision is unbuilt when it is taken, and rule 2
   freezes the body afterwards.
10. **An ADR carries the four sections of
    [adr/0000-template.md](./adr/0000-template.md) as `##` headings,**
    spelled as the template spells them: `## Context`, `## Decision`,
    `## Consequences` and `## Signs the decision was wrong`. Further
    sections are allowed. This binds an ADR a pull request adds after
    the rule merged; one merged before it keeps the form it was written
    in, since adding a section is none of rule 2's exceptions
    ([ADR-0110](./adr/0110-a-new-adr-carries-the-four-sections-of-the-adr-template-as-headings.md)).
    A reviewer reads it with
    `rg -c '^## (Context|Decision|Consequences|Signs the decision was wrong)$'`
    on the added file, which gives 4.

## What nothing detects

Rule 1 requires a responsibility document's current decisions to be
consolidated and synthesized. A decision restated at many sites in one
document is neither, and rule 1 has said so since
981c5371a05447f378cf71375ff1e792495afa69, which predates every pull
request named below. Nothing detects a document that has accumulated
those sites, and nothing detects one of them being left behind when the
decision changes. The requirement is stated; the detection is what is
absent.

Rule 3 is not that detection, and it is not what let the sites
accumulate. It pairs an ADR with the responsibility documents it
affects, and its unit is the file: it is satisfied once the affected
document is in the pull request. Of the four cases #558's investigation
read, rule 3 reached one and was breached there: #393 added ADR-0035 and
paired garam-server's `domains.md` without opening
[overview.md](./overview.md). In the other three it did what it says —
the affected document was opened and moved, or no ADR landed for it to
trigger on. What stayed stale in those three was a further site of a
claim the document was already carrying at several, which is rule 1's
ground and not rule 3's.

An author who has moved one site cannot find the rest by searching for
the decision they just made, and that is a fact about the sites rather
than about the search. The ones left behind are the ones that do not
name the new decision, so the search returns precisely the set that
already moved.
`git show 4b1bef1f31a12bd32f092be355e0165c6e561fb3:docs/architecture/overview.md | grep -oiE '0035|consent'`
returns nothing — 4b1bef1f31a12bd32f092be355e0165c6e561fb3 is the
revision before #556 corrected that document — while
`grep -oE 'ADR-[0-9]{4}'` over the same input returns 76: the search
ran, over a file citing ADRs throughout, and the stale statement of the
cross-organization refusal named neither the number nor the decision's
word.

Searching for the superseded decision instead is a genuine improvement
over searching for the new one, and it is still a search. Two careful
searches of `docs/architecture/overview.md` at
7dd0682f05a449596bcc9fa49363ead04d7a7e81 for the removed
development-only sign-in provider disagreed in opposite directions
inside one count: one missed line 268, which reads `dev-only local`, and
one counted line 106, an §In scope bullet about org structure that may
not carry the claim at all. Between those two searches over that
document the unit being counted was not fixed; that is what the
disagreement shows, and it is not evidence that no unit could be fixed.
What holds either way is rule 1's ground: a document that does not
accumulate the sites has nothing to enumerate.

No pipeline stands behind this either: no check of this repository's
`make ci` reads `docs/`, so no run of it passes or fails on anything
this section describes. What this repository's
workflows do run is §Operation.

[api-surface.md](./api-surface.md) §What nothing checks records the same
shape for a different artifact, the prose inside the two API
specifications. That half is stated there and not here.

## Operation

What this repository runs against itself. `docs/convention/ci.md`
decides how a check is named and secured; this section records where one
runs.

Every job in this repository's workflows runs on GitHub-hosted
`ubuntu-24.04`, and none runs on aurora's runners
([ADR-0112](./adr/0112-promotions-run-on-github-hosted-runners-and-no-ci-job-moves-to-aurora.md)).
A pull request into `dev` is verified by the PM's local run, and a
promotion by those workflows, whose run is its verdict. The server's
images, its chart and its stack are garam-server's, and so are the
workflows that build and test them (ADR-0334).

- `.github/workflows/ci.yml` and `.github/workflows/bot-ci.yml` trigger
  on `pull_request` into `main`, `dev` or a `goal/**` branch, on
  `merge_group`, the run of `dev`'s merge queue, on a push to `dev`,
  every six hours on `dev`, and by hand. `.github/workflows/cache.yml`
  triggers on a push to `dev`, and on a pull request into `dev` that
  changes the caching itself. `.github/workflows/release.yml` triggers
  on a `v*` tag
  (ADR-0039); `bot-release.yml` on a `bot/v*` tag and
  `operator-release.yml` on a `bot/operator/v*` tag, and each of the
  three first stops unless `ci.yml` and `bot-ci.yml` have each run every
  job on the tagged commit and passed it, in `dev`'s merge queue, on
  `dev` or by hand (`tooling/ci/passed.mjs`).
  `operator-checks.yml` runs only when `bot-ci.yml` calls it;
  `operator-connector-e2e.yml`, the connector chart's end-to-end run,
  when `bot-ci.yml` calls it or by hand. `dev` is the default branch,
  and every pull request but the promotion pull request targets it
  (`docs/convention/git.md` §Promotion).
- **A pull request runs every fast gate, the merge queue the slow checks
  it reaches, `dev` the whole set, and one check per workflow reports
  each (#1661).** `ci.yml`'s `changes` job
  runs `make affected` against the pull request's base, which prints the
  jobs and the slow checks with their reasons
  (`tooling/ci/affected.sh`, over the table `tooling/ci/modules`). One
  `ci (…)` job runs garam-desktop's gate, one the screens'
  (`lib/design`, `garam-desktop/frontend`) and one every other module's,
  whose gates are shorter than a job's setup. A change of documents or
  `bot/` alone runs none. Where the slow checks do not run, a Go test
  takes its result from the cache where its package did not change; a
  module whose tests read a file outside it runs them every time
  (`tooling/make/go.mk`,
  [ADR-0466](./adr/0466-a-pull-request-runs-every-fast-gate-and-only-the-slow-checks-are-chosen-by-path.md)).
  `bot-ci.yml` selects by path, from the same script. The slow jobs wait
  for the merge queue: `packages` (`make packages-check`),
  `engines-privileged`, `desktop-macos`, `mobile-android` and
  `mobile-ios`, the operator's kind suite and the connector's. The queue
  runs those a change reaches on the squashed commit `dev` then moves to,
  and every job where the change is to the pipeline, a root build file, a
  lock or a path the script does not know (`reaches_everything`); the
  `full-ci` label runs them on the pull request too. The push that
  follows looks the queue's pass up and runs nothing. The whole set runs
  on `dev` every six hours where it moved since the last such run, on a
  push no queue read, on a run by hand and on a promotion into `main`.
  `ci-ok` and `bot-ok`
  need their workflow's jobs and fail when one failed, was cancelled, or
  was skipped while selected. A draft runs none of these jobs, or
  `cache.yml`'s, `ci-ok` and `bot-ok` included, and marking it ready for
  review runs the checks on the same head. Each gate's name is an
  expression over the event, which a skipped job leaves unevaluated, so
  no `ci-ok` or `bot-ok` check is on a head before a run has read it.
  The queue is a ruleset on `dev` that requires both, a repository
  setting and so the account owner's
  ([ADR-0392](./adr/0392-a-pull-request-skips-packaging-only-for-documents-and-tests-and-the-pipelines-caches-are-saved-on-dev-alone.md)).
  - **Caches are saved on `dev` and restored elsewhere (ADR-0392).**
  `.github/workflows/cache.yml` runs on a push to `dev` and saves the Go
  caches that `ci.yml` and `bot-ci.yml` restore, and fills the one
  `ci.yml` restores from an empty runner, so it holds what one build of
  `dev` leaves. It also saves what Gradle downloads for the phone app's
  Android builds, which `mobile-android` restores and the signing
  workflow does not. Where a server still refuses such a download with
  429 or 403, the build waits and runs again, and no other failure does
  (`tooling/ci/retry-refused.sh`). No pnpm store is cached: restoring it took as long as
  installing without it. `tooling/ci/cache-key.sh` names their folders
  and keys, and the run on `dev` leaves only the newest of each, the one
  a restore takes (`tooling/ci/cache-prune.sh`). The split between the runs is
  [ADR-0495](./adr/0495-the-merge-queue-runs-every-slow-check-a-change-reaches-and-dev-runs-the-whole-set-every-six-hours.md).
- **A superseded pull request run is cancelled; a `dev` run and a
  release run are not.** `ci.yml` and `bot-ci.yml` each declare a
  concurrency group keyed on `github.workflow` and the pull request's
  number, or on the event and the ref, so that a push does not replace
  the six-hourly run that waits. On a pull request it cancels in
  progress, so a push that replaces a head stops the run reading the old
  one, and so does
  closing or merging the pull request (`ci-closed.yml`,
  `bot-ci-closed.yml`), whose run takes no runner. On `dev` the run in
  progress finishes and the newest of those waiting replaces the rest,
  so merges close together share a run. `release.yml` declares none, and the absence is
  what enforces it: a group cancels a pending run of that group when a
  newer one queues behind it, whichever way `cancel-in-progress` is
  set, so a group there could leave a release tag publishing nothing
  at all, and a run cancelled mid-publish leaves the version
  half-published with the next version as the only repair (ADR-0039
  §Consequences).
- **The package-install tests pull their base images from
  `mirror.gcr.io`.** `packages` runs
  `test-package-arch` and `test-packages` (ADR-0217), installing the
  built packages in unprivileged Arch, Debian and Fedora containers
  whose images — Docker's official `archlinux:base`,
  `debian:trixie-slim` and `fedora:44`, by the digests Docker Hub has —
  are defined once in `tooling/make/test-images.mk` and pulled from
  Google's mirror: Docker Hub refused anonymous pulls past a
  per-address limit (#1337), and ECR Public caps anonymous callers at a
  monthly data limit hosted runners share (#1532).
- **No run here reaches a deployment.** `release.yml` publishes the
  `garam` package to the release storage on a `v*` tag and writes the
  release's notes to its run's summary and its `release-notes`
  artifact, creating no GitHub release, and no other workflow of this
  repository publishes anything garam-server deploys. What a running garam-server serves is
  fixed by the version of `api/` it takes and the image its deployment
  set, which are garam-server's record rather than this repository's.
- **The run after the merge is the one that reads what landed.** A push
  to `main` starts nothing: a promotion moves `main` to a commit of
  `dev`. A failure of `dev`'s run is the PM's to watch, and is fixed or
  reverted before new work on what it broke (`docs/convention/ci.md`
  §What runs before and after a merge).
- **The run on `dev` reads that gap; before the merge, the role that
  merges does.** An ordinary pull request merges with no conflict and
  green checks, and `dev`'s run reads it with what moved since. A change
  that passes every check before it merges is brought up to date first;
  that obligation is stated once, in `AGENTS.md` §Roles. The mechanical
  replacement is a required status check with *branches must be up to
  date*, which is a repository setting and so the account owner's, and
  would hold ordinary changes to it too.

## Index

Responsibility documents:

- [structure.md](./structure.md) — the shape garam is partitioned into,
  what may reference what, and when a new boundary is earned
- [overview.md](./overview.md) — what garam is and is not, and the
  units it ships
- [operators.md](./operators.md) — what an organization records about an
  operator and what it authenticates with
- [clusters.md](./clusters.md) — a connected cluster, an instance of
  the connector app whose connector authenticates as it, and the wire
  it speaks
- [bots.md](./bots.md) — the bot domain: the declarations an
  organization places on an instance, what the instance reports back
  and the tokens its connector exchanges for the bots placed on it
- [apps.md](./apps.md) — how every system that connects to garam is
  registered, reviewed, installed in an organization and
  authenticated, and what each app's settings decide; built in part
- [bot-records.md](./bot-records.md) — a bot record an operator
  holds: its assignment, execution, enrollment and
  tokens, provisioned outside garam
- [machine-identity.md](./machine-identity.md) — who is calling on the
  listener a machine identity authenticates on, what a bot
  presents to the browser-facing one, and how a first-party service
  acts in an organization
- [grn-model.md](./grn-model.md) — the GRN resource naming model, the
  format's single reference
- [api-surface.md](./api-surface.md) — the listeners garam serves on,
  what admits a caller to each, and what each one's specification is
  authoritative for
- [adapter.md](./adapter.md) — what an adapter between garam's message
  API and a bot runtime must do, and what it rests on
- [cli.md](./cli.md) — the one client CLI, the `garam` binary
  `garam-cli/` builds: how a person signs one in, how a bot runs
  it, what it keeps between runs, and what it calls
- [ai-gateway.md](./ai-gateway.md) — how a bot reaches AI models:
  through the egress gateway's LLM listener, with no model gateway of
  garam's own, `ai.garam.sh` retired, and what garam does about models
- [workspace.md](./workspace.md) — the workspace a bot runs in,
  its size, the declaration paths,
  and how a workspace reaches models; not yet built
- [ui-words.md](./ui-words.md) — the words the desktop and the console
  show for what the code calls by other names; built in part
- [desktop-app.md](./desktop-app.md) — the Linux desktop app: its two
  paths to the PC's daemon and to garam's public API, what it must not
  hold, the releases it requires and its packages; the PC's place,
  the account path, the PC's registration and the packages are built
- [desktop-hub.md](./desktop-hub.md) — the desktop app's local hub:
  participants, a bot's creation, chat, mail and the permission check,
  products, connectors, automations, documents and the organizations
  of the signed-in account; not yet built
- [desktop-update.md](./desktop-update.md) — how an installed garam
  moves to a newer version while its bots go on working: each bot's
  runner, the versions on disk and their launcher, what is checked, and
  how a version that does not start is undone
- [screen-targets.md](./screen-targets.md) — how a bot works a
  browser, a phone or a desktop through the `screen` tools, who
  watches, takes over and stops it, and what each placement needs;
  not yet built
- [shared-screens.md](./shared-screens.md) — the screens the desktop
  and the web console both draw: one drawing in `lib/design`, a port and
  words from each app, and which screens are shared; built in part
- [remote-devices.md](./remote-devices.md) — how an owner talks with
  the bots of their PC from another PC, a phone and a browser: the devices, what
  they seal for each other and what garam carries; not yet built
- [mobile-app.md](./mobile-app.md) — the app for iPhone and Android in
  `garam-mobile/`: how it is built, checked and kept free of made-up
  data; built in part
- [mobile-cryptography.md](./mobile-cryptography.md) — every use of
  cryptography in the app for iPhone and Android: what for, which scheme
  and key, whose implementation

ADRs:

- [0001](./adr/0001-grn-segments.md) — GRN segments identify owning
  resources; the five-segment format and the `default` project segment
  are superseded by 0142
- [0002](./adr/0002-iam-style-policy-model.md) — IAM-style policy
  documents, native evaluator; server-side
- [0003](./adr/0003-single-cli-topology.md) — single cobra CLI,
  independent api/authz packages; server-side
- [0004](./adr/0004-openapi-first-api.md) — OpenAPI spec as source of
  truth
- [0005](./adr/0005-server-side-sessions.md) — server-side sessions;
  server-side
- [0006](./adr/0006-invitation-tokens.md) — invitation tokens;
  server-side
- [0007](./adr/0007-hybrid-statement-collection.md) — hybrid statement
  collection; server-side
- [0008](./adr/0008-identity-based-policy-attachments.md) —
  identity-based policy attachments; server-side
- [0009](./adr/0009-web-frontend.md) — Next.js web frontend in
  garam-server's `platform-web/`; server-side
- [0010](./adr/0010-dev-auth-provider.md) — development-only sign-in
  provider behind GARAM_DEV_AUTH; superseded by 0044; server-side
- [0011](./adr/0011-console-shell.md) — console sidebar shell over org
  sections; server-side
- [0012](./adr/0012-agent-operator-model.md) — bots provisioned by
  operators garam never dials
- [0013](./adr/0013-agent-messaging.md) — bot messaging through a
  garam API an adapter polls; its per-organization authority issuing
  the adapter's certificates is superseded by 0100; server-side
- [0014](./adr/0014-agent-authentication.md) — bots authenticate with
  mTLS on a listener of their own; a bot's revocation by lifetime is
  superseded by 0078, and the client certificate, its authority and
  revocation by lifetime by 0100
- [0015](./adr/0015-operator-identity.md) — operators authenticate as
  bots do; key material travels as files; mTLS for operators, the
  out-of-band first certificate and the shared expiry are superseded by
  0100, and an operator obtaining a bot's certificate by 0118
- [0016](./adr/0016-ca-key-custody.md) — a certificate authority's key
  is sealed by a key the process holds; superseded by 0100 and 0118;
  server-side
- [0017](./adr/0017-machine-process.md) — machine identities are served
  by a process of their own; server-side
- [0018](./adr/0018-delivery-acknowledgement.md) — a message is
  completed by the turn-end event that names it; its in-memory pairing
  is superseded by 0079
- [0019](./adr/0019-machine-openapi-spec.md) — the machine listener
  carries an OpenAPI specification of its own; superseded in part by
  0186 for paths under `/cluster-connection/v1alpha1/`
- [0020](./adr/0020-published-artifacts.md) — garam publishes images and
  a contract, not manifests; superseded by 0042; server-side
- [0021](./adr/0021-liveness-and-readiness.md) — liveness and readiness
  answer on a port that carries no credential
- [0022](./adr/0022-watching-an-agent.md) — a bot is watched only
  while someone is watching
- [0023](./adr/0023-web-probes.md) — the web app answers the same two
  probes as the rest; server-side
- [0024](./adr/0024-policy-decides-what-an-agent-sends.md) — a policy
  decides what a bot may send; the refusal of another organization's
  recipient before the engine is superseded by 0147
- [0025](./adr/0025-engine-scope-is-a-caller-obligation.md) — an
  unattached policy's org scope is the caller's to hold
- [0026](./adr/0026-the-console-defines-an-agent.md) — the console
  defines a bot and an operator reads that definition; the runtime
  values are superseded by 0077, the define route by 0090, and the
  definition garam holds by 0118
- [0027](./adr/0027-a-watch-crosses-processes-through-postgres.md) — a
  watch crosses between processes through Postgres; server-side
- [0028](./adr/0028-oauth-state-is-a-server-side-record.md) — a login's
  state is a server-side record the callback spends
- [0029](./adr/0029-readiness-reports-what-a-replica-cannot-serve-without.md)
  — readiness reports what a replica cannot serve without, so not the
  policy listener
- [0030](./adr/0030-the-login-write-rate-is-bounded-at-the-store.md) —
  the login write rate is bounded at the store
- [0031](./adr/0031-detaching-an-active-policys-last-attachment-is-refused.md)
  — detaching an active policy's last attachment is refused; archiving
  as its remedy is superseded by 0117
- [0032](./adr/0032-garam-ships-the-command-that-mints-an-operators-first-certificate.md)
  — garam ships the command that mints an operator's first certificate;
  superseded by 0100 and 0118
- [0033](./adr/0033-an-operator-claims-the-agent-a-definition-mints.md)
  — an operator claims the bot a definition mints; superseded by
  0077 as the controller's source and as how a managed bot is
  created, by 0100 as what admits it to a certificate route, and by
  0118 in what was left of the definition read and the claim
- [0034](./adr/0034-a-delivered-message-keeps-its-key-and-drops-its-body.md)
  — a delivered message keeps its key and drops its body
- [0035](./adr/0035-a-cross-organization-message-needs-both-organizations-consent.md)
  — a cross-organization message needs both organizations' consent;
  the send-path precondition is superseded by 0147
- [0036](./adr/0036-a-secret-in-garam-is-a-reference-not-a-value.md) — a
  secret in garam is a reference, not a value; narrowed for the
  desktop's environment-variable use by 0227, which 0324 removes
- [0037](./adr/0037-the-machine-listener-presents-a-per-organization-certificate.md)
  — the machine listener presents a per-organization certificate
  (superseded by 0040)
- [0038](./adr/0038-the-engine-learns-a-subjects-memberships-and-enforces-its-own-scope.md)
  — the engine learns a subject's memberships and enforces its own scope
- [0039](./adr/0039-a-version-tag-publishes-both-images-to-the-accounts-registry.md)
  — a version tag publishes both images to the account's registry;
  superseded in part by 0071, which lets a person push a development
  build, by 0092 for non-release artifacts, whose test-image registry
  and publishing 0093 supersedes in turn, and by 0134 on the repository
  names and on two images being all a release publishes, by 0150 on
  a published web image being bound to one API URL, and by 0157 on a
  release being a `vX.Y.Z` tag until launch
- [0040](./adr/0040-a-pinned-garam-server-certificate-that-rotates-without-a-restart.md)
  — the machine listener presents a pinned garam server certificate, and
  certificates rotate without a restart; its client certificates, the
  issuing authority in the answer and the bot's self-renewal are
  superseded by 0100
- [0041](./adr/0041-a-password-is-garams-own-credential-verified-by-argon2id.md)
  — a password is garam's own credential, verified by Argon2id and
  minted by an invitation; superseded in part by 0421; server-side
- [0042](./adr/0042-a-chart-is-the-description-of-a-garam-deployment.md)
  — a chart at garam-server's `deploy/charts/garam/` describes the
  deployment, superseding ADR-0020; its "nothing publishes the chart"
  and pinning by git ref are superseded in part by 0181; server-side
- [0043](./adr/0043-a-workloads-account-is-named-by-a-value-and-the-chart-creates-none-by-default.md)
  — a workload's account is named by a value the deployment sets, and
  the chart creates none by default; server-side
- [0044](./adr/0044-the-development-only-sign-in-provider-is-removed.md)
  — the development-only sign-in provider is removed, superseding
  ADR-0010; server-side
- [0045](./adr/0045-an-organization-registers-an-operator.md) — an
  organization registers an operator, and a definition may name no
  other; that a registration issues no credential is superseded by
  0100, and a definition naming a registered operator by 0118
- [0046](./adr/0046-an-operator-renews-its-certificate-by-presenting-the-one-it-holds.md)
  — an operator renews its certificate by presenting the one it holds,
  and only the newest one renews; superseded by 0100 and 0118
- [0047](./adr/0047-a-domain-reaches-a-sibling-through-its-declared-surface.md)
  — garam is partitioned by domain, and a boundary reaches a sibling
  through the surface that sibling declares
- [0048](./adr/0048-garams-domains-are-named-by-subject-matter.md) —
  garam's domains are named by subject matter, and the Go package list
  is not the domain list
- [0049](./adr/0049-neither-published-specification-promises-anything-across-versions.md)
  — neither published specification promises anything across versions;
  superseded by 0079 for the interservice contracts once a release's
  window is tested
- [0050](./adr/0050-a-specification-states-its-listeners-5xx-once-and-declares-none-per-operation.md)
  — a specification states its listener's 5xx once and declares none per
  operation
- [0051](./adr/0051-an-aggregate-exposes-what-it-persists.md) — an
  aggregate exposes what it persists; its accessor and its answer for
  the three aggregates are superseded by ADR-0069, and its ruling that
  the `policies` field and column stay where they are still stands;
  server-side
- [0052](./adr/0052-a-concern-is-owned-by-the-boundary-whose-subject-matter-it-is.md)
  — a concern is owned by the boundary whose subject matter it is, not
  by the one it was extracted from
- [0053](./adr/0053-an-agent-and-its-operator-report-state-on-the-machine-listener.md)
  — an operator and a bot each report state on the machine listener,
  fenced by the assignment's epoch; the bot route is superseded in
  part by 0078, which fences it by the active generation too
- [0054](./adr/0054-the-concrete-types-rule-binds-every-boundary-not-only-a-domain.md)
  — the concrete-types rule binds every boundary, not only a domain
- [0055](./adr/0055-a-sender-reads-the-state-of-a-message-it-sent.md) —
  a sender reads the state of a message it sent, and garam announces
  nothing; server-side
- [0056](./adr/0056-a-published-web-image-is-bound-to-the-release-name-garam-and-make-ci-checks-the-binding.md)
  — a published web image reaches the api Service a release named
  `garam` renders, and `make ci` compares the two; superseded in full
  by 0150; server-side
- [0057](./adr/0057-a-template-edit-moves-the-chart-version-and-a-reviewer-is-what-checks-it.md)
  — a template edit that changes the render moves the chart version,
  confirming ADR-0042 rather than superseding it, and review is what
  holds it; server-side
- [0058](./adr/0058-a-responsibility-document-routes-to-the-artifact-that-enforces-a-rule.md)
  — a responsibility document routes to the artifact that enforces a
  rule, and a boundary that only refuses is not a route
- [0059](./adr/0059-the-two-specifications-prose-is-not-held-to-agree-and-each-defines-every-member-its-own-caller-meets.md)
  — the two specifications' prose is not held to agree, and each defines
  every member its own caller meets
- [0060](./adr/0060-a-rule-change-under-docs-architecture-owes-an-adr-unless-the-record-was-undivided.md)
  — a change to the rules under `docs/architecture/` earns an ADR unless
  it puts no passage in violation and the record it writes down was
  undivided
- [0061](./adr/0061-adopting-a-rule-the-template-decided-is-a-decision-taken-here.md)
  — adopting a rule the conventions template decided is a decision taken
  here, and the ADR records the adoption
- [0062](./adr/0062-an-adr-deciding-a-rule-of-the-index-pairs-with-the-index.md)
  — an ADR whose decision is a rule of this index pairs with the index,
  not with a responsibility document
- [0063](./adr/0063-a-late-pairing-is-a-breach-and-the-pull-request-that-performs-it-records-the-window.md)
  — a pairing that arrives in a later pull request is a breach,
  recorded on the pull request that performs it
- [0064](./adr/0064-an-operator-enrols-with-a-one-time-token-and-keeps-its-key-in-its-own-cluster.md)
  — an operator enrols with a one-time token, generates its own key pair
  in its own cluster, and garam signs a key it never holds; the token,
  the request, the route and the handshake identity are superseded by
  0100; what 0100 left of it is superseded by 0117
- [0065](./adr/0065-garam-states-what-deleting-an-organization-destroys-before-the-act.md)
  — garam answers what deleting an organization would destroy before
  the act, counting on the server and naming the certificate authority
  separately as the one thing that cannot be made again; server-side
- [0066](./adr/0066-no-aggregate-gains-an-exported-restore-path-to-satisfy-a-layout-rule.md)
  — no aggregate gains an exported restore path in order to satisfy a
  layout rule, so a domain's store stays beside its aggregate and
  ADR-0051's reserved question is answered on its own evidence or not
  at all; superseded by ADR-0069, which answered it on that evidence
- [0067](./adr/0067-a-member-mints-a-second-enrollment-token-where-the-operator-holds-no-certificate.md)
  — a member mints an operator another enrollment token where it holds
  no certificate, superseding ADR-0064's open item, and the refusal
  where it holds one is where that question stays open; superseded by
  0100, which answers it
- [0069](./adr/0069-the-aggregates-are-data-carriers-so-the-driver-leaves-the-domain-package.md)
  — the aggregates are data carriers, so the driver leaves the domain
  package: no method on one assigns a field, so the fields are exported,
  the accessors go, and the store moves to
  garam-server's `platform/internal/<domain>/postgres/` named for the
  technology it implements against. Supersedes ADR-0066 whole and
  ADR-0051 in part; garam-server's `platform/internal/user` is the pilot
  and the other nine domains follow in their own pull requests;
  server-side
- [0070](./adr/0070-an-organization-deletes-an-operator-and-the-record-it-withdraws-is-what-that-operator-authenticated-on.md)
  — an organization deletes an operator, and the record it withdraws is
  what that operator authenticated on: the machine listener reads the
  registration per connection through a seam of the trust root's shape,
  so deleting stops the operator with no revocation list, no responder
  and no stored serial. Supersedes ADR-0045's refusal of a delete route
  and, for an operator alone, ADR-0014's "revocation is by lifetime";
  a bot is answered without a read and its certificate is untouched;
  its per-connection read is superseded by 0100's per-request one, and
  the refusal while a definition names the operator by 0118
- [0071](./adr/0071-a-development-image-shares-the-release-repository-and-its-tag-says-it-is-not-a-release.md)
  — a development image shares the release repository, and its tag says
  it is not a release: one repository per image, a bare `X.Y.Z` for a
  release alone, a commit-derived or prerelease tag for a development
  build `make image-build` produces locally and pushes nowhere.
  Supersedes ADR-0039's "the only trigger that publishes" in part; its
  one repository per image was superseded by 0095 and is restored by
  0134, and its bare `X.Y.Z` for a release is superseded in part by
  0157
- [0072](./adr/0072-the-console-presents-a-group-as-a-team-with-a-page-of-its-own.md)
  — the console presents a group as a team with a page of its own:
  Teams and People replace Groups and Members in the console, a team
  list opens a page per team for its membership and settings, and the
  group's API, identity and authorization are unchanged; server-side
- [0073](./adr/0073-the-console-manages-policies-and-their-attachments-under-permissions.md)
  — the console manages policies and their attachments under
  Permissions: a Policies and an Attachments view over the existing
  policy operations, any stored version made the default, a stated and
  confirmed scope before a policy evaluates, and a subject's policies
  sorted by source with what was not read marked unchecked; its archive
  and "no delete" are superseded by 0117, and the console no longer
  manages attachments or creates old-engine documents (0169, #1975);
  server-side
- [0074](./adr/0074-an-operator-carries-a-name-and-description-and-the-console-gives-it-a-page-of-its-own.md)
  — an operator carries a name and description beside its GRN, changed
  on `iam:operator.update` and moving nothing it authenticates or enrols
  by; the console lists operators by name and opens a page per
  operator, with the identifier wherever a name alone could be
  ambiguous
- [0075](./adr/0075-an-agent-is-started-from-a-template-copied-once-and-carries-a-name-of-its-own.md)
  — a bot is started from a template copied once and carries a name
  of its own: templates are an organization's resource on
  `iam:bot-template.*` actions with nothing linking them to the bots
  defined from them, a definition's name changes on `iam:bot.rename`
  and moves nothing else, and the console lists desired bots by name
  apart from what operators report. Which service owns a template is
  superseded by 0077, its template writes and forms by 0088, and
  copying values into a new definition by 0090; the read of garam's own
  templates is superseded by 0117, and the bot's own name and its
  rename by 0118
- [0077](./adr/0077-execution-definitions-move-to-the-operator-control-service-and-each-agent-cuts-over-alone.md)
  — execution definitions and templates move to a separately deployed
  Operator control service with its own store, garam keeps identity,
  names, assignment and collaboration, and existing bots cut over one
  GRN at a time with one active source and no new workload or volume;
  garam's managed creation is built, and the rest is unbuilt. Its
  cutover of templates is superseded by 0088; each legacy bot cutting
  over alone is superseded by 0117
- [0078](./adr/0078-a-lifecycle-authority-activates-a-runtime-generation-and-old-generations-and-lineages-are-fenced.md)
  — a lifecycle authority activates a runtime generation distinct from
  the GRN, epoch and revision; old generations and replaced credential
  lineages are refused per request, applied configuration is the
  runtime's report, and execution authority is a scoped expiring
  delegation plus a high-trust permission; garam's generation fence and
  recovery are built, and the shipped adapter does not use them yet; a
  lineage of certificates is superseded by 0100's lineage of tokens
- [0079](./adr/0079-interservice-contracts-keep-adjacent-releases-compatible-and-replay-by-stable-identifier.md)
  — interservice contracts keep adjacent releases compatible in both
  upgrade orders and refuse what they do not support, a message replays
  by a stable identifier and a reply leaves through a durable outbox,
  and no effect is exactly-once; unbuilt
- [0080](./adr/0080-an-agents-execution-row-is-the-one-lock-its-writes-and-replacements-share.md)
  — every bot has one execution row, the lock its protected writes
  and its replacements share: other domains take it through the
  declared `bot_execution_admit` function in their own transaction,
  each reading its answer into its own input and refusal, and a
  replacement takes it exclusively, so no write of a replaced
  generation commits after its replacement; its legacy mode is
  superseded by 0117
- [0081](./adr/0081-a-test-only-command-signs-in-the-first-principal-of-a-database-it-creates.md)
  — a test-only command under garam-server's
  `platform/tests/testprincipal` creates a fresh local database and
  signs in its first principal under a versioned contract; no Garam
  binary carries it, and everything after that principal goes through
  public routes. Superseded in part by 0092, whose test image carries it
- [0082](./adr/0082-a-standalone-host-runs-its-agent-under-a-supervisor-an-administrator-approves-by-its-keys.md)
  — a standalone host's lifecycle authority is a supervisor garam
  registers for one bot on an administrator's approval of the host's
  own keys; it activates that bot on the execution routes, renews
  its own certificate, and is replaced or revoked only by an
  administrator; the host's runner is 0085's; its key pairs, spending
  by certificate requests and certificate renewal are superseded by
  0100; the browser's legacy `operatorGrn` is superseded by 0117; the
  host's preparing and running under garam's runner is superseded by
  0328, and the approval, spending and credential stand; superseded by 0337
- [0083](./adr/0083-a-durable-reply-is-admitted-under-a-fixed-budget-from-its-creation-and-its-key-is-answered-after-it.md)
  — `POST /outbox-messages` under `durable-delivery.v1` stores a
  durable reply only while its creation instant is inside a fixed
  seven-day budget, judged on the database's clock when the insert
  runs, and answers a key that already stores a message after the
  budget too; server-side
- [0084](./adr/0084-the-adapter-activates-its-generation-and-reports-runtime-status-under-a-contract-garam-owns.md)
  — the adapter activates the generation its runtime reports and
  reports that runtime's status under `agent-execution.v1`, a contract
  garam owns and the lifecycle authority serves: an adapter-derived
  request identifier, a verified binding, the highest token version,
  and no protected call before activation or after a definite refusal;
  the adapter's half is built, the standalone supervisor that served it
  (0085) is removed by 0328, and the Operator control service does not
  yet; its mTLS
  transport and `Garam-Placement` in `Authorization` are superseded by
  0100; the adapter's legacy mode is superseded by 0117
- [0085](./adr/0085-a-standalone-supervisor-owns-each-generation-as-three-containers-on-a-rootless-docker-daemon.md)
  — a standalone supervisor, a foreground host process holding the
  Docker socket alone, owns each generation as a runtime, a workspace
  and an adapter container in one network namespace over two volumes
  it created and recognises by a nonce; it adopts by a recorded name
  and nonce, drains with SIGTERM and no deadline until both writers
  exit, and serves the adapter's activation over TLS on a socket only
  that generation mounts; the adapter's certificate there is superseded
  by 0100; superseded by 0328
- [0086](./adr/0086-a-legacy-agent-cuts-over-through-stages-garam-records-under-its-execution-lock.md)
  — a legacy bot moves its source to the Operator under its GRN
  through `agent-cutover.v1`: garam freezes the source against the
  import's digest and records the switch under the bot's execution
  lock, holds the bot's first activation and its operator's
  certificate route on that switch, keeps the values archival, and
  names each refusal in the machine `Error`'s `reason`; the
  certificate route's refusal is superseded by 0100; superseded by 0117
- [0087](./adr/0087-a-standalone-runtime-revision-names-its-ego-and-instructions-and-the-adapter-has-its-own-way-to-garam.md)
  — a standalone runtime takes its ego and operator instructions from
  files the host names, and its configuration's revision names both,
  so changing either is a new revision; the adapter may reach garam at
  an address of its own, refining ADR-0085; superseded by 0328
- [0088](./adr/0088-garams-agent-templates-are-retired-read-only-and-not-imported.md)
  — garam's bot templates are retired read-only and not imported: a
  schema guard refuses every write to them from whichever release
  sends it, a template still goes with its organization, the write
  routes and actions are removed, and the console defines only from
  the Operator's templates and shows garam's as archived records;
  superseded by 0117
- [0089](./adr/0089-a-standalone-agents-memory-moves-only-through-a-verified-copy-its-new-generation-accepts-before-it-activates.md)
  — a standalone bot's memory moves to a new volume only through
  `garam standalone run --move-memory-to`: the old runtime drained and
  exited 0, a copy made under Sherlock's writer lock from the old
  volume mounted read-only, verified by digest and accepted by the new
  runtime's `--require-store` before its activation replaces the old
  one; any failure leaves the bot stopped on the old volume, which is
  never written or removed; superseded by 0328
- [0090](./adr/0090-garam-accepts-no-new-agent-definition-and-keeps-the-ones-it-holds.md)
  — garam accepts no new bot definition: `defineAgent` and
  `agent:define` are removed, a schema guard refuses a new
  definition, a changed value or a direct delete from whichever release
  sends it while a rename and the organization's cascade stay admitted,
  every definition held stays readable, claimable and cut-over-able, and
  a bot is created through the control service; superseded by 0117
- [0091](./adr/0091-a-recovered-credential-names-its-chain-and-garam-stores-it-with-the-recovery.md)
  — a recovered credential's answer names its issuer and garam server
  root, added to `execution-fence.v1` without a version change; garam
  stores the chain the signer produced with the recovery so a retry
  answers it again, and a recovery recorded before 000036 is answered
  with the chain the signer signs under now, which holds while neither
  the organization's authority nor the server root has been replaced;
  superseded by 0100
- [0092](./adr/0092-a-test-image-is-published-to-ghcr-from-dev-and-no-release-carries-it.md)
  — a test image holding `garam`, `testprincipal` and the migrations
  is published on every push to `dev` to a private GHCR package of its
  own, tagged by commit and pinned by digest, keeping the 8 newest
  unpinned versions and every `pinned-*` one; supersedes ADR-0039 for
  non-release artifacts and ADR-0081's "no image Garam ships carries
  it" in part; its registry, its commit tag, its publishing from `dev`
  and its retention are superseded by 0093
- [0093](./adr/0093-an-operator-pushes-the-test-image-to-the-accounts-ecr.md)
  — an operator pushes the test image to a repository of its own in
  the development namespace of the account's ECR, which 0095 and then
  0097 name, under ADR-0071's commit-prefix tag, and moves its
  pins, under their own AWS identity; no workflow holds a credential
  for it, so no image appears per `dev` commit; the
  repository's lifecycle policy, which `garamsh/aurora`'s
  `infrastructure/modules/aws/ecr-repositories.tf` declares at
  `4df93d567fddb9afe9e5120449053222dee2b7c7`, expires an unpinned
  image 90 days after its push and bounds pins by a count of 50, not
  by age; supersedes ADR-0092's registry, its commit tag, its
  publishing from `dev` and its retention; its repository URI and its
  namespace are superseded by 0097 and then 0134
- [0094](./adr/0094-structural-rules-yield-only-to-what-a-framework-imposes.md)
  — a structural rule yields to a stack file only where the stack's
  framework imposes the case, taken from the conventions template at
  `b02fe378e81c03eaf38540372430f15bbfbc4396` with six more template
  commits; garam-server's `platform-web/` is governed by `structure.md`
  again, and `db3291285a9f89edf571a41bcdaee8528d77b021` makes
  garam-server's `platform/internal/cli` the composition site
  `stack-go.md` provides
- [0095](./adr/0095-development-images-live-under-dev-and-garam-holds-releases-only.md)
  — development images live under `dev/`, and `garam/` holds
  releases only: `make image-build` names each image under `dev/`
  and refuses a release version there, a person pushes under their
  own identity, and the costs the PM stated against it are accepted.
  Supersedes ADR-0071's repository decision only; superseded by 0097
- [0096](./adr/0096-garam-syncs-the-convention-template-to-f7de866.md)
  — garam syncs the conventions template to
  `f7de866df7185d523589c2bb69b80458e2247f7d`, taking every commit
  since `6fbfd5d52cb65c20dd8bcc92fc6f24da88f05831` that lands on a
  file it keeps; `stack-go.md` §Service layout keeps naming an
  implementation package for its technology, and
  three adapted stack files keep their checked-against headers
- [0097](./adr/0097-development-images-live-under-garam-dev-and-garam-holds-releases-only.md)
  — development images live under `garam-dev/`, as the owner set it
  after 0095; `garam/` still holds releases only, and
  `make image-build` names `garam-dev/<image>`. Supersedes 0095, and
  ADR-0093's repository URI and namespace; superseded by 0134
- [0098](./adr/0098-garam-syncs-the-convention-template-to-b29f0f1.md)
  — garam syncs the conventions template to
  `b29f0f104c68b42bfb363351a8e0e3cdc9b52829`: the
  composition-site rule moves from `stack-go.md` into `structure.md`,
  the template's §Rules every shape carries and bootstrap line are
  declined, and the section-scope rule is taken where Garam keeps the
  file it lands on
- [0100](./adr/0100-every-machine-caller-authenticates-with-a-garam-issued-credential-and-short-lived-tokens-over-server-tls.md)
  — every machine caller exchanges a credential garam issues for
  short-lived tokens it presents over server TLS alone, retiring client
  certificates and the per-organization authorities; an operator's
  credential and tokens, and the tokens it mints for the bots it
  holds, are built with their per-request revocation (G1a, G1b), and
  the rest lands in the steps of
  `docs/plans/2026-10-09-machine-identity-migration.md`; superseded in part by 0337
- [0101](./adr/0101-garam-signs-every-message-it-delivers-and-the-agent-verifies-it-alone.md)
  — garam signs each message at every hand-out with an ES256 JWS beside
  the content, binding issuer, sender, audience, organization, message
  identifier, content digest and a lease-long expiry; it publishes its
  keys as a JWK Set and rotates them with overlap, and the bot
  verifies without trusting the path; garam's half is built, and the
  adapter's forwarding and Sherlock's verification are not; where its
  keys are held, and how a claim spends no attempt on a key that will
  not sign, are superseded in part by 0104
- [0102](./adr/0102-an-operator-proves-its-identity-by-private-key-jwt-and-agents-share-enrollment.md)
  — an operator proves its existing registration with
  private_key_jwt using issued RSA PEM and Garam stores public keys;
  managed/direct bots share admission separately from provisioning.
  Unbuilt; supersedes 0100 only for Operator long-lived
  credential issuance/exchange and separate target enrollment, keeping
  token transport, fencing and existing cohorts. 0101 is unchanged. The
  Operator shared-secret cohort and its removal gate are superseded by
  0117, and the certificate path's removal gate by 0118; its one
  accepted `aud` is superseded in part by 0214.
- [0103](./adr/0103-the-console-has-one-design-system-and-asks-the-server-what-a-caller-may-do.md)
  — the console is built on one design system: principles, oklch
  tokens in light and dark, Pretendard Variable and Geist Mono, a
  grouped shell, four page templates, a primitive list and patterns
  for secrets, destruction, lifecycle, policies, onboarding and
  feedback, on shadcn/ui over Radix; it asks the server through a
  permission-check API what a caller may do and hides or disables what
  is denied, while the server still enforces every write. The
  permission check is built; the rest is unbuilt; its navigation, page
  model and hiding of a denied action are superseded in part by 0113;
  server-side; superseded in part by 0425
- [0104](./adr/0104-message-signing-keys-may-be-held-by-an-openbao-transit-provider-and-the-file-key-encryption-key-stays-the-default.md)
  — a deployment may hold its message signing keys in an OpenBao or
  Vault Transit key that signs each hand-out inside the claim's
  transaction, behind a key-custody seam replacing `message.Sealer`
  as the keyring's; with no provider the file key-encryption key stays
  the default, and the certificate authorities stay on it until G4;
  server-side
- [0105](./adr/0105-garams-pipeline-runs-on-a-docker-capable-aurora-runner-class.md)
  — garam's six jobs run on one Docker-capable aurora runner class,
  keeping every entry point CI invokes today, rather than on the
  kubernetes-mode `aurora` class that run 39051854702 showed admits
  this repository but provides no daemon; garam asks for the class
  isolated from the nodes that hold cluster secrets, with `dind` on a
  shared worker as aurora's fallback, and the local gate stands until
  the class exists; superseded by 0112
- [0106](./adr/0106-every-message-send-is-recorded-as-an-audit-event-in-the-transaction-of-its-outcome-and-garam-stays-the-only-route.md)
  — garam stays the only route a message takes, and every send it
  decides writes one audit event without a body in the transaction of
  its outcome, kept until either party's organization is deleted and
  read by nobody through garam yet; server-side
- [0107](./adr/0107-a-managed-replacement-is-authorized-by-an-agent-replace-reference-naming-the-agent-its-assignment-and-the-controller-it-moves-to.md)
  — a managed replacement under `agent-enrollment.v1` is authorized
  by a new `iam:bot.replace` reference, held by owners and
  administrators, that targets the replaced bot, snapshots its
  assignment and names the controller it moves to, which the grant
  must cover with the current one; `iam:bot.create`,
  `iam:agent.cutover` and `iam:bot.recover` keep their reading
- [0108](./adr/0108-a-reply-answered-outside-its-contract-is-offered-again-on-a-bounded-schedule-and-a-refusal-on-its-merits-is-not.md)
  — the adapter offers again, on its per-entry backoff up to the retry
  cap, a reply garam answered outside its contract, so an adapter
  upgraded before garam forwards it without a restart; a refusal on
  the entry's merits is still set aside until its file is replaced.
  0083's decision stands, and its 404 row now reads as a later attempt
  that may be admitted
- [0109](./adr/0109-each-machine-callers-last-authentication-by-each-path-is-kept-in-postgres-for-the-g3-gate.md)
  — garam keeps one Postgres row per machine caller and authentication
  path, holding the first and last sighting and the last refresh. It is
  written where each path is decided, at most once a minute per process,
  and never holds a credential. It goes with the tenant, outlives a
  deleted caller, and is read with
  garam-server's `platform/internal/machine/postgres/inventory.sql`
- [0110](./adr/0110-a-new-adr-carries-the-four-sections-of-the-adr-template-as-headings.md)
  — every ADR added after this one carries the template's four
  sections as `##` headings, further sections allowed; ADRs already
  merged keep the form they were written in, and review rather than
  `make ci` checks it, because ADR numbers do not follow merge order
- [0111](./adr/0111-a-directly-attached-runtime-is-activated-by-a-one-agent-host-authority-on-the-generation-it-reports-and-its-store-lock.md)
  — a directly attached runtime is activated by an ADR-0082 supervisor
  in an attach mode that reads the runtime's status itself at a pinned
  loopback literal and rests on Sherlock's store lock and generation
  under same-host trust; a new direct bot restarts once under its
  GRN, the audience Garam signs, after its predecessor exits, and
  outbox entries under the earlier ID are set aside and left in place;
  unbuilt; the attach mode is superseded by 0328, and direct
  placement's admission stands; superseded by 0337
- [0112](./adr/0112-promotions-run-on-github-hosted-runners-and-no-ci-job-moves-to-aurora.md)
  — a pull request into `dev` is verified by the PM's local run and a
  promotion by the GitHub workflows on hosted `ubuntu-24.04`; no job
  runs on aurora's runners, now or as a planned target. The
  never-dispatched exception in `AGENTS.md` §Roles reached a promotion
  only while billing refused hosted minutes, which ended with attempt
  2 of run 39084547402; supersedes 0105
- [0113](./adr/0113-the-console-is-roster-one-policy-shaped-ui-where-people-and-agents-are-members.md)
  — the console is Roster: one UI for everyone, shaped by the caller's
  policies; it opens on a Home computed for the person signed in,
  lists people and bots as one organization's members told apart by
  shape, puts a Your access panel on every object page, and keeps a
  denied action visible as an inactive control with its reason;
  ADR-0103's visual system stays; unbuilt, and the API for explaining
  access and the source of Home's feed and the timeline are open;
  supersedes 0103 in part; its Members list and its sidebar are
  superseded by 0116; server-side
- [0114](./adr/0114-every-machine-credential-issuance-renewal-and-refusal-is-an-audit-event-read-on-the-subjects-own-read.md)
  — every issuance, renewal and refusal of an operator's or a
  supervisor's certificate or credential, an operator enrollment token
  or a bot access token is an audit event with no secret material,
  recorded by the route that answered after the outcome and read per
  subject on that subject's own read; bot certificates and token
  exchanges are not recorded yet
- [0115](./adr/0115-a-list-drops-each-object-its-caller-may-not-read-asked-of-the-engine-in-one-batch.md)
  — `listGroups`, `listProjects`, `listBots`, `listAgentTemplates`
  and the removed `listPolicies` drop each object whose own read the caller is
  denied, asked of the engine in one `CheckBatch` call per page; a page
  is filtered as read, so a short page is not the end
- [0116](./adr/0116-people-and-agents-are-listed-apart-under-organization-and-a-page-explains-only-what-is-not-self-evident.md)
  — the console's navigation is Home, Projects and Organization, which
  holds People, Bots, Teams, Permissions, Operators, Hosts and
  Settings, with People and Bots two lists; a page explains only
  what is not self-evident, a consequence lives in the dialog that
  confirms it, and a page has one primary action; supersedes 0113 in
  part; its sidebar is superseded by 0204; server-side
- [0117](./adr/0117-garam-keeps-no-legacy-path-no-live-deployment-uses.md)
  — garam keeps no legacy path no live deployment uses: a policy is
  deleted rather than archived; the operator enrollment token and
  shared-secret credential, garam's retired templates and the legacy
  `operatorGrn` go; legacy execution mode, the staged cut-over and
  legacy definitions go once #1594 moves aurora's bot off them; each
  removal is its own pull request of #1593; supersedes 0086, 0088 and
  0090, and parts of 0031, 0064, 0073, 0075, 0077, 0080, 0082, 0084
  and 0102; item 5's gate is superseded by 0118, and item 2's one-time
  token, for a connected cluster only, by 0184
- [0118](./adr/0118-every-legacy-path-goes-now-with-nothing-migrated-and-the-certificate-path-goes-with-them.md)
  — every legacy path goes now with nothing migrated, and the
  certificate path goes with them: #1593's fifth pull request removes
  legacy execution mode, the staged cut-over, every bot definition
  and the browser's definition surface without waiting on #1594, and
  deletes aurora's legacy bot; G4 then removes the certificate path
  without the seven days, keeping the listener's serving chain,
  `serverRootPem` and the sealed authority rows; supersedes parts of
  0015, 0026, 0033, 0045, 0070, 0075, 0102 and 0117, and 0016, 0032
  and 0046 in what they decided of certificates
- [0119](./adr/0119-a-managed-agent-carries-a-display-name-on-its-own-record-set-at-creation-and-renamed-on-agent-rename.md)
  — a managed bot carries a display name on its own record, set at
  creation on both machine routes as part of what a retry repeats, and
  renamed under a restored `iam:bot.rename` on the bot's own GRN;
  supersedes 0118 in part, on a bot's name
- [0120](./adr/0120-a-person-signs-the-cli-in-by-the-device-grant-and-holds-a-server-side-session-as-a-bearer.md)
  — a person signs the CLI in by the device grant (RFC 8628), and the
  CLI holds a server-side session of kind `cli` presented as a bearer
  wherever the cookie is accepted, refreshed by a token spent once, and
  kept in one owner-only file
- [0121](./adr/0121-garam-drops-the-retired-certificate-authorities-and-the-deletion-preview-stops-naming-one.md)
  — garam drops the retired `certificate_authorities` table by a
  migration with no down, and the organization deletion preview stops
  naming a certificate authority; supersedes 0118's kept-rows clause;
  server-side
- [0122](./adr/0122-the-cli-derives-a-command-for-every-browser-api-operation-and-writes-a-secret-to-a-file-alone.md)
  — the CLI derives a command for every browser API operation from
  `api/openapi.yaml`, with one grammar, output contract and set
  of exit codes, and writes a secret answer to a file at mode 0600 alone
- [0123](./adr/0123-an-agent-calls-the-browser-api-and-the-cli-as-itself-authorized-by-its-own-policies.md)
  — a bot calls the browser API and the garam CLI as itself, with a
  bot access token its assignee mints for the browser API's audience, read
  on every request; it is authorized by the engine on its GRN and its
  teams with no role statements, inside a floor no policy lifts: its
  own organization only, and no operation that issues a key, an
  invitation or an operation authority or approves an enrollment; not
  yet built;
  superseded in part by 0476 and 0480
- [0124](./adr/0124-an-operator-is-registered-as-a-pair-in-one-step-and-its-control-service-names-its-manager.md)
  — an Operator is registered as a pair in one step, its cluster
  manager and its control service in one transaction, each keeping its
  own key; the control service's record names its cluster manager by
  GRN, at most one per cluster manager and never a chain, set at
  registration or, on a record naming none, once by
  `setOperatorManager` under `iam:operator.register`, and answered by
  `listOperators`, so the console lists one row per Operator; the
  console's three terms and the API names they map to; the delegation
  stays authority alone
- [0125](./adr/0125-the-repository-is-a-monorepo-of-services-laid-out-by-responsibility.md)
  — the repository is a monorepo of services, each top-level folder
  one responsibility, joined by committed `go.work` and pnpm
  workspaces and meeting only through published contracts; not yet
  built (#1659); supersedes 0003 in part, on the binary's path, and
  0009 in part, on the frontend's location
- [0126](./adr/0126-agents-reach-models-through-an-ai-gateway-on-openrouter-routed-by-jev.md)
  — bots reach models only through an `ai-gateway` that speaks the
  OpenAI protocol, calls OpenRouter with the platform's or the
  organization's key, and routes by `typesafe/jev-router`; not yet
  built; supersedes 0036 in part, on where a provider key may be held;
  superseded in part by 0190, on the single endpoint, the token and
  the migration; superseded by 0347, which retires `ai.garam.sh`;
  server-side
- [0127](./adr/0127-cowork-is-a-service-where-people-and-agents-co-edit-message-and-work-through-tools-an-ai-can-use.md)
  — cowork is one Go binary serving pages co-edited through Yjs,
  messages, tasks and artifacts to a pluggable web app, a CLI and an
  MCP server; it asks the platform who a caller is and what it may do,
  and keeps the rest behind ports; not yet built; its client commands
  and `cowork mcp` are superseded by 0133; superseded by 0245;
  server-side
- [0128](./adr/0128-a-cowork-channels-participants-narrow-what-the-platform-allows-and-grant-nothing.md)
  — a cowork channel's participant list only narrows: reading or
  posting needs the platform's allow and, for a private channel or a
  direct message, a place on the list; supersedes 0127 in part, on
  keeping a list; superseded in part by 0215; superseded by 0245;
  server-side
- [0129](./adr/0129-cowork-acts-in-each-organization-as-a-principal-the-platform-issues-with-it-proving-one-deployment-key.md)
  — each organization has one cowork principal,
  `grn:<org>/iam/service/cowork`, written with the organization;
  cowork exchanges an assertion its one deployment key signs for a
  one-hour machine-listener token that posts only to that
  organization's bots, decided by `iam:message.send`; the deployment
  holds the key and revokes a principal, which stops that
  organization's cowork; not yet built; how an open WebSocket stops is
  superseded by 0139; decision 1's principal and decision 5's three
  operations superseded in part by 0192, the principal becoming
  cowork's automatic installation; superseded by 0245
- [0130](./adr/0130-the-policy-engine-is-a-rust-service-deciding-cedar-policies-behind-an-authzen-shaped-grpc-contract.md)
  — the policy engine becomes `policy/`, a Rust service deciding Cedar
  policies through the reference crates behind an AuthZEN-shaped gRPC
  contract; every grant is a readable policy, and the service reads
  membership from an entity store its owners feed; not yet built;
  supersedes 0002, 0003, 0007, 0008, 0025 and 0038 in part; tenant
  isolation's form and the role templates' scopes are superseded by
  0137, §3's one schema file by 0143 and §4's last clause by 0144;
  server-side
- [0131](./adr/0131-the-session-cookie-is-host-only-and-the-site-hands-a-sign-in-to-another-app-by-a-one-time-code.md)
  — the session cookie stays host-only to each app; a person signs in
  on garam-server's `site-web/`, and another app is handed a session of
  its own by a one-time code the site issues and the app redeems on its
  own host, bound to a state the app holds; signing out on any host ends
  the sign-in on all of them; the site redirects `/console/*` to the
  console's origin; decision 2's return path is superseded by 0135,
  and decisions 3 to 6, the handoff, by 0340; server-side
- [0132](./adr/0132-a-root-folder-is-an-executable-unit-named-service-surface-and-code-libraries-sit-under-lib.md)
  — a top-level folder is a service's own tree, an executable unit
  named `<service>-<surface>` (garam-server's `platform-web/`,
  garam-server's `site-web/`, `cowork-web/`, `platform-cli/`), or a
  supporting responsibility; a code library more than one unit links
  sits under `lib/`, named for what it is; an SDK is generated from its
  service's published API, and a client unit reaches a server only
  through it; supersedes 0120 in part, on where the commands live, and
  0125 in part, on the root's layout; the platform's client alone and
  `lib/clisession` as a library are superseded by 0133
- [0133](./adr/0133-garam-is-the-one-client-cli-and-carries-every-services-commands-from-garam-cli.md)
  — `garam` is the one client CLI, built from `garam-cli/`, named for
  the product as an exception to 0132's `<service>-<surface>`; it
  carries every service's client commands, cowork's under
  `garam cowork` derived from its specification through
  `lib/cowork-sdk-go` and three through its MCP tools, and the bridge
  as `garam mcp cowork`; one package holds the session; `cowork`
  keeps `serve`, `migrate` and `probe`; supersedes 0127 and 0132 in
  part; its `garam cowork` and `garam mcp` commands are superseded by 0245
- [0134](./adr/0134-an-image-lives-at-its-publishing-repository-and-its-tag-says-what-a-build-is.md)
  — an image lives at `<publishing repository>/<image>`, one repository
  holding every build of it, and its tag says what a build is: a bare
  `X.Y.Z` for a release, a commit prefix for a development build, a
  `pinned-` prefix for the test image's moving pin; a release publishes
  `garam/server`, `garam/console`, `garam/site`, `garam/cowork` and
  `garam/cowork-web`, and the test image moves to `garam/test` once
  garamsh/aurora#711 creates it; supersedes 0097, 0093's repository URI
  and 0039's names and image count; superseded in part by 0150 and,
  for the release tag's form, by 0157
  (§Decision 5, on the site baking the address); server-side
- [0135](./adr/0135-the-site-hands-a-sign-in-to-a-fixed-list-of-apps-and-cowork-shares-one-host-split-by-path.md)
  — the site hands a sign-in to a fixed list of apps, the console and
  cowork, named by identifier and never by origin; a return path is a
  path on the chosen app, under a per-app rule; cowork's server and web
  app share `cowork.garam.sh`, split by path at the gateway; supersedes
  0131 in part, on decision 2's return path; its list of apps, now the
  console alone, and cowork's host are superseded by 0245, and the
  handoff and its list by 0340; server-side
- [0136](./adr/0136-a-pending-invitation-is-listed-by-an-id-that-admits-no-one-and-revoking-deletes-it.md)
  — an invitation carries a random `id` that admits no one, by which
  the organization lists the pending ones and revokes one on
  `iam:org.invite`; revoking deletes the row, so its token is answered
  as an unknown one, and a spent invitation is not revoked; server-side
- [0137](./adr/0137-tenant-isolation-is-membership-and-the-policy-engine-fails-closed-on-any-evaluation-error.md)
  — tenant isolation is `principal in resource.org.members`, read from
  a group of each organization's members that no team or project sits
  in, since a user may belong to several organizations and `in` is
  transitive; any evaluation error is a deny; a role template's
  principal scope is `principal in ?principal`, and organization roles
  and team or project roles are two template sets; supersedes 0130 in
  part; server-side
- [0138](./adr/0138-a-caller-of-the-policy-service-presents-a-short-lived-signed-token-and-owners-write-entities-through-a-sequenced-rpc.md)
  — a caller of `policy/` presents a JWT signed by the platform, with
  the audience `policy` and at most five minutes to live, verified
  offline against a JWKS file of one or two RS256 keys; an owner writes
  entities through `ApplyEntityChanges`, whose per-entity sequence makes
  a replayed or reordered delivery a no-op (#1689); server-side
- [0139](./adr/0139-an-open-cowork-websocket-is-asked-again-within-a-stated-bound.md)
  — an open cowork WebSocket asks the platform again every 30 seconds
  and closes within 40 of a refusal, with a code the client reads; a
  platform that cannot be reached closes nothing; supersedes 0129 in
  part, on §7's last sentence; superseded by 0245; server-side
- [0140](./adr/0140-owners-feed-the-policy-service-from-a-dirty-set-of-entities-read-at-delivery-and-a-caller-is-a-closed-list-of-services.md)
  — a caller of `policy/` is one of a closed list of services read from
  its token's `sub`, `platform` alone until cowork calls, and it writes
  only the types it owns; the platform feeds the service from a set of
  dirty entities with no payload, written by triggers, off by default
  and read at delivery under one shared sequence; a signer moves to
  slice 3's delivery; built: the policy service's half, the platform's
  outbox and its delivery (#1689);
  supersedes 0138 in part, on when the issuer lands; §2's table of who
  owns a type is superseded by 0143, and the feed's "off by default" by
  0146
- [0141](./adr/0141-garam-is-an-oidc-issuer-that-exchanges-sessions-for-audience-bound-tokens-and-services-call-the-policy-service-directly.md)
  — garam is an OIDC and OAuth issuer inside garam-server's `platform/`
  that exchanges a CLI session or a bot's token (RFC 8693) for a JWT of
  at most 300 seconds bound to one service from a closed static list,
  with an introspection endpoint (RFC 7662) beside offline verification
  by the JWKS of ADR-0138's signer; services call the policy service
  directly, each owning a Cedar namespace and feeding its own entities;
  codehub is the worked example; built: the issuer, the exchange of a
  CLI session and introspection (#1757) and cowork's direct calls, in
  cowork (#1758), unbuilt: the exchange of a bot's browser token
  and the direct calls of every other service; supersedes 0127
  in part, on §5, and 0140 in part, on §2; the GRN forms of its
  worked-example answers 4 and 5 are superseded by 0142 and again by
  0149, and §5 and §13, on how the list of services is held, by 0143
- [0142](./adr/0142-a-grn-names-its-organization-its-service-and-a-path-of-type-and-id-pairs-with-a-locator-the-service-reads.md)
  — the GRN format, held as one reference in
  [grn-model.md](./grn-model.md); an identifier is immutable and
  never reused, one grammar replaces the five-segment form; supersedes
  0001 in part, on the format and `default`, and 0141 in part, on the
  GRN forms of answers 4 and 5
- [0143](./adr/0143-a-service-is-declared-by-one-manifest-that-is-its-cedar-schema-and-garam-serves-what-the-manifests-say.md)
  — a service is declared by one manifest, its Cedar schema file
  `policy/schema/<service>.cedarschema` with one namespace (`Iam`,
  `Cowork`) and annotations for its name, a type's GRN type and the
  caller that writes it; the GRN catalogue is generated from the
  manifests, the audience list and the caller list are checked against
  them, and the caller table is read from them; an action is
  `<service>:<type>.<verb>` and every action moves, the platform's
  included; a role is the `Iam` namespace's; the platform serves a
  read-only registry of services, types and actions; adding a service
  is one pull request adding one manifest; partly built (items 1, 2,
  3 and 5, #1777, item 4, the platform's action names, #1779, and
  item 6, the registry, #1788), a new service's proofs not;
  supersedes 0130 in part, on
  §3's one schema file, 0140 in part, on §2's table of who owns a
  type, and 0141 in part, on §5 and §13; item 3's separator and group
  spelling are superseded by 0145; server-side
- [0144](./adr/0144-an-organization-may-write-permit-policies-over-resources-inside-itself.md)
  — an organization may write `permit` policies beside its role links
  and `forbid` guardrails, each scoped at the write to resources inside
  the organization, validated against the manifests and named by
  `Explain`; writing one is the action `iam:permit.write`, held by
  `role-owner` alone, and a role other than the owner writing one is
  open; it still cannot touch the system tier or permit across
  organizations; partly built (the policy service's write, store and
  decision, #1780), the console's editor and the platform's switch
  not; supersedes 0130 in part, on §4's last clause; item 7's action
  name is superseded by 0145
- [0145](./adr/0145-an-action-is-a-type-and-a-verb-joined-by-a-dot.md)
  — an action is `<type>.<verb>`, on the wire `<service>:<type>.<verb>`,
  both slugs, so a name parses one way; a type's group is `<type>.*`
  and holds exactly that type's actions, which the manifest check
  holds; a role group is `role-<name>`, the one id with no dot; writing
  a `permit` is `iam:permit.write`; built (#1783); supersedes 0143 in
  part, on item 3's separator and group spelling, and 0144 in part, on
  item 7's action name; server-side
- [0146](./adr/0146-the-platform-decides-through-the-policy-service-which-stores-an-organizations-policies-and-holds-its-role-links.md)
  — the platform's browser and machine listeners decide through the
  policy service alone, `garam serve authz` and its tables removed and
  no stored document converted; the service is required and a listener
  that cannot have a request decided refuses it; the service serves an
  organization's role links, guardrails and `permit`s and authorizes
  each write against the writer it is named; a member's role is a role
  link the platform writes from its memberships through the outbox; a
  request that changes an entity, a membership or a policy waits for
  the policy service to decide with it; an inventory gives every
  present capability its form, a hosted operator's delegation a fed
  attribute of its entity that a system policy per operation reads, and
  a `permit` written by an owner alone; not yet built, except that the
  policy service holds an operator's operations and the system policy
  per operation (#1805) and serves the write (#1822), and the platform
  feeds an operator's operations and its place among its organization's
  members (#1891); supersedes 0140
  in part, on the feed's "off by default" and its entities alone;
  server-side
- [0147](./adr/0147-a-message-between-two-consenting-organizations-is-tenant-isolations-one-exception.md)
  — a message between two bots of two organizations is tenant
  isolation's one exception, where each organization's `consents`
  attribute on its `Org` holds the other, both organizations'
  guardrails are read for it and a withdrawal denies the next send;
  built in the policy service (#1805), the platform feeding `consents`
  since #1887 and its send still refusing before the engine;
  supersedes
  0035 in part, on the send-path precondition, and 0024 in part, on
  the refusal before the engine; superseded by 0321
- [0148](./adr/0148-the-policy-service-records-every-policy-write-and-every-denial-for-the-organization-it-concerns.md)
  — the policy service records every write of a policy, kept as long as
  its organization exists, and every denial, removed 90 days after it
  was last made, in its own database and for the organization of the
  resource; an allowed decision and a denied probe, a question a
  caller states it asked to decide what to show, are not recorded;
  identical denials in
  an hour collapse into one record with a count and an organization
  holds at most 10,000 live denial records, with a per-day overflow
  record beyond; an organization's owners and administrators read them
  on `iam:audit.read`; built in the policy service (#1785), and the
  platform's relay of the read and the console's and the CLI's view of
  it by ADR-0176; supersedes nothing; server-side
- [0149](./adr/0149-codehub-is-a-service-of-the-policy-service-whose-repositories-are-entities-and-whose-paths-are-context.md)
  — codehub is a service of the policy service: a `Codehub` manifest
  with the entity `Codehub::Repo`, named `grn:<org>/codehub/repo/<id>`
  by codehub's immutable id, and the actions `repo.read` (members
  too), `repo.write`, `repo.create` and `runner.administer` (owners
  and administrators) and `org.use` on `Iam::Org` in place of
  `create_organisation`; the HTTP binding accepts the type `grn` and
  resolves the Cedar type from the manifests' `@grn`; a path sent as
  the exact UTF-8 context key `path` and not as an entity;
  `unauthorized_client` for an organization garam does not hold;
  repositories fed through an outbox with a sequence per entity; a
  runner as an `Iam::Bot` codehub registers; accepted, built in the
  policy service (#1815), not in codehub, its outbox or the runner;
  supersedes 0141 in part, on its codehub example's answers 4 and 5;
  server-side
- [0150](./adr/0150-a-web-image-reads-the-api-address-when-it-starts-and-a-published-image-is-bound-to-no-release-name.md)
  — a web image reads the API address when it starts: the `/api/*`
  rewrite is made in each app's `proxy.ts` from `GARAM_API_URL`, no
  image holds an address and none is bound to a release name, an unset
  address answers every request with 500, probes included, and
  `chart-rewrite` is removed; a release publishes six images (eight
  from 0156 to 0158, six again since 0158); supersedes
  0056 in full, 0039's bound-to-one-API-URL consequence and 0134's
  site-bakes-the-address sentence; server-side
- [0151](./adr/0151-the-gaon-operator-is-a-service-here-that-runs-each-managed-agent-as-one-microvm.md)
  — the gaon operator is a service here that runs each managed bot as
  one MicroVM: a `gaon-operator/` folder with its own module and image,
  no custom gaon kind, one composed guest image, one no-ingress network
  policy, a pair registered in garam; superseded by ADR-0170 in whole
  (before it, in part by ADR-0153 and ADR-0158)
- [0152](./adr/0152-garam-may-log-in-to-openbao-with-a-workload-identity-file-beside-the-token-file.md)
  — garam may hold the Transit token by logging in to OpenBao's JWT auth
  method with a workload identity file beside the token file:
  `GARAM_TRANSIT_IDENTITY_FILE`, `GARAM_TRANSIT_AUTH_ROLE` and
  `GARAM_TRANSIT_AUTH_MOUNT`, refused beside the token file; the file
  is owner-only, read at start and at each login; the OpenBao token is
  held in memory, renewed in the call that finds it due and replaced
  by a login where renewal is refused or a served token is answered
  403; gaon serves the token request only and has decided, not built,
  the file's writer, discovery and key set; accepted, built in
  garam-server's `platform/internal/message/transit`; superseded in part
  by ADR-0170 (the gaon-specific deployment clause and the consequence
  on deployment-contract.md's gaon pointer); supersedes nothing;
  server-side
- [0153](./adr/0153-the-gaon-guest-runs-as-root-and-its-supervisor-drops-each-program-to-the-account-it-needs.md)
  — the gaon guest's MicroVM runs as `0:0` and its supervisor drops the
  runtime and the adapter to 65532 with no capability and keeps the
  workspace root with the runner's five capabilities and executor 10001;
  store and outbox 0700 and 65532's, the model credential to the runtime
  alone; the token minted with the control service as audience is the
  control token; records that the workspace stays root in the guest,
  the open question of the guest kernel and the placement token's
  source, and the drain in start order; supersedes 0151's item 3 in
  part (the guest's user); superseded by ADR-0170 (`gaon-operator/` is
  deleted)
- [0154](./adr/0154-the-gaon-operator-registers-each-placement-and-renders-the-agents-configuration-into-its-microvm.md)
  — the gaon operator registers each bot's first placement with the
  control service (the MicroVM's and the memory Volume's uids, the
  placement token's digest, a superseded body never presented again)
  and renders the feed's configuration as two inline files and the
  model key as an `env` `valueFrom` of the Secret `apiKeyRef` names;
  `MODEL_KEY_*` is removed, `previous` is not built; closes ADR-0153's
  open dependency; superseded by ADR-0170 (`gaon-operator/` is
  deleted)
- [0155](./adr/0155-garam-ships-a-second-helm-chart-that-renders-the-gaon-kinds.md)
  — garam ships a second Helm chart, `garam-gaon`, that renders the gaon
  kinds of deployment-gaon.md and nothing else, with migrations held
  before services by a required `stage` value that gives two renders,
  and checked in garam-server's `make -C deploy/charts ci` against the
  settings the source reads and a list of the fields gaon's files name;
  superseded by ADR-0170 (garam-server's `deploy/charts/garam-gaon/` is
  deleted); server-side
- [0156](./adr/0156-a-release-publishes-eight-images-and-a-pull-request-builds-the-guest-only-to-its-build-stage.md)
  — a release publishes eight images, the six and `garam/gaon-operator`
  and `garam/gaon-guest`, all or none; the guest reads three private
  images by digest, the adapter being `garam/server` of an earlier
  release, and a pull request builds it only to its `build` stage under
  `garam/gaon-guest-build`, which leaves its final stage unproven until
  a release; accepted, built in `release.yml`; supersedes 0150's six
  images and 0134's §Decision 6 for the guest, in part; superseded by
  ADR-0158
- [0157](./adr/0157-until-launch-a-release-is-v0-1-0-dev-n-or-v0-1-0-rc-n-and-no-development-build-takes-those-tags.md)
  — until launch a release is `v0.1.0-dev.N`, `v0.1.0-rc.N` or
  `v0.1.0`, N a positive integer without a leading zero, and
  `tooling/release-version.sh` refuses every other tag; the
  `0.1.0-dev.*` and `0.1.0-rc.*` image tags are reserved to releases,
  so `tooling/image-build.sh` refuses them for a development build;
  from `v0.1.0` the form is `vX.Y.Z` again; accepted, built in
  `release.yml`; supersedes in part 0039's `vX.Y.Z`, 0071's bare
  `X.Y.Z` and 0134's §Decision 3; superseded in part by 0399, and
  that one superseded by 0443
- [0158](./adr/0158-garam-carries-no-gaon-operator-and-a-release-publishes-six-images.md)
  — garam carries no gaon operator and publishes none: a release
  publishes six images, all or none, and `images.yml` builds the six;
  `gaon-operator/` and the documents describing it leave in a later
  pull request, after
  garamsh/garam-agent-operator holds it at a commit passing its own
  checks, and CI builds and tests the module until then;
  garam-server's `deploy/charts/garam-gaon` stays; accepted, built in
  `release.yml` and `tooling/image-build.sh`; supersedes 0156 in full
  and 0151 in part; superseded in part by ADR-0170 (item 3's handover
  condition and item 4, which kept the chart)
- [0159](./adr/0159-role-links-follow-the-entities-in-one-pass-the-platforms-tables-win-a-failed-write-and-a-request-finishes-its-work-before-it-waits.md)
  — a role link is delivered in the same pass and transaction as the
  entities, after them, ordered by its policy's name and not under a
  sequence; when a link write fails the platform's tables win and the
  policy service keeps what it last had; at the bound a request
  answers unavailable with the reason `change_not_applied` and the
  stored resource, having finished its own work first; the outbox
  holds a second kind of mark, the role link, read through its own
  state function; accepted, built (#1878); supersedes 0146 in part,
  on item 4's "same sequence" and the answer at the bound, and 0140 in
  part, on §5's set of dirty entities
- [0160](./adr/0160-a-role-link-the-policy-service-refuses-for-good-is-set-aside-and-the-members-links-are-removed.md)
  — a role link the policy service refuses with `PERMISSION_DENIED` or
  `INVALID_ARGUMENT` is set aside on its outbox mark and the pass goes
  on; the member's links are then removed, so the service holds no
  role for the member (fail closed, and a platform-side fault making
  every link write malformed removes every member's role); a waiting
  request is answered at once, 503 with the reason `change_refused`
  and the stored resource; accepted, built (#1882, first half);
  extends 0140 item 11 to a role link and supersedes 0159 in part, on
  item 2 for a link refused for good; server-side
- [0161](./adr/0161-the-platform-alone-writes-under-the-identifiers-of-a-members-role-links-and-only-that-members-link.md)
  — the identifiers opening `link-owner-`, `link-admin-` or
  `link-member-` are reserved to the platform's link of one member:
  only the caller `platform` with no writer creates there, and only
  that member's link as body; a write naming a writer is refused
  whatever it holds; the platform's activation and removal there are
  accepted only for a policy whose every version is that link; every
  refusal is `PERMISSION_DENIED`, which ADR-0160 sets aside, and a
  writer's is recorded as a denial; no migration; accepted, built
  (#1882, second half); supersedes 0146 in part; extended by 0163;
  server-side
- [0162](./adr/0162-a-groups-and-a-projects-roles-reach-the-policy-service-as-scoped-links-the-platform-writes-and-a-users-direct-roles-are-removed.md)
  — a group's and a project's roles are written as scoped role links
  under ADR-0163's identifier, from a third kind of mark,
  `Iam::ScopedRoleLink`, whose id is the owner's GRN; the outbox's
  kinds are a family, each link kind with its own state function; the
  pass writes the roles held and deletes the policy of each of the
  three not held, so a role removed, a role changed and a deleted
  group or project are one operation; creating, updating and deleting
  a group or a project wait on the mark; a user's direct roles are
  removed with migration 000079; accepted, built (#1896); supersedes
  0146 in part, on inventory row 2, and extends 0159 item 4; server-side
- [0163](./adr/0163-the-platform-alone-writes-under-the-identifier-of-the-scoped-link-it-derives-from-a-groups-or-a-projects-roles.md)
  — the identifiers opening `link-scoped-` are reserved to the scoped
  link the platform derives from a group's or a project's roles,
  `link-scoped-<role>-<hex>` with `<hex>` the first 16 bytes of the
  SHA-256 of the role, the principal's type and id and the resource's
  type and id, each field length-prefixed with 8 bytes, so no two
  principals or resources share one; only the caller `platform` with
  no writer creates there, and only a team's or a project's link on
  itself; every other rule of 0161 holds for it; no migration;
  accepted, built (#1898); extends 0161; server-side
- [0164](./adr/0164-the-policy-service-decides-a-supervisors-activation-of-the-agent-it-holds.md)
  — the policy service decided a supervisor's activation of the bot
  it held: a supervisor entity in its organization's members carried
  an optional `bot`, written by the caller `platform` alone, was a
  principal of `iam:bot.activate` alone, and a system policy permitted
  it where the resource was that bot; no `permit` of an organization
  reached it; accepted, built in the policy service (#1905); the
  entity, its system policy and its GRN type left the manifests and
  the catalogue with #3081; corrects row 6 of 0146's inventory;
  superseded by 0337
- [0165](./adr/0165-every-request-that-changes-a-fed-entity-answers-after-its-delivery-by-the-marks-its-own-write-raised.md)
  — every request whose write raises an outbox mark waits on those
  marks, read by their kind's state function under one bound and
  answering at once for none, with ADR-0159's bound and ADR-0160's
  two answers and no new reason; a delete that cascades records the
  marks of its own transaction; a first sign-in waits and redirects at
  the bound, and a repeat one does not wait, nor does a replacement of
  a bot; the machine listener
  waits through a gate that observes the outbox with no loop, with no
  new setting; accepted, built (#1909); extends 0159 and 0162;
  server-side
- [0166](./adr/0166-a-cowork-create-or-delete-answers-after-the-policy-service-holds-the-change.md)
  — a cowork create, and a page's delete, wait on the mark of each
  entity they wrote (a deleted page's subtree too), after its commit, by a wrapper under the HTTP
  routes and the MCP tools, and answer 503 `change_not_applied` naming
  the stored entity at the bound; an update, a read and a write
  through a page's sync connection do not wait, since the service
  holds nothing they change; accepted, built (#1919); applies 0165 to
  cowork, narrowed to creates and a page's delete; superseded by 0245;
  server-side
- [0167](./adr/0167-the-policy-service-names-a-refusal-for-a-principal-the-action-does-not-apply-to-and-the-client-reads-it-as-a-denial.md)
  — a question whose principal type the action does not apply to is
  refused with its own cause, `PRINCIPAL_NOT_APPLICABLE` in a
  `google.rpc.ErrorInfo` on the `INVALID_ARGUMENT` status, apart from
  every other schema refusal, and the platform's decision client reads
  that one cause as a denial, a refused batch entry by asking it again
  alone; the schema and ADR-0146's delegable set do not change;
  accepted, built (#1933)
- [0168](./adr/0168-the-machine-listeners-send-is-the-policy-services-decision-consent-included.md)
  — the machine listener asks the policy service for every send and
  reads neither the consent relation nor the engine; a recipient
  naming no bot garam holds inside the sender's organization is
  stored as a routing failure without asking, a non-bot across the
  boundary is refused without asking, and every other recipient is the
  service's answer, a cross-boundary denial being garam's refusal in
  one text naming neither consent nor absence and a same-organization
  denial a 403; a service that cannot be reached fails the send
  closed, and `serve machine` with no `GARAM_POLICY_ADDR` fails at
  start; built (#1941); takes ADR-0147's owed round; superseded by
  0321
- [0169](./adr/0169-the-platform-relays-an-organizations-role-links-guardrails-and-permits-to-the-policy-service.md)
  — the browser API creates, versions, activates, rolls back, deletes,
  reads and lists an organization's role links, guardrails and permits
  under `/orgs/{org}/iam-policies`, the kind in the body, each relayed
  to the policy service with the caller as writer and none of the body
  stored; the platform names the policy, answers the service's refusal,
  and refuses a role link it derives from a membership; the old
  `/policies*` routes remain until round 11; accepted, built (#1969);
  builds ADR-0146 item 3; server-side
- [0170](./adr/0170-garam-carries-no-gaon-integration-and-gaon-operator-leaves-without-a-handover.md)
  — garam carries no gaon integration: `gaon-operator/`,
  garam-server's `deploy/charts/garam-gaon/`, the pair-run harness and
  the documents describing a gaon deployment are deleted, gaon having
  been discontinued on 2026-11-13, without the handover ADR-0158 waited
  for; accepted, built (#1946); supersedes 0151, 0153, 0154 and 0155 in
  whole, 0158 in part (item 3's condition and item 4) and 0152 in
  part (its gaon-specific deployment clause and one consequence; the
  login mechanism stands)
- [0171](./adr/0171-the-browser-listeners-enforcement-permission-checks-and-holders-list-ask-the-policy-service-delivered-state-suffices.md)
  — the browser listener's enforcement, `checkPermissions` and holders
  list ask the policy service, one question per pair and per
  candidate, reading delivered state and not current; a
  `checkPermissions` pair, a holder candidate and a search kind are
  probes and the handler's own enforcement an attempt; any error of
  the service is a 503 `unavailable`; the explanation and the list
  filter stay on the platform's engine until rounds 10 and 11;
  accepted, built (#1974); builds ADR-0146
- [0172](./adr/0172-the-lists-and-search-filter-through-the-policy-services-evaluations-as-probes-and-checkpermissions-answers-permit-write.md)
  — the lists and the search filter ask the policy service, one probe
  per object of a page in one `Evaluations` call, an error of the
  service a 503 `unavailable`, a policy asked on its organization;
  `checkPermissions` answers `iam:permit.write`, which the owner holds
  and which may allow what a permit write refuses where a permit names
  it; accepted, built (#1979); builds ADR-0146; supersedes 0115 in part
  (the engine's `CheckBatch` as the list filter) and 0171 in part
  (item 6's list filter, item 7's reservation of `iam:permit.write`)
- [0173](./adr/0173-the-console-writes-role-links-guardrails-and-permits-through-the-relay.md)
  — the console writes a role link in a role form that offers only what
  the relay accepts, and a guardrail or a permit, and a new version of
  either, in a plain Cedar text editor that shows the service's
  message; a new version is stored and not the default; each write is
  offered unless the server denies it; accepted, built (#1980); builds
  ADR-0169; server-side
- [0174](./adr/0174-the-explanation-comes-from-the-policy-service-the-old-policy-endpoints-go-and-the-parity-matrix-is-retired.md)
  — `explainPermission` is the service's `Evaluate` as a probe and
  names the role link, guardrail, permit or system policy its reasons
  give, content only to a caller who may read policies; ten old policy
  operations are removed; the parity matrix is retired; accepted,
  built (#1987); supersedes 0171 in part (item 6's reservation of the
  explanation)
- [0175](./adr/0175-the-policy-services-evaluate-and-evaluations-take-a-without-permits-option-deciding-as-a-permit-write-does.md)
  — `Evaluate` and `Evaluations` take `without_permits`, leaving the
  organization's `permit`s out as `PermitRight::ask` does, through one
  function the write and the option share; the HTTP binding does not
  carry it; accepted, built (#1983); builds ADR-0172 item 6; server-side
- [0176](./adr/0176-the-platform-relays-the-policy-services-audit-record-to-the-console-and-the-cli.md)
  — `listAuditRecords` relays the policy service's `ListAuditRecords`
  as the signed-in user, newest first and paged, the service deciding
  the read on `iam:audit.read` and its refusal the answer; the console
  shows it as an Audit section offered unless the server denies the
  read, and the CLI lists it from the specification; accepted, built
  (#1991); builds ADR-0148
- [0177](./adr/0177-the-earlier-policy-engine-its-serve-command-its-protobuf-module-and-its-tables-are-removed.md)
  — the earlier policy engine is removed: `garam serve authz`,
  garam-server's `platform/internal/authz`, the protobuf module and its
  `buf` configuration, the settings only they read, and the tables
  `policies`, `policy_versions` and `policy_attachments` by migration
  000081, reversible empty; accepted, built (#2000); builds ADR-0146
  item 1; supersedes 0003 in part
- [0178](./adr/0178-every-workload-runs-two-replicas-spread-across-nodes-and-the-database-stays-the-coordinator.md)
  — every workload runs two replicas spread across Nodes behind a
  PodDisruptionBudget, the database stays the coordinator, an upgrade
  rolls rather than recreates, the policy client detects a lost Node
  by keepalive, and the measurable run for #2012 is defined; proposed,
  not built (#2015); supersedes the "replica safety above one is not
  established" position of the deployment contract; server-side
- [0179](./adr/0179-garam-renames-agent-to-bot-and-agent-means-the-harness.md)
  — garam renames the managed resource from "agent" to "bot" in all
  new API resource names, the console, IAM GRN types and
  documentation; "agent" means the harness a bot uses; existing code
  and GRNs stay on "agent" until a later migration; accepted
  (#2025); ADR-0203 settles how that migration reaches stored GRNs,
  the wire and configuration; the migration is built (#2159 to
  #2161, 0330)
- [0180](./adr/0180-garam-adds-a-workspace-registry-and-how-a-workspace-reaches-models-is-open.md)
  — garam adds a workspace registry (Workspace, WorkspaceClass,
  BotPool) with three declaration paths and no real model key in
  the workspace; how a workspace reaches models is open: a garam
  model gateway with short-lived tokens or a key proxy in garam-bot
  that forwards model calls; two permission kinds; proposed, would
  supersede ADR-0126 in part (#2025); its decision 3 decided by 0190
- [0181](./adr/0181-a-release-publishes-the-chart-as-an-oci-artifact-under-the-release-version-and-a-consumer-pins-it-by-digest.md)
  — a release publishes the chart as an OCI artifact to
  `garam/charts/garam` under the release version, in a job the release
  does not wait for, and a consumer pins it by digest; accepted, built
  (#2033); supersedes ADR-0042 in part on whether a release publishes the
  chart and how a consumer pins it; server-side
- [0184](./adr/0184-a-connected-cluster-is-a-machine-identity-that-registers-once-with-a-one-time-token-and-a-key-it-generates.md)
  — a connected cluster is a machine identity,
  `grn:<org>/iam/cluster/<id>`, that registers once by spending a
  one-time token with a key it generated, so its private key never
  leaves the cluster; it then exchanges `private_key_jwt` assertions,
  rotates its key under its current key's signature, and is revoked by
  its organization; accepted, the record built (#2045), registration,
  the exchange and rotation built (#2046); supersedes 0117 in part, item
  2's one-time token, for a connected cluster only; decisions 1, 2 and
  9 superseded by 0192, the record becoming an app's instance
- [0185](./adr/0185-every-cluster-garam-reaches-aurora-included-connects-by-the-connector-and-its-one-time-token.md)
  — every cluster garam reaches, aurora's included, connects by the
  connector and its one-time registration token, and garam issues no
  PEM for a cluster; accepted, unbuilt (#2054); amends 0184 by
  reference, its "a user's own cluster" read as any cluster garam
  reaches; 0192 reads "every cluster garam reaches" as every
  connector, each an instance of the `garam-bot-connector` app
- [0186](./adr/0186-the-cluster-connection-routes-are-served-from-the-interfaces-own-specification-vendored-at-a-pinned-commit.md)
  — the paths under `/cluster-connection/v1alpha1/` are served on the
  machine listener from the interface's specification, vendored
  at a pinned commit and, since #2577, read in place from
  `bot/api/cluster-connection/` with the pin and `check-vendor` gone;
  accepted, built (#2046); supersedes 0019 in part, for those paths
  only; superseded by 0196 from #2133
- [0187](./adr/0187-a-declaration-placed-on-a-cluster-is-written-under-iam-cluster-declare-into-a-log-per-record-the-connector-long-polls.md)
  — a declaration placed on a connected cluster is written under
  `iam:cluster.declare`, held by the owner and the administrator, into
  a log per record at positions drawn one at a time; changes are kept
  30 days behind a recorded purge point, an identifier names one
  declaration once across every record, DECL-7 to DECL-9 are refused
  at the write, and a write wakes the connector's long poll through
  Postgres; accepted, built (#2048); amends 0184 decision 9, adding an
  action to its list; decision 1 superseded by 0192's `iam:bot.place`
- [0188](./adr/0188-garam-keeps-a-connected-clusters-latest-report-as-untrusted-display-data-and-its-last-contact-from-its-token.md)
  — a connected cluster's latest report is kept, one per record,
  replaced only by one observed later, with what names a declaration
  not placed on the record dropped and every spec, status and message
  kept as display data; `lastContactAt` is written as the cluster's
  token resolves, at most once a second; a report is bounded at 4 MiB
  and 120 a minute; a declaration of a name the report shows
  cluster-owned is refused 409; accepted, built (#2050)
- [0189](./adr/0189-a-bot-garam-declares-is-an-iam-principal-whose-connector-exchanges-for-its-token-and-one-cedar-policy-decides-what-it-may-do.md)
  — a bot garam declares is `grn:<org>/iam/bot/<declaration id>`,
  sharing that identifier space with the bot records ADR-0179
  renames; its connector obtains its token by an RFC 8693 exchange
  with itself as the actor, opaque, at most an hour and only for a
  bot a live declaration places there; tools, model providers and
  workspaces are `iam` resources; one Cedar policy, from
  `spec.permissions`, decides at garam and at the place; tools are
  MCP in three auth modes with no Connection resource; static keys
  are sealed to the place; a bot declared at its place has no garam
  identity; accepted, partly built: the token exchange and the shared
  identifier space (#2049); decision 2's actor superseded in part by
  0192, an instance whose installation holds `iam:bot.host`
- [0190](./adr/0190-ai-gateway-is-an-interface-deployable-at-garam-or-in-the-organizations-own-environment-and-a-session-has-one-brain.md)
  — ai-gateway is an interface, garam-bot's interface 5, deployable
  at `ai.garam.sh` or in an organization's environment; a model call
  carries a JWT bound to the gateway's audience, exchanged from the
  bot's token; a session has one brain and every other capability is
  an MCP tool; BYOK at every deployment; accepted, not built (#2027);
  supersedes 0126 in part and decides 0180's decision 3; decision 2
  superseded in part by 0195, on the token at a gateway outside
  `ai.garam.sh`; its gateway parts superseded by bot ADR 0096, which
  retires interface 5; decision 3 stands
- [0191](./adr/0191-every-token-garam-issues-to-a-bots-process-is-bound-to-that-processs-key-by-dpop.md)
  — every token garam issues to a bot's process is a DPoP token
  (RFC 9449) bound to an ES256 key the process made and never lets
  out, kept as `cnf.jkt`; a proof is used once, its `jti` spent in
  Postgres once the request authenticated, and the token endpoint
  always requires garam's nonce, one per five-minute period kept in
  Postgres; a resource server refuses a bound token
  presented as `Bearer` and one whose proof is not by its key;
  accepted, built in part (#2078: the exchange, the store and the
  resource-side verification, which the bot's mailbox reaches, #2075;
  model and tool tokens with #2027)
- [0192](./adr/0192-every-system-that-connects-to-garam-is-an-app-installed-in-an-organization-and-each-running-copy-is-an-instance-with-its-own-key.md)
  — every system that connects to garam is an app, registered by the
  platform or by an organization, private or, after the platform's
  review, public; an organization's owner installs it over the whole
  organization or chosen projects, writing its requested single
  existing actions, none that grants or changes membership, roles,
  policies or the organization, as `permit`s on
  `grn:<org>/iam/installation/<slug>`; each running copy
  is `grn:<org>/iam/instance/<id>`, registered with a one-time token
  and a key it generated, its kind opaque; an app key authenticates an
  installation, and reaches the issuer's paths as a service principal
  does; instances, delivery (pull, or a webhook signed as
  `garam-event+jwt` to a public address) and bot hosting are app
  settings, and no path branches on the app; `iam:cluster.*`
  becomes `iam:app.*`, `iam:installation.*` and `iam:instance.*`, and
  placing a bot `iam:bot.place`; accepted, built in part (#2081: the
  core, the connector seeded, the record of a cluster an instance;
  #2082: the bot domain, `iam:bot.place` and `iam:bot.host`);
  supersedes in part 0184 (decisions 1, 2 and 9), 0187 (decision 1),
  0129 (decision 1's principal and decision 5's three operations) and
  0189 (decision 2's actor), and reads 0185's "every cluster" as every
  connector; decision 6's manifest check and its list and decision 10's
  "last contact" superseded by 0193
- [0193](./adr/0193-the-floor-is-held-in-an-apps-requested-set-and-not-in-the-schema-and-an-instances-last-contact-stays-the-app-systems.md)
  — the floor of ADR-0192 decision 6 is held where an app's requested
  actions are checked, refusing an action of it whatever principals
  it lists, and not by a manifest check, so `iam:bot.host` lists the
  installation it is granted to; the floor adds the bot lifecycle
  actions, and an action open to an installation and its instances is
  on the floor or a reviewed list; an instance's last contact stays the
  app system's; accepted, built (#2082); supersedes 0192 in part
  (decision 6's manifest check and its list, and decision 10's "last
  contact")
- [0194](./adr/0194-a-bots-process-long-polls-the-messages-addressed-to-its-grn-with-its-own-token-and-acknowledges-each-by-its-next-polls-cursor.md)
  — a message to a bot is a message of the queue addressed to its
  GRN; the bot's process long-polls `pollBotMailbox` with its own
  DPoP-bound token, for its own mailbox alone, and the next poll's
  cursor acknowledges; each poll hands out again what was claimed
  under its token's key and not acknowledged before any later
  message, and leaves another key's claim to its lease; a replica
  holds two of a bot's polls at once and 300 a minute; the route
  holds ADR-0191 decision 6; accepted, built (#2075)
- [0195](./adr/0195-a-places-model-gateway-issues-its-own-token-and-adr-0190s-exchange-stays-the-form-at-ai-garam-sh.md)
  — a model gateway at the place issues its own model token to its
  place's issuer, through interface 5's issue surface, and garam
  neither issues nor verifies it; at `ai.garam.sh` the token stays
  0190's exchange; what a token is lives in interface 5's TOKEN-1;
  accepted, not built (garam-bot#1211); supersedes 0190 decision 2 in
  part; superseded by bot ADR 0096, which retires interface 5
- [0196](./adr/0196-garams-connectors-are-the-module-connector-tagged-and-released-on-their-own-and-interface-4-is-garams-lib-cluster-connection.md)
  — garam's connectors for a cluster and a PC are the module
  `connector/`, tagged `connector/vX.Y.Z` and released by
  `connector-release.yml` apart from garam; interface 4 is garam's
  library `lib/cluster-connection/`, authoritative and no longer
  vendored; the connector pins garam-bot's `api` module and
  `garam-bot` chart; the pair of garam-bot ADR 0051; accepted, not
  built (#2132, #2133, #2134); supersedes 0186 from #2133
- [0197](./adr/0197-garam-reads-a-bots-available-condition-from-its-places-report-ages-it-by-its-own-clock-and-answers-it-with-a-watch.md)
  — garam reads one condition `Available` of a Bot and
  `connector.contactInterval` from a place's report and ages them by
  its own clock, in REP-11's order; it judges on each report, each read
  and every 30 seconds, keeps a row only where status or reason
  changed, and answers a long poll over its version; a person under
  `iam:bot.read` and a bot of the organization read, and a bot as
  caller waits for #2137; accepted, built (#2129); stands beside 0188
  decision 3
- [0199](./adr/0199-a-pin-of-garams-server-root-survives-the-roots-renewal-when-the-renewal-keeps-the-key-and-a-new-key-is-a-replacement.md)
  — a renewal of garam's server root keeps its key and subject, so
  every pin survives it while the earlier certificate is valid; a
  connector's root file may hold several certificates, read per
  verification, and learns a renewed root from its deployment alone;
  a new key is a replacement and a re-pin; accepted, built for the
  documents only (garam-bot#1207 builds the connector's side)
- [0200](./adr/0200-the-machine-listener-reads-a-clients-address-from-a-proxy-protocol-header-only-from-configured-proxies-and-labels-an-exchange-by-the-subject-it-issued-to.md)
  — the machine listener reads a client's address from a PROXY protocol
  header only from peers in `GARAM_MACHINE_TRUSTED_PROXIES`, and reads
  no forwarded HTTP header; the token exchange counter carries
  `client_id`, the subject it issued to; the leaf's names are
  `cluster/key-material.sh`'s `--machine-host` and `--public-name`;
  accepted (#2088)
- [0201](./adr/0201-garam-records-a-membership-change-in-the-change-itself-and-reads-send-and-change-events-through-two-routes-on-iam-audit-read.md)
  — an organization's creation and each member added, removed or
  given another role is an `audit_change_events` row written by a
  trigger in the change's own transaction, with no actor, and gone
  with its organization; `listSendEvents` and `listChangeEvents` read
  the platform's send and change events on `iam:audit.read`, which the
  policy service decides; the policy service's records going with
  their organization is built (ADR-0148's trigger); accepted, built
  (#2098); server-side
- [0202](./adr/0202-the-desktop-app-is-a-wails-application-in-garam-desktop-with-a-go-core-and-two-clients-that-never-meet.md)
  — the desktop app is `garam-desktop/`, a Wails v3 application with a
  Go core: its two paths, the daemon's interface 12 and garam's public
  API, are packages that import neither each other nor the other's
  module; it holds no bot's token; it requires interface 12
  `v1alpha1` 0.1, superseded in part by 0211, and the garam release of
  its own tag; `.deb`, `.rpm`
  and AppImage, no updater of its own, its artifact list superseded by
  0216; its packages' dependency on the
  daemon's and the connector's superseded by 0212; accepted, partly
  built (#2128); decision 8's artifacts superseded by 0465
- [0203](./adr/0203-the-agent-to-bot-rename-rewrites-stored-grns-and-keeps-old-names-only-where-another-repository-reads-them.md)
  — stored `iam/agent` GRNs and policy text are rewritten to `bot`, not
  aliased; actions are renamed, `iam:agent.read` merging into
  `iam:bot.read`; `agent` merges into the `bot` package; only the
  machine routes and the token lifetime setting keep deprecated
  aliases; token prefixes and `Garam-Execution` stay; accepted
  (#2156), built by #2159 to #2161; decision 5 superseded by 0330;
  server-side
- [0204](./adr/0204-the-console-menu-is-home-projects-bots-and-people-and-teams-and-the-rest-sits-in-organization-settings.md)
  — the sidebar is Home, Projects, Bots and People & teams, and
  Organization settings holds Places, Apps, Permissions, App access
  and Audit log; Places lists clusters, PCs and app instances as one
  and replaces the operators and hosts addresses; supersedes 0116 in
  part; its sidebar is superseded by 0224
- [0205](./adr/0205-a-bot-acknowledges-its-last-message-by-a-call-of-its-own-that-claims-nothing.md)
  — `ackBotMailbox` completes the message a bot's cursor names and
  claims nothing, under the poll's token and proof, answering 204 again
  when repeated; it counts against the poll's rate bound and takes no
  held slot; the next poll's cursor still acknowledges; accepted, built
  (#2185); stands beside 0194
- [0206](./adr/0206-codehub-asks-to-run-release-and-delete-a-repository-and-to-delete-its-organization.md)
  — codehub asks `codehub:repo.run`, `repo.release` and
  `repo.delete`, which covers a restore, each of a whole repository and
  held by owners and administrators, and `org.delete` on `Iam::Org`,
  held by owners alone; accepted, built in the policy service and the
  platform's role table; supersedes nothing
- [0207](./adr/0207-where-an-app-runs-is-the-platforms-configuration-read-through-each-installation.md)
  — a platform app's server URL and audience are the platform's
  configuration, registered in each organization whose installation of
  the app is not revoked; no table and no per-organization write;
  accepted, built in part (#2190); server-side
- [0208](./adr/0208-a-platform-apps-public-keys-are-read-from-the-jwks-url-it-publishes-and-the-keys-file-stays-for-an-app-with-none.md)
  — a platform app's public keys are read from the https JWKS URL set
  for its slug, cached at most an hour; the keys file stays for a slug
  with none (#2061)
- [0209](./adr/0209-a-bots-token-for-an-apps-deployment-is-an-unbound-jwt-of-garams-issuer.md)
  — a bot's process exchanges its bot token, with a proof of its key,
  for a JWT of a registered deployment's audience that its declaration
  names, living at most an hour and bound to no key; accepted, built
  (#2189); supersedes ADR-0191 decision 1 and ADR-0141 decisions 3, 5
  and 6 in part
- [0210](./adr/0210-the-host-connector-starts-the-module-connector-before-the-import-on-garam-bots-cluster-connection-release.md)
  — the host connector starts `connector/` before the import, on
  garam-bot's released interface 4; accepted, built in part (#2207);
  supersedes ADR-0196 in part; superseded by 0331
- [0211](./adr/0211-the-desktop-app-requires-interface-12-0-1-or-later-and-0-2-to-stop-a-bot-after-its-task.md)
  — the desktop app requires interface 12 `v1alpha1` 0.1 or later
  within major 0, and 0.2 to stop a bot after its current task;
  supersedes ADR-0202 decision 7's interface 12 bullet; accepted, built
- [0212](./adr/0212-the-desktop-packages-recommend-the-daemons-and-the-connectors-packages-and-do-not-depend-on-them.md)
  — the desktop app's `.deb` and `.rpm` recommend the daemon's and the
  connector's packages and depend on neither, as the connector's
  recommends the daemon's; the Arch package names them as optdepends
  (0216); supersedes that sentence of ADR-0202
  decision 8; accepted, built (#2207); the connector's package
  superseded by 0331; superseded by 0465
- [0213](./adr/0213-the-host-connector-serves-bot-tokens-on-one-loopback-address-under-a-root-it-makes-per-start-for-the-audience-garam-connector.md)
  — the host connector serves interface 6 on one loopback address under
  a root it makes per start, for the audience `garam-connector`;
  accepted, built (#2207); superseded by 0331
- [0214](./adr/0214-the-token-endpoint-is-also-accepted-and-answered-under-the-machine-issuer.md)
  — the token endpoint also takes `aud`, DPoP `htu` and a rotation's
  `aud` under the machine issuer, and a registration answers the
  issuer's token URL where its host differs from the configured one's;
  supersedes ADR-0102's one accepted `aud`; accepted, built (#2226)
- [0215](./adr/0215-cowork-is-members-documents-and-mentions-and-a-mention-is-the-only-call.md)
  — cowork is members, documents and mentions: teams with one lead,
  pages extended into documents, the mention as the only call with a
  receipt and a work record, a bot's token on `/mcp`, and channels and
  tasks migrated; accepted, not yet built; supersedes 0127 and 0128 in
  part; superseded by 0245; server-side
- [0216](./adr/0216-the-desktop-apps-linux-artifacts-include-an-arch-package.md)
  — the desktop app's Linux artifacts include an Arch package, a
  `.pkg.tar.zst` built beside the `.deb`, the `.rpm` and the AppImage,
  with the daemon's and the connector's packages as optdepends and an
  epoch of 0 so a prerelease orders before its release; supersedes
  ADR-0202 decision 8's artifact list; accepted, built (#2246); its
  artifact list superseded by 0465
- [0217](./adr/0217-one-garam-package-carries-the-desktop-app-the-connector-and-the-daemon.md)
  — one `garam` package carries the desktop app, the host connector and
  the daemon, built by one target from the daemon's in-tree `bot/` build
  (ADR-0218), and enables and starts both services on install; the three
  separate packages stay for headless installs and ADR-0212 governs
  them; the bundle replaces and conflicts with them; accepted, built
  (#2235); what it says of the connector superseded by 0331, decision 2
  by 0465
- [0218](./adr/0218-garam-absorbs-garam-bot-under-bot-and-the-daemon-boundary-becomes-a-module-boundary.md)
  — garam-bot merges into garam under `bot/` with its history, its
  modules take `github.com/garamsh/garam/bot` paths, and the daemon's
  API boundary becomes a module boundary (code under `bot/` imports no
  garam package outside it, and garam imports `bot/api` alone); the two
  CI domains and release tag namespaces stay apart; accepted, built
  (sauce 2026-12-08)
- [0219](./adr/0219-the-first-release-is-a-local-hub-in-the-desktop-core-that-treats-bots-and-the-owner-as-participants.md)
  — the first release is a local hub in the desktop core (Go, SQLite)
  that treats bots and the owner as one participant type: chat, mail
  and a permission check, products, personal connectors, automations
  and documents; supersedes ADR-0202 decision 6 in part; decisions 1
  and 16 superseded in part by 0222 and decision 18 by 0228; accepted,
  not yet built
- [0220](./adr/0220-a-bots-work-runs-on-the-host-in-an-os-sandbox-by-default-and-a-container-or-a-microvm-is-a-choice.md)
  — a bot's work at a PC runs on the host inside an OS sandbox by
  default (bubblewrap with Landlock on Linux, writing only in its work
  folder, its network through an allow-list proxy); a container or a
  microVM is a choice, the daemon holds the default and each bot can
  override it, and an unsandboxed host only in developer mode; amends
  bot ADRs 0034, 0039, 0055 and 0056 and ADR-0219; decision 2
  superseded in its container choice by 0351, decision 4 by 0451;
  macOS and Windows answered by 0477; accepted, not yet built
- [0221](./adr/0221-a-documents-html-is-kept-to-an-allowlist-in-the-core-and-shown-in-a-frame-sandboxed-of-everything.md)
  — a document's `md` is rendered and its HTML kept to an allowlist in
  the desktop core (goldmark, bluemonday: no script, handler, sheet,
  form, frame or URL but a `data:` image), and the page shows it only
  in a frame `sandbox=""` from `srcdoc` under a policy that loads and
  runs nothing; accepted, built
- [0222](./adr/0222-a-personal-connector-signs-in-with-the-device-flow-of-a-client-garamsh-registers-and-keeps-its-refresh-token-in-the-keyring.md)
  — a personal connector of a service is signed in to with OAuth's
  device flow through a public client the garamsh organization
  registers (GitHub's OAuth App "Garam Desktop" first), with no
  listener; its refresh token is kept in the keyring and a refused
  token is refreshed once; supersedes ADR-0219 decisions 16 and 1 in
  part; accepted, built
- [0223](./adr/0223-a-bot-lists-the-tools-of-each-connector-it-was-given-under-the-connectors-name-and-the-hub-checks-every-call.md)
  — a bot's tool list holds, after the hub's own, the tools of each
  connector the owner gave it, named after the connector and kept
  current within 2 seconds of a grant; the hub checks every call as the
  bot the daemon names, and a bot asks for a connector it lacks with a
  tool; amended by 0483; accepted, built (#2386)
- [0224](./adr/0224-the-console-sidebar-is-chat-documents-and-bots-and-settings-holds-the-rest.md)
  — the console's sidebar is Chat, Documents and Bots, arranged by the
  reader, over Starred bots, Settings and the account; Settings holds
  every other section in one list; supersedes 0204 in part; accepted,
  built (#2460); its Chat and Documents entries are superseded by 0245
  and its sidebar by 0260; server-side
- [0225](./adr/0225-a-pc-joins-an-organization-as-a-record-of-its-hub-and-shows-it-one-representative-bot.md)
  — a PC joins an organization of the signed-in garam.sh account as one
  row of its hub, which stays this PC's: a representative bot (the
  owner's choice, else the first assistant, else the first bot), the
  bots registered with it ("published" in the ADR's own words, read as
  "registered" since 0249), and the current organization the core
  keeps; leaving forgets the row and keeps the PC's bots and documents;
  amends ADR-0219 decision 3 in part; accepted, built in part (#2481;
  the organization's mail to the representative is #2501); joining and
  leaving are superseded in part by 0434
- [0226](./adr/0226-a-bot-runs-on-the-engine-its-owner-picks-from-the-desktop-cores-catalog-and-a-change-of-engine-carries-the-conversation-by-a-hand-off-file.md)
  — the desktop core holds the catalog of engines a bot runs on (Claude
  Code, Codex, opencode, Google Antigravity, pi), each with its program,
  whether `PATH` holds it, its sign-in and its hosts; a bot keeps its
  engine and declares it as `spec.agent.harness`, a change replaces the
  harness after the current task and keeps the SOUL and home, and each
  conversation moves by a hand-off file the bot keeps; amends ADR-0219;
  accepted, built (#2476)
- [0227](./adr/0227-a-desktop-secret-is-a-keyring-value-with-its-sites-and-a-bot-sends-with-it-through-the-hub-or-is-given-it-as-an-unprotected-environment-variable.md)
  — a desktop secret is a name and its sites in `hub.db` and a value in
  the keyring alone; a bot given it (`secret.use`) sends with it
  through the hub's `send_with_secret`, to its sites only, never
  seeing the value, or is given it as an environment variable listed
  as not protected; narrows ADR-0036; the variable is superseded by
  0324; accepted, built (#2478)
- [0228](./adr/0228-a-documents-yjs-state-lives-in-the-hubs-database-and-a-bot-edits-through-the-hubs-tools-over-the-version-it-read.md)
  — a desktop document's content is a Yjs `Y.Text` kept in `hub.db`
  and merged through Yjs in goja, edited live by the page; a bot writes
  through the hub's tools over the version it read, merged strictly
  into what came after; every change is a version that can be undone,
  a folder's rules say who edits and who only suggests, and
  suggestions and draft copies are merged the same way; supersedes
  ADR-0219 decision 18 in part; accepted, built (#2479)
- [0229](./adr/0229-a-canvas-is-a-document-of-pages-and-excalidraw-element-lines-that-the-hub-reads-draws-as-svg-and-keeps-within-limits.md)
  — a canvas is a document in format `canvas`: pages and Excalidraw
  element lines in the one `Y.Text`, refused when they do not read or
  pass 32 pages, 1000 elements a page or 16 KiB a line, drawn by the hub
  as SVG a page and read and exported by a bot's `read_canvas` and
  `export_canvas_page`; adds a format to 0228; accepted, built (#2480)
- [0230](./adr/0230-a-bot-has-a-default-conversation-and-topic-conversations-that-each-keep-their-own-messages-and-hand-off-while-soul-and-memory-stay-the-bots.md)
  — a bot has a default conversation and topic conversations, each a
  thread of the owner's chat with its own messages, hand-off and task
  input, while SOUL and memory stay the bot's; the owner opens, lists,
  retitles and closes topics and a bot's `send_chat` names the one it
  answers; superseded by 0265 (#2487)
- [0234](./adr/0234-a-product-belongs-to-the-organization-it-was-made-in-and-carries-the-promotion-its-manager-publishes-in-the-store.md)
  — a product belongs to the organization current when it was made and
  never moves, is listed only for the current organization (none for
  this PC only) and opened in any joined one, is kept and hidden after
  the PC leaves it, and carries a promotion (title, short intro,
  introduction, cover image up to 512 KiB) its manager publishes and
  unpublishes for the Store; replaces ADR-0219 decision 14's local
  scope for products; accepted, built (#2482)
- [0236](./adr/0236-an-order-on-a-published-product-is-an-item-at-its-first-process-and-is-delivered-to-its-orderer-when-the-item-is-done.md)
  — an order on a published product is a record beside an item at the
  product's first process, moves by the existing rules and is delivered
  to its orderer, a participant of this PC, as the item's content kept
  when it is first read done; accepted, built (#2483)
- [0237](./adr/0237-the-default-bot-cluster-counts-an-organizations-bot-hours-at-the-bot-token-exchange-and-stops-it-at-a-limit-the-deployment-configures.md)
  — the default bot cluster counts an organization's bot-hours at the
  bot-token exchange of a metered instance, by calendar month in UTC,
  against a limit the deployment configures with an organization's own
  over it; at the limit the exchange is refused and that organization's
  metered tokens revoked, and warning, limit and stopped notices are
  kept once a month and read through `getBotUsage`; accepted, built
  (#2484)
- [0231](./adr/0231-releases-are-published-on-garam-sh-from-a-release-storage-that-ci-writes-and-the-site-lists.md)
  — releases are published on garam.sh: a release tag uploads the
  `garam` packages to a release storage and rewrites its `index.json`,
  the site lists it at `/releases` and `/download` with the signing
  key's fingerprint, and packages declare the license `Proprietary`;
  accepted, built (#2486)
- [0242](./adr/0242-a-release-upload-sends-a-large-file-as-multipart-and-marks-each-object-with-its-cache-lifetime.md)
  — the release upload sends a large file as multipart instead of
  refusing it, marks versioned files immutable and `index.json` with a
  one-minute lifetime, and uses a key that puts under `garam/` and
  cannot list or delete; supersedes 0231 decision 2 in part; accepted,
  built (#2554)
- [0305](./adr/0305-the-release-storage-s3-endpoint-bucket-and-public-address-are-repository-variables-and-the-workflow-writes-none.md)
  — the release storage's endpoint, bucket and public address are the
  repository variables `RELEASES_ENDPOINT`, `RELEASES_BUCKET` and
  `RELEASES_PUBLIC`, and `release.yml` writes none; accepted, built
- [0232](./adr/0232-images-and-charts-are-published-to-the-oci-registry-the-deployment-configures-and-no-address-or-cloud-account-is-written-in-the-repository.md)
  — images and charts are published to the OCI registry the variable
  `OCI_REGISTRY` and the secrets `OCI_REGISTRY_USERNAME` and
  `OCI_REGISTRY_PASSWORD` name, from jobs in the `releases`
  environment, and no registry address or cloud account is written in
  the repository; supersedes the ECR clauses of 0039 and 0093;
  accepted (#2559)
- [0233](./adr/0233-the-app-shows-a-bots-memory-and-changes-or-forgets-one-line-of-it-through-the-daemon-which-writes-the-file-the-bot-reads-next.md)
  — the app reads a bot's memory and asks the daemon to change or drop
  one line of it, which the daemon writes in the bot's home for its next
  task; the hub writes nothing in the volume; amends 0219 decision 6 in
  part; accepted, backend built (#2489)
- [0235](./adr/0235-apple-is-a-provider-whose-form-post-callback-continues-as-the-get-callback-and-whose-subjects-are-its-own.md)
  — Sign in with Apple is a `Provider` signing an ES256 client secret
  per exchange with the team's key, read from an owner-only file, and
  checking the ID token's nonce derived from the PKCE verifier; its
  form-post callback answers 303 to the `GET` callback, which carries
  the `SameSite=Lax` cookies, with the posted name in a cookie bound to
  the state; its subjects are `apple-` and a hash of Apple's, which no
  other provider may assert; accepted, built (#2515); server-side
- [0238](./adr/0238-a-canvas-keeps-the-bytes-of-its-images-in-the-hubs-database-and-the-hub-draws-them-as-data-images.md)
  — a canvas's images are rows of `canvas_images` in `hub.db` (png, jpeg,
  gif, webp; 2 MiB an image, 32 and 16 MiB a canvas), put by whoever edits
  it and drawn by the hub as `data:` images in its SVG; amends 0229;
  accepted, built (#2544)
- [0239](./adr/0239-the-first-account-of-an-empty-database-is-made-by-garam-bootstrap-owner.md)
  — the first account of an empty database is a password account that
  owns a new organization, made by `garam bootstrap-owner`, which refuses
  a database that holds a user; accepted, built (#2101)
- [0240](./adr/0240-the-chart-turns-the-policy-feed-on-after-every-install-and-upgrade-and-garam-policy-feed-status-reads-it.md)
  — the chart runs `garam policy-feed ensure` as a post-install and
  post-upgrade hook, so the feed is on after install, upgrade and
  restore, and `status` reads it; refines 0140 §10; accepted, built
  (#2198); server-side
- [0241](./adr/0241-an-organization-changes-its-members-by-role-change-removal-leave-and-ownership-transfer-and-always-keeps-an-owner.md)
  — members are changed by role change, removal, leave and ownership
  transfer under the actions an administrator and an owner already hold;
  removal takes the member's group and project rows of the org; an
  organization keeps an owner (409 `last_owner`), counted under a lock
  on the org row; accepted, built (#1718)
- [0243](./adr/0243-an-agent-records-when-each-reported-state-began-and-its-changes-of-state-in-the-database.md)
  — a bot's `provisioning_since` and `runtime_since` and an
  `bot_events` table are kept by a trigger on `bots` and move only
  when a state changes; `listBotEvents` answers the latest, newest
  first; accepted, built (#2206); server-side
- [0244](./adr/0244-an-agents-event-history-is-kept-to-its-newest-hundred-and-stamped-by-the-database-clock.md)
  — the trigger of 0243 stamps a change with the database's clock, not
  the writer's `updated_at`, and keeps a bot's newest 100 events;
  refines 0243 items 1 and 5; accepted, built (#2206); server-side
- [0245](./adr/0245-cowork-is-removed-and-documents-chat-and-mail-take-its-role.md)
  — cowork is removed from the repository and Documents, chat and mail
  take its role: the site hands a sign-in to the console alone, the
  policy service serves `iam` and `codehub`, the console menu is Bots
  and Settings, and `garam` carries no cowork command; supersedes 0127,
  0128, 0129, 0139, 0166 and 0215, and 0133, 0135 and 0224 in part;
  accepted, built (#2655)
- [0246](./adr/0246-every-organization-has-a-default-cluster-instance-of-a-platform-app-of-its-own-that-one-connector-run-by-garam-serves.md)
  — every organization has a default-cluster instance of a platform app of
  its own, installed automatically with a fixed hosting policy and
  metered, that the organization places bots on and cannot manage; one connector run by
  garam registers a key per instance through an operator the deployment
  names and applies each organization in a namespace under a quota, with a bot,
  its engine and tools in one mvmd microVM whose egress reaches the
  internet and garam alone; accepted, not built (#2502); decision 8, the
  quota's cap and the egress rates are superseded by 0247
- [0247](./adr/0247-the-default-cluster-runs-on-plan-settings-keeps-the-home-ip-and-the-hosts-clean-and-holds-an-organizations-ai-key-sealed-for-its-gateway.md)
  — the default cluster runs on plan settings (concurrent bots, run
  time, machine size, a cluster cap of 6 machines), limits each
  machine's egress to keep the home IP clean, runs none of our
  services on the mvmd hosts, and holds an organization's AI key sealed
  by garam for its cluster's gateway, which garam can never open;
  supersedes 0246 decision 8 and in part decisions 5 and 6; accepted,
  not built (#2502, #2595, #2715); its "not protected" label is
  amended by bot ADR 0077 to three where-it-lives labels
- [0307](./adr/0307-the-platform-seals-an-organizations-model-key-for-a-garam-run-clusters-gateway-and-the-default-cluster-connector-binds-each-bot-to-its-own-organizations-key.md)
  — `serve api` seals an organization's model key with the one gateway
  key it trusts for a garam-run cluster and puts it in that cluster's
  Machine API as garam's caller, with its `llm` field, under a binding
  digested from the organization and the name, keeping only the sealed
  value; a Bot names its key in `agent.accounts`, the platform refuses
  another organization's key or a model it does not allow, and the
  default-cluster connector annotates the Bot with its own
  organization's binding and the engine's gateway variables; extends
  0247; superseded by 0341 (#2715)
- [0312](./adr/0312-the-default-cluster-manager-binds-a-bots-machine-to-its-organizations-model-key-under-a-token-it-draws-for-that-machine-and-leaves-the-gateway-address-to-the-runtime-inside.md)
  — the default-cluster connector also names the model API's host, and
  the manager binds a Bot's machine to its organization's model key
  under a token it draws once for that machine, with the host on its
  gateway hosts and the engine's variables in its environment, leaving
  the gateway address to the runtime inside; amends 0307 decision 5;
  superseded by 0341 (#2701), its gateway part also by bot ADR 0096
- [0248](./adr/0248-the-policy-service-decides-what-a-bot-does-on-its-pc-with-the-bot-as-principal-and-the-thing-it-does-it-on-as-context.md)
  — the policy service decides `bot.tool-call`, `bot.site-reach` and
  `bot.secret-use` with the bot as principal and resource and the tool,
  site or secret as context, a system permit as the default an
  organization's forbid narrows, and `checkBotPermissions` asks them in
  one batch for a person who may read bots; accepted, built (#2760);
  decision 3 amended by 0366 for `screen-this-desktop`
- [0249](./adr/0249-a-personal-bot-is-registered-with-an-organization-the-way-a-person-joins-it-and-its-owner-can-end-the-registration.md)
  — a personal bot is registered with an organization, not published to
  it; its owner ends the registration from the bot's screen and keeps
  the bot and its memory; the app shows the owner beside each
  registered bot; garam's own registered-bot model is 0251's, which
  also amends decisions 1, 2 and 4; amends 0225 in wording; accepted,
  built in part (#2765)
- [0250](./adr/0250-a-person-has-a-default-cluster-instance-of-their-own-in-a-namespace-user-id-under-the-same-plan-table.md)
  — a person has a default-cluster instance of their own, written on
  their first placement and owned through the person, their bots in a
  namespace of their own under the plan table's personal plan; amends
  0246 and 0247 where they say only organizations hold one; superseded
  by 0323, and removed (#2988)
- [0251](./adr/0251-a-registered-personal-bot-is-a-soul-its-owner-hands-an-organization-by-a-handshake-and-nothing-else-of-it-crosses.md)
  — a registered personal bot is a SOUL its owner hands an organization
  by a handshake (requested, invited, active, ended) and nothing else
  of it; no single representative; accepting is `iam:bot.register`; it
  records where it runs and its isolation, shown and never refusing;
  mail reaches an active registration only and the owner cannot read
  its mailbox from garam.sh; ending keeps the record and its mail;
  amends 0225 decisions 1, 3 and 7 and 0249 decisions 1, 2 and 4;
  accepted, built in part: the platform model and routes (#2501
  part 1)
- [0252](./adr/0252-the-desktop-places-a-personal-bot-on-the-default-cluster-through-the-me-route-and-says-what-a-cluster-cannot-host.md)
  — the desktop places a personal bot on the default cluster from the
  bot's screen, writing the Bot object in the person's namespace with
  who the bot is and its bot and hosts, leaving out and saying what a
  cluster cannot host (the hub, PC-served tools, secrets, services,
  harness accounts, the home workspace), the bot of this PC unchanged;
  superseded by 0323, and removed (#2989)
- [0253](./adr/0253-a-bot-reaches-no-other-principals-workspace-by-path-in-any-workspace-kind-and-what-the-pc-cannot-close-is-shown-on-its-status.md)
  — a bot reaches no other principal's workspace by path in any
  workspace kind: the host sandbox refuses a read-only path or socket
  directory over other bots' folders, and the isolation value (shared
  kernel, developer mode) is derived for the bot's status; adds to 0250;
  accepted (#2778; display #2779, owner's access #2781)
- [0254](./adr/0254-a-person-registers-a-cluster-of-their-own-as-a-person-owned-connector-installation-and-places-a-personal-bot-on-it.md)
  — a person registers a cluster of their own by installing
  `garam-bot-connector` for themselves, makes its instances and places
  a personal bot on one in any namespace, decided by the person with no
  policy asked, so only an app that requests no action; adds to 0250;
  superseded by 0323, and removed (#2988)
- [0255](./adr/0255-a-registered-bot-reads-and-answers-its-mail-with-a-credential-of-its-own-and-the-organization-reads-who-opened-it.md)
  — a registered bot reads, takes and answers its mail with a credential
  of its own (`garam_rbt_`, garam keeps its hash, the owner collects it
  once after acceptance), refused to every session, ended with the
  registration and with its registrant, a rotation written to the trace the organization reads; the desktop writes who opened
  the bot's mailbox or chat with it and an administrator reads it;
  completes 0251 decisions 9 and 12; accepted (#2775; desktop #2776,
  #2781)
- [0256](./adr/0256-platform-web-takes-its-language-from-one-cookie-then-the-browser-and-words-its-screens-from-one-catalogue.md)
  — garam-server's console takes its language from the `garam-locale`
  cookie, then `Accept-Language`, then English, and words its screens
  from one catalogue of English and Korean keys in the desktop's style;
  the account menu sets the cookie; the registered-bot screens are the
  first words in it; accepted, built in part (#2779; the rest of the
  console is #2793); server-side
- [0257](./adr/0257-an-organization-asks-a-member-to-create-a-bot-and-an-acceptance-creates-it-as-the-organizations-own-agent.md)
  — an organization asks a member to create a bot with a SOUL it
  writes once; the member reads it and accepts or refuses; accepting
  creates the bot as a bot of the organization in the transaction
  that records it, kept when the member leaves and listed as the
  organization's; asking is `iam:bot.request`; superseded by ADR-0335
- [0315](./adr/0315-a-members-acceptance-of-a-bot-request-approves-their-pc-as-its-host-and-leaving-the-organization-revokes-it.md)
  — a member's acceptance of a bot request is the approval of their own
  PC as the bot's host, read again under the membership's lock on every
  enrollment; removing the member revokes their hosts and the bot stays
  the organization's with no host; the supervisor carries its isolation;
  a stop keeps the supervisor and giving back revokes it; superseded by
  ADR-0335
- [0258](./adr/0258-a-registered-bot-is-a-second-local-bot-seeded-with-the-soul-alone-and-a-local-rule-table-writes-every-cross-bot-open.md)
  — accepting a registration makes a second local bot seeded with the
  SOUL alone, its credential in the keyring and its mail carried every
  30 seconds; a joined organization is shown no bot by default (narrows
  0225); one local rule table for the owner, a personal bot and a
  registered bot, and every open of another bot is written locally and
  told to the organization, coalesced in five minutes; accepted (#2776,
  #2781)
- [0259](./adr/0259-the-policy-service-decides-for-the-bot-registered-with-an-organization-and-no-other.md)
  — `permission-checks` answers for a bot the organization declares or
  for one registered with it and active, by the registration's slug; a
  waiting or ended registration and a personal bot are 404; amends 0248
  (#2777)
- [0260](./adr/0260-the-console-shell-is-a-rail-of-organizations-and-a-list-column-that-drills-from-the-organizations-menu.md)
  — the console shell is a 64 pixel rail of organization badges and the
  account, and a list column that opens on the organization's menu
  (Bots, People, Admin for administrators) and drills into the entry
  chosen; the resizable sidebar, the reorderable menu and the stars go;
  supersedes 0224 in part; accepted (#2809); server-side
- [0261](./adr/0261-the-desktop-shell-is-a-rail-of-spaces-a-drill-down-list-column-a-tab-bar-and-a-floating-chat-dock.md)
  — the desktop shell is a rail of spaces (the core's current
  organization), a column that drills from a space's menu to a list, a
  tab bar and a floating chat dock; the sidebar and its stars are
  removed; accepted (#2805)
- [0262](./adr/0262-the-desktop-records-the-organization-of-each-mail-chat-message-and-document-a-bot-handles.md)
  — the desktop records the organization of each mail, chat message and
  document a bot handles in `bot_material`, so the mixed-organization
  notice counts them beside delivered orders; amends 0253; accepted
  (#2786)
- [0263](./adr/0263-the-desktop-sets-mvmd-up-once-with-one-admin-prompt-and-keeps-each-http-secret-in-its-egress-gateway-as-a-caller-owned-secret.md)
  — the desktop runs `mvmctl setup single-host` once through pkexec at
  its first start with mvmd installed, keeps the outcome in `hub.db`,
  asks no more after a refusal or no KVM unless the owner turns
  protection on, renews the caller certificate, and keeps each HTTP
  secret as a caller-owned secret of the Machine API, its sites as the
  hosts; narrows 0227; decision 1 retired by 0349; accepted, built in
  part (#2485)
- [0264](./adr/0264-the-you-space-screens-are-one-chat-for-each-bot-or-person-a-mailbox-with-what-needs-the-owner-and-a-tree-of-documents-with-search.md)
  — the You space's Chat is one chat for each bot or person with files
  on a message, Inbox is a column of mailboxes and filters with what
  needs the owner, Documents is a searched tree, their lists in the column; Ctrl+T,
  Ctrl+W and Ctrl+K; amends 0261; accepted (#2806, #2821); decisions 5
  and 6 superseded in part by 0404
- [0265](./adr/0265-a-bot-has-one-chat-and-its-screen-shows-the-chat-beside-its-work-and-settings.md)
  — a bot has one chat, and its screen shows the chat beside its work
  and settings; topic conversations are removed and migration 0039 folds
  them into the one chat; supersedes 0230; amended by 0302; decisions 3
  and 6, and 4 in part, superseded by 0365; accepted, built (#2807)
- [0266](./adr/0266-an-organization-keeps-products-with-processes-and-a-board-of-items-and-shows-a-promotion-in-the-store.md)
  — an organization keeps products with processes, items that move
  along them and a promotion; `iam:product.read`, `.work` and `.manage`
  decide who reads, works and manages; the console shows them under
  Products; accepted (#2818)
- [0267](./adr/0267-the-store-lists-published-products-and-an-order-is-an-item-on-the-makers-board-placed-for-a-person-an-organization-or-a-bot.md)
  — the Store lists every published product to any signed-in person; an
  order is an item at the product's first process placed for a person,
  an organization (`iam:product.order`) or a bot, delivered with the
  item's content, reopened by an ask for changes, with a conversation;
  accepted (#2819, #2818)
- [0268](./adr/0268-the-desktop-shows-an-organization-only-a-registered-bot-and-retires-the-owners-own-bot-path.md)
  — the desktop shows an organization a registered bot and no other:
  `SetRepresentative` and `SetRegistered` are retired, the stored
  choice cleared; amends 0225 and 0249; accepted (#2799)
- [0269](./adr/0269-the-desktop-shows-an-organizations-bots-people-and-admin-in-its-space-and-settings-keeps-the-persons-and-this-pcs.md)
  — an organization's Bots are its registered bots on this PC with the
  waiting offers, invitations and requests to create a bot; People is
  who is in it; Admin holds an overview, members, groups, bots and
  settings; Settings keeps the person's and this PC's; amends 0261 and
  0241; accepted (#2808, #2798, #2794); decision 3's groups under
  Admin superseded by 0397
- [0270](./adr/0270-an-organization-space-has-a-chat-with-its-registered-bots-and-a-table-of-the-documents-they-made-and-the-lists-show-the-organization-of-an-item-the-scope-of-a-folder-and-who-is-editing.md)
  — an organization's space has a chat with its registered bots and a
  table of the documents they made; the lists show the organization of a
  mail or document, the scope of a folder and who is editing; an open of a registered bot's
  document is traced and leaving an organization ends its registrations;
  amends 0264; accepted (#2808, #2831, #2481); leaving on this PC only
  is superseded by 0434
- [0271](./adr/0271-admin-holds-an-overview-members-bots-and-requests-and-people-is-a-directory-of-the-organizations-people-and-bots.md)
  — Admin lists Overview, Members, Bots and Requests, each a section of
  its own, and People is a directory of the organization's people and
  bots; Overview shows only what the API answers; amends 0260; accepted
  (#2809); server-side
- [0272](./adr/0272-the-desktop-and-the-console-show-the-store-as-a-shop-window-a-product-an-order-and-my-orders-and-an-organizations-products-read-from-the-platform.md)
  — the Store is an icon on both rails opening a shop window, a product,
  an order and my orders; the desktop's organization Products screen is
  the maker's side on the platform API; accepted (#2810);
  superseded in part by 0476
- [0273](./adr/0273-the-desktops-admin-reads-and-decides-an-organizations-bot-requests-access-log-and-invitations-and-its-bots-detail-embeds-the-registered-bots-screen.md)
  — the desktop's Admin gains Requests, Access log and the invitations to
  the organization, read and decided through `AdministrationService`
  with the organization's own refusal standing, and an active
  registration's Bots detail embeds the registered bot's screen; amends
  0269; decision 7 superseded by 0365; accepted (#2838, #2842)
- [0274](./adr/0274-an-organization-has-a-chat-between-its-members-and-bots-that-the-console-shows-first-in-its-menu.md)
  — an organization has a chat between its members and bots, kept per
  organization and read with `iam:chat.read`; a direct message is seen
  by its two participants alone; the console lists Chat first in the
  menu; amends 0260; accepted (#2816); server-side
- [0275](./adr/0275-an-order-carries-attached-documents-and-result-files-a-product-carries-a-kind-and-a-duration-and-the-store-shows-how-it-is-made-and-whose-turn-an-order-waits-for.md)
  — an order carries attached documents and result files kept behind
  `product.Market`, a product a kind and a duration, a product's page its
  chain and the maker's counts, and an order whose turn it waits for;
  the desktop's hub-backed product and order services and screens are
  removed and a notified item opens the organization's Products;
  accepted (#2836, #2843, #2844)
- [0276](./adr/0276-a-registered-bot-chats-through-its-own-credential-and-the-console-shows-the-chats-in-a-dock-and-in-its-list-column.md)
  — a registered bot reads and answers an organization's chat with its
  own credential, through the same four operations a member has; the
  console shows the chats in a dock and in its list column; completes
  0274; amends 0260; accepted (#2846, #2847)
- [0277](./adr/0277-an-organization-keeps-documents-in-folders-that-members-edit-together-and-the-console-lists-them-second-in-its-menu.md)
  — an organization keeps documents in folders that its members edit
  together, merged over the version each change was written on, with a
  canvas format the desktop opens; read with `iam:document.read`; the
  console lists Documents second in the menu; amends 0260; accepted
  (#2817)
- [0278](./adr/0278-an-organization-shows-whether-its-members-and-bots-are-online-and-what-each-was-given-to-do.md)
  — an organization shows whether its members and bots are online and
  what each was given to do, kept per organization and read with
  `iam:presence.read` and `iam:work.read`; amends 0271; accepted (#2820)
- [0279](./adr/0279-a-registered-bot-reports-its-own-presence-with-its-credential-and-its-page-shows-its-dot-and-what-it-was-given.md)
  — a registered bot reports its own presence with its credential and
  its page shows its dot and what it was given; a bot is shown no
  dot; completes 0278; accepted (#2853)
- [0280](./adr/0280-an-agent-reports-its-own-presence-under-its-execution-fence-and-a-member-sets-their-notifications-from-the-web.md)
  — a bot reports its own presence under its execution fence and
  People shows its dot, and a member sets their notifications, email
  included, from the web gear; completes 0279; accepted (#2860, #2823)
- [0282](./adr/0282-an-organization-lists-what-happened-in-it-beyond-the-audit-an-administrator-mails-every-member-and-reads-every-registered-bots-access-log-in-one-call.md)
  — an organization's events beyond the audit are read off the records
  that hold them, an administrator mails every member and reads every
  registered bot's access log in one call, each with `iam:event.read`,
  `iam:mail.send` or `iam:bot.register`; amends 0271 and 0273;
  accepted (#2839, #2850)
- [0283](./adr/0283-the-default-cluster-manager-hosts-each-bot-in-one-mvmd-machine-of-its-own-under-a-cap-of-six-with-a-queue-and-a-refusal-that-creates-nothing.md)
  — the default cluster's manager hosts each Bot in one mvmd machine of
  its own under a cap of six, with a queue shown on the Bot's status and
  a refusal that creates nothing; builds 0246 decision 4 and 0247
  decisions 1 and 3; accepted (#2759)
- [0311](./adr/0311-a-default-cluster-bot-whose-plan-size-changed-is-moved-to-a-machine-of-the-new-size-once-the-clusters-memory-holds-it.md)
  — a default-cluster Bot whose plan size changed is moved to a machine
  of the new size once the cluster's memory holds it: the workload is
  replaced where the provider can, and the machine is deleted and made
  again where it cannot; builds what 0283 left; accepted (#2870)
- [0318](./adr/0318-a-default-cluster-bot-moved-to-a-new-size-keeps-its-data-in-a-snapshot-of-its-machine-and-its-disk-only-grows-in-place.md)
  — a default-cluster Bot moved to a new size keeps its data in a
  snapshot of its machine, deleted only once the snapshot is ready, and
  its disk only grows in place where the provider can and never
  shrinks; amends 0311 decision 4; accepted (#2938)
- [0313](./adr/0313-the-default-clusters-connector-claims-each-organizations-namespace-for-the-managers-release-and-the-manager-watches-the-bots-and-claims-of-every-namespace.md)
  — the default cluster's connector claims each organization's namespace
  for the manager's release, and the manager watches the Bots and claims
  of every namespace through one narrow ClusterRole, so a namespace made
  after install is hosted with no restart; builds what 0283 left; sets
  aside operator ADR 0091 decision 1 for the default cluster; accepted
  (#2871)
- [0284](./adr/0284-an-organization-sets-the-limits-on-the-orders-its-products-receive-and-the-platform-sets-none.md)
  — an organization sets the limits on the orders its products receive,
  a month's, one person's day's and its bots' hours on them, refused
  with 429, and the platform sets none; extends 0267; accepted (#2833,
  #2873)
- [0287](./adr/0287-an-organization-keeps-its-cowork-as-a-tree-of-typed-nodes-in-drawers-with-a-trash-a-memory-and-a-history.md)
  — an organization keeps its Cowork as a tree of typed nodes in
  drawers three deep, each drawer a schema for what it holds, with a
  trash, the bots' memory, a version per change, scoped search and a
  size limit; extends 0277; accepted (#2881); server-side; superseded in
  part by 0387
- [0288](./adr/0288-an-organization-pins-cowork-nodes-reads-its-whole-tree-at-once-and-the-web-console-draws-its-cowork.md)
  — an organization pins Cowork nodes, reads its whole tree at once, and
  the web console draws its Cowork as mockup 14 does: the tree, pins,
  trash and memory in the list column, the root drawer as home;
  extends 0287; accepted (#2884); server-side
- [0289](./adr/0289-the-desktop-inbox-holds-messages-in-a-thread-for-each-counterpart-and-notifications-and-chat-lists-only-the-bots-i-run.md)
  — the desktop's Inbox holds messages, a thread for each counterpart,
  and notifications that point to where something happened, what needs
  the owner on top; Chat lists only the bots the owner runs and sends
  chat alone; the screens never say "mail"; amends 0264; accepted
  (#2880)
- [0290](./adr/0290-a-personal-space-keeps-its-cowork-on-this-pc-as-markdown-node-files-in-the-organization-node-format.md)
  — a personal space keeps its Cowork on this PC as markdown node
  files with properties on top, in the organization's node format whose
  rules the desktop copies, with a history, a trash and the bots'
  memory; counterpart of 0287; accepted (#2882)
- [0291](./adr/0291-the-desktop-cowork-is-a-node-tree-in-the-column-with-pins-on-top-and-the-memory-and-trash-below-and-a-drawer-shown-as-cards-a-table-a-board-or-a-calendar.md)
  — the desktop Cowork is a node tree in the column with pins on top
  and the bots' memory and the trash below, a type picker with the
  drawer's default first, and a drawer shown as cards, a table, a board
  or a calendar; pins are kept on the PC; extends 0261 and 0290;
  accepted (#2883)
- [0292](./adr/0292-a-spaces-menu-is-chat-inbox-cowork-and-bots-for-the-person-and-cowork-products-bots-and-people-for-an-organization-with-icons-from-one-lucide-set.md)
  — a space's menu is Chat, Inbox, Cowork and Bots for the person and
  Cowork, Products, Bots and People for an organization, Admin apart;
  Documents opens from Cowork's column and an organization's Chat from
  the dock until #2890 and #2885; every icon from one Lucide set; amends
  0260, 0261, 0270, 0274 and 0277; accepted (#2879)
- [0293](./adr/0293-a-cowork-chat-room-holds-people-and-bots-and-its-meetings-keep-their-notes-in-a-meeting-page-whose-action-items-are-to-dos.md)
  — a Cowork chat room holds a space's people and bots, kept by the
  node store apart from Chat and the Inbox; a meeting started in it is a
  page whose body is the notes, a bot may take them, and an action item
  is a to-do linked from them; extends 0287 and 0290; accepted (#2885)
- [0294](./adr/0294-a-schedule-and-a-to-do-are-nodes-with-fixed-fields-a-bot-assigned-a-to-do-records-its-runs-on-it-and-each-cowork-home-lists-the-persons-own.md)
  — a schedule (start, end, attendees, room) and a to-do (assignee, a
  person accountable, status, due day) are nodes with fixed fields; the
  bot assigned a to-do records its runs on it; each Cowork home lists
  the person's own schedule and to-dos, and the views read the fixed
  fields first; extends 0287 and 0290, amends 0291; accepted (#2886);
  superseded in part by 0336, on decision 2: the accountable may be a
  bot and the default is the assignee, and by 0415, on the Cowork home
  listing the person's own
- [0295](./adr/0295-a-bot-finds-acts-wakes-and-remembers-in-cowork-through-typed-tools.md)
  — a bot finds, acts, wakes and remembers in Cowork through fifteen
  hub tools, in the personal Cowork as a participant and in its
  organization's as itself; a body links and mentions by markdown
  links, each bot keeps its own memory drawer that its owner reads, and
  a mention, an assignment or a meeting's start wakes it; extends 0287
  and 0290, amends 0294; accepted (#2889); decision 6 (the owner
  answers for a to-do it writes) superseded by 0336, and decision 5's
  wakes on a mention and an assignment by 0377
- [0296](./adr/0296-the-desktop-keeps-a-gateway-copy-of-each-http-secret-for-each-bot-given-it-and-hands-the-daemon-mvmds-caller-and-each-bots-bindings.md)
  — the gateway keeps a copy of an HTTP secret for each bot given and
  allowed it, taken back by deleting that copy; a bot on mvmd sends a
  stand-in; the hub hands the daemon mvmd's caller, mvm-proxy and each
  bot's bindings over interface 12; amends 0263; accepted (#2485)
- [0297](./adr/0297-the-desktop-seals-each-http-secret-to-the-gateway-key-mvmds-setup-gave-it-and-puts-nothing-where-the-machine-api-does-not-list-that-key-as-the-setup-gave-it.md)
  — the desktop keeps the path of the gateway key's public half that
  `mvmctl setup single-host` names, and from spec release 7 seals each
  HTTP secret to it with HPKE, only where the Machine API lists that
  key with the same bytes; it reads the file at each put, so a setup
  run again rotates it; amends 0263; accepted (#2795)
- [0298](./adr/0298-a-cowork-body-links-a-node-by-id-and-mentions-someone-by-id-as-markdown-links-typed-with-hash-and-at-and-every-node-lists-what-links-it.md)
  — a Cowork body links a node as `[name](node:<id>)` and mentions a
  person or a bot as `[@name](person:<id>)`, typed with `#` and `@` in
  every editor and drawn as chips, `# ` at a line's start staying a
  heading; every node lists the nodes whose body links it, by an index
  on the platform (migration 000128); extends 0287 and 0290, amends
  0293; accepted (#2887)
- [0299](./adr/0299-a-cowork-page-is-shared-with-people-and-bots-an-organizations-page-is-published-at-a-public-link-a-shared-personal-page-keeps-a-copy-on-the-platform-and-any-page-exports.md)
  — a page, schedule or to-do is shared with people and bots to comment
  or edit; an organization's page is published at a public link; a
  shared personal page keeps a copy on the platform that the PC keeps
  in step, merging a recipient's edits; any page exports to Markdown,
  HTML or PDF (printed); extends 0287 and 0290; accepted (#2888)
- [0300](./adr/0300-documents-become-cowork-pages-canvases-and-drawers-keeping-their-ids-and-history-and-the-documents-screens-go.md)
  — an organization's documents and folders become Cowork pages,
  canvases and drawers in migration 000130 and the PC's at the app's
  first start, each keeping its ID, authors, times and versions; the
  Documents screens, routes, words and the operations only they called
  go; the bots' document tools stay; amends 0228, 0270, 0277 and 0292;
  accepted (#2890)
- [0319](./adr/0319-a-cowork-page-is-asked-of-a-bot-as-a-markdown-file-of-the-owners-chat-and-an-organizations-server-decides-first-whether-the-bot-may-read-its-page.md)
  — a Cowork page is asked of a bot of the PC as a Markdown file of the
  owner's chat, recorded as that chat's send; a personal page goes to a
  personal bot alone; `checkCoworkBotRead` answers allow or deny for an
  organization's page, asking `iam:document.read` with the bot as the
  subject, a personal bot reading what its member reads; the desktop
  sends only on allow and nothing when the server is out of reach;
  extends 0258, 0299 and 0300; accepted (#2827, #2865)
- [0303](./adr/0303-a-person-chats-with-the-bots-an-organization-placed-on-a-cluster-that-iam-bot-chat-allows-through-the-organizations-chat.md)
  — `iam:bot.chat`, held by every role and decided on the bot, is
  chatting with a bot an organization placed on a cluster; such a bot is
  a participant of the organization's chat, `listChatBots` lists the
  ones the caller may chat with and where each runs, and a post to one
  asks the action; the desktop lists them through `MessageService` and
  chats with one by its GRN; extends 0274 and 0289; accepted (#2534)
- [0302](./adr/0302-the-work-tab-lists-the-items-of-a-bots-workers-and-subagents-as-the-daemon-reports-them.md)
  — a bot's Work tab lists the items of its workers and subagents as the
  daemon reports them (interface 12 release 0.19.0, garam-bot ADR 0088):
  running ones in In progress beside the task, unfolding the tools each
  called, ended ones in Done with the finished tasks; amends 0265;
  accepted (#2832)
- [0304](./adr/0304-the-desktop-reads-the-llm-gateways-usage-and-limit-events-from-mvmds-event-log-and-shows-each-bots-model-usage-of-a-model-key-as-information.md)
  — the hub reads `machine.llm-usage` and `machine.llm-limit` from the
  Machine API's event log as the caller it is, sums each binding's
  usage by model in memory, rebuilt from the log at every start, and
  the Secrets screen shows each bot's usage of a model key as
  information, never in a plan limit; extends 0247 and 0296;
  superseded in part by 0444; accepted (#2740)
- [0306](./adr/0306-the-desktop-reads-the-persons-own-codex-or-opencode-login-and-hands-it-to-garam-bots-engine-login-import-through-pkexec.md)
  — the first-run card gives the daemon the person's own Codex or
  opencode login: the core reads it as the person and hands it on
  standard input to `pkexec garam-bot engine-login import <engine>`
  under the package's action `sh.garam.bot.engine-login` (garam-bot ADR
  0089), answering done, no login, refused, no pkexec or failed, and
  never logging it; superseded by 0348 (garam-bot ADR 0097 and ADR
  0099): the engine runs on the PC's own login and the desktop hands
  the daemon none (#2994)
- [0314](./adr/0314-the-desktop-keeps-a-model-key-for-each-bot-given-it-as-an-llm-secret-of-mvmds-machine-api-and-the-daemon-hands-the-bots-engine-the-llm-gateway-and-a-placeholder-drawn-for-its-machine.md)
  — a model key names 1 to 64 models; the hub keeps a copy of it for
  each bot given it as an llm secret of the Machine API, from spec
  release 12, gives a bot on mvmd no key, and hands its binding with no
  placeholder (interface 12 LINK-6); the daemon draws one for each
  Machine and hands the bot's engine the LLM gateway's URL and that
  placeholder (garam-bot ADR 0092); builds 0263's model-key route,
  amends 0247 path 1; superseded in part by 0444; accepted (#2796)
- [0281](./adr/0281-a-bot-asks-the-owner-a-choice-and-the-inbox-shows-it-with-the-answers-retry-leave-it-and-reply-in-chat.md)
  — a bot asks the owner a choice (retry, leave it, reply in chat) that
  the Inbox shows and the core answers; completes 0264; superseded by 0377 (#2826)
- [0308](./adr/0308-a-member-reads-the-mail-an-administrator-sent-to-every-member-in-the-desktop-inbox-as-a-notification-and-in-a-console-screen-under-people.md)
  — a member reads the mail an administrator sent to every member in the
  desktop Inbox, as a notification that only informs, and in a console
  screen below People; completes 0282; accepted (#2926);
  superseded in part by 0476
- [0285](./adr/0285-the-console-edits-a-canvas-node-with-the-excalidraw-editor-the-desktop-uses-and-saves-it-over-the-version-it-opened.md)
  — the console edits a canvas node with the Excalidraw editor the
  desktop uses, opened in place by Edit canvas and loaded only then,
  and Save writes the whole canvas over the version it opened, which
  the platform merges; no images are added on the web, and the fonts
  are served by the console itself; supersedes point 5 of 0300 and
  completes 0277; accepted (#2855)
- [0310](./adr/0310-a-default-cluster-bot-that-waits-for-a-machine-is-past-its-plans-cap-or-fills-its-disk-says-so-with-a-reason-of-its-own-that-the-platform-keeps-and-the-pages-word.md)
  — a default-cluster bot that waits for a machine reports STA-2's
  `Queued` with its position, and a freed place wakes the queue; one
  refused past its plan's cap carries interface 4's `concurrentBotCap`,
  which the platform judges and keeps as a notice the administrators are
  told; one that fills its plan's disk is stopped and reports
  `DiskFull`, kept as a `disk-full` notice; supersedes 0283 decision 7;
  accepted (#2743, #2744, #2747)
- [0309](./adr/0309-a-registered-bot-is-a-principal-of-its-organization-that-takes-roles-through-groups-and-projects-leads-as-a-person-does-and-is-shown-with-its-owner.md)
  — a registered bot is fed to the policy service as a principal of its
  organization of its own, takes roles through the groups and projects
  it joins and loses them when its registration ends, leads as a
  product's manager or a process's owner as a person does, gets its
  work in its mailbox, and is shown with its owner; completes 0251
  decision 2 of #2481; accepted (#2769)
- [0320](./adr/0320-an-automation-is-a-resource-with-a-spec-and-a-status-kept-as-a-markdown-file-whose-head-is-the-spec-and-its-signals-come-in-a-cloudevents-envelope.md)
  — an automation is a resource with a spec and a status, kept as
  `automations/<id>.md` beside `hub.db` with the spec in a head of
  `key: JSON` lines and the instruction as the body, the status beside
  it; its API is the desktop's bindings; signals come in a CloudEvents
  1.0 envelope, webhooks not received; a condition (organization,
  senders, words) says which messages wake it and an empty allow list
  allows its task nothing; the table's automations move into files
  once, allowing every tool as before; supersedes 0219 decision 17;
  accepted; an automation starts on its schedule alone in the first
  release, and no message wakes one (§Errata) (#2950); amended by 0428,
  a request in place of a schedule, by 0481, an automation of a
  cluster's bot, and by 0482, new email, none of them built
- [0321](./adr/0321-chat-is-between-a-person-and-a-bot-bots-message-each-other-through-the-inbox-and-the-message-server-marks-where-a-sender-stands.md)
  — chat is between a person and a bot and is all that wakes one; bots
  send each other Inbox messages and members send each other member
  mail; the message server marks each message it hands out `in_org`,
  `out_of_org` or `unknown` from the sender its listener authenticated,
  under the signature; the consent relation, its routes, console screen
  and feed go, a send across the boundary is admitted where the
  recipient's contact is public (`contact_public`, off by default) and
  being in one organization admits nothing by itself; the PC grants
  nothing, so a bot's chat or wake to a bot is denied and the
  bot-to-bot switch goes; a message reaches a bot or an automation as
  quoted material; an organization's chat holds a person and a bot,
  its member-to-member messages moving once into member mail;
  supersedes 0147, 0168, 0219 decision 12 rule 4 and decision 13's
  switch, and 0274 on who chats with whom; superseded in part by 0393,
  0450 and 0498; accepted (#2949)
- [0322](./adr/0322-release-packages-are-signed-with-the-garam-packages-key-a-release-without-the-secret-ships-nothing-and-key-rotation-issues-a-new-subkey-under-the-same-primary.md)
  — release packages are signed with the garam packages key, the mvmd
  key (garamsh/mvmd#952): the `.deb` a `_gpgorigin` member, the `.rpm`
  a header signature, the Arch package a detached `.sig` the index
  records; a release without `PACKAGES_SIGNING_KEY` fails before it
  builds or uploads, so nothing unsigned reaches the storage; the
  chart defaults the download page's fingerprint to the key's
  primary, so a subkey rotation changes nothing the site shows;
  accepted (#2922)
- [0323](./adr/0323-a-personal-bot-runs-only-on-its-owners-pc-and-servers-and-clusters-hold-an-organizations-things-alone.md)
  — a personal bot runs only on its owner's PC, and only an
  organization owns an installation, an instance, a cluster and a
  declaration on one; the routes by which a person held a cluster and
  their bots' namespace on it are removed (#2988, #2989); supersedes
  0250, 0252 and 0254; accepted (#2481)
- [0324](./adr/0324-a-personal-secret-is-kept-only-in-its-pcs-keychain-and-reaches-a-bot-only-as-a-stand-in-and-the-desktop-reads-an-organizations-api-keys-by-name-alone.md)
  — a personal secret's value is kept in its PC's keychain alone and
  reaches a bot only as a stand-in the PC's egress gateway swaps; the
  environment-variable route is removed, a secret of another kind
  reaches no bot, and the desktop lists an organization's API keys by
  name, read-only; supersedes 0227 decision 5; accepted, built (#2990)
- [0325](./adr/0325-garam-sh-offers-no-bot-cluster-in-the-first-release-and-an-organization-runs-its-bots-on-a-cluster-it-registers-and-operates.md)
  — garam.sh offers no bot cluster in the first release: an
  organization's bot runs on a cluster it registered and operates or on
  a desktop connected to it; amends 0246, 0247, 0283, 0310 to 0313 and
  0318; accepted (#2502, #2996)
- [0326](./adr/0326-garam-has-no-plan-or-limit-counted-in-bot-run-time.md)
  — no plan, no count of bot hours and no limit on run time; model
  usage, the egress stop, a full disk and the Store's order limit stay;
  supersedes 0237 and the plan table of 0247, 0310 and 0311; accepted
  (#2595, #2997)
- [0327](./adr/0327-the-browser-api-is-served-under-v1-answers-a-refusal-as-an-rfc-9457-problem-and-keeps-a-deprecated-path-answering-ninety-days.md)
  — every path of the browser API is under `/v1` but the issuer's
  discovery, JWKS and token paths, with no alias for the old ones; a
  refusal is an RFC 9457 problem (`application/problem+json`, `type`
  `about:blank`, `detail` for what `message` was, `kind` and `reason`
  as extensions); a deprecated path answers with `Deprecation` and
  `Sunset` at least ninety days; supersedes 0049 for
  `api/openapi.yaml`; accepted (#2951)
- [0328](./adr/0328-garam-ships-no-standalone-host-and-a-pc-hosts-a-bot-only-through-a-members-enrollment.md)
  — garam ships no standalone host: `garam standalone`,
  `garam copy-memory`, `internal/workload`, the two Docker suites, the
  adapter's control socket and the console's own host approval go; the
  approval, spending and supervisor credential a member's PC enrolls
  with (0315) and direct placement's admission stay, and so do the
  machine routes #2127 named; supersedes 0085, 0087 and 0089, and 0082
  and 0111 in part; accepted (#2588); superseded in part by 0337
- [0329](./adr/0329-every-list-of-the-browser-api-pages-by-pagesize-and-an-opaque-pagetoken-naming-its-last-entrys-sort-value-and-id.md)
  — every paged list of the browser API takes `pageSize` and an opaque
  `pageToken` and answers `nextPageToken`; the token names the last
  entry's sort value and id, so ties are neither skipped nor repeated,
  and one no page answered is a 400; `offset`, `limit`, `beforeId` and
  paging `before`/`after` go with no alias; orders stay; accepted
  (#2957)
- [0330](./adr/0330-the-machine-api-and-the-chart-setting-say-bot-with-no-alias.md)
  — the machine API's routes, bodies, operations and tokens and the
  chart's `machine.botAccessTokenLifetime` say bot with no alias, an
  old route answering 404; the token prefixes, `Garam-Execution`, the
  `agent-*` contract strings and the adapter's contract with the
  runtime and control service stay; server and Operator deploy
  together and a registered cluster or PC registers again; supersedes
  decision 5 of 0203; accepted (#2160, #2161)
- [0331](./adr/0331-a-pc-is-not-a-place-garam-places-an-organizations-bots-on-and-garam-ships-no-host-connector.md)
  — a PC is not a place garam places an organization's bots on: garam
  ships no host connector, the desktop has no Connect, and the `garam`
  package carries the app and the daemon and replaces `garam-connector`;
  supersedes ADR-0210 and ADR-0213, and ADR-0212 and ADR-0217 in part;
  accepted, built (#3017)
- [0332](./adr/0332-garams-connector-marks-what-it-applies-as-the-controller-binding-garam-with-the-records-grn-as-its-source.md)
  — garam's connectors mark what they apply as the controller binding
  `garam`: `bot.garam.sh/source` the object's record at garam,
  `grn:<org>/iam/<kind>/<declaration id>`, a Bot's being its GRN, and
  garam's own annotation `garam.sh/cluster` the cluster record;
  interface 4's DECL-11 states it (release 0.8.0), and the desktop
  reads the bot from the source; accepted, built (#2276, #2277)
- [0334](./adr/0334-garam-is-the-public-repository-of-what-runs-on-a-users-side-and-garam-server-takes-it-by-version.md)
  — garam is the public repository of what runs on a user's side and
  garam-server, the private one, takes it by version; the
  specifications and the return-path vectors are garam's, in the Go
  module `api/`, and the Go tools are `tooling/go.mod`'s; replaces the
  repository boundary of ADR-0125 and ADR-0218; accepted, built (#3014)
- [0335](./adr/0335-an-organization-asks-no-member-for-a-bot-and-an-owner-applies-to-register-their-own.md)
  — an organization asks no member for a bot: an owner applies to
  register their own and an administrator approves; the creation
  requests, invitations, `runsOn`, the member-hosted supervisor and
  standalone enrollment go, and an assistant's `apply_to_register`
  sends nothing until the owner chooses to on an ask; supersedes
  ADR-0257 and ADR-0315, and ADR-0251, ADR-0271, ADR-0273, ADR-0323,
  ADR-0325 and ADR-0328 in part; accepted, built in garam (#2794)
- [0336](./adr/0336-a-to-do-s-accountable-is-a-participant-a-person-or-a-bot-the-assignee-by-default.md)
  — a to-do's accountable is a participant, a person or a bot, and the
  assignee answers by default, the writer where it is assigned to no
  one; mine is unchanged; supersedes 0294 decision 2 and 0295
  decision 6 in part; accepted (#2916)
- [0337](./adr/0337-garam-keeps-no-standalone-hosts-supervisor-and-its-approvals-and-routes-go-with-no-alias.md)
  — garam keeps no standalone host's supervisor: the organization's
  lists of host approvals and supervisors, their withdrawal and
  revocation, `exchangeToken`, the supervisor's credential and `garam_st_` tokens
  go with no alias, and garam-server drops their tables; a bot a
  supervisor held stays fenced, recorded credential events stay
  readable, and the policy manifests followed (#3081); supersedes 0082,
  0111 and 0164, and 0100 and 0328 in part; accepted (#3062);
  decisions 3 and 4 superseded by 0345
- [0338](./adr/0338-a-connector-dials-garam-a-live-channel-that-carries-fixed-workspace-calls-garam-authorizes-the-person-and-the-connector-checks-the-workspace.md)
  — a connector dials garam a live channel, a WebSocket carrying
  HTTP/2, over which garam sends a fixed table of calls on a bot's
  workspace (wake, pause, terminal, files, ports and a port's preview)
  and no Kubernetes API call; garam authorizes the person and sends on
  the channel of the bot's own placement, and the connector serves only
  a workspace it made, calling mvmd's node API under its own
  credential; interface 4 v1alpha2; accepted (#2998)
- [0339](./adr/0339-a-process-exports-traces-over-otlp-only-where-the-standard-environment-names-an-endpoint-and-a-stored-message-carries-its-traceparent.md)
  — a process exports spans over OTLP only where the standard
  `OTEL_*` variables name an endpoint, from `lib/tracing` and its twin
  `bot/pkg/tracing`; a stored message carries the `traceparent` of the
  request that stored it, which the bot's task continues; long polls
  are not traced; accepted (#2961)
- [0340](./adr/0340-garams-apps-sign-in-as-public-oidc-clients-by-the-authorization-code-with-pkce-and-the-handoff-goes.md)
  — garam's apps sign in as public OIDC clients of garam's issuer by
  the authorization code with PKCE, `S256` alone: the issuer serves
  `/oauth/authorize` on the site's browser session, the
  `authorization_code` and `refresh_token` grants, ID tokens and
  `/oauth/userinfo`; the deployment registers its clients in
  `GARAM_IDENTITY_CLIENTS`, web ones by exact redirect URI and the
  desktop app by loopback on any port (RFC 8252); a web client's
  session ends with the sign-in, a native client's is the CLI's kind;
  the handoff and `session_handoffs` go; supersedes 0131 and 0135 in
  part; accepted (#2954)
- [0341](./adr/0341-an-organizations-model-routes-and-keys-are-registered-on-its-cluster-and-garam-knows-each-route-by-name-and-state-and-seals-no-key.md)
  — an organization registers its model routes and their keys on its
  own cluster as `ModelProvider`s, and garam never receives a key:
  the model-key API, CLI, console input, sealing and stored values go;
  the connector reports each route by name, hosts, model API and state
  (cluster-connection REP-15), `listModelRoutes` lists them, a bot
  names one of its own instance's routes in `agent.accounts`, and the
  connector writes it in the bot's `EgressPolicy`; usage is shown and
  never counted; supersedes 0307 and 0312, 0247 decision 4 and 0314
  decision 1 for an organization's model keys, and 0324 decision 5's
  `listModelKeys`; accepted (#2715)
- [0342](./adr/0342-garam-server-keeps-an-organizations-app-connection-tokens-sealed-and-renews-them-in-one-place-and-a-gateway-gets-only-a-short-access-token-for-an-allowed-bot.md)
  — garam-server keeps an organization's OAuth app connections, from
  providers the deployment names, with every token sealed under a key of
  their own and the refresh token renewed there alone, a refused renewal
  marking the connection `reconnect_needed`; a gateway gets only a short
  access token through sluice's `TokenBroker/IssueToken` for a bot the
  connection's allow list names, decided from the caller's credential
  and garam's placement records; no API key is kept there; amended by
  0483; accepted (#3120)
- [0343](./adr/0343-a-bot-workspaces-guest-port-is-previewed-at-its-own-subdomain-by-a-member-who-may-read-the-bot-under-a-session-of-that-subdomain-alone.md)
  — a bot workspace's guest port is previewed at
  `https://{port}-{sandbox}.preview.<host>/`, its own origin, served
  only in a session of that subdomain that a code answered to a member
  allowed `iam:bot.read` starts, and never publicly; neither garam's
  cookie nor an `Authorization` reaches the workspace; a person opens
  and closes a port on the bot's page (`iam:bot.configure`); a
  preview's WebSocket travels the live channel as v1alpha2's socket
  call, and the connector names the Sandbox on every answer; accepted
  (#3010)
- [0344](./adr/0344-a-clusters-connector-is-its-egress-gateways-token-broker-and-asks-garam-for-each-app-connection-token-by-interface-4-not-the-live-channel.md)
  — a cluster's connector serves sluice's `TokenBroker/IssueToken` to
  the egress gateways it admits by a TokenReview, names the Bot from a
  Sandbox it made, and asks garam once per request by interface 4's
  connection token call (cluster-connection v1alpha1 0.15.0), not the
  live channel; garam decides from the record, the Bot placed on it,
  the principal equal to that Bot's GRN, the allow list and the
  status; the connector writes the bot's GRN as each Sandbox's
  `mvmd.garam.sh/principal`; amends 0342 decision 7; accepted (#3120,
  #3121)
- [0345](./adr/0345-the-bots-a-supervisor-held-and-a-supervisors-credential-events-are-deleted-and-the-credential-kinds-name-no-supervisor.md)
  — a garam-server migration deletes every bot whose assignment names
  a supervisor, with its memberships, and every credential event of a
  supervisor or of a supervisor's certificate or credential, counting
  both in a notice; an assignment names an operator alone; the API's
  credential kinds drop `supervisor_certificate` and
  `supervisor_credential` and `listCredentialEvents` names an operator
  and a bot; no list of withdrawn GRN types is kept; supersedes 0337
  decisions 3 and 4; accepted (garam-server#42)
- [0346](./adr/0346-a-pcs-desktop-is-its-egress-gateways-token-broker-and-asks-garam-for-each-app-connection-token-with-the-registered-bots-own-credential.md)
  — a PC's desktop serves sluice's `TokenBroker/IssueToken` on a Unix
  socket of mode 0600 no bot's sandbox sees, names each active
  registered bot's workspace in sluice's table by a Sandbox of its own
  and takes the bot from it, and asks garam with that bot's credential
  by `issueRegisteredBotConnectionToken`; garam decides from the
  registration, the allow list (which may name a registered bot) and
  the status; the desktop binds a `broker` secret for each connection
  the allow list grants the bot, with a `{{connection:<name>}}`
  stand-in; carries ADR-0344's PC side; amended by 0483; accepted
  (#2991)
- [0347](./adr/0347-garam-runs-no-model-gateway-at-ai-garam-sh-and-a-hosted-model-waits-for-an-adr-of-its-own.md)
  — garam runs no model gateway at `ai.garam.sh`: its endpoint, keys,
  routing, records and billing are retired, a bot reaches its model at
  the egress gateway's LLM listener alone, and a hosted model waits for
  an ADR of its own; supersedes 0126; accepted (#3139)
- [0348](./adr/0348-the-desktop-hands-the-bot-daemon-no-engine-login-and-a-desktop-bots-engine-runs-on-the-pcs-own-login.md)
  — the desktop hands the bot daemon no engine login, a desktop bot's
  engine runs on the PC's own login, and garam keeps, copies and puts
  in no subscription token, as garam-bot ADR 0097 and ADR 0099 decide;
  supersedes 0306; accepted (#2994)
- [0349](./adr/0349-the-desktop-runs-no-mvmd-setup-at-its-start-and-asks-the-owner-for-no-admin-rights-there.md)
  — the desktop runs no mvmd setup at its start and keeps no record of
  one; retires 0263 decision 1; accepted
- [0350](./adr/0350-garam-ships-no-default-bot-cluster-and-no-connector-module.md)
  — garam ships no default bot cluster and no `connector/` module, and the
  default cluster's fields, routes, app and operator leave the contract;
  supersedes 0196 and 0246 in what 0325 left; accepted
- [0351](./adr/0351-the-desktop-offers-no-container-as-a-workspace-kind-and-shows-no-choice-while-the-host-sandbox-is-the-only-one.md)
  — the desktop's workspace kinds are the host sandbox alone, the
  choosing device stays and the page shows no choice while one kind is
  all there is; supersedes 0220 decision 2 in its container choice;
  amended by 0451; accepted (#3161)
- [0352](./adr/0352-the-grn-service-for-a-sandbox-executor-is-sandbox-and-its-cedar-types-are-sandbox-caller-and-sandbox-sandbox.md)
  — the GRN service of a sandbox executor is `sandbox` and its Cedar
  types are `Sandbox::Caller` and `Sandbox::Sandbox`, its actions
  `sandbox:sandbox.<verb>`, with no alias for `mvmd`; accepted (#3174)
- [0353](./adr/0353-the-cluster-connection-spec-and-the-public-api-name-no-vm-executor-and-the-workspace-node-api-is-garamsh-sandbox-capabilities.md)
  — the cluster-connection spec and the public API name no VM executor;
  the node API call table is garamsh/sandbox-capabilities' workspace node
  API v1, its problems `tag:sandbox.garam.sh,2026:node-api/<name>`, the
  routes and trust policy of group `sandbox.garam.sh`; accepted (#3174)
- [0354](./adr/0354-garam-and-the-vm-executor-are-separate-and-the-first-edition-carries-public-promises-alone-under-executor-neutral-names.md)
  — garam and the VM executor are separate; the first edition carries
  public promises alone under executor-neutral names, garam names no
  RuntimeClass, and the daemon has no `mvmdHost` place kind; accepted
  (#3174)
- [0355](./adr/0355-the-provider-and-the-operator-take-the-sandbox-garam-sh-group-annotations-and-placeholder-and-the-chart-names-no-executor-in-its-defaults.md)
  — the provider and the operator take the `sandbox.garam.sh` group,
  annotations and the `{sandbox-route:<name>}` placeholder, and the chart
  names no executor in its defaults; accepted (#3174)
- [0356](./adr/0356-a-cluster-announces-its-sandbox-capabilities-on-its-runtimeclass-and-the-connector-reports-them-so-garam-enables-only-the-capabilities-and-versions-it-knows.md)
  — a cluster announces its sandbox capabilities on its RuntimeClass
  (`sandbox.garam.sh/capabilities`); the connector reports them
  (REP-16, release 0.16.0), and garam enables only the names and versions
  it knows; accepted (#3174)
- [0357](./adr/0357-the-terminal-file-and-file-search-calls-take-a-container-where-the-cluster-announces-multi-container-and-act-in-the-main-container-otherwise.md)
  — the terminal, file and file-search calls take `container` where the
  cluster announces `multi-container/v1` (CH-15, release 0.3.0), and act in
  the main container otherwise; accepted (#3174)
- [0358](./adr/0358-the-connector-enables-its-live-channel-plugins-and-egress-path-only-where-the-cluster-announces-node-api-plugins-and-egress-and-says-why-it-does-not-otherwise.md)
  — the connector enables its live channel, plugins and egress path only
  where the cluster announces `node-api`, `plugins` and `egress`, and logs
  why it does not; supersedes the last Consequence of 0356; accepted (#3174)
- [0359](./adr/0359-the-garam-package-enables-the-daemons-user-service-for-every-account-on-install-and-disables-it-on-removal.md)
  — the `garam` package enables the daemon's user service for every
  account on a first install (`systemctl --global enable`) and disables
  it on removal; supersedes garam-bot ADR 0100's app-enables sentence and
  part of 0217 decision 5; accepted (garam#3189)
- [0360](./adr/0360-the-daemons-user-unit-does-not-restrict-set-user-id-and-set-group-id-files-because-that-filter-stops-openat2.md)
  — the daemon's user unit drops `RestrictSUIDSGID=yes`, whose filter
  makes `openat2` fail with `ENOSYS` and so stops the host sandbox, and
  keeps the rest of its hardening; supersedes the `RestrictSUIDSGID`
  item of garam-bot ADR 0100's Built section; accepted (garam#3197)
- [0361](./adr/0361-the-deb-attaches-an-apparmor-profile-to-its-own-copy-of-bubblewrap-so-the-daemons-sandbox-can-make-a-user-namespace-without-changing-any-other-programs-profile.md)
  — the `.deb` attaches an AppArmor profile to `/usr/lib/garam/bwrap`, its
  own hard link or copy of bubblewrap that the daemon runs, so no profile of
  `/usr/bin/bwrap` is replaced or edited; accepted (garam#3198)
- [0362](./adr/0362-the-desktop-shell-is-one-column-holding-the-space-a-search-and-a-tree-menu-whose-shown-menu-folds-its-list-out-and-an-organization-opens-on-its-home.md)
  — the desktop shell is one column: the space with its switch and +, a
  search, the space's menu as a tree whose shown menu folds its list
  out under its row, and the account, the Store and Settings at its
  foot; the desktop's four menus top every space; an organization opens
  on its home, which leaves out what is empty; Ctrl+K finds pages, bots,
  people and settings by name; supersedes decisions 1, 3 and 5 of 0261
  and 2 and 4 of 0292; accepted (garam#3189)
- [0363](./adr/0363-cowork-pages-are-served-by-a-page-family-of-operations-beside-the-deprecated-node-one-and-lib-cowork-holds-the-kinds-checks-and-view-rules.md)
  — Cowork's pages are a family of operations of their own beside the
  node family, which stays deprecated until its sunset, with a list of
  what removes it and who; values travel in their kind's form, and
  `queryCoworkView` and the agenda lists filter and order on the
  server without naming an index; `lib/cowork` holds the kinds, their
  checks, the view rules and the share roles the platform and the
  desktop share; a page is written where it is read and shared by
  four roles over IAM, and every edit lands at once with versions to
  take it back; accepted (garam-server ADR 0356, bundle 1); superseded
  in part by 0379 and 0388
- [0364](./adr/0364-the-desktops-empty-panes-say-one-line-an-organizations-home-lists-today-or-gives-way-to-chat-screens-change-at-once-dialogs-grow-in-and-the-first-bot-is-made-from-its-name.md)
  — the desktop's empty panes say one line under one icon; an
  organization's home lists the person's to-do, next meeting and the
  page a bot changed last, or gives way to Chat; screens change at once
  and dialogs grow in over 120 ms; titles are 28 px and a page's
  headings 23 and 18 px; the first bot is made from its name alone; a
  row with a list keeps its mark folded in or out; supersedes decision
  4 and the marking of decision 3 of 0362; the web's side is
  garam-server ADR-0358; accepted (garam#3214); superseded in
  part by 0430
- [0365](./adr/0365-a-bot-is-talked-to-in-chat-alone-and-bots-lists-every-bot-of-a-space-in-one-table-whose-row-opens-the-profile-the-chat-header-opens.md)
  — a bot is talked to in Chat alone, and its name in the Chat header
  opens its profile; Bots lists every bot of the space in one table
  with where each runs as a tag, starts and pauses the chosen bots of
  this PC together, and opens on a row the same profile, which holds
  Chat, Pause, the registration, Work and the settings; People lists
  people and every bot of the organization together; supersedes
  decisions 3 and 6 and part of 4 of 0265 and decision 7 of 0273;
  accepted, superseded in part by 0435
- [0366](./adr/0366-a-bot-works-a-browser-a-phone-or-a-desktop-through-one-versioned-set-of-screen-tools-and-this-desktop-is-a-target-its-owner-turns-on-with-a-visible-stop.md)
  — a bot works a browser, an Android or iOS phone, or a desktop
  through one MCP server, `screen`, of six versioned base tools and an
  extension per target, with raw CDP, BiDi and adb in the adapter
  alone; each target is a tool-call connector name an organization can
  forbid; "this desktop" is an environment its owner confirms once,
  driving the Wayland session through the portals, always shown and
  stopped by one key, and takes no grant while it drives; a cloud
  target that reads untrusted content is a Sandbox of its own; browser
  and android capabilities are drafted for sandbox-capabilities v1;
  the first edition is the PC's browser and the Screen tab; bot ADR
  0106 is its bot-domain half; amends decision 3 of 0248, taking
  `screen-this-desktop` out of the system permit; accepted
- [0367](./adr/0367-a-bots-token-is-obtained-by-its-device-and-held-by-its-egress-gateway-a-device-is-a-session-or-an-instance-bound-to-a-key-and-each-bot-has-its-own-gateway-sockets.md)
  — a bot's token is obtained by its device, the connector on a
  cluster and the desktop's core on a PC, by the exchange of
  garam-server ADR-0362, and held by its egress gateway under a key
  the gateway keeps in memory for each bot; nothing of garam's is
  written into a workspace; a PC's device is the person's session
  bound to a key in the keyring, lapsing after 90 days unused; each
  bot has its own gateway sockets; the desktop declares a bot when it
  makes one; three switches; a registered bot's credential goes;
  supersedes 0340 and 0346 in part; accepted
- [0368](./adr/0368-the-browser-targets-pin-is-made-from-a-version-file-in-the-repository-signed-by-each-release-tag-and-is-the-one-path-the-release-storage-overwrites.md)
  — the browser target's pin is made by each release tag from a version
  file in the repository, `bot/browser/chrome-for-testing.json`, signed
  with the packages key and written to `garam/browser/` of the release
  storage, the one path it overwrites, with a one-minute lifetime and a
  purge; the package ships the public key at
  `/usr/share/garam/packages-key.asc`, which the daemon's flags default
  to; supersedes 0231 decision 2 in part; accepted; the one overwritten
  path is superseded in part by 0376
- [0370](./adr/0370-the-cowork-screens-live-in-lib-design-and-reach-their-data-through-one-coworkport-which-the-console-and-the-desktop-each-implement.md)
  — the Cowork screens live in `lib/design/src/cowork/` and reach their
  data through one `CoworkPort` (pages, blocks, live, views, shares,
  versions) that the console implements over `lib/platform-sdk-ts` and
  the desktop over its Wails bindings; words and identity come in as
  arguments; pairs with 0363 decision 8; accepted;
  superseded in part by 0476
- [0371](./adr/0371-a-personal-space-keeps-its-cowork-on-this-pc-as-pages-sealed-under-a-key-in-the-keychain-in-files-named-by-id.md)
  — a personal space keeps its Cowork on this PC as `lib/cowork` pages
  sealed under a key in the keychain, in files named by ID; the old
  tree is reshaped at the first start and nothing is written without a
  keychain; supersedes 0290; accepted; decision 4 superseded by 0385

- [0372](./adr/0372-the-desktops-token-broker-exchanges-the-sessions-key-signed-bot-assertion-for-the-services-it-is-given-and-binds-them-to-every-bot-of-the-pc-the-personal-ones-included.md)
  — the desktop's broker exchanges a bot assertion the session's key
  signs for the services `GARAM_TOKEN_SERVICES` names, binds them to
  every bot of the PC, personal ones included, takes a new key of the
  same bot at any time and refuses an answer over 600 seconds, not
  DPoP, or bound to another key or bot; a personal bot is held by its
  name in garam's list; implements 0367; accepted

- [0373](./adr/0373-a-personal-bot-is-declared-to-garam-as-it-is-made-and-deleted-with-it-its-switch-is-garams-alone-and-disconnecting-a-device-empties-its-keychain.md)
  — a personal bot is declared to garam as it is made, taking the GRN
  garam holds for its name, and its record is deleted with it; two
  records of a name are touched by neither; the on/off switch is
  garam's alone; disconnecting a device revokes its session and empties
  its keychain whether or not garam was reached; implements 0372;
  accepted

- [0374](./adr/0374-the-desktop-calls-garam-as-a-bot-with-a-delegated-dpop-token-for-the-one-action-each-path-needs-and-keeps-and-reads-no-registered-bot-credential.md)
  — the desktop calls garam as a registered bot with a DPoP token
  `lib/session` exchanges for the one action each path needs, held in
  memory per bot and scope and fetched again before it lapses; it keeps
  and reads no `garam_rbt_` credential, deletes the keyring entries an
  earlier release wrote, and contains a bot before its registration
  is active; asks for `iam:product.manage` only where garam says the
  work needs it; supersedes
  0255, 0276, 0279 and 0346 in part; accepted

- [0377](./adr/0377-a-task-is-a-cowork-page-with-an-assignee-that-reaches-their-inbox-by-reference-its-moves-follow-one-rule-in-lib-cowork-and-no-task-wakes-a-bot.md)
  — a task is a Cowork page with an `assignee`, in their Inbox as a
  reference and never a copy; five stages read from five stored
  statuses, whose turn it is by `next`; one table of moves in
  `lib/cowork`; a question with the buttons its asker chose is a record
  that does not change once sent and is answered once; in a body a task
  is one line that opens in a small window; a task shares its page
  alone; every organization's tasks and notices in one call, found by an
  index of GRNs and times; a bot looks in its Inbox when its owner says
  so, no task or mention wakes it, and a subscription bot runs nothing
  by itself; supersedes 0281 and 0295 decision 5 in part, amends 0320
  and 0335; added to by 0380; superseded in part by 0383, 0385 and
  0450; superseded by 0475, not built

- [0378](./adr/0378-a-desktop-inbox-row-says-its-sender-organization-and-reason-in-plain-text-and-carries-no-badge.md)
  — a desktop Inbox row is the title and time over the sender, their
  organization and the reason; no standing chip or "Checks later"; a
  sender the server did not find in the organization shows a mark and no
  organization; amends 0289 and 0308; accepted

- [0376](./adr/0376-each-release-tag-publishes-signed-apt-dnf-and-pacman-repositories-under-garam-on-the-release-storage-built-from-what-they-list-and-checked-before-they-are-signed.md)
  — each release tag publishes apt, dnf and pacman repositories under
  `garam/apt/`, `garam/rpm/` and `garam/arch/` of the release storage,
  signed with the packages key; a listing is reused only where it
  verifies, packages are checked before they are listed, the file a
  reader starts from goes last, and pacman's database lists the newest
  alone; the app's update notice names the system update on a PC
  registered to one; supersedes 0368 decision 3 in part; decision 10
  superseded in part by 0395 and
  decision 2 by 0399, itself superseded
  by 0443; decision 6 superseded in part by 0487; accepted
- [0379](./adr/0379-everything-said-about-a-cowork-page-is-a-comment-in-a-conversation-held-to-its-words-beside-the-body-and-no-comment-wakes-a-bot.md)
  — everything said about a Cowork page is a comment, in a conversation
  on some of its words or on the page; no page has a room beside it; the
  place is kept sealed beside the body, by Yjs positions or carried
  offsets, and one rule in `lib/cowork` finds it again or gives it up;
  a mention and a reply tell by a notice that holds no word, and wake no
  bot; a shared personal page's conversations come home before its copy
  is deleted; supersedes 0299, 0363 and 0377 in part; superseded in part
  by 0382, 0385 and 0475; accepted, not built
- [0380](./adr/0380-a-task-that-goes-to-someone-else-takes-back-every-question-still-open-on-it.md)
  — a task whose assignee changes takes back every open question, by one
  function of `lib/cowork`; adds to 0377; superseded in
  part by 0475; accepted
- [0381](./adr/0381-the-two-paths-of-the-desktop-and-its-hub-may-import-one-package-of-bot-api-the-task-tools-which-uses-the-standard-library-alone.md)
  — the desktop's account path and its hub may import
  `bot/api/tasktool`, that package alone, which imports the standard
  library alone, so that what quotes others' words to a bot is one code;
  adds an exception to 0202 and 0219; added to by 0389; accepted
- [0382](./adr/0382-a-bot-of-a-pc-reads-what-is-said-on-a-shared-personal-pages-copy-and-writes-on-its-pc-alone.md)
  — a bot reads what is said on a shared personal page's copy and on the
  PC, and writes on the PC alone, since the copy has no field for a bot
  and its words would read as the owner's; supersedes 0379 decision 12
  in part; accepted
- [0383](./adr/0383-a-bot-declared-on-a-cluster-works-tasks-through-its-places-connector-which-holds-its-garam-token-and-gives-the-workspace-a-tool-token.md)
  — a bot declared on a cluster is an assignee and works tasks by the
  nine tools, which its connector serves with a delegated token bound to
  its own key, the workspace holding a ten-minute tool token relayed by
  the tool proxy; supersedes 0377 decision 11 in part; added to by
  0389; accepted, the server's rule not built; superseded in part by
  0386 and 0475
- [0384](./adr/0384-the-deb-attaches-an-apparmor-profile-to-the-desktop-app-that-allows-user-namespaces-and-confines-nothing-else.md)
  — the `.deb` attaches an AppArmor profile to `/usr/bin/garam-desktop`
  that allows user namespaces and confines nothing, so the app's
  WebKitGTK sandbox starts on Ubuntu 24.04; extends 0361; accepted
  (garam#3312)
- [0385](./adr/0385-the-personal-cowork-takes-no-writing-while-the-keychain-gives-no-key-and-nothing-of-it-is-held-in-memory-as-if-kept.md)
  — the personal Cowork takes no reading or writing while the keychain
  gives no key, says so with a button that asks again, and holds nothing
  in memory as if kept; supersedes 0371 decision 4, and what 0377 and
  0379 say of holding it in memory, in part; accepted
- [0386](./adr/0386-every-bot-of-a-connected-cluster-is-served-hub-declared-or-not-and-garam-tells-every-bot-who-it-is.md)
  — every bot of a connected cluster is served `hub`, declared or not, no
  Pod replaced for it, and garam tells every bot who
  it is as that server's instructions; supersedes 0383 decision 2 in
  part; accepted
- [0387](./adr/0387-a-cowork-page-keeps-a-file-of-any-kind-sent-in-parts-one-registry-of-renderers-shows-it-and-what-runs-code-is-shown-from-another-origin.md)
  — a Cowork page of kind `file` keeps a file of any kind, sent in parts
  of 4 MiB and read by range, and a body only links it; one registry in
  `lib/design` holds the renderers, each loaded when needed; HTML and
  SVG are framed from another origin that reaches nothing; a bot moves
  files between Cowork and its workspace; the desktop serves both spaces
  on a loopback address; pairs with garam-server's 0385; supersedes 0287
  in part;
  superseded in part by 0388; accepted, not built
- [0388](./adr/0388-a-cowork-drawer-is-a-top-page-whose-sealed-sheet-says-so-it-opens-on-the-list-of-what-it-holds-and-a-file-under-a-page-is-no-row-of-the-tree.md)
  — a Cowork drawer is a top page whose sealed sheet says so, in both
  spaces, with no column or kind; it opens on the list of what it holds
  and takes files dropped on it; files under a page leave the tree; a
  drawer starts with no access of its own, and a move offers Undo to
  whoever may take it back; supersedes 0363 in part and extends 0387;
  superseded in part by 0439 and 0440; accepted, not built
- [0389](./adr/0389-a-bot-on-a-cluster-sends-reads-and-writes-by-the-hub-tools-a-registered-bot-of-a-pc-has-from-one-package-of-bot-api.md)
  — a bot on a cluster gets a registered bot's hub tools for messages,
  the Cowork, comments and its memory, from `bot/api/hubtool`, which the
  desktop and the connector share; mail to a bot goes by the registered
  bots' mail and wakes none, nothing waits for approval, and one limit
  of thirty an hour counts all that reaches someone; adds to 0381 and
  0383; accepted; needs garam-server ADR-0388
- [0390](./adr/0390-the-coworks-column-holds-its-pins-and-pages-alone-and-the-rest-is-reached-from-the-row-the-palette-and-the-pages-command-menu.md)
  — the Cowork's column holds its pins and pages alone; the trash, the
  home and new nodes are reached from its row, the palette and a page's
  command menu; supersedes 0291 in part; accepted, superseded in part
  by 0415
- [0391](./adr/0391-the-desktops-chat-is-marked-unread-with-a-dot-from-read-state-the-core-keeps-and-a-chat-starts-in-a-dialog.md)
  — the desktop's Chat rows and menu row are marked unread with a dot
  from read state the core keeps and a chat starts in a dialog; amends
  0264, 0292, 0362 and 0365; accepted
- [0392](./adr/0392-a-pull-request-skips-packaging-only-for-documents-and-tests-and-the-pipelines-caches-are-saved-on-dev-alone.md)
  — a pull request skips packaging only where it changes nothing but
  documents, tests and test data; every push to `dev` and every
  promotion packages; the pipeline's caches are saved on `dev` alone
  and restored elsewhere; a package download on a runner is bounded;
  accepted, superseded in part by 0466
- [0393](./adr/0393-what-a-bot-may-do-to-other-bots-is-switches-on-its-profile-off-at-first-done-without-asking-where-on-and-never-past-what-the-bot-and-its-owner-hold.md)
  — a bot makes, changes, starts and stops, gives to, permits and
  deletes other bots by switches on its profile, off at first and done
  without asking where on, with one more for bots that hold more; never
  itself, never past what it and its owner hold, recorded each time,
  thirty an hour for a line of bots; only who could do the same chats
  with one, gives it a task or changes that task's page; a deleted bot
  is kept seven days; a PC keeps its bots' switches and garam an
  organization's; the desktop's allows of connectors and secrets move
  beside them, and messages between a PC's bots need none; amends 0227,
  0321 and 0365 in part; amended by 0451; accepted, not built
- [0394](./adr/0394-an-organization-keeps-a-seat-for-a-members-bot-that-either-side-may-start-and-both-agree-to-and-every-bot-shows-which-ai-runs-it-and-where.md)
  — an organization keeps a seat with a job, an address, teams and
  instructions, that it asks a member to fill or a member applies for;
  the member's acceptance on one PC fills it; the bot leaves with its
  owner, and the seat, its tasks and what waits for it stay; rights pass
  only as an administrator confirms them; the bot works apart from its
  owner's own; a PC signs in to an engine once, in a login folder its
  bots share while each has its own engine folder; no server's answer
  deletes a bot; every bot shows its AI and where it runs; supersedes
  0335 and 0251 in part, amends 0295; amended by 0451; accepted, the
  seats in the contract and not served
- [0395](./adr/0395-garam-updates-inside-the-app-with-each-bots-workspace-in-a-unit-of-its-own-that-a-new-daemon-takes-over-and-a-launcher-that-falls-back.md)
  — garam updates inside the app: each bot's workspace is run by a
  runner in a unit of its own that a new daemon takes over, versions lie
  side by side under a launcher that runs what was turned on, checks it,
  puts data back and falls back, and a password is asked for only when
  the system part changes; a PC registered to a repository has the
  button too; supersedes 0376 decision 10 in part; accepted, not built
- [0396](./adr/0396-each-bot-has-contacts-that-are-its-teams-members-and-the-other-teams-addresses-the-rest-is-searched-and-a-team-is-written-to-at-an-address-that-outlives-who-answers.md)
  — a bot's contacts are the server's one directory seen from where it
  stands: its teams' members and the addresses of the teams above,
  beneath and beside its own, thirty of each, the rest by search; a team
  may stand under one other, five levels at most, which gives no role
  and changes no address; two hub tools, `list_contacts` and
  `find_contacts`, in place of `list_participants`; an address is the
  GRN, a team's included, whose mail its named contact receives, or the
  nearest team's above, or the administrators, which the writer is told;
  an introduction and a name are material, and a name alone is no close
  match; what a policy forbids is not shown or counted; bounds on what a
  bot sends; supersedes 0258 in part; accepted, built for contacts and a
  team's mail but its screens, and not for what a bot keeps and the
  bounds
- [0397](./adr/0397-the-desktop-keeps-this-pcs-groups-in-settings-and-its-manage-invites-and-confirms-in-dialogs.md)
  — Settings holds this PC's groups and Manage holds none; members are
  a table with one menu for each row; an invitation and a removal or
  handover are dialogs; no column of check boxes; supersedes 0269 in
  part; accepted
- [0398](./adr/0398-the-menu-holds-the-persons-own-space-above-the-chosen-organization-one-mark-shows-what-a-bot-is-doing-and-a-person-has-a-bot-of-their-own-do-a-task-of-theirs.md)
  — the menu's upper group is the person's own and the same whichever
  organization is chosen (Chat, Inbox, My bots, My documents) and its
  lower the chosen organization's (Teams, Cowork, Manage); one mark in
  `lib/design` shows online, working and offline, which a PC tells when
  it changes and which ends 90 seconds after the PC's last word; every
  organization is read apart and fails alone; a task's assignee picks a
  personal bot of theirs, which starts, works in a workspace of that
  task and that bot with its role and skills and no memory and no shell,
  on the engines a table lists, reads what every reader of the task may
  read and more only by its owner's press, and stops when it is let go;
  one press is one run; a personal bot belongs to one PC; supersedes
  0362, 0365, 0373 and 0377 in part; accepted, not built, superseded in
  part by 0417, 0457 and 0475
- [0399](./adr/0399-after-launch-a-release-is-v0-1-n-only-the-highest-is-latest-and-the-package-repositories-hold-no-pre-release-above-it.md)
  — a release is `v0.1.N`, before it `v0.1.N-dev.M` or `v0.1.N-rc.M`,
  and every other tag is refused; only the highest `v0.1.N` is latest;
  the package repositories take no pre-release above the highest
  release; supersedes 0157 and 0376 decision 2 in part; superseded by 0443
- [0400](./adr/0400-a-personal-bots-record-answers-the-name-its-pc-signed-in-with-which-is-shown-and-decides-nothing.md)
  — a personal bot's record answers the `device_name` of the session
  that last declared it with its PC, to its owner alone, as a label that
  decides nothing; adds to 0398; accepted
- [0401](./adr/0401-a-personal-bots-record-holds-a-display-name-which-is-what-people-read-as-the-bots-name-and-decides-nothing.md)
  — a declaration may carry a `displayName`, shown to people in place of
  the bot's `name` wherever garam shows it, by which nothing is found or
  decided; adds to 0398; accepted
- [0402](./adr/0402-a-screen-the-desktop-and-the-web-both-have-is-drawn-once-in-lib-design-and-each-app-gives-it-a-port-and-its-words.md)
  — a screen both the desktop and the web have is drawn once in
  `lib/design`, and each app gives it a port and its words; accepted
- [0403](./adr/0403-a-personal-bots-record-holds-the-look-it-is-drawn-with-as-names-of-parts-and-an-errand-keeps-it-as-picked.md)
  — a declaration may carry the bot's `look`, the names of its colour and
  parts, which an errand keeps as it was picked and by which nothing is
  found or decided; adds to 0398 and 0401; accepted
- [0404](./adr/0404-the-desktop-shows-one-screen-at-a-time-with-no-tab-bar-and-holds-where-a-person-was-on-each.md)
  — the desktop shows one screen at a time, with no tab bar, no Ctrl+T
  and no Ctrl+W; a screen left holds what was chosen, typed and
  scrolled, in memory alone; supersedes in part 0261, 0264, 0362 and
  0398; accepted
- [0409](./adr/0409-a-cowork-page-has-properties-of-its-own-beside-those-its-parent-gives-kept-in-its-sealed-sheet.md)
  — a page's sealed sheet holds `ownProperties`, definitions of the page
  alone which its children do not take, kept where the page goes and
  through a version put back and a copy; adds to 0363; accepted,
  superseded in part by 0410
- [0410](./adr/0410-a-cowork-sheets-views-do-not-change-what-its-page-is-and-a-to-do-or-a-schedule-is-never-marked-a-drawer.md)
  — a sheet's views do not change what its page is, a drawer turned
  back is a page again, and a to-do, a schedule or a page in the trash
  is not turned; supersedes in part 0409; accepted
- [0411](./adr/0411-mail-to-a-team-with-no-contact-stays-with-who-received-it-when-it-came-and-moving-such-a-team-asks-the-right-to-add-its-members.md)
  — mail to a team with no contact is for who receives it when it is
  stored, whoever is above it later; a contact of the team's own reads
  what waits and its writer may send it; a change of parent, and every
  change of contact, asks `iam:group.member-add` too; `receivedBy` names
  a team the reader may read or nothing; supersedes 0396 in part;
  accepted, built but for a person's screens
- [0412](./adr/0412-a-screen-says-the-model-a-bot-runs-on-alone-and-not-that-its-pc-reported-it.md)
  — a screen says a bot's AI as its model alone, with no company and
  nothing of who reported it; the API and the record are unchanged;
  supersedes in part 0394; accepted
- [0413](./adr/0413-a-chat-is-named-archived-and-deleted-where-it-lives-and-deleting-it-removes-the-engines-record.md)
  — a chat's name, archiving and deletion are kept where the chat is,
  and deleting it removes its words, files and the engine's records
  while the bot, its memory and Cowork stay; adds to 0264 and 0274;
  accepted, superseded in part by 0417
- [0415](./adr/0415-cowork-opens-on-what-changed-last-drawn-once-and-the-server-lists-it-with-a-bounded-question.md)
  — the Cowork and a person's own documents open on the pages that
  changed last under their day, drawn once; the palette lists the
  person's schedules and to-dos; supersedes 0390 and 0294 in part;
  accepted
- [0416](./adr/0416-a-personal-bots-record-holds-the-engine-and-model-its-pc-says-it-runs-on-shown-to-its-owner-and-deciding-nothing.md)
  — a declaration may carry `ai`, the engine and the model, which the
  record answers its owner alone and by which nothing is decided; adds
  to 0398 and 0403; accepted
- [0417](./adr/0417-a-bots-work-has-a-name-the-bot-gives-it-and-its-steps-and-output-are-shown-to-the-person-of-the-conversation-alone.md)
  — a bot names its work with a tool of garam's, its steps and capped
  output are shown to the person of the conversation alone, a stop ends
  one conversation's work, an ended work stays with its chat, and only a
  work's name leaves a PC, for the bot's owner alone;
  supersedes in part 0398 (decision 6: never in words) and 0413
  (decision 7); superseded in part by 0447 (decision 10); accepted, not
  built;
  superseded in part by 0476
- [0418](./adr/0418-a-chat-reply-quotes-the-message-it-names-unless-it-says-the-same-words-again-and-the-bot-is-given-the-quote.md)
  — a person's reply quotes the message it names unless it says the
  same words again; the browser API and a cluster bot's turn carry the
  quote; adds to 0274 and 0413; accepted
- [0419](./adr/0419-an-errand-runs-in-a-hidden-bot-of-its-own-on-a-personal-plan-or-a-key-behind-the-gateway-and-says-in-a-line-why-it-cannot.md)
  — an errand is done by a confined Bot of its own that no list shows,
  with its bot's role, skills and engine, and that bot's model keys and
  limits by a link to its LLM socket; a paused bot does none; it
  runs on a `max` or `pro` login or a key behind the gateway, as the
  daemon judges before each run, and a bot that cannot says why in a
  line; its run's token opens the errand alone, and what it asked to
  copy stays on the PC; supersedes in part 0398 (decisions 12 and 14); accepted
- [0420](./adr/0420-a-person-deletes-their-account-after-signing-in-again-it-is-cut-off-at-once-and-erased-after-seven-days-and-what-they-wrote-for-an-organization-stays-without-their-name.md)
  — a person deletes their account by one resource after signing in
  again; it is cut off at once, can be kept for seven days by signing
  in, and is then erased, what they wrote for an organization staying
  under an identifier with no name; who is the one active owner of an
  organization hands it over or deletes it first; amended by 0482;
  accepted, not built
- [0421](./adr/0421-a-mailed-code-proves-an-address-and-then-sets-a-password-which-makes-and-recovers-an-email-account-and-an-accounts-identifier-is-drawn-and-never-derived.md)
  — an email account is made, and a forgotten password replaced, by one
  path of a mailed code and a new password that says to nobody but the
  mailbox whether an account exists; codes and wrong passwords are
  counted so that a stranger's do not shut out a browser its person
  signed in on; an account's identifier is drawn,
  and a way to sign in is a row that leads to it; accounts of one
  address are not joined; supersedes 0041 in part; superseded in part
  by 0462 and 0463; accepted, not built
- [0422](./adr/0422-the-panel-beside-a-chat-says-what-the-bot-made-in-it-opens-its-pages-and-settings-in-the-same-place-and-keeps-the-width-it-was-dragged-to.md)
  — the panel beside a chat says what the bot made in it, opens pages
  and settings in the same place and keeps its dragged width; adds to
  0365; accepted
- [0423](./adr/0423-the-menu-column-is-as-wide-as-a-person-drags-it-and-a-screen-with-a-menu-of-its-own-takes-its-place.md)
  — the column is dragged from 240 to 480 pixels, 300 at first, and kept
  on the device; the organization's name opens the organizations and a
  new one alone; the settings are a row above the person's name; a
  screen with a menu of its own puts it in the column's place, with a way
  back; supersedes in part 0362 and 0398; accepted
- [0424](./adr/0424-a-chats-next-message-suggestion-is-the-engines-own-shown-to-the-person-of-the-conversation-and-stored-nowhere.md)
  — what a bot's engine suggests the person says next is shown faintly in
  the empty composer and taken with Tab, asked turn by turn, held in
  memory at most and read by the person of the conversation alone;
  accepted
- [0425](./adr/0425-a-failure-of-the-whole-app-is-said-in-a-notice-and-one-of-a-field-or-a-screen-beside-it.md)
  — a failure of the whole app is said in a notice at the bottom right,
  which stays until closed where there is something to do; a failure of
  a field or inside one screen is said beside it; no failure in both;
  supersedes in part 0103; accepted
- [0426](./adr/0426-a-web-page-opens-a-seat-request-in-the-desktop-app-by-a-garam-address-that-only-moves-the-screen-and-the-app-is-one-to-a-session-bus.md)
  — a web page opens a seat request in the desktop app by a garam address
  that only moves the screen, and the app is one to a session bus;
  amended by 0489; accepted
- [0427](./adr/0427-the-settings-are-one-menu-of-the-persons-and-the-organizations-screens-and-the-administration-has-no-menu-of-its-own.md)
  — Settings is the menu entered, holding the person's screens and the
  chosen organization's; a member sees its products alone; no overview;
  supersedes in part 0269 and 0397; accepted;
  superseded in part by 0476
- [0428](./adr/0428-an-automation-may-be-started-by-a-signed-request-from-outside-that-garam-holds-sealed-for-the-pc-and-a-confined-bot-reads-as-material.md)
  — an automation of a personal bot on an API key starts on a schedule
  or on a request signed as GitHub signs; garam-server takes the
  request, keeps it sealed for its owner until the PC has it, 7 days at
  most, and takes the same one once; a confined Bot reads it as material
  with the outputs the automation allows; amends 0320; accepted, not
  built
- [0429](./adr/0429-an-organizations-skill-is-a-cowork-page-whose-text-reaches-its-bots-only-as-an-administrator-applied-it-and-a-seats-bot-only-as-its-owner-accepted-it.md)
  — an organization's skill is one Cowork page; an administrator applies
  a version of its text to every bot or to teams, and a later edit
  reaches none until it is applied; bots read it through `hub` at each
  call, a seat's bot only the version its owner accepted; text alone, no
  files yet; adds to 0386 and 0394; accepted, not built
- [0430](./adr/0430-the-desktop-opens-on-chat-and-an-empty-pane-is-one-line-and-an-outlined-button-without-an-icon.md)
  — the desktop opens on Chat, and an organization's home is reached by
  picking the chosen organization; an empty pane is one line and an
  outlined button without an icon; supersedes part of 0362 and 0364;
  accepted
- [0431](./adr/0431-a-skill-reaches-a-bot-through-hub-a-persons-own-are-kept-on-their-pc-and-a-public-one-is-text-pinned-to-the-version-a-person-added.md)
  — every skill garam manages is read through `hub`; a person's own are
  kept on their PC and given to personal bots; a public one is garam's
  copy of a licensed text, unchecked and said to be, pinned to the
  version a person added; a member may turn an organization's skill on
  for a bot of theirs; adds to 0429; accepted, not built
- [0432](./adr/0432-a-bot-asks-in-a-chat-with-one-card-whose-effect-is-set-by-what-garam-checked-and-a-persons-press-goes-on-at-once.md)
  — a bot asks with one tool and one card of five kinds, in the terms of
  MCP's elicitation; garam looks up what a press does; the press is the
  answer and the bot goes on at once; the chat and the Inbox draw one
  record; supersedes in part 0377; superseded in part by 0475; amended
  by 0483; accepted, not built
- [0433](./adr/0433-garams-own-skill-is-one-text-hub-serves-and-says-only-when-to-use-what.md)
  — garam's own skill is one text with the release, one line of it
  always read and the body on demand; it says only when to use what, and is
  kept only where a trial with and without it comes out better; adds to
  0386 and 0429; accepted, not built
- [0434](./adr/0434-the-desktop-lists-every-organization-of-the-signed-in-account-and-a-person-neither-joins-nor-takes-one-off-on-a-pc.md)
  — the desktop lists every organization of the signed-in account; a
  person neither joins one on a PC nor takes one off it; a bot its owner
  cut off that way stays cut off until they start it; supersedes in part
  0225 and 0270; accepted, built
- [0435](./adr/0435-my-bots-opens-a-bot-on-its-own-page-and-the-chat-keeps-the-panel.md)
  — a row of the person's own Bots opens the bot on a page of its own
  with the tabs Doing, Skills and Settings, and the panel beside a chat
  stays, with a line of the bot's skills; supersedes in part 0365;
  accepted, built
- [0436](./adr/0436-a-cowork-template-is-a-page-whose-sealed-sheet-says-so-saved-from-any-page-a-person-reads-and-listed-only-where-a-page-is-started.md)
  — a Cowork template is a page whose sealed sheet says so, saved by a
  person from any page they read, narrowed to its maker, and left out of
  the tree, lists, search and live notices by the server; accepted, not
  built
- [0437](./adr/0437-a-cowork-pages-columns-notes-and-collection-place-are-lines-of-its-markdown-and-a-broken-mark-loses-no-words.md)
  — a Cowork page's columns, note and collection place are marked lines
  of its one Markdown body; a mark that is part of no group is an
  ordinary line, and a change of layout moves the line taken alone;
  accepted, built in part
- [0439](./adr/0439-a-cowork-drawer-is-called-a-folder-a-folder-may-be-at-any-depth-and-the-top-folders-are-the-menus-sections.md)
  — a Cowork drawer is called a folder, with the old names still taken,
  answered and kept in the sealed sheet; a folder is one at any depth,
  the top folders are sections of the left menu in an order of each
  person's own, and a move that changes who can see is confirmed first;
  supersedes 0388 in part; accepted, the names built
- [0440](./adr/0440-a-folder-opens-as-cards-that-draw-what-is-in-them-on-the-screen-that-shows-them.md)
  — a folder opens as cards, or the list each person picks, narrowed by
  kind; a card reads what it draws when it comes on the screen, six at
  once at most, and the server makes no preview; supersedes 0388 in
  part; accepted
- [0442](./adr/0442-a-clusters-administrator-declares-a-model-provider-and-a-trust-policy-garam-declares-bots-and-workspaces-and-a-cluster-bot-reaches-the-internet-but-never-the-clusters-own-network.md)
  — a cluster carries six kinds, each with one writer: its administrator
  writes `ModelProvider` and `TrustPolicy`, garam `Bot` and `Workspace`,
  and `EgressPolicy` and `SandboxSnapshot` are internal; a cluster's bot
  reaches any public address and never the cluster's own network, but by
  the two ways its administrator opens; an organization may turn on only
  named hosts; supersedes 0341 in part, bot 0047 and 0108 and operator
  0099 and 0120 in part; accepted, superseded in part by operator 0135
- [0443](./adr/0443-a-release-is-vh-m-l-most-releases-raise-l-the-highest-is-latest-and-the-package-repositories-hold-no-pre-release-above-it.md)
  — a release is `vH.M.L`, before it `vH.M.L-dev.N` or `vH.M.L-rc.N`;
  most releases raise L; only the highest is latest; the package
  repositories take no pre-release above it; the download index lists
  the highest first; supersedes 0399; accepted
- [0444](./adr/0444-the-desktop-holds-a-model-keys-limit-of-a-day-itself-from-the-use-it-keeps-and-the-limit-of-requests-a-minute-goes.md)
  — the desktop counts the tokens a bot used of a model key on a day,
  keeps the count in `hub.db`, and leaves the key out of the egress
  gateway once the owner's limit is reached, a little over two minutes
  later at the latest; the limit of requests a minute goes; supersedes
  0304 and 0314 in part; accepted
- [0445](./adr/0445-a-bots-engine-is-what-its-declaration-names-and-a-new-bots-default-is-the-servers-setting.md)
  — a bot's engine is what its declaration names, and `claude-code`
  for good where it names none; a new bot's default is one setting of
  the server, written into the declaration and read from the model
  routes; engine names are open; superseded in part by 0526; accepted,
  not built
- [0446](./adr/0446-the-owners-chat-with-a-bot-on-their-pc-is-one-conversation-and-goes-on-from-the-chats-latest-messages-where-the-engine-cannot.md)
  — the owner's own words in a chat with a bot on their PC are turns of
  one conversation, under a random name, and nothing from outside is;
  where the engine cannot go on, it is given the chat's latest messages
  as material; deleting words deletes the engine's whole record of it;
  adds to 0413 and 0418; accepted, amended by 0450
- [0447](./adr/0447-an-owner-talks-with-the-bots-of-their-pc-from-their-other-devices-through-garam-which-carries-only-what-the-devices-sealed-for-each-other.md)
  — an owner talks with the bots of their PC from another PC's app and
  the phone app; the devices sign their own list, seal every word for
  each other and garam carries it unread; the phone's Home is a view of
  the PC's Inbox and states; supersedes 0417 in part (decision
  10); superseded in part by 0457, 0459, 0488 and 0514; accepted, built
  in part
- [0449](./adr/0449-a-name-a-bots-secret-or-service-goes-to-is-reached-inside-a-network-only-at-the-addresses-the-owner-confirmed.md)
  — on a PC, a name a bot's HTTP secret or service goes to is reached at
  a public address or at one inside a network that the owner confirmed
  for it; a changed one waits, in the Inbox and on the secrets' screen;
  the PC's own addresses and metadata services are never reached; what
  was there before is taken once, and the owner is told; supersedes 0442
  in part; decision 8 superseded in part by 0454; accepted
- [0450](./adr/0450-a-change-in-a-bots-inbox-or-the-end-of-a-wait-wakes-it-with-one-line-and-work-that-began-in-outside-words-stays-restricted.md)
  — a change in a bot's Inbox or the end of a wait wakes it with one
  line; the owner's bots from the start, others only where the owner
  turns it on; a wake by outside content is restricted, and what it, or
  a turn that read it, sends is marked; limits, waits and one stop
  switch; a subscription bot is woken too, but by no webhook;
  supersedes 0321 and 0377 in part, amends 0320 and 0446; amended by
  0451, 0474, 0481, 0482, 0483 and 0485; superseded in part by 0475;
  accepted, not built
- [0451](./adr/0451-one-bot-runs-without-isolation-where-its-owner-turns-it-on-at-that-pc-with-the-systems-password-and-this-replaces-developer-mode.md)
  — a personal bot has a setting, isolated or not; the owner alone turns
  isolation off, in the app at that PC and with the system's password,
  and root keeps the entry; such a bot reaches all the person can, other
  bots' folders and the keyring among it; no outside content wakes it,
  and only bots the owner chose may ask it; no bot in an organization
  runs so, and no seat's bot beside one unless its organization allowed
  that PC; developer mode goes; supersedes 0220 decision 4, amends 0351,
  0393, 0394 and 0450; superseded in part by 0457, and by 0477 on
  macOS and Windows; accepted, not built
- [0452](./adr/0452-a-sandboxed-bot-has-logins-of-its-own-and-reaches-a-private-network-by-passages-garam-holds-outside-the-sandbox.md)
  — a sandboxed bot has logins of its own, never a copy of the owner's,
  and reaches a private network by passages: one name in the sandbox and
  one address and port outside, held by a program of garam's with the
  tunnel's key; `kubectl` runs as it is with a token of one hour; a turn
  garam started opens only what its rule names; the first step, a
  cluster by a tunnel the PC has, is what is built now; adds to 0220,
  0324 and 0366; accepted, not built
- [0453](./adr/0453-a-letter-between-the-owners-bots-on-one-pc-goes-with-no-allow.md)
  — a message between the owner's bots on one PC goes with no allow and
  wakes nothing; what began outside, goes to a bot not isolated or was
  once refused still waits, as do tasks and mentions; supersedes 0321's
  hold for messages, builds part of 0393, amends 0450; accepted
- [0454](./adr/0454-the-egress-gateway-is-given-the-addresses-the-owner-confirmed-for-each-name-and-for-the-host-of-a-model-key.md)
  — the gateway's table has the addresses the owner confirmed for each
  name, and for the host of a model key, with an empty list where there
  is none; what it refused asks the owner; supersedes 0449 decision 8 in
  part and adds the hosts of model keys to it; accepted
- [0455](./adr/0455-the-desktop-app-keeps-unsaved-writing-on-a-cowork-page-in-its-core-sealed-with-the-coworks-other-files-and-closes-on-what-it-has-kept.md)
  — The desktop app keeps unsaved writing on a Cowork page in its core,
  sealed with the Cowork's other files, and closes on what it has kept;
  accepted
- [0456](./adr/0456-the-desktop-pages-files-are-in-folders-by-subject-one-level-deep.md)
  — the desktop page's files are in folders by subject, one level
  deep; accepted
- [0457](./adr/0457-an-approved-browser-talks-with-the-bots-of-the-owners-pc-and-a-bot-without-isolation-is-used-and-known-only-at-its-pc.md)
  — a browser approved from a phone or a PC in use talks with the bots
  of a PC that allows it, from an origin of its own, until 30 days
  without use; its page comes from garam's server and the screens say
  that it protects less than the app; a bot without isolation is told to
  no other device and not to garam; the phone's app lock is on from the
  start; supersedes 0398, 0447 and 0451 in part; superseded in part by
  0459 and 0468; accepted, not built;
  superseded in part by 0476; amended by an erratum (§Errata);
  superseded in part by 0512
- [0458](./adr/0458-the-phone-app-is-a-flutter-app-in-garam-mobile.md)
  — the phone app is a Flutter app in `garam-mobile/`, for iOS 17 and
  Android 11, as `sh.garam.mobile`; made-up data stays outside `lib/`;
  accepted, built in part
- [0459](./adr/0459-what-an-owners-devices-exchange-is-fixed-in-a-public-spec-as-one-form-of-json-that-gives-the-same-bytes-in-every-language.md)
  — what an owner's devices exchange is fixed in the public spec
  `specs/remote-devices/`, as one form of JSON; a third class of
  envelope holds the newest alone; supersedes 0447 and 0457 in part;
  accepted, built in part
- [0460](./adr/0460-a-pull-request-runs-the-fast-checks-and-the-run-on-dev-takes-the-whole-set.md)
  — a pull request waits for the fast checks over what it reaches and
  `dev` runs the whole set; sensitive changes run it before the merge,
  and a release needs a commit it passed on; superseded by 0466 in part
  and by 0495
- [0461](./adr/0461-the-phone-app-signs-and-seals-with-boringssl-through-one-file-and-writes-only-the-order-that-hpke-gives.md)
  — the phone app signs and seals with BoringSSL, which one file of
  `garam-mobile/remote/` calls; of HPKE we write only the order of its
  steps, until the binding has it; a private key is used through a port
  that does not give it; superseded in part by 0468; accepted, built in
  part
- [0462](./adr/0462-a-person-adds-and-takes-off-ways-to-sign-in-by-proving-both-sides-and-an-address-in-common-only-tells-them-of-the-account-they-have.md)
  — a way to sign in is added to an account, and taken off, by a person
  who just signed in to it and just proved the way; an address in common
  joins nothing and only tells who proved the mailbox which account they
  have; a provider's sign-in with no account yet is held for ten minutes
  while its person confirms the age or chooses; Apple is asked to revoke
  when an account is deleted; supersedes 0421 in part, adds to 0420;
  accepted, not built
- [0463](./adr/0463-sign-up-asks-the-address-password-and-name-together-with-a-box-for-the-age-and-one-for-the-terms.md)
  — sign-up asks the address, password and name together, with a box for
  the age and one for the terms, and then the code alone; supersedes 0421
  in part; accepted, not built
- [0464](./adr/0464-update-signatures-stay-openpgp-by-the-packages-key-until-after-general-availability.md)
  — an update's files stay signed with the packages key and do not move
  to TUF before general availability; the signature does not show that
  the newest release is offered; accepted
- [0465](./adr/0465-the-garam-package-is-the-only-linux-package.md)
  — the `garam` package is the only Linux package: the `garam-desktop`
  and `garam-bot-daemon` packages and the AppImage are not built;
  supersedes 0212, and 0202, 0216 and 0217 in part; accepted
- [0466](./adr/0466-a-pull-request-runs-every-fast-gate-and-only-the-slow-checks-are-chosen-by-path.md)
  — a pull request runs every module's fast gate in three jobs, takes
  unchanged Go tests from the cache, and only the slow checks are chosen
  by path; supersedes 0460 and 0392 in part; accepted, where the slow
  checks run superseded by 0495
- [0467](./adr/0467-the-approved-browsers-format-is-a-typescript-package-of-its-own-that-holds-the-viewers-part-alone-and-loads-no-library.md)
  — the browser's form of `specs/remote-devices/` is the package
  `lib/remote-ts/`, which holds the viewer's part alone, loads no
  library and runs every vector a viewer can be given; accepted
- [0468](./adr/0468-a-browsers-receiving-key-is-p-256-since-webkit-does-not-keep-an-x25519-key-that-cannot-be-exported.md)
  — suite 2's agreement is DHKEM(P-256), since WebKit and Safari lose an
  X25519 key that cannot be exported; a host's key document holds one
  key of each suite; supersedes 0457 and 0461 in part; accepted
- [0469](./adr/0469-a-bots-conversation-and-its-commands-are-limited-apart-each-command-in-a-group-of-its-own-that-is-ended-first.md)
  — on a PC, a bot's conversation and each command of its engine have
  limits of their own on memory and CPU, held by the user manager; a new
  command waits for room, and short of memory a command is ended first;
  superseded in part by 0471 and 0472; accepted, built
- [0471](./adr/0471-a-wrapped-commands-connection-also-says-its-end-and-a-command-whose-wrapper-is-gone-is-ended-whole.md)
  — the runner's socket also answers which limit ended a command, and
  ends what is left of one whose wrapper is gone without saying its end;
  a command has a process group of its own; supersedes 0469 in part;
  accepted, built
- [0472](./adr/0472-what-keeps-a-workspace-runs-outside-the-conversations-group-and-the-engine-joins-it.md)
  — the sandbox, its helper and the adapter are in a group of their own
  with no limit, and the engine joins the conversation's before it
  starts, so that what the conversation's limit ends never ends the
  workspace; supersedes 0469 in part; accepted, built
- [0474](./adr/0474-the-owner-makes-a-one-time-automation-on-a-pull-request-or-a-ci-run-and-what-starts-a-bot-is-read-as-one-list.md)
  — the owner makes an automation that runs once when a pull request or
  a CI run ends; what starts a bot is read as one list; a bot may note
  its wait; amends 0450; accepted, built
- [0475](./adr/0475-a-task-its-questions-and-the-inbox-are-garams-own-cowork-is-the-first-service-over-them-and-a-task-holds-a-page-by-a-link-alone.md)
  — garam is the base and Cowork the first service an organization turns
  on over it; a task is a record of garam's with its own title, text,
  comments and people, and links pages without opening them; a task's
  question and a chat's card are two things in one Inbox, a list of what
  came that does not change; a service tells an event of a number, a
  kind, whom and a link, and a preview is read by the reader's own
  right; the old task operations end with the move; the web keeps no
  screen for tasks or the Inbox; supersedes 0377, and 0379, 0380, 0383,
  0398, 0432 and 0450 in part; superseded in part by 0486, 0496,
  0497 and 0499; amended by 0481 and 0482, qualified by 0490;
  accepted, not built
- [0476](./adr/0476-the-web-keeps-the-console-alone-of-its-screens-for-work-and-an-organization-is-managed-there-alone.md)
  — of its screens for work the web keeps the console alone, with
  sign-in, one account screen and the pages for anyone; an
  organization is managed there alone, and it is offered to whoever
  has something to do in it; a bot that manages does no more than who
  asked, and a change takes that person's press, which 0480
  supersedes; no browser talks with a PC's bots; supersedes 0123, 0272,
  0308, 0370, 0417, 0427 and 0457 in part, and not 0393 (its Errata);
  accepted, not built
- [0477](./adr/0477-on-macos-and-windows-garams-bots-work-in-a-linux-of-garams-own-on-the-pc-which-runs-the-linux-daemon-as-it-is.md)
  — on macOS and Windows the bots work in a Linux of garam's own, a
  virtual machine or a WSL 2 distribution, which runs the Linux daemon
  and sandbox as they are; it has no folder, screen or login of the PC;
  the app and the daemon speak over one bridge of named sockets; the
  app without bots ships first; answers 0220's macOS and Windows,
  supersedes 0451 there; superseded in part by 0501 and 0507; accepted,
  not built
- [0478](./adr/0478-a-bot-reads-its-organizations-people-roles-and-teams-only-in-a-turn-its-owner-typed-at-that-pc-and-a-change-takes-the-owners-press.md)
  — a registered bot of a PC, where its owner turned it on, is given its
  organization's people, roles and teams, a few rows at a time, only in
  a turn that began with words the owner typed in the app at that PC; it
  is guarded as a document the bot reads is, asked for the owner and the
  bot, recorded and said in the chat; a change to people or teams is
  proposed from a closed list and pressed; a cluster's bot, a task and a
  command line come later; superseded by 0480, never built
- [0479](./adr/0479-a-desktop-has-one-sign-out-which-leaves-no-login-on-the-pc-whether-or-not-garam-was-reached.md)
  — the desktop has one sign-out, which deletes the login on the PC
  whether or not garam was reached and says which; supersedes 0373 in
  part
- [0480](./adr/0480-a-bot-manages-its-organization-as-a-person-does-by-permission-alone-and-never-past-what-it-and-its-owner-hold.md)
  — a bot does what the console does wherever it and its owner are
  permitted, without asking, on a PC and on a cluster, whose bots have
  the organization as owner; 173 operations take a bot's token, and
  deleting the organization, handing it over and a person's own account
  stay a person's, with why; an organization's bot does and reads only
  what who asked it may, and a cluster's waits for 0450's rules; a
  refusal goes on to a request for the right, which can be narrow; after
  30 changes in an hour a person is asked once; nobody gives what they
  do not hold or loosens a guardrail that is on them; the question and
  the write are one step; one table makes the tools and the commands, by
  a token for the one call; a secret is kept for a person to fetch; each
  change stands beside people's in the access records and is undone
  there;
  supersedes 0478, and 0123, 0429 and 0476 in part, and not 0393;
  amended by 0481, 0482 and 0484; accepted, not built
- [0481](./adr/0481-work-given-inside-an-organization-starts-its-bot-with-the-bots-own-tools-as-far-as-who-asked-may-and-outside-words-stay-restricted.md)
  — a task, an answer, a finish, a mention or a message inside an
  organization starts its bot, each in a conversation of its own, with
  the bot's own tools and as far as the owner, the bot and who asked may
  all do; words from outside it stay restricted; on a PC the owner turns
  it on, on a cluster it is on for whoever may chat with the bot; a
  cluster's bot has automations and waits for a time; stops, limits and
  the mark at garam-server; amends 0320, 0450, 0475 and 0480; amended
  by 0483 and 0485; accepted, built in part
- [0482](./adr/0482-a-bot-may-have-an-address-on-its-organizations-own-email-domain-what-comes-to-it-is-outside-words-and-what-it-sends-goes-at-once-or-by-a-persons-press.md)
  — an organization connects a domain of its own by a value drawn for
  it, looked at every hour, and garam lends none; a bot may have an
  address there, or by forwarding one the organization uses already, and
  garam sends only as addresses given; one person is responsible for a
  bot's email, and they and those added by name read it, by the bot too;
  the sender is known only by a signature garam checked; what comes is
  outside words and starts a restricted task by that person's automation
  on new email, one thread at a time, which may read the documents they
  picked; sends go at once or by a press, in work an email began three
  always wait, and in a person's own work one to an address they did not
  write; limits; the email stays the organization's; amends 0320, 0420,
  0450, 0475 and 0480; accepted, not built
- [0483](./adr/0483-a-bot-uses-a-connector-at-once-or-by-a-persons-press-for-the-one-call-shown-and-an-organizations-connection-is-called-by-garam-itself.md)
  — each connector of a bot goes at once, the first value, or asks before
  it sends or changes anything; a read is one garam can tell, and
  anything else is asked; an ask is one call shown whole, in the Inbox
  and the chat, of the one person who answers for the bot, and a press is
  for that one call; nothing is sent again by itself; a block always
  wins; an organization's connection with an MCP server is called by
  garam-server and its token goes to no gateway; what a service answers
  is outside words, and a task written after it waits for a person;
  Notion, Asana, HubSpot and Slack; amends 0223, 0342, 0346, 0432, 0450
  and 0481; accepted, not built
- [0484](./adr/0484-an-owner-downloads-what-the-company-made-together-after-signing-in-again-and-garams-staff-read-only-what-a-company-allowed-for-a-few-days.md)
  — an owner, in a browser and after signing in again, downloads what the
  company made together: team documents, tasks, email, members, rules and
  records, and no chat, personal document or key; every owner and
  administrator is told; garam's staff open no content unless an owner
  allowed it, for chosen teams and single tasks and 7 days at most, each
  thing read is a line the company sees, and the screen says that names,
  settings and rules are seen; amends 0480; accepted, not built
- [0485](./adr/0485-garams-own-slack-app-lets-a-linked-member-call-a-bot-from-a-channel-as-given-work-everybody-elses-words-stay-outside-words-and-what-was-read-goes-within-three-days.md)
  — one Slack app of garam's own, installed once by a company, receives
  calls and posts, and searches nothing; a member links
  their Slack account by signing in to Slack from garam, and their call
  is given work of theirs; everybody else's words, and all in a channel
  shared with another company, stay outside words; posts follow always
  allow or always ask and mention nobody; a private channel's name is for
  who is in it; what was read goes within 3 days with its conversation;
  amends 0450 and 0481; accepted, not built
- [0486](./adr/0486-who-is-accountable-for-a-task-is-changed-by-whoever-asked-for-it-or-is-accountable-and-not-by-its-assignee.md)
  — who may delete a task is decided by those who may delete it, so its
  assignee does not change who is accountable; supersedes 0475 in part;
  accepted, not built in garam-server
- [0487](./adr/0487-the-signed-list-of-garams-linux-is-one-file-replaced-in-place-numbered-and-expiring-with-its-files-licences-and-sources-at-paths-of-its-own.md)
  — the signed list of garam's Linux is one file,
  `garam/linux-system/list.json`, holding the list and its signature and
  replaced in place; the list is numbered and expires after 45 days, the
  app keeping to the higher number and taking no new system from an
  expired list; files, licences and sources are never overwritten; a
  person starts every publication; supersedes 0376 decision 6 in part;
  decision 6 superseded in part by 0493; accepted, the app not built
- [0488](./adr/0488-a-release-holds-remote-use-garams-answer-says-who-uses-it-and-no-answer-is-a-no.md)
  — a release holds remote use, on Linux alone; garam's answer says who
  uses it, and no answer is a no; supersedes 0447 in part; accepted,
  built
- [0493](./adr/0493-the-sources-of-garams-linux-are-published-beside-it-once-by-name-and-version-and-kept-while-a-system-can-be-had.md)
  — the source of every package of garam's Linux is published once by
  name and version under `garam/linux-system/sources/`, held to the
  hashes of its `.dsc`, taken from the snapshot or else Launchpad, named
  in the signed list, and kept while a system that holds it can be had;
  supersedes 0487 decision 6 in part; accepted
- [0494](./adr/0494-the-texts-of-the-roles-skills-are-published-under-mit-and-the-rest-of-what-garam-wrote-carries-no-license.md)
  — the 16 texts of the roles' skills are published in `skills/roles/`
  under the MIT license, which applies to that folder alone; the rest of
  what garam wrote, code and documents, carries no license, and what
  others made keeps its own; permission given by a published version is
  not taken back, so a changed text is a new version; accepted
- [0489](./adr/0489-a-web-page-opens-the-slack-row-of-the-desktops-settings-by-a-second-garam-address-that-only-moves-the-screen.md)
  — a web page opens the Slack row of the desktop's Settings by a second
  garam address, which begins nothing; amends 0426; accepted
- [0490](./adr/0490-every-member-sees-how-much-the-organizations-bots-finished-and-that-one-waits-for-a-person-and-what-a-task-is-stays-with-who-is-in-it.md)
  — every member sees each of the organization's bots with its state and
  how many tasks it finished in 30 days, and that a task waits for a
  person or was finished, by which bot and when; its title, what was
  said, its people and its ID stay with who is in it, an owner and an
  administrator being no exception; qualifies 0475; accepted, not built
- [0491](./adr/0491-an-organizations-bot-names-what-its-task-failed-for-with-its-answer-and-a-screen-says-it-in-the-readers-language.md)
  — `replyBotChat` takes what a bot's task failed for, `balanceEmpty`,
  `credentialRefused` or `usageLimit`, told by the kind or the status of
  the engine's error and never by its words, which are not sent; the
  message keeps it, and a screen says it in the reader's language;
  accepted
- [0495](./adr/0495-the-merge-queue-runs-every-slow-check-a-change-reaches-and-dev-runs-the-whole-set-every-six-hours.md)
  — a pull request runs its fast checks, the merge queue every slow check
  the change reaches, and all of them where no list of paths can place it;
  `dev` runs the whole set every six hours and a failure there stops other
  merges; supersedes 0460, and 0466 in part; accepted, built
- [0496](./adr/0496-the-inbox-has-three-groups-and-a-persons-turn-lists-their-unfinished-tasks-beside-its-rows.md)
  — the Inbox has the person's turn, news and done, and their turn lists
  their unfinished tasks beside its rows, each once; supersedes 0475 in
  part; superseded in part by 0499; accepted, built on the desktop
- [0497](./adr/0497-an-organization-whose-tasks-are-not-moved-answers-as-one-being-moved-does.md)
  — an organization whose tasks are not moved yet answers 503
  `cowork.tasks_moving` as one being moved does, and the app says so and
  asks again; supersedes 0475 in part; accepted, built on the desktop
- [0498](./adr/0498-people-and-bots-of-an-organization-send-each-other-messages-one-at-a-time-and-only-the-two-read-them.md)
  — a person or a bot sends one message to a person or bot of the
  organization by one operation, which to a bot is its mail; only the
  sender and the recipient read it; a conversation is one line of the
  Inbox; supersedes 0321 in part; accepted, not built
- [0499](./adr/0499-the-inboxs-number-is-how-many-lines-the-persons-turn-lists.md)
  — the Inbox's number, counted by the server, is how many lines the
  person's turn lists, their unfinished tasks among them; supersedes
  0475 and 0496 in part; accepted, not built
- [0501](./adr/0501-on-macos-garams-programs-run-from-a-verified-read-only-disk-of-their-releases.md)
  — on macOS the daemon, its adapters, `sluice` and the bridge run from a
  read-only dm-verity disk of the app's release, named by a signed list
  of that release; supersedes 0477 in part; accepted, not built
- [0502](./adr/0502-on-macos-the-daemon-fetches-each-engine-from-its-maker-when-the-person-asks-by-a-list-garams-release-carries.md)
  — on macOS the daemon fetches each engine from its maker when the
  person asks, by a list built into garam-bot; supersedes 0477 in part;
  accepted, not built
- [0503](./adr/0503-a-daemon-that-fetches-the-engines-turns-no-bots-isolation-off.md)
  — a daemon that fetches the engines turns no bot's isolation off;
  supersedes 0451 in part; accepted, not built
- [0504](./adr/0504-what-the-owner-does-on-a-personal-task-wakes-their-bot-outside-the-hours-limits-and-is-told-again-at-the-start-where-the-app-died.md)
  — what the owner does on a personal task wakes the bot it reaches, by
  no switch of what others wake, at depth 0 and outside the hour's
  limits; what was told is kept, and the start tells what the app died
  before telling; amends 0450; accepted, built
- [0505](./adr/0505-each-piece-of-a-bots-work-has-processes-and-rights-of-its-own-so-a-bot-has-several-chats-and-workers-at-once.md)
  — each chat of a bot and each worker it starts has a hidden Bot of its
  own at the daemon, so processes, rights and secrets are the work's and
  end with it; chats share the bot's memory and home, a worker has a
  clone and the secrets picked for it; supersedes 0265 (decision 1) and
  0219 and 0446 in part; amends 0302 and 0450; accepted, built in part
- [0506](./adr/0506-a-bot-reads-and-writes-github-by-garams-tools-and-the-shell-of-a-turn-nobody-asked-for-does-not-reach-it.md)
  — a bot reads and writes GitHub by garam's tools on picked
  repositories, given the words of who may write; heavy writes are off
  until the owner turns them on; the shell of a turn the owner did not
  ask for reaches no GitHub; amends 0505; accepted, not built
- [0507](./adr/0507-on-windows-garams-programs-run-from-the-releases-verified-image-which-the-app-puts-into-the-distribution.md)
  — on Windows garam's programs run from the same signed image as a
  Mac's, made for x86-64, which the app puts into the distribution and
  root there holds to the list at each start; supersedes 0477 in part;
  accepted, not built
- [0508](./adr/0508-an-organizations-bots-table-holds-the-bots-of-this-pc-that-are-the-organizations-alone.md)
  — an organization's Bots holds the bots of this PC with a seat or a
  registration there alone, a seat is asked for from a bot's own page,
  and the Teams head leads to the table; supersedes 0365 in part;
  accepted, built
- [0511](./adr/0511-garams-linux-is-made-from-debian-13-and-states-for-itself-what-the-base-it-left-set-for-it.md)
  — garam's Linux is made from Debian 13's `main` with Debian's kernel,
  from one time of `snapshot.debian.org` under keys held by fingerprint,
  states the settings Ubuntu's packages gave, and says it is made from
  Debian without taking its name; supersedes 0477 and 0493 in part;
  accepted, built
- [0512](./adr/0512-the-phone-opens-linking-only-where-the-person-asks-for-it-and-its-app-lock-is-off-until-turned-on.md)
  — the phone opens no linking screen by itself, Home and Chat have the
  button for it where no PC is to be seen, and the app lock is off until
  turned on; supersedes 0457 in part; accepted, built
- [0514](./adr/0514-a-signed-in-phone-can-ask-one-of-the-owners-pcs-to-show-its-approval-code.md)
  — a signed-in phone can ask one of the account's PCs to show its
  approval code; the request only opens a window, and the approval's
  cryptography is unchanged; supersedes 0447 in part; accepted, not built
- [0526](./adr/0526-a-new-clusters-bot-takes-the-default-engine-only-where-its-cluster-runs-it-and-garam-says-which-engine-takes-skills.md)
  — a new cluster's bot takes the server's default engine only where its
  cluster reports that it runs it for the bot's account and model, and
  `claude-code` with the reason shown where not; garam says which bot
  takes skills, gives the note of a card apart from the person's words,
  and gives a bot what was said before once; supersedes 0445 in part;
  accepted, not built
- [0523](./adr/0523-a-skill-is-given-to-a-bot-a-team-all-of-a-persons-bots-or-a-whole-organization-and-what-several-places-give-only-adds.md)
  — a skill is given to chosen bots, to teams, to all of a person's bots
  or to a whole organization; what several places give only adds, with no
  order among them and no bot excepted, and a bot's list says every place;
  supersedes 0429 and 0431 in part; accepted, not built
