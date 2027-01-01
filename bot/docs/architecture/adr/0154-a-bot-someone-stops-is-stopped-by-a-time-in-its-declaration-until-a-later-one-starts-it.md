# ADR 0154: A Bot someone stops is stopped by a time in its declaration, until a later one starts it

> Status: accepted
> Date: 2027-01-01

Decided for garamsh/garam#3246, with the lead's decisions on garamsh/garam#4104.

## Context

- An organization could stop a Bot at its cluster in no way but deleting it, which deletes its workspace's files.
- ADR 0093 gives a Bot's spec one word, `workspaceStart`, a time that starts a workspace its place stopped on its own. garam reaches a place through declarations alone, so a stop has to be declared too.
- A Bot has three things to end: its process, which takes the messages, its task in hand, and its workspaces. The process of a Bot at a cluster ended at once on SIGTERM, and left its task to run in the workspace for the next process to take up. With the workspace stopped too, that task would always be cut.
- A Bot with no process read `Stopped`, which says that something is wrong.

## Decision

1. **The word is a time, `spec.workspaceStop`, and the Bot is paused where it is not before `workspaceStart`** (interface 1 release 0.20.0, PAUSE-1). Neither time is removed for the other, so an order of two writes is read from their values. Of the same second the stop holds: garam writes a start later than the stop it ends.
2. **A paused Bot takes no new work.** At a cluster the manager scales its StatefulSet to none. At a PC the daemon has the host drain the Bot and then assigns it no more. Messages stay with their source, and the Bot takes them once it runs again.
3. **The task in hand goes on up to the limit its place has for it.** The process of a Bot at a cluster, told to end, takes no other task and ends with the one in hand, after 20 seconds at the latest, of the 30 that Kubernetes gives its Pod. It does so for any end, since it is told no reason. At a PC the task runs to its end, as with interface 12's `after-current`.
4. **Then the workspace stops, and its data is kept.** The connector stops the workspaces of a paused Bot once the Bot has no Pod. The daemon stops them as it does for a Bot stopped through its own API.
5. **Nothing but a later start runs the Bot again.** An acquire of a paused Bot's workspace makes and starts none, and is answered `stopped` with the reason `paused` (interface 7 release 0.22.0). The connector and the manager read the two times anew each time, so a restart of either starts nothing. A start through the daemon's own API does not undo a declared stop.
6. **Both conditions say `Paused`.** `Available` is `False` with that reason from the word on, with or without a process, and `Running` once no process is left. It is no fault, and a reader shows it as a stop.
7. **A writer that does not know the word keeps it,** as START-1 has it for a start. The writer suite of interface 1, `conformance/writer/`, holds it for each word.

## Consequences

- A place whose definitions are of a release before 0.20.0 refuses a Bot that carries the field. garam knows the release its connector reports (operator ADR 0115), so it writes no stop there and says that the place needs an update.
- A task that outlasts the 20 seconds is cut with the workspace. Its message was not acknowledged, so its source gives it again once the Bot runs.
- Replacing a Bot's Pod for another reason takes up to 20 seconds longer while a task runs. Its template is as before, so the upgrade itself replaces no Pod, and a Pod of an earlier runtime ends at once as it did.
- The same start that ends a pause starts a workspace its place had stopped before it, by START-1.

## Declined

- **A flag in the spec.** Two writers that each write the whole Bot, one of them from an earlier read, would turn it back with no way to tell which was meant. Two times keep the later word.
- **Removing the stop as the Bot is started.** A write by a hand that read the Bot before would put it back.
- **Deleting the Bot and declaring it again.** The sweep deletes its workspace with its files (operator ADR 0099 decision 6).
- **Telling the process why it ends,** so that only a paused Bot finishes its task. It needs a call or a file that reaches a Pod in the moment it ends, and a task that may end within the grace is worth ending whatever ends the Pod.
- **An argument of the process for the 20 seconds.** It changes the Pod's template, which restarts every running Bot on the upgrade.
