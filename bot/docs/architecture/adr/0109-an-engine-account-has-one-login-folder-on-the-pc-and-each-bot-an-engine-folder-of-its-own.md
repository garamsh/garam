# ADR 0109: An engine account has one login folder on the PC, and each bot an engine folder of its own

> Status: accepted; the host sandbox's side is built (`pkg/hostworkspace`), and no daemon turns it on yet
> Date: 2026-12-23

Follows [garam ADR-0394](../../../../docs/architecture/adr/0394-an-organization-keeps-a-seat-for-a-members-bot-that-either-side-may-start-and-both-agree-to-and-every-bot-shows-which-ai-runs-it-and-where.md) decision 8. It changes [ADR 0099](./0099-a-desktop-bots-engine-runs-unmodified-on-the-pcs-own-login-with-the-whole-process-in-an-os-sandbox.md) decisions 1 and 3 in what the login folder is, and [ADR 0077](./0077-a-claude-account-is-a-claude-code-configuration-folder-the-person-signs-in-to-and-the-daemon-never-reads-or-copies-a-token.md) in what an account's folder holds and in its default account.

## Context

- ADR 0099 binds the person's whole `~/.claude` or `~/.codex` read-write into every bot's sandbox. An engine keeps the conversations of every run there, so each bot could read with a shell what the others and the person had said.
- One login cannot be copied: the provider takes each renewal token once, so of two copies the second to renew is signed out. What was measured, with a fake provider that keeps that rule, in garam's own sandbox: the login file bound alone is not renewed (each engine replaces it by a rename, which a mount refuses); a small folder that holds the login and its locks is, by four bots at once, for Claude Code 2.1.354 through `CLAUDE_SECURESTORAGE_CONFIG_DIR` and for Codex 0.179.0 through a link; opencode 2.6.6 keeps its login in the database of its conversations.

## Decision

1. **Each engine account has one login folder on the PC**, `<state>/logins/<harness>/<account>/`, that holds the engine's login file and its locks alone. The person signs in there once for each account and PC, and every bot of the account renews that one login. garam copies, reads and changes no login file; it keeps the file by its name and tells that it changed by its inode and change time.
2. **Each workspace has an engine folder and a `HOME` of its own**, kept beside its data and not in it, so that it can rename neither. The person's `~/.claude` and `~/.codex` are bound to no bot.
3. **The engine's configuration is read-only and empty over that folder**, as ADR 0099 decision 3 has it over the person's, and what an earlier run left of it is removed before each start.
4. **The account's folder is bound at `/run/garam-login`, whole**, since Claude Code makes a lock beside the folder it keeps its login in. Claude Code is pointed at `login/` in it by `CLAUDE_SECURESTORAGE_CONFIG_DIR`; Codex by a link from `.codex/auth.json`, laid anew at each start, and by `cli_auth_credentials_store = "file"` in the read-only `config.toml` garam gives it, which holds for a `codex` the bot's own shell starts too.
5. **A workspace whose label names no account has no login.** An API key's bot sees its own engine folder and no login folder.
6. **garam follows no link in a folder a bot writes or could have written.** Those folders are cleaned and laid out by the guest helper in a sandbox that shows them and nothing else. It takes back the access a bot removed from a folder, and what it still cannot remove is logged and stops no start, since one bot's leftovers would stop every bot of the account. Where nothing runs on the account, all but the login file is removed, so a bot leaves nothing there for the next. While something runs, of the names an engine uses beside its login it keeps sixteen files of 64 KiB at most, which an engine may be renewing the login with, and the locks, emptied; removing a lock another bot holds would let two renew one login at once. A lock dated ahead of now is dated an hour ago, which no engine that holds one does, so that the next engine takes it over. While workspaces run, the kernel follows no link in the shared folder (`nosymfollow`, Linux 5.10): Codex reads and writes its login through a link, so one bot could have had another write the login over a file of its own. A place whose kernel or bubblewrap does not keep that is not opened, and says why; a start that meets it all the same runs nothing. What runs on an account holds a lock of `<account>.used` beside its folder, which the place's two providers share. On the host garam names only folders whose parents no bot writes in.
7. **An engine's own command runs in a sandbox too**: its sign-in, and the question of who is signed in. Its configuration folder is made for the run and dropped with it, so nothing a bot left in a login folder configures it. No engine runs on the host over a folder a bot writes in.
8. **A sign-in runs in a folder no bot has seen**, `<account>.signin-<random>`, which takes the account's place whole, in one rename, once the engine ended well and left a login and every workspace of the account has ended, since each has the folder of its start. Those of the place's other provider, the one with no network, are stopped with them, and none before the engine ended. None of them starts in between. A sign-in that fails, or a workspace that does not end, leaves the login that was there. `codex login` puts a file in place of a link, so its `CODEX_HOME` is that folder.
9. **opencode is left as ADR 0099 has it on the person's own login**, where every opencode bot of the PC reads the same conversations, and has a folder of its own on an API key.
10. **A folder workspaces shared whole is set aside, not cleaned.** The login file of a further Claude account goes to its login folder, and all else, by renames alone, to `<state>/set-aside/claude-code/<account>`, which no workspace is shown. It goes on where it was cut short, and does nothing while a workspace runs on the account. One that an older daemon started has no login folder to lock, so the mounts of the account's processes are read: while any of them shows the folder as an engine's, under whichever name of it, or cannot be asked, the folder stays, since such a workspace writes in it after a rename too. A folder that is there again afterwards, as an older daemon makes it, is left as it is: taken for a login folder, all in it would be removed at the next start. The account goes on with the login folder it has, or is signed in to anew, and the records left behind are copied from there. An account whose folder cannot be set aside has no login folder, so none of its bots starts.
11. **An engine's records of a bot's runs are copied to that bot's engine folder**, from the person's folder, shown read-only, or from what was set aside. The working folder of a run is the one ground for whose it is: Claude Code names a folder after it, Codex writes it in a record's first line. A record below no workspace's path is the person's and is not even listed. Claude Code gives `/workspace-notes` the name of `/workspace/notes`, so a folder of which any run says that it began elsewhere is the person's too. Claude Code's own notes (`memory/`) are never copied, since it names their folder after the repository, which has one path in every bot's sandbox. A file is copied whole or not at all, and one that is there is left. One that cannot be read is counted and keeps no other back.
12. **A place of login folders starts no workspace by itself** when its daemon starts. The daemon starts each, once it knows the login is there and is the account's.

