# ADR 0357: the terminal, file and file-search calls take a container where the cluster announces multi-container, and act in the main container otherwise

> Status: accepted
> Date: 2026-12-20

Drafted for bundle 6 of #3174. 0356 is the last in an open pull request
when this is written (#3180), so this takes 0357.

## Context

- The VM executor changes from one Pod, one VM, one container to one Pod,
  one VM and several containers (it replaces the first edition's single
  container). garamsh/sandbox-capabilities v1.0.0-rc.2 carries the
  contract: the node API's exec, terminal, file, files and files/search
  calls take the query `container=<name>`, the main container is the one
  `kubectl.kubernetes.io/default-container` names or the first ordinary
  container, an unknown name is 404 `container-not-found`, and a cluster
  announces `multi-container/v1` apart. Ports, the preview proxy and the
  socket stay Pod-wide.
- garam made no choice of container: `bot/api/cluster-connection/v1alpha2`
  passed none, and the agent-sandbox provider builds a Pod of one
  container, `workspace`, and an init container for the helper.

## Decision

**Decision (sauce, 2026-12-20, cupa cleanup):**

1. **The terminal, file (read, write, patch, remove), files and
   files/search calls of `cluster-connection/v1alpha2` pass the query
   `container`** to the node API (CH-15, release 0.3.0). The connector
   already passes the table's query as it stands, so it needs no change.
2. **A server sends `container` only where the cluster announced
   `multi-container/v1`** (v1alpha1 REP-16, ADR 0356), and acts in the
   main container otherwise. A name the Pod does not hold is the node's
   own `container-not-found`, relayed as it came.
3. **The ports, the preview proxy and the socket stay Pod-wide.**

## Consequences

- garam-server follows CH-15: it takes `container` on its terminal and
  file routes, sends it only for a cluster that announced the
  capability, and offers the desktop's container choice only for a
  Pod that holds two or more containers.
- The agent-sandbox provider still builds one container and one init
  container. Where the cluster does not announce `multi-container/v1`
  the executor may refuse an init container, so the helper's place in the
  Pod is a question the next decision settles; this ADR does not move it.

## Signs the decision was wrong

- A call that takes a container is sent to a cluster that did not
  announce it, and the node ignores the parameter instead of refusing it.

## Options considered

- **A garam annotation naming the main container.** Rejected by the
  contract: the Pod's `kubectl.kubernetes.io/default-container` is the
  standard one, and garam makes no annotation of its own.
