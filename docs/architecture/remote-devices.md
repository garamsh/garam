# Remote devices

How an owner talks with the bots of their PC from another PC's app, from
the phone app and from a browser they approved.

**Almost nothing here is built, and nothing is in a released app.** What
a PC does as one of the devices is in `garam-desktop/internal/remote/`
([desktop-hub.md](./desktop-hub.md)), over the format in `lib/remote/`:
its keys, the list it follows, and as the host the chats it gives and
the words it takes. Only a build made to try it starts it, which no
release is, and no screen turns it on. The rest is the direction
these two give:
[ADR-0447](./adr/0447-an-owner-talks-with-the-bots-of-their-pc-from-their-other-devices-through-garam-which-carries-only-what-the-devices-sealed-for-each-other.md)
and, for the browser and for bots without isolation,
[ADR-0457](./adr/0457-an-approved-browser-talks-with-the-bots-of-the-owners-pc-and-a-bot-without-isolation-is-used-and-known-only-at-its-pc.md).
Today the bots of a PC are talked to in the app on that PC. How the
phone app itself is built is [mobile-app.md](./mobile-app.md).

## Current decisions

- **The PC that runs the bots is the host and decides everything.**
  Another device of the owner is a viewer. The chats, the bots, the
  engines and their logins stay on the host. Remote use is off until the
  owner turns it on at that PC.
- **Devices are a list that the devices sign themselves,** each with its
  role, host or viewer. One in use approves a new one, by a QR code or
  two typed numbers, and both check each other. garam stores the list
  and can add nobody to it. Any device or the PC removes another, and
  the host confirms it.
- **An approval has a key of its own** that asks for the person at each
  use on a phone. A PC's keyring does not ask by itself, so an approval
  made on a PC proves less.
- **A receiving key is vouched for by its device's signature** and
  changes weekly. A phone's is X25519, for suite 1; a browser's is
  P-256, for suite 2, which every engine keeps where no script can
  export it; a host has one of each
  ([ADR-0468](./adr/0468-a-browsers-receiving-key-is-p-256-since-webkit-does-not-keep-an-x25519-key-that-cannot-be-exported.md)).
- **What passes is sealed from device to device** with HPKE and signed
  by the sender. garam carries it and sees who, when and how much, and
  no word. Every device calls garam, and garam calls none.
- **The bytes are in [`specs/remote-devices/`](../../specs/remote-devices/spec.md)**
  ([ADR-0459](./adr/0459-what-an-owners-devices-exchange-is-fixed-in-a-public-spec-as-one-form-of-json-that-gives-the-same-bytes-in-every-language.md)):
  the list, the approval, the envelope and its three classes, every word
  with its schema, and the limits. That spec rules over the code.
- **The browser's form of the format is
  [`lib/remote-ts/`](../../lib/remote-ts/)**
  ([ADR-0467](./adr/0467-the-approved-browsers-format-is-a-typescript-package-of-its-own-that-holds-the-viewers-part-alone-and-loads-no-library.md)):
  the viewer's part alone, over WebCrypto with no library, which the web
  takes by a commit. It reads documents, lists and key documents, signs a
  browser's own, takes a browser through its approval, and seals and
  opens envelopes and their words, which its tests hand to `lib/remote/`
  to open. No screen uses it.
- **Words for a PC that is off wait at garam, sealed, for 7 days.** They
  are the owner's chat and start their turn once the PC has read all
  that waited.
- **A message a bot wants to send is approved for the moment alone,**
  against a value the host gave for it.
- **A viewer keeps a sealed copy of the latest messages** to open at
  once. The host's record is the one that counts.
- **The phone's Home is a view.** What waits for the owner and what the
  bots do come from the PC's Inbox and states, sealed, and an
  organization's from garam. A question is answered there, and the first
  answer stands. No list of it is kept elsewhere.
  With a PC off, the number of what waits is shown with the time it was
  read.
- **A push says nothing of what was said.** The phone opens the words
  itself, once its owner turned that on. It is answered from the
  notification after unlocking, but for a message a bot wants to send.
  An iPhone's notification extension reads with a token that gives the
  sealed envelopes it was woken for and nothing else, since it has a few
  seconds and never spends the session's refresh token.
- **The phone's app lock is on from the first start.** A phone without a
  screen lock cannot be approved.
- **A browser is a device of a weaker kind.** A phone or a PC approves
  it, after the person chose that it is a browser. It approves nobody,
  reads only PCs where "Use on the web" is on, and is released after 30
  days without use, which each host counts, or by a sign-out. A web
  session that ran out asks for the sign-in alone. Its keys cannot be
  exported by a script. It is served in small amounts and only while its
  page is open.
- **The browser's page has an origin of its own** and loads nothing from
  outside. Its code still comes from garam's server, so the web does not
  say that garam cannot read the chats.
- **A bot without isolation is known at its PC alone.** The host tells
  no device of it, answers a request that names it as one for a bot that
  never was, and withdraws its chats from the devices as isolation is
  turned off. What was said meanwhile stays on the PC. garam's record
  of the bot is deleted. Isolation is turned off and on at that PC
  alone.
- **What began on another device or by another PC's letter never reaches
  such a bot,** through another bot either, also where the owner set
  that bot to "Start by itself".
- **A PC takes from another of the owner's PCs one thing,** a letter for
  a bot's Inbox.
- **The owner's personal bots are reached first,** and no bot with a
  seat in an organization.
- **A PC with remote use on tells garam no names of its bots' works,**
  so the web shows "Working" alone.
- **A viewer asks for what a closed table holds** and nothing else. No
  row carries a login, a secret, a file or a setting.

## Rationale

garam cannot be asked to keep what it cannot read, so it can approve no
device, repair no copy and recover no chat. In exchange the owner need
not trust it with their words. The protocols compared, what garam sees,
the data missing today and the order of the work are in
[ADR-0447](./adr/0447-an-owner-talks-with-the-bots-of-their-pc-from-their-other-devices-through-garam-which-carries-only-what-the-devices-sealed-for-each-other.md).

A page is given by the server it should be protected from, and no way in
released browsers closes that. What bounds it, what a hostile page can
do and what a PC tells garam of a bot are in
[ADR-0457](./adr/0457-an-approved-browser-talks-with-the-bots-of-the-owners-pc-and-a-bot-without-isolation-is-used-and-known-only-at-its-pc.md).

## Open questions

- A bot with a seat in an organization is not reached from a viewer yet.
- An outside review of the format is settled before the first release
  outside.
