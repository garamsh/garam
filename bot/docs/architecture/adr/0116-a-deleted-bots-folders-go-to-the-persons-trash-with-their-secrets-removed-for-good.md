# ADR 0116: A deleted Bot's folders go to the person's trash, with their secrets removed for good

> Status: accepted
> Date: 2026-12-24

## Context

A Bot's workspaces on a PC keep its memory, its instructions, the files it made and its engine's records of its conversations. Deleting a Bot removed its declaration and left those folders, which no screen showed: they filled the disk and could not be got back to or thrown away. The files are the person's, and some of them are not: a token or a key an engine or a tool wrote into the folder must not outlive the Bot in a place the person forgets about. Only the daemon holds the folders.

## Decision

Interface 12 has the place owner see and remove them (DIR-1 to DIR-8). A client first asks whether the trash takes them (DIR-7), so that it deletes nothing, the chat included, of a Bot it then has to keep. It then removes a stopped Bot's folders before it deletes the Bot, so that a removal that fails leaves a Bot that can be asked again. The daemon sees every workspace stopped, asks of each whether its folder can go to the trash before it changes any, and then, for each, renames its data, HOME and engine folders into one folder named after the Bot, removes the secrets in it for good and moves it to the trash of the freedesktop.org Trash specification. The question is answered by renaming an empty file into the trash, since one device is no promise of a rename: two bind mounts of one filesystem refuse it. Every rename that can be taken back comes before the first removal for good, and a move cut short is taken back before the workspace starts again. Where the person deletes the conversations too, the engines' records of them go for good first, and the Bot's memory among them stays.

A folder is a Bot's by the identity it was kept for, never by its name, the browser's among them: a browser folder that names no identity is nobody's and is listed for the person. A Bot with no identity yet has none. Releases through 0.36 named a browser folder after the Bot's name. The first daemon after them renames each such folder of a Bot it holds to that Bot's identity, before it serves the socket a Bot can be made through, and marks that it did: without the mark, a Bot made later under a deleted Bot's name would be given its sign-ins. A daemon that cannot finish does not start.

The browser folders stand beside the builds of the browser. Pruning the builds removes no Bot's folder: it removes only a folder named as a pin names a version, which no running browser uses, and leaves every name it does not know. Releases through 0.36 removed every folder there but the pinned build's, the Bots' among them.

A folder with another filesystem mounted inside it is not removed at all, since a removal would reach what is not the Bot's.

Where a folder has no trash it can be renamed into, nothing is removed and the daemon says so; only a request that says `permanent` removes for good. It copies nothing to another filesystem, which could fail half way through a large folder and leave two.

What counts as a secret is one list, `pkg/hostworkspace/secrets.go`: the folders of SSH, cloud and GPG keys, the files engines and tools keep a login, a key or an environment in, MCP configurations, which carry tokens, an `.npmrc` that names a token or a password, a `.pem` or `id_*` file that begins as a private key, and git's credential files. A repository's `.git/config` holds settings the person restores it for, so it stays and only what signs in goes out of its addresses: the user or token of an `http` or `https` one, and of any other the userinfo that has a password. A file of those names whose extension says it is an example stays. The logins the place keeps for an account (ADR 0109) are outside every workspace and are not touched. The browser profile the Bot signed in with (ADR 0106) is a secret and goes for good; what it downloaded goes to the trash.

opencode keeps its credentials in its own database, beside its conversations, and the daemon opens none of an engine's files to take the one out of the other. So that database is a secret and goes for good: **the trash keeps no record of an opencode Bot's conversations**, whether or not the chat is deleted with it.

Folders of Bots deleted before this, or by a removal of the declaration alone, are listed for the person with their sizes, which are measured apart from the list, and removed only when they say so. No daemon removes a folder by itself: a declaration that is gone for a while, a file moved out of the declarations directory among them, is no wish to lose what the Bot made.

## Consequences

- The trash holds what the person can restore: restoring it gives the files back, not the Bot, its logins or its sandbox.
- A secret a Bot wrote into a file of another name goes to the trash with it. The list is by name, since reading every file to find tokens would still miss them and would read what the person did not ask the daemon to.
- The place's deletion of a Bot by another client, or of a Bot's declaration file, keeps the folders, which the person then finds in the list.
- A trash keeps its size until the person empties it.
- A daemon put back to a release through 0.36 and then updated again takes no folder over a second time, and that release's pruning removes the folders kept by identity: the Bots sign in again.

## Signs the decision was wrong

- A secret an engine writes is found in a trash, which says the list by name does not keep up with the engines.
- A person restores a Bot's folder expecting the Bot.
- Folders pile up in the list because clients delete Bots without removing them.
