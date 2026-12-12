# ADR 0071: A Bot declares the model its tasks run on, and the task carries it to the harness

> Status: accepted
> Date: 2026-12-12

## Context

ADR 0067 gave a Bot one model, the session's, and left out a model for the task that starts a worker because `internal/bot` had no path to use one (garam#2630, garam#2498). ADR 0067's remark that `internal/bot` had no path for a worker-start model was true of the code it described: the driver gave a task its inputs and environment alone (ADR 0066), and this ADR adds the member that carries the model. ADR 0070 chooses the account a workspace is seeded from and moves a Bot to the next at a usage limit, which is separate from the model named: a task retried on the next account runs on the same model. The path exists in the agent interface: a session is opened once and a task is given for each message, and the harness the adapter runs for a task is where a model is chosen. A person wants the Bot's session on a larger model and the tasks its messages start on a smaller one, or the reverse, without a second Bot.

The alternative was a second session for tasks, opened with its own spec. It doubles the conversation the harness keeps, and a task would no longer continue the session's.

## Decision

1. **The declaration names it.** Declaration release 0.8.0 adds an optional `spec.agent.workerModel`, with the bounds of `model` (WMODEL-1). Absent or empty, a task runs on `spec.agent.model`, or the harness's default where that is empty too.
2. **The task carries it.** Agent interface release 0.8.0 adds an optional `model` to a task's request (WMODEL-1), which the adapter runs the task on in place of the session's `model.name`. A malformed name is refused 400 `invalid`, and a body that differs in `model` alone is the same task, as it is for `environment`.
3. **`internal/bot` gives it with each task.** The driver sets the task's `model` from `spec.agent.workerModel`. An adapter before 0.8.0 refuses the member, so the message is rejected rather than run on another model.
4. **The adapters choose it for the task.** The claude-code adapter passes `--model` for that task's `claude -p`. The ACP bridge sets the agent's model option before the prompt and sets the session's again for a task that carries none; an agent that offers no model option fails the task naming the model, and the session's model, or the agent's own default, is set again for a task that carries none. ACP lets `session/set_config_option` change an option at any time, so the conversation continues; the default is the value the model option held in `session/new`'s answer. An agent whose option names no current value has no default to set, and is started again for a task that returns to it, which loses its conversation. That case is documented here and tested.
5. **A change takes effect at the next task.** The worker model is not part of the session's spec, so a Bot whose `workerModel` changed keeps its session.

## Consequences

A Bot's session and its tasks can run on different models, and the task's own model is read from its declaration. A task whose model the harness retires fails with the harness's error, and the Bot's other tasks that name none go on. An ACP agent that names no default model is started again to return to it, so its conversation does not continue.

## Signs the decision was wrong

People ask for a model for each message rather than for each Bot, or agents that name no default model are common enough that the restart is a cost they meet often.
