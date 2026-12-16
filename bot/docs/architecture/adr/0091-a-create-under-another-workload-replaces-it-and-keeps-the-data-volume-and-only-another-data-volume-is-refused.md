# ADR 0091: A create under another workload replaces it and keeps the data volume, and only another data volume is refused

> Status: accepted
> Date: 2026-12-14

Decided for garamsh/garam#2267, on its decision comment of 2026-12-14 (Orca Theo): a spec difference the data does not depend on keeps the claim and the data and replaces the workload, a difference in the data is refused with its reason shown, and the boundary is recorded here.

## Context

- Which image a workspace runs is its place's configuration (interface 3 §Scope, interface 1's IMG-1), so an upgrade of the cluster connector or of the PC daemon changes the spec of every workspace it holds.
- Interface 3's LIFE-1 refused a `Create` under any other spec with `ErrConflict`, and no operation changed a spec. After aurora's upgrade of 2026-12-05, every acquire of `g10-bot` and `g10-crd-bot` was refused `503 temporarily_unavailable` ("holds another spec"), and only deleting the claim, with its data, let a workspace of the new image be made. The same holds for the daemon's `--workspace-image` and a WorkspaceClass's CPU or memory.
- Every built provider but the naru Machine's keeps its data volume apart from its workload: a claim beside a Pod, a named volume beside a container, a folder beside a sandbox, a disk beside a mvmd Machine. A stop and a start already end the workload and keep the volume (DATA-1).

## Decision

1. **LIFE-7, interface 3 release 0.14.0.** A `Create` of a name whose held spec differs from the given one only in what `SameData` does not compare (the image, CPU, memory, env, ports, egress, labels, socket directories, gateway hosts and secret bindings) replaces the workspace's workload with one of the given spec, keeps its data volume, and answers the workspace with `created` false and the new spec. A running workspace runs the new workload; a stopped one stays stopped and its next `Start` runs it. Release 0.13.0 is LIFE-6, ADR 0090.
2. **The data volume is the boundary.** `SameData` compares the disk's size and `FromSnapshot`. A difference there stays `ErrConflict`, since no backend changes a volume in place for every provider; the refusal names the difference, which `DataDifference` words.
3. **No capability, no wire field.** A provider whose backend cannot replace a workload answers `ErrConflict` as LIFE-1 did, so a caller needs to know nothing new, and a provider of an earlier release behaves as before. The naru Machine provider is such a one (naru's Machine API changes no Machine), and the conformance suite takes its reason as `Subject.NoReplace`.
4. **The Pod, container, host sandbox and mvmd providers replace.** The Pod provider records the new spec on the claim, makes the network policy again and ends the Pod, which it makes again of the new spec where the workspace is meant to run. The container provider makes the container again on its volumes, the host sandbox ends its sandbox and starts one of the new spec on its folder, and the mvmd provider makes the Machine again on its data disk. A claim made under the old image names is one such spec, and moves the same way.
5. **The callers refuse a data difference as unsupported, naming it.** The cluster connector and the PC daemon answer a `Create` that `ErrConflict` refused, where `DataDifference` between the held spec and theirs is not empty, as 422 `unsupported` with that difference in the description, so the Bot's runtime records the refusal and stops reading it as a passing outage. Neither deletes the data to resize it: a size change takes the workspace's deletion by whoever decides the data may go.

## Consequences

- An upgrade's image reaches every workspace at its next acquire, with no hand step and with its data. What a workspace held outside `DataPath` is gone, as after a stop.
- During a rolling upgrade of the connector, two replicas configured with two images each replace the workload at their own acquire until the old replica ends.
- The daemon judges the workspace it holds against the spec (`remakeHeld`) and replaces it with a Create that keeps the data volume, as LIFE-7 has the replacing providers do; only the naru Machine, which replaces nothing, is deleted and made again, and its data goes with it (garamsh/garam#2934).
- A disk that grows is refused like one that shrinks, though a claim whose storage class allows expansion could grow in place; that is garamsh/garam#2935.

## Rejected

- **A new `Replace` operation and capability.** It needs a wire RPC and a capability field for what every caller does anyway on a conflict, and a caller that calls it on `ErrConflict` behaves as `Create` now does.
- **A snapshot, a delete and a create from the snapshot.** It needs `Capabilities.Snapshot`, which the container and host providers lack, leaves `FromSnapshot` in the spec for ever, and copies the whole volume for an image change.
- **The caller deleting the workspace on a conflict.** It loses the Bot's home, which ADR 0059 keeps on the data volume.
- **Answering a data conflict 503 as before.** The client retries it for ever and the Bot shows no reason.
