# ADR 0348: The desktop hands the bot daemon no engine login, and a desktop bot's engine runs on the PC's own login

> Status: accepted
> Date: 2026-12-20

Drafted for #2994. The decision is the one garam-bot ADR 0097 and ADR
0099 took on 2026-12-16 (sauce, #2994); this record states it in the
root's own numbering so that
[ADR-0306](./0306-the-desktop-reads-the-persons-own-codex-or-opencode-login-and-hands-it-to-garam-bots-engine-login-import-through-pkexec.md)
is superseded by an ADR of this domain and not by a record of `bot/`'s.
It supersedes ADR-0306 in full.

## Context

- **ADR-0306 still decided the import.** The first-run card read the
  person's Codex or opencode login and handed it on standard input to
  `pkexec garam-bot engine-login import`, so that the daemon kept a
  copy of the login.
- **That import was removed with its code.** garam#3045 and #3048 took
  out `engine-login` and the card's call to it, and garam-bot ADR 0097
  records that garam keeps, copies and puts in no subscription token.
  ADR-0306's status line named the two bot ADRs, which left the only
  root ADR whose supersession is a record of another domain's.
- **Rule 2 of the index** says a changed decision means a new ADR that
  supersedes the old one. A status line may change; a decision's
  replacement is a record of its own.

## Decision

1. **The desktop hands the daemon no engine login.** It reads none as
   the person for the daemon, runs no `pkexec` for one and keeps no
   copy: ADR-0306's four decisions are retired.
2. **A desktop bot's engine runs on the PC's own login**, unmodified,
   in the OS sandbox, as garam-bot ADR 0099 decides. The first-run card
   says so and names the engine's own command for a PC not signed in
   yet.
3. **garam keeps, copies and puts in no subscription token**, on any
   place, as garam-bot ADR 0097 decides; an organization's bot reaches
   its model with an API key by default.

## Consequences

- No document describes the import as built. `desktop-app.md` says the
  app hands the daemon no login.
- garam-bot ADR 0097 and ADR 0099 stay the records of how the daemon
  and the sandbox do it; this record binds the desktop's side alone.

## Signs the decision was wrong

- A person's engine cannot use its own login inside the sandbox and the
  card has no way to say why.
- An engine's terms come to allow a second holder of the login.

## Options considered

- **Keep ADR-0306 `superseded by` the two bot ADRs alone.** It leaves
  a root decision whose replacement the root's index cannot name, and a
  reader of the root's records meets no ADR that says what stands.
