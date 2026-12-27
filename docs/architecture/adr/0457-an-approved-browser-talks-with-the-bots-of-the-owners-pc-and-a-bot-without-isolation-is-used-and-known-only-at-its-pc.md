# ADR 0457: An approved browser talks with the bots of the owner's PC, and a bot without isolation is used and known only at its PC

> Status: accepted, not built; supersedes in part
> [ADR-0447](./0447-an-owner-talks-with-the-bots-of-their-pc-from-their-other-devices-through-garam-which-carries-only-what-the-devices-sealed-for-each-other.md)
> (context "No web page opens it"; §2.1 and settled choice 11 for a
> browser; §3.2 on the head and §4.6 on a message's ID; §6.3 and §8 on
> the app lock; §9.3 and §9.6 on the number),
> [ADR-0451](./0451-one-bot-runs-without-isolation-where-its-owner-turns-it-on-at-that-pc-with-the-systems-password-and-this-replaces-developer-mode.md)
> (decisions 5, 7, 11, 13, 14 and 19 on the owner's other devices and on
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
   - **On the approving device the person first chooses what they add:**
     a phone, a PC or a browser. The way for a browser refuses every
     other kind, and the other two refuse a browser. The kind is in the
     signed entry, so a page cannot be listed as a PC, with none of the
     limits here, by a person who chose "Browser".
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
     `opened` word to every host of the list. One where "Use on the web"
     is off counts it too and refuses all else. garam keeps the last
     one for each browser and host for 30 days, and decides nothing by
     it. A tab left open says it once a day, and only after a person
     used the page that day.
   - From then on the host answers the browser "released" and seals
     nothing to it. It keeps that verdict across restarts, and no later
     word brings the entry back. The browser deletes its keys and copy
     and offers to be approved again.
   - The list of devices shows "Released, not used for 30 days" beside
     each PC that says so. **The entry goes from the list only once
     every host with web use on has released it,** or every host, where
     none has it on. The app then adds its removal to the next change of
     the list that a person signs.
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
   it out when the person signs that browser out, there or from another
   screen. So leaving needs no key that is already gone. A garam that
   uses it early only shuts a browser out, which it can do anyway.

   **A web session that runs out is no sign-out.** It lasts for a fixed
   time that is shorter than 30 days. The page then shows no chat and
   asks for the sign-in alone; the keys, the copy and the entry stay.
   Where another account signs in, the page gives garam the leaving,
   whose own signature is enough, and deletes the keys and the copy
   before it shows anything. So an entry ends by a sign-out, by a
   removal or by the 30 days, and by nothing else.

   | Case | What happens |
   |---|---|
   | Signed out in another screen of garam's web | the sign-out passes through the chat's origin with a value that garam gave that session for one use. The origin answers `Clear-Site-Data` for storage and cookies, and its session ends with the other |
   | Sent to the sign-out address by another site | without that value nothing is deleted; the page asks |
   | Words are "Waiting to be sent" | the page says how many before it signs out, and the person goes on or back. Words garam already took still reach the PC |
   | No network | keys and copy are deleted first and the page is closed to use. The rest is done as the network returns. Until then the entry stands, with no key left that could use it |
   | Several tabs | a profile is one device. One tab holds the stream and the others hear it. A message and its number are kept in one transaction of the store, and only then sealed, so no two tabs give one number to two messages. Each tab closes its store and empties its screen as one signs out; one that slept finds no key when it wakes |
   | The browser deleted its storage | the browser is new and is approved anew. The approving screen offers to remove the earlier entry of the same name. Otherwise it is released after 30 days |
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
   | ECDSA P-256, HKDF, HMAC, AES-GCM | yes | yes | yes |
   | X25519 | 133 | 130 | 17 |
   | ChaCha20-Poly1305 | on trial from 151 | being added | none found |
   | HPKE as one call | no | no | no |

   - Every host reads both suites from its first release, by Go's
     `crypto/hpke`, and its key document names both. Phones keep suite
     1. A viewer talks with hosts alone, so no phone ever needs suite 2.
   - **An envelope's head names its suite,** which §3.2 left out. It is
     signed and is part of HPKE's `info` as the rest of the head. One of
     a suite that the recipient's signed entry does not name is refused
     unopened. This is in the first pull request, since the head cannot
     change after a release.
   - HPKE's base mode is put together from these calls in a module of
     our own, for suite 2 alone. It is held to RFC 9180's published
     vectors, to the format's and to Go's package in both directions. No
     cryptography library is loaded. WebCrypto's HKDF does extract and
     expand in one call, and HPKE's hash of `info` is an extract alone,
     which is an HMAC.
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
    - **A page that is hostile as the browser is approved can register a
      key of its own as the passkey,** and claim each time that the
      person was checked. No proof of the authenticator is asked, since
      many give none. So the check is worth what the page was then.
    - **A browser approves at most 20 cards a day.** The host holds the
      number and counts. Each one is told on the PC and on the phone,
      with the button that removes the browser.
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
    the console's. Its public name is settled when it is built. In one
    origin, a script put into any other screen, such as one that draws a
    shared document, could use the keys. The menu opens it where Chat
    is, and it looks the same. Chats with an organization's bots stay
    where they are.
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
    - **A policy does not keep words in.** A script that runs all the
      same can move the page to another address with the words in it,
      and no directive forbids that.

### What the screens say

16. **The web does not say that garam cannot read the chats.** The app's
    sentence stands in the app alone.

    | Where | Korean | English |
    |---|---|---|
    | The PC's switch | "승인한 브라우저에서 이 PC의 봇과 채팅합니다. 대화는 암호로 잠가 보내지만, 웹 화면은 열 때마다 garam 서버에서 받으므로 앱보다 보호가 약합니다." | "Chat with this PC's bots in browsers you approve. Chats are sent encrypted, but the page itself comes from garam's server each time, so it protects less than the app." |
    | The browser, before it is approved | "이 브라우저에 열쇠와 최근 대화를 둡니다. 내 컴퓨터에서만 쓰는 것이 좋습니다." | "This browser keeps a key and recent chats. Use it only on your own computer." |
    | Turning isolation off, before the password | "이 PC에서만 쓸 수 있습니다. 다른 기기에서는 사라지고, 받아 둔 대화도 지웁니다." | "You can use this bot only on this PC. It goes from your other devices, with the chats they kept." |
    | The same, only where the bot has any | "맡긴 태스크 2개가 끝납니다." | "2 tasks you gave it end." |
    | | "웹훅 1개가 지워집니다. 기다리던 요청도 사라지며, 다시 만들어야 합니다." | "1 webhook is deleted, with the requests that wait in it, and has to be made again." |
    | | "바깥 서비스 1곳의 권한을 다시 주어야 합니다." | "Access to 1 outside service has to be given again." |
    | The same, where garam does not answer | "garam에 연결하지 못해 맡긴 태스크와 웹훅을 확인하지 못했습니다. 있으면 연결될 때 함께 끝나고 지워집니다." | "garam could not be reached to check for tasks and webhooks. Any there are end and are deleted once it is." |
    | Turning isolation on | "다른 기기에 다시 나옵니다. 격리를 끈 동안의 대화는 이 PC에만 둡니다." | "It appears on your other devices again. What was said while it was not isolated stays on this PC." |

    The outside services are those the PC has set up for the bot, so
    that line needs no answer of garam's. Not reaching garam does not
    stop the switch.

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
      own chat that it asked this one, that chat says so. And the card
      of decision 22 tells whoever sees it that some work goes on
      outside a sandbox, and not by which bot.
18. **The host refuses, and not the screen.** One function gives the
    bots a device may know, and every row of the table, the lists, the
    notices and the letters between PCs start from it. It asks what the
    daemon runs, each time. A request that names such a bot, its chat,
    message, card or work gets the same answer, by the same way, as one
    that names a bot that never was. Where the daemon does not answer,
    the PC says that it cannot answer now, for all bots alike.
    - **A message's ID is a device's own.** The host keeps it with the
      device and gives the hub and the daemon one that it draws itself
      (this replaces the shared ID of §4.6). So an ID never meets
      another device's or another bot's. One that this device used
      before, with other words or for another bot, is refused alike
      whether the first bot is there, deleted or withdrawn.
19. **Turning isolation off withdraws the bot,** as part of the order of
    ADR-0451 decision 21.
    - **Before the password is asked the host records "withdrawing".**
      Until it is given, the bot is served as before, and none of its
      answers is held or late. New words are taken and wait, as behind
      work in hand. Without the password the record goes, and they
      start.
    - **Once the entry is written, and before the bot starts without
      isolation,** one transaction withdraws the bot, and with it words
      from other devices, and all else that began away from the PC
      (22), that had not started.
    - **An app that starts and finds the record** asks the daemon
      whether the entry is there, and ends the withdrawal or takes the
      record back. It does so before it serves a device or starts a word
      that waited. While the daemon does not answer, it does neither.
    - What waits at garam for a device about this bot is sent again
      under its own number and message ID, as "taken back", and garam
      puts it in place of the first. So no number is missing (§4.5).
    - **The devices delete all that decision 17 hides:** the chats,
      meetings and tasks it took part in, its cards, works and entries
      of Home, and what notifications already shown say of it.
    - **The word to delete has no end.** An ordinary `kept` envelope
      loses its body at its end and is then not even missing (§4.5).
      This one stays at garam, one for each host and device, a newer in
      place of the older, and the host sends it until the device
      confirms. It is the word for a deleted bot too.
    - **As a device connects, the host gives it the whole list** of the
      chats, meetings, tasks, cards and works it may have. The device
      deletes what is not in it, whatever word was lost.
    - **What a person can still see:** a device that is off or has no
      network draws its last view first (§6.1), this bot in it, until it
      has read the word at garam. A notification stays until the app
      runs. A device that never connects again keeps its copy. The PC,
      and only the PC, lists which devices have confirmed.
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
21. **Isolation is turned off and on at the PC alone,** and other
    devices have no control for it, since a place to turn it on would
    show that there is such a bot. Once it is on, the bot and its chats
    go to the devices again from the PC's record, as to a new device.
    - **What was said while it was off stays on the PC.** In its place
      the devices show one line: "이 기간의 대화는 PC에서만 볼 수 있습니다."
      ("What was said in this time can be read only on the PC."). It has
      no time and no number. Each time the bot was off is one line,
      where something was said in it, and none where nothing was.
    - **The host marks each message, card, work, task and meeting with
      the time it fell in,** as it is written, from the transaction of
      decision 19 until the daemon runs the bot isolated again. A work
      that began in it is of it, whenever it ends. The mark is never
      taken off.
    - What is marked goes out by no way: not in a list, a number, the
      last message shown under a chat, what is unread, a notification,
      Home or an answer to a search, nor as the words a later message
      quotes, which are that line there. The latest 50 or 200 messages
      are counted without it, and so is a chat's rising number.
    - A chat of another bot has the same line where this one took part.
    - **What this does not hold:** the bot remembers. What it says later
      of that time, in a chat that other devices see, is seen there.
22. **What began away from the PC reaches it by one way: a bot the owner
    chose hands it one job, and the owner confirms that job.** By any
    other way this bot is one that never was.
    - **What began away:** a turn started by words from another device,
      the rest of a turn after a card was answered or words were added
      from one, and a turn that a letter from another PC started.
    - **It is a mark that the core sets, beside ADR-0450's and carried
      by the same ways** (its decisions 12 to 14): on every message,
      task, page, comment, meeting, document, memory entry, wait and
      automation that such a turn writes by a hub tool, on each turn
      these start, and on a turn from when a hub tool gave it one of
      them. It is a mark of its own, since the owner's words from a
      phone are the owner's and restrict nothing else. It names the
      device.
    - **With the mark, every tool of the hub answers of this bot as of
      none:** lists, contacts, search, messages, tasks, meetings. This
      bot's own tools give it nothing that has the mark, a shared page,
      a comment and a meeting among them, but for a confirmed job.

    **The one way** is open where all of this holds:
    - The bot that asks is one the owner set to "Start by itself"
      (ADR-0451 decision 14). To one at "Ask me each time", or not on
      the list, this bot is none. The line at that setting says that
      work from the owner's other devices may pass too, once confirmed.
    - The turn was started by the owner's own words from a device, in
      that bot's chat. One that a third bot, a due time, a wait, an
      automation or a letter started is not, nor is one that has
      ADR-0450's mark: another person's words, a webhook, garam.sh.
    - The PC is connected. Nothing of this waits for a PC that is off.

    **The confirmation** is a new row of §8 and has the form of a `send`
    card's:
    - The host keeps the whole text as bytes and gives the device a
      value for that card, which works once and for 2 minutes. The
      approval key signs a text of its own for this use, the card, the
      digest of the bytes, the button and the value. The host checks it
      against its row, and that the bot is still on the list. **The
      bytes confirmed are the bytes given,** as one message, and what
      garam adds, such as who asks, stands apart from them.
    - A card shows the text and one line: "PC에서 직접 실행하는 작업으로
      이어집니다." ("This goes on as work that runs directly on the
      PC."). It has text alone, no file and no picture. A character that
      cannot be seen is drawn as a sign. A device that cannot draw all
      of it has no button.

    | The turn began on | Confirmed by | Why |
    |---|---|---|
    | A phone | that phone's approval key | it asks for the person at each use |
    | A browser | an approved phone's key, or a press at this PC | a passkey is worth what the page was (10) |
    | Another PC | the same as a browser | that PC's approval key asks for nobody by itself (§1.3). A program there could start the turn and sign for it, a bot without isolation among them |

    Where it is confirmed elsewhere, the chat says "승인된 휴대폰이나 봇이 있는 PC에서
    확인합니다." ("Confirm it on an approved phone or on the bot's PC.").

    - **This bot's name is in nothing the host adds.** Where the text
      itself has its name or identifier, no card is made and nothing is
      changed: the asking bot gets the text back, to be written without
      the name. After the third time it is told that the job was not
      handed over. A bot whose name is a common word is asked at the PC.
    - **Refused, run out after 10 minutes, or over a limit** is one
      answer to the asking bot: "맡기지 못했습니다." ("It was not handed
      over."). After it that turn can ask no more. One card waits at a
      time. After three in a day that were refused or ran out, that bot
      gets no more cards that day, and there are 20 a day for the PC.
      The host holds these numbers.
    - **The answer goes back to the asking bot's chat** and is seen on
      the devices there, as "맡긴 일의 답입니다." ("The answer to the job.")
      and without the name. Steps are not shown. A stop of the asking
      bot's work, from a device too, stops the job.
    - **One confirmation is one job.** In that turn this bot's tools
      make no wait, due time and automation, and what it writes by them
      has the mark, so it reaches no other bot without isolation. A
      further word to it is a further card.

    **Letters** pass between it and a bot of another PC neither way. It
    is in no document of names that PCs exchange, and one sent to it is
    answered as one to an unknown bot. **A turn that began at the PC is
    ADR-0451's as it stands:** the bots that may ask it, and those that
    "Start by itself", are the owner's own, added one by one, and that
    list is seen and changed at that PC alone.

    | Way the mark could be lost | Held |
    |---|---|
    | A memory entry, a wait, a due time or an automation made in such a turn | yes, the mark is kept with it and the turn it starts has it |
    | The chat's latest messages given to a new conversation (ADR-0446), the engine's own summary, or its memory of the conversation, in a later turn that began at the PC | no |
    | A file, `MEMORY.md` among them, that a shell wrote | no |

    **What the confirmation does not hold:**
    - **Whoever has the phone and its code has the PC.** The approval
      key takes the code too, and the job runs as the owner with all
      that ADR-0451 opens, with no password of the PC. Without this way
      that person reaches the isolated bots alone.
    - **The owner confirms words and not what they lead to.** A text may
      say "do what this file says", and the file, a page or a site can
      be changed by whom the asking bot was deceived by, also after the
      press. What a bot read by its own web access has no mark
      (ADR-0451 decision 14).
    - The job is not held to its text. This bot can leave a program that
      runs later.
    - Words from another device can stay with an isolated bot and be
      acted on when the owner next writes to it at the PC.
    - None of this is a wall for the bot itself. It can read the PC's
      keyring and write `hub.db` (ADR-0451, "What this opens"), so it
      can sign letters, approve a device or take a mark off as this PC.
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
      errands, webhooks and rights at an outside service. The requests
      that waited in a webhook are lost.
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
| Read what is on the screen and in the browser's copy, and send it anywhere | the copy holds what was opened (13); the page's policy does not hold a move to another address |
| Ask the host for more, as that browser | 500 an hour and 2,000 a day, and the owner is told |
| Write to the owner's bots and stop their works, and through a bot do what that bot may | each word stands in the chat with the device's name; the bot's own walls; the PC's stop |
| Answer `choose` and `contact` cards | §8's table |
| Have a `send` approved that the person did not see | one card for each touch, and with a passkey that a page hostile from the start registered, no touch at all; 20 a day, each told on the PC and the phone |
| As it is approved, give keys of its own in the browser's place | the person chose "Browser", so the entry has every limit here |
| Put a receiving key of its own in the browser's name | the host answers only a request signed in the last 5 minutes (12), and the key ends with the entry |
| Use the keys while a tab is open | they cannot be exported, no worker runs, and removal ends all |

It cannot approve or remove another device, turn anything on at the PC,
reach a file, a secret, a login or a setting by the table, or learn from
the host which bot runs without isolation. It can have a card of
decision 22 made, which a phone or the PC has to confirm. Whoever copies
the browser's profile from the disk can do all of this without a tab,
until the entry ends.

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
| 1, the format | the kind `browser` and what it may not sign, `opened`, the leaving, suite 2, a passkey as approval key, the suite in the head, a message replaced under its number, the word to delete that has no end, the host's whole list, the confirmation of a job (22), the line for a time that stays on the PC (21), the letter between PCs and the document of names, each with vectors | 1,000 |
| 2 and 3, contract and server | the last `opened`, the leaving given out at a sign-out, a waiting envelope replaced, the word to delete kept without end | 450 |
| 4, the hub's reads | the mark of a time without isolation, set as each thing is written, and reads, numbers, previews, quotes and search without it | 250 |
| 5, the host | the one function of what a device may know, the withdrawal and its record, the whole list at each connection, a message's ID by device, both suites, the refusal of browsers until their row, the times that stay on the PC in all it sends | 1,000 |
| 6, Settings | the words of decision 28, the choice of what is added, who confirmed a withdrawal | 150 |
| 7, the viewer | the line of decision 21 | 50 |
| 8, words that wait | words that were not delivered (20) | 200 |
| 12 and 14, Home and the phone | the number with its time, the app lock | 150 |
| 15, the extensions | the reply button | 100 |

| ADR-0451's row | Added | Lines |
|---|---|---|
| 4, the core's part | the withdrawal at garam and its order | 300 |
| 5, who may ask | the mark of what began away (22), beside ADR-0450's | 400 |
| 6, the screens | the words before each way of the switch, with what the bot has | 200 |

**Six new pull requests:** H1, once 11 and ADR-0451's row 5 are there,
and five for the web, in Step C:

| | Repository | What | After | Lines |
|---|---|---|---|---|
| H1 | garam | the one way of decision 22: the card, the confirmation, the limits, the answer, and its screens on a PC and in the format's test client | 11, ADR-0451's 5 | 1,100 |
| W1 | garam | the host's part for browsers: the switch, 30 days, clocks, limits, 20 cards a day and their notices | 11 | 1,000 |
| W2 | garam | the format in TypeScript over WebCrypto, with the vectors and Go on the other side | 1 | 1,600 |
| W3 | garam-server | the origin, its policy, session and sign-out with its value, the published hashes and the daily comparison | 3 | 1,200 |
| W4 | garam-server | the web's chat on it: approval, chats, copy, tabs, notices | W1, W2, W3 | 1,900 |
| W5 | garam-server | the passkey and `send` | W4 | 600 |

- Letters between two PCs (27) are one pull request after 8, as was
  settled with ADR-0447's rows, and none of the five.
- **What stays on the PC of a time without isolation (21) is about 500
  of these lines:** 250 in the hub, 150 in the host, 50 in the format
  and 50 in the viewer. It is no pull request of its own.
- **Until H1 a bot without isolation is one that never was** for all
  that began away, so the way can be left out without a change to the
  rest. The phone's screen for it is about 150 lines of row 14, not
  counted above.
- **The phone app waits for none of the six.** What it does wait for
  grows by about 3,350 lines, most of it in the format and the host,
  beside about 18,800 of ADR-0447's rows 1 to 13. A release with both
  waits for the later one. If the browser is late, the phone goes first:
  "Use on the web" is not in the app until W1.
- The format is written whole in row 1, browsers included, so nothing
  that is on the wire changes later. ADR-0447's outside review covers
  it, W2 and the origin's policy.
- ADR-0451's setting may be built before any of this. The withdrawal at
  garam comes with it, and the part for other devices with row 5. The
  mark of what began away is in the same release as the first device or
  letter.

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
- **An identifier used again:** the ID of a message to a withdrawn, a
  deleted and an ordinary bot, sent again for another bot and by another
  device, gets the same answer each time. The bot's answers take as long
  while the password's window is open as before.
- **Through another bot, by every way but one:** from a phone, a browser
  and another PC's letter, an isolated bot that is not on the list, one
  at "Ask me each time" and one at "Start by itself" are told to message
  the bot, give it a task, call it to a meeting, write to a page they
  share, and to do so at a due time, after a wait and through a third
  bot. None reaches it, but for the last bot's message once it is
  confirmed, and each answer is that of an unknown bot. The same words
  written at the PC do.
- **The one way:** the job starts by the confirmation that decision 22's
  table names for where the turn began, and by nothing else: not with a
  browser's passkey, another PC's key, another card's or a `send` card's
  signature, a value used before or older than 2 minutes, or bytes that
  differ in one place. The bytes given are compared with those shown.
  Refused, run out and over the limit give one answer and no second
  card. No name is on the card, a text with the name gives none, and a
  turn with ADR-0450's mark gives none. In the job's turn a wait, a due
  time and a second job are refused.
- **Turning it off** with a device on, with one off, with words waiting
  at garam, with words that arrived and did not start, with garam
  unreachable, with the password refused, and with the app stopped
  between any two steps, once before the password and once after the
  entry is written. Afterwards the device has no chat, meeting, task,
  card or notification of it, also where the word to delete was dropped
  and only the whole list came, no number is missing, no word started,
  and the words are still with who wrote them.
- **Turning it on** brings the chats back, and the old identifier is not
  used again. With the bot off and on three times, one time with nothing
  said, the devices have two lines and no word, number, preview, quote,
  search result, unread mark, notice or entry of Home of those times,
  and the numbers have no gap.
- **The words before the switch** name only what the bot has, and say so
  where garam does not answer.
- **30 days:** refused on the 30th day and not before; a PC that was
  off; a word that waited; each clock wrong, ahead and behind; garam's
  time wrong; no return after a release; with two hosts, one with web
  use off, and one that released while the other did not.
- **A web session that ran out** leaves the entry, the keys
  and the copy, and the sign-in alone brings the chats back. Another
  account's sign-in deletes them.
- **Sign-out:** the keys and the copy are gone and a request recorded
  before is refused; sent to the address by another site, which deletes
  nothing; with words not yet sent; without network; from another
  screen; a session revoked elsewhere; two tabs, one of them asleep;
  storage deleted by the browser.
- A list entry signed by a browser is refused by each kind of device,
  and so is a browser on the way for a phone or a PC, and any other kind
  on the way for a browser.
- Two tabs that write at once give two numbers, also where one is closed
  between the number and the sending.
- An envelope of a suite its recipient's entry does not name is refused.
- "Use on the web" off refuses each request of an approved browser.
- The host's limits hold across restarts and tabs, the 21st card of a
  day is refused, and the owner is told.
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
- **No way at all for what began away.** It is the safer one, and was in
  the draft. The owner wants a chosen bot to hand a job over from their
  phone, and confirms each.
- **The other PC's own approval key for it.** See the table of decision
  22.
- **The name taken out of the text by the host.** The owner would
  confirm other words than the bot wrote.
- **What was said without isolation shown again on all devices.** It is
  the chat whole, and may hold what the PC's sign-ins gave.
- **"Something is left out" on the other devices.** It is the name in
  other words.
- **garam's record kept and marked as hidden.** The mark tells garam
  what the owner wanted untold.
- **Turning isolation on from another device.** That needs a place where
  such a bot is shown.

## Consequences

- An owner who turns isolation off loses that bot from their phone, and
  reaches it from there by one job at a time through a bot they chose.
- A chat can have a hole on the phone that the bot's later words refer
  to.
- A web session shorter than 30 days asks for the sign-in several times
  while one approval lasts.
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
- Owners confirm jobs without reading them, or press again and again.
- A screen, a number or a time by which a person finds out from another
  device that there is a bot without isolation.
- A page of the chat needs a script, a picture or a worker that
  decision 15 forbids.

## Open questions

- The one way of decision 22 is looked at again by the owner for what
  its confirmation does not hold. H1 waits for that.
- The public name of the chat's origin.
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
