# ADR 0156: A message the owner gave at the PC says so, and its task may use the screen

> Status: accepted
> Date: 2027-01-01

Decided by the lead after a Bot asked for a page in its owner's own chat was refused `not-confirmed`, with nothing in the app to confirm it in.

## Context

- ADR 0106 decision 3 answers no screen call for a task its owner has not confirmed, but for one the person started at the PC. garam ADR 0366 decision C.3 says the same of this desktop: a task the person gave at that PC counts as its confirmation.
- The daemon cannot tell where a message came from. The client gives it the owner's chat, an automation's firing, a message of another device and another Bot's letter alike, through one call.
- SCREEN-10 confirms the task in hand, or the next one where the Bot has none. A message waits in a queue, so a client that calls it as it sends would confirm whatever task is in hand then.

## Decision

1. **A message says that its task may use the screen** (`screenConfirmed`, MSG-19, interface 12 release 0.66.0). The daemon keeps it in the message's record and answers the screen calls of the task that handles that message, and of no other. Only the place owner's uid may give such a message. A task with no message, and a message already done, confirm nothing.
2. **The client sets it for what the Bot's owner gave in the chat of the app on this PC, and for nothing else.** An automation's firing, a request from outside, a notice of the inbox, a Bot's letter or wake, an organization's work, what another of the owner's devices sent, what another screen of the app sends with words from elsewhere, and a message it holds back for any reason do not carry it. Where the client does not know who started a task, it does not set it.
3. **It holds for the screen targets a Bot has today, the browser.** garam ADR 0366's rules of a session of this desktop are unchanged.
4. **The refusal tells the Bot what the owner can do:** ask for it in the Bot's chat in the app on this computer.

## Consequences

- A task the owner starts in the chat uses the browser without a question, with the sites it is signed in to.
- Every other task is refused as before. Nothing in the app asks the owner to confirm one.
- A press on a card in the chat gives a new task whose message does not carry it.
- The confirmation stays until the task ends. Words from outside that the task reads meanwhile do not withdraw it; what bounds the browser is the list of sites the owner turned on.
- A daemon before 0.66.0 is not sent the member, and refuses as before.

## Options considered

- **The client calls SCREEN-10 as it sends.** Rejected: it confirms the task in hand, which may be another's.
- **No confirmation for the browser.** Rejected by the lead: a task an automation or another person started would use the owner's signed-in sites with no question.
- **A question card in the chat for each task.** Left for later: the daemon would have to say that a call waits, and the Bot to call again.
