# ADR 0373: A personal bot is declared to garam as it is made and deleted with it, its switch is garam's alone, and disconnecting a device empties its keychain

> Status: accepted;
> superseded in part by
> [ADR-0398](./0398-the-menu-holds-the-persons-own-space-above-the-chosen-organization-one-mark-shows-what-a-bot-is-doing-and-a-person-has-a-bot-of-their-own-do-a-task-of-theirs.md)
> (decision 1: a record is the PC's that declared it, and one of the
> same name on another PC is not deleted, not built) and by
> [ADR-0479](./0479-a-desktop-has-one-sign-out-which-leaves-no-login-on-the-pc-whether-or-not-garam-was-reached.md)
> (decision 5, and sign-out keeping the session where garam did not
> answer)
> Date: 2026-12-22

Drafted for the desktop's screens and automatic declaration of the bot
identity standard (D2). [ADR-0372](./0372-the-desktops-token-broker-exchanges-the-sessions-key-signed-bot-assertion-for-the-services-it-is-given-and-binds-them-to-every-bot-of-the-pc-the-personal-ones-included.md)
decided that a personal bot is held by its name in garam's list and that
each bind declares the bots garam holds none for. The routes this record
uses are `listPersonalBots`, `declarePersonalBot`, `deletePersonalBot`,
`switchOffPersonalBot` and `switchOnPersonalBot` in `api/openapi.yaml`,
and `logout` of the session (garam-server ADR-0362 decision 9, ADR-0370).

## Context

- **A bind is not when a bot is made.** A bot made after the last bind
  has no GRN until the next one, and a bot deleted keeps its record in
  garam, which garam would answer exchanges for.
- **garam answers no exchange for a bot that is switched off**, a
  bot garam holds none of, or a session that is revoked. The person
  needs to do each of the three from the PC.
- **`Logout` forgets the session only after garam answered.** A PC that
  cannot reach garam keeps the key and the tokens in the keychain.

## Decision

1. **A personal bot is declared as it is made, and never takes a record
   garam held before.** A bot made from the bot form or from the
   participants' service, and no registration's or cluster's, is declared
   to garam when it has been made. A record of its name that garam holds
   already belongs to a bot deleted before, and its GRN carries that
   bot's grants: the record is deleted first, and the declaration is made
   again, so garam picks a new ID. A name a local bot holds is refused at
   the create, as every Bot name of the place is (`place.ErrExists`), so
   a record in use is never deleted. One change of garam's records runs at
   a time, so two bots made at once are declared one after the other.
2. **A personal bot's record is deleted with it, and a deletion that
   fails is kept and retried.** When a personal bot has been deleted,
   whether at once or after its current task, its record is deleted in
   garam, so no exchange is answered for it again; a token issued before
   lives to its `exp`. Whether a bot is personal is read before it is
   deleted. A deletion that fails, or a PC signed out, puts the name on a
   list kept in a file beside the hub's database; the list is retried at
   the next start and the next sign-in. While a name is on it, no bot of
   that name is bound or declared, so a new bot is never bound to the old
   GRN. A record whose GRN another local bot holds is not deleted.
3. **Two records of one name are two bots, and neither is touched.**
   The PC holds a bot by its name (ADR-0372), so a name two records
   share names no one bot: a switch on it is refused, a delete on it
   deletes neither, and a bind leaves it out as ADR-0372 decides.
4. **The switch is garam's alone.** The PC keeps no record of whether a
   bot is on: the screen reads it from the list and sets it with
   `switchOffPersonalBot` and `switchOnPersonalBot`, which answer the bot
   as it now stands. A bot garam holds none for is declared before it is
   switched, so the switch is not lost. A registered bot's switch is its
   organization's, and the service refuses it, as it does a bot this PC
   does not run. A bot garam holds none for says so on the screen; so
   does a bot garam still holds after it was deleted, which the bots
   screen names.
5. **Disconnecting this device revokes the session and empties the
   keychain whether or not garam was reached.** The core asks garam to
   end the session as sign-out does, then forgets the tokens and the
   device key. Where garam was not reached, the device is cut off here
   all the same, the answer says so (`revoked` false), and the session
   lapses at garam by itself. The screen then asks the person to sign in
   again. The screen asks once before it disconnects, and the apps the
   gateway was bound for the bots are taken away with the keychain.

## Consequences

- A bot made while garam is unreachable has no GRN until a later bind
  or a switch declares it, and the bots screen says so.
- A bot deleted while garam is unreachable leaves its record in garam
  until the next start or sign-in; the bots screen says so, and a bot
  made under its name waits for that deletion to be declared.
- A person who disconnects a device without a route to garam leaves
  its session valid at garam until it lapses (90 days unused).
- Sign-out is unchanged: it keeps the session where garam did not
  answer, so the person can try again.

## Signs the decision was wrong

- Bots are made so often, or garam answers so slowly, that declaring
  as they are made holds the form up.
- People disconnect a device to cut it off at once and need garam's
  answer to know it is.
- Names of personal bots are not unique in garam, and decision 3's
  refusal is met by more than a bot or two.

## Options considered

- **Declare only at the bind.** What ADR-0372 did: a deleted bot's record
  stays until nothing removes it, and a new bot cannot be switched.
- **Let a new bot take the GRN garam holds for its name.** The old bot's
  grants would pass to a bot that is not it.
- **Keep the switch on the PC.** A second record that can disagree with
  garam's, which is the one that refuses the exchange.
- **Make disconnect fail where garam cannot be reached.** The device
  would keep a key that a person asked to remove.
