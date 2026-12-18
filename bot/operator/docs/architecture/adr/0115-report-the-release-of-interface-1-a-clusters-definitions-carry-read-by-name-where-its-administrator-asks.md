# ADR 0115: Report the release of interface 1 a cluster's definitions carry, read by name where its administrator asks

> Status: accepted; amends ADR-0091 decision 1; decision 3's default superseded by ADR-0121
> Date: 2026-12-17

Decided for garamsh/garam#3083. Whether the read is on by default was put to the owner on that issue, with the recommendation to render it by default; until the owner answers, it is off by default, as ADR 0091 decision 1 has it.

## Context

- Interface 1's versioning has a writer write no field newer than the release a cluster's definitions carry, under `bot.garam.sh/spec-release.v1alpha1` on each CustomResourceDefinition (interface 1 VER-1). A cluster of an earlier release refuses a Bot carrying `workspaceStart` (0.13.0) or `plugins` and `workspaceRestart` (0.15.0) as unknown fields (SCH-3).
- garam reads one thing of a cluster's software in a report, `connector.version`, and it is not that release: Helm installs the definitions apart from the connector, may be told to skip them (ADR 0091 decision 3), and never upgrades them. garam-bot ADR 0093 recorded that garam does not read a cluster's release, and garam-server's plugin routes refuse 0.15.0's fields on every cluster but the default one, whose release garam's own deployment names (garamsh/garam-server#38).
- A CustomResourceDefinition is cluster-scoped, so reading one needs a ClusterRole. ADR 0091 decision 1 gives the chart's programs none; ADR 0112 gave the connector one, behind a value off by default, for the storage classes.
- A definition holds the schema of its kinds and no secret. Its schema is already published to every authenticated client through the API server's OpenAPI discovery, which the default `system:discovery` binding opens. That publication carries the schema alone, not the definition's annotations.

## Decision

1. **Interface 4 release 0.10.0 adds REP-12, `connector.definitions.release`:** the lowest release the four declared kinds' definitions carry. A client that cannot read all four, or finds one carrying no release, leaves the member out, and a server reads such a report as from a cluster whose release it does not know. A server refuses a member that is not a release. A server of an earlier release ignores the member, and a report without it, a client of an earlier release's among them, is accepted as before.
2. **The connector reads the four definitions by name, their metadata alone, at each pass**, uncached and apart from the watched namespaces' cache. A definition it may not read, or the cluster does not hold, is left out; any other failure leaves the release out of that pass's report and never stops the pass applying. A change of release is a change of view, so it is reported within REP-4's moments.
3. **`connector.readDefinitions`, false by default, renders the one right**: a ClusterRole `<release>-connector-definitions` holding `get` on `customresourcedefinitions` of `apiextensions.k8s.io`, its `resourceNames` the four definitions, and a ClusterRoleBinding of it to the connector's ServiceAccount alone. It is rendered only with garam on, since only then does the connector report.
4. **ADR 0091 decision 1 is amended for it alone.** Neither program gains any other cluster-scoped right, nothing is listed or watched cluster-wide, and the manager gains nothing.
5. **garam's default-cluster connector reports the same member**, from the same read through its own Kubernetes client, where the rights its deployment grants allow it.

## Consequences

- With the value on, garam learns each cluster's release from its next report and can write 0.15.0's fields to a cluster that carries them, with no setting of its own. Off, the cluster's release stays unknown to garam, as before this record.
- Someone running code in the connector's Pod with the value on can read the four definitions, which name the kinds' schema and nothing more.
- `test/chart` checks that the value renders this ClusterRole and its binding and no other cluster right, and none with garam off.

## Rejected

- **A chart value naming the release.** It is the chart's release, not what the cluster holds: Helm does not upgrade the definitions, and an installer may skip them.
- **Reading the OpenAPI discovery the default binding opens.** It needs no right, but it publishes the schema without the annotation that states the release, so the connector would have to infer a release from the fields present, keeping a table of each release's fields that goes stale with every release.
- **Probing with a dry-run apply of a Bot carrying each release's newest field.** It needs no new right, but it writes through admission on every pass, needs a probe object per release, and still answers only for the fields probed.
