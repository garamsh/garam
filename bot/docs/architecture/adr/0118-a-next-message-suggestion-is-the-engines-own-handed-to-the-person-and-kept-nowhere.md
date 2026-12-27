# ADR 0118: A next-message suggestion is the engine's own, handed to the person and kept nowhere

> Status: accepted
> Date: 2026-12-25

## Context

A person chatting with a Bot is shown, after an answer, what they might say next, and takes it with one key. The product uses only what the engine gives: it calls no model of its own, and an engine that suggests nothing shows nothing. A suggestion is drawn from the conversation, so it is as private as what was said in it.

Claude Code 2.1.329 and 2.1.358, run against a stand-in of its provider, write a `prompt_suggestion` line after a task's `result` when started with `--prompt-suggestions true`, and none until the session holds two replies of the model. The suggestion is one more model call for each answer, which carries the session's context. A command the harness left running brings another turn after the first `result` line, named by the `system` lines `task_started`, `task_notification` and `background_tasks_changed`. What that request costs a person was not measured. An ACP engine has no such message.

## Decision

1. **Only a message that asks gets one.** Interface 12's message and a connector's chat turn carry `suggest`; the host passes it to the adapter as interface 2's `suggest` (SUGG-1) and asks nothing of an adapter before 0.18.0.
2. **It travels beside the answer and is stored by nobody on the way.** The adapter sends it as an event of the task. The host posts it with a chat turn's reply, or hands it to its place over interface 9 before it ends the message (SUGGEST-1), so a reader of a done message finds it. The daemon holds it in memory and answers it on the message (MSG-14). No side writes it to a file, a log, a status or a refusal.
3. **It is optional all the way.** One that is too long, holds a character that does not show, or cannot be handed on is dropped whole, and nothing repeats it.
4. **It does not cost the answer.** The task's end comes after the suggestion, so the Claude Code adapter waits for the harness to exit at most 3 seconds after an answer, and a stop that comes then leaves the task completed. While either signal says a command of the harness's runs, no time is counted and the turn it brings is waited for.

## Consequences

- A Claude Code Bot's first plain answer has no suggestion. A daemon's task that names no conversation is a session of its own, so it has one only where the task used a tool; a chat's later turns have one (ADR 0141).
- A daemon that restarts answers none for a message done before.
- A place that wants none asks for none, and pays for none.

## Signs the decision was wrong

- Persons of Bots in real use see a suggestion so rarely that the feature is not found, because few of their tasks are a chat's later turns.
- The further request shows in a person's usage limits or bill enough to be noticed.
