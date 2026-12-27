# Remote devices

How an owner talks with the bots of their PC from another PC's app and
from the phone app.

**Nothing here is built, and the decision is proposed.** It is the
direction [ADR-0447](./adr/0447-an-owner-talks-with-the-bots-of-their-pc-from-their-other-devices-through-garam-which-carries-only-what-the-devices-sealed-for-each-other.md)
gives. Today the bots of a PC are talked to in the app on that PC.

## Current decisions

- **The PC that runs the bots is the host and decides everything.**
  Another device of the owner is a viewer. The chats, the bots, the
  engines and their logins stay on the host. Remote use is off until the
  owner turns it on at that PC.
- **Devices are a list that the devices sign themselves.** One in use
  approves a new one, by a QR code or a number of six digits, after the
  person's unlock. garam stores the list and can add nobody to it. Any
  device or the PC removes another, and the host confirms it.
- **What passes is sealed from device to device** with HPKE and signed
  by the sender. garam carries it and sees who, when and how much, and
  no word. Every device calls garam, and garam calls none.
- **Words for a PC that is off wait at garam, sealed, for 7 days.** They
  are the owner's chat and start their turn as the PC connects.
- **A viewer keeps a sealed copy of the latest messages** to open at
  once. The host's record is the one that counts.
- **The phone's Home is a view.** What waits for the owner and what the
  bots do come from the PC's Inbox and states, sealed, and an
  organization's from garam. A question is answered there, and the first
  answer stands. No list of it is kept elsewhere.
- **A push says nothing of what was said.** The phone opens the words
  itself, once its owner turned that on.
- **A viewer asks for what a closed table holds** and nothing else. No
  row carries a login, a secret, a file or a setting.

## Rationale

garam cannot be asked to keep what it cannot read, so it can approve no
device, repair no copy and recover no chat. In exchange the owner need
not trust it with their words. The protocols compared, what garam sees,
the data missing today and the order of the work are in
[ADR-0447](./adr/0447-an-owner-talks-with-the-bots-of-their-pc-from-their-other-devices-through-garam-which-carries-only-what-the-devices-sealed-for-each-other.md).

## Open questions

- The thirteen of ADR-0447's own list, which the owner settles before it
  is accepted.
