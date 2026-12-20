# ADR 0354: garam and the VM executor are separate, and the first edition carries public promises alone under executor-neutral names

> Status: accepted
> Date: 2026-12-20

Drafted for #3174, bundle 1. The other bundles of #3174 point here for the
decision and carry their own part of it. 0353 is the last taken, on `dev` and in open PRs, when this
is written, so this takes 0354.

## Context

- **Decision (sauce, 2026-12-20, cupa cleanup).** garam and the VM executor
  are separated as option (a): the first edition carries public promises
  alone.
- **garam's names for mvmd** were written while mvmd was the only executor:
  annotations, the API group and RBAC, the cluster-connection spec, the
  public API's ports, plugins, trust policy and route model, the
  `mvmdHost` workspace kind, the GRN service and the Cedar schema, and a
  default `RuntimeClass` of `mvmd-light`.
- **The desktop's mvmd left** with #3160 and #3171, so the `mvmdHost` kind
  of the daemon's place has no user.
- **The names were agreed on 2026-12-20 (Leo, Theo).** API group and
  annotations `sandbox.garam.sh`; the node API v1 in
  `garamsh/sandbox-capabilities`, its error tags
  `tag:sandbox.garam.sh,2026:node-api/<name>`; capabilities announced in
  the RuntimeClass annotation `sandbox.garam.sh/capabilities`; the GRN
  service `sandbox` and Cedar `Sandbox::Caller` and `Sandbox::Sandbox`.
  mvmd reads and writes them from v0.1.0-dev.11, with no support for the old
  names, which were never released.

## Decision

1. **garam's mvmd-specific names become executor-neutral names.**
   Annotations, the API group and RBAC, the cluster-connection spec
   (`v1alpha1`, `v1alpha2`), the ports, plugins, trust policy and route
   model of the public API, and the GRN and Cedar schema move to the agreed
   names. Only what the caller (garam) sees moves; mvmd's own operating
   names stay (the node taint and label `mvmd.garam.sh/bot`, its internal
   ConfigMaps, its RuntimeClass names).
2. **garam names no RuntimeClass.** The default `mvmd-light` and
   `sandboxworkspace.DefaultRuntimeClass` are removed. The place's
   RuntimeClass is a required setting (`--agent-sandbox-runtime-class`,
   chart `workspaces.agentSandbox.runtimeClass`), read from configuration
   or chosen by a capability.
3. **The node API call table moves to `garamsh/sandbox-capabilities`**,
   whose "workspace node API" is a neutral spec; mvmd is one
   implementation of it. The repository is Leo's, versioned apart from
   garam and mvmd, and mvmd stays unaware of garam.
4. **A cluster announces its capabilities, and garam reads them.** The v1
   names are `node-api`, `suspend-memory`, `snapshot`, `template-restore`,
   `node-wake`, `plugins`, `display`, `grow-disk`, `egress` and
   `trust-policy`, written `<name>/v<N>` and comma-separated; without the
   annotation a cluster has the basic functions alone. garam turns on what
   it knows by name and version.
5. **The daemon's `mvmdHost` place kind is removed.** The place kinds are
   `pc` alone; the daemon refuses another and the reference client reads
   one it does not know as `unknown` (VER-5).
6. **The conformance data names no executor.** The WorkspaceClass cases use
   `provider: agent-sandbox`, and the desktop's and the docs' text says
   "the egress gateway" and "the LLM gateway", not mvmd's.
7. **No support for the old names.** None was released, so each moves in
   one step.

## Consequences

- The edition is cut into bundles, each its own pull request: 1 cleanup
  (this ADR, the defaults, `mvmdHost`, text), 2 GRN and Cedar, 3 spec and
  public API, 4 provider and operator, 5 reading capabilities, 6 following
  in garam-server. Bundles 2 to 5 wait for the names of
  `sandbox-capabilities` v1.
- A place that turns the agent-sandbox provider on must now name its
  RuntimeClass; the chart and the connector refuse an empty one.
- A daemon told `--kind=mvmdHost` fails to start.
- The next edition carries the capabilities' implementation, the Kubernetes
  API replacements for the terminal, files and preview (exec,
  port-forward), and trials with Kata, gVisor and a plain Pod.

## Signs the decision was wrong

- A second executor cannot announce what garam needs through the
  capabilities of v1.
- An operator asks garam for a default RuntimeClass so often that each
  chart wraps one.

## Options considered

- **Keep the mvmd names and document them as one executor's.** Rejected:
  it makes mvmd the spec, which the decision of 2026-12-20 refuses.
- **Keep the old names beside the new.** Rejected: none shipped, so the
  alias would be debt from the first day.
- **A default RuntimeClass of garam's choosing.** Rejected: a RuntimeClass
  is the cluster's, and a name garam picks is one more mvmd name.
