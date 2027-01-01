# ADR 0157: A workspace is given the one program opencode's installer puts in the home folder

> Status: accepted
> Date: 2027-01-02

It adds to [ADR 0099](./0099-a-desktop-bots-engine-runs-unmodified-on-the-pcs-own-login-with-the-whole-process-in-an-os-sandbox.md) in opencode's profile, on the terms that record and [ADR 0100](./0100-the-pc-daemon-runs-as-the-signed-in-users-own-service.md) give Claude Code's.

## Context

- A sandboxed workspace sees the system's paths and nothing of the person's home.
- opencode's official installer puts one self-contained program at `~/.opencode/bin/opencode`, so a person who installs it that way has none a bot can run. A link on the system's paths to that file leads nowhere inside the sandbox, and the adapter refuses every session with `the session cannot start`.

## Decision

1. **Where the system's paths give a workspace no `opencode`, an `opencode` workspace is given the file at `~/.opencode/bin/opencode`, read-only, and that file alone.** So is the sandbox in which opencode removes a deleted conversation's sessions ([ADR 0113](./0113-a-place-forgets-a-message-with-what-the-workspaces-and-engines-keep-of-its-task.md)). It is mounted in a folder of its own, which comes first on that workspace's `PATH`. No folder of the person's is shown, and nothing else of `~/.opencode`, its settings or its login ([ADR 0138](./0138-a-bot-is-given-no-engine-folder-of-the-persons-and-opencode-runs-on-a-model-key-alone.md)). A link on the system's paths that a workspace cannot follow counts as no `opencode` there.
2. **It is given only as the program the installer puts there:** a regular file at that place and not a link, executable, an ELF program, owned by the daemon's user or root, and writable by no other user. `~/.opencode` and its `bin` are that user's or root's too, and writable by no other user; a group of the user's own number counts as the user, since Ubuntu and Fedora give each person one and a umask of 002. A script is refused, since it runs by reading files the workspace is not given.
3. **The file is the one found when the workspace starts.** opencode updating itself leaves a running workspace on the file it has, and the next start takes the new one.
4. **A link on the system's paths that leads anywhere else in the home folder gives nothing.** The bot is reported as lacking the program before it starts, and the app says where to install it. Where something at the installer's place is refused, the app says to delete it and install it again. It says neither on a system with no sandbox.
5. **The app and the daemon read one answer for whether opencode is installed** (`bot/api/engineprograms`). A link on the system's paths that leads out of the home counts as installed in the app: which folders beside the system's a workspace sees is the daemon's flag (`--sandbox-read-only`), and the daemon looks again with them.
6. **Developer mode, which has no sandbox, puts the folder the file is in on the workspace's `PATH`.**

## Consequences

- opencode installed by its official installer runs on a PC with no step by the person.
- An opencode a package manager put in the home folder, such as an npm prefix there, is still not given: its command is a script of a tree of files.
- The opencode provider's `PATH` differs by how the PC has it installed.

## Signs the decision was wrong

- The installer moves the program, or ships it as more than one file.
- People whose opencode is installed elsewhere in their home report bots that cannot start.

## Rejected

- **Showing `~/.opencode` or its `bin` folder.** It gives a bot more of the person's home than the program it runs.
- **Copying the file into a folder of the daemon's.** The copy goes stale as opencode updates itself, and it is another thing to keep and remove.
- **Following the link at `~/.opencode/bin/opencode` to wherever it leads.** It would let any file of the home be given to a bot under that name.
