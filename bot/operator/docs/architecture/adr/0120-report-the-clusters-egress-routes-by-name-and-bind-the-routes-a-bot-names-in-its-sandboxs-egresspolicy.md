# ADR 0120: Report the cluster's egress routes by name, and bind the routes a Bot names in its Sandbox's EgressPolicy

> Status: accepted; amends ADR-0091 decision 1; decisions 1 to 3 superseded by garam ADR 0442 where they name the `EgressRoute`
> Date: 2026-12-18

Decided for garamsh/garam#2715, with garam root ADR-0341, on mvmd ADR 0173 and 0175 (mvmd commit `2e7abdb4a74397057ef7a7decb37340b7a9c8e35`) and garam-bot ADR 0096 decision 3.

## Context

- An organization's API keys and model routes are registered on its own cluster alone, and garam knows their names only (garam#2715, garam root ADR-0341). mvmd's `EgressRoute` (`mvmd.garam.sh/v1alpha1`, cluster-scoped, mvmd ADR 0175) is one: hosts, an optional path prefix, for a model API its provider and allowed models, and a reference to the `Secret` holding its key, which the egress gateway alone reads. Its `Ready` condition says whether the key is there (`KeyMissing`) and whether the route was taken (`Rejected`), with a message that never holds a value.
- A workspace uses a route by naming it in an `EgressPolicy` (namespaced, mvmd ADR 0173) that its Pod's `mvmd.garam.sh/egress-policy` annotation names. It sends the route's placeholder, `{mvmd-route:<name>}`, where the key goes, and reaches a model route at the gateway's LLM listener under `/llm/<name>/`.
- garam-bot ADR 0096 decision 3 has garam write a route's name in a Bot's `EgressPolicy` and nothing else of it, and leaves the connector with no model issuer until a place binds a route by name. A Bot names the accounts its harness may use in interface 1's `spec.agent.accounts` (ACCT-1), which garam declares.
- garam never reads an organization's cluster (garam#2998): what it knows of one arrives in the connector's reports (interface 4).

## Decision

1. **The connector reports each `EgressRoute` by name, hosts, provider, allowed models and `Ready` state** (interface 4 release 0.13.0, REP-15), read on each declaration pass from the API server, uncached, sorted by name. A report never carries a route's `secretRef` or `connection`. Where the connector holds no right to list routes or the cluster has no `EgressRoute` kind, the report carries no `routes` member and garam takes the cluster's routes as unknown; a failed read is logged and the pass goes on without them.
2. **`connector.readRoutes`, false by default, renders the one right**: a ClusterRole `<release>-connector-routes` holding `get`, `list` and `watch` on `egressroutes` of `mvmd.garam.sh`, bound to the connector's ServiceAccount alone, rendered only with garam on. It holds no right on a `Secret`.
3. **The agent-sandbox place binds the model routes a Bot names.** Its model issuer reads the cluster's routes at each acquire and binds each model route that `spec.agent.accounts` names, or every model route of the cluster where the list is empty (ACCT-1), each under its own placeholder, and none for a Bot whose `spec.agent.paidKeys` is not true, since a route's key is a paid API key (ACCT-2), as interface 3 secret bindings (GATE-2). The provider writes the Sandbox's `EgressPolicy`, named as the Sandbox and owned by it, with those routes, and the Pod's annotation names it; a replace rewrites or deletes it. The workspace's model base URL is the place's `--agent-sandbox-model-gateway-url` under `/llm/<route>/`, for the first bound route whose `Ready` is `True`, and its model token is that route's placeholder. A Bot that binds no ready route waits, as before.
4. **Interface 3 release 0.17.0 names a gateway's own placeholder.** mvmd's gateway answers a route's key at the route's placeholder alone, so the agent-sandbox provider reports `SecretBindings` and refuses a binding under any other placeholder as `ErrInvalid`; the suite's `Subject.Placeholder` names the placeholder such an implementation takes. The agent-sandbox Role gains `get`, `create`, `update` and `delete` on `egresspolicies` in its namespace.
5. **ADR-0091 decision 1 is amended for the routes' read alone.** Nothing else is listed or watched cluster-wide, and the manager gains nothing.

## Consequences

- A route's key never passes through garam or the connector: the administrator registers the route and its `Secret` on the cluster as mvmd's operator guide says, and garam shows its name and state.
- Routes are read at each pass, on a change or the resync, so garam learns of a new or changed route within one resync at worst, as of the `TrustPolicy`.
- The Pod place binds no route, and a Bot there that reaches its model with an API key keeps waiting.
- `test/chart` checks the routes' right renders alone with `readRoutes` and garam on, and the agent-sandbox Role's `egresspolicies`. envtest holds the read of a route by name that carries no key reference. The provider's tests hold the policy's routes, owner, annotation, rewrite and deletion, and the refused placeholder.

## Rejected

- **A placeholder garam draws per workspace.** mvmd's gateway answers a route at the route's own placeholder, so a drawn one would reach no key.
- **A new Bot field for the routes.** `spec.agent.accounts` already names the accounts a harness may use (ACCT-1), and a route is one.
- **Reading routes through the manager's cache.** It would need a cluster-wide watch for a list that the pass reads once and that changes rarely.
