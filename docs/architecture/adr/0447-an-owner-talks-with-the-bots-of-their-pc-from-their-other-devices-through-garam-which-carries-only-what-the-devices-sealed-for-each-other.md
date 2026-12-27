# ADR 0447: An owner talks with the bots of their PC from their other devices through garam, which carries only what the devices sealed for each other

> Status: proposed, not built; supersedes nothing: ADR-0323 stands, and
> a personal bot still runs on its owner's PC alone
> Date: 2026-12-27

A draft for the owner's decision. §Open questions holds what is not
decided, each with the answer proposed. Facts about this repository were
read at d3d7c2b309a52114cd0c7d74d9d41fdc22f29373.

## Contents
- Context
- Decision
- Data that is missing today
- What garam can see
- The protocols compared
- What is reused and what is new
- What keeps a login on its PC
- Order of the work
- Rejected alternatives
- Consequences
- Signs the decision was wrong
- Open questions
- Sources

## Context

- **The owner decided the direction** (2026-12-27). A person signed in
  to one account sees their computers from another PC's app and from a
  phone app, and chats with the bots of those computers. A new device is
  approved once on a device already in use. garam cannot read what is
  said. No web page opens it.
- **Three lines hold whatever else changes.** An engine's login and its
  tokens never leave their PC. The engine runs there unmodified. Only
  the owner's own devices connect: another person reaches a bot by the
  Inbox, as before.
- **The chat lives on the PC.** `garam-desktop/internal/message` keeps
  messages, tasks, works, steps and cards in `hub.db`. A message has a
  random ID that is unique there and is also its task's ID. A chat is
  read whole (`Repository.Conversation`), the page reads again every two
  seconds (`usePolled`), and nothing says what changed since a point.
- **The daemon is asked on the same PC alone.** Interface 12 takes a
  message under the ID the client gives, answers 409 to an ID given
  before, and keeps the result until it is taken (MSG-1, MSG-6, MSG-7).
  A task's steps are read as they change (STEPS-1). The bot's words come
  as one `result` when the task ends (MSG-5), and not as they are
  written.
- **A device is known to garam by a session bound to a key.** The
  desktop's P-256 key is in the keyring and proved with DPoP
  ([ADR-0367](./0367-a-bots-token-is-obtained-by-its-device-and-held-by-its-egress-gateway-a-device-is-a-session-or-an-instance-bound-to-a-key-and-each-bot-has-its-own-gateway-sockets.md)).
  `listMySessions` and `revokeMySession` list and end sessions. garam
  issues those sessions, so a session alone proves nothing to a device
  that does not take garam's word.
- **A question of a bot is a card** whose press names a digest of what
  was shown, and whose first answer stands on a second device
  ([ADR-0432](./0432-a-bot-asks-in-a-chat-with-one-card-whose-effect-is-set-by-what-garam-checked-and-a-persons-press-goes-on-at-once.md)).

## Decision

The PC that runs the bots is the **host**. Another device of the owner
is a **viewer**. A PC may be both. The host decides everything: it holds
the chat, checks each request and does it.

### 1. Devices and their approval

1. **Remote use is off until the owner turns it on, at the PC itself.**
   No viewer and no answer of garam turns it on.
2. **A device has two key pairs that it makes itself.** An identity key
   (ECDSA P-256) signs. A receiving key (X25519) is what others seal to.
   The identity key is kept in the Secure Enclave or the Android
   Keystore on a phone and in the keyring on a PC. It is not the
   session's key, so signing in again does not make a new device.
3. **The devices are a signed list and not garam's rows.** Each entry
   adds or removes one device, names the hash of the entry before it and
   is signed by the identity key of a device the list holds. The first
   entry is signed by the first device itself. garam stores and hands
   out the list. A device follows only entries that go on from the last
   it has seen, and keeps that place across restarts.
4. **garam alone can therefore approve nothing.** An entry it writes has
   no signature of a listed device. A list it makes from nothing does
   not go on from the one a device holds, and is refused. An older list
   is refused for the same reason. A session garam makes gives a caller
   the sealed bytes and no key.
