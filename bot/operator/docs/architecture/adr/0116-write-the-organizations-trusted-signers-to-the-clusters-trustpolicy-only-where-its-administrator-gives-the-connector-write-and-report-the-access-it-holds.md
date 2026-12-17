# ADR 0116: Write the organization's trusted signers to the cluster's TrustPolicy only where its administrator gives the connector write, and report the access it holds

> Status: accepted; amends ADR-0091 decision 1
> Date: 2026-12-18

Decided for garamsh/garam#3054, the rest of garamsh/garam#3001: garam-bot ADR 0098 decision 7 and mvmd ADR 0122 item 13, with mvmd ADR 0149's `TrustPolicy`.

## Context

- mvmd enforces a cluster's trusted signers of workspace plugins and images from one cluster-scoped `TrustPolicy` (`mvmd.garam.sh/v1alpha1`), named `default` (mvmd ADR 0149). Its owner is the cluster's administrator; garam reads it, and writes it only where the administrator turns that on in garam's chart values, whose RBAC garam's chart makes (mvmd ADR 0149 decision 2).
- Trusted signers are the organization's setting (garam-bot ADR 0098 decision 7). garam holds no right on an organization's cluster (sauce, 2026-12-16): a setting reaches the cluster only through the connector, which makes every request (interface 4 T-1).
- What reaches the cluster from garam today is the declarations answer: the four declared kinds, namespaced, each a declaration with an identifier and generation that interface 1's marker records on its object (DECL-7, DECL-11). A `TrustPolicy` is none of these: cluster-scoped, mvmd's kind, one per cluster, and not owned by any record.

## Decision

1. **The organization's trusted signers travel on the declarations answer as `trustPolicy`** (interface 4 release 0.11.0, DECL-17), the `spec` of mvmd's `TrustPolicy` by its field names: a setting of the organization, not a declaration, with no identifier or generation, whole on every answer where the organization keeps one and absent where it keeps none. A server answers a held poll at once when it changes. The connector already polls the answer at least every 50 seconds, so the setting needs no route, poll or cursor of its own.
2. **`connector.trustPolicy.access`, `none` by default, is the administrator's choice of the connector's right:** `read` renders a ClusterRole `<release>-connector-trust-policy` with `get`, `list` and `watch` on `trustpolicies` of `mvmd.garam.sh`; `write` adds `create` and `update`; each is bound to the connector's ServiceAccount alone and rendered only with garam on. The chart passes the value as `--trust-policy-access`, and refuses any other.
3. **The connector writes only with `write`, and not when it reports only.** At each pass it reads the cluster's `default` policy by name, uncached. Where it may write and the latest answer carried a policy that differs from the cluster's, it makes `default` hold it, the whole spec, by a create or an update carrying the `resourceVersion` read. An answer without the member changes nothing, so an organization that clears its setting hands the policy back to the administrator. A failed read or write is logged and never stops the pass applying; the next pass tries again.
4. **Every report names the access, and with `read` or `write` the cluster's policy as read** (REP-13, `connector.trustPolicyAccess` and `connector.trustPolicy`), so garam shows the policy in force and lets the organization edit its setting only where the access is `write`. A server reads a report without the access as `none`, and the policy as display data (REP-9).
5. **The connector reads and writes the `TrustPolicy` as an unstructured object** by the protocol's field names, `TrustPolicySpec` in the protocol's package, and pins no module of mvmd's: the CRD's structural schema prunes what it does not name.
6. **ADR 0091 decision 1 is amended for this right alone.** The manager gains nothing, and nothing else is listed or watched cluster-wide.

## Consequences

- With `write`, a cluster enforces what the organization sets within a poll of the change; with `read`, the organization sees the administrator's policy and cannot change it; with `none`, garam knows nothing of it.
- Someone running code in the connector's Pod with `write` can change which signers the cluster trusts. That is the right the administrator chose to give, and the chart's value says so.
- garam's default-cluster connector sends no access, which a server reads as `none`.
- `test/chart` checks each access renders its right and no other, none with garam off, and the refusal of an unknown access. The connector's tests hold that only `write`, outside report-only, writes, and that the report carries the access and the policy read.

## Rejected

- **A fifth declared kind.** DECL-7's kinds are interface 1's and namespaced, and a declaration's marker names its record; a cluster's one policy would be marked by whichever record wrote last, and two records of one organization on one cluster would fight over one object.
- **A route of its own for the setting.** It needs a second poll and its own pacing beside the declarations long-poll, for a value that changes rarely and fits the answer the connector already reads.
- **Inferring the access from a SelfSubjectAccessReview.** It needs a right of its own to ask, and the administrator's choice in the chart already says it.
