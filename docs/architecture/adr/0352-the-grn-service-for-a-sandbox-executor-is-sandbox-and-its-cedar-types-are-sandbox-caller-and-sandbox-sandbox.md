# ADR 0352: The GRN service for a sandbox executor is `sandbox`, and its Cedar types are `Sandbox::Caller` and `Sandbox::Sandbox`

> Status: accepted
> Date: 2026-12-20

Drafted for #3174, bundle 2 (GRN and Cedar). The decision of #3174 is
that garam and the VM executor are separate and that garam's names for
what the executor does are the executor's neutral ones; the names were
agreed with Leo and Theo the same day. Refines ADR-0348 of
garam-server's numbering, which put an outside service's manifest under
the name `mvmd`.

## Context

- **The catalogue still names one executor.** `lib/grn`'s generated
  catalogue holds the service `mvmd`, the entity types `Mvmd::Caller`
  and `Mvmd::Sandbox` and ten actions `mvmd:sandbox.*`, and the policy
  service's manifest `mvmd.cedarschema` generates it.
- **The workspace node API is no longer mvmd's alone.** It moves to the
  neutral specification `garamsh/sandbox-capabilities`, and mvmd is one
  implementation of it; a caller of garam sees the names the
  specification gives.

## Decision

**Decision (sauce, 2026-12-20, cupa's cleanup): garam and the VM
executor are separate, and garam's names for what the executor does are
executor-neutral.** In this record's part:

1. **The service is `sandbox`.** The GRN service segment and the
   manifest service of a registered outside service that asks about a
   sandbox are `sandbox`; the manifest is `policy/schema/sandbox.cedarschema`.
2. **The Cedar types are `Sandbox::Caller` and `Sandbox::Sandbox`**, in
   the namespace `Sandbox`, in place of `Mvmd::Caller` and
   `Mvmd::Sandbox`.
3. **The actions are `sandbox:sandbox.<verb>`**: `exec`, `file-read`,
   `file-write`, `pause`, `port-close`, `port-expose`, `port-list`,
   `restart`, `terminal` and `wake`, in place of `mvmd:sandbox.<verb>`.
   Their principals, resources and contexts do not change.
4. **No old name is accepted.** Nothing is released yet, so the
   catalogue keeps no alias and a registration naming `mvmd` as its
   service stops the policy service at start.
5. **The catalogue lands in `lib/grn` first**, as garam-server ADR 0333
   decides, and garam-server pins that version.

## Consequences

- A `permit` an organization wrote for `Mvmd::Caller` names nothing
  after this; no organization has one, as nothing is released.
- A registered node agent's token `sub` and the names inside mvmd, its
  taints, labels and runtime classes, are not this decision's.

## Signs the decision was wrong

- A second executor needs a distinction among sandboxes that one
  `sandbox` service cannot make.

## Options considered

- **Keep `mvmd` and add `sandbox` beside it.** Rejected: two names for
  one set of actions, and a release that carries both.
