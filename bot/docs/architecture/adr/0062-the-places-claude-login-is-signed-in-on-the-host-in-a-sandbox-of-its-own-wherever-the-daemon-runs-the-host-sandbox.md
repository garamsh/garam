# ADR 0062: The place's Claude login is signed in on the host, in a sandbox of its own, wherever the daemon runs the host sandbox

> Status: accepted; replaces, wherever the daemon runs the host sandbox, ADR 0058's container runs (decision 2), the store's owner uid 65532 (decision 1) and the login runs' network (decision 8)
> Date: 2026-12-11

## Context

- ADR 0058 signs the place's login in by running `claude setup-token` and a verification call (`claude -p`) in containers of the harness's image, and writes the token owned by that image's uid, `65532`, mode 0600. It rejected the daemon's own account running the login on the host, because that put a harness outside a container (garam#2207).
- garam ADR-0220 makes the host sandbox (`pkg/hostworkspace`, bubblewrap with Landlock) the PC's default place for a Bot's work, with no image, and binds the login store read-only into it (its decision 6). A host sandbox workspace runs as the daemon's own account, so a token owned by uid 65532, mode 0600, is unreadable there, and a place with no container engine has nowhere to run ADR 0058's sign-in at all.
- ADR-0220 decision 4 allows host execution without a sandbox only in an explicit developer mode.
- `claude setup-token` reads its code from a terminal in raw mode (ADR 0058 decision 2), so a sign-in needs a terminal of its own, which interface 3's `Exec` does not give.

## Decision

1. **Wherever the daemon runs the host sandbox, it signs the login in on the host.** `garam-bot daemon` with `--user-login-dir` at a PC, unless `--no-host-sandbox` is given, runs the store's check, the sign-in, the verification and the token's write on the host as its own account, with the host's own `claude`: the program `--login-claude` names, or `claude` on the daemon's `PATH`, found again at each run. This holds with the container provider linked beside it, and then no container workspace mounts the store: a container's harness runs as the image's uid, which cannot read a token owned by the daemon's account. With `--no-host-sandbox` it keeps ADR 0058's container runs, and the container workspaces get the store. Which bots read the login, by configuration:
   - the host sandbox alone (the default): every `claude-code` Bot, all of whose workspaces are the host sandbox's;
   - the host sandbox and the container provider: the Bots whose class names `host-sandbox`; a Bot whose class names `container` gets no login;
   - `--no-host-sandbox` and the container provider: the Bots in containers, as ADR 0058 decides.
2. **Each run is a sandbox of the host sandbox's own** (`hostworkspace.Sandbox`), built as a workspace's is: a network namespace with nothing but loopback, its own user, mount, PID, IPC and UTS namespaces with every capability dropped, an environment built from nothing, the host's system paths read-only, a private `/tmp` that is its `HOME` and `CLAUDE_CONFIG_DIR`, the folders the `claude` program is found and installed in read-only, and the store; nothing else of the host. The store is read-only for the check and the verification and writable for the write alone, and Landlock lets a run write under `/tmp` and a writable store alone. The harness runs with `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1`.
3. **The sign-in and the verification reach Anthropic alone.** They send out only through the sandbox's proxy on the host, which allows port 443 of `anthropic.com`, `claude.com` and `claude.ai` and their subdomains, at a public address that is not the host's, and refuses any other name before it resolves it. The check and the write have no network.
4. **The token is the daemon's account's.** The write is the same as ADR 0058's: mode 0600, under a temporary name renamed into place, only after the verification succeeds. It is owned by the daemon's account, which every host sandbox workspace runs as, so each reads it at `/claude-login`.
5. **The sign-in's terminal is a pseudo-terminal the daemon opens,** 1000 columns by 50 rows, as ADR 0058's container terminal is.
6. **Everything else is ADR 0058's, in the same code.** The address, the one whole token of the harness's shape, the verdicts, the lock, the cancel and LOGIN-7's guarantee that no log, `message` or watch carries the token or any of the harness's output but the address: `internal/daemon/loginrun` keeps one implementation of them, and only how a run is made differs. A run whose sandbox bubblewrap cannot build logs bubblewrap's own line, and nothing the harness printed.

Rejected:

- **The host's `claude` run unconfined as the daemon's account.** Every file that account reaches would be open to the run; ADR-0220 decision 4 allows that only in developer mode.
- **A workspace of the host sandbox provider for the login, through interface 3.** `Exec` answers a command's output whole, with no terminal, and `claude setup-token` needs one.
- **ADR 0058's container runs, with the token handed to the daemon's account.** They need the engine and the image the host path is there to do without.
- **The public network for the sign-in and the verification,** as ADR 0055 gives a container's. The runs need Anthropic alone, and a list of its names is narrower than every public address.
- **A list of Anthropic's addresses.** It would have to follow every address the hosts move to, and the proxy resolves names itself, so a name is the rule that still holds when an address moves.

## Consequences

- A PC with no container engine signs in from the app as a PC with one does; the operator installs `claude` where the daemon's account reads it, outside the home folders the package's unit hides (`ProtectHome=yes`), or names it with `--login-claude`.
- The store must be the daemon's account's to write. One signed in through containers holds a token owned by uid 65532, which the host runs cannot read: the check fails until the owner removes it or gives it to the daemon's account.
- A login run on the host needs what the host sandbox needs: bubblewrap, unprivileged user namespaces and Linux.
- A `claude` that npm installed runs with the `node` found beside it or under the system paths; one elsewhere is not in the sandbox, and the run fails.
- The proxy's list is a guess at the hosts `claude setup-token` and `claude -p` reach, made from the address 2.1.329 prints and its redirect; no live sign-in has run through it.
- A place that runs Bots in both the host sandbox and containers gives the login to the host sandbox's alone. One store has one owner, and making it readable by both would need a group the daemon's account and the image's uid share, which the engine's uid mapping varies; this ADR picks the default's Bots.
- The decision rests on the daemon's flags alone, not on whether this host can build the sandbox, so a host without bubblewrap keeps the same rule and its sign-in fails with bubblewrap's own line.

## Signs the decision was wrong

- A sign-in or a verification on the host fails because the harness reaches a host the list does not name.
- Owners install `claude` where the daemon's account cannot read it, so the host path fails more often than it works.
- A place that runs Bots in both a container and the host sandbox is common, and the container's Bots go without the login.
