# ADR 0115: A confined Bot works with its tool servers and its skills alone

> Status: accepted; that a declaration naming no host is refused (decision 5) superseded by garam ADR 0442 decision 11: such a Bot reaches none
> Date: 2026-12-23

[garam ADR-0398](../../../../docs/architecture/adr/0398-the-menu-holds-the-persons-own-space-above-the-chosen-organization-one-mark-shows-what-a-bot-is-doing-and-a-person-has-a-bot-of-their-own-do-a-task-of-theirs.md) decides that a task an organization gives a person's Bot runs on that person's PC with none of the person's files, memory, connectors or programs in reach. This record says how a Bot is held to that.

## Context

- A Bot reads what others wrote: a task's text, a page, a comment. Where it can also run a program or read a file, what it reads may have it do so.
- The sandbox of ADR 0099 keeps a Bot from other Bots and from the person's folders. It still holds a shell, the engine's login and the web, by design.
- An engine offers more than its built-in tools: hooks of a settings file and of a skill's head, commands written in a skill's text, plugins, subagents, notes of its own, the connectors of the account it runs on, and settings that an organization or the PC's administrator gives it. Those last two apply over what a session sets.
- What an engine does with each was measured with Claude Code 2.1.354 against a stand-in of its provider. No other engine was.

## Decision

1. **A declaration says it.** `spec.agent.confined` of interface 1 has the harness work with its tool servers and its skills alone (CONF-1). It is one word and not a list of switches, so that no writer leaves one out. A reader that does not know the field refuses the object (SCH-3), and so does the operator's connector where the cluster's definition does not know it.
   It says so for the Bot's whole life: a change of it is refused, since what a workspace holds from before would run in it. The daemon keeps it with the identity its workspaces are named by, so a declaration file that was changed while the daemon was off is refused as well. A declaration that names a screen too is refused.
2. **The adapter holds the harness to it** (interface 2's CONF-1). Claude Code is given the one built-in tool `Skill`, the tool servers of the session, and a settings file garam writes, in which no hook runs and no command in a skill is run. Of the home's configuration it is given the skills and `CLAUDE.md`: the home's own settings, agents and commands stay out. It keeps and reads no notes, and attaches no file that a text names. The adapter runs git itself with no hook and no monitor of the Bot's repository.
3. **No memory.** The prompt holds the Bot's definition and says nothing of memory files, since no tool could read or write one.
4. **Every task is a turn of one conversation.** A confined Bot is made for one piece of work, so what it is told next goes on from what it did. A writer that wants a new conversation makes a new Bot.
5. **It names the hosts it reaches,** and a declaration that names none is refused, since an absent list means the whole internet where a place's network is on. Of its engine's own hosts it reaches those the engine answers and renews its login at, and not the page a person signs in at.
6. **It runs in a sandbox always,** as one that carries `bot.garam.sh/sandbox-required` does, so in developer mode it waits, and `confinedReason` says that it would.
7. **It runs only where nobody but the person sets the engine up.** The place lets a confined Bot work on:
   - a login whose plan the engine itself names as `max` or `pro`;
   - a model key that the place's egress gateway puts in.

   Both on an installed engine that was seen to confine a session (decision 10). Every other login waits: another plan, one the engine does not name or that is not known yet, and a key the person gave the engine. So does every confined Bot of a PC whose administrator set the engine up. What is not known is refused, never let run.
8. **The plan is asked for with whose the login is,** and kept in the same record, so a login whose record could not be written runs nothing. It is looked at before each piece of work, for the account that work is to run on. Of the accounts the Bot may use it runs on those that qualify alone, the one in use first, and goes on at a usage limit with such a one alone (ADR 0114). It never leaves its own list for one.
9. **The daemon says so before a Bot is made.** An object's `confinedReason` is why a confined Bot with the same engine, accounts and keys would not work (interface 12's OBJ-11), and a message that waits for it has the same reason. The rule and the answer are one function.
10. **Each installed engine is looked at before it is let in.** The daemon has the adapter run a confined session on the very file that is installed, in a sandbox that reaches no address, against a provider the adapter makes up. It does so on a model key and on each plan of decision 7. The file passes where the model was offered nothing but its tool servers and the skill tool, no hook and no command ran, no file and no login reached the model, and no organization's settings and no connector were asked for. It asked for nothing but what a confined session is known to ask for: any other host, address or tool server is found, whatever it is. It has to have loaded its skills and offered its tools, or nothing was seen.
    - The answer belongs to that file: its path, inode, size and time, and the version it names where it is a script. An update is looked at anew, and a file that changed meanwhile is looked at again.
    - A Bot waits while the engine was not looked at, did not pass, or could not be looked at. The daemon looks again by itself.
    - The provider asks at each start of a confined workspace, with the file it binds, and starts none where nobody answers. The daemon asks before each piece of work.
    - `make test-login-engine` runs the same look on the Claude Code that ships, beside sessions that are not kept from it, so that each thing it looks for is seen to happen in one. The harnesses behind the ACP bridge refuse a confined session.

## Consequences

- A person whose only account is a company's cannot have a Bot do such a task until programs are kept from running by the operating system itself, which would let decision 7 go. That is work of its own.
- A confined Bot cannot run a program, so a task that needs one goes back to the person with what is left.
- A new Claude Code that adds a built-in tool, or a plan with another name, is found by the look, and confined Bots wait at that PC until garam knows it or another version is installed.
- An operator reads what its own release knows. One that is older than the definition of a Bot in its cluster does not see `confined` and would run the Bot unconfined, so whatever first declares a confined Bot in a cluster has to require this release of the operator first. Nothing does today.
- The look takes about a second for each installed file.
- The look sees what it looks for. A way to run something that nobody thought of is not among it, which is why the sandbox of ADR 0099 holds beside it.
- A login's plan may change while a task runs on it. The next piece of work sees it.

## Rejected

- **A list of allowed tools in the declaration.** Hooks and a skill's commands are not tools, so the list would look complete and not be.
- **A list of versions that were looked at.** The engine updates itself every few days, and each Bot would wait for a release of garam's.
- **The rules of permission of the engine.** They decide what is asked for, and a hook asks nobody.
- **Hiding an administrator's settings from the engine in the sandbox.** They are the rules of whose PC it is, and garam does not go around them.
- **Reading the plan from the login file.** The daemon reads no login (ADR 0109).
