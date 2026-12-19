# ADR 0347: garam runs no model gateway at ai.garam.sh, and a hosted model waits for an ADR of its own

> Status: accepted
> Date: 2026-12-20

Drafted for #3139. The decision is cupa's of 2026-12-19, delegated by
sauce and recorded on #3139, choosing the option that retires
`ai.garam.sh`. It supersedes
[ADR-0126](./0126-agents-reach-models-through-an-ai-gateway-on-openrouter-routed-by-jev.md)
in full.

## Context

- **ADR-0126 still governs `ai.garam.sh`.** It decided a model gateway
  that garam runs at `ai.garam.sh`: keys, routing by
  `typesafe/jev-router`, records and billing. It was superseded in part
  by [ADR-0190](./0190-ai-gateway-is-an-interface-deployable-at-garam-or-in-the-organizations-own-environment-and-a-session-has-one-brain.md)
  and never built.
- **Bot ADR 0096 decision 1 says no program of garam's takes a model
  request.** A bot reaches its model at the egress gateway's LLM
  listener, and garam keeps the name of the route and the models it
  allows. The two records disagreed, and #3069 left that one question
  open in `ai-gateway.md`.
- **No path in the first release uses `ai.garam.sh`.** garam.sh offers
  no bot cluster ([ADR-0325](./0325-garam-sh-offers-no-bot-cluster-in-the-first-release-and-an-organization-runs-its-bots-on-a-cluster-it-registers-and-operates.md)).
  A desktop bot reaches its model by the PC's own login, and an
  organization's bot by the API key registered on its own cluster
  through sluice (sauce, 2026-12-16;
  [ADR-0341](./0341-an-organizations-model-routes-and-keys-are-registered-on-its-cluster-and-garam-knows-each-route-by-name-and-state-and-seals-no-key.md)).

## Decision

1. **garam does not run `ai.garam.sh`.** The endpoint, its keys, its
   routing, its records and its billing are retired. ADR-0126 is
   superseded in full, and nothing it decided stands.
2. **A bot's model access is as bot ADR 0096 decides it.** The egress
   gateway's LLM listener is the one path, and garam writes only the
   route's name.
3. **A hosted model is a later decision.** If garam comes to offer
   models of its own, a new ADR decides where it runs, whose key pays
   and what it records; this record binds none of that.

## Consequences

- `ai-gateway.md` describes model access alone and holds no
  `ai.garam.sh` decision.
- No document names `ai.garam.sh` as a place garam deploys. ADRs that
  named it keep their text, and their status lines say what retired
  it.
- A reader looking for where a bot's model key is held finds it at a
  cluster's own registration or on a PC, never at garam.

## Signs the decision was wrong

- An organization asks for models garam hosts, so that it need not
  register a key of its own.
- A plan prices model use, which needs garam to meter calls and so to
  take them.
- Several organizations register the same provider and ask garam to
  route among them.

## Options considered

- **Defer `ai.garam.sh` to a later release and keep ADR-0126.** It
  leaves a record that contradicts bot ADR 0096 for as long as the
  later release is open, and a reader cannot tell which holds.
- **Build `ai.garam.sh` in the first release.** It needs a new ADR
  reversing bot ADR 0096 decision 1 and reopens #1655's
  implementation, for a path no first-release bot takes.
