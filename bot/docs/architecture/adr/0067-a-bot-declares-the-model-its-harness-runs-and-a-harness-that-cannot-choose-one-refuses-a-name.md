# ADR 0067: A Bot declares the model its harness runs, and a harness that cannot choose one refuses a name

> Status: accepted
> Date: 2026-12-12

## Context

A Bot's declaration names its harness and nothing of the model it runs, so every Bot of a harness runs the harness's default (garam#2535, garam#2498). The agent interface already has `model.name`, which the claude-code adapter passes as `--model` and the ACP bridge sets through the agent's model option, but `internal/bot` never fills it: a place had no way to ask for a model.

The alternatives were to give the model at the place, as a flag of the daemon or a setting of the host, which makes it the same for every Bot and cannot be changed with the Bot; or to name the model among the harness's own configuration in the image, which a declaration cannot reach. Neither lets a person change one Bot's model.

## Decision

1. **The declaration names it.** Interface 1 release 0.7.0 adds an optional `spec.agent.model`, at most 128 characters of letters, digits and `. _ : / [ ] -` (MODEL-1). Absent or empty, the harness runs its own default. The release adds an optional field, so every object admitted before is admitted with the same meaning.
2. **The declaration does not list models.** The names a harness takes are the harness's own and change faster than a release of the declaration. A name the harness does not accept fails when the session is opened, with the harness's error (MODEL-2). The desktop app keeps the list of names it offers for each engine in its own catalog.
3. **`internal/bot` passes it.** The driver gives `spec.agent.model` as the session's `model.name`, with the gateway and with the user's own login (`model.userLogin` still names the model, interface 2 MODEL-1). It needs no new release of interface 2.
4. **A harness that cannot choose a model refuses a name.** An adapter given a non-empty `model.name` it cannot act on answers the session with an error that names the harness and the model, and does not run on another model. The claude-code adapter passes `--model`. The ACP bridge sets the agent's model option and refuses where the agent offers none. The reference adapter takes a name, since it runs no model.
5. **A change takes the Bot's restart.** The model is part of the session's spec, so a Bot whose model changed has its session opened again, as it has for an instruction change.

## Consequences

A person can run one Bot on a larger model and another on a smaller one, and read which each runs. A model name the harness retires turns into a failed session start for the Bots that name it, with the harness's error in the Bot's conditions, until the declaration changes. A worker-start model, one for the task that starts a worker, has no path in `internal/bot` to use it and is not declared here.

## Signs the decision was wrong

Harnesses of different families are commonly given a name only one takes, and people ask the declaration to hold a model for each harness; or a place needs to bound the models a Bot may name, and a pattern is built into the declaration to do it.
