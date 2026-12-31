# ADR 0149: An adapter ends every process of a task before it begins another

> Status: accepted
> Date: 2026-12-31

## Context

- garam ADR-0480 decision 12 has whatever a run started end with it, so that no process acts in a turn it does not belong to.
- A task's processes were found by an entry of their environment alone. A process that cleared its environment and left its parent was not found, and nothing told whether one was left.
- A workspace runs one adapter and one task at a time, and a harness may be kept for the next task.

## Decision

1. **The adapter is the parent of what its processes detach.** On Linux it asks the kernel for that (`PR_SET_CHILD_SUBREAPER`) before it starts any process. So all of a task's processes descend from the adapter, whatever they do to their environment, their group or their session. They run as its user, so it also has the kernel keep its memory from them (`PR_SET_DUMPABLE`), whatever the computer lets one process attach to.
2. **A task's processes are the descendants of the adapter but for those that carry the entry of a run that goes on.** The adapter drew that entry, so one a process wrote itself saves nothing. The adapter itself and, where the harness stays for the next task, the harness with what still descends from it are left too.
3. **Nothing begins while one is left.** The session's state is `ending`, a new state of interface 2 (release 0.21.0, LEFT-1). The adapter tries again each second, starts no task, forgets no conversation and takes no new session until none is left. A list of processes in which the adapter does not find itself says nothing, and counts as one left. So does a list that shows a process the one before did not, one that has ended included: a process that starts the next and ends is in no list while it runs, and what it leaves is.
4. **The end of a task is told before that.** `taskDone` comes as soon as the harness has ended, since a stop must be told at once. A caller that has to know that nothing runs any more reads the state.
5. **A session with a home has an agent of its own for each task,** which ends with the task as Claude Code does.
6. **What does not end for five minutes ends with its sandbox,** where every process of the sandbox ends with the adapter: in a container, whose first process it is, and in a sandbox at a PC, which says so to it (`GARAM_BOT_OWN_PROCESSES`). A bot whose isolation is off shares the computer's processes, so there the state alone says it.
7. **An adapter says whether it can know** (`info`'s `seesLeft`). One that cannot see processes reads `idle` as before, and a caller does not take that for the end of a task's processes.
8. **What the adapter hands a harness in the session's own folder is written anew before each run:** the list of tool servers, the services' placeholders and the git identity. So a run cannot choose there what the next one's harness starts.

## Consequences

- A process that cannot be killed holds its bot until it goes, or its sandbox ends. The session reads `ending`, and the adapter's log names the process.
- This ends processes and not what a run wrote. A script, a note of the bot's memory or a repository's git configuration that a run left on the volume is there for the next run, which may start it. What marks such a run's work is garam ADR-0481's.
- Where the system has neither, as macOS has not, the harness's process group is ended and nothing else is known. There a process that left the group outlives its task, and the adapter says that it cannot know.
- A kept harness's own tool servers go on between tasks, as the harness's are.
