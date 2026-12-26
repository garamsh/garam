# ADR 0378: A desktop Inbox row says its sender, organization and reason in plain text and carries no badge

> Status: accepted; amends ADR-0289 and ADR-0308
> Date: 2026-12-22

## Context

The owner found the coloured chips on every Inbox row, "Checks later"
and "In your organization", loud enough to tire the eyes, and asked that
a row still show who sent it and of which organization. Most rows carried
the same two chips, so they told rows apart less than they took room
from what differs: the message, the sender and why it is there.

The page knows an organization only from what the PC holds: the
organization a correspondent stands for, the registration of a bot of
this PC, or the organization tag of a message. It holds none for a sender
the message server did not find in the organization, whose own words may
name any.

## Decision

1. **A row has two lines.** The first is the title and the time; a
   message without a title is titled by the first line of its body, never
   by a summary. The second is the sender, the organization beside a
   grey initial, and the reason at the far end. A narrow row shortens the
   organization's name first. Where the PC knows no organization, the
   place says "My bot" for a bot of this PC that is registered with
   none, the reader's "You", and "Unknown organization" for the rest.
2. **A row and a head carry no standing chip for a sender of the
   organization and no "Checks later".** That amends decision 4 of
   ADR-0289: the reply box alone says when a bot reads a message, and a
   row below the thread opens its chat.
3. **A sender the server did not find in the organization carries a mark
   in the organization's place**, "Unverified" or "Outside your
   organization", as text, and no organization name or icon. Its message
   still opens before it is read. A correspondent in this state is not
   named by its organization.
4. **The reason comes from what the notification is** (a decision, a
   permission request, an approval, a chat answer, organization mail) and
   never from the text of a message. A plain message says none, since the
   word would repeat on every row.
5. **Organization mail is told by its reason**, not by a chip, which
   amends the tag of decision 1 of ADR-0308. Its sender and organization
   are the row's and the head's.

## Alternatives rejected

- **Keep the chips in grey.** The repetition, and the room it takes,
  stays.
- **Join sender, organization and reason with dots.** One run of text
  does not let the eye find the sender.
- **Show the organization a sender names itself.** It would read as
  checked.

## Consequences

- An unverified sender and one from outside show no organization at all,
  since the page holds none it can vouch for.
- Being mentioned or assigned is not a reason here: the desktop holds no
  data that says either.
