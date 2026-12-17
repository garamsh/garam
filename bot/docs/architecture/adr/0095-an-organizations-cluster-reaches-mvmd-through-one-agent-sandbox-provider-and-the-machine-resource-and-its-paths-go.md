# ADR 0095: An organization's cluster reaches mvmd through one agent-sandbox provider, and the Machine resource and its paths go

> Status: accepted; the provider, the connector's agent-sandbox place and the operator's Machine paths done (garam#2992), the PC daemon's and the desktop's Machine code not yet
> Date: 2026-12-16

Decided by Garam's lead for garam#2992 on 2026-12-16, after mvmd ADR 0118 and ADR 0124 (garamsh/mvmd) made a workspace an agent-sandbox `Sandbox` on an mvmd RuntimeClass and gave mvmd's first version to clusters alone, and after sauce decided on the same day that personal bots run on their owner's PC in an OS sandbox (ADR 0099) and organization bots on the organization's own cluster, which garam holds no right in. It replaces the Machine parts of ADR 0086 and ADR 0092, and of garam ADR-0283, ADR-0296, ADR-0297, ADR-0312 and ADR-0314.

## Context

- mvmd has no `Machine` resource any more. Its create, list and delete are the agent-sandbox resources' (`agents.x-k8s.io/v1beta1`: `Sandbox`, `SandboxTemplate`, `SandboxWarmPool`, `SandboxClaim`), isolation is a RuntimeClass (`mvmd-light`, a cluster's default, and `mvmd-computer`), and `kubectl exec` and logs reach the guest through CRI (mvmd ADR 0118 items 1, 3, 4).
- ADR 0050 decision 6 already named agent-sandbox a provider of interface 3, `agent-sandbox` in `pkg/sandboxworkspace/`, chosen by a WorkspaceClass's `spec.provider`.
- mvmd has not yet published the schemas of its own resources (`EgressPolicy`, `SandboxSnapshot`) or the annotation that names a Sandbox's node API endpoint (mvmd ADR 0118 item 4). This provider makes up none of them.

## Decision

1. **One provider, `agent-sandbox`, in `pkg/sandboxworkspace/`, used on an organization's cluster only in the first release.** It runs inside that cluster, in the operator or the connector, and calls the cluster's API server as their ServiceAccount through client-go. garam's server never uses it. A PC runs its bots in the OS sandbox (ADR 0099); a microVM on a PC is the next release (garam#3007).
2. **A workspace is one `Sandbox` in the provider's one namespace,** of the workspace's name, carrying the caller's labels and `bot.garam.sh/workspace`, and the spec it was made with in the annotation `bot.garam.sh/spec`. Its `podTemplate` runs the image under the place's RuntimeClass, `mvmd-light` unless the place names another, with the file helper's init container beside it and no probe, which mvmd's admission refuses. Its one volume claim template, `data`, is the data volume at `/workspace`; agent-sandbox makes its claim `data-<name>`, owned by the Sandbox. The Pod is the Sandbox's own or the one `agents.x-k8s.io/pod-name` names when a warm pool gave it.
3. **Only what the standard resources carry is offered.** `Exec` and the file calls go through the Pod's `exec`, which mvmd's shim carries into the VM, and `Dial` through `portforward`, so `Capabilities` report `Stdin`, `Labels` and `BoundedRead`. Egress rules, gateway hosts and secret bindings wait for the schema of `EgressPolicy`, snapshots for that of `SandboxSnapshot`, and the node API's faster wake, exec and files for the name of its annotation; each is refused with `ErrUnsupported` until then. A data volume is not grown in place, because a Sandbox's claim templates are immutable, so `GrowDisk` is false.
4. **The lifecycle is the Sandbox's operating mode.** `Create` makes it `Running`; `Stop` sets it `Suspended`, which ends the Pod and keeps the claim, and `Start` sets it `Running` again; `Delete` deletes the Sandbox, and Kubernetes' garbage collector deletes the Pod and the claim. A Pod ends with the grace its template carries, which the place configures: agent-sandbox deletes it with nothing of its caller's, so the grace a `Stop` names is not passed on. A `Create` that keeps the data volume and changes the workload (LIFE-7) writes the new template and `Suspended` in one patch, waits for the Pod to end, and sets `Running`, since agent-sandbox makes a Pod from the template only when the Sandbox has none. The phase is read from the conditions agent-sandbox computed for the Sandbox's current generation: `Ready` is running, `Suspended` is stopped, `Finished` with `PodFailed` is failed, and a condition of an earlier generation counts for nothing.
5. **Its rights are a Role in the namespace,** given by the `garam-connector` chart when the operator uses it: `sandboxes` of `agents.x-k8s.io` (`get`, `list`, `watch`, `create`, `patch`, `delete`) and `pods/exec` and `pods/portforward` (`create`), and later `EgressPolicy` and `SandboxSnapshot` as they get schemas. It holds no right on `Secret`; mvmd's model and API path resources (garamsh/mvmd#1147) are read only.
6. **The Machine paths go once the operator uses it:** `pkg/mvmdworkspace/`, `pkg/naruworkspace/` where nothing else uses it, the connector's Machine path (`operator/cmd/connector/mvmd.go`, `operator/cmd/machines.go`, `operator/internal/machinehost/`, `operator/internal/controller/bot_machine.go`), and the desktop's Machine code (`garam-desktop/internal/mvmd/service.go`, `place/mvmdlink.go`, the Machine part of `internal/app/mvmd*.go`). The egress gateway's part of the desktop (`gateway.go`, `events.go`) stays for garam#2993.
7. **An organization's bot runs its agent inside the VM.** The adapter runs in the Sandbox (ADR 0048) with the engine's own tools, and no workspace MCP stands in for them. A bot that needs a screen runs an image with a display and VNC, not a runtime feature.

## Consequences

- An organization's Bot runs as a Pod of the operator, as every Bot on a cluster does, and its workspace is a Sandbox of the connector's `agent-sandbox` place, which a WorkspaceClass names by `spec.provider` (decision 6 removes the manager's mode that ran a whole Bot in one Machine, which was the default cluster's, and no default cluster is offered). The chart sets the place under `workspaces.agentSandbox` and gives the connector decision 5's Role in its namespace; operator ADR 0110, a Machine's own connector credential, goes with that mode.

- The Pod provider and this one reach a Pod the same way, so `pkg/podguest/` holds what they share: exec, port-forward, and the file helper's protocol and init container.
- Until `EgressPolicy` has a schema, a workspace of this provider sends nothing out, so an organization's bot that reaches a model through the gateway waits for it.
- The provider's conformance run is over a stand-in API server whose controller acts as agent-sandbox v1.0.14's does; the run against a real cluster with mvmd's RuntimeClass is a check on the owner's PC.

## Rejected

- **Importing agent-sandbox's Go types.** Its module pulls its controller's dependencies into ours; the provider writes the few fields it uses through client-go's dynamic client.
- **Deleting the Pod to replace a workload.** It needs a right on Pods and races agent-sandbox, which owns the Pod; suspending through the Sandbox is agent-sandbox's own way to end it.
- **Keeping a `Machine` provider beside it.** mvmd serves no Machine API on a cluster any more.
