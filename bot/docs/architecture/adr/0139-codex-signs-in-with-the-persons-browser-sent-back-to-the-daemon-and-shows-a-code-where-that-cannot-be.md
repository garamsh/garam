# ADR 0139: Codex signs in with the person's browser sent back to the daemon, and shows a code where that cannot be

> Status: accepted
> Date: 2026-12-27

It changes ADR 0109 decision 15 for Codex.

## Context

- Codex's device sign-in has the person type a code at its page, and its provider offers it only where the person or their organization has turned it on.
- `codex login` without it prints a page that sends the browser back to `http://127.0.0.1:1455/auth/callback`, where the engine listens. Seen with codex 0.172.0 and 0.179.0.
- The engine signs in inside a sandbox with a network of its own (ADR 0109), so the person's browser does not reach that port.

## Decision

1. **Where the person's browser is on the daemon's computer, Codex signs in with it** (`method: browser` of a session start, `LOGIN-14`). A client says so; a daemon assumes nothing of the sort.
2. **The daemon listens at `127.0.0.1:1455` while that sign-in runs, and on no other address.** It is closed once the engine ends, whether it signed in, was cancelled or ran out of time.
3. **It passes on one call:** a `GET` of `/auth/callback` under `Host: 127.0.0.1:1455`. Everything else is answered 404. It reads nothing of the query and logs no request: the engine checks the `state`, and the query holds the sign-in's code.
4. **The sandbox is opened by one inherited socket, not by its network.** The daemon makes a unix socket in the command's own folder, the sandbox's helper accepts on it and joins each connection to the engine's port on the sandbox's loopback. The sandbox keeps its own network namespace, and its way out stays the egress proxy.
5. **The callback is taken only from the user who started the sign-in.** Before it passes a call on, the daemon reads the uid of the calling socket from `/proc/net/tcp` and compares it with the uid of the request that started the sign-in, as its socket named it. Another uid is refused, and so is a socket it does not find there.
6. **The engine's redirect to its result page is followed by the daemon,** since its address carries tokens. The browser is answered the page and never that address. A redirect to anywhere else is not followed or passed on.
7. **It is the device sign-in instead** where the daemon cannot listen at the port, the engine ends before it shows an address, or its page is not one of `auth.openai.com` that returns to the daemon's address. The client offers it too, for a browser that did not open or did not come back.

## Consequences

- A person signs in without typing a code, on a free account too.
- Another program of the person's that holds the port, such as the person's own `codex login`, leaves the place with the device sign-in.
- While a sign-in runs, a program of the same user can call the port. A call without the sign-in's `state` is refused by the engine.
- A browser that runs as another user than the client, or that reaches the port over IPv6, is refused; the person signs in with the code.
- The engine's result page reads its query from the address bar, which holds the callback's and not the redirect's. It says that the person is signed in; where codex would have sent an API organization on to finish its setup, it does not.
- A daemon on another computer than the browser is signed in with the code, as before.
