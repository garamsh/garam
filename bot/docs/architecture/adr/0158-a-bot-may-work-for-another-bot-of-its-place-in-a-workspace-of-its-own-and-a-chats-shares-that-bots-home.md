# ADR 0158: A Bot may work for another Bot of its place, in a workspace of its own, and a chat's shares that Bot's home

> Status: accepted, built in part (a worker's Bot; not a chat's)
> Date: 2027-01-02

[garam ADR-0505](../../../../docs/architecture/adr/0505-each-piece-of-a-bots-work-has-processes-and-rights-of-its-own-so-a-bot-has-several-chats-and-workers-at-once.md) has a person's Bot hold several chats at once and start workers. This record says what the daemon and the host sandbox do for it.

## Context

- A run's processes and its way end before another run begins (ADR 0149). An adapter knows which processes are a run's because its workspace runs one task at a time (ADR 0146 decision 3), and a way's tokens are files of that workspace.
- The daemon keeps one task in hand for each Bot: in its activity, where a report of another task ends the one before; in the account a task runs on; in what it stops; and in the move of a workspace. The host gives each Bot one part with one driver. The egress gateway's sockets go by the Bot's name.
- A Bot is made for one piece of work already: a confined one (ADR 0115), of which a PC's client makes one for each errand.
- The home is the data volume of the Bot's one workspace (ADR 0059), and the host sandbox has the Bot's `HOME` and its engine's folder beside it (ADR 0109). Every workspace on one account writes in that account's login folder already.
- Ten worktrees of one repository were added, pruned and committed to at the same moment, fifteen times, with git 2.56.1: each round left ten worktrees and every commit.

## Decision

1. **A Bot may name the Bot it works for**, `spec.worksFor` of interface 1: that Bot's name, and as what, `Chat` or `Worker`. Everything else of it is a Bot's: an identity of its own, one workspace, one adapter, one part of the host, one task at a time, a way for each run. So no rule of ADR 0146 or ADR 0149 changes, and two pieces of work of one Bot share none of what those rules hold.
2. **The daemon refuses** a `worksFor` that names a Bot the place does not have, one of another owner, or one that works for another itself; one that is changed after the Bot was made; and one on a Bot of a kind of workspace that cannot do what it asks (decision 4). It gives the Bot named an identity where it has none yet, and keeps that with the name, so a Bot made again under that name is another.
3. **It goes as the Bot it works for goes.**
   - Where that Bot is paused (ADR 0154), stopped or held, nothing runs it, and its conditions give that reason.
   - What is forbidden that Bot at once, such as calls of tools, is forbidden those that work for it.
   - Before that Bot is deleted, or its folders are moved or removed, those that work for it are stopped. The delete removes them with it.
   - A list of Bots answers the field, and a client that shows a person their Bots leaves these out.
4. **A `Chat` shares the home.** Its workspace is given the data volume and the `HOME` of the Bot it works for, live: the memory, the logins, the repository and the worktrees are one. Interface 3 says it in a workspace's spec, and a provider says whether it can. The host sandbox can. A container's and a Machine's volume belong to one workspace (ADR 0059 decision 2), so their providers cannot, and a `Chat` there is refused.
   - **Its own are:** the sandbox, `/tmp` and `/run`, every socket, the engine's folder with its records, and the adapter's folders of the home, `.claude-adapter` and `.claude`, laid over the shared ones. So a run of one cannot write what another's harness starts with (ADR 0149 decision 8), nor read its tokens.
   - Deleting the workspace removes its own and never the shared. Measuring and moving folders count the shared once, with the Bot they belong to.
   - A Bot whose isolation is off has its `Chat`s run without isolation too, by the one entry that names it. There these folders keep the works apart by order and not by a wall, as everything of such a Bot.
   - Such a `Chat` runs on the login that Bot has of its own, and needs none itself. The Bot is said to be isolated only once no run of its own and none of its `Chat`s goes on without a sandbox.
