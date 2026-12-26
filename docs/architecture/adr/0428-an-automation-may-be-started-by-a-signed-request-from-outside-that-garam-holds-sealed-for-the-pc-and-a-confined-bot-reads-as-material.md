# ADR 0428: An automation may be started by a signed request from outside, that garam holds sealed for the PC and a confined Bot reads as material

> Status: accepted, not built; amends ADR-0320 (decisions 1, 4 and 6)
> Date: 2026-12-26

This is the whole decision, garam-server's part included.

## Contents
- Context
- Decision
- Consequences
- Signs the decision was wrong
- Options considered

## Context

- **sauce asked for the least that lets something outside wake a bot**
  (2026-12-26): a request comes in, and a chosen bot is given a chat. No
  switch for the Inbox is made.
- **An automation is the PC's.** It is a file of the desktop with a bot,
  a schedule, an instruction and an allow list (ADR-0320), and it fires
  as the owner's chat. garam-server has no automation, and a bot on a
  cluster has none.
- **Nothing outside reaches a PC**, and ADR-0320 decision 4 receives no
  webhook for that reason.
- **No message starts an automation in the first release.** Only its
  schedule does. The condition in its head and the envelope's types stay
  as ADR-0320 has them.
- **A bot signed in with a subscription does nothing by itself**
  (ADR-0377 decision 12).
- **The allow list closes the hub's tools and not the engine's.** A
  bot's shell, files and sites stay open to a task of an automation. A
  signature says who sent a request and nothing of who wrote the words
  in it: an issue's text is a stranger's.
- **An errand has this problem and an answer to it.** What others wrote
  is read by a confined Bot, which has no shell, no file, no memory and
  no address but its engine's (ADR-0398, ADR-0419, bot ADR 0115).

## Decision

### What it is

1. **An automation starts on a schedule or on a request, one of the
   two.** `webhook: true` in its head takes the place of `schedule`. No
   resource beside the automation is made on the PC. Were messages to
   start automations again, they start none of these.
2. **It is for a personal bot of this PC that runs on an API key.** The
   bot must also be able to do an errand, since decision 9 runs it in
   the same confinement: Claude Code, in the host sandbox, on a model
   key the PC's gateway puts in. The form shows a bot that cannot and
   says why in one line, by the daemon's reason (ADR-0419 decision 3).
   - **The daemon must first say of such a bot that it runs on a key.**
     Today it answers `subscription` for every Claude Code bot of a
     place that keeps a login, and only such a place confines one. At a
     place that keeps its engine's login it is to answer `apiKey` only
     where all three hold: the bot's declaration names no subscription,
     its workspace is the place's own, and the gateway is known to put a
     key in for it, an empty one being none. What is not known stays
     `subscription` there (interface 12, OBJ-9). A place that keeps no
     such login answers as it does today.
   - **A bot in an organization is not one.** Whether anyone outside may
     write to it is its administrator's to say (`contact_public`,
     ADR-0321 decision 3), and a member's automation would go around
     that. A bot may come to be one after its webhook was made, so the
     PC asks again before it fetches a request, before it gives one and
     at each tool call. Where the bot is registered it does none of the
     three and deletes the webhook, and where that cannot be read it
     refuses. The PC deletes it, since garam does not know which
     personal bot's record a registered bot had. As the app starts and
     as the person signs in, it deletes the webhook of every automation
     whose bot is registered, by the automation and not by what garam
     lists, since a list may no longer show it.
   - **A bot on a cluster is not one yet.** It has no automation to add
     this to, and garam cannot tell which of its turns a tool call
     belongs to, so nothing would hold the turn to decision 9.

### The request

3. **garam-server takes the request, at `POST /v1/webhooks/{webhook}`,**
   under the console's `/api`. The identifier is 128 random bits. It
   names the webhook and proves nothing.
4. **The proof is `X-Hub-Signature-256`**: `sha256=` and the HMAC-SHA256
   of the body as sent, in hex, under the webhook's secret. It is what
   GitHub sends, and any script can make it. It is the one way.
   - garam draws the secret, 32 bytes in hex, answers it once and keeps
     it sealed. A new one takes its place at once, and the old one is
     refused from then on.
   - Neither the address nor an answer nor a log holds a secret.
