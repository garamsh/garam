# ADR 0140: A workspace the cluster cannot serve as declared reads AdapterUnavailable, and not waiting

> Status: accepted
> Date: 2026-12-27

## Context

- A declaration names its engine with any label (interface 1). A connector with no workspace image for it refuses the acquire `unsupported` (interface 7's WS-1).
- The runtime acquires again with its back-off, and reported `WaitingForWorkspace` meanwhile. A person read that the Bot was about to run, which it was not.

## Decision

1. **While the latest pass is refused `unsupported`,** a session waiting for its workspace reads `AdapterUnavailable`, a reason STA-2 already names, so every reader of it shows a reason it knows.
2. **The runtime keeps acquiring,** so a cluster that gains the image, or a declaration that changes, needs no other step.
3. **The status file carries it** as `workspace.unsupported`.

## Consequences

- Every `unsupported` refusal reads so, a volume the workspace cannot take among them: none ends by waiting.
- The reason does not name the engine. The connector's refusal is in the runtime's log.
- No new STA-2 reason, and so no release of interface 1.