5. **A `Worker` shares nothing.** Its home is its own, it has no memory note, and it always carries `bot.garam.sh/sandbox-required`. It runs on the accounts it declares and never on a login that another Bot has of its own.
6. **Writers of one home go by these rules.** The adapter writes `SOUL.md` and `INSTRUCTIONS.md` by a rename, of one content for all. It makes the repository and a worktree again up to three times where git says that another holds a lock. It reads `MEMORY.md` as each task starts. Its note of the memory tells the Bot that other conversations of its own may be writing, to keep one subject to a file, and to change its own lines alone. No lock is held over a task.
7. **Each one's ceilings are a Bot's** (garam ADR-0469). A `Worker`'s unit has a lower `CPUWeight` than a Bot's and a `Chat`'s. Who may begin, and when, is the client's: the daemon runs what it is given, and admits commands by the PC's memory as before.
8. **A Bot's files go to a worker and back as git bundles and named files**, by three operations of interface 12 for the login's owner alone: make a clone in the worker's work folder from a folder and a branch of the home of the Bot it works for; bring a branch or named files of the worker back; and say whether anything in the worker's folder is nowhere else.
   - **Each step runs in a sandbox with no network that sees one home alone**, the source read-only, and what passes between two is one file. A bundle holds commits and refs, no configuration and no hook. So git reads no repository's settings where it could reach another Bot's home. It runs with hooks and the file monitor turned off, as the adapter's does.
   - Objects are checked as they are taken in (`fetch.fsckObjects`). A link is followed nowhere. A bundle is 4 GiB at most, and one that would leave the disk less than 5 GiB free is refused.
   - The clone's `origin` is the source's without user information. A branch comes back under `refs/heads/worker/<name>`, and a file into `from-workers/<name>/`, and neither replaces one that is there. A branch that came back before is moved forward where the new one only adds to it and no worktree has it checked out.
   - **"Nothing" is answered only where it was proved**, for each repository found in the folder, each linked worktree and each submodule as one of its own. What was not looked at, or is not known, is answered as unsaved.
     - Files are compared with the commit through an index made for the question, so no mark in the clone's index hides one. What that index has staged is compared too. Untracked files are all listed, and only a rule in a committed `.gitignore` leaves one out.
     - A repository whose configuration, attributes, exclusions or object store hold anything outside a known list is not proved.
     - There is no stash, and every ref and every `HEAD` is reachable from the commit the clone was made at, one brought back, or a ref of `origin`. A commit that only a reflog names is not counted: its worker replaced it.
     - The worker is stopped while it is asked and until its folder is deleted or kept.
9. **A place without this refuses the field** (SCH-3), the operator's connector among them, until a cluster's part is decided.

## Consequences

- The daemon, the host and the adapters go on with one task for a Bot, and several works cost a Bot each: a sandbox, an adapter and a part of the host while it runs.
- A `Chat` stopped between its turns costs its next turn the start of a sandbox.
- What one chat leaves in the shared home is there for another while it works, where ADR 0149 had it there for the next run. What a run must not choose for another, the files of decision 4, is not shared.
- Two works that refresh the login of one account do so in one folder, as two Bots do.
- What a Bot's owner stated as `resources` bounds each work and not their sum. The limit of all Bots bounds them.
- A worker may move a ref of `origin` in its clone by hand, and so have its own work counted as saved.

## Signs the decision was wrong

- The fields a client has to copy from a Bot to those that work for it are often forgotten when one is added.
- A chat's start is slow enough that clients keep every chat's workspace running.
- Two chats are found with one's tokens, settings or records in the other's.
- Providers other than the host sandbox are asked for chats at once.

## Rejected

- **Several tasks at once in one adapter.** A process that detached descends from the adapter and from no task, and the tokens of two runs would lie in one workspace.
- **Several workspaces of one Bot**, by `spec.workspaces` or the `Session` lifetime. Each record the daemon keeps by a Bot's name would need a second key, and a place would have to be right in all of them before the first use.
- **The daemon copying the definition of the Bot worked for.** What a worker is given is the client's choice, and what a `Chat` is given would be a second way to declare a Bot.
- **A worktree of the Bot's repository for a worker.** They would share its configuration and hooks.
- **A clone by hard links or alternates.** A worker could change or lose the objects of the other.
- **A `systemd` slice for a Bot and those that work for it.** It would bound their sum, and a lead with ten workers would have one Bot's memory on a PC where nothing else runs.
