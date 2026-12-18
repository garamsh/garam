# ADR 0324: A personal secret is kept only in its PC's keychain and reaches a bot only as a stand-in, and the desktop reads an organization's API keys by name alone

> Status: accepted; decision 5's `listModelKeys` replaced by `listModelRoutes` by [ADR-0341](./0341-an-organizations-model-routes-and-keys-are-registered-on-its-cluster-and-garam-knows-each-route-by-name-and-state-and-seals-no-key.md)
> Date: 2026-12-18

Drafted for #2990, under board #2343 row 19, after
[ADR-0323](./0323-a-personal-bot-runs-only-on-its-owners-pc-and-servers-and-clusters-hold-an-organizations-things-alone.md)
put a personal bot on its owner's PC alone and
[ADR-0325](./0325-garam-sh-offers-no-bot-cluster-in-the-first-release-and-an-organization-runs-its-bots-on-a-cluster-it-registers-and-operates.md)
put an organization's bots on a cluster it registers. 0324 was kept for
this by the issue.

## Context

[ADR-0227](./0227-a-desktop-secret-is-a-keyring-value-with-its-sites-and-a-bot-sends-with-it-through-the-hub-or-is-given-it-as-an-unprotected-environment-variable.md)
gave the desktop two routes for a secret: the hub sends with it, or the
bot is given it as an environment variable, listed as not protected
(decision 5). Since then the PC runs its own egress gateway (garam-bot
ADR 0096 decision 5), which swaps a stand-in for the value as a request
leaves the bot, and a personal bot runs only on its owner's PC. The
variable is now the one route by which a value reaches a bot's code,
and the reason a reserved-name list (garam-bot ADR 0087) and a
`refused` use exist at all. An organization's API keys belong to the
cluster it registered, where its bots run; the desktop has no reason to
hold or pass one.

## Decision

1. **A personal secret's value is kept in its PC's OS keychain alone.**
   `hub.db` keeps its name, kind and sites; the Secret Service keyring
   keeps the value; no server, cluster or file gets it. This restates
   ADR-0227 decision 1 for every route that remains.
2. **No route gives a bot the value.** The environment-variable route
   of ADR-0227 decision 5 is removed: `SecretService.Give` takes a bot
   and no variable, the hub keeps no variable (migration 0055 drops
   `secret_variables`), and a message to a bot's daemon carries no
   environment. A daemon of interface 12 still has the field; the
   desktop leaves it empty. With no variable there is no reserved name
   to refuse and no `refused` use.
3. **A bot holds a stand-in, and the PC's egress gateway swaps it.** A
   model key or an HTTP secret given to a bot is set on the gateway's
   table, its value sealed to the gateway's key on its local control
   socket alone (#2993); the bot sends `secret.StandIn` in its place,
   to the secret's sites only. `list_secrets` names each HTTP secret
   given to the calling bot with that bot's stand-in, so the bot can
   write it where its request needs it. `send_with_secret` through the
   hub stays.
4. **A secret of another kind reaches no bot.** It is neither an HTTP
   value nor a model key, so neither the gateway nor the hub can put it
   in a request. The desktop refuses to add or give one and the hub
   refuses to send with one, as `secret.no_route`; one kept from before
   stays listed, with what to do instead, and can be removed. The
   business choice is asked on #2990 (`needs-sauce`).
5. **The desktop reads an organization's API keys by name alone.** The
   Secrets screen lists, under each organization the owner is in, its
   keys' names, providers, clusters and allowed models from
   `listModelKeys`, read-only. No desktop route takes, seals or sends a
   key's value, and a test fails if one is added. Removing the
   platform's own route that stores a value, and ADR-0307's sealing, is
   #2715's ADR.
6. **A declaration names a secret by reference alone.** What the
   desktop writes for a bot names a secret as `name/key` and a tool's
   `secretRef`, never a value (SEC-1,
   [ADR-0036](./0036-a-secret-in-garam-is-a-reference-not-a-value.md)),
   and a test holds it.

Rejected:

- **Keep the variable as an opt-in, marked unprotected.** It is the one
  route by which a tricked bot can send the value anywhere, and a
  personal bot now always has the gateway beside it.
- **Give a secret of another kind as a file in the bot's workspace.**
  It is the same exposure as the variable by another name.
- **Let the desktop pass an organization's key to its cluster.** The
  organization registers its keys on its own cluster; a value passing
  through a member's PC is a value one more machine can leak.

## Consequences

- ADR-0227 decision 5 is superseded; its other decisions stand.
  garam-bot ADR 0066's environment and ADR 0087's reserved names no
  longer concern the desktop.
- A bot whose code read a secret from a variable must send through the
  gateway with its stand-in, or through the hub.
- The desktop's responsibility is in
  [desktop-hub.md](../desktop-hub.md).
