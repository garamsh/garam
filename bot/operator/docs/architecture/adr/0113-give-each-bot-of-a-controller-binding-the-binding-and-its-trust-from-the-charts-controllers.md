# ADR 0113: Give each Bot of a controller binding the binding and its trust, from the chart's controllers

> Status: accepted; built (garamsh/garam#2276)
> Date: 2026-12-17

Decided for garamsh/garam#2276, the manager's side of garam-bot ADR 0101, which names a Bot's controller by a binding.

## Context

- The manager gave a garam-owned Bot garam's mailbox: `--mailbox-url`, `--mailbox-origin`, `--garam-root-configmap`, `--garam-root-key`, `--bot-https-proxy` and `--bot-no-proxy`, which the chart rendered from `connector.garamMachine`, `connector.garamRoot` and `proxy`. It copied garam's root beside the connector's trust as `garam-root.crt`, and passed the runtime `--bot-grn`, a GRN it built from the marker.
- garam-bot ADR 0101 has the marker name a controller binding and the runtime take one binding file, `--controller-binding-file`. ADR 0051 decision 2 puts the bindings in the chart's `controllers` value.
- The manager reads ConfigMaps of the release namespace by name alone, through caches narrowed by a field selector RBAC applies resourceNames to (ADR 0091 decision 1).

## Decision

1. **The manager takes the place's bindings in one file.** `--controller-bindings-file` replaces the six flags. It is a JSON array, each binding `{name, messageSourceUrl, messageOrigin, trust: {configMap, key}, httpsProxy, noProxy}`: `name` a DNS label other than `cluster`, `messageSourceUrl` an `https` URL, `messageOrigin` and the trust required, `noProxy` only beside `httpsProxy`, no member it does not know and no name twice. A binding needs `--connector-url`, which serves its Bots' controller tokens.
2. **A Bot whose marker names a binding the place holds is given it.** Its Pod gets interface 6's projected credential and `--credential-file`, and `--controller-binding-file`, the binding as the runtime reads it, written as `binding.json` beside the Bot file in the Bot file's ConfigMap. The binding's trust is copied into the Bot's trust copy as `controller-trust.crt`, and its proxy, where it names one, is the Pod's `HTTPS_PROXY` and `NO_PROXY`. The Bot file carries the marker, whose source the runtime addresses the Bot by.
3. **Any other Bot runs on its inbox**, with no controller credential: a Bot of the cluster, of a binding the place does not hold, or of any binding where the manager has no connector. A label grants nothing: the token server resolves a Bot from what its controller applied (interface 6's BOT-1).
4. **Each binding's trust is read and watched through a cache of its own,** holding that one ConfigMap of the release namespace, and wakes every Bot when it changes. A Bot of a binding whose trust is unpublished or empty gets no Pod and waits as `WaitingForControllerTrust`, naming the binding.
5. **The chart renders the file.** `controllers` holds the place's bindings. Where `connector.garamMachine` is set, the chart adds garam's binding, named `garam`, its trust `connector.garamRoot` and its proxy `proxy.url` with the connector's and the cluster's names beside it. It renders the array in the ConfigMap `<release>-controllers`, mounts it into the manager, and gives the manager's Role a read of each binding's trust by name. It refuses a binding with the connector off, a name that is not a DNS label other than `cluster`, a name twice or `garam` beside garam's binding, and a binding missing `messageSourceUrl`, `messageOrigin` or `trust.configMap`.

## Consequences

- Another controller reaches its Bots by a `controllers` entry and its trust ConfigMap, with no change to the manager.
- garam's chart values keep their names: `connector.garamMachine` and `connector.garamRoot` are garam's connector's own, and now also render garam's binding.
- The manager's NetworkPolicy is unchanged: it dials no controller. A Bot's Pod dials its binding.

## Rejected

- **One flag per binding member, repeated.** Six repeated flags kept in step by position are harder to read and to check than one file the chart renders.
- **The binding in the Bot's own spec.** A Bot's author would then name its controller's endpoints and trust, which are the place's to choose.

## Signs the decision was wrong

- A binding needs a secret of its own beside its trust, which a ConfigMap cannot hold.
- One cluster's Bots need different endpoints of one controller.
