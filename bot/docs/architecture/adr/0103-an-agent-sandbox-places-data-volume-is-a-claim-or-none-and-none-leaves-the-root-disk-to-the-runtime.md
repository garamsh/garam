# ADR 0103: An agent-sandbox place's data volume is a claim or none, and none leaves the root disk to the runtime

> Status: accepted
> Date: 2026-12-20

Drafted for garamsh/garam#3173, found while checking the provider on a real cluster (garamsh/garam#3025). It replaces the part of ADR 0095 decision 2 that gave every Sandbox a claim template, and the part of decision 4 that kept the claim.

## Context

- ADR 0095 gave every workspace one volume claim template, `data`, so a stopped workspace keeps its files in a PersistentVolumeClaim.
- On the first cluster the provider met, the Sandbox's Pod was scheduled on a node of the VM runtime, but its claim named the cluster's default StorageClass, whose driver runs on other nodes: the claim never bound and the Sandbox waited at `DependenciesNotReady` before any VM started.
- The VM runtime on that cluster keeps no data in a claim. A Pod's volumes reach the node and not the VM, so a workspace's files live on the VM's root disk, a file on the node's state disk, which the runtime keeps across a suspend and a resume.
- garam does not name the VM runtime in its code (sauce's direction, recorded on garamsh/garam#3173): the provider needs a value that says who keeps the data, not which runtime it is.

## Decision

The place sets `DataVolume` to one of two values, and empty is the first. `claim` is what ADR 0095 decided: a claim template `data`, mounted at `/workspace`. `none` gives the Sandbox no claim template and the container no data mount, and the runtime keeps the workspace's root disk across a stop and a start. The provider checks nothing about the cluster to choose; the place says which it is, and a value other than the two is refused when the provider is made. Under `none` the disk's size is the container's `ephemeral-storage` limit, `Resources.DiskBytes`, which the runtime reads for the root disk; a request is not set, so the size is not held against the node's capacity.

Under `claim` the place may name the claim's StorageClass, and empty leaves the class to the cluster's default. The claim is deleted with its Sandbox, so a class whose `reclaimPolicy` is `Delete` removes the files with it, and the class a place names is where its operator decides how the volumes behind the claims are kept. A StorageClass named under `none` is refused when the provider is made, since there is no claim for it to hold. A Sandbox's claim templates cannot be changed, so a Sandbox keeps the class it was made with.

The same holds for the data volume: a Sandbox made under one value is not given the workload of the other. A `Create` whose spec differs from the one the Sandbox was made with is refused as unsupported and writes nothing, since the new template would mount a claim the Sandbox does not have or leave its claim unmounted, and ending the Pod of a Sandbox with no claim deletes the files in its `emptyDir`. Moving the files is the operator's; the provider does not copy them.

## Consequences

- A cluster whose runtime keeps the root disk runs the provider without a StorageClass on its nodes.
- Under `none` the data survives a stop and a start on the same node (DATA-1) and a replace that goes through a suspend (LIFE-7, which the provider does), and is lost when the Pod is deleted while running, when the Sandbox is deleted and made again, or when the node is drained; a stopped workspace cannot move to another node. A disk is not grown or shrunk (LIFE-8), so `GrowDisk` stays false.
- Under `none` the suspend snapshot is the only copy of the files, so a replace that changes no image keeps it, though it drops it under `claim`. The node may make the Pod from that snapshot with the old memory, so a new size or environment may not reach the workspace (garamsh/garam#3405).

## Signs the decision was wrong

- A third way to keep data appears that neither value names, and the place needs a third value.
- A runtime that keeps the root disk loses it on a suspend, and the place that set `none` loses a bot's files.

## Errata

- 2026-12-22: under `none` the data does not survive a replace that changes an image, since the provider drops the suspend snapshot taken of the other images (garamsh/garam#3219, garamsh/garam#3222, garamsh/garam#3319).
