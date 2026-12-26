# ADR 0135: Read past the workspace class an earlier garam-server writes, so each step of the upgrade keeps every bot running

> Status: accepted; supersedes in part garam's root ADR-0442, decision 16
> Date: 2026-12-27

Append-only: once merged, the body below is not rewritten. A fact later found wrong is corrected in an appended note, not edited out; a revised decision is a new ADR that supersedes this one.

## Context

- Interface 1's release 0.18.0 has no workspace class. A garam-server before it writes `template.class` in every bot's declaration, and `spec.class` in a Workspace's.
- Root ADR-0442 decision 16, step 5, has such a declaration refused between the new operator and the new garam-server, and its bot wait.
- The wait reaches bots that already run. The connector gives a garam token only for a Bot whose declaration it applied (interface 6's BOT-1), and a token lives at most 10 minutes. So every bot of a cluster stops answering 10 minutes after its connector is upgraded, and again when garam-server alone is put back.
- A definition of release 0.17.0 requires both fields, and one of 0.18.0 refuses them. A connector can run over either: one release of the chart installs the definitions that every release in the cluster shares.

## Decision

1. **The connector takes `template.class` of a Bot and `spec.class` of a Workspace out of a declaration before interface 1's parser reads it.** Nothing it does reads the class. A Bot's `pool`, the kinds WorkspaceClass and BotPool, and every other field the schema does not name are refused as before.
2. **It writes the class back only where the API server refuses the object otherwise.** An object whose declaration named a class is first written with it. Where the API server refuses that, it is written without. The answer of the API server decides, since the definitions can be replaced at any moment.
3. **A class other than `standard` is logged**, once for each time the declaration is received. The workspace has the place's default sizes, which may differ from the class's. `standard` is what garam-server writes where a person chose none.
4. **This is removed in the release after it is settled that no garam-server goes back to 0.1.x.**

Of root ADR-0442 decision 16 it changes one sentence of step 5: a declaration still in the old form is applied, and its bot does not wait. The order of the steps stands.

## Consequences

- Each step of the upgrade can be stopped at and undone with every bot running, and a new bot can be made on an upgraded connector before garam-server is upgraded.
- Dropping the class changes neither the Pod template of a Bot's process nor its workspace, since neither is built from it. The change of garam-server, which writes every declaration again, starts no process again.
- After the definitions are replaced, an object keeps its class until the next pass, at most 10 minutes later. The API server prunes it from what it answers.
- While the class is written by garam-server and refused by the definitions, each pass makes one refused request for each such object.

## Rejected alternatives

- **An upgrade in one go, without a stop.** The bots stop answering if any step takes more than 10 minutes, and a check between two steps is what the order is for.
- **Keeping `class` in the definitions for one release.** Root ADR-0442 rejected this because the removed name stays in the definition. That reason does not reach this decision: the definitions are unchanged and have no class.
- **Choosing the form by the release the definitions carry (REP-12).** A definition replaced between that read and the write leaves the declaration `invalid`, and its bot with no token, until the next pass.
- **Taking out every field the schema does not name.** A field that limits a bot would be dropped in silence.
