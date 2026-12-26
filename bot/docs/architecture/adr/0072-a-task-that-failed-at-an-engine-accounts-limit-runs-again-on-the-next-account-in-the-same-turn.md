# ADR 0072: A task that failed at an engine account's limit runs again on the next account in the same turn

> Status: accepted; follows ADR 0070. Where the person does not have Bots go on with another account at a limit (ADR 0114), the message is held until the limit ends and runs then
> Date: 2026-12-12

## Context

- ADR 0070 rests or expires an account when a task's failure reads as a usage limit or a refusal, and moves the Bot to the next account, but leaves the failed task failed: the owner's message is answered only by a second message (garam#2644).
- The daemon reads the failure and moves the Bot; the host child holds the message's content and runs the task. The two share each message's record in the state directory (MSG-6).
- A harness may have changed files in its workspace before it failed, and the workspace has no per-task worktree yet (ADR 0059, not built), so a second run starts from the state the first left.

## Decision

1. **The host asks before it ends a failed task.** A task that failed, whose events showed no tool call and at most one message (the engine's own notice), is not ended at once. The host writes the failed run's text to the message's record as `said`, sets `retry` to `asked`, leaves the record waiting, and reports the task failed (TASK-2). The record shows one result: the last run's.
2. **The daemon answers in the record.** As it takes the failure report, the daemon classifies `said` as ADR 0070 does. Where an account was rested or expired and the Bot now runs on an account the message has not run on, it sets `retry` to `run`; otherwise `not`. `tried` holds the accounts the message ran on, so a message runs once on each remaining account and no more. Where every account of the Bot rests, the answer is `run` too on a place of login folders (ADR 0109): the host is then refused the task's environment until the first rest ends, so the message is held and not failed. It then runs once more on an account in `tried` whose rest is over: once on each account is the rule between two rests, not for the message's life. A Bot whose engine is not kept as accounts is answered `not`.
3. **The host runs the task again or ends it.** On `run` it reports a new task, gives the adapter the same input under a task identifier of its own (`retry<N>.<message id>`, TASK-1 keeping the first run's ended), and ends the message with that run's outcome. On `not`, or where no answer comes within 15 seconds (a daemon of an earlier release), it ends the message with the failure.
4. **A run that did more than that is not run again.** A harness's edits to its workspace are not in its events, so the state the first run started from can be made again only where it did nothing the host sees. The claude-code adapter reports each `tool_use` block of the harness, its built-in tools included, and the ACP adapter, which runs Codex and opencode, each `tool_call` update, as `toolCall` events (MEM-1); the rule rests on that and holds for an adapter that reports each tool call. A task that called a tool or said more than one message keeps its failure, and the account is still rested and the Bot moved for the next message.
5. **The exchange is a record file replaced whole.** The host and the daemon write it by staging a synced file and renaming it over the record, so a reader sees one state or the other; they write in turn (the host asks, the daemon answers, the host reads), so no write is lost.
6. **A host restart ends the exchange.** A host that ends between its question and its reading of the answer starts the message again from its first run when it takes it again, as a restart does for any task (MSG-4): the account the daemon moved to is the one it runs on, and a later failure asks again, overwriting the stale `retry`. `tried` is kept, so the message still runs once on each account. The activity keeps the failed run as the host reported it.

Interface 12 and interface 9 are unchanged: the exchange is in the record file the daemon and its host child already share, which no client reads.

## Consequences

- The owner's message is answered on the next account without a second message where the limit stopped the harness at its first turn, the usual case.
- A limit met after the harness worked is not retried, and the Bot's next message runs on the new account. Retrying that needs the per-task worktree of ADR 0059.
- The Bot's activity shows each run as a task: the failed one, then the one that answered.

## Rejected

- **The daemon re-queues the message.** It does not hold the content once the host acknowledged it, and it cannot see the run's events.
- **A new route or report member in interface 9.** The record already carries state between the two processes.