5. **The same body is taken once for as long as its secret stands.** The
   signature has no time in it, so a request that was captured could
   otherwise be sent again. garam keeps the signature of each it took. A
   sender whose requests would be the same word for word adds a time or
   an identifier. One that was refused is not counted, so it can be sent
   again.
   - Replacing the secret deletes every request of the webhook, those
     that wait among them: whoever replaces a secret that got out does
     not want what may have been signed with it.
6. **Every refusal before the signature is right is one answer, 404.**
   An address that is not there, a wrong or missing signature, a bot
   that is switched off, an owner whose account is being deleted and a
   secret that cannot be opened are not told apart, and an address that
   is not there costs the same HMAC. A body over 256 KiB is 413, and
   too many requests 429, both before the address is looked up: 120 a
   minute from one client to one address, and 3,000 a minute from one
   client in all. The first is by address because one service sends for
   all its customers from the same few clients.
7. **A request that is taken is answered 202**, which says that garam
   has it and nothing of the bot. One taken before is answered the same.
   - `X-GitHub-Event` is kept with the body, sealed as it is, where it
     is at most 64 lower-case letters and underscores, and dropped where
     it is not. The signature does not cover it, so it is shown to the
     bot as material and decides nothing but this: a signed request
     whose event is `ping`, which GitHub sends as a webhook is made, is
     answered 202 and not kept. No other header is.

   | Limit | Number | Past it |
   | --- | --- | --- |
   | Webhooks of one person | 10 | no more are made |
   | Requests that wait at one webhook | 20 | 429 |
   | All of one person in 24 hours | 100 | 429 |
   | What is kept of a body | the first 32 KiB | cut, and the bot is told |

   What a day costs is bounded by the 100 and by the limit the owner set
   on the model key (ADR-0324), which such a task counts to.

### What garam holds

8. **The body is sealed, for its owner alone, and gone when the PC has
   it.** It and the secret are sealed under the owner's own space key,
   by the rule for the works of a PC's bots (garam-server ADR-0418
   decision 11), and what cannot be sealed is not kept.
   - The PC learns that something waits from the answer to
     `reportMyRunner`, as it does of an errand, asks for it with the
     person's session, and says when it has it. garam deletes the body
     then, and one nobody fetched after 7 days.
   - No route answers a body or a webhook to anyone but the owner: not a
     bot's token, nor an operator. No log, trace or audit record holds a
     body or an identifier of a webhook, for a request of another method
     or to a path that is no route among them.
   - **A webhook is the bot's record's.** Deleting the bot's record or
     the person deletes it with all it holds, in the same transaction,
     so ADR-0420 needs no step of its own: a webhook takes nothing from
     the moment an account's deletion is asked for, and is erased with
     the personal bots. No organization holds any of it.
   - An automation deleted on the screen deletes its webhook first. One
     whose file was deleted by hand loses it when the next request
     comes.

### What the bot does with it

9. **A confined Bot reads it, as an errand's is.** Each request runs in
   a Bot of its own that no list shows: the bot's role, instructions,
   skills, engine and model key, the engine's addresses, and nothing
   else of the bot's. It has no shell, no file, no memory, no connector,
   no secret and no web. It is deleted when it has answered.
   - It is told in words of its own what it is on. An errand's words are
     of a task and of tools it does not have.
   - The PC asks of that Bot too, once it is declared and before it is
     given anything, that it runs on a key, since a key that could not
     be handed over is not an error elsewhere. The Bot is declared to
     run on a key alone, so one whose key goes waits and takes no login.
10. **Its tools are what the automation allows, of `chat`, `mail`,
    `document` and `todo`** (ADR-0320 decision 6). Tools named one by
    one and every tool at once are not offered for a request, so no
    connector is reached. Nothing allowed is the default, and the bot
    can then answer in the chat alone.
11. **The owner's instruction is the task, and the request is material**
    after it, quoted line by line under the note every message has
    (ADR-0321 decision 5), the event's name among it. Its standing is
    `unknown`.
12. **The chat shows it as the automation's firing**: the instruction,
    the request folded under it as plain text, and the bot's answer.
    What the owner writes next is a task of its own, with the bot's own
    tools, and the request is not in it.
