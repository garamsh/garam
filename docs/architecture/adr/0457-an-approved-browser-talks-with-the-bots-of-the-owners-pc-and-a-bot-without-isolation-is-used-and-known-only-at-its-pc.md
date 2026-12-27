# ADR 0457: An approved browser talks with the bots of the owner's PC, and a bot without isolation is used and known only at its PC

> Status: accepted, not built; supersedes in part
> [ADR-0447](./0447-an-owner-talks-with-the-bots-of-their-pc-from-their-other-devices-through-garam-which-carries-only-what-the-devices-sealed-for-each-other.md)
> (context "No web page opens it"; §2.1 and settled choice 11 for a
> browser; §6.3 and §8 on the app lock; §9.3 and §9.6 on the number),
> [ADR-0451](./0451-one-bot-runs-without-isolation-where-its-owner-turns-it-on-at-that-pc-with-the-systems-password-and-this-replaces-developer-mode.md)
> (decisions 5, 7, 11, 13 and 19 on the owner's other devices and on
> errands) and
> [ADR-0398](./0398-the-menu-holds-the-persons-own-space-above-the-chosen-organization-one-mark-shows-what-a-bot-is-doing-and-a-person-has-a-bot-of-their-own-do-a-task-of-theirs.md)
> (decisions 6 and 8 for a bot without isolation)
> Date: 2026-12-27

Facts about this repository were read at
9416e1b40658cb575f2b8369ee0806f67d5600e5, and browsers on 2026-12-27.
**Host** and **viewer** are ADR-0447's words, and "§" with a number is a
section of that record.

## Contents
- Context
- Decision
- What code from garam's server means
- When a page's code is hostile
- What a PC tells garam of a bot
- Order of the work
- What is tested
- Rejected alternatives
- Consequences
- Signs the decision was wrong
- Open questions
- Sources

## Context

- **The owner decided** (2026-12-27) that a browser they approved may
  talk with the bots of their PC, in the same release as the phone app,
  and that a bot that runs without isolation is not usable from any
  other device: not a phone, not another PC, not a browser. Of the two
  ways given for that, not shown at all was chosen.
- ADR-0447 kept the web out because a page's code comes from garam's
  server each time it opens. That is still so. What changed is that the
  owner takes a browser with less protection than an app, where it is
  off at first and says so.
- ADR-0451 shows a bot without isolation on the owner's other devices
  with the words "Not isolated". Whoever holds one of those devices
  could then ask that bot for anything on the PC.
- Smaller changes to ADR-0447 were settled after it merged. They are
  here too (decisions 24 to 28), so that nobody writes a record for
  each.

## Decision

### The browser as a device

1. **A browser is a viewer of the kind `browser`.** It is listed, sealed
   to and removed as any device. Signing in to garam opens nothing: a
   phone or a PC already in use approves it once (§1.8 to §1.12). The
   browser shows the QR code and a phone scans it, or two numbers of six
   digits are typed between it and a PC. It never asks for the camera.
2. **A browser approves and removes nobody.** Its kind is in its signed
   entry, and every device refuses a list entry signed by a browser. The
   one thing it signs about the list is its own leaving (decision 7).
3. **"Use on the web" is a switch of each PC, off at first,** in that
   PC's app and nowhere else. A browser that is approved reads nothing
   of a PC where it is off. Turning it off refuses every request of
   every browser at once, and a browser that hears so deletes what it
   has of that PC. Approved browsers stay in the list.
4. **It is served the table of §8,** with the limits of decision 13. Its
   screen is the chat the web already has, drawn from `lib/design`; no
   screen is designed for it, Home among them. What waits for the owner
   is a mark in the chat list and the card in its chat.

### When an approval ends

5. **An approval of a browser is void 30 days after it was last
   opened.** This is a rule of an entry of that kind, so no approval key
   has to sign anything.
   - **Each host counts for itself.** Opening the page sends a signed
     `opened` word. garam keeps the last one for each browser and host
     for 30 days, and decides nothing by it. A tab left open says it
     once a day, and only after a person used the page that day.
   - From then on the host answers the browser "released" and seals
     nothing to it. It keeps that verdict across restarts, and no later
     word brings the entry back. The browser deletes its keys and copy
     and offers to be approved again.
   - The list of devices shows "Released, not used for 30 days". The
     next time a person signs a change of the list, the app adds the
     removal of released browsers to it.
   - Phones and PCs stay listed for good, as settled before.
