# ADR 0447: An owner talks with the bots of their PC from their other devices through garam, which carries only what the devices sealed for each other

> Status: accepted, built in part (§Order of the work, 1, 2 and 4, and of
> 5 the PC's keys, its list, the chats and the owner's words); supersedes in part
> [ADR-0417](./0417-a-bots-work-has-a-name-the-bot-gives-it-and-its-steps-and-output-are-shown-to-the-person-of-the-conversation-alone.md)
> decision 10: a work's name was the one word to leave the PC, and is
> now sealed for the owner's devices and not told to garam while remote
> use is on; superseded in part by
> [ADR-0457](./0457-an-approved-browser-talks-with-the-bots-of-the-owners-pc-and-a-bot-without-isolation-is-used-and-known-only-at-its-pc.md)
> (an approved browser may be a viewer; a bot without isolation is told
> to no other device; the app lock, the number of what waits, a reply
> from a notification and letters between the owner's PCs) and by
> [ADR-0459](./0459-what-an-owners-devices-exchange-is-fixed-in-a-public-spec-as-one-form-of-json-that-gives-the-same-bytes-in-every-language.md)
> (the form of what is signed, and a third kind of envelope); superseded
> in part by
> [ADR-0488](./0488-a-release-holds-remote-use-garams-answer-says-who-uses-it-and-no-answer-is-a-no.md)
> (a release holds remote use), by
> [ADR-0514](./0514-a-signed-in-phone-can-ask-one-of-the-owners-pcs-to-show-its-approval-code.md)
> (a signed-in phone can ask a PC to show its code) and by
> [ADR-0518](./0518-the-phone-changes-an-organizations-cowork-pages-over-the-version-read-and-keeps-unsaved-words-locked-until-they-are-saved.md)
> (an organization's Cowork on the phone is no longer read only)
> Date: 2026-12-27

§What was settled with the draft holds the choices the owner made. Facts
about this repository were read at
d3d7c2b309a52114cd0c7d74d9d41fdc22f29373.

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
- What was settled with the draft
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
- **A bot still runs on its owner's PC alone**
  ([ADR-0323](./0323-a-personal-bot-runs-only-on-its-owners-pc-and-servers-and-clusters-hold-an-organizations-things-alone.md)).
  This record moves words and no bot.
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
2. **A device has three key pairs that it makes itself:**

   | Key | For | Used |
   |---|---|---|
   | Identity, ECDSA P-256 | signs envelopes, receipts and key documents | in the background too |
   | Approval, ECDSA P-256 | signs an entry of the list and the approval of a `send` card, and nothing else | only as the person unlocks it, each time |
   | Receiving, X25519 | what others seal to | changed weekly (§2.6) |

   None is the session's key, so signing in again makes no new device,
   and none goes into a backup.
3. **What holds the approval key to its rule differs by device**, and
   the app says so:
   - **iPhone:** the first two keys are in the Secure Enclave, which
     holds P-256 keys alone. The approval key is made with
     `userPresence`, so the system asks for the face, the finger or the
     passcode at each use. The others are readable after the first
     unlock since the restart, for work in the background.
   - **Android:** both are in the Android Keystore, in secure hardware
     where the phone has it. The approval key asks for the person at
     each use (`setUserAuthenticationParameters` with 0 seconds, which
     takes the screen lock's code too from Android 11 on). Taking the
     screen lock away destroys it, and the phone is approved anew.
   - **A PC is weaker.** Its keys are in the keyring. garam asks for the
     system's password before it uses the approval key, but the keyring
     itself does not: a program that runs as the person could use it. It
     could read the chats on that PC as well. The list shows which
     device approved which, and an approval made on a PC proves less.
4. **The devices are a signed list and not garam's rows.** An entry adds
   or removes one device. It names the hash of the entry before it and
   is signed by the approval key of a listed device. An entry that adds
   one holds its identity and approval keys, its first key document, its
   name, its kind, its suites and its **role**: host, viewer or both.
   The first entry is signed by the first device itself. garam stores
   and hands out the list. A device follows only entries that go on from
   the last it has seen, and keeps that place across restarts.
5. **A role is signed and binds.** A viewer takes chats, receipts and
   answers from a host alone, and a host takes requests from a viewer
   alone. So a phone cannot pose as the PC. A role changes only by a new
   approval.
6. **A receiving key is vouched for by its device.** It comes in a key
   document: the device, the suite, the key's number, a sequence that
   only rises and the time, signed by the identity key. Others refuse a
   document with a lower sequence than the last they took, and one with
   the same sequence and other bytes. An envelope names the key's
   number. A garam that hands out a key of its own is refused, and one
   that hands out an old key gets an envelope the recipient answers with
   its newest document, to which the sender seals again under the same
   number and message ID (§4.5).
7. **garam alone can therefore approve nothing and read nothing.** An
   entry it writes has no signature of a listed device. A list it makes
   from nothing does not go on from the one a device holds, and an older
   one is behind it; both are refused. A session garam makes gives a
   caller the sealed bytes and no key.
8. **An approval begins in Settings of a device in use**, never from a
   notice, a link or the phone's camera app. It lasts two minutes and
   works once. **Both sides check each other**, in one of two ways:
   - **By QR, where one of the two has a camera.** The device that shows
     the code puts in it a fresh 256-bit secret, which garam never sees,
     and the hash of its keys, name, kind and role. The other checks
     what garam carried against that hash, and answers with its own of
     these and an HMAC over all of it under the secret. The one in use
     adds the list's latest hash to its part. So the one that scans
     knows whose code it was, and the one that shows knows who scanned.
   - **By two numbers of six digits, between two PCs.** The new device
     sends a hash of its keys, name, kind, role and a random value. The
     old one sends its own of these and the list's latest hash. Only
     then does the new one show what it hashed. Both work two numbers
     out from all of it. The new device shows the first, and the person
     types it on the old one. The old one then shows the second, and the
     person types it on the new one. Each refuses any other number.
9. **The new device takes only the list that it checked.** It must go on
   from the hash it was told, and the entry that adds it must be signed
   by the approval key it checked in that same approval. A garam that
   plays the old device to it is refused there.
10. **What this rests on.** The hash sent first is the commitment of
    ZRTP (RFC 6189): something in between has one guess in a million on
    each side, and a wrong one ends the approval. Five in an hour end
    approvals for that hour, counted by the device itself. It is not
    Matrix's `m.sas.v1`, in which each person compares what both devices
    show and says that it matches. Here each number is typed, since a
    press of "It matches" can be made without looking.
11. **The person then confirms on both.** On the device in use it takes
    the approval key. The screen names the new device, its kind and its
    role, and says that it will read every chat of the PCs and that
    nobody else asks for this. The new one names the device it is about
    to follow. There is no "always allow". That is what stands against a
    stranger who has the owner scan the stranger's code, or who
    photographs the owner's.
12. **Every device tells of a new one**, by a notice that does not go
    away by itself, with a button that removes it.
13. **With every device lost, the list starts anew.** After signing in,
    a person begins a new list on a new device.
    - **A PC is added to it by the approval above**, both ways, once it
      was begun in that PC's Settings too, after the system's password.
      The PC then leaves its old list.
    - **The PC never asks first.** Word from garam that there is a new
      list opens no window, no notice and no button there. Settings
      shows which list the PC follows and when each of its devices was
      heard.
    - What waited at garam cannot be opened, and is deleted. The chats
      are on the PC, so what is lost with a PC is what is lost today.
      Where one device is left, it approves the next. There is no
      recovery code.

### 2. Removing a device

1. **Any listed device, or the PC, removes another** with an entry
   signed by its approval key. garam then also ends that device's
   session, closes its stream at once, ends its other tokens, the
   notification extension's among them (§7.4), and deletes what waits
   for it.
2. **The host stops by itself.** From the entry on it opens nothing from
   the device and seals nothing to it, whatever garam goes on doing. No
   key is shared by the devices, so none has to change.
3. **Removed is shown only as the host says so.** The host answers with
   a sealed receipt of the entry. Until it comes the screen says "Not
   confirmed by <PC> yet" and that turning remote use off at that PC
   works without garam.
4. **A removal that garam hides is noticed only where another word gets
   through.** Every envelope carries the hash of the newest entry its
   sender knows. A host that sees one it was not given stops all remote
   use and says why, until it has the entries. A garam that holds back
   the removal and every envelope of the devices that know of it keeps
   the host in the dark for as long as it does so. What tells the person
   is the missing receipt, and what helps is the switch at the PC.
5. **What the device had received stays readable to whoever opens it.**
   The app deletes its copy when it learns of its removal. A device that
   is never on again does not, and the screen says that.
6. **A receiving key is changed weekly by a device that is on.** The
   device first takes what waits, then tells its new key, and destroys
   the old private half 8 days later. So whoever steals a device's keys
   and has recorded its envelopes opens those of about the last two
   weeks, and of the time the device was off beyond that. The chats kept
   on it are another matter (§6).
7. **Two changes at once are put in order by garam and by the hash.**
   garam takes an entry only where it names the newest one. The device
   that comes second reads and checks the new entries, shows the person
   what changed and signs again, with a new unlock. An entry of a device
   that was removed meanwhile is void. Two devices that remove each
   other leave the first entry standing. Two lists that part from each
   other can only come from garam or from a copied key: a host that sees
   them stops all remote use for good, and the owner chooses at the PC.
8. **A device that starts reads the list first**, then the key documents
   and only then the envelopes. It opens none before it has checked the
   entries it was given.

### 3. Sealing between devices

1. **HPKE (RFC 9180) seals each envelope to one device, and the sender's
   identity key signs it.** The suite is DHKEM(X25519, HKDF-SHA256),
   HKDF-SHA256 and ChaCha20-Poly1305. An envelope for three devices is
   three envelopes.
2. **An envelope is a head and a body.** The head holds the version, the
   account, the sender, the recipient and the number of its key, the
   sender's list hash, the kind and its counter, the time, the end, the
   encapsulated key and the hash of the ciphertext. The signature is
   over the head, as the bytes that were sent. The head without its last
   two fields is HPKE's `info`. The recipient checks the list and
   the signature before it opens anything. A `live` number it has seen
   is dropped unopened; a `kept` one is judged once opened (§4.5).
3. **Every signature says what it is for.** An entry of the list, a key
   document, an envelope, a step of an approval and the approval of a
   `send` card each begin with a text of their own, the version in it.
   What was signed as one is refused as another.
4. **One way for everything.** A word that waits a day and a step that
   is shown at once are the same envelope, so there is one format to
   review and test, and no session to set up or resume.
5. **Times are the sender's, so they have a tolerance** of 5 minutes. A
   host and a viewer that are both connected compare their clocks. Where
   they are further apart, both say that a clock is wrong, and what ends
   within minutes is refused. garam's clock is not asked.
6. **What is ours is small.** The
   primitives and HPKE come from the platforms' libraries. The list, the
   key document, the approval and the envelope's head are composed here.
   An outside review of them is settled by the owner before the first
   release outside. The test vectors every client is held to are
   published with the format.
7. **The suite has a number, in the device's entry and its key
   documents.** The hybrid with ML-KEM-768 (X-Wing) becomes a second
   number once each client's library has it (§The protocols compared).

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
3. **Two kinds, each with a counter of its own** for each sender and
   recipient, kept in the same transaction as what the envelope did:

   | | `kept` | `live` |
   |---|---|---|
   | For | words, answers, receipts, taking back | steps, what changed, a stop, a `send` approval |
   | Kept by garam | until the recipient's receipt or its end | until it is sent, or its end of one or two minutes |
   | A number that was seen | opened, and its message ID compared (5) | dropped |
   | A number that is missing | told to the sender and the person | nothing: 4 repairs it |

4. **The host's own record repairs every loss of a `live` one.** The hub
   gives each change of a chat a rising number. A viewer asks for what
   changed after the last it has, a page at a time. A dropped envelope,
   a new device and a day without network are all that one question.
5. **A `kept` number stands for one message, however often it is
   sealed:**
   - A number counts as used only once its envelope was opened, in the
     same transaction as what the envelope did. One that could not be
     opened, or whose work did not commit, used none.
   - The sender keeps the message until the receipt, and sends it again
     where its number is missing. An envelope sealed again, to a new key
     too, has the same number and the same message ID.
   - A used number that comes again is opened, and its message ID is
     compared with the one kept for that number. The same ID gets the
     same receipt and nothing is done again. Another ID is refused, with
     no receipt of "Received", and the sender must be approved anew.

   What only ran out is not missing: garam deletes the body at its end
   and keeps the signed head for 30 days, from which the recipient sees
   the number and that its time was over.
6. **Nothing is done twice.** A request carries the message's ID, drawn
   by the viewer, which is unique in `hub.db` and at the daemon, so
   sending again after a lost answer does nothing twice.
7. **Progress is sent only to who looks.** A viewer says that a chat is
   open and says so again every 30 seconds. While it does, the host
   sends its works and changed steps, gathered for half a second. No
   step leaves the PC otherwise.
8. **A stop ends after one minute** and names the work. A host that gets
   it later, or once that work has ended, does nothing and says so.
9. **A lost stream is opened again** after one second, doubling to 30,
   with a random part. garam writes a comment every 30 seconds, and a
   device that hears nothing for 90 opens it anew, as for Cowork.
10. **A device put back to an earlier copy of itself** gives a used
    number to a new message, which 5 refuses. Its person sees that the
    word was not taken, and the device is approved anew.

### 5. Words for a PC that is off

1. **They wait at garam, sealed, for 7 days**, at most 200 for a host
   and 32 MiB for an account, 64 KiB each. A full box refuses the next
   and the viewer keeps it and says so. The end is signed with the
   envelope: the host does not act on one that comes later, by its own
   clock and 5 minutes of tolerance. Until its end garam can hold a word
   back and give it late.
2. **What the person sees names who says it:**

   | Shown | Known from |
   |---|---|
   | Waiting to be sent | this device alone has it |
   | Waiting for <PC>, which is off | garam took it |
   | Received | the host's sealed receipt |
   | Working, Done, Failed | the host's record |
   | Not delivered | its 7 days ended, with a button to send again |

   One that waits can be taken back on the device that wrote it, until
   the receipt. Taking back is a signed `kept` envelope that names the
   message, and not a request that garam delete a row. The screen says
   "Taken back" once the host's receipt says so. A change is a taking
   back and a new word.
3. **They are the owner's chat.** The host adds them in the order they
   were written, marked with the device, as turns of the one
   conversation
   ([ADR-0446](./0446-the-owners-chat-with-a-bot-on-their-pc-is-one-conversation-and-goes-on-from-the-chats-latest-messages-where-the-engine-cannot.md)).
   They are not mail and not a notice to a bot.
4. **The host reads all that waited before it does any of it**, up to
   the last number garam names. What was taken back is so never begun.
   Where a number of a device is missing, what waited from that device
   stands in the chat under "Something before this has not arrived",
   with a "Start" button, until the number comes. garam can keep back a
   last envelope with nothing after it, and the host cannot see that
   until that device's next one.
5. **Then the words start their turns**, in their order and one turn at
   a time, as those typed at the PC do. The engine makes no difference.
   The decision on waking bots defines one switch that stops all that
   starts by itself. This record uses it and defines none: while it is
   on, words that waited stand in the chat with a "Start" button, on
   every device, and words that come while the PC is connected start as
   always.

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
4. **The extension is native and small.** App and extension are in one
   App Group, whose shared Keychain items hold what the extension needs:
   the receiving keys, the newest checked list and a token that reads
   this device's envelopes and nothing else. The identity key and the
   approval key are not in the group. garam ends the token in the same
   transaction that takes the removal of the device, and at sign-out.
   The extension never refreshes the session, since a refresh token is
   spent once, and leaves the envelope for the app to acknowledge.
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

- **A `send` card is approved for this moment and once.** As the viewer
  opens the card, the host gives it a random value for that card and
  that device, which works once and ends 2 minutes later by the host's
  own clock. The viewer draws the recipient and the whole text. The
  approval key signs the card, its digest, the button and the value, as
  the person unlocks it. The host checks all of it against its own row
  and does what the row says. So an approval that garam holds back is
  worth nothing when it comes. A viewer that cannot draw the whole card
  offers no button. The values are kept in memory alone, and a restart
  ends them.
- **The table does not limit what a bot does when it is asked.** Whoever
  holds an unlocked phone can have a bot read files of its workspace and
  say what is in them, within what that bot may do at the PC. What
  stands against that is an app lock, which the app offers at its first
  start, and the phone's removal. Only a `send` asks for the person
  again.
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
   - A `send` card is answered only while the PC is connected, by the
     host's value of §8. An answer to it does not wait.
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
| Which device sent to which, when, and whether a push was asked for | Whether an envelope is a word, an answer or a receipt |
| The kind of each envelope, `kept` or `live`, its number and when it ends | What it asks for |
| The size of each envelope, rounded up to 1, 4, 16 or 64 KiB | Its exact size |

garam knows the names of the owner's bots and that one is working by
[ADR-0398](./0398-the-menu-holds-the-persons-own-space-above-the-chosen-organization-one-mark-shows-what-a-bot-is-doing-and-a-person-has-a-bot-of-their-own-do-a-task-of-theirs.md),
so it can guess from the times which bot was spoken with. Apart from
this channel, a PC's works are to be told to garam by the short names
the bots give them, for their owner's other screens
([ADR-0417](./0417-a-bots-work-has-a-name-the-bot-gives-it-and-its-steps-and-output-are-shown-to-the-person-of-the-conversation-alone.md)
decision 10). garam could read those names. A PC with remote use on
tells it none and takes back those it told, by the empty report the
route already has, so the web says "Working" without a name. The screen
that turns remote use on says that in one line.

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
  every message. The weekly receiving key bounds that to about two
  weeks, and to longer for a device that was off. The chats are on the
  same device for longer than that, so a finer secret protects little
  that the device does not give away itself.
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

Each row is one pull request, and 8 is two. Lines are a guess, tests
included. The format is whole from the first row: the head, the
counters, the key document, the roles, both approvals and the `send`
approval are written down with test vectors before anything uses them,
so no later step changes what is on the wire. Two vectors are of a
used `kept` number: the same message sealed again to a new key, which
gets the same receipt, and another message, which is refused.

| # | Repository | What | Lines |
|---|---|---|---|
| | | **Step A, for ourselves: two PCs, both on, words alone** | |
| 1 | garam | `lib/remote`: the format whole, the list, key documents, envelopes, the approval by two numbers, vectors | 2,200 |
| 2 | garam | `api/`: a device's list, key documents, envelopes, stream; both clients generated | 800 |
| 3 | garam-server | rows, routes, stream, the append by hash, removal | 1,700 |
| 4 | garam | a chat's rising number and reads by page in the hub | 900 |
| 5 | garam | the host: on and off, chats and words, receipts, the weekly key, the checks of a login | 1,900 |
| 6 | garam | Settings, Devices: list, approve, remove and its receipt, join a new list | 1,500 |
| 7 | garam | the viewer: another PC's bots in the chat list, their chats and writing | 1,400 |
| | | **Step B, the first release outside, between two PCs** | |
| 8 | garam and garam-server, one each | words that wait 7 days, taking back, heads kept, limits and sweep | 1,800 |
| 9 | garam | works and steps as they go, a stop | 1,000 |
| 10 | garam | the viewer's sealed copy | 800 |
| 11 | garam | questions answered from a viewer, the `send` card and its value | 1,300 |
| | | **Step C, the phone** | |
| 12 | garam | what waits and what runs as one list of the core with a number and a rule; the desktop's Inbox reads it; a card's title | 1,800 |
| 13 | garam-server | pushes to Apple and Google, the extension's token; cluster bots' works in every organization | 1,700 |
| 14 | garam | the phone app: sign-in, the approval by QR, Home, chats, questions, progress | by the choice of its framework |
| 15 | garam | the phones' extensions and the words on the lock screen | 1,000 |
| 16 | garam | an organization's Cowork on the phone, read only, from garam | by the framework |
| 17 | garam | a personal Cowork page as a row of the table, read only | 600 |
| 18 | garam (`bot/`) | an answer's words as they are written: a release of interfaces 9 and 12, with a record of its own | 1,500 |

- **Step A is used by us and released to nobody.** It holds two PCs, the
  approval, the removal with its receipt, the change of a key and words
  while both are on. A word for a PC that is off is not taken. The
  switch is not in a released app.
- 1 and 4 come first, 2 follows 1, and 3 and 5 follow 2. The outside
  review is settled before Step B is released.
- 7 is tested with two apps, a garam and a daemon in one run, in which
  the network is cut, a Pod is stopped, an envelope is dropped, repeated
  and changed, a key document is swapped, a removal is hidden and a
  false device is put between the two. 8 and 11 add an envelope held
  back until after its end and an approval given late.
- 11 leaves one part of the specification's Section 9.5 to a later row:
  the PC does not show an answer that a missing number stands before,
  and the owner cannot have it go there. It waits until the number came
  or ended.
- Before 14, a phone of each kind shows that the approval key asks at
  each use, and that the extension reads the shared items while the
  phone is locked.
- 12 and 18 help the PC's own screens as much, so they need not wait for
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
- **A press of "Yes, that's me" alone.** A press is made without
  looking, and garam could send the question.
- **A number typed on one side alone.** It tells the old device who the
  new one is, and leaves the new one to believe whoever answers it.
- **One key for signing, behind a prompt the app draws.** The key signs
  receipts in the background, so nothing but the app's word would say
  that the person was there.
- **An approval of a `send` with an end by the phone's clock.** garam
  could give it at any time until then, and clocks differ.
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
- People type a number wrong more than once in twenty, or approve a
  device they did not hold.
- Numbers of `kept` envelopes go missing without anybody holding them
  back.
- A row is asked for that would carry a login, a file or a setting.
- People answer a question on Home and find that it was another one.
- A review changes more than the fields of the envelope.

## What was settled with the draft

The owner settled these on 2026-12-27, from the choices the draft gave.

| # | Question | Not taken | Settled |
|---|---|---|---|
| 1 | How a new device is approved | a press alone | a QR code with a phone and two numbers of six digits between PCs, since garam could send the question a press answers |
| 2 | Which bots are reached first | those with a seat in an organization | the owner's personal ones alone |
| 3 | The outside review | none named | settled by the owner before the first release outside |
| 4 | Work names told to garam (ADR-0417 decision 10) with remote use on | go on, for the web | stop, and the screen that turns remote use on says in one line that the web then shows "Working" alone |
| 5 | Words on the lock screen at first | shown | "New message" |
| 6 | "Allow from now on" and `skill` or `connector` cards from a viewer | after the unlock | at the PC alone |
| 7 | How long words wait | 1 or 30 days | 7 days |
| 8 | Pictures from the phone | in its first release | after it, as sealed parts |
| 9 | An answer's words as they are written | after the phone's release | before it: a phone chat without them feels slow |
| 10 | X-Wing | from the start | as a second suite, before the phone's release if its library has it |
| 11 | How long an unused device stays listed | 90 days, as its session | for good, shown as unused, since its session has ended |
| 12 | The oldest iPhone and Android | newer ones | iOS 17, which CryptoKit's HPKE needs, and Android 11, from which a key asks for the person or the screen lock's code at each use |
| 13 | A question's title | the first line of its words | a new field the bot gives, with the first line where it is empty |
| 14 | An answer to a `choose` card for a PC that is off | refused | it waits: the digest keeps it from answering anything else |

## Open questions

- A bot with a seat in an organization is not reached from a viewer.
  That takes a switch of the organization's and a decision of its own.
- The phone's framework is being tried apart.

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
- Keys on an iPhone:
  [the Secure Enclave](https://developer.apple.com/documentation/security/protecting-keys-with-the-secure-enclave),
  [`userPresence`](https://developer.apple.com/documentation/security/secaccesscontrolcreateflags/userpresence),
  [items read after the first unlock](https://developer.apple.com/documentation/security/ksecattraccessibleafterfirstunlockthisdeviceonly)
  and
  Keychain items an app and its extension share,
  <https://support.apple.com/guide/security/app-protection-and-app-groups-sec1a976c067/web>
- Keys on Android:
  the Keystore,
  <https://developer.android.com/privacy-and-security/keystore>, and
  [`setUserAuthenticationParameters`](https://developer.android.com/reference/android/security/keystore/KeyGenParameterSpec.Builder)
- Keys on a Linux PC:
  [the Secret Service specification](https://specifications.freedesktop.org/secret-service/latest-single/),
  which mandates no form of access control
- Matrix's `m.sas.v1`,
  <https://spec.matrix.org/latest/client-server-api/#short-authentication-string-sas-verification>
