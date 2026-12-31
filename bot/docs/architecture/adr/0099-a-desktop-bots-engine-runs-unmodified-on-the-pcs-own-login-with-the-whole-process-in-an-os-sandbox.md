# ADR 0099: A desktop bot's engine runs unmodified on the PC's own login, with the whole process in an OS sandbox

> Status: accepted; built on Linux (garam#3005), not built on macOS and Windows (garam#3008); decisions 1 and 3 changed by [ADR 0109](./0109-an-engine-account-has-one-login-folder-on-the-pc-and-each-bot-an-engine-folder-of-its-own.md) in what the login folder is, once a daemon turns it on
> Date: 2026-12-16

Decided by sauce on 2026-12-16 for garam#2481. It narrows garam ADR-0220 (the host sandbox as the default place) to what the sandbox must hold, and replaced ADR 0064, removed with its code by garam#3005.

## Context

- A person's engine login belongs to the engine. ADR 0064 copies it into each workspace for Codex and opencode, and ADR 0077 forbids the same for Claude. Copies go stale, and a second holder of a subscription login is what the engines' terms object to.
- Two other shapes were weighed the same day: the engine outside with its built-in tools off and a workspace reached as a tool, and the engine in a microVM on the desktop. The first changes each engine and depends on switches the engines may drop; the second cannot use the PC's login.

## Decision

1. **The engine is the one installed for the person, unmodified, on the PC's own login.** garam copies, reads and renews no login.
2. **The whole engine process is in the OS sandbox, and every engine is wrapped the same way**: bubblewrap and Landlock. On macOS and Windows the daemon runs in a Linux of garam's own on the PC, so the same sandbox holds it ([garam ADR-0477](../../../../docs/architecture/adr/0477-on-macos-and-windows-garams-bots-work-in-a-linux-of-garams-own-on-the-pc-which-runs-the-linux-daemon-as-it-is.md)). garam wraps it itself, with `pkg/hostworkspace`. What differs by engine is one profile in code: its login folder, the paths in it that are not written, and the hosts it must reach.
3. **Writes go to the work folder and the engine's login folder alone.** Configuration an engine or a tool would run later is not written and cannot be created: the settings, instructions, skills, plugins and hooks in the login folder, and `.claude/`, `.mcp.json`, `.codex/`, `opencode.json`, `.opencode/`, `.agents/`, `.git/hooks/`, `.git/config` and `.git/commondir` in the work folder. Otherwise the person's own next run in that folder would execute it outside the sandbox. This holds for those entries of that folder and for nothing else the Bot writes.
4. **The rest of the home, agent sockets, D-Bus and the display are not visible.** Neither are another bot's gateway sockets, the gateway's control socket, or its key and state folders: every bot of a PC runs as the same user, so a socket's mode does not separate them. An engine whose login is in the OS keyring (Antigravity) uses an API key until its login is settled (garam#2635).
5. **Egress leaves through one gateway.** An engine's own sign-in and model hosts are tunnelled unopened, so a subscription's traffic is never read or changed. A secret the person granted is put in by the gateway (garam#2993).
6. **MCP servers are given the same way everywhere**, on the desktop and on a cluster.
7. **A cluster is different on purpose**: an organization's bot runs with its engine inside a microVM, on an API key the gateway puts in (garam#2992, garam#2994).
8. **Built on Linux; macOS and Windows follow by garam ADR-0477 (garam#3008).** The engine there is the Linux one, on a login the person makes in that Linux: the keychain and a login of the PC's own engine are not read. A person's own WSL distribution is not a place garam sets up. A microVM on the desktop is for the release after (garam#3007).

## Built (Linux, garam#3005)

- **One profile per engine**, `hostworkspace.Profiles`: the login folder below the home, the configuration in it, and the sign-in and model hosts. Claude Code: `~/.claude`, with `settings.json`, `settings.local.json`, `CLAUDE.md`, `agents/`, `commands/`, `skills/`, `plugins/` and `hooks/` read-only, and `api.anthropic.com`, `claude.ai` and `platform.claude.com`. Codex: `~/.codex`, with `config.toml`, `*.config.toml`, `AGENTS.md`, `prompts/` and `skills/` read-only, and `api.openai.com`, `auth.openai.com` and `chatgpt.com`. opencode: its data folder `~/.local/share/opencode`, given to no bot, which has one of its own there ([ADR 0138](./0138-a-bot-is-given-no-engine-folder-of-the-persons-and-opencode-runs-on-a-model-key-alone.md)) (on the host `$XDG_DATA_HOME/opencode` where the person's environment names an absolute `XDG_DATA_HOME`, as opencode itself looks there, garam#3086), its configuration folder `~/.config/opencode` not bound, and `opencode.ai` and `models.dev`. Antigravity: nothing bound. Sources: the Claude Code settings documentation (code.claude.com/docs/en/settings, "Settings files" and "Claude Code configuration directory"), the Codex configuration documentation (developers.openai.com/codex/config-reference, `CODEX_HOME`), and the opencode configuration and providers documentation (opencode.ai/docs/config, opencode.ai/docs/providers, `~/.local/share/opencode/auth.json`), as read on 2026-12-17; a host list beyond the three the decision names is checked at the engine version the package pins.
- **The login folder is bound read-write at the same path below the workspace's HOME** (`/workspace/.home`), with no variable pointing the engine elsewhere: Claude Code reads its global configuration from the HOME, beside the folder, so that file is the Bot's own and the person's `~/.claude.json` is never bound. A further Claude account's folder (ADR 0077) is bound at the same path in the default's place.
- **A configuration entry that exists is bound read-only over itself; one that does not is a read-only empty file or folder**, so it cannot be made. bubblewrap makes the empty entry's mount point in the person's folder while the workspace runs; the provider removes each that is still empty once it ends, and at the next start one a killed provider left. A pattern (`*.config.toml`) protects what matches when the workspace starts. A configuration entry that is a link is refused, since the folder is writable and a bind would follow it.
- **The work folder is the Bot's repository** (`/workspace/repo`, ADR 0059): its configuration entries that exist when the workspace starts are bound read-only. Git's own are there at every start, since the provider makes the repository before the sandbox runs (`readyWork`): its configuration, its hooks and the file that says it shares neither with another repository. What a run without the sandbox left in them is moved beside the repository, and only its remotes, the branches that follow them, the committer's name and the objects' format are kept. It covers this repository's `config`, `hooks` and `commondir` alone: another repository the Bot makes in the work folder, a submodule among them, and `alternates` are outside it. The Bot is told that these settings stay (`bot/internal/agenthome`). An engine's missing entry is not made empty there, so a checkout of the Bot's own files is not changed by empty entries. The rest of `/workspace`, the Bot's own files, is not a work folder.
- **A bot's own configuration reaches Claude Code by its arguments, never through the login folder** (garam#3044): the home's config files (ADR 0059 decision 4) are written in a folder of the bot's own beside its settings file, `/workspace/.claude-adapter/home`; the home's `settings.json` is the base of the bot's settings file that `--settings` names, under the bot's permission rules and without the members that set the engine's environment or credential; its `skills/`, `agents/` and `commands/` are a plugin `--plugin-dir` loads for the run alone; and its `CLAUDE.md` is in the system prompt after the instructions.
- **The proxy lets an engine's hosts through on port 443 whatever the spec's egress rules**, to a public address that is not the host's own, as a CONNECT tunnel it never opens. A workspace on the person's login sends out through the proxy for that reason even with no rule.
- **The person's own service runs on their Claude login and their `claude` with no flag.** A PC's daemon whose socket is its account's alone (ADR 0100 decision 2) takes `~/.claude` as its login folder where no flag names a login folder or a folder of accounts, making it (mode 0700) where the person has not signed in yet, keeps the further accounts under its state folder so that it runs Claude Code's sign-in (ADR 0077), and takes its own uid as the login's where no flag names one. Where the system's paths hold no `claude`, a `claude-code` workspace sees the file the link `~/.local/bin/claude` names, read-only at its own path, and its adapter runs it; the link is followed at each start. A daemon that shares its socket takes neither by itself.
- The daemon's copies, imports and renewals of logins, its device sign-in of Codex and opencode, `garam-bot engine-login` and `--engine-login-dir` are removed, with ADR 0064, 0068, 0069 and 0089. Codex and opencode keep no further account: the accounts of ADR 0070 are Claude's alone (ADR 0077).

- **The engine's own shell sandbox does not run inside this sandbox**
  (checked on 2026-12-18 with Claude Code 2.1.348 and opencode v2.4.6,
  garam#3043). The guest helper's Landlock domain refuses the
  mount-namespace calls that bubblewrap makes, so a bubblewrap run
  inside the workspace stops at "Failed to make / slave: Operation not
  permitted", and the same run succeeds with Landlock off; Claude Code's
  Bash sandbox also needs `socat`, which this PC lacks, and refuses to
  start with `sandbox.failIfUnavailable` on. opencode has no sandbox
  option. The bot's settings therefore do not turn `sandbox.enabled` on,
  and the shell children of Claude Code and opencode can read the login
  folder: the "on this PC as it is" label shows it, as the status of the
  bot's isolation's `shell-reads-login` gap.
- **Codex's commands therefore run with no sandbox of its own, and it
  goes on asking.** With its own (codex-acp's default mode), every
  command failed at bubblewrap and ran only as an escalation. In a
  workspace whose serve stage was asked to confine itself
  (`guest.FencedVariable`, set there and unset elsewhere, also where
  Landlock applies in part or not at all, since bubblewrap is what
  holds), the adapter has Codex run under a
  permission profile that writes everywhere, with the approval policy
  `on-request` and the automatic reviewer that its default mode has, so
  it makes no sandbox and still reviews a dangerous command. Its full
  access mode was not taken: it never asks, and it turns web search
  live. Elsewhere, a container workspace among them, Codex is left as it
  is. Checked with `codex-acp` 2.13.0 and the Codex 0.172.0 it ships:
  other Bots' folders and the person's home are not there, `/usr` and
  the engine's configuration refuse a write, and no host but the allowed
  ones is reached. The shell writes the login folder, as the engine that
  shares its sandbox must. So an ordinary command reaches the allowed
  hosts with no escalation and can write the login folder that the
  account's Bots share. Where the Codex found beside `codex-acp` is
  missing, cannot be run or is older than 0.172.0, the adapter logs it
  and starts Codex with its own sandbox, as before.

- **MCP servers reach the engine as interface 7 names them, at a PC and at a cluster alike** (garam#3042): the bot's process gives the engine each tool of WS-1's answer in its order, which the daemon and the cluster's connector both answer in order of name (interface 7 release 0.13.0), and the server suite's `WS-1/tools are answered in order of name, at the tool proxy and at a socket alike` holds the two servers to one answer. Which tools a place holds available still differs by mode: the daemon serves controller-mode tools at sockets and has no tool proxy, so a Bot that declares a tool with a server waits there, and a cluster serves `secretRef` and `federated` tools at its tool proxy and holds a controller-mode tool unavailable until B6.

## Consequences

- The shell the engine starts shares the engine's sandbox, so a tricked bot can read the login files and the hosts of decision 5 are a way out for them. Where an engine can put its shell children behind a further read denial, garam configures it; where it cannot, the bot's screen shows the "on this PC as it is" label of ADR 0077 decision 6.
- The daemon has to run as the person to see their login folder (ADR 0100).
- A refresh the engine writes lands in the person's own login, as it does when they run the engine themselves.

## Rejected

- **The engine outside, its built-in tools off and a workspace MCP server in their place.** It is a different agent from the one the person uses, and one switch an engine drops opens the PC.
- **A tmpfs over the login folder with each entry bound back.** It makes nothing on the host, but a file the engine makes at the top of the folder, such as the lock Claude Code takes while it renews its login, would land in the tmpfs, so the person's own run and the Bot's would no longer see each other's lock and could renew the same login at once.
- **Seatbelt on macOS and AppContainer on Windows.** Measured on 2026-12-28 (garam ADR-0477): Seatbelt holds no bot's memory or CPU as a whole, and git does not start in an AppContainer.
- **mvmd as the wrapper of the desktop sandbox.** What to open is each engine's and the adapters know it; with no microVM on the desktop in the first release most of its Sandbox API would be unsupported there. The workspace provider interface (ADR 0034) already gives the daemon one API over both.

## Signs the decision was wrong

- An engine cannot renew its login with its settings files mounted read-only beside it.
- Engines move their login out of a folder, into a keyring or a service the sandbox does not show.
