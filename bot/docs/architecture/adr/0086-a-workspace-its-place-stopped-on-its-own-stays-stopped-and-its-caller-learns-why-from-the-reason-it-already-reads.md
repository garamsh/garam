# ADR 0086: A workspace its place stopped on its own stays stopped, and its caller learns why from the reason it already reads

> Status: accepted
> Date: 2026-12-13

Decided for garamsh/garam#2742, its first part, after garam ADR-0247 decision 2 (each machine's egress is limited, and a stop for it is told to the organization's administrators).

## Context

- mvmd's host stops a Machine past its egress limit, and the Machine API reports it as a `status` event with phase `stopped` and `status.stopReason: egress-limit` (mvmd ADR 0107, MA-64, spec release 11). The Machine's desired state is then stopped, and it runs again when its caller starts it, which clears the stop reason.
- Interface 3's status had a phase and a reason for a pending, failed or unknown workspace, and nothing that told a stop by the place from a stop by the caller.
- Interface 7's acquire, at the cluster (`operator/internal/workspaceaccess`) and at the PC (`internal/daemon`), starts every stopped workspace. A Bot's next use would so undo the host's stop at once, and the Machine would stop again past its limit: the stop would protect nothing.
- A new field of interface 3 is a new field of the wire's `.proto`, which `buf generate` writes; the wire already carries `Status.reason`.

## Decision

1. **The reason on a stopped workspace is the place's stop.** A workspace its place stopped on its own is `stopped` with `Status.Reason` naming why, and one its caller stopped has no reason. `StopEgressLimit`, `egress-limit`, is the one this release names, and a caller reads another as a stop of another kind. `Status.StoppedByPlace` reports it (LIFE-6, release 0.13.0). The reason rides the wire's existing `reason`, so no field is added.
2. **A caller does not start such a workspace on its own.** Interface 7's acquire answers it `stopped` with the place's reason in place of starting it, at the cluster and at the PC (WS-1). It stays stopped until someone answerable for it starts it, and `Start` then clears the reason.
3. **The naru Machine provider maps the stop and warns the place's operator.** A stopped Machine's `status.stopReason` is the workspace's reason; its own `reason`, the host's words, goes to `Config.Warn` once for each stop, which the cluster connector raises as a Warning Event.

## Consequences

- A Bot whose workspace its host stopped stays without one, and its runtime waits as it does on any stopped workspace.
- The organization's administrators are not told yet, and nobody can start the workspace again from garam yet: the route to the platform's notice, the desktop and the bot page, and the start on an administrator's word, are garam#2902.
- The Pod, container, host sandbox and mvmd runtime providers never stop a workspace on their own, so they answer as before.

## Declined

- **A field of its own, `StopReason`, in interface 3's status.** It names the stop apart from a pending or failed workspace's words, but needs a `.proto` field and its generated code for what the existing reason carries without ambiguity once LIFE-6 gives a stopped workspace's reason its meaning.
- **A phase of its own.** A caller reads a phase it does not know as `unknown` (VER-2), so a caller of an earlier release would take a stopped workspace for one it cannot tell, and every rule that names `stopped` would need the new phase beside it.
