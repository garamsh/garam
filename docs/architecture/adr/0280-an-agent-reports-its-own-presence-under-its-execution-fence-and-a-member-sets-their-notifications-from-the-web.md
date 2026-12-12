# ADR 0280: An agent reports its own presence under its execution fence, and a member sets their notifications from the web

> Status: accepted
> Date: 2026-12-13

Drafted for #2860 and #2823. The first completes
[ADR-0279](./0279-a-registered-bot-reports-its-own-presence-with-its-credential-and-its-page-shows-its-dot-and-what-it-was-given.md),
which left an agent, the bot that runs on a cluster, without a dot.

## Context

ADR-0278 keeps presence per participant, and ADR-0279 let a registered
bot report itself. An agent authenticates to the machine listener and
reached no route that writes presence, so People drew no dot on its row
and its page none in its header.

## Decision

### Agents report their presence (#2860)

1. **An agent reports itself at `PUT /agents/{agent}/presence` on the
   machine listener,** with the epoch it holds and the status. It is
   fenced as `reportRuntimeState` is: the execution token proves
   the caller, the caller must be the agent in the path, the execution
   is admitted in the same transaction, and an epoch the assignment has
   moved past is a conflict. A caller that is another agent, or the
   operator holding it, is refused.
2. **The write is the one a member's report is.** It goes to
   `org_presence` for the agent's own organization, holds 90 seconds and
   is subject to the same floor: a repeat of a status inside 10
   seconds, and a change inside 2 seconds of the last report, are
   accepted and change nothing (ADR-0278 decision 1). The organization
   is read from the agent, never from the caller's body.
3. **People draws the dot on an agent's row and its page draws it in
   the header,** read with `iam:presence.read` as a person's is, with
   the same refusal and unreachable statements (ADR-0278 decision 10).
   One that has not reported is offline.

## Consequences

- **An agent is as online as its report.** Nothing reports for an agent
  that is not running its reporter; the report ages out in 90 seconds.
- **No migration.** The agent writes the table ADR-0278 added.
- **ADR-0279 decision 3 is superseded:** an agent is shown a dot now.

## Declined

- **Letting the operator report for the agents it holds.** The operator
  is not the agent, and the same refusal that keeps a runtime state the
  agent's own keeps this one.
