# ADR 0116: A deleted Bot's folders go to the person's trash, with their secrets removed for good

> Status: accepted
> Date: 2026-12-24

## Context

A Bot's workspaces on a PC keep its memory, its instructions, the files it made and its engine's records of its conversations. Deleting a Bot removed its declaration and left those folders, which no screen showed: they filled the disk and could not be got back to or thrown away. The files are the person's, and some of them are not: a token or a key an engine or a tool wrote into the folder must not outlive the Bot in a place the person forgets about. Only the daemon holds the folders.

## Decision

Interface 12 has the place owner see and remove them (DIR-1 to DIR-6). A client removes a stopped Bot's folders before it deletes the Bot, so that a removal that fails leaves a Bot that can be asked again. The daemon sees every workspace stopped, asks of each whether its folder can go to the trash before it changes any, and then, for each, removes the secrets for good and renames its data, HOME and engine folders into one folder named after the Bot and moves that to the trash of the freedesktop.org Trash specification. Where the person deletes the conversations too, the engines' records of them go for good first, and the Bot's memory among them stays.

Where a folder has no trash it can be renamed into, nothing is removed and the daemon says so; only a request that says `permanent` removes for good. It copies nothing to another filesystem, which could fail half way through a large folder and leave two.

What counts as a secret is one list, `pkg/hostworkspace/secrets.go`: the folders of SSH, cloud and GPG keys, the files engines and tools keep a login, a key or an environment in, and MCP configurations, which carry tokens. A file of those names whose extension says it is an example stays. The logins the place keeps for an account (ADR 0109) are outside every workspace and are not touched. The browser profile the Bot signed in with (ADR 0106) is a secret and goes for good; what it downloaded goes to the trash.

Folders of Bots deleted before this, or by a removal of the declaration alone, are listed for the person with their sizes and removed only when they say so. No daemon removes a folder by itself: a declaration that is gone for a while, a file moved out of the declarations directory among them, is no wish to lose what the Bot made.

## Consequences

- The trash holds what the person can restore: restoring it gives the files back, not the Bot, its logins or its sandbox.
- A secret a Bot wrote into a file of another name goes to the trash with it. The list is by name, since reading every file to find tokens would still miss them and would read what the person did not ask the daemon to.
- The place's deletion of a Bot by another client, or of a Bot's declaration file, keeps the folders, which the person then finds in the list.
- A trash keeps its size until the person empties it.

## Signs the decision was wrong

- A secret an engine writes is found in a trash, which says the list by name does not keep up with the engines.
- A person restores a Bot's folder expecting the Bot.
- Folders pile up in the list because clients delete Bots without removing them.