6. **A PC that was off, and a clock that is wrong:**

   | Case | What the host does |
   |---|---|
   | The PC was off while the browser was used | as it starts it reads the waiting `opened` words before it judges any browser, and counts each at its signed time, never later than now |
   | The PC was off for longer than 30 days and nothing waits | the browser is released |
   | The PC's clock and the time garam answers with differ by more than 5 minutes | it refuses browsers, says that a clock is wrong, and releases nobody |
   | The PC's clock goes back | it counts from the latest time it held while the two agreed |
   | The browser's clock is wrong | a word signed in the future is refused, and the page says that its clock is wrong |

   garam's time is only a second opinion: it can stop a browser and
   cannot keep one alive.
7. **Signing out deletes the keys and the copy, and the browser leaves
   the list.** As it is approved, a browser signs its own leaving, which
   names its entry and nothing else, and gives it to garam. garam hands
   it out when that web session ends for whatever reason: signed out,
   revoked from elsewhere or expired. So leaving needs no key that is
   already gone. A garam that uses it early only shuts a browser out,
   which it can do anyway.

   | Case | What happens |
   |---|---|
   | Signed out in another screen of garam's web | the sign-out passes through the chat's origin, which answers `Clear-Site-Data` for storage and cookies, and its session ends with the other |
   | No network | keys and copy are deleted first and the page is closed to use. The rest is done as the network returns. Until then the entry stands, with no key left that could use it |
   | Several tabs | a profile is one device. One tab holds the stream and the others hear it. Each closes its store and empties its screen as one signs out; one that slept finds no key when it wakes |
   | The browser deleted its storage | the browser is new and is approved anew. The approving screen offers to remove the earlier entry of the same name. Otherwise it leaves as its session ends, or after 30 days |
   | A private window | it is approved for as long as the window is open |

   Safari deletes what a page stored after 7 days of its use in which
   the site was not touched, so there an approval can end sooner. The
   page asks for lasting storage, which a browser may refuse.

### Keys and sealing in a browser

8. **The identity and receiving keys are WebCrypto keys that cannot be
   exported, kept in IndexedDB.** That binds a page's script and not the
   disk: the specification says that the key may be on the disk
   unencrypted. Whoever copies the browser's profile has the keys. The
   copy of the chats is sealed with a third such key, which hides it
   from no more than that.
9. **A browser has a suite of its own, number 2: DHKEM(X25519,
   HKDF-SHA256), HKDF-SHA256, AES-256-GCM.** X-Wing takes the next
   number when it comes.

   | WebCrypto has | Chrome, Edge | Firefox | Safari |
   |---|---|---|---|
   | ECDSA P-256, HKDF, AES-GCM | yes | yes | yes |
   | X25519 | 133 | 130 | 17 |
   | ChaCha20-Poly1305 | on trial from 151 | being added | none found |
   | HPKE as one call | no | no | no |

   - Every host reads both suites from its first release, by Go's
     `crypto/hpke`, and its key document names both. Phones keep suite
     1. A viewer talks with hosts alone, so no phone ever needs suite 2.
   - HPKE's base mode is put together from these calls in a module of
     our own, for suite 2 alone. It is held to RFC 9180's published
     vectors, to the format's and to Go's package in both directions. No
     cryptography library is loaded.
   - A browser without one of the calls is told to update. There is no
     fallback.

### What a browser may ask

10. **A `send` card is approved with a passkey, where the browser has
    one that checks the person.**
    - The passkey is made as the browser is approved, and its public key
      is the approval key of its entry. ES256 and RS256 are taken, since
      Windows Hello may offer only the second.
    - Its challenge is the hash of what §8 has signed: the card, its
      digest, the button and the host's value. The host checks the
      origin, the site's hash, that the person was checked and not only
      present, and the signature, and also the identity key's, since a
      passkey may be on several devices.
    - **It proves less than a phone.** The system's window names the
      site and not the message, so a hostile page can show one card and
      have another approved. One touch is one sending.
    - Without such a passkey the card has no button and says "Answer it
      on your PC or phone".
11. **Notices only while a tab is open,** without words, name or count,
    as a phone's are at first. A page that a browser lets show none
    marks its title. There is no web push and no service worker: the
    phone app is what tells a person who is away, iOS gives web push
    only to a page put on the Home Screen, and a worker is code that
    stays after the tab closes.
