# ADR 0088: A Bot's host reports the workers and subagents its task's harness runs as items of the task, and the daemon keeps them as the Bot's activity

> Status: accepted
> Date: 2026-12-14

Decided for garamsh/garam#2832.

## Context

- The desktop's Work tab (garam ADR-0265) lists a Bot's task in hand, what waits for it and what it finished. It cannot list what the Bot's workers and subagents work on, because nothing reports them: interface 12's `Activity` holds one `current` task and the finished ones (ACT-2), and interface 9's task reports name one task at a time (TASK-1).
- A harness runs helpers of its own. Claude Code starts a subagent with its `Task` tool (`Agent` in later releases), whose input names its kind (`subagent_type`) beside a prompt the model writes, and its stream marks every line of the subagent's run with `parent_tool_use_id`. Interface 2 reports that call as a `toolCall` like any other, and the subagent's own calls and words as if they were the harness's: the Bot's process counts a subagent's words as the task's answer.
- ACT-3 binds what a summary may hold: no part of the message's body and no secret. A subagent's prompt and its description are written by the model from the message.

## Decision

1. **Interface 2 release 0.10.0 names a subagent (SUB-1).** A `toolCall` that starts one carries `call.agent`, its kind as the harness names it, never its prompt or description; every event of its run carries `parent`, that call's `id`; and the call's `toolResult` ends it, failed where `isError`. The claude-code adapter reads `Task` and `Agent` calls of the harness's own tools, with `general-purpose` where a call names no kind, and `parent_tool_use_id`. An adapter whose harness reports no subagent, as the ACP adapter's do not, sets neither member.
2. **Interface 9 release 0.6.0 adds a task's items (ITEM-1 to ITEM-4),** a call of its own, `PUT .../bots/{name}/tasks/{task}/items/{item}`, as the task reports are a call of their own and not members of a report. An item is reported when it starts, at each step and at its end, with `summary`, an `outcome` once it ended and `steps`, the tools it called, the newest 50, never their arguments. The reports keep the task reports' one order, and a queued report of a running item gives way to a newer one. A host answered 404 by a place of an earlier release sends no more items.
3. **The host names an item by its subagent's kind:** "Subagent " and the kind, as `summary`. It names a step by its tool, the server's name first for a server's tool. It reports an item still running when its task ends as `cancelled`, before the task's end, and keeps a subagent's `message` events out of the task's answer.
4. **Interface 12 release 0.19.0 answers the items in `activity.items` (ACT-9 to ACT-12):** `id`, `summary`, `state` (`running`, then the outcome), `startedAt`, `endedAt` and `steps`, newest started first. The daemon takes an item only of the task in hand, cancels every running item of a task that ends and of a host child that ends, and keeps an ended item 24 hours and 200 for each Bot, in memory alone, as it keeps finished tasks. A change of one is a change of the Bot in the watch and not of its `revision`. A daemon whose host reports none answers no `items`.
5. **The reference daemon reports no items,** since its fixture host runs no subagent, and the reference hosting server takes items and keeps none, as ITEM-4 lets a place that keeps no activity. ACT-9 to ACT-12 and ITEM-4 are held by the daemon's own tests.

## Consequences

- The desktop lists a running subagent in In progress beside the task in hand, unfolds the tools it called, and lists it in Done once it ends.
- A task's record holds the harness's own answer alone: a subagent's report back to the harness, which Claude Code had passed through as words of the task, is no longer its result.
- An item is named by its kind alone ("Subagent Explore"), so two subagents of one kind read the same in the list until their steps differ.
- A Bot on an ACP agent, or a harness of another vendor, shows no items until its adapter names its subagents.

## Rejected

- **An item named by the subagent's description.** It says what the helper does, but the model writes it from the message, which ACT-3 keeps out of a summary that a controller's connector reads too. Which of the two the Work tab shows is the owner's question on garam#2832; the kind is taken until it is answered.
- **Items as members of a task report.** TASK-4 has a report of the task in hand with no outcome change nothing, so a step would need a new meaning of an existing report: a new version rather than a release.
- **The host deciding subagents from tool names alone.** A tool's name says which tool of which harness starts a subagent, and only the adapter knows its harness; the host would also hold no `parent` to give a step its item.

## Signs the decision was wrong

- Owners cannot tell their subagents apart by kind and ask for what each was asked to do.
- A harness's subagents outlive the call that starts them, as background workers, so an item ends at its call's result while it still works.