## Consequences

- A person signs in once more for each engine after the update that turns this on, since no login is copied out of `~/.claude`.
- A bot can still delete or replace the login every bot of its account runs on. The daemon has to see that before the next run and stop them all.
- Bots that run at once on an account can still pass each other what those names hold, and a bot can date a lock ahead while others run. Claude Code then renews nothing (measured with 2.1.354, for `login.lock` alone); the daemon readies the folder before each piece of work, which ends that.
- A bot still reads the login it runs on (ADR 0099, Consequences).
- `CLAUDE_SECURESTORAGE_CONFIG_DIR` is in no documentation of Claude Code. A daemon has to check that the installed version honours it, and starts no bot where it does not.
- Each start of a workspace builds one more sandbox, which takes some tens of milliseconds.
- Codex sends the renewal token it read before it looks whether another run renewed it. With the fake provider each late one is refused, reads the file again and answers; it does the same in a folder shared whole, as before this record. Whether OpenAI ends a login for it is not known, since no test account was at hand.

## Rejected

- **A sign-in in the account's own folder, cleaned first.** A bot that runs can write there again before the engine reads it, and a sign-in that fails has already replaced the login.
- **The login file alone, bound again when it changes.** It worked in turn and signed out all four bots in four of five runs at once.
- **An engine folder on the bot's data volume.** The bot could replace the folder or `HOME` with a link before the next start.
- **Cleaning the folders on the host with calls that follow no link.** Each path would have to be held open against a bot that changes it meanwhile; a sandbox without the person's files has nothing to be led to.
- **Telling a record's bot by what it says.** Two bots may have done the same work, and a wrong guess shows one what the other said.

## Signs the decision was wrong

- Claude Code stops reading `CLAUDE_SECURESTORAGE_CONFIG_DIR`, or moves a lock out of the folder it names and the one beside it.
- Codex replaces the link in its folder with a file when it renews its login.
