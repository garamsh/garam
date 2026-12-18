# ADR 0121: Render the connector's read of the definitions by default, and keep the value that turns it off

> Status: accepted; supersedes ADR-0115 decision 3's default; amends ADR-0091 decision 1
> Date: 2026-12-18

Decided for garamsh/garam#3092, on the owner's decision there (2026-12-18): render the read by default.

## Context

- ADR 0115 has the connector report the lowest release of interface 1 the four declared kinds' definitions carry (cluster-connection REP-12), from a read of those definitions by name. Its decision 3 renders the one right that read needs behind `connector.readDefinitions`, false by default, because ADR 0091 decision 1 gives the chart's programs no ClusterRole and the default was put to the owner.
- Off, a cluster's reports name no release, and garam reads such a cluster's release as unknown (REP-12). garam then refuses the fields of interface 1 a cluster of an earlier release would refuse as unknown, `plugins` and `workspaceRestart` among them, with 409 on that cluster. So every organization cluster keeps them refused until its administrator turns the value on.
- The right is `get` on four CustomResourceDefinitions, named. A definition holds the schema of its kinds and no secret, and that schema is already published to every authenticated client through the API server's OpenAPI discovery, which the default `system:discovery` binding opens (ADR 0115 §Context).
- An administrator installing the chart reads its rights in the chart's README, which states each ClusterRole the chart renders.

## Decision

1. **`connector.readDefinitions` is true by default.** With garam on and the connector on, the chart renders ADR 0115 decision 3's ClusterRole `<release>-connector-definitions`, `get` on `customresourcedefinitions` of `apiextensions.k8s.io` with the four definitions as its `resourceNames`, and its ClusterRoleBinding to the connector's ServiceAccount alone, with no value set.
2. **The value stays, and false renders neither object.** An administrator who will not grant the read sets it false, and the cluster's reports name no release, as ADR 0115 has it off.
3. **The chart's README states the right among what the default install grants**, so the administrator who installs the chart sees it there.
4. **ADR 0091 decision 1 is amended for this read alone, by default.** Every other cluster right the chart renders stays behind a value an administrator sets, nothing is listed or watched cluster-wide for it, and the manager gains nothing.

## Consequences

- An organization cluster installed with the chart's defaults reports its release from the connector's next pass, and garam writes `plugins` and `workspaceRestart` to it where its definitions carry 0.15.0, with no step by its administrator.
- Someone running code in the connector's Pod of a default install can read the four definitions, which name the kinds' schema and nothing more.
- `test/chart` checks that the default render holds this ClusterRole and its binding and no other cluster right, that false renders neither, and that neither renders with garam or the connector off.

## Rejected

- **Keeping it off by default (ADR 0115 decision 3 as it stood).** Every organization cluster keeps `plugins` and workspace restarts refused until its administrator learns of the value and sets it, for a right that reads nothing the cluster does not already publish.
- **No right, inferring the release from the OpenAPI schema's fields.** Rejected in ADR 0115 for the same reason: the publication carries no release, so the connector would keep a table of each release's fields that goes stale with every release.
