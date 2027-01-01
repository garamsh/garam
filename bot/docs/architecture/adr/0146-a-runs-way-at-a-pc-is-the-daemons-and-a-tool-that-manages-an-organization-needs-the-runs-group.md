# ADR 0146: A run's way at a PC is the daemon's, and a tool that manages an organization needs the run's group

> Status: accepted
> Date: 2027-01-01

## Context

- ADR 0149 has a run reach the tools its place serves itself by a way that ends with the run, and left the tools a PC's daemon serves as they were.
- garam ADR-0480 decision 12 wants that in place before the first tool that manages is released, and has what a run started end with the run's group (ADR-0469) where groups exist. A container, and a PC without them, have none.
- The daemon is the issuer of its tools' tokens (ADR 0063), with a key made at each start.

## Decision

1. **The daemon marks each tool its owner's client serves `way`** and serves interface 7's WAY-1 to WAY-3 with the issuer it signs their tokens with. A run's token is refused once the run has ended or was stopped, and after the daemon starts again.
2. **The screen's socket is not marked.** It admits no token, and it reaches the screen managers, not the hub.
3. **The token stays a file of the workspace, never an entry of a process's environment.** A workspace's adapter runs one task at a time, so no other run of the Bot is there to read it, and nothing of the run before is left when it is written (LEFT-1). The conformance case of TASK-1, "a task is idempotent by identifier and one runs at a time", holds each adapter to it (`TestAdapter_PassesTheConformanceSuite` in `internal/claudeadapter` and `internal/acpadapter`), so a change that runs two at once fails it first.
4. **A tool that reads or manages an organization is offered only where the run has a group of its own,** which holds every process of the run (ADR-0469). Such a tool reads or changes an organization's people, teams, permission rules, settings, other Bots or access records. The tools for contacts, organization skills, items, orders and app connections are not such tools: they are offered at a container and at a PC without groups too, their tokens ending with their run. A container, and a PC without groups, do not offer one that is. The Bot is told that it has no such tool, and its owner is shown why in one sentence.
5. **Nor is it offered where a conversation cannot go on in a new process.** An engine that cannot load a conversation keeps its agent between tasks as it did, so no run of it has a process of its own to end.
6. **No such tool is served yet.** The first one brings the checks of decisions 4 and 5 with it. Whoever adds a tool the owner's client serves says which kind it is, and a test that comes with the first such tool fails for one that was not said.

## Consequences

- A PC's runs cost one call to open a way and one to end it, as a cluster's do.
- A harness that ends processes of no run it can account for, as on macOS, opens no way, and its tools are reached as before (ADR 0149 decisions 7 and 13).
