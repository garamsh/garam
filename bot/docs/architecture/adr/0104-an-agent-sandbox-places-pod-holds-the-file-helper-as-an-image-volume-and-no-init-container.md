# ADR 0104: An agent-sandbox place's Pod holds the file helper as an image volume, and no init container

> Status: accepted
> Date: 2026-12-21

Drafted for garamsh/garam#3174. It replaces the part of ADR 0034 and ADR 0095 that had the helper installed by an init container, for the agent-sandbox place alone.

## Context

- The file calls exec garam-bot's helper (`/workspacefile`), which an init container copied from the helper image into an emptyDir the workspace container mounts read-only.
- A cluster whose sandbox implementation does not announce `multi-container/v1` (garamsh/sandbox-capabilities v1.0.0-rc.2) holds one container per Pod and refuses an init container at admission. The first implementation to serve the new names announces none, so every Sandbox of the place would be refused and no bot would start.

## Decision

**Decision (sauce, 2026-12-20, cupa cleanup):**

1. **The agent-sandbox place's Pod holds no init container.** The helper's volume is an `image` volume of the helper image, mounted read-only at `HelperDir`, so the helper is at `HelperPath` as before.
2. **The Pod provider is unchanged.** Its Pod runs on a cluster of ordinary nodes, where an init container is allowed.

## Consequences

- The workspace's image still carries no shell and no `cat`, and the file calls run the same file.
- The cluster must serve image volumes (Kubernetes `ImageVolume`, beta in 1.33 and on by default from 1.35) and the VM runtime must carry one into the VM. This is the one assumption the change cannot check without a cluster.
- The chart labels the place's namespace `pod-security.kubernetes.io/enforce: restricted`. Whether that level admits an `image` volume depends on the cluster's Kubernetes version and is not checked here; where it does not, the namespace's level is the next decision, not this one's.
- No behaviour of a workspace's files changes.

## Signs the decision was wrong

- A Sandbox's Pod stays pending on an image volume the runtime does not carry.

## Options considered

- **Install the helper after start through the node API's file call.** Rejected: the connector holds no copy of the helper binary, and the file call would write it as the workspace's owner.
- **Put the helper in the workspace image.** Rejected: the image is the Bot's own and carries nothing of ours.
- **A sidecar container.** Rejected: it needs `multi-container/v1`.
