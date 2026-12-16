# ADR 0092: A PC's daemon binds a model key for mvmd's LLM gateway with a placeholder it draws for each Machine, and hands the Bot's engine the gateway and that placeholder

> Status: accepted; its binding for a Machine superseded by [ADR 0095](./0095-an-organizations-cluster-reaches-mvmd-through-one-agent-sandbox-provider-and-the-machine-resource-and-its-paths-go.md), whose removal of the Machine paths is still to land
> Date: 2026-12-14

Decided for garamsh/garam#2796, the daemon's part, on the decision on garamsh/garam#2715 (2026-12-12 11:04 and 11:12) and mvmd ADR 0111, with garam ADR-0314.

## Context

- mvmd's egress gateway has a second listener, the LLM gateway, on port 8090 at a Machine's gateway address (mvmd ADR 0111, garamsh/mvmd#1029). A secret of the provider `llm` is a model API's key; a Machine that binds it sends `/llm/<secret>/<path>` with the binding's placeholder as its key, and the gateway puts the key in for a model the secret allows, within its limits. The placeholder is the caller's to draw, at random for each Machine (item 4), and the model API's host must be on the Machine's `gatewayHosts` (item 3).
- The desktop hub keeps each model key given to a Bot as such a secret of garam's caller (garam ADR-0314) and hands the daemon the Bots' bindings with the link (ADR 0086, LINK-1 to LINK-5). A binding there names a placeholder the hub chose for an HTTP secret.
- At a PC each harness reaches its model by the owner's login: interface 7's acquire names no model and its session tokens no model token (release 0.7.0), and the host child gives the adapter `model.userLogin`. A claude-code adapter passes no environment of its own to its harness (interface 2's MODEL-1): the model's URL and token reach it only as the session's `model.baseUrl` and token file.
- The gateway's address is the Machine's default IPv4 gateway, its host's machine gateway address (mvmd ADR 0081), which hostd also writes as the guest's `NO_PROXY`. The Machine API answers neither, and no file the setup writes names it.

## Decision

1. **Interface 12 release 0.20.0 adds LINK-6.** A binding with `model`, `anthropic` or `openai`, binds an llm secret: it names no placeholder and one host, and a Bot has at most one of each model API. Another shape is 400 `invalid_request`. A client hands one only to a daemon of 0.20.0 or later, since an earlier one refuses a binding with no placeholder.
2. **The daemon draws the placeholder for each workspace it makes.** `MvmdLink.BindingsOf` gives such a binding 130 random bits (`crypto/rand.Text`) at every acquire, and its host is added to the workspace's gateway hosts as any binding's is. A Machine's bindings are fixed when it is made (LINK-4), so an acquire of a workspace that exists keeps the one it was made with, and the daemon keeps no placeholder of its own: it reads it from the workspace's spec, which the Machine API answers, so a restart of the daemon loses nothing.
3. **The daemon names the model at the gateway.** Where the Bot's harness speaks the binding's model API (`claude-code` speaks `anthropic`, `codex` speaks `openai`) and its running workspace binds the secret, interface 7's acquire and read name the model at `http://<gateway>:8090/llm/<secret>/`, and its session tokens answer the workspace's placeholder as the model token, for an hour at a time. `<gateway>` is the default gateway of the workspace's routes, read through interface 3's `ReadFile` at `/proc/1/net/route`, a path with no link, as the Machine API's read follows none. A running workspace whose routes the daemon cannot read is answered `waiting_for_gateway`, so the harness does not start on the owner's login while its workspace binds a key.
4. **Interface 7 release 0.9.0: a model at a PC.** WS-1 names a model only where TOK-1 answers its token, and a client that reaches its model by the owner's login uses the model WS-1 names where it names one. The host child (`internal/bot`) then writes the model token and gives the adapter the model's URL and token file in place of `userLogin`. The reference names no model to a bot under `--user-login`.

## Consequences

- The key never enters the Machine or the daemon: the daemon holds the secret's name and the placeholder, which the gateway takes only from the Machine it was drawn for.
- A workspace made before a model key was given binds none of it, and its Bot runs on the owner's login until the workspace is next made, as LINK-4 has it for any grant.
- A harness other than claude-code and codex binds the key and reaches nothing through it.
- The check on a PC with KVM is the PR's verify-on-pc: the route file read, the base URL and a model request through the gateway.

## Rejected

- **The hub draws the placeholder.** It would be one per Bot, not per Machine (mvmd ADR 0111 item 4), and would cross the daemon's socket for no gain.
- **The adapter builds the URL from its own `NO_PROXY`.** It needs a change to interface 2 and every adapter image, where the daemon can read the address itself. garam ADR-0312 takes this route for the default cluster, whose manager cannot read the machine; once that runtime exists, a PC could use it too and drop the daemon's read.
- **The guest's environment through an exec.** The Machine API's exec runs a command with only the environment its request names, so it does not see `NO_PROXY`.

## Signs the decision was wrong

The Machine API comes to answer a Machine's gateway address, or a Machine's default route stops being its gateway address; then the daemon reads the address from the Machine API.
