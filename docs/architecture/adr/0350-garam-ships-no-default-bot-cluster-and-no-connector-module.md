# ADR 0350: garam ships no default bot cluster and no connector module

> Status: accepted
> Date: 2026-12-20

Drafted for the cleanup of decisions that outlived their code (cupa's
check of 2026-12-20). 0349 is the last on `dev` when this is written,
so this takes 0350.

## Context

- **ADR-0325** decided that garam.sh offers no bot cluster in the first
  release, and that an organization runs its bots on a cluster it
  registers and operates. The default cluster of ADR-0246 was left in
  the code behind `GARAM_DEFAULT_CLUSTER` and the chart's
  `defaultCluster`, off by default.
- **ADR-0196's module `connector/`** held one program,
  `connector/cmd/default`, the default cluster's connector. The
  connector of an organization's cluster is garam-bot's,
  `bot/operator/cmd/connector`, and ADR-0331 removed the host connector.
  Nothing imports `connector/`.
- **Rule 2 of the index** says a changed decision means a new ADR that
  supersedes the old one.

## Decision

1. **garam ships no default cluster.** `api/openapi.yaml` and
   `api/machine.yaml` carry no `defaultCluster` field, no
   `default-cluster` tag, no route and no schema of it: the operator's
   instance list and registration token routes are removed, and the
   `Instance` and `ChatBot` schemas lose `defaultCluster`.
2. **garam ships no `connector/` module.** The module, its release
   tags, its `go.work` and `tooling/ci/modules` entries and its
   dependency updates are removed.
3. **garam-server drops the same in step.** Its code, its
   `GARAM_DEFAULT_CLUSTER` setting, the chart's `defaultCluster`, and the
   `garam-default-cluster` app with its installations, instances and
   operator record (by a migration) go, in the pull request that
   follows the one that carries this ADR.
4. **ADR-0196 and ADR-0246 are superseded** in what ADR-0325 left of
   them. ADR-0196's interface 4 as garam-bot's stands.

## Consequences

- A client of the contract that read `defaultCluster` reads nothing
  there; the SDKs, the CLI and the desktop's bindings are generated
  again.
- `docs/convention/stack-go.md` still names `connector/internal/declaration`
  as an example; that file is the PM's and is reported, not edited here.

## Signs the decision was wrong

- garam.sh offers a bot cluster again.

## Options considered

- **Keep it off behind its setting.** Nothing turns it on, and the code
  and the contract would go on describing a place no one can reach.
