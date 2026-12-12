# ADR 0076: A container claude-code workspace reads its Claude token from a folder of its own, which the daemon replaces whole

> Status: accepted; follows ADR 0073 for containers, and settles what its decision 8 left to a later decision; superseded in part by ADR 0077 (all of it: a container workspace gets no token folder from the daemon)
> Date: 2026-12-12

## Context

- ADR 0073 gives a host sandbox claude-code workspace a token folder of its own and a `SwitchAccount` that renames a new token into it. It refuses containers: a container workspace is given the whole login folder (ADR 0062, ADR 0058) and runs as the image's uid, so the host's folder, which is mode 0700 and the daemon's account's, does not fit it (garam#2698).
- A container's login mounts are decided when the container is made, and an engine takes no mount from a container, so a switch has to change what the bound folder holds, not the mount.
- The engine reads a bind source as root (or as the daemon's own account, rootless) and shows the folder's own mode inside the container. The daemon cannot give a file to the image's uid, which it does not run as, and an image's uid is not known to the provider beyond the image's `User` string, which may be a name.

## Decision

1. **A place that keeps Claude accounts gives a container workspace a token folder of its own.** `containerworkspace.Config` gains `ClaudeAccounts`, the folder the accounts store reads (ADR 0073 decision 1), and `TokenDir`, the folder the workspaces' token folders are made in. A workspace made from `LoginImage` while both `LoginDir` and `ClaudeAccounts` are set gets `TokenDir/<place>/<workspace>/` bound read-only at `/claude-token` (`TokenPath`) and is not given `/claude-login`. `CLAUDE_CODE_OAUTH_TOKEN_FILE` names `/claude-token/oauth-token`. With `ClaudeAccounts` unset nothing changes: the whole login folder is bound as ADR 0062 decides.
2. **The token folder is outside the whole login mount, and readable by any uid but reachable by the daemon's account alone.** `TokenDir` is a folder of the daemon's account, mode 0700 (the daemon derives it as the `.workspaces` folder of `--claude-accounts-dir`, which the accounts store skips because its name holds a dot and which the daemon already checks is mode 0700). The workspace's folder under it is mode 0755 and its token file mode 0644. No account but the daemon's and the engine's reaches the file from the host, since every path to it passes the 0700 folder; inside the container the image's uid, whatever it is, reads the file. The folder is on the engine's host, as `LoginDir` is (ADR 0062); an engine on another host is not supported by either.
3. **The provider makes the folder before the container, from the account the spec's `LabelAccount` label names.** The label is the one the daemon gives a hostworkspace workspace (`bot.garam.sh/engine-account`), read as ADR 0073 reads it: empty or `default` is the login folder's own token, any other value is a base name without a dot under `ClaudeAccounts`. The token is read without following a link, as a regular file of bounded size, and a missing or unreadable token refuses the workspace's creation rather than starting it with another account's.
4. **A switch renames a staged file inside the bound folder.** `SwitchAccount(ctx, bot, id)` finds the place's containers by their `bot.garam.sh/bot-name` label, running or not, and for each writes the token to `oauth-token.new` in its token folder (mode 0644) and renames it over `oauth-token`. A bind of a folder shows the renamed entry at once, so the harness's next read sees the old token or the new, never part of one, and no container is restarted or given a mount. It answers how many running workspaces it changed. A stopped workspace's file is changed too, so that its next start holds the account the daemon chose last. The provider keeps no table of workspaces: the labels are the record, so a switch after the daemon restarted still reaches them.
5. **The folder goes with the workspace.** `Delete` and a failed `Create` remove the workspace's token folder. A stopped workspace keeps its folder, which holds one token that the next start reads.
6. **No privilege is added.** The switch writes the host's folder as the daemon's account; no container, helper or `--privileged` is used, and the engine's own bind is read-only.
7. **The daemon wires it for containers.** `--claude-accounts-dir` is no longer refused where the container provider signs the login in (`--no-host-sandbox`): it needs `--user-login-dir`, and the accounts store is kept whether or not the host sandbox is linked. Where the host signs the login in and the container provider is linked beside the host sandbox, a container workspace has no login, as ADR 0062 decides.

## Consequences

- A place on `--no-host-sandbox` with `--claude-accounts-dir` keeps more than one Claude account for container workspaces, with the Bot's list, the order, rest at a limit and the switch of ADR 0070.
- The token file of a workspace is readable by every process in that container, as the whole login folder's file already is (ADR 0058); it is not readable by another workspace, since each binds its own folder.
- The token stays on the host's disk, mode 0644 in a 0700 folder, until the workspace is deleted. A host that cannot keep a 0700 folder private from other accounts is out of scope, as it is for the login folder.
- Docker Desktop style engines that hide the host's paths from the engine are as unsupported as they are for `LoginDir`.

## Rejected

- **A named volume per workspace, written through a helper container.** It would work with an engine on another host, but it needs a root helper container run for every switch, and the volume's replace is not an atomic rename. The bind is the mechanism `LoginDir` already relies on.
- **Giving the file to the image's uid.** The daemon is not root, and the uid is a name or a number the engine resolves inside the image.
- **`CopyToContainer` into a bind.** An engine refuses a copy into a read-only mount, and a copy is not a rename.
- **Binding the token file alone.** A rename replaces the inode, and a file bind keeps showing the old one.
