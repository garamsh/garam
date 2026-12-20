# ADR 0353: the cluster-connection spec and the public API name no VM executor, and the workspace node API is garamsh/sandbox-capabilities'

> Status: accepted
> Date: 2026-12-20

Drafted for bundle 3 of #3174. 0352 is the last on `dev` and in an open
pull request when this is written, so this takes 0353.

## Context

- **#3174** decides that garam and the VM executor part ways: the first
  release carries a public promise only, and garam's executor-specific
  names become neutral ones.
- `bot/api/cluster-connection/v1alpha1` and `v1alpha2` and
  `api/openapi.yaml` describe the node API call table, the node API's
  error tags, the `Route` and `TrustPolicy` shapes and the
  `connection_token` principal in the words of one executor.
- The names are agreed (Leo and Theo, 2026-12-20, on #3174): the group
  and annotations are `sandbox.garam.sh`, the workspace node API v1 lives
  in garamsh/sandbox-capabilities with the calls it has today, and its
  error tag is `tag:sandbox.garam.sh,2026:node-api/<name>`.

## Decision

**Decision (sauce, 2026-12-20, cupa cleanup):**

1. **The call table of `cluster-connection/v1alpha2` is the workspace
   node API v1 of garamsh/sandbox-capabilities.** CH-6 and CH-8 name that
   specification and no executor; the calls, their paths and query
   parameters do not change.
2. **A node API's own problem is
   `tag:sandbox.garam.sh,2026:node-api/<name>`** (CH-11), relayed as the
   node answered it.
3. **The `EgressRoute` and the `TrustPolicy` are the cluster's objects of
   group `sandbox.garam.sh/v1alpha1`,** and the `Route`, `TrustPolicySpec`
   descriptions of `cluster-connection/v1alpha1` and of `api/openapi.yaml`
   name no executor. The `connection_token` principal is the Sandbox's
   `sandbox.garam.sh/principal`.
4. **No old name is kept** (nothing is released yet).
5. The generated SDKs (`lib/platform-sdk-go`, `lib/platform-sdk-ts`) are
   generated again from `api/openapi.yaml`.

The pages link the specification at its tag `v1.0.0-rc.2`:
[garamsh/sandbox-capabilities](https://github.com/garamsh/sandbox-capabilities/releases/tag/v1.0.0-rc.2).

## Consequences

- A second implementation of the node API conforms to the same table
  without being named in garam's contract.
- A connector built before this change that reads
  `tag:mvmd.garam.sh,...` finds none: it relays the node's answer without
  reading the tag, so nothing it does changes.
- The provider's annotations, the operator's API group, and the chart's
  RBAC follow in the next pull request (bundle 4), and the executor
  that serves the new names is a tag the specification's owner cuts.

## Signs the decision was wrong

- The specification repository's node API v1 drifts from the call table
  these pages carry, so a connector must read both.

## Options considered

- **Keep the executor's names in the pages and add the neutral ones
  beside them.** Nothing is released, so the second name would only be a
  second thing to retire.
