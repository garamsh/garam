# ADR 0094: A larger disk grows a workspace's data volume in place where the provider reports it, and a smaller one stays refused

> Status: accepted
> Date: 2026-12-15

Decided for garamsh/garam#2935, on its decision comment of 2026-12-15 (Orca Theo): the Pod provider reads the storage class's `allowVolumeExpansion` when its capabilities are asked and keeps it a short while, and the capability's name, its wire field, the rule and the release are the ones the issue's specification proposes. It narrows ADR 0091's decision 2 for a larger disk.

## Context

- Interface 3's release 0.14.0 (ADR 0091, LIFE-7) replaces a workspace's workload and keeps its data volume, and refuses any difference of the data volume with `ErrConflict`: a disk of another size or another `FromSnapshot`. The cluster connector and the PC daemon answer that refusal as 422 `unsupported` naming the difference, and delete no data to resize.
- A WorkspaceClass whose disk grows therefore reaches none of its existing workspaces: each keeps its old disk until someone deletes it and its data.
- Some backends grow a volume in place. A Kubernetes claim whose storage class allows volume expansion grows when its storage request is raised, and keeps what it holds; the kubelet grows its file system on the next mount where the driver cannot while it is mounted. A container's named volume, a host folder, mvmd's data disk and a naru Machine's volume have no such operation.
- Which class a claim gets, and whether that class allows expansion, is the cluster's, not the place's configuration: an administrator can change it, and a claim made before keeps its own class.

## Decision

1. **LIFE-8, interface 3 release 0.15.0.** An implementation that reports `Capabilities.GrowDisk` grows the data volume in place for a `Create` of a name whose held spec has the same `FromSnapshot` and a smaller disk than the given one (`GrowsData`). It keeps everything under `DataPath`, deletes nothing to grow it, and answers the workspace with `created` false and the given spec; the rest of the spec is LIFE-7's, and the workload is replaced where the backend needs a new one to see the larger volume. A provider of an earlier release, and one without the capability, answers `ErrConflict` as before.
2. **A smaller disk stays refused by every implementation.** No backend shrinks a volume and keeps its data, so a smaller disk is `ErrConflict` with or without the capability, and the data volume and the held spec stay.
3. **A capability and a wire field.** `Capabilities.GrowDisk`, `grow_disk`, number 11 of `CapabilitiesResponse`, whose absence is an implementation that grows none. `DataDifference` words a larger disk as one the place does not grow in place and a smaller one as a shrink, so the callers' 422 says which.
4. **The Pod provider reads the storage class.** Its `Capabilities` reports `GrowDisk` where the cluster's default storage class, the one a claim it makes gets, has `allowVolumeExpansion` true; where more than one class is marked default it takes the newest, as Kubernetes does. A growing `Create` reads the claim's own class, the default where the claim names none, and refuses a claim whose class does not allow expansion with `ErrConflict` naming the class. Each class's read is kept 30 seconds, since every `Create` asks the capabilities.
5. **The growth is one patch of the claim.** The provider records the new spec and the larger storage request on the claim in one JSON patch tested against the claim's resource version as read, so a racing `Create` fails rather than overwrites, then ends the network policy and the Pod and makes them again of the new spec, which mounts the claim grown. The claim, and the volume it binds, are never deleted. The same patch now records a LIFE-7 replacement, which the provider's Role, holding `patch` and not `update` on claims, needs.
6. **The read of storage classes is the provider's one cluster-scoped right**, `get` and `list` on `storageclasses`. A place that gives the provider none has a forbidden read, which the provider answers as a class that grows nothing and logs; it then refuses a larger disk as before. The connector's chart gives it only where its administrator asks (operator ADR 0112).
7. **The other providers report it false** and keep refusing a larger disk: the container provider's named volume, the host sandbox's folder, mvmd's data disk and the naru Machine's volume have no growth in place, and none is made by a copy, a snapshot or a delete.

## Consequences

- On a cluster whose default class allows expansion and whose connector may read classes, a WorkspaceClass's larger disk reaches each workspace at its next acquire, with its data, and with its Pod made again.
- The callers change nothing: a growing `Create` succeeds, and the refusal they already map to 422 still covers a smaller disk and a growth the provider cannot make, now worded as which.
- A claim made under a class that allows no expansion keeps refusing a larger disk while the default class allows it; the refusal names the claim's class.
- The conformance suite runs the growth case where the capability is reported, the refusal of a larger disk where it is not, and the refusal of a smaller disk everywhere. A kind cluster's default class allows no expansion, so its run skips the growth case.

## Rejected

- **A snapshot, a delete and a restore into a larger volume.** SNAP-2 requires the restore's disk to equal the snapshot's, and the container and host providers have no snapshot; it would also copy the whole volume for a size change.
- **The capability from the place's configuration**, as `Capabilities.Egress` is. Whether a class allows expansion is readable from the cluster and changes with it, which a setting would fall behind.
- **Reading the class at every call.** Every `Create` asks the capabilities, and a class changes rarely.
- **Growing every claim whatever its class.** The API server refuses the request of a claim whose class does not allow expansion, so the refusal would come as a failure matching no sentinel, which the callers retry for ever, instead of the conflict that names it.
