# ADR 0117: A host tells its place the steps and output of a task, and a message is stopped by itself

> Status: accepted, not built
> Date: 2026-12-24

[garam ADR-0417](../../../../docs/architecture/adr/0417-a-bots-work-has-a-name-the-bot-gives-it-and-its-steps-and-output-are-shown-to-the-person-of-the-conversation-alone.md) decides what a person is shown of a Bot's work. This record says how the adapter, the host, the daemon and a cluster's connector carry it. The changes that build it write the rules into each interface's specification and conformance suite, in the next release of each after interface 2's 0.15.0, interface 9's 0.9.0 and interface 12's 0.36.0.

## Context

- An adapter's `toolCall` names the tool and its input, and a `toolResult` whether it failed. No output, exit code or time is carried. The host reports a task to the daemon as one line, and a subagent as the names of its tools (ADR 0088).
- What the engines give was measured against a stand-in of their providers, with Claude Code 2.1.329 and 2.1.354, codex-acp 2.17.0 with Codex 0.179.0, and OpenCode 2.6.6:
  - Claude Code gives a command's description, and its output with the result. While a command of some seconds runs, its output is in a file the engine names nowhere in its documentation.
  - Codex sends output while the command runs, and an exit code. It asks its model to review each call of a tool that is not marked read-only.
  - OpenCode sends a call's input in an update after the call, its output at the end, and a command that ended with 3 as completed, with the code beside it.
- STOP-1 to STOP-10 stop a whole Bot. Interface 2's TASK-2 stops one task, and nothing outside the host reaches it.

## Decision

1. **Interface 2 carries what a call does.** All of it is optional, so an adapter of an earlier release stays conformant:
   - `call` gains `kind`, an open enumeration (`read`, `edit`, `create`, `search`, `command`, `fetch`, `webSearch`, `subagent`, `skill`, `other`), `label`, the phrase the model wrote for the call, `title`, the tool's own, and `subject`, what it acts on;
   - `toolResult` gains `output` and `exitCode`;
   - a new event `toolUpdate` carries what became known of a call while it runs: its input, or the next piece of its output;
   - a new event `plan` carries `done` and `total` where the engine sends a plan.
   A caller skips an event it does not know (VER-2).
2. **Claude Code's live output is read from that file inside the Bot's workspace alone,** following no link. Where it is missing, not a regular file or not where it was measured, the adapter sends no live output and no error.
3. **The host makes a task's steps,** with an identifier, the word parts of decision 1, a state (`running`, `done`, `failed`, `cancelled`), its subagent's step where it has one, and the output. A command whose exit code is not 0 failed, whatever the engine called it. A background subagent runs until the engine says that it ended. The place's clock times them.
4. **The host takes secrets out before it reports,** in one package both kinds of place use:
   - each value the place gave the task's environment and each credential the host itself holds;
   - what has the form of a key: a PEM block, a known token prefix, a JWT, an `Authorization` value, the user part of a URL, and the value of a name that says secret, token, password or key;
   - the whole output of a call that reads a file that holds secrets, such as `.env`, a private key or a credentials file.
   It reads a step's names and command as it reads output. It works on the text before it is cut to its size, and holds back the end of a live piece until it is known not to begin a secret.
5. **Sizes are the host's to keep and the place's to check:** 32 KiB for a step's output, its beginning and its end with what was left out counted, 256 KiB for a task and 200 steps. Past 200 the oldest ended steps go, and the task's count goes on.
6. **Interface 9 gains a report of steps,** `PUT .../bots/{name}/tasks/{task}/steps`, a batch in the order of the task reports (TASK-3). A step is reported as it starts and ends. Output is reported while it runs only when the place's last answer said that the task is watched, at most once in 2 seconds, and whole at its end. A host that is answered 404 sends no more.
7. **Interface 12 answers a message's steps** at `GET .../objects/Bot/{name}/messages/{id}/steps?after=<revision>&wait=<seconds>`, a long poll. Reading it is what makes the task watched, for 10 seconds.
   - The daemon keeps the steps in the message's record in its state directory, owner-only, until the client takes the message or has it forgotten (ADR 0113). Live output is in memory until its step ends.
   - `newsAt`, the time of the engine's last event of any kind, is on the message.
   - A step does not change the Bot's object, so a watch of a place's Bots is not woken by it.
8. **Interface 12 stops one message,** `POST .../objects/Bot/{name}/messages/{id}/stop`. A message that waits never begins; one that runs is stopped by interface 2's TASK-2. Either ends `cancelled` with the text said so far, the Bot goes on with its next message, and a stop of an ended message changes nothing. The daemon tells its host in the assigned Bot of interface 9, `stopMessages`, and the host asks for its assignment's changes as it does now.
9. **`name_work` is a tool of the `hub` server,** defined in `api/hubtool`: `name`, and optional `done` and `total`. Its description says to write nothing personal, such as a person's name, a contact or a secret value, and to copy nobody's text. One function there makes the name one line, cuts it to 60 characters, and answers none where it holds what has the form of a key (decision 4); every server of the tool and the Bot's process use it, so a name is checked before it leaves the PC or the Bot's process. The tool is annotated read-only, idempotent, not destructive and closed-world, and is among the tools a harness that searches for its tools is always sent (ADR 0111). A later call replaces the name.
   - On a PC the desktop serves it, and knows the message by CALL-2's `task`. It needs no change of the daemon.
   - Of a PC's Bot, that name is the one word of its work that the desktop sends to garam, for the Bot's owner alone (garam ADR-0417 decision 10). The daemon sends nothing, and the steps and output it answers stay on the PC.
   - On a cluster the connector's tool server answers it, and the Bot's process takes the name from the call in the event stream, which is of one turn.
   - A confined Bot (ADR 0115) that does a task for an organization is not served it.
10. **On a cluster the Bot's own process reports to garam** what a host reports to a daemon, by the routes of garam-server's ADR-0418, with the token and proof of its chat polls. It holds one request for the turn it runs, which answers whether the turn is watched and whether to stop it. A garam without the routes is asked once for each run of the process, and the Bot works as it did.
11. **A client requires the release that serves a route** (VER-3), and shows the Bot as working and nothing else where it is older. The reference daemon and reference hosting server serve all of it, so the suites hold two implementations.

## Consequences

- The operator, the connector and the images change for a cluster: the image for the adapter, the connector for the tool. The custom resources do not.
- A task's steps are on the PC's disk twice for a moment, in the daemon's record and the client's store, until the client takes the message.
- A daemon that restarts keeps the steps it had written, and loses the live output of the step in hand.
- Codex and OpenCode offer no way to mark a tool as always sent, so a name depends on their model seeing the tool in its list.

## Rejected

- **Steps in the Bot's activity.** Each would wake every watch of the place, and activity is dropped by a restart (ACT-6).
- **A model asked for a name, or for a summary of the steps.** It costs the person's tokens for each work.
- **Redaction in the adapter.** The adapter does not know what the place holds, and each adapter would do it apart.
- **Redaction by the reader.** The secret would already have left the Bot's place.
- **Stopping the Bot and starting it again.** It ends what other conversations wait for.