12. **A host seals to a browser only in answer to a request signed in
    the last 5 minutes.** An open page asks every 30 seconds (§4.7).
    A browser that is closed is sent only words to delete: a chat, a
    PC's chats or its keys.
13. **A browser is given old messages in small amounts.** The list of
    chats comes first, and a chat's latest 50 messages as it is opened.
    A host gives one browser at most 500 messages an hour and 2,000 a
    day. Past that it answers "Read the rest on your PC" and tells the
    owner on that PC and on their phone, with a button that removes the
    browser. The copy a browser keeps is what it was given, at most 200
    messages of a chat.

### Where the page lives

14. **The chat with a PC's bots has an origin of its own,** apart from
    the console's. In one origin, a script put into any other screen,
    such as one that draws a shared document, could use the keys. The
    menu opens it where Chat is, and it looks the same. Chats with an
    organization's bots stay where they are.
    - The two are still one site, so the origin also has: `__Host-`
      cookies, a check of `Origin` on each call, no CORS answer,
      `Cross-Origin-Opener-Policy: same-origin`, `frame-ancestors
      'none'`, and passkeys bound to its whole host name.
    - Its session reaches the routes of this channel and no other.
15. **Its pages are static files** with no script inside them, and the
    answer's policy allows nothing by default: scripts and calls of its
    own origin alone, no `eval`, no worker, no frame, no form, no base
    address, pictures of its own, and Trusted Types for what is drawn.
    A bot's words are drawn as text and marks, never as HTML, and no
    picture is loaded from outside. No analytics, no error reporting and
    no content from elsewhere is on it. A test fails on a policy that
    allows more.

### What the screens say

16. **The web does not say that garam cannot read the chats.** The app's
    sentence stands in the app alone.

    | Where | Korean | English |
    |---|---|---|
    | The PC's switch | "승인한 브라우저에서 이 PC의 봇과 채팅합니다. 대화는 암호로 잠가 보내지만, 웹 화면은 열 때마다 garam 서버에서 받으므로 앱보다 보호가 약합니다." | "Chat with this PC's bots in browsers you approve. Chats are sent encrypted, but the page itself comes from garam's server each time, so it protects less than the app." |
    | The browser, before it is approved | "이 브라우저에 열쇠와 최근 대화를 둡니다. 내 컴퓨터에서만 쓰는 것이 좋습니다." | "This browser keeps a key and recent chats. Use it only on your own computer." |
    | Turning isolation off, before the password | "이 PC에서만 쓸 수 있습니다. 다른 기기에서는 사라지고, 받아 둔 대화도 지웁니다." | "You can use this bot only on this PC. It goes from your other devices, with the chats they kept." |

### A bot without isolation is known at its PC alone

17. **The host tells no other device of such a bot.** Not its name,
    look, state, chats, works, questions or cards; not in the list,
    Home, a number, a notice or the contacts of another PC's bots. No
    line says that something is left out.
    - A chat, meeting or task in which such a bot takes part is not told
      either, whoever else is in it. A step of another bot that names
      such a bot is left out.
    - Every number a device sees counts only what that device is served:
      "how many there are", and the rising number of what waits.
    - **What this does not hold:** words. If another bot writes in its
      own chat that it asked this one, that chat says so.
18. **The host refuses, and not the screen.** One function gives the
    bots a device may know, and every row of the table, the lists, the
    notices and the letters between PCs start from it. It asks what the
    daemon runs, each time. A request that names such a bot, its chat,
    message, card or work gets the same answer, by the same way, as one
    that names a bot that never was. Where the daemon does not answer,
    the PC says that it cannot answer now, for all bots alike.
19. **Turning isolation off withdraws the bot,** as part of the order of
    ADR-0451 decision 21. While the system asks for the password the
    host holds every answer about this bot. Without the password all
    goes on. Once the entry is written, and before the bot starts
    without isolation, the host does this in one transaction:
    - The bot is withdrawn, and words from other devices that had not
      started will not start.
    - What waits at garam for a device about this bot is sent again
      under its own number and message ID, as "taken back", and garam
      puts it in place of the first. So no number is missing (§4.5).
    - Each device is sent "delete this chat", the same word as for a bot
      that was deleted. A device reads all that waits before it draws or
      tells anything of it, so one that was off never shows it. A device
      that never connects again keeps its copy. The PC, and only the PC,
      lists which devices have confirmed.
