# ADR 0099: A desktop bot's engine runs unmodified on the PC's own login, with the whole process in an OS sandbox

> Status: accepted; decided and not built (garam#3005 on Linux, garam#3008 on macOS)
> Date: 2026-12-16

Decided by sauce on 2026-12-16 for garam#2481. It narrows garam ADR-0220 (the host sandbox as the default place) to what the sandbox must hold, and replaces ADR 0064 when garam#3005 lands.

## Context

- A person's engine login belongs to the engine. ADR 0064 copies it into each workspace for Codex and opencode, and ADR 0077 forbids the same for Claude. Copies go stale, and a second holder of a subscription login is what the engines' terms object to.
- Two other shapes were weighed the same day: the engine outside with its built-in tools off and a workspace reached as a tool, and the engine in a microVM on the desktop. The first changes each engine and depends on switches the engines may drop; the second cannot use the PC's login.

## Decision

1. **The engine is the one installed for the person, unmodified, on the PC's own login.** garam copies, reads and renews no login.
2. **The whole engine process is in the OS sandbox, and every engine is wrapped the same way**: bubblewrap and Landlock on Linux, Seatbelt on macOS. garam wraps it itself, with `pkg/hostworkspace`. What differs by engine is one profile in code: its login folder, the paths in it that are not written, and the hosts it must reach.
3. **Writes go to the work folder and the engine's login folder alone.** Configuration an engine or a tool would run later is not written and cannot be created: the settings, instructions, skills, plugins and hooks in the login folder, and `.claude/`, `.mcp.json`, `.codex/`, `opencode.json`, `.opencode/`, `.agents/`, `.git/hooks/` and `.git/config` in the work folder. Otherwise the person's own next run there would execute it outside the sandbox.
4. **The rest of the home, agent sockets, D-Bus and the display are not visible.** Neither are another bot's gateway sockets, the gateway's control socket, or its key and state folders: every bot of a PC runs as the same user, so a socket's mode does not separate them. An engine whose login is in the OS keyring (Antigravity) uses an API key until its login is settled (garam#2635).
5. **Egress leaves through one gateway.** An engine's own sign-in and model hosts are tunnelled unopened, so a subscription's traffic is never read or changed. A secret the person granted is put in by the gateway (garam#2993).
6. **MCP servers are given the same way everywhere**, on the desktop and on a cluster.
7. **A cluster is different on purpose**: an organization's bot runs with its engine inside a microVM, on an API key the gateway puts in (garam#2992, garam#2994).
8. **The first release covers Linux, and macOS once a login in the keychain is shown to work inside Seatbelt on a Mac.** Native Windows is out, and WSL2 is not claimed until it is checked. A microVM on the desktop is for the release after (garam#3007).

## Consequences

- The shell the engine starts shares the engine's sandbox, so a tricked bot can read the login files and the hosts of decision 5 are a way out for them. Where an engine can put its shell children behind a further read denial, garam configures it; where it cannot, the bot's screen shows the "on this PC as it is" label of ADR 0077 decision 6.
- The daemon has to run as the person to see their login folder (ADR 0100).
- A refresh the engine writes lands in the person's own login, as it does when they run the engine themselves.

## Rejected

- **The engine outside, its built-in tools off and a workspace MCP server in their place.** It is a different agent from the one the person uses, and one switch an engine drops opens the PC.
- **mvmd as the wrapper of the desktop sandbox.** What to open is each engine's and the adapters know it; with no microVM on the desktop in the first release most of its Sandbox API would be unsupported there. The workspace provider interface (ADR 0034) already gives the daemon one API over both.

## Signs the decision was wrong

- An engine cannot renew its login with its settings files mounted read-only beside it.
- Engines move their login out of a folder, into a keyring or a service the sandbox does not show.
