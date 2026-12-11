# ADR 0061: A Bot's tool calls reach the daemon's owner client over interface 12, which serves the tools a Bot declares in garam mode

> Status: accepted
> Date: 2026-12-11

## Context

garam's desktop hub is to give the Bots of a PC tools of its own, such as reading and sending mail, and is the one tool server such a Bot declares (garam ADR-0219 decision 8). The hub reaches the daemon only as a client of interface 12's Unix socket, and that ADR rejects a hub tool server over `https` on loopback: interface 1 admits neither `localhost` nor an address for a tool's `server`. The daemon links no tool proxy, so a Bot that declares a tool waits for a gateway, and a PC workspace has no network unless its owner opts in (ADR 0055).

The hub decides each call with its permission check, `Check` with the action `tool.call`, whose principal is the Bot and whose context is the task the call belongs to. So the call has to name both, from what the daemon knows rather than from what the harness says. A call must also never stay open without bound: a closed app answers nothing.

The alternatives weighed are listed under each decision they lost to.

## Decision

1. **A tool the client serves is a `tools` entry in interface 1's `garam` mode,** one with neither `server` nor a credential. At a cluster that mode is a tool garam issues the token of; at the daemon's place, garam's side is the client that serves it. Interface 1 is unchanged. An entry with a `server` still needs interface 8 at the place, which the daemon does not serve. Rejected: a new interface 1 field naming the client, which every reader of interface 1 would have to learn for a meaning `garam` mode already carries.
2. **The client tells the daemon which tools it offers, for each Bot and each such entry,** as MCP tool definitions: a name, a description and an input schema (TOOLS-1 to TOOLS-5). The daemon keeps the list across its restarts, so a Bot started before the client connects is told of its tools, and drops it with the Bot or the entry. The harness is told of exactly that list, and of none where no list was given.
3. **The daemon's tool proxy speaks MCP to the harness, and only a call crosses the socket.** For a client's tool, `bot/pkg/toolproxy` answers MCP itself: it answers `initialize` and `tools/list`, and turns each `tools/call` into a call it holds for the client. The client takes calls by a long poll and answers each one once (CALL-1 to CALL-10), and the daemon gives the answer to the harness as MCP's `CallToolResult`. A call is delivered to one poll at most once, and never again: a tool may act on the world. Rejected: carrying MCP's HTTP requests whole over the socket, which would make the client an MCP server behind a relay, with sessions and streams the daemon could neither bound nor tie to a task; and the daemon calling the client, which ADR 0053 and garam ADR-0219 rule out, the client always being the caller.
4. **Each call names its Bot and its task, from the daemon's own knowledge.** `bot` is the Bot whose tool token the harness's request carried, a token the daemon issued for that Bot, and never a value the harness sends. `task` is the identifier of the message the Bot's current task handles, MSG-1's `id` for a message given over interface 12, as the Bot's host reports it: interface 9's task report gains that identifier in an additive release, and the daemon drops it when the host reports the task ended (TASK-1), so a task that ended is never named again. A call made while the Bot has no task in hand, before its first or after one ended, is not delivered. The daemon decides no permission; the client decides on `bot`, `task`, the tool and its arguments, and the arguments are the Bot's own text, untrusted. Rejected: a tool token issued for each task, since tokens are a session's and renewed every 40 minutes (interface 7's TOK-2), and the workspace's token files would be rewritten at each task.
5. **Every call is bounded.** A call no poll takes within 5 seconds ends with a tool error, `no_client`, so a closed app fails a call at once rather than at its deadline. A taken call not answered within 2 minutes of its arrival ends with `timed_out`. A Bot holds at most 16 open calls, and one past that ends with `too_many_calls`. A call's arguments and its answer are each at most 1 MiB. A restart of the daemon or the Bot's deletion ends every open call. A tool error is a `CallToolResult` with `isError` and one text naming the reason, so the harness's model reads it and the task goes on.
6. **The tool routes are the place owner's alone,** as a login is (T-5). An answer acts as the Bot's tool server and a call carries the Bot's work, so a controller's connector or another admitted person neither serves tools nor reads calls. The hub runs as the owner.
7. **The harness reaches its client's tools with no network.** The daemon serves the tool surface of its client's tools on a Unix socket it binds into each workspace it makes. Interface 2 gains, in an additive release, a session tool that names a socket in the workspace rather than a URL the workspace reaches; the adapter listens on the workspace's own loopback, which a workspace without network still has, and passes each request to that socket. The workspace learns of that socket, and the tool token it carries, as it learns of any tool: interface 7 gains, in an additive release, a `garam` tool in WS-1's `tools`, which until then leaves it out until the broker's B6, answered with a `socket` in the workspace in place of a `url` and with no `trust`, and TOK-1 issues its token as it does any other's. Interface 8 gains, in an additive release, the `garam` mode at the daemon's place, which it answers 422 `unsupported` until then (ISS-2, DECL-2): its issuer issues the token, and its proxy serves the tool as decision 3 says rather than calling a server. Rejected: a workspace network to reach the daemon over TCP, which ADR 0055 keeps opt-in and filtered.

Interface 12 release 0.6.0 carries decisions 2 to 6 (TOOLS-1 to TOOLS-5, CALL-1 to CALL-10). Decision 4's interface 9 release, decision 7's interface 2, 7 and 8 releases, and the daemon's own serving, follow it.

## Consequences

- A Bot of a PC uses the hub's tools without a network, a certificate or an `https` server on the PC, and the hub needs no MCP server: it answers JSON calls on the socket it already holds.
- The hub decides every call with the Bot and the task in hand, and the daemon trusts it for nothing more than its answers.
- The client keeps a poll waiting while it serves. A gap of more than 5 seconds between its polls fails the calls made in it.
- A call is delivered at most once: an answer to a poll that the client never read leaves the call to end at its deadline, and the harness reads `timed_out`.
- A change of a tool list reaches a harness when it lists its tools again, which a harness does when its session opens.
- A tool takes 2 minutes at most, and streams no progress.
- A tool whose answer needs the owner's approval is answered at once, refused or pending, rather than held for the person.
- The bind of a Unix socket into a workspace needs a provider whose workspaces share the daemon's kernel; a provider running workspaces in a virtual machine does not.

## Signs the decision was wrong

- A hub tool needs more than 2 minutes, or progress while it runs, and a second path beside the call is built for it.
- Calls fail with `no_client` while the hub runs, because a client cannot keep a poll waiting.
- Someone other than the place owner needs to serve a Bot's tools, a controller's connector among them.
- A harness needs its tool list to change during a session.