20. **No words disappear in silence.**
    - On the device that wrote them, words that had not started are kept
      with a copy button, apart from any chat and without the bot's
      name, until the person closes them: "전달되지 않았습니다. 받을 봇을 이 기기에서
      더는 쓸 수 없습니다." ("Not delivered. The bot you wrote to can no
      longer be used on this device."). A deleted bot gives the same
      line.
    - At the PC, words that had arrived stand in the bot's chat as "Not
      started", with the device they came from and a button that sends
      them there.
21. **Isolation is turned off and on at the PC alone.** Other devices
    have no control and no line for it, since either would show that
    there is such a bot. Once it is on, the chats go to the devices
    again from the PC's record as to a new device, what was said
    meanwhile among them. The screen says so before.
22. **No letter passes between such a bot and a bot of another PC,**
    either way. It is in no document of names that PCs exchange, and one
    sent to it is answered as one to an unknown bot. On the same PC
    ADR-0451 holds as it is: the bots that may ask it, and those that
    "Start by itself", are the owner's own, added one by one, and that
    list is seen and changed at that PC alone.
23. **garam is not told of it either.** §What a PC tells garam of a bot
    lists what is withdrawn. garam's record of the bot is deleted by the
    route there is, so garam sees a deletion and no reason. While garam
    is not reached, the PC keeps the deletion to send, and its screen
    says that garam still lists the bot until then.
    - The bot can be given no errand, and one it has ends. This replaces
      ADR-0451 decision 7 where it has an errand's own Bot isolated
      beside a bot that is not.
    - It has no token of garam's for an outside service.
    - Turning isolation on declares the bot anew. garam never gives an
      identifier twice, so what named the old one is set up again:
      errands, webhooks and rights at an outside service.
    - **One word stays:** ADR-0451 decision 28. An organization whose
      seat's bot is on the PC, or that the owner asked, learns that a
      bot there runs without isolation, and not which. Without it the
      organization would allow something it was not told.

### Smaller changes to ADR-0447

24. **The phone's app lock is on from the first start.** It asks for the
    face, the finger or the phone's code as the app opens and when it
    was away for a minute. The person may turn it off, which asks once
    more. This replaces "which the app offers at its first start" (§8)
    and "An app lock is the person's choice" (§6.3).
    - **A phone without a screen lock cannot be approved.** The approval
      key cannot be made there. The app says so and how to set one.
    - **Where the screen lock is taken away later,** the app shows no
      chat until there is one again, whether the app lock is on or not.
      On both systems the approval key is made so that it goes with the
      screen lock, so the phone is then approved anew. Its notices say
      "New message" alone.
25. **A notification that shows words has a reply button.** The app
    sends the answer once the phone is unlocked, and the extension never
    does (§7.4). A `send` card is not approved from a notification.
26. **With a PC off, "Your turn" has its number,** with the time it was
    read: "14:31 기준" ("As of 14:31"), the oldest where several PCs are
    off. Where one PC was never read, there is no number, and its name
    is there.
27. **A PC takes one thing from another of the owner's PCs: a letter for
    a bot's Inbox.** It is no row of §8, and none of that table is
    served to it on a bot's behalf. A phone or a browser is never the
    receiver. The letter names the sending PC and bot, the receiving
    bot and the message, and says whether it began outside (ADR-0450).
    Each PC gives the others a signed document of its bots' names and
    one line on each.