13. **One request at a time for each bot, between the owner's chats.**
    The PC fetches the next only when the last has ended, so what waits
    does so at garam, and an owner's message is behind one request at
    most. A request is recorded as fetched before it is given, so it is
    run once at most, as a due time is.
    - Where the bot is paused, or its key's day is used up, requests
      wait and go on by themselves. Where the automation is off, they
      are fetched and dropped, so that turning it on starts nothing old.
    - **One that was fetched outlives a failure that passes.** Where the
      daemon cannot be asked, the bot is paused, its key's day is used
      up, or its engine or its keys are still being read, the request
      waits in the app and is given later. It ends as failed at once,
      with the reason in the chat, for one that does not pass by itself:
      the bot is in an organization, has no key for its engine and
      model, or cannot be confined on this PC.
    - **It waits in the app for 24 hours at most**, and one that was
      given runs for 24 at most. Past either it ends as failed with the
      reason, so that no request holds the owner's chat for good.
    - A Bot made for a request is used again for it after the app was
      closed, so a request never has two.

### Screen

14. **It is one more choice where the automation's schedule is chosen**,
    in the boxes and rows of the settings (ADR-0427). A saved one has a
    row with the address, and one that shows the secret once or puts a
    new one in its place.

    | Where | Korean | English |
    | --- | --- | --- |
    | The choice | 바깥 요청이 오면 | When a request comes in |
    | A bot on a subscription | 구독 로그인으로 도는 봇은 쓸 수 없습니다 | A bot on a subscription cannot be used |
    | A bot in an organization | 조직에 있는 봇은 쓸 수 없습니다 | A bot in an organization cannot be used |
    | Not signed in | garam에 로그인하면 쓸 수 있습니다 | Sign in to garam to use this |
    | Under what is allowed | 봇은 요청을 자료로만 읽고, 파일과 명령과 인터넷을 쓰지 않습니다. | The bot reads a request as material alone, with no files, commands or internet. |
    | The rows | 주소 / 비밀 값 | Address / Secret |
    | The secret, once | 지금만 보입니다 | Shown only now |
    | A new secret | 비밀 값 바꾸기 | Replace secret |
    | Asked before it | 지금 쓰는 비밀 값은 바로 끊깁니다. | The current secret stops working at once. |
    | Under a request that was cut | 요청이 길어 앞부분만 봇에게 전했습니다. | The request was long, so the bot got only its beginning. |

## Consequences

- GitHub, and whatever signs the way GitHub does, can wake a bot with no
  program between. A service that sends a fixed header or signs in a way
  of its own cannot.
- A stranger's words in a request can still persuade the bot. What it
  can then do is answer its owner wrongly and use the outputs the owner
  allowed: on its owner's own pages, tasks and bots.
- The bot does not remember earlier requests, and cannot look into a
  repository or a site to answer one. The owner tells it to in chat.
- garam holds words from outside for a person's PC, up to 7 days, and
  could read them while it does: it has the key.
- A PC that is off for a week loses what came before that.
- A request that waits in the app holds back what the owner writes to
  that bot meanwhile, for a day at most. The same reasons hold back the
  bot's own work.
- Once the daemon tells a bot on a key from one on a subscription,
  schedules and meetings start Claude Code bots on a key too, which they
  did not before.
- A sender is told 202 for a request the PC later drops.
- A webhook keeps a signature for each request it took, at most 100 a
  day for a person, until its secret is replaced or it is deleted.

## Signs the decision was wrong

- Most who open the choice meet the line that their bot cannot.
- People ask why a bot woken by a request will not open a file.
- Requests are refused as repeated that were not.
- People put a program between a service and garam only to sign.
- An answer in a chat follows words that came in a request.

## Options considered

- **The bots of clusters first.** No PC has to be on, but automations
  would have to be built at garam, with a screen in both apps, for a
  turn nothing confines.
- **The owner's bot itself, held to the allow list alone.** It is less
  to build, and the bot keeps its files and shell. A stranger's sentence
  would then be one persuasion away from them.
- **A secret in a header.** More services can send one, but every hop
  that logs headers has it, and a body can be changed under it. It can
  be added when somebody needs such a service.
- **Standard Webhooks**, whose signature holds an identifier and a time.
  It closes a replay better, and GitHub does not send it.
- **A tunnel from garam to the PC.** The PC would check the signature
  and garam would hold nothing, but what comes while it is off is lost.
- **Two secrets valid at once while one is replaced.** It saves a few
  refused requests, for one more state to explain.
