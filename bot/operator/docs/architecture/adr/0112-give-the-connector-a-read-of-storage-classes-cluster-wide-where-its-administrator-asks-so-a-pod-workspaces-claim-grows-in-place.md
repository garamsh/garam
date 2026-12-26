# ADR 0112: Give the connector a read of storage classes cluster-wide where its administrator asks, so a Pod workspace's claim grows in place

> Status: accepted; amends ADR-0091 decision 1
> Date: 2026-12-15

Decided for garamsh/garam#2935, whose decision comment of 2026-12-15 (Orca Theo) has the Pod provider read a storage class's `allowVolumeExpansion` (garam-bot ADR 0094, interface 3 LIFE-8). The chart's side, whether the right is rendered by default or on request, was put to the owner on the issue with the recommendation this ADR takes.

## Context

- Interface 3's release 0.15.0 grows a workspace's data volume in place where the provider reports `Capabilities.GrowDisk` (garam-bot ADR 0094). The Pod provider reports it where the cluster's default storage class allows volume expansion, and checks a claim's own class before it grows the claim.
- A StorageClass is cluster-scoped, so reading one needs a ClusterRole. ADR 0091 decision 1 gives the chart's programs no ClusterRole, and ADR 0099 widened it to the workspace namespace's Role alone; the one ClusterRole the chart renders is the default cluster's organization read (garam ADR-0313), behind its own value.
- A StorageClass holds no secret: its provisioner, its parameters and whether it expands. Reading it changes nothing in the cluster.
- Without the read, the provider answers a forbidden read as a class that grows nothing, so a larger disk is refused, naming why, as before 0.15.0.

## Decision

1. **`workspaces.pod.growDisk`, false by default, renders the one cluster right**: a ClusterRole `<release>-connector-storage-classes` holding `get` and `list` on `storageclasses` of `storage.k8s.io` and nothing else, and a ClusterRoleBinding of it to the connector's ServiceAccount alone. It is rendered only where the bots' workspaces are on.
2. **ADR 0091 decision 1 is amended for it alone.** The chart's runtime rights stay Roles in named namespaces, but for this read where the administrator turns it on, and the default cluster's organization read. Neither program gains any other cluster-scoped right, and the manager gains nothing.
3. **Off, nothing changes.** The chart renders no cluster right and tells the connector so (`--pod-workspace-grow-disk=false`), whose provider then reads no storage class, reports `GrowDisk` false, and a WorkspaceClass's larger disk is answered 422 `unsupported` naming the difference, its data kept.

## Consequences

- An administrator whose default storage class allows expansion turns the value on, and a class's larger disk reaches each Pod workspace at its next acquire with its data.
- The chart's test of its invariants renders every value set with no cluster right, and a test of its own checks that the value renders this ClusterRole and its binding and nothing else.
- Someone running code in the connector's Pod can list the cluster's storage classes, which name provisioners and their parameters, and nothing more.

## Rejected

- **Rendering the right whenever the workspaces are on.** It widens every user's install beyond named namespaces for a growth most do not need, which ADR 0091 decision 1 exists to refuse.
- **A chart value that says whether the default class expands.** It would fall behind the cluster's own class, and cannot tell a claim made under another class, which the provider reads before it grows a claim.