28. **The switch for all of this reads "이 PC의 봇을 다른 기기에서 쓰기" ("Use
    this PC's bots on other devices").** A PC that is in the list may
    approve a new device while its own switch is off.

## What code from garam's server means

Sealing protects the words from who carries them. It does not protect
them from the page that opens them, and garam's server gives that page.

| Way | Now | What it does here | Not held |
|---|---|---|---|
| A policy that allows no outside script (15) | in every browser | stops a script put in by what a bot or a person wrote | garam's server, which sends the policy too |
| `integrity` on each script, and `Integrity-Policy` | the first everywhere; the second from Chrome 138, Firefox 145 for scripts and, in part, Safari 26 | a file changed between the build and the reader, as at a cache | the page that names the hashes comes from the same server |
| Published hashes of each release, read again from outside each day | possible now | a change made for everybody is seen, and by whom it was not released | a page changed for one person |
| A service worker that pins the code | works, and does not bind | nothing that lasts: the browser fetches a new worker from the server, and a forced reload goes past it | the server |
| A browser extension that compares, as Meta's Code Verify does | possible now, in four stores | a page changed for the one who installed it | everybody else; it warns |
| Web Application Integrity, Consistency and Transparency | a prototype behind a setting in Firefox Nightly | the browser refuses code that is not in a public log | not in a released browser |
| Signed scripts (`integrity` with a key) | Chrome 141 alone | who built a file | the server chooses the key |
| Isolated Web Apps | managed ChromeOS and chosen partners | the page is a signed package | anybody else |

**Taken: the first three.** The hashes of each web release are published
in this repository's releases, the page's build gives the same files
again, and a daily run compares what is served. The transparency log is
taken up when a released browser enforces it. An extension is not made:
who would install one is better served by the app.

**So this is not prevented:** garam, or who has taken its server over,
can give one person a page that sends the opened words away, and nobody
need notice. The screens of decision 16 say so.

## When a page's code is hostile

By a script put into the page, a hostile extension or a changed server.

| It can | What bounds it |
|---|---|
| Read what is on the screen and in the browser's copy | the copy holds what was opened (13) |
| Ask the host for more, as that browser | 500 an hour and 2,000 a day, and the owner is told |
| Write to the owner's bots and stop their works, and through a bot do what that bot may | each word stands in the chat with the device's name; the bot's own walls; the PC's stop |
| Answer `choose` and `contact` cards | §8's table |
| Have one `send` approved that the person did not see, for each touch | one touch, one card, the host's value of 2 minutes |
| Put a receiving key of its own in the browser's name | the host answers only a request signed in the last 5 minutes (12), and the key ends with the entry |
| Use the keys while a tab is open | they cannot be exported, no worker runs, and removal ends all |

It cannot approve or remove another device, turn anything on at the PC,
reach a file, a secret, a login or a setting, or learn that there is a
bot without isolation. Whoever copies the browser's profile from the
disk can do all of the first list without a tab, until the entry ends.

## What a PC tells garam of a bot

Read from every call the desktop makes, in
`garam-desktop/internal/account/`, against `api/openapi.yaml`.

| What leaves, and the operation | Who sees it | When isolation is turned off |
|---|---|---|
| A personal bot's name, the name shown, look, engine and model, and its PC (`declarePersonalBot`) | the owner: "My bots" on the web, and the list of bots that can be given a task on any PC | the record is deleted (`deletePersonalBot`), and no declaration is made |
| That it is online, away or working (`reportMyRunner`) | the owner, in the same places | left out of the next report, which is sent with `all` |
| A work's name (`reportMyRunner`; ADR-0417 decision 10, not built) | the owner | none is sent, and those told go with that report and with the record |
| An errand: its bot, name and look (`assignTaskToMyBot`, `takeMyErrand`, `endMyErrandRun`) | who may read the task in that organization | the errand ends with the record. What it wrote stays the organization's, under the name it had |
| A webhook of an automation, with its bot (`putMyWebhook`) | the owner, and who holds the address | deleted with the record, and what waits in it |
| An exchange for a token of the bot for an outside service | garam's issuer and that service, by the bot's identifier | none is answered. One already given works until it lapses |
| Off or on at garam (`switchOffPersonalBot`) | the owner | goes with the record. The app keeps the switch and sets it again with the new one |
| An organization's bot: registration with its SOUL, isolation, AI, look, presence, mail, memory, access (`requestBotRegistration`, `setBotIsolation`, `setBotAI`, `setBotLook`, `reportRegisteredBotPresence` and the mail, memory and access calls) | the organization | nothing to withdraw: such a bot is never without isolation, and one without isolation cannot be registered (ADR-0451 decision 7) |
| That some bot of the PC is without isolation (ADR-0451 decision 28) | the seat's organization | stays, and names no bot |

- What garam already wrote in its own audit, in a task's history or in a
  backup is not called back. The screen does not say that it is.
- An outside service that was given the bot's identifier keeps it.
- This is about garam. The maker of the engine sees what an engine sends
  it, as for every bot.
- A test reads the list of operations the desktop calls and fails on one
  that is not in a list kept beside it, so a new call is judged here.

## Order of the work

ADR-0447's rows grow, and ADR-0451's 4 and 6 take their part. Lines are
a guess, tests included.

| ADR-0447's row | Added | Lines |
|---|---|---|
| 1, the format | the kind `browser` and what it may not sign, `opened`, the leaving, suite 2, a passkey as approval key, a message replaced under its number, the letter between PCs and the document of names, each with vectors | 700 |
| 2 and 3, contract and server | the last `opened`, the leaving given out as a session ends, a waiting envelope replaced | 400 |
| 5, the host | the one function of what a device may know, the withdrawal, both suites, the refusal of browsers until their row | 600 |
| 6, Settings | the words of decision 28, who confirmed a withdrawal | 100 |
| 8, words that wait | words that were not delivered (20) | 200 |
| 12 and 14, Home and the phone | the number with its time, the app lock | 150 |
| 15, the extensions | the reply button | 100 |

| ADR-0451's row | Added | Lines |
|---|---|---|
| 4, the core's part | the withdrawal at garam and its order | 300 |
| 6, the screens | the line at the switch, the dialog for turning it on | 100 |

**Five new pull requests,** all in Step C:

| | Repository | What | After | Lines |
|---|---|---|---|---|
| W1 | garam | the host's part for browsers: the switch, 30 days, clocks, limits | 11 | 900 |
| W2 | garam | the format in TypeScript over WebCrypto, with the vectors and Go on the other side | 1 | 1,600 |
| W3 | garam-server | the origin, its policy, session and sign-out, the published hashes and the daily comparison | 3 | 1,100 |
| W4 | garam-server | the web's chat on it: approval, chats, copy, tabs, notices | W1, W2, W3 | 1,900 |
| W5 | garam-server | the passkey and `send` | W4 | 600 |

- Letters between two PCs (27) are one pull request after 8, as was
  settled with ADR-0447's rows, and none of the five.
- **The phone app waits for none of the five.** What it does wait for
  grows by about 2,300 lines, most of it in the format and the host,
  beside about 18,800 of ADR-0447's rows 1 to 13. A release with both
  waits for the later one. If the browser is late, the phone goes first:
  "Use on the web" is not in the app until W1.
- The format is written whole in row 1, browsers included, so nothing
  that is on the wire changes later. ADR-0447's outside review covers
  it, W2 and the origin's policy.
- ADR-0451's setting may be built before any of this. The withdrawal at
  garam comes with it, and the part for other devices with row 5.

## What is tested

- **A bot without isolation leaks by no way.** One PC has an isolated
  bot and one without isolation, whose name, chat, work, question and
  card carry marks. A phone, a browser and another PC make every request
  of the table, by its true identifiers too, open Home, take notices and
  read the contacts. No mark is in any byte that leaves, before sealing
  and after. Each answer is the same as for an identifier that never
  was, the numbers and sizes included. The control gives the mark to the
  isolated bot and must find it.
- The same for garam: every call the desktop makes is recorded while the
  bot works, and none has the mark or the bot's identifier.
- **Turning it off** with a device on, with one off, with words waiting
  at garam, with words that arrived and did not start, with garam
  unreachable, with the password refused, and with the app stopped
  between any two steps. Afterwards the device has no chat, no number is
  missing, no word started, and the words are still with who wrote them.
- **Turning it on** brings the chats back, and the old identifier is not
  used again.
- **30 days:** refused on the 30th day and not before; a PC that was
  off; a word that waited; each clock wrong, ahead and behind; garam's
  time wrong; no return after a release.
- **Sign-out:** the keys and the copy are gone and a request recorded
  before is refused; without network; from another screen; a session
  revoked elsewhere; two tabs, one of them asleep; storage deleted by
  the browser.
- A list entry signed by a browser is refused by each kind of device.
- "Use on the web" off refuses each request of an approved browser.
- The host's limits hold across restarts and tabs, and the owner is
  told.
- A passkey's answer is refused for another card, origin or value, with
  the person only present, and from a second device without the identity
  key.
- The page: the policy is compared with the one written here, a script
  put in by a bot's words does not run, and the console's origin can
  neither frame the page nor call it.
- Suite 2 in Chrome, Firefox and Safari against Go, both ways, and on
  RFC 9180's vectors.
- The phone: the app lock is on after a first start; without a screen
  lock no approval; with the screen lock taken away no chat is shown.

Each of these is seen to fail with its rule taken out.

## Rejected alternatives

- **The browser as a window onto the server, which opens the words for
  it.** garam would hold the keys.
- **The same origin as the console, with a strict policy for this one
  page.** A policy binds a page and an origin's storage is shared by all
  of them, so any other screen's script reaches the keys.
- **A frame of that origin inside the console.** It would keep the
  address, and what is around the frame could lay another over it.
- **P-256 for sealing in a browser.** It works in older ones, and gives
  a second key type to hosts for browsers of before 2025.
- **A library with ChaCha20-Poly1305 for the web.** It is more code on
  the one page where code is the weak part.
- **Web push at once.** See decision 11. It adds a worker and a third
  party that learns when, for what the phone does already.
- **No `send` from a browser.** It is safer by one touch, and the person
  at a browser would look for the phone each time. It stays possible: a
  browser approved without a passkey has none.
- **The 30 days counted by garam.** garam could then keep an approval
  alive.
- **A bot without isolation shown elsewhere, without a chat.** A name
  tells whoever holds the device which bot to go for.
- **"Something is left out" on the other devices.** It is the name in
  other words.
- **garam's record kept and marked as hidden.** The mark tells garam
  what the owner wanted untold.
- **Turning isolation on from another device.** That needs a place where
  such a bot is shown.

## Consequences

- An owner who turns isolation off loses that bot from their phone. A
  bot for work from outside has to stay isolated.
- An errand in the hands of such a bot ends, and its webhooks and its
  rights at outside services are made anew afterwards.
- A chat that is gone from a phone may have been deleted or withdrawn.
  The phone cannot say which, and the owner may wonder. The PC says.
- The web has one more origin to serve, sign in to and keep closed.
- Safari's users approve again after a week away.
- A person with neither a phone nor another PC with the app approves a
  browser at the PC that runs the bots.

## Signs the decision was wrong

- People approve browsers on computers that are not theirs.
- The limits of decision 13 stop people who only scroll.
- Owners ask where a bot went, and support cannot tell them.
- A screen, a number or a time by which a person finds out from another
  device that there is a bot without isolation.
- A page of the chat needs a script, a picture or a worker that
  decision 15 forbids.

## Open questions

- The number of 500 an hour and 2,000 a day is a guess, to be looked at
  once the chat is used.
- When the transparency log is in a released browser, whether a browser
  without it is still approved.

## Sources

- WebCrypto:
  [the specification](https://w3c.github.io/webcrypto/), section 6,
  [support, by MDN's data](https://github.com/mdn/browser-compat-data/blob/main/api/SubtleCrypto.json),
  [Chrome's trial of newer algorithms](https://groups.google.com/a/chromium.org/g/blink-dev/c/TF8y175J3YU)
  and
  [Firefox's bug for ChaCha20-Poly1305](https://bugzilla.mozilla.org/show_bug.cgi?id=2021485)
- [RFC 9180](https://www.rfc-editor.org/rfc/rfc9180.html), Table 5, and
  [Go's `crypto/hpke`](https://pkg.go.dev/crypto/hpke@go1.27.4)
- Storage:
  WebKit's policy,
  <https://webkit.org/blog/14403/updates-to-storage-policy/>, and
  [its 7 days](https://webkit.org/tracking-prevention/)
- Passkeys: [WebAuthn](https://w3c.github.io/webauthn/), "Code injection
  attacks", and
  [Chromium on the algorithms a site has to take](https://chromium.googlesource.com/chromium/src/+/main/content/browser/webauth/pub_key_cred_params.md)
- Notices:
  [web push on iOS](https://webkit.org/blog/13878/web-push-for-web-apps-on-ios-and-ipados/)
  and
  [`Notification` on phones](https://developer.mozilla.org/en-US/docs/Web/API/Notification/Notification)
- The page's code:
  [Content Security Policy](https://www.w3.org/TR/CSP3/),
  [`Integrity-Policy`](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Integrity-Policy),
  [`Clear-Site-Data`](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Clear-Site-Data),
  [service workers](https://www.w3.org/TR/service-workers/),
  [Code Verify](https://github.com/facebookincubator/meta-code-verify),
  [Mozilla on the transparency log](https://hacks.mozilla.org/2026/05/trustworthy-javascript-for-the-open-web/),
  [signature-based integrity](https://groups.google.com/a/chromium.org/g/blink-dev/c/R6isgRnE1j4)
  and
  Isolated Web Apps,
  <https://developer.chrome.com/docs/iwa/introduction>
- Phones without a screen lock:
  Android's Keystore,
  <https://developer.android.com/privacy-and-security/keystore>, and
  [iOS's items that need a passcode](https://developer.apple.com/documentation/security/ksecattraccessiblewhenpasscodesetthisdeviceonly)
