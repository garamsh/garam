# ADR 0081: A Bot declares whether it reaches its model with a subscription login or an API key

> Status: accepted; amends ADR 0079 (its consequence on a Bot's auth kind) and ADR 0058 decision 6; ADR 0097 decision 4: an organization's Bot is made with `auth: apiKey` by default, and the key is put in by the egress gateway
> Date: 2026-12-13

Decided for garamsh/garam#2755, which ADR 0079 left open on 2026-12-12.

## Context

- A Bot's auth kind (interface 12 OBJ-9) was the place's: `subscription` where the place keeps a login for the Bot's harness, `apiKey` otherwise. ADR 0077 gives the four Anthropic hosts to a `claude-code` Machine whose Bot is `subscription` alone.
- Since ADR 0079 a container or mvmd Bot signs Claude Code in inside its own workspace. That needs no account in `spec.agent.accounts` and no login row of the place, so at a place with no Claude login of the PC the Bot is `apiKey`, its Machine gets no Anthropic hosts, and the sign-in inside it cannot reach Claude.
- The declaration said nothing of it, so nothing but the place's rows could decide it.
- ADR 0058 decision 6 reports `subscription` wherever the place cannot tell, so that a request the owner must approve is never delivered directly. ADR 0058 also holds that a cluster accepts no subscription login.

## Decision

1. **The declaration names it.** Declaration release 0.10.0 adds an optional `spec.agent.auth`, `subscription` or `apiKey` (AUTH-1). Absent, the place decides, from decision 6.
2. **The daemon reads it first.** `authKindLocked` answers `subscription` for a Bot that declares `subscription`, whether or not the place keeps a login for its harness; the Bot's Machine then gets the Anthropic hosts (ADR 0077) and the sign-in inside its workspace can reach Claude. Interface 12 release 0.17.0 states it in OBJ-9.
3. **A declared `apiKey` lowers nothing.** A Bot at a place that keeps the harness's login may use it, and a declaration is written by the party that makes the Bot, which need not be the place's owner. If `apiKey` could turn the report from `subscription` to `apiKey`, a Bot on the owner's subscription would be reported as one that takes requests directly, which ADR 0058 decision 6 forbids. So `apiKey` is what the Bot is meant to use, and the report stays the place's where it is not `subscription` by declaration.
4. **A cluster is unchanged.** A cluster accepts no subscription login (ADR 0058): its operator does not read `auth`, and a Bot there reaches the model gateway with an API key whatever it declares.
5. **No client writes it yet.** The desktop does not set `auth` on the Bots it makes: a Bot signed in inside its workspace is declared by whoever declares it, and the desktop's choice of what it writes is a later change if it is wanted (garamsh/garam#2755 asks for the field and its reading).

6. **At a place that keeps the harness's login, a model key the place lists decides.** The desktop lists the model keys it gave each Bot at the egress gateway (ADR 0096), and a Bot with one is given no login (ADR 0109), so the daemon knows what it runs on. It is `apiKey` where all of these hold, and `subscription` otherwise:
   - it does not declare `subscription`;
   - its workspace is of the provider whose logins and keys the place holds, and not of another such as the container one, where it signs in inside;
   - the list is read and has a usable key of the harness's model API for it. A list that cannot be read or has not come yet, and a key with no value or refused, say nothing;
   - its workspace was last asked for with that key. A Bot given a key goes on with its login until its workspace is asked for again, as when its host or the daemon starts again. The daemon keeps this in memory alone, so after it starts a Bot is `subscription` until its workspace is asked for. Its host asks as it starts, before any message, and the Bot is then `apiKey` where that workspace is made anew on the key. One whose task still runs in the workspace of its login goes on with it, and stays `subscription` until that task has ended and its workspace was asked for again.

   So a Bot on a login is never reported `apiKey`. The rule that a subscription's Bot does not work by itself rests on that. A place that keeps no login for the harness answers `apiKey` as before and asks nothing of the keys.

## Consequences

- A container or mvmd Bot that declares `subscription` is reported `subscription` at a place with no PC Claude login, and its Machine reaches Anthropic's hosts.
- A declaration written by someone other than the place's owner can give a `claude-code` Bot's Machine the four Anthropic hosts by declaring `subscription`. They are the set ADR 0077 already allows a subscription Bot, and `gatewayHostsOf` gives them to `claude-code` alone, so nothing widens beyond it.
- A manifest that carries `auth` is refused as an unknown field (SCH-3) by a reader of declaration release 0.9.0 or earlier, which is what the versioning rules give; a writer requires 0.10.0 first.
- A Bot that declares `subscription` for a harness that signs in nowhere is reported `subscription`, so its requests wait for approval. That is the safe error.
- ADR 0079's consequence that a signed-in workspace is not `subscription` at such a place no longer holds for a Bot that declares it.

## Rejected

- **An auth kind that follows a signed-in workspace.** The daemon would have to read the workspace's login state to report a Bot's kind, which ADR 0077 rules out: the daemon reads no login of a workspace.
- **A declared `apiKey` that wins over the place's login.** Rejected as decision 3 says.

## Signs the decision was wrong

Bots that declare `apiKey` at a place with a login are reported `subscription` often enough that their owners ask for the report to follow the declaration, or a declaration written by someone other than the owner names `subscription` to make requests wait.
