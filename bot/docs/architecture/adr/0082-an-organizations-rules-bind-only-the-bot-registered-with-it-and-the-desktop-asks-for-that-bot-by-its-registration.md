# ADR 0082: An organization's rules bind only the bot registered with it, and the desktop asks for that bot by its registration

> Status: accepted; amends ADR 0080
> Date: 2026-12-13

Decided for garamsh/garam#2777. The decision is the owner's in
garamsh/garam#2481, comments 7654545498 and 7654670161. The platform
half is platform ADR-0259.

## Context

- ADR 0080 asked an organization about each bot the PC "shows" it: the
  representative the owner chose and the bots registered with it. It
  asked in the name of the local bot.
- A registered bot is now a second local bot with a registration of its
  own (ADR-0258), which the organization knows by a slug. The owner's
  personal bot is a different principal, and the owner decided that a
  personal bot is governed by its owner alone and that an
  organization's rules bind only the bot registered there.
- Organization data is checked by the organization's server, never by
  the PC. The desktop asks with the scoped key the organization gave.

## Decision

1. **Only an active registered bot is covered.** `orgpolicy` answers
   the organization of the active registration whose local bot is the
   bot asked about, and covers nothing for any other bot. A personal
   bot, a representative the owner chose, a bot whose registration is
   waiting and one whose registration ended are uncovered, so only the
   PC's rules decide them. Showing an organization a bot no longer
   subjects that bot to the organization's rules.
2. **The organization is asked by the name it holds the bot by.** The
   question carries the registration's slug, not the local bot's
   identifier. The decision is kept under the local bot, so the
   Permissions tab and the PC's check read the same entry.
3. **One organization, not several.** A registered bot belongs to the
   organization it was registered with, so the decision is that
   organization's alone. The rule that a bot shown to several
   organizations is denied where any one of them denies ends with
   this change, because no bot is bound by two.
4. **Everything else of ADR 0080 stands:** the desktop evaluates
   nothing, a decision is kept with its time and account, deny wins over
   the PC's rule, offline the last decision stands to the maximum age,
   and a 404 is a denial.

## Consequences

- The owner's own bot is not narrowed by an organization it is shown
  to; the owner's rules are the whole of its limit.
- A registered bot ended or not yet accepted is not asked about.

## Signs the decision was wrong

- Organizations ask to bind the owner's bot they are shown, which would
  need the owner's consent as a separate act.

## Rejected

- **Keeping the representative covered.** It subjects the owner's
  personal bot to an organization, against the decision that a personal
  bot is governed by its owner alone.
