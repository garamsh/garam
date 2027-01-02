# ADR 0518: The phone changes an organization's Cowork pages over the version read, and keeps unsaved words locked until they are saved

> Status: accepted, built in part (all but making a page, of decision 1);
> supersedes in part
> [ADR-0447](./0447-an-owner-talks-with-the-bots-of-their-pc-from-their-other-devices-through-garam-which-carries-only-what-the-devices-sealed-for-each-other.md)
> (§Order of the work, 16: an organization's Cowork on the phone is no
> longer read only)
> Date: 2027-01-02

## Context

The phone reads an organization's Cowork from garam and changes nothing
(ADR-0447 §Order of the work, 16), and keeps nothing of it. A person who
is away from their PC cannot mend a line or tick a box. A phone loses its
network, and the system ends an app that is out of sight, so words that
are written and not yet saved are lost where they are held in memory
alone.

garam takes a change of a page over the version it was written over,
puts a body together with what others wrote since, and refuses a change
where both changed one place (ADR-0356, ADR-0363). A body is Markdown
that holds more than a small screen can edit.

## Decision

1. **The phone changes the title and the words of a page** whose `access`
   is `edit` or `manage`, and makes a page in a folder the person picks.
   garam decides again at each change. A canvas, a room, a file page, a
   folder and a reserved page are not changed.
2. **Headings, words, lists and checks are changed.** Everything else of
   a body, and every block nobody changed, is written back byte for byte.
3. **A change is sent over the version it was written over.** Where garam
   answers that the page changed, the phone reads it again and puts the
   two together block by block. Where both changed one place, both texts
   are shown and the person chooses; the choice is for those places
   alone. Nothing of another is written over without being shown.
4. **Words written and not yet saved are kept on the phone**, locked by a
   key in the phone's secure keystore, and dropped as soon as they are
   saved. Nothing else of Cowork is kept.
5. **Signing out drops them, after the person is told it will.** They are
   never shown to another account or in another organization.
6. **Where the person may no longer change the page**, what they wrote is
   not sent: it is shown so that they can copy it, and then dropped.

## Consequences

- A change made without a network reaches garam when the phone is next
  open and connected, and may then have to be chosen against another's.
- The phone holds words of an organization at rest, which it did not: a
  lost phone holds them until it is unlocked and the app signs out or
  saves them.
- Merging on the phone only decides what to ask and what to send; garam's
  own rule on the version stands unchanged.
- The desktop shows more kinds of block than the phone edits; a body
  passes through the phone unharmed.

## Alternatives considered

- **Send the whole of my body over the newest version once the person
  chooses mine.** It would drop what another changed elsewhere in the
  page, which nobody chose.
- **Keep unsaved words in memory alone.** They are lost as the system
  ends the app, which a phone does without asking.
- **Keep pages on the phone for use without a network.** It puts far more
  of an organization at rest on the phone than what a person is writing.