5. **A new device is approved on one in use, after the person's unlock**
   there (fingerprint, face or the system's password), in one of two
   ways:
   - **By QR, where one of the two has a camera.** The device that shows
     the code puts in it the hash of its keys and a fresh 256-bit
     secret, which garam never sees. The other checks the keys garam
     carried against the hash, and proves its own keys and the list's
     latest hash with an HMAC under that secret. One scan so proves both
     sides.
   - **By a number of six digits, between two PCs.** The new device
     first sends a hash of its keys and a random value, then the old one
     sends its own, and only then does the new one show what it hashed.
     Both work the number out from all of it. The new device shows it
     and the person types it on the old one, which refuses any other.
     This is the commitment of ZRTP (RFC 6189) and of Matrix's
     `m.sas.v1`: something in between has one guess in a million and
     every guess is a refused approval that the person sees. Five
     refusals in an hour end approvals for that hour.
   - What the person confirms is one thing: that the device in their
     hand is the one being added. The screen says its name, its kind and
     that it will read every chat of the PCs, and has no "always allow".
6. **Every device tells of a new one**, by a notice that does not go
   away by itself, with a button that removes it.
7. **With every device lost, the list starts anew.** After signing in, a
   person may begin a new list, which every host of the old one ignores
   until its owner adds the host again at that PC. Nothing waiting at
   garam can be opened, and it is deleted. The chats are on the PC, so
   what is lost with a PC is what is lost today. Where one device is
   left, it approves the next. There is no recovery code.

### 2. Removing a device

1. **Any listed device, or the PC, removes another** with an entry in
   the list, after the unlock. garam then also ends that device's
   session, closes its stream at once and deletes what waits for it.
2. **The host stops by itself.** From the entry on it opens nothing from
   the device and seals nothing to it, whatever garam goes on doing. No
   key is shared by the devices, so none has to change.
3. **Removed is shown only as the host says so.** The host answers with
   a sealed receipt of the entry. Until it comes the screen says "Not
   confirmed by <PC> yet" and that turning remote use off at that PC
   works without garam. So a garam that hides a removal is seen by the
   person who made it.
4. **A hidden removal does not last.** Every envelope carries the hash
   of the newest entry its sender knows. A host that sees one it was not
   given stops all remote use and says why, until it has the entries.
   Two lists that part from each other stop it for good, and the owner
   chooses at the PC.
5. **What the device had received stays readable to whoever opens it.**
   The app deletes its copy when it learns of its removal. A device that
   is never on again does not, and the screen says that.
6. **A receiving key lasts a week**, and its private half is destroyed a
   week after its successor, when nothing sealed to it can wait any
   more. A stolen device's keys open nothing older that somebody
   recorded. The chats kept on it are another matter (§6).

### 3. Sealing between devices

1. **HPKE (RFC 9180) seals each envelope to one device, and the sender's
   identity key signs it.** The suite is DHKEM(X25519, HKDF-SHA256),
   HKDF-SHA256 and ChaCha20-Poly1305. An envelope for three devices is
   three envelopes.
2. **The signature covers all of it**: the version, the account, the
   sender, the recipient, the sender's list hash, a counter for the
   pair, the time, the encapsulated key and the ciphertext, as the bytes
   that were sent. The same fields are HPKE's `info`. The recipient
   checks the list, the signature and the counter before it opens
   anything.
3. **One way for everything.** A word that waits a day and a step that
   is shown at once are the same envelope, so there is one format to
   review and test, and no session to set up or resume.
4. **What is ours is small and is reviewed from outside.** The
   primitives and HPKE come from the platforms' libraries. The list, the
   approval, the envelope's fields and the key's weekly change are
   composed here. An outside cryptographer reviews them before the first
   release that carries them, and the test vectors every client is held
   to are published with the format.
5. **The suite has a number, in the device's entry.** The hybrid with
   ML-KEM-768 (X-Wing) becomes a second number once each client's
   library has it (§The protocols compared).

### 4. The way through garam

1. **Every device calls garam and garam calls none.** A device holds one
   event stream (`text/event-stream`) for what is sealed to it, and
   sends by `POST`, with the person's session as every call of the app.
   A PC needs no open port, and a proxy that passes the app passes this.
2. **garam keeps an envelope as a row and tells its processes by a
   notification**, as Cowork's live updates and chat's turns do. The
   process that holds the recipient's stream reads the row and sends it.
   Any process may take either call, so two Pods or ten make no
   difference, and one that stops loses nothing.
3. **Two kinds.** A `kept` envelope stays until the recipient's receipt
   or its end (§5). A `live` one, for steps and for what changed, is
   deleted as it is sent or after a minute, and may be dropped.
4. **The host's own record repairs every loss.** The hub gives each
   change of a chat a rising number. A viewer asks for what changed
   after the last it has, a page at a time. A dropped `live` envelope, a
   new device and a day without network are all that one question.
5. **In order and once.** The counter shows a gap or a repeat. A request
   carries the message's ID, drawn by the viewer, which is unique in
   `hub.db` and at the daemon, so sending again after a lost answer
   does nothing twice. The counter is kept in the same transaction as
   what the envelope did.
6. **Progress is sent only to who looks.** A viewer says that a chat is
   open and says so again every 30 seconds. While it does, the host
   sends its works and changed steps, gathered for half a second. No
   step leaves the PC otherwise.
7. **A lost stream is opened again** after one second, doubling to 30,
   with a random part. garam writes a comment every 30 seconds, and a
   device that hears nothing for 90 opens it anew, as for Cowork.

### 5. Words for a PC that is off

1. **They wait at garam, sealed, for 7 days**, at most 200 for a host
   and 32 MiB for an account, 64 KiB each. A full box refuses the next
   and the viewer keeps it and says so. The end is inside the seal too:
   the host does not act on one that comes later.
2. **What the person sees names who says it:**

   | Shown | Known from |
   |---|---|
   | Waiting to be sent | this device alone has it |
   | Waiting for <PC>, which is off | garam took it |
   | Received | the host's sealed receipt |
   | Working, Done, Failed | the host's record |
   | Not delivered | its 7 days ended, with a button to send again |

   One that waits can be taken back or changed on the device that wrote
   it, until the receipt.
3. **They are the owner's chat.** The host adds them in the order they
   were written, marked with the device, as turns of the one
   conversation
   ([ADR-0446](./0446-the-owners-chat-with-a-bot-on-their-pc-is-one-conversation-and-goes-on-from-the-chats-latest-messages-where-the-engine-cannot.md)).
   They are not mail and not a notice to a bot.
4. **Words that waited start their turn as the PC connects**, in their
   order and one turn at a time, as those typed at the PC do. The engine
   makes no difference. The decision on waking bots defines one switch
   that stops all that starts by itself. This record uses it and defines
   none: while it is on, words that waited stand in the chat with a
   "Start" button, on every device, and words that come while the PC is
   connected start as always.

### 6. Chats on a viewer

1. **A viewer keeps a copy so that it opens at once**: the list of
   chats, and the latest 200 messages of each within 200 MiB, the least
   recently opened going first. Older ones are asked of the host as the
   person scrolls. Steps and their output are never kept.
2. **A new device gets the chats from the host**, sealed to it, 50
   messages of each chat first. garam has none to give. With the PC off,
   a new device shows an empty list that says why.
3. **The copy is sealed** with a key in the Keychain
   (`AfterFirstUnlockThisDeviceOnly`), the Android Keystore or the
   keyring, is left out of the phone's backups, and is deleted at
   sign-out, at removal and with the app. Without the key it is unread
   and fetched again. An app lock is the person's choice.
4. **What is deleted at the host is deleted on each viewer** as it next
   connects. The person is told that a device that is off keeps it until
   then.

### 7. Notifications

1. **A push carries no word, name or count.** Apple and Google are given
   one fixed sentence and learn the device, the app and the time.
2. **The host asks for one, for two things**: an answer that ended and a
   question. It asks for none while the owner is at that PC. The words
   come as a `kept` envelope beside it.
3. **A phone shows "New message" until its owner turns the words on.**
   Then it reads and opens them itself:
   - **iOS:** the push is an alert with `mutable-content`, which starts
     the app's Notification Service Extension. The extension fetches the
     envelope and opens it with CryptoKit. Where it runs out of time the
     system shows the fixed sentence. A silent push is not used: Apple
     asks for no more than two or three an hour and promises none.
     Before the first unlock after a restart no key can be read, and the
     fixed sentence stays.
   - **Android:** the push is a high-priority data message. The app has
     about 10 seconds, so it leaves the fetch to an expedited
     WorkManager job. It must show a notification each time, or later
     ones may lose their priority.
4. **The extension is native and small.** It holds a token that reads
   this device's envelopes and nothing else. It never refreshes the
   session, since a refresh token is spent once. It leaves the envelope
   for the app to acknowledge.
5. **A press opens the chat or the question** by an ID that is in the
   envelope and not in the push.

### 8. What is done from a viewer

The host serves this table and refuses any other word. A new row is a
change of this record's kind and not of a setting.

| From a viewer | Served |
|---|---|
| The computers, their bots' names, looks and state | yes |
| Chats, their messages and read marks | yes |
| Write to a bot; take back what waits | yes |
| What waits for the owner and the works in hand (§9) | yes |
| Works and steps of an open chat; stop a work | yes |
| Answer a `choose` or `contact` card | yes |
| Answer a `send` card: send this once, or refuse | yes, as below |
| Answer a `skill` or `connector` card, "allow from now on" | no: the card says "Answer it on <PC>" |
| Pictures and files, in or out | not in the first release |
| The workspace's files, a terminal, the bot's screen | no |
| Make, change, stop or delete a bot; automations | no |
| Secrets, model keys, connectors, engine sign-ins, grants | no |
| Approve or remove a device | yes, by the list (§1, §2) |

- **A `send` card is what a bot can do harm with.** The viewer draws the
  recipient and the whole text, asks for the unlock and names the card's
  digest. The host checks the digest against its own row and does what
  the row says. A viewer that cannot draw the whole of it offers no
  button.
- **An organization's Inbox, Cowork and cluster bots** are read from
  garam by the phone's own session, as the console and the desktop do,
  and are no part of this channel. The personal Cowork is on the PC, and
  reading a page of it is a later row.

### 9. The phone's Home

The phone opens on Home: "Your turn", what waits for the owner, and
"Working", what the bots do now. A question is answered there.

1. **Home is a view and no record.** The PC's Inbox and its bots' states
   stay the one place each thing is kept. The phone writes nothing to a
   list of its own: an entry leaves Home because its source says that it
   waits no more. What the phone keeps is the last view it was given, in
   the sealed copy of §6, to open at once.
2. **It has two sources, and each thing comes from one of them:**

   | From the host, sealed | From garam, by the phone's session |
   |---|---|
   | Questions and cards of the PC's bots | Cards of an organization's cluster bots |
   | Messages, tasks and comments of those bots that no rule allows, and grants they ask | An organization's tasks and requests for a seat |
   | The person's own Cowork tasks | |
   | The works of the PC's bots | The works of cluster bots |

   The host sends nothing it read from garam itself, so nothing is there
   twice, and what is an organization's is there with the PC off.
   Several PCs are several hosts, and Home joins them by time.
3. **One rule says what waits.** The core of the desktop decides it, for
   its own Inbox and for Home alike, and garam's `counts.yours` decides
   it for an organization's tasks. The phone counts and does not judge.
   The number is the length of the list. Where a source was not read,
   Home shows no number as the whole and names what is missing.
4. **It arrives in the envelopes of §3.** On opening, the phone draws
   its last view and asks each host for what changed after the last
   number it has. An entry holds its ID, kind, bot, words, buttons, time
   and digest. While Home is on the screen the phone says so every 30
   seconds, as for a chat, and the host sends changes gathered for half
   a second: at most 50 entries and 50 works, and how many there are,
   in as many envelopes as that takes.
   With Home closed, only a new question is sent, as §7 says.
5. **A question is answered in one press.**
   - The press sends the card's ID, the digest of what was shown, the
     button or the person's words, and an ID of the press.
   - The host compares the digest with its row, takes the first answer
     and starts the bot's turn as from its own screen. It answers with
     the card as it then stands.
   - The entry shows "Sending" until that comes, and then goes. Where
     another device was first or the card changed, it shows what was
     answered or the new card, and nothing is done twice.
   - Which kinds have a button is the table of §8. The others stand in
     the list and say "Answer it on <PC>".
   - A `send` card is answered only while the PC is connected. An answer
     to it does not wait, since the person would take it as sent.
6. **With the PC off, Home says what it knows and since when:**

   | | Shown |
   |---|---|
   | The PC's entries in "Your turn" | the last view, under "<PC> is off. As of 14:31". They still wait, since only that PC can end them |
   | An answer to a question | taken, and shown as "Waiting for <PC>, which is off" (§5). It can be taken back until the receipt |
   | "Working" of that PC | one line, that the PC is off. No work is drawn as running, since none is known to be |
   | What is an organization's | as always, from garam |
   | A new phone with no last view | one line, that it appears once the PC is on |

   garam says that a PC is off, by its stream, after 90 seconds without
   it. A phone without network says that of itself and not of the PC.
7. **"Working" holds the works in hand**: the name the bot gave, else
   "Working", with its parts done where the bot said and the time since
   it began. A bot that waits for the person is under "Your turn" and
   not here. A press opens the chat at that work.

## Data that is missing today

What Home draws was held against the code at the commit named above.

| # | Home needs | Today | To add |
|---|---|---|---|
| 1 | One list of what waits | the page puts it together from more than ten reads (`garam-desktop/frontend/src/Inbox.tsx`) | the list in the desktop's core, read by its own Inbox too |
| 2 | One rule for what counts | `needsYou`, `waitsInInbox` and `counted` in the page | the same rule in the core |
| 3 | What changed since a point | the page reads again every 2 or 15 seconds | a rising number over cards, held things and works, as for chats |
| 4 | A page of a list and its length | `OpenCards` and `Works` answer all | a limit, an order and a count |
| 5 | A question's title apart from its explanation | `lib/card`'s `Card` has one `Message` | a short title that the bot gives, empty for older bots, for which the first line stands |
| 6 | Which device answered | a card's answer has who and when | the device |
| 7 | The space a bot is shown under | the PC's registrations and the organizations' names are two reads | the space's name in the entry |
| 8 | A name and parts for every work | kept only where the bot gave them | nothing: Home says "Working" without them |
| 9 | The works of cluster bots in every organization | `listChatWorks` answers one conversation, `listMyWorkNames` what PCs told | a read of garam over the person's organizations |
| 10 | Since when a PC is off | garam keeps a PC's report for 90 seconds (`reportMyRunner`) | the time it was last connected, with the list of devices |
| 11 | Older words found from the phone | the hub has no search of chats | the phone searches its copy; a search at the host is a later row |

## What garam can see

| garam sees | garam does not see |
|---|---|
| The account and its devices: keys, names, kinds, when each was added, by which and when removed | Any word of a chat, a question, an answer or a step |
| When each device is connected, and its network address | Which bot or chat an envelope is of |
| Which device sent to which, when, and whether a push was asked for | Whether an envelope is a word, an answer or a page of old chat |
| The size of each envelope, rounded up to 1, 4, 16 or 64 KiB | Its exact size |

garam knows the names of the owner's bots and that one is working by
[ADR-0398](./0398-the-menu-holds-the-persons-own-space-above-the-chosen-organization-one-mark-shows-what-a-bot-is-doing-and-a-person-has-a-bot-of-their-own-do-a-task-of-theirs.md),
so it can guess from the times which bot was spoken with. Apart from
this channel, a PC's works are to be told to garam by the short names
the bots give them, for their owner's other screens
([ADR-0417](./0417-a-bots-work-has-a-name-the-bot-gives-it-and-its-steps-and-output-are-shown-to-the-person-of-the-conversation-alone.md)
decision 10). garam can read those names. Home does not use them for a
PC it is connected to by this channel.

garam can delay or drop envelopes. It cannot change, repeat or invent
one unseen. garam also makes the apps: who does not trust its releases
is not protected by this.

## The protocols compared

Releases and licences were read from each project on 2026-12-27. "None
stated" means that the project's own page names no audit, or that it
says there was none.

| | Fits | Go | Swift | Kotlin | TypeScript | Licence | Audit |
|---|---|---|---|---|---|---|---|
| **HPKE**, RFC 9180 | one envelope to one device, awake or not | `crypto/hpke`, standard library | CryptoKit, iOS 17 | `tink-android` 1.24.0; `android.crypto.hpke` from API 35 | `hpke-js` | BSD-3 (Go), platform, Apache-2.0, MIT | Go's primitives by Trail of Bits in 2025, whose scope names no HPKE; `hpke-js` says none |
| **Noise** | two devices awake at once | `flynn/noise` 1.1.0 | no platform library | no platform library | no platform library | BSD-3 | none stated |
| **MLS**, RFC 9420 | a group whose members change | `emersion/go-mls`, "work-in-progress" | from Rust | from Rust | `ts-mls` | OpenMLS 0.9.2 MIT; mls-rs 0.58.0 Apache-2.0 or MIT; both small ones MIT | OpenMLS by SRLabs in 2026; mls-rs, `go-mls` and `ts-mls` none |
| **Double Ratchet** | long talk of two devices | none of the two libraries | libsignal | libsignal | libsignal | libsignal AGPL-3.0; vodozemac Apache-2.0 | vodozemac by Least Authority in 2022 |
| **age** | a file | `filippo.io/age` 1.4.0 | no platform library | no platform library | `typage` | BSD-3 | none stated |

**HPKE is chosen.**

- The host is a Go program, and HPKE is the only one of the five that
  Go's standard library has. Each phone has it from its platform or
  from Google's library, so nobody ships a second language's runtime.
- Words wait for a PC that is off, which Noise does not cover, and a
  notification is opened in a small extension within seconds, for which
  one call of CryptoKit is enough.
- HPKE says nothing of who sent. Go's package has its base mode alone,
  so the identity key signs, which the phones' hardware can do.
- What HPKE lacks beside MLS and the Double Ratchet is a new secret for
  every message. The weekly receiving key bounds that to two weeks. The
  chats are on the same device for longer than that, so a finer secret
  protects little that the device does not give away itself.
- MLS is what to take if a chat ever holds more than one person's
  devices. The three lines of §Context rule that out.
- X-Wing is in Go's package, in CryptoKit from iOS 26 and in `hpke-js`.
  That `tink-android` has it was not established.

## What is reused and what is new

| | Today | For this |
|---|---|---|
| Interface 12, the daemon | the desktop's client of it | as it is |
| Interface 7, workspace access | a bot's process reaches its workspace by it | not used: it carries files and session tokens, and no viewer needs either |
| The message queue between bots | signed by garam, readable by it | not used: a word between devices is no mail |
| A cluster's live channel ([ADR-0338](./0338-a-connector-dials-garam-a-live-channel-that-carries-fixed-workspace-calls-garam-authorizes-the-person-and-the-connector-checks-the-workspace.md)) | needs both ends awake and garam as the caller | not used; its closed table of calls is taken as the pattern |
| Event streams over database rows and notifications | Cowork's live updates, chat's turns | the same way, in a table of its own |
| The person's session, DPoP and its lists | `lib/session` | as it is |
| `lib/remote` | | the list, the approval, the envelope, the table and the test vectors |
| `garam-desktop/internal/remote` | | the host and the viewer |
| A chat's rising number and reads by page | | in `garam-desktop/internal/message` |
| What waits for the owner, as one list | the page's own joining | in the desktop's core, for its Inbox and for Home |

## What keeps a login on its PC

1. **There is no word for it.** The table of §8 is a closed set of Go
   types in `lib/remote`, and none has a field for a login, a key, a
   path or an environment. The host encodes those types alone.
2. **The host's package cannot reach one.** `internal/remote` imports
   `lib/remote` and the declared reads of `internal/message`,
   `internal/participant` and `internal/ask`, and the list of §9. A
   check in CI, as `tooling/ci/bot-boundary.sh` is, lists all it
   depends on, through others too, and fails on `secret`,
   `claudesettings`, `egress`, `tokenbroker`, `place` or a start of a
   program. `internal/engine` is among them today, by
   `internal/participant`: it is the catalog of engines and holds no
   login.
3. **A test looks for one in what leaves.** A made-up home, keyring and
   daemon hold a different marked value in each place a login, token,
   key or secret is kept. The test makes every request of the table and
   every push, reads each envelope before it is sealed and every byte
   sent, and fails on a mark, plain or in base64 or hex. Its control
   puts a mark in a chat message and must find it. A row added to the
   table without a case in the test fails it.
4. **A bot's own words are read for the form of a secret** before they
   are sealed, by the rule that already takes secrets out of a step
   ([ADR-0417](./0417-a-bots-work-has-a-name-the-bot-gives-it-and-its-steps-and-output-are-shown-to-the-person-of-the-conversation-alone.md)
   decision 3), and what matches is left out and said. This knows forms
   and not every secret.
5. **garam takes no plain text.** Its routes accept an envelope of the
   known version and size and refuse anything else, and neither it nor
   the PC logs one.
6. **Sign-in to an engine stays a screen of the PC**, and the engine is
   started there by the daemon as for any other message.

## Order of the work

Each row is one pull request. Lines are a guess, tests included.

| # | Repository | What | Lines |
|---|---|---|---|
| 1 | garam | `lib/remote`: list, approval, envelope, table, vectors | 2,500 |
| 2 | garam | `api/`: a device's list, envelopes, stream; both clients generated | 900 |
| 3 | garam-server | rows, routes, stream, limits, sweep, removal | 2,500 |
| 4 | garam | a chat's rising number and reads by page in the hub | 900 |
| 5 | garam | the host: on and off, the table, receipts, the checks of a login | 2,500 |
| 6 | garam | Settings, Devices: list, approve by number, remove | 1,500 |
| 7 | garam | the viewer: another PC's bots in the chat list, the sealed copy, words that wait | 2,500 |
| | | **First release: one PC's app talks with another PC's bots** | |
| 8 | garam | what waits and what runs as one list of the core with a number and a rule; the desktop's Inbox reads it; a card's title | 1,800 |
| 9 | garam-server | pushes to Apple and Google, the extension's token; cluster bots' works in every organization | 1,700 |
| 10 | garam | the phone app: sign-in, QR, Home, chats, questions, progress | by the choice of its framework |
| 11 | garam | the phones' extensions and the words on the lock screen | 1,000 |
| 12 | garam | an organization's Cowork on the phone, read only, from garam | by the framework |
| 13 | garam | a personal Cowork page as a row of the table, read only | 600 |
| 14 | garam (`bot/`) | an answer's words as they are written: a release of interfaces 9 and 12, with a record of its own | 1,500 |

- 1 and 4 begin at once, and 2 follows 1. 3 and 5 follow 2. The outside
  review reads 1 while 3 to 7 are built.
- 7 is tested with two apps, a garam and a daemon in one run, in which
  the network is cut, a Pod is stopped, an envelope is dropped, repeated
  and changed, and a removal is hidden.
- 8 and 14 help the PC's own screens as much, so they need not wait for
  the phone.

## Rejected alternatives

- **garam reads the chats and keeps them sealed at rest**, as it does an
  organization's. Rejected by the owner's direction: garam would hold
  the keys.
- **Devices that garam's session list alone names.** garam could add
  one.
- **One key for the account, copied to each device.** Removing a device
  then means a new key everywhere, and one lost phone opens all that was
  recorded.
- **A direct connection between the devices**, by hole punching or a
  VPN. It fails on many networks and still needs a relay, shows each
  device the other's address and holds no word for a PC that is off.
- **Noise or TLS inside a relayed connection, with HPKE for what
  waits.** Two protocols and two sets of tests for one chat.
- **A WebSocket.** Nothing here needs bytes both ways at once, and the
  event stream is what garam and the app already run.
- **Forwarding the hub's calls or the daemon's API.** They hold
  settings, secrets and sign-ins, and each new one would be open from
  outside by default.
- **A press of "Yes, that's me" without a number.** A press is made
  without looking, and garam could send the question.
- **A list of what waits kept at garam or on the phone.** garam would
  read it, and a second list says that a question waits after it was
  answered.
- **A recovery code.** It is one more thing that opens everything, for
  chats that stay on the PC anyway.

## Consequences

- The PC must be on, awake and running the app for an answer. The app
  says so where remote use is turned on.
- garam-server keeps bytes it cannot read, for a bounded time and size,
  and cannot help a person read them.
- Support cannot see why a chat is not there. The app's own page of a
  device says when each side last heard the other.
- An envelope for each device costs the host one sealing for each. A
  person's few devices make this nothing; hundreds would not be.
- The person's bots work with a viewer of an older version, which shows
  what it knows and says that it needs a newer one.

## Signs the decision was wrong

- People turn remote use on and then wait for a PC that sleeps.
- Rows for `live` envelopes are more than a tenth of the database's
  writes. The step after is a relay between Pods.
- People type the six digits wrong more than once in twenty, or approve
  a device they did not hold.
- A row is asked for that would carry a login, a file or a setting.
- People answer a question on Home and find that it was another one.
- The outside review changes more than the fields of the envelope.

## Open questions

| # | Question | Choices | Proposed |
|---|---|---|---|
| 1 | Which bots are reached | the owner's personal ones; also those with a seat in an organization | personal ones first; a seat's bot with a switch of the organization's |
| 2 | "Allow from now on" and `skill` or `connector` cards from a viewer | at the PC alone; after the unlock | at the PC alone |
| 3 | How long words wait | 1, 7 or 30 days | 7 |
| 4 | Words on the lock screen at first | shown; "New message" | "New message" |
| 5 | Pictures from the phone | in its first release; after | after, as sealed parts |
| 6 | An answer's words as they are written | before the phone's release; after | before it: a phone chat without them feels slow |
| 7 | X-Wing | from the start; as a second suite | second suite, before the phone's release if its library has it |
| 8 | The outside review | before the first release between two PCs; before the phone's | before the first of either |
| 9 | How long an unused device stays listed | for good; 90 days as its session | listed for good and shown as unused, since its session has ended |
| 10 | The oldest iPhone and Android | iOS 17 and Android 10; newer | iOS 17, which CryptoKit's HPKE needs; Android with the framework |
| 11 | Work names told to garam (ADR-0417 decision 10) once the phone gets them sealed | go on, for the web; stop with remote use on | go on, and the screen that turns remote use on says it |
| 12 | A question's title | a new field the bot gives; the first line of its words | the new field, with the first line where it is empty |
| 13 | An answer to a `choose` card for a PC that is off | waits as words do; refused | waits: the digest keeps it from answering anything else |

The switch that stops what starts by itself (§5) is the other
decision's. The phone's framework is being tried apart.

## Sources

- [RFC 9180](https://www.rfc-editor.org/rfc/rfc9180.html) (HPKE),
  [RFC 9420](https://www.rfc-editor.org/rfc/rfc9420.html) (MLS) and
  [RFC 6189](https://www.rfc-editor.org/rfc/rfc6189.html) (ZRTP)
- [Go 1.27's `crypto/hpke`](https://pkg.go.dev/crypto/hpke@go1.27.4) and
  [the audit of Go's cryptography](https://go.dev/blog/tob-crypto-audit)
- CryptoKit's HPKE,
  <https://developer.apple.com/documentation/cryptokit/hpke>, and its
  hybrid suite,
  <https://developer.apple.com/videos/play/wwdc2025/314/>
- [Android's HPKE](https://developer.android.com/reference/android/crypto/hpke/package-summary)
- [The audit of OpenMLS](https://blog.openmls.tech/) and
  [that of vodozemac](https://matrix.org/blog/2022/05/16/independent-public-audit-of-vodozemac-a-native-rust-reference-implementation-of-matrix-end-to-end-encryption/)
- [iOS's notification service extension](https://developer.apple.com/documentation/usernotifications/unnotificationserviceextension)
  and
  [background pushes](https://developer.apple.com/documentation/usernotifications/pushing-background-updates-to-your-app)
- [Receiving a message on Android](https://firebase.google.com/docs/cloud-messaging/android/receive)
  and
  [its priority](https://firebase.google.com/docs/cloud-messaging/android-message-priority)
