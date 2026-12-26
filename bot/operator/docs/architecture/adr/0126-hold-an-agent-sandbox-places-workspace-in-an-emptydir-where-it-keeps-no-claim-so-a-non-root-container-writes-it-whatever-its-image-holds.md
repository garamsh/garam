# ADR 0126: Hold an agent-sandbox place's /workspace in an emptyDir where it keeps no claim, so a non-root container writes it whatever its image holds

> Status: accepted; supersedes in part garam-bot ADR 0103, which left `/workspace` to the image's own directory under `none`
> Date: 2026-12-21

Decided for garamsh/garam#3025's run on garam-dev (mvmd dev.12, RuntimeClass `mvmd-light`), where FILE-4, LIFE-7, DATA-1, ISO-1 and LIFE-8 failed with `helper exit 1: open /workspace/: permission denied`.

## Context

- Under `dataVolume: none` the Sandbox has no claim and the container no data mount, so `/workspace` is a directory of the image on the VM's root disk (garam-bot ADR 0103).
- The container runs `runAsNonRoot` with every capability dropped and no privilege escalation. The file helper, and the agent, write `/workspace` as that user.
- The images do not give it a place to write. The conformance image is `FROM scratch` and holds no `/workspace`. The claude-code image (`bot/build/claude-code.Dockerfile`) makes none and runs as 65532. The workspace image's `/data` is made, but not `/workspace`. An image that did make it would own it as root.
- mvmd dev.12 allows an `emptyDir` in a Pod of its RuntimeClasses and runs it: the volume is a directory of the VM's root disk, made mode 0777 by the guest agent, bound by a project quota at its `sizeLimit`, and added to the root disk's size; the mount's path is created in the container's root where the image holds none (`guest-agent/src/pod.rs`, `host/internal/node/podlayout.go` at v0.1.0-dev.12). The public capability spec lists `emptyDir` among the volumes mvmd ignores; that text is behind the release and is corrected there, not here.
- A `fsGroup` is not needed for it, and a `runAsUser` the image does not name would only guess at the image.

## Decision

1. **Where the place sets `DataVolume` to `none`, the Pod holds an `emptyDir` volume `workspace` mounted at `/workspace`,** with the disk of the WorkspaceClass (`Resources.DiskBytes`) as its `sizeLimit` and the default medium, the VM's disk. The claim case is unchanged, and has no `emptyDir`.
2. **The security context is not changed.** The container stays `runAsNonRoot`, drops `ALL` and forbids privilege escalation; the Pod sets no `fsGroup` and no `runAsUser`.
3. **The `ephemeral-storage` limit stays at `DiskBytes`,** so the image and the writable layer keep the root disk's size they had, and the volume's `sizeLimit` is added to it by the runtime. The root disk is a sparse file, so the sum is a bound and not space taken.
4. **The data's life is ADR 0103's:** it stays across a stop and a start on the node, and a replace through a suspend, and is lost when the Pod is deleted while running or the Sandbox is made again.

## Consequences

- A workspace of any image, scratch or not, can be written at `/workspace` by a non-root user, with no change to an image.
- It depends on the runtime making the volume open to every uid. A runtime that makes it owned by root alone fails as before, and needs a `fsGroup` then; mvmd dev.12 does not.
- A place whose RuntimeClass ignores `emptyDir` (an mvmd before dev.12) gets the image's directory again.

## Signs the decision was wrong

- A runtime that runs `emptyDir` with an owner that is not open to the container's uid.
- A runtime that does not keep an `emptyDir` across a suspend, losing the data ADR 0103 says survives it.

## Rejected alternatives

- **An image that makes `/workspace` and chowns it:** it ties every workspace image, the user's included, to the place's uid.
- **A `fsGroup` or a `runAsUser`:** it guesses the image's user, and mvmd dev.12 reads neither for a volume.
- **An init container that makes the directory:** the Pod may hold none (garam-bot ADR 0104).

## Errata

- 2026-12-22: decision 4 says the data stays across a replace through a suspend. It is lost where the replace changes an image: the provider drops the suspend snapshot taken of the other images (`replace` in `bot/pkg/sandboxworkspace/lifecycle.go`, garamsh/garam#3219 and garamsh/garam#3222), since the node makes no Pod from a snapshot whose images are not the Pod's. It stays across a stop and a start, and across a replace that keeps the images. Seen on garam-dev; keeping it is garamsh/garam#3319.
