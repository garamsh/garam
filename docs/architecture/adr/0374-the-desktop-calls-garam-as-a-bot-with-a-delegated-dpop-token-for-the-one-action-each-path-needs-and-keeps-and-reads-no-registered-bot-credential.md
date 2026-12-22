# ADR 0374: The desktop calls garam as a bot with a delegated DPoP token for the one action each path needs, and keeps and reads no registered-bot credential

> Status: accepted
> Date: 2026-12-22

Drafted for the desktop's stop of the old bot credential (D3) of the bot
identity standard. [ADR-0372](./0372-the-desktops-token-broker-exchanges-the-sessions-key-signed-bot-assertion-for-the-services-it-is-given-and-binds-them-to-every-bot-of-the-pc-the-personal-ones-included.md)
decided that the broker exchanges the session's key-signed bot assertion
for the services it is given. This record decides the calls the desktop's
core makes itself. It follows garam-server ADR-0362 (the exchange and its
tokens), ADR-0372 (the bot's assertion) and ADR-0374 (the action each
route asks for); the routes are the ones of `api/openapi.yaml`.

## Context

- **The core called garam as a registered bot with `garam_rbt_`.** garam
  issued the credential once after acceptance, the desktop kept it in the
  keyring under `registered-bot/<id>`, and the board, the Cowork, the
  mail carrier, the access trace, the presence and the connection token
  each carried it as a bearer.
- **That credential is a secret of its own** beside the session's key,
  and it did not bind a token to a device or name the action it was for.
- **The session already exchanges for a bot.** `Session.ExchangeForBot`
  answers a DPoP-bound token for one bot, one audience and a scope of
  actions, ten minutes at most.

## Decision

1. **Every call the core makes as a registered bot carries a delegated
   token.** The board, the Cowork, the mail carrier, the access trace,
   the presence and the connection token each send `Authorization: DPoP`
   with the token and a `DPoP` proof signed per request (`htm`, `htu`,
   `jti`, `iat` and `ath`). The audience is garam's issuer identifier,
   which is the session's API base. A bot is the registration's GRN
   (`org`, `bot`, the registration's slug).
2. **The token and the proof key are held in memory, one per bot and
   scope, and fetched again before they lapse.** One P-256 proof key is
   made for each bot at its first call and never stored. A token is
   renewed when it lapses within thirty seconds, and dropped when garam
   answers 401 so that the next call exchanges again. Calls of one bot
   and scope share one exchange. Signing out, disconnecting the device
   and signing in drop every key and token, and an exchange that was in
   flight when one of them happened is not kept, so a token of one
   person is never used for the next. The exchange is `lib/session`'s
   (`BotAPI`); an answer that is not DPoP is refused.
3. **Each path asks for the action it needs and no other**
   (garam-server ADR-0374 decision 8):

   | Path | Action |
   |---|---|
   | mail, take, reply, chat, presence, the access record | `iam:message.send` |
   | Cowork read, memory read | `iam:document.read` |
   | Cowork change and create, memory remember, change and forget | `iam:document.write` |
   | products and the board | `iam:product.read` |
   | adding, changing, handing on and finishing items | `iam:product.work` |
   | placing and reading orders | `iam:product.order` |
   | the connection token | `iam:bot.secret-use` |

   A token for one action is no token for another: a call of the board's
   read never carries the action to work an item.
   Work on an item asks for `iam:product.work` alone. garam holds the
   token to the action of the route, and a route on an item the bot is
   no party of asks for `iam:product.manage` as well, which an
   organization's policy may give the bot. Only where garam answers 403
   with the reason `insufficient_scope` is the call made again, once,
   with a token for both actions, which is kept for the next such call;
   any other refusal is not made again with a wider token.
4. **The desktop keeps, reads and writes no registered-bot credential.**
   `Acting.Token`, `Credentialed`, `registeredbot.Platform.Issue`, the
   keyring writes and the `has_credential` column of `registered_bots`
   go (migration 0059). At every start the core deletes the keyring entry
   `registered-bot/<id>` of each registration it holds, which an earlier
   release may have written; a delete that fails is tried again at the
   next start.
5. **A bot made on acceptance is contained before its registration is
   active.** The credential's issue was the step that waited for the
   bot to be contained. The bot is kept at once, with a registration
   that is not active, and then contained; only then is the
   registration active. A bot kept and not yet contained is an
   organization's and none of the owner's personal bots, opens nothing,
   is carried no mail and acts as nothing, and a stop between the two
   steps, or a containment that fails, is finished by the next sync
   without making a second bot. A bot that could not be kept is removed.
6. **The connection token's answer names its kind and its User-Agent
   comment.** The broker passes both to the gateway as garam answered
   them: the kind as the response's `token_type` and the comment as its
   `user_agent_comment`.
7. **The broker's service path is unchanged.** The gateway's key still
   signs the services' exchanges (ADR-0372).

## Consequences

- A registered bot's credential at garam is no longer used by the
  desktop. Removing it at garam is a later change (S8), and until then
  garam still holds it.
- A call as a bot costs an exchange for each bot and scope at its first
  use and at each renewal, and none while the token lives.
- The screens no longer show whether a registration's key is collected:
  there is none.
- A PC with no keyring loses nothing it relied on: nothing is kept.
