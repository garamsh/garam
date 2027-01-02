# The desktop hub

The local hub of `garam-desktop/`: the records one person and their
bots share on one computer, how a bot is woken and answers, and the
check every message passes.

[ADR 0219](./adr/0219-the-first-release-is-a-local-hub-in-the-desktop-core-that-treats-bots-and-the-owner-as-participants.md)
decides it for the first release (#2343) and holds the tables of
packages, rules and records; its decision numbers are cited below.
**Built is what §What is built lists**: the database, the participants
and groups, the engines a bot runs on, chat, mail and permission,
automations, documents, connectors, secrets, the bots' tools and
products, with their screens. The
sections after it hold the decisions they follow, and §Open questions
what is not decided.
The app around them is [desktop-app.md](./desktop-app.md).

## Shape

- Go packages in `garam-desktop/internal/`, run in the app's process,
  over one SQLite database of the local user's (decision 1). The hub
  listens on no network but for the one Notion sign-in, on 127.0.0.1
  while it waits (ADR-0483 decision 16; GitHub's is by the device flow,
  ADR-0222), and does nothing while the app is closed.
- Domain packages carry no Wails or daemon type, so another host can
  take them (decision 2).

## What is built

- `internal/app/hub.go` wires the hub: `app.NewHub` builds the services
  over the database and the daemon, and `cmd/garam-desktop/` runs that
  one graph. `garam-desktop/tests/scenario/` drives it through the
  whole first release (#2343), over garam-bot's reference daemon, with
  only the daemon, the keyring and the notifications standing in.
- `internal/store/` opens `$XDG_DATA_HOME/garam/desktop/hub.db`
  (`~/.local/share` where that is unset or relative), the file 0600 in
  a 0700 directory, and applies the migrations beyond its
  `user_version`, refusing a database a newer app wrote. That version
  counts the migrations applied, so a new one takes the number after
  dev's last, which the package's test holds.
- Each change of a chat has a rising number
  ([ADR-0447](./adr/0447-an-owner-talks-with-the-bots-of-their-pc-from-their-other-devices-through-garam-which-carries-only-what-the-devices-sealed-for-each-other.md)
  section 4.4). `changes` holds one row for each message of a chat,
  the settings of a chat, each work and each card, with the number of
  its latest change and the IDs of the chat's two sides; one that left
  the chat stays as gone. Triggers write it, so what a version before
  them writes is numbered too, and a migration that rebuilds one of
  their tables makes them again. `message/sqlite` reads the changes
  after a number a page at a time, of every chat (`Changes`) or of one
  (`ChatChanges`), and a chat back from its latest, 50 messages at a
  time (`History`). No screen reads any of them yet. A work's steps are
  not numbered; they have their own revision.
- `internal/participant/` holds the participant and creating a bot,
  with its SQLite code in `sqlite/` and its daemon code in `daemon/`.
  The app keeps the owner at start, and `internal/app/` binds creating
  and listing to the page.
- Creating a bot keeps the participant, which reserves its identifier,
  with the Bot it is to be, and then declares the Bot, with the SOUL
  as `persona.soul` and the memory note as `persona.instructions`. The
  declaration is the one source of a bot's definition, read and written
  through the place (bot ADR 0074); the hub reads no SOUL of its own,
  and the one it still stores at creation goes with #2685. A name the hub or the daemon holds gets
  the next suffix; a failed declaration removes the participant.
- `internal/engine/` holds the catalog of engines a bot runs on
  (ADR-0226): Claude Code, Codex, opencode, Google Antigravity and pi,
  each with the program it runs as, whether `PATH` holds that program,
  how it signs in, and the hosts it reaches its model at, which Claude
  Code's, Codex's and opencode's name. pi's depend on the provider its
  owner signs in with, and no workspace runs Antigravity on its login
  yet (garam#2635). `internal/app/`'s
  `EngineService` binds it. The models of opencode that need no key are
  the ones the installed opencode lists when it is asked with an empty
  home and no key (`internal/engine/opencode/`): once an hour at most,
  a page waits three seconds for the first answer, and until there is
  one `opencode/big-pickle` alone is listed. `keylessKnown` says whether
  there was an answer.
  A participant keeps its bot's engine, which the Bot declares as
  `spec.agent.harness`; an engine the catalog does not hold is refused,
  and so is a bot given no hosts whose engine names none. Bots kept
  before the catalog run on `claude-code`.
- Changing a bot's engine replaces its Bot's harness after the current
  task and adds the new engine's hosts it lacks, keeping its
  instructions and its home, then keeps the choice; the participant
  service binds it as `SetEngine`. The memory note also asks the bot to
  keep a hand-off of each conversation in `/workspace/handoff/`, up to
  date at the end of each task, and to read it when it starts without
  the conversation, so a new engine takes the conversation up.
- An app killed between the two is repaired at the next start by
  declaring the Bot again from what the hub kept; the Bot's declaration
  is forgotten once it is made. While the daemon cannot be reached the
  participant stays and a later start tries again. Where a Bot of
  another definition took the name, the bot is created again under the
  next suffix and the participant without a Bot is removed. A creation
  and the repair hold one lock on a file beside `hub.db`, across app
  processes, so neither reads the other's half-made bot. A participant
  an app without this left behind is not repaired: the hub cannot tell
  it from a bot whose Bot the owner deleted.
- `internal/message/` holds chat and mail from any participant to any
  other, a group's going to its lead, each person's and bot's inbox,
  held messages, grant requests, the applications to register a bot asks
  the owner to send (`register_applications`, ADR 0335), the task each
  chat to a bot becomes and the bot's reply, with its SQLite code in
  `sqlite/` and its daemon code in `daemon/`. A task keeps the reason
  the daemon gives for its waiting or its failure (interface 12
  MSG-12), which the page reads on the chat's entry, and a bot that
  asked is told it in the reply. It answers the chat
  between any two participants and every chat one takes part in, latest
  first, and the mail one exchanged, sent and received, its Inbox
  threads (ADR 0289). A bot has one chat with the owner (ADR 0265, which
  supersedes ADR 0230's topic conversations; migration 0039 folded the
  topics kept into it), and a bot's `send_chat` answers it. The
  owner's chat may quote an earlier one of the same chat, theirs or the
  bot's, which the task's input then holds before the words; one in the
  same words as the owner's own says it again, and quotes what that
  one quoted
  ([ADR 0418](./adr/0418-a-chat-reply-quotes-the-message-it-names-unless-it-says-the-same-words-again-and-the-bot-is-given-the-quote.md)).
  What the owner writes there themselves is given to the bot as the next
  turn of one conversation, under the random name `chat_conversations`
  holds, with the chat's latest messages for an engine that cannot go on
  with it (`turn.go`); a mail, a task, an automation's firing and a
  request from outside are each a conversation of their own. An entry
  says `forgot` where the conversation began anew and older words of the
  chat were left out
  ([ADR 0446](./adr/0446-the-owners-chat-with-a-bot-on-their-pc-is-one-conversation-and-goes-on-from-the-chats-latest-messages-where-the-engine-cannot.md)).
  `internal/app/` binds sending, conversations, the inbox, held
  messages, grant requests and the settings to the page. A chat a bot
  sent the owner is unread until the page shows the chat
  (`MessageService.MarkChatRead`), and `Conversations` answers each
  one's unread count
  ([ADR 0391](./adr/0391-the-desktops-chat-is-marked-unread-with-a-dot-from-read-state-the-core-keeps-and-a-chat-starts-in-a-dialog.md)).
  The answer to the owner's own chat may come with what the engine
  suggests they say next, which the hub holds in memory and the page
  reads on the chat's last entry; a bot's setting, on unless turned
  off, stops the hub asking
  ([ADR 0424](./adr/0424-a-chats-next-message-suggestion-is-the-engines-own-shown-to-the-person-of-the-conversation-and-stored-nowhere.md)).
- The owner's chat carries up to 10 files, each up to 10 MiB and all up
  to 25 MiB (`MessageService.SendMessageWithFiles`). The hub keeps each
  file's name, type and bytes in `message_files` with the message; an
  entry lists name, type and size, and `MessageService.MessageFile`
  answers one file's bytes. The courier gives them to the bot with its
  task, in the daemon's message request (interface 12, release 0.12.0),
  and the daemon puts them in the bot's workspace (bot ADR 0075); a
  daemon before 0.12.0 would drop them, so a send with files is refused
  there with a message that says to update the daemon, and a message
  already kept ends its task failed; a daemon that answers 503 is asked
  again, after its `Retry-After` up to 10 seconds, 3 times at most. A
  file's name is at most 255 bytes.
- A conversation's events include a worker start: the time the bot's
  worker began the task a message gave it, which the daemon reports as the
  message's `startedAt` (interface 12, release 0.13.0) and the hub keeps
  with the task, once, as it reads the message. A task the daemon holds
  waiting, or one a daemon before 0.13.0 holds, has no start event.
- Every send is decided by `Check` and kept in the same step, one send
  at a time. A bot sends only from the task it has in hand, the one it
  was given or else its oldest pending one: what it sends, a reply
  included, is in that task's wake chain one step deeper, and a send
  naming no such task is refused, so no chain starts again at depth 0. A refused message is kept; a held or refused mail counts
  against the sender's hourly limit, and so does what the bot sends
  others in tasks (`task_sends`). Approving a held chat to a bot
  asks `Check` for the wake again.
- A task's result is not a send: no `Check` decides it, and it counts as
  neither a mail nor the one reply to the message that woke the bot. To
  a bot it is mail, in its inbox, and the conversation between the two
  bots shows it after the chat it answers, as it shows a result to a
  person. A bot's task input opens with who sent the chat, by
  identifier, and whether that is the owner or a bot, and ends with how
  many mails it has not read, where there are any.
- A courier moves each bot's one task on every two seconds while the app
  runs, the first time at start. A task waits while the daemon is
  unreachable or older than release 0.5.0; it fails where the daemon
  holds no such Bot or task, or refuses the message, and the reason is
  logged. A message whose request is larger than the daemon reads is
  refused when it is sent. The result is kept before it is taken, in the
  step that ends the task, so a reply is made once. A task that ended
  with no result keeps no reply.
- The page's chat lists the bots the owner runs, on this PC or a
  cluster, and no person (ADR 0289); it sends chat alone.
  `MessageService.ChatBots(org)`, `hubCore.chatBots`, lists an
  organization's cluster bots the signed-in person may chat with and
  where each runs, read from the platform's `listChatBots`; given such a
  bot's GRN, `SendMessage` and `Conversation` post to and read the
  organization's chat through the account rather than the hub, carry no
  files, and answer no events or waiting tasks; `hubCore.chatBotAvailability`
  asks `AccountService.Availability` of such a bot by its declaration's
  id and its place
  ([ADR 0303](./adr/0303-a-person-chats-with-the-bots-an-organization-placed-on-a-cluster-that-iam-bot-chat-allows-through-the-organizations-chat.md)). It creates a bot
  from a name and a SOUL, and shows a conversation, which it reads
  again 2 seconds after each answer. A bot's conversation leads to its
  chats with other bots, latest first, which the owner opens and reads
  and does not write in. A bot it creates has the standard
  size. The hub gives a bot created with no role `assistant`, since the
  daemon refuses a Bot without one and the page asks for none, one with
  no engine `claude-code`, and one with no host its engine's hosts; it
  reaches them where the PC's daemon gives workspaces a network.
- The page's Inbox (ADR 0289) has Messages, one thread for each
  participant the owner exchanged mail with, which opening marks read
  and a reply or a new message adds to, and Notifications: the grant
  requests and the held messages pinned on top, then each bot whose
  chat's last word is its own, which opens that chat. A held message
  shows, on the owner's asking, the chat between its sender and its
  recipient. "Other inboxes on this PC" shows a bot's threads, where
  the owner writes nothing and marks nothing read. A row is two lines,
  the title and time, then the sender, their organization or whose bot it
  is, and why it came unless it is a plain message; no chip says a sender
  is of the organization, and one the server
  did not find there shows "Unverified" or "Outside your organization"
  and no organization
  ([ADR-0378](./adr/0378-a-desktop-inbox-row-says-its-sender-organization-and-reason-in-plain-text-and-carries-no-badge.md)).
  The screens say
  "message", never "mail". A settings screen changes the settings of
  decision 13. All of it reads the core again 2 seconds after each
  answer, but the settings, read as the screen opens.
- A person is notified once for each chat a bot sends them, a task's
  reply among them, by the system's notification service the app
  already tells a Bot's fault by: as "the bot replied" where the chat
  answers a message and "the bot wrote to you" where it answers none,
  and a click raises the window and has the page open the chat between
  the bot and the person, scrolled to that message and marking it
  (`open-chat`, carrying the bot and the message). A bot the hub no
  longer holds leaves the chat's list open with a line saying so, and
  a message the conversation does not show leaves it at its end, as
  opened by hand. Mail tells nobody. The hub records the chat as told
  before it sends, so a restart tells none twice, and one whose send
  fails is not sent again. A reply nobody
  was told of, as one made at start from a result produced while the app
  was closed, is told then. A desktop without a notification bus is told
  nothing and records nothing.
- `internal/participant/` also holds groups: members and one lead, who
  is one of them. An identifier is a group's or a participant's, never
  both, and resolving a group's answers its lead.
- `internal/permission/` holds `Check`, the nine rules of decision 12,
  the standing grants and the settings of decision 13, with its SQLite
  code in `sqlite/`. It asks an interface for who takes part, and one
  for what was already said, which `internal/message/sqlite/` answers.
  A group's lead acting on itself gets nothing from leading it. A
  connector's tool call is decided through `internal/message/`, whose
  `UseTool` asks the owner once for a grant it needs, and a secret's
  use through its `UseSecret` the same way. The page lists no
  standing grant and revokes and changes none. It lists the groups and
  creates one, under Settings and from the picker of a product's
  manager or a process's owner, and changes and removes none.
- `internal/remote/` makes this PC one of its owner's devices
  ([ADR-0447](./adr/0447-an-owner-talks-with-the-bots-of-their-pc-from-their-other-devices-through-garam-which-carries-only-what-the-devices-sealed-for-each-other.md)),
  over the format in `lib/remote/`, with its rows in `sqlite/`, its
  Secret Service code in `keyring/` and garam reached by
  `internal/account/`. `NewRemoteDevices` in `internal/app/` puts it
  together over the hub. Where remote use is off it makes no key, and
  asks garam only whether it offers it.
  - **garam says who sees it**
    ([ADR-0488](./adr/0488-a-release-holds-remote-use-garams-answer-says-who-uses-it-and-no-answer-is-a-no.md)).
    Every Linux build holds it, and it is offered to an account for which
    `GET /v1/me/remote` answers one: a refusal, and no answer within 10
    seconds, is a no. A PC that has it on for who is signed in shows it
    without asking, so that they can turn it off. The page asks once for
    all its screens, as it opens, as who is signed in may be another and
    every 5 minutes; a sign-in that the same person alone could have made
    is not one. Until a yes it shows no Devices screen, nothing of
    another PC and nothing that leads to one, and the first screen does
    not wait for the answer. Under an account that is not offered it, the
    app asks garam that question and opens no connection. On Windows and
    macOS nothing of it is started and the page calls nothing of it,
    since the app has no way there to ask for the person's password.
  - **Settings has a Devices screen,** where it is offered. It turns
    remote use on and off, adds a device by a QR code or two numbers,
    removes one and begins a list anew
    (`lib/design/src/settings/remote-devices.tsx`). It holds no rule of
    its own: what may happen is the core's to say.
  - **A cancel takes back the step it was asked in,** until what the
    person confirmed is being signed: from then on the cancel is refused
    and the step is carried through. The screen's confirmation names the
    approval it showed, so it allows no other.
  - **The person is asked through polkit,** by `pkexec/`: an
    administrator's password, for every step that reads the approval
    key. Where the question is closed or refused, or there is nothing to
    ask with, the step does not happen, and an app run as the
    administrator is refused without asking. A passed question does not
    show that a password was typed just then: polkit may keep an
    earlier answer, and the owner's own polkit rules can allow it
    always, which the app does not prevent.
  - **The deb, rpm and Arch packages word the question:** `pkexec` runs
    `/usr/lib/garam/garam-confirm`, which does nothing, under the action
    `sh.garam.remote.confirm` (`packaging/polkit/`), which takes an
    administrator's password in any session, a remote desktop's too,
    and keeps none.
    Where a PC has not both files, as where its package is older than the
    app that updated itself, the app runs `pkexec /usr/bin/true` as
    before and polkit words the question for that program.
  - **Signing out deletes this PC's keys and list,**
    with no password asked, once the session is known to be over: one
    behind a locked keyring is not. A sign-in that garam ended deletes
    nothing, and nothing kept of one person's devices is told, changed
    or sent for while another is signed in, also offline. A sign-in that
    kept nobody's name has it from garam once garam names the account.
  - **A desktop notification of what a device did is raised past the
    person's settings** for notifications.
  - **The three private keys are in the keyring alone,** under
    `remote-device/<folder>/`. `hub.db` names the folder before a key is
    made, so no key is left that nothing names, and holds only what
    garam holds too: the list and the key documents. A
    key is read back before anyone is told of it. With no keyring, or a
    locked one the person does not open, remote use is not turned on.
  - **The approval key is read only after the person confirmed** what
    is signed with it, and nothing is signed where the list changed
    meanwhile. An entry counts once it is in the list garam gives out.
  - **The list is followed before anything else of a connection.** One
    that parted from what this PC took stops remote use, also after a
    restart, until the person goes on or forgets the list. An older one
    is refused. Where the list no longer names this PC, its keys are
    deleted, also where the app ended before it could.
  - **A sign-in that garam ended deletes nothing.** garam ends that of a
    device that is removed, so remote use stands still and says that
    this PC may have been removed. The list tells once somebody signed
    in again.
  - **The receiving keys, one of each suite, change after 7 days** and
    the old ones are deleted 8 days after newer took their place. A PC that finds a key
    document of its own that it does not know takes itself for an
    earlier copy and stops asking.
  - **A new list in the place of another is begun after a sign-in of
    now,** by the account the person confirmed it for: another's sign-in
    is not kept. garam asks that the person signed in within the last 10
    minutes. It also knows one sign-in as one device, so a PC that lost
    its keys signs in anew before it is a device again.
  - **An approval is one of the format's two ways.** The numbers typed
    wrong are counted in `hub.db` before the person learns the answer.
    A PC has no camera, so it takes part in the QR way only as the one
    that shows the code. Its 2 minutes are the wall clock's, and a clock
    that goes back ends it.
  - **One connection is kept** and opened again after 1 to 30 seconds
    and a random part, more seldom the more of them were lost within a
    minute, after 15 minutes where garam has nothing for this PC, and
    not before the person does something where only they can change it.
  - **Whatever is opened or sealed asks each time** whether remote use
    is on and not stopped, and whether the device is listed and in use.
    A changed account, a removal and a list that parted end the open
    connection.
  - **What an envelope did is stored at once** with its number, its
    receipt and the ID its message will have in the chat, so the owner's
    words are in the chat once, whatever becomes of the answers. They go
    into it after all that waited was taken, in their order, and not
    before a number that is missing. A word that is refused as garam's
    box is full stays here and is sent again.
  - **A device takes back what has not begun.** Words that still wait to
    go into their chat go; a word that has not come is kept by its ID
    for 8 days and is not done when it does. One that is in its chat, or
    a card that was answered, is too late to take back.
  - **Which bots leave this PC is decided in one place,**
    `RemoteHub.Shown` in `internal/app/`: those of the owner's own whose
    commands are isolated. Every read and every write goes through what
    it answered, which a test holds. A device knows a bot and its chat
    by a random ID and by numbers of its own without gaps, so it is not
    told that there is another. A bot that is no longer shown is one
    that never was, and each device that was told of it is told to
    delete it until it says that it did. Its receipts that wait are
    taken back.
  - **What was said while a bot was not shown stays here,** also once it
    is shown again: a device is given one line in its place, and nothing
    of it is a chat's last message, counted as unread or named as what
    another answers. The PC keeps the times in which it knows the bot to
    have been shown, and looks at each request and every 5 minutes. Two
    looks are of one time where the daemon's run and the organizations
    the bot has left are the same, since developer mode is fixed for a
    run. Where they are not, what is not known to be of the new run
    stays here, and so does all from before remote use was turned on.
  - **What began on another device bears a mark,** `message.MarkAway`,
    a bit beside "began outside" that every way of that mark carries: a
    message, a result, a letter and the wake by it, and what a turn
    writes in the Cowork, a document or its memory. The words of a
    device are given it as they are written into the chat, and it holds
    back nothing for a bot that the devices are shown.
    - **A task with the mark is looked at once more** as the hub is to
      give it to a bot. Where the bot is not shown by then it is not
      given, and the chat says that it was not started. `KeptHere` in
      `internal/app/` answers, by the rule of what is shown.
    - **The daemon holds it from there on.** It is given such a task as
      one for a sandbox alone, and ends it where the bot's workspace has
      none as the task is to run, also after it started anew in
      developer mode (interface 12's MSG-17). The chat says so. An older
      daemon, which cannot be told that, is given no such task. Where a
      daemon from before interface 12's 0.53.0 is put back while one it
      was given waits, that daemon does not know the mark and runs it as
      any other.
    - **What is given as earlier conversation leaves marked messages
      out** for a bot that is not shown, in the chat's own turn too.
    - **A list gives an item with the mark, and marks the turn,** as
      reading it does. A bot that is not shown is given none of it in
      any turn: a list says that it is hidden, and a read and a write of
      it fail.
  - **What waits ends with what it came through:** once the device was
    removed, remote use is off or this PC is another device, it does not
    begin and its text is deleted. The owner may begin what waits only for a number that is missing.
  - **What has the form of a secret is covered** in what leaves, with
    the forms `internal/secretform/` knows.
  - **No browser is served**
    ([ADR-0476](./adr/0476-the-web-keeps-the-console-alone-of-its-screens-for-work-and-an-organization-is-managed-there-alone.md)).
    This PC begins no approval of one. One that is in the list all the
    same is in no screen's list, nothing is sealed to it, and what it
    sends is dropped.
  - **A choice is answered on another device as on this PC's screen,**
    once and only as it was shown: the device names the digest of what
    it was given, and the first answer stands. `internal/ask/` keeps
    which device answered, and the press, so that an answer that comes
    again after a crash is told from a second one. The turn that goes on
    bears `message.MarkAway`, also where a press on the PC starts it and
    it is told of the other device's answer. A card has buttons there
    where the device was given the whole of it, with nothing cut or
    covered as a secret, and a task's question, a skill and a connector
    are answered on the PC.
    - An answer waits for all that the PC was not given yet, and for
      each number of that device before its own. Until then garam keeps
      it, so nothing is done of one whose connection ended. The PC holds
      64 words of a device so, and leaves any other at garam.
    - A card is told of only where the message whose turn asked it is,
      where it was itself made while the bot was shown, and where no bot
      that it offers by name stays on this PC. A receipt that names such
      a bot is taken back with it.
  - **A held send is let go or refused from another device for the
    moment, once.** The device opens the card and is given the whole of
    what would be sent and a value of the PC's, which is in memory
    alone, is of that card and that device and ends after 2 minutes. It
    is spent as it comes back, before anything is checked. The approval
    is checked over what this PC has of the card, and what is let go
    bears `message.MarkAway`: the message, or the page that a task or a
    comment is written to and the wake by it.
    - A send whose text does not fit one word, or has what is covered as
      a secret, is answered on the PC, and so is every one by a device
      without an approval key. The space it goes to is said only where
      each recipient is a bot the device knows.
  - **Whatever else waits for the owner is of the time in which it was
    made,** as a card is: a held message, task or comment, a request and
    a question.
    - What shows words of a page tells of every bot that wrote a version
      of the page that is kept, and of those its task names. A held task
      does so for the page it moves and the one it goes under, a held
      comment for its page and for whoever began its conversation, and a
      task for its own. Each of them must be shown now, and have been
      shown as it wrote.
    - Once the personal tasks have moved, a task is read off its record
      and not its page: a held move of it, a held comment on it and the
      owner's turn on it tell of every bot in the record, as each wrote
      there.
    - Where that cannot be read, a send is held no more, or its page is
      an organization's, no device is told of it.
  - **A word waits for the bots' daemon** where that does not answer yet,
    and the later ones of its device wait for it. A request is answered
    as unavailable meanwhile.
  - **A work goes with its message.** A device is given a work only
    where it was told of the message it is done for. The lists have those
    in hand, a chat's item has its own, and a work that ended changes its
    item, so that a device that was away learns how it ended. Steps are
    given for a chat that is open, and stopping one is what this PC's own
    screen does.
  - **A card goes with the message it is shown under** on this PC: the
    bot's last answer to the message that asked, else that message, and
    none while it is in hand. A change of the card changes that message,
    so one answered anywhere closes wherever it is shown. A message
    carries one card, the waiting one before those answered.
  - **An open view or chat is sent what changes** for a minute after it
    was last said open, gathered for half a second.
  - **This PC uses the bots of the owner's other PCs** as a phone does:
    it is listed as one that both runs bots and asks. What another PC
    said is held in memory alone and asked for again where this PC or
    that one connects anew, or a word of its may have been lost. What
    another PC says it serves no more is dropped and confirmed. Words
    and presses said from here are kept in `hub.db`, with their text,
    until a chat there shows them or a receipt says what became of them,
    so they reach a PC that is off and can be taken back.
  - **Looking and asking are apart.** A screen asks a PC for its bots
    when it opens and on a timer, and only reads on what changed, since
    every `view.open` is answered. Which PCs are on is read from the
    relay's list each time this PC connects, as its stream tells only
    changes.
  - **A word lasts seven days from when it was written.** One that was
    not delivered by then, or whose PC left the list, keeps its text for
    eight days more, where its chat was or in the chat list, until the
    owner deletes it. One too long for an envelope is refused before it
    is kept.
  - **What another PC sends is bounded** in its parts, its items and its
    texts, and what it said to erase is remembered for eight days.
  - **Served so far:** all a viewer may ask but what goes between PCs: a
    letter is answered as unavailable.
  - A test holds that the package reaches none of those that hold a
    login ([ADR-0447](./adr/0447-an-owner-talks-with-the-bots-of-their-pc-from-their-other-devices-through-garam-which-carries-only-what-the-devices-sealed-for-each-other.md)
    §What keeps a login on its PC).
- `internal/automation/` holds the owner's automations, each a
  resource with a spec and a status (ADR-0320): `filestore/` keeps
  each as `automations/<id>.md` beside `hub.db`, the spec in a head of
  `key: JSON` lines and the instruction as the body, and the status in
  `<id>.status.json` beside it, under the lock on `automations/.lock`;
  `sqlite/` only reads the `automations` table of before, which
  `ConvertLegacy` moves into files once at the start, allowing every
  tool as those did. `internal/app/` binds creating, reading, listing,
  changing and removing them to the page, and names the folder, which
  no screen shows. Settings' Automations screen, and a bot's own page
  for that bot, list every row ADR-0474's one list holds: what starts
  it, what it does, its state and its next run, which the hub works out
  as it answers and keeps nowhere. A row's page creates or changes an
  automation or a bot's new messages, or shows a bot's wait; a row is
  turned off and on, and removed or its wait dropped once the owner
  confirms. An instruction longer than a message to a bot takes is
  refused when it is set, since every firing of it would fail. While
  the app runs it looks for due ones every 5 seconds and sends each as
  the owner's chat to its bot, the message marked with the
  automation's ID, and the app waits for that loop to stop before it
  closes the database. A bot's call from such a task is refused before
  any other check where the automation's allow list does not hold the
  tool, and an empty list holds none. A schedule is every N minutes or
  hours, daily at a time, or weekly on chosen days at a time, in the
  computer's local time. Due times missed while the app was closed fire
  once for each automation. While the task of an earlier firing waits or
  runs, none is sent, and the due times that pass are one firing once it
  has ended (ADR-0450 decision 3). A firing's instruction is the owner's
  words and no wake of decision 2: its task reads marked content, which
  marks its turn. A due time is recorded as fired before it
  is sent, so a crash, a restart or a second process sends none twice,
  and one whose send fails is not sent again. A schedule newly set or
  turned on is due only from then. A firing sends to a bot whatever its
  engine signs in with
  ([ADR-0450](./adr/0450-a-change-in-a-bots-inbox-or-the-end-of-a-wait-wakes-it-with-one-line-and-work-that-began-in-outside-words-stays-restricted.md)
  decision 24). A bot that was given a model key and has not started on
  it, as just after the daemon starts, keeps its automation due, and
  `message.Service` has a task already sent wait for the same: the row
  says to restart the bot, or to check the key where the bot cannot run
  on it. A task that waits so holds up none of the owner's chats behind
  it. A webhook starts only a bot that
  `place.Client.RunsUnattended` answers runs on an API key (ADR 0377):
  its held row says why, a sign-in that could not be read apart from one
  that is no API key. An automation starts
  on its schedule, a request from outside or one pull request or CI run:
  no message starts one. Signals are CloudEvents
  envelopes, and a file may hold the condition that says which messages
  would wake its automation, which is read and kept for a later release
  (ADR-0320 §Errata).
  [ADR-0450](./adr/0450-a-change-in-a-bots-inbox-or-the-end-of-a-wait-wakes-it-with-one-line-and-work-that-began-in-outside-words-stays-restricted.md)
  also replaces that no message wakes a bot; of it,
  a message between the owner's bots wakes its recipient, and no
  message starts an automation.
- An automation on a pull request or a CI run runs once, when the pull
  request is merged or closed or the run has finished, and turns off. It
  waits 7 days unless the owner says, 30 at most, and turns off with why
  where the time passed or the connector or sign-in no longer reads it.
  The event's own time is held against that end, so one read late still
  runs; its loop is apart from the schedules', which a slow answer of
  GitHub's therefore does not hold.
  `internal/githubwait/` reads it as it reads a bot's wait, and lists the
  repositories and open pull requests the owner picks from, whose titles
  are shown and neither stored, logged nor given to a bot
  ([ADR-0474](./adr/0474-the-owner-makes-a-one-time-automation-on-a-pull-request-or-a-ci-run-and-what-starts-a-bot-is-read-as-one-list.md)).
- `internal/app/` binds what starts a bot as one list, read from the
  automations, each bot's setting of new messages and the waits held,
  with the owner's dropping of a wait and the tools an automation may be
  allowed. A wait carries the bot's one-line note, and a chat shows what
  an automation sent as one line that says so (ADR-0474).
- `internal/document/` holds the documents, with its SQLite code in
  `sqlite/`: a title, a description, content in `md`, `html` or `txt`,
  the folder it is in, the participant that created it and the one
  that last changed it, each the caller's identity and never the
  content's. A title is required and at most 200 characters, a
  description at most 1000, the content at most 128 KiB of UTF-8 with
  no control character but a tab or a line break, so a bot reads the
  largest in one tool answer, and another format is refused.
  A list carries no content, the document changed last first.
- A document's content is a Yjs `Y.Text` named `content`, kept in
  `hub.db` as a state and the updates after it, folded into the state
  after 200 updates; `internal/document/goja/` merges and reads it
  through the Yjs bundle `garam-desktop/engine/` builds, which
  `check-gen` checks. An editor joins a document and is answered its
  state, its session and its level, pushes each update it makes and is
  sent every other session's; an update from a session that only
  suggests, or one that leaves text a document may not hold, ends that
  session. Who is editing is the participants joined, and those who
  changed the document through the hub in the last minute
  ([ADR 0228](./adr/0228-a-documents-yjs-state-lives-in-the-hubs-database-and-a-bot-edits-through-the-hubs-tools-over-the-version-it-read.md) decisions 1 and 2).
- A change through the hub (the page's form, a bot's tool, an accepted
  suggestion, an applied copy, an undo) is written over the version it
  was made from and merged into the latest content by the difference;
  a stretch it changed that others changed since, or a character
  either side of it, is refused with the reason. Every change is a
  version that records the document as it left it, who made it and
  whether a person or a bot, and how; live edits become one version
  when another change comes, a session leaves or the document is read.
  Any version but the first is undone over what came after (decisions
  3 and 4).
- Folders hold documents and other folders. A rule gives one
  participant `edit` or `suggest` in a folder or at the top; the
  nearest rule naming them decides, and without one the author of a
  document and the creator of a folder it is in edit, any other person
  edits and any other bot only suggests. Anyone creates a folder; only
  the owner sets rules, moves documents and renames or removes folders
  and documents (decision 5).
- A suggestion replaces one span of its version, named by text that
  stands there once or by its span in UTF-16 units; a draft copy is a
  whole text its author may write again. Each shows where it now stands
  in the latest content, or that it no longer merges, as a copy shows
  its difference by lines; one who edits the document accepts or
  refuses it, and its author withdraws it (decision 6). The answer
  carries the version of the live text its places refer to and that
  text's Yjs state vector and snapshot (the vector with the delete
  set), read with the places under the room's lock, so a page maps a
  place only through the updates it holds beyond them: the snapshot
  tells it which units a deletion since removed were held, which the
  vector alone does not, and its size grows with the separate runs of
  deleted text in the history, with no limit applied.
- `internal/app/` binds the documents to the page as the owner, and
  sends it the `document-update` and `document-changed` events;
  `frontend/src/documentSync.ts` keeps a page's `Y.Doc` in step with
  the hub. The documents screen still edits a document's whole text in
  a form, written over the version it read, and shows no folders,
  suggestions, copies, history or who is editing: those screens are
  #2460's.
- A document's `md` is rendered and its `md` and `html` kept to an
  allowlist in the core, and the page's documents screen shows them
  only in a frame `sandbox=""` under a policy that loads and runs
  nothing; `txt` it shows as text. The screen lists the documents with
  their title, description, format and author, opens one, and creates,
  edits and removes them
  ([ADR 0221](./adr/0221-a-documents-html-is-kept-to-an-allowlist-in-the-core-and-shown-in-a-frame-sandboxed-of-everything.md)).
- `internal/connectors/` holds the personal connectors the owner adds
  by hand: an identifier made from the name as a bot's is, a name, a
  server URL and a keyring reference, with its SQLite code in
  `sqlite/` and its Secret Service code in `keyring/`. An optional
  token is kept in the Secret Service keyring and nowhere else: not in
  `hub.db`, a log, an error or what the page reads. A computer where no
  Secret Service answers adds no connector, with or without a token,
  and nothing falls back to a file. A token goes only to an `https`
  server, and a URL holding a user, a password, a query or a fragment
  is refused.
- Each HTTP secret and connector a bot is given, and each connection of
  its organization, has a switch, "Give to workers too" (ADR-0505
  decision 15): whether the bot may pick it for a worker of its own. It
  is on at first, and `hub.db` keeps only those turned off
  (`bot_worker_items`). The database drops that row with the grant, so a
  secret or connector given again starts on. A connection has no grant
  on this PC, so its switch stays as it was set. A model key has no
  switch. `internal/app/` binds reading and setting it; no screen sets it
  yet. What the permission check refuses the bot is not listed for its
  workers. A connection's switch is read only for a bot registered with
  an organization, and set only for a name its organization has a
  connection of, which takes garam answering.
- A worker is lent an HTTP secret (ADR-0505 decision 15) while four
  things hold: its bot is given the secret and allowed it now, it was
  picked for the worker, the switch is on, and a turn of the worker is in
  hand. Its copy in the gateway and its stand-in are its own. A take-back
  or a switch turned off drops the copy at once; the end of a turn drops
  it with the next sync. Where the workers, their grants or their names
  cannot be read, every worker's copy goes and the bots keep theirs; a
  worker whose name is not its own is lent nothing. The worker's record
  keeps identifiers and names alone, and no removed secret's identifier
  is used again, so a secret added later is not the one picked. It is lent
  no model key: as long as it is there it reaches its bot's model by its
  bot's LLM socket, as an errand does, and its use counts as the bot's.
  Where that bot's key is Bedrock's or Vertex AI's, it is given a copy of
  that key instead, as an errand's Bot is.
  **Not built:** what runs a worker's turns, so the hub is told of none
  and lends nothing.
- The bots given a connector are the `tool.call` grants on its
  identifier, which `internal/permission/` now also takes back.
  Removing a connector deletes its keyring entry, then closes every
  open grant request for it and takes back every grant of it, then
  removes the connector, so a removal that stops part way is finished
  by removing again. Adding one closes and takes back the same first,
  so nothing left on its identifier by an earlier connector passes to
  it. `internal/app/` binds adding, listing, removing, giving, taking
  back and listing a connector's tools to the page, and answers a
  keyring that is missing, locked or refusing, and a server that
  refuses the token or does not answer, as states the page words for
  the owner to act on.
- The page's connectors screen lists each connector with its server
  URL, whether its server answers, its tools' names and the bots given
  it, and gives a bot a connector, takes it back and removes one once
  the owner confirms. It reads the list again 2 seconds after each
  answer, and a server's tools as the screen opens and on the owner's
  asking, since each listing is a call to the server. Adding a server
  by hand sits under an advanced option: a name, a URL and an optional
  token in a masked field, cleared once the connector is kept and
  never filled from the core. The inbox names the connector a bot's
  grant request is for, and granting it gives the bot that connector.
- A Connect GitHub button on that screen signs the owner in to GitHub
  through `internal/connectors/oauth/`, with the device flow of the
  OAuth App "Garam Desktop" the garamsh organization registered (client
  identifier `Ov23liYHx1pem41sWsLt`, scopes `repo`, `read:org` and
  `read:user`), and keeps GitHub's official remote MCP server,
  `https://api.githubcopilot.com/mcp/`, as a connector (ADR-0222). The
  page shows the code and opens GitHub's page in the system's browser;
  the hub asks GitHub for the token at its pace until the owner
  approves, refuses or the code expires, follows no redirect from
  GitHub's endpoints, and starts no sign-in where no keyring answers.
  A newer sign-in cancels one still waiting. The access and refresh
  tokens are in the keyring alone; `hub.db` keeps only which service a
  connector was signed in to. A server that refuses the token gets
  it refreshed once, one refresh at a time, and the listing, or a call
  the refusal shows ran no tool, is made again; where no refresh token is kept or GitHub no longer accepts
  it, the connector needs signing in again, which its card offers, and
  signing in again keeps its identifier and the bots given it.
- A Connect row for Notion beside GitHub's signs the owner in to
  Notion's remote MCP server, `https://mcp.notion.com/mcp`, by a code
  with PKCE (ADR-0483 decision 16). For each sign-in
  `internal/connectors/oauth/` opens a listener on 127.0.0.1 at a port
  the system picks, registers a public client redirecting to it
  (RFC 7591) and opens Notion's page in the system's browser. The first
  return bearing the sign-in's `state` is taken and checked to name
  Notion as its issuer; another state, or a second return, is refused.
  The listener closes at that return, at a cancel, when a newer sign-in
  replaces this one, or after 10 minutes. The registered client's
  identifier is kept in the keyring with the tokens, which renew and are
  removed as GitHub's are. The page shows a dialog while it waits and
  says there why a sign-in did not connect. Notion's search can reach
  other apps connected to that Notion, and a call believed read-only
  still sends its search words out.
- Below them stands a Slack row for each of the person's organizations
  that connected a workspace, and none of one that did not or whose link
  could not be read
  ([ADR-0485](./adr/0485-garams-own-slack-app-lets-a-linked-member-call-a-bot-from-a-channel-as-given-work-everybody-elses-words-stay-outside-words-and-what-was-read-goes-within-three-days.md)
  decision 3). It links the person's own Slack account: the app opens the
  console's page, which begins the link in that browser's session, with
  the organization and the account the app is signed in as in the
  address and nothing that links whoever opens it. It reads
  `getMySlackLink` every two seconds until the account is there, a try
  that began since has failed, the person cancels or ten minutes are
  over, and says each failure in its own words. Canceling ends the wait
  and not what the browser began. The row's menu ends the link, after a
  dialog that says what follows. The app holds no token and no ID of
  Slack's.
- The hub lists a connector's tools (name, description and the JSON
  Schema of their arguments) and calls one with arguments, through
  `internal/connectors/mcp/` over MCP's streamable HTTP transport
  (`github.com/modelcontextprotocol/go-sdk`), one session for each
  listing or call. The token is read from the keyring for each and is
  sent only to the server's own origin: a redirect within it is
  followed, one to another origin gets no request at all. A server
  that answers 401 or 403 is said to need signing in again, as is a
  token gone from the keyring; no error the hub answers holds the
  token. A listing or a call ends after a minute and after 8 MiB read.
  A tool that reports failing is a failed answer, not an error. The
  connectors screen lists them, and the bots call them, below.
- `internal/secret/` holds the owner's secrets (ADR-0227, ADR-0324): a
  name, its kind (a model key, an http secret or another, ADR-0247), the sites
  the value may be sent to and the value; a model key also keeps its
  provider, which fixes its one site, the models it allows and the
  tokens the owner lets each bot use of it on a day, which is no plan
  limit and which the app holds (ADR-0444, below). A model
  key's value is an API key: `Add` and `Change` answer
  `secret.ErrOAuthToken` to an OAuth token (`sk-ant-oat`). Its
  SQLite code is in
  `sqlite/` and its keyring in `keyring/`. `hub.db` keeps the name and
  the sites, the Secret Service keyring the value under `secret/` and
  the identifier, and a computer where no keyring answers keeps no
  secret; no value reaches `hub.db`, a log, an error or the page, which
  sets one and never reads it back. A site is a host, or `*.` and a
  domain, with a port where it is not 443. The bots given a secret are
  its `secret.use` grants. The owner gives one from its card under
  Settings > Connectors, which offers the bots that do not hold it: a
  model key to one whose engine takes its provider and that works in no
  workspace of its own, where the daemon puts none, and an HTTP secret
  to no bot of an organization, which the hub refuses. Before a model
  key is given the card says that the bot is charged on it, and in
  whose place. A bot of this PC's own is also set on a model key, or
  back on the account, in the Engine section of its settings, and the
  New bot card offers the keys its engine takes, so that someone signed
  in to no engine can make a bot: the card makes it and then gives it
  the key. Where that give failed, the card keeps all but the key as
  made and settles the bot on the choice from what it then holds. A
  give from the page that the gateway or the keyring refused is taken
  back where the bot did not hold the secret before (`GiveWhole`), so
  that no grant said to have failed takes effect later. A new key is
  given before the one it replaces is taken back, and nothing changes
  what a bot runs on by itself. A model key
  given to a bot puts it on the one model the key allows, where it
  allows one and the bot's engine takes its provider. Where the key
  allows more and the bot's model is none of them, its chat sends
  nothing until one is chosen, and no automation runs: the
  automation's row says why. A task the provider refused the key of
  ends with the reason `keyRefused` in place of the engine's words,
  and its chat offers the bot's settings. No route gives a bot the value: the hub
  keeps no environment variable and gives a daemon's message none
  (ADR-0324), so a bot holds the stand-in the egress gateway swaps, or
  sends through the hub. A secret of another kind reaches no bot: `Add`,
  `Give` and `Send` answer `secret.ErrNoRoute`, and one kept from before
  is listed and can be removed. `list_secrets` gives the calling bot
  each HTTP secret given to it by name with its own stand-in.
  Removing a secret deletes its keyring entry, then closes the requests
  and takes back the grants on it, as removing a connector does.
  `internal/app/` binds adding, listing, changing, removing, giving and
  taking back to the page, and answers a keyring that is missing,
  locked or refusing as a state the page acts on. `Send` puts the value
  where the bot wrote `{{secret}}` in an https URL, a header or a body,
  only after `UseSecret` allows the bot the daemon names and the host
  and port are one of the secret's sites; it follows no redirect, waits
  a minute at most, and answers the status, the headers and at most
  128 KiB of the body with the value cut out, raw or URL-escaped,
  wherever the site echoed it.
- `internal/siteaddress/` holds, for each name the owner's HTTP secrets,
  the services of this PC's settings and the model keys go to, the
  addresses inside a network that the owner confirmed
  ([ADR-0449](./adr/0449-a-name-a-bots-secret-or-service-goes-to-is-reached-inside-a-network-only-at-the-addresses-the-owner-confirmed.md),
  [ADR-0454](./adr/0454-the-egress-gateway-is-given-the-addresses-the-owner-confirmed-for-each-name-and-for-the-host-of-a-model-key.md)).
  `hub.db` keeps them by host in `site_addresses` (migration 0086), with
  those the name answers now that wait, and those no one can confirm.
  `Look` looks every name up, takes what they answer as confirmed the
  first time of all, for the model keys by themselves (migration 0087),
  and forgets a name in use no more; the app calls it before it first
  brings the gateway in step. `LookAgain`, each minute and as the
  gateway's records name an address it refused, looks up the names that
  wait, those that have not answered since the start and those refused.
  A look-up that began before what is kept, by the owner's confirmation
  or a newer look-up, changes nothing. Under one site `*.` at most eight
  names wait for the owner; a request to another is refused and the name
  is not kept.
  `DialContext` looks a name up and connects to an address it checked,
  and carries what `secret.Send` sends over a transport that asks no
  proxy and keeps no connection. It tries the allowed addresses 300 ms
  apart, side by side. `app.SiteAddresses` has the gateway's table set
  again after each change of what is confirmed, and at the next look-up
  where the gateway did not take it or a site's addresses could not be
  read. `app.SecretService` binds listing, checking and confirming to
  the page, which asks where a secret is added, its sites are changed
  and its use is granted, and shows what waits in the Inbox and on the
  secrets' screen. A name that answers none but addresses no one can
  confirm shows on that screen alone.
- The app runs no mvmd setup at its start: no `mvmctl`, no `pkexec`
  for mvmd and no record of one in `hub.db`
  ([ADR-0349](./adr/0349-the-desktop-runs-no-mvmd-setup-at-its-start-and-asks-the-owner-for-no-admin-rights-there.md),
  which retires ADR-0263 decision 1; migration 0057 drops
  `mvmd_host`). The app calls no Machine API and holds no caller
  certificate to renew (garam-bot ADR 0096 decision 7).
- `internal/egress/` runs the PC's egress gateway, `sluice`, as the
  owner's process (garam-bot ADR 0096 decision 5), under a keeper in a
  user unit that goes on while the app is replaced
  ([desktop-update.md](./desktop-update.md) §What a bot is served while
  something is replaced), or as the app's own child where the unit does
  not start. It is of the release whose `egressapi` and `sealed` modules
  the app links, which go.mod names as a tool. Every package carries it
  at `/usr/lib/garam/sluice`,
  and `FindBinary` looks there, beside the app, then on PATH, in that
  order. Its folder is `$XDG_STATE_HOME/garam/egress`
  (`bot/api/egresssocket`), mode 0700 with `keys/`, a folder for each
  generation of the gateway's program, and `sock`, a link to the sockets
  of the one in use. The gateway makes its key in `keys/` the first time
  (`--create-key`). `Process.Keep` starts the gateway again when it
  exits or fails to start, after a wait that doubles from one second to
  one minute, and the hub puts the table in each time the gateway
  answers, since the gateway holds it in memory. `Gateway` sets the
  gateway's whole table on its control socket (`PUT /v1/table`): each
  bot given and allowed an HTTP secret or a model key is a workspace
  known by its own proxy and LLM sockets in `sock/`, each copy a secret
  of the caller `garam`
  named by `secret.GatewayName`, its value sealed with `sealed` to the
  first key `GET /v1/keys` answers, under every field of it that a seal
  binds; a model key is an `llm` secret with its model API and models.
  Every value is sealed with `egressapi`'s `Secret.Seal`, and an HTTP
  secret says `anywhere`: the owner names its sites and no header, and a
  bot writes its stand-in where the site reads it (sluice ADR 0036). A
  gateway in garam's Linux of another release than the app's is given no
  such word, which one before it would refuse the table for, and no
  secret of a header, so no key of Bedrock or Vertex AI.
  The key of the owner's cloud (bot ADR 0137) is one too of a Foundry
  resource, at the resource's host below `/anthropic`. One of Bedrock or
  Vertex AI is a secret of kind `http` for the cloud's one host and the
  path of its models, which says the header `Authorization` with the
  scheme `Bearer`, so that it is put in there alone, and that host is on
  the bot's list of hosts. The value and the models are read from the
  owner's settings of Claude Code, or the value from
  `internal/cloudkey/`, each time the table is set. `hub.db` keeps the
  host and the AWS profile's name or Vertex AI's project alone, with the
  models of when it was chosen; the keyring holds none. Its row is an `anthropic` key's whose
  `cloud` names the cloud, so that a version that knows none has its
  bots wait for the value. `UseCloud` makes and gives it, and of another
  cloud changes the row in place, `Add` refuses it, and `LeaveCloud`
  removes it. A bot given an Anthropic key of its own has no copy of it,
  whether that key can be used or not. `Cloud`, which the page asks, has
  the table set again where the settings or the key changed. Settings
  that name another cloud or none, and a sign-in that ended, leave the
  bots' copy out as a value that is gone.
  A workspace's `internal` list holds each site of the owner's HTTP
  secrets and of the services this PC's settings name, as
  `<host>:<port>`, 443 where the site has none, and `internalAddresses`
  the addresses the owner confirmed for each (ADR-0454). A model key has
  those of its host in `addresses`. A list is never left out, since the
  gateway takes any address then: one with none is empty. The gateway
  reaches these at a listed address too, and every other destination at
  a public address alone, whatever the table says. A site written `*.`
  is not listed, nor is a host an organization's app connection names,
  and loopback and the PC's own addresses stay closed to a listed one
  too
  ([ADR-0442](./adr/0442-a-clusters-administrator-declares-a-model-provider-and-a-trust-policy-garam-declares-bots-and-workspaces-and-a-cluster-bot-reaches-the-internet-but-never-the-clusters-own-network.md)
  decision 13).
  The app starts the gateway with `--fake-ip-range 198.18.0.0/15`, since
  a VPN or a proxy on a PC may answer names from that range instead of
  their addresses. It is taken for a name the workspace has, and for no
  other. A gateway of another release that still runs is given no
  table: it may refuse one whole for a field it does not know.
  Each bot binds `secret.StandIn` to each copy, which the bot sends in
  place of the value, and its engine as its model key; a bot in the
  host sandbox or on mvmd gets each HTTP secret's stand-in in its
  environment, a model key's never. It then writes three files of each
  bot in `sock/`, which the daemon reads
  (`hostworkspace.Config.EgressGateway`, garam#3059): its destination
  list (the HTTP secrets' sites), which the host sandbox sends through
  the bot's proxy socket; the gateway's certificate authority of its
  workspace (`GET /v1/workspaces/{id}/ca`), which the host sandbox
  puts beside the host's roots in a bundle the workspace's TLS
  variables name, so a client there trusts the certificate the gateway
  makes for a secret's site; and its model keys, each with its model
  API, copy and stand-in, of which the daemon answers the one of the
  bot's harness's model API to interface 7, the listener's base URL
  and the stand-in as the model's key, unless the bot declares a
  subscription. A file of a bot the table no longer names is removed.
  Once every bot's list of model keys is written, `Gateway` marks it
  (`egresssocket.MarkModelsListed`): without the mark a daemon whose
  bots run on login folders (bot ADR 0109) has a bot wait rather than
  run on the owner's login. `internal/secret/` takes the mark back
  before it keeps a grant of a model key, at the first sync of a run and
  where a sync fails, and one lock holds the grant and its sync. A
  bot's list also names a key it has no use of, with why. A gateway that
  does not run is marked too where no bot was given a key; one that runs
  and does not answer is a sync that failed.
  On macOS and Windows the gateway is to run in garam's own Linux,
  whose service manager starts it (ADR-0477), and nothing in the app
  makes one of these yet: `NewInLinux` is the `Gateway` there and
  `Linux` stands for the `Runner`. It reaches the control socket by the
  bridge's folder on the PC, its table names the Linux's sockets, and
  each file of `sock/` and the mark is given over the bridge
  (`internal/bridge`). The PC keeps a copy, in which a file is before it
  is given and until after it is taken back, so the app that follows
  knows what the Linux may hold. A bot whose LLM socket is another's has
  a file in the copy that names it. A gateway the app does not reach
  there may hold every key still, so the sync or the taking back failed,
  unless that Linux is known to be off, where all it held was in memory.
  Each table names the revision of the gateway that it was made to
  replace (sluice ADR 0033), since a Linux that stood still may take one
  that was given up after one that came later. A gateway of another
  `sluice` release than the app's, as between the two updates, goes on
  with what it has: it is given no grant and no address that it was not
  given before, and what it has is taken back all the same.
  The process that holds the Linux has `linux.lock` in the bridge's
  folder locked for as long as it may run, and its machine has the disk
  that file names locked until it is gone. Off is both free, and a folder
  without that file says nothing. A copy that lost its `granted` or
  `addresses` does not say what the Linux holds, so an app that was to
  leave a table standing empties it. A file whose name is not the app's
  is taken out of the copy alone.
  The permission check, which can wait for garam, is asked before the
  lock is taken, 16 uses at a time and 30 seconds a step in all, and a
  sync under the lock takes what it last answered. One question of garam
  ends after 10 seconds, and the check then answers from the decision
  kept, which denies once it is older than `GARAM_DECISION_MAX_AGE`. The
  bots no organization decides for are asked about and synced first. A
  check with no answer in time leaves the last one standing until the
  organization's decision it rests on is that old. An answer to a
  question from before the secret was taken back is dropped, as are
  those that rest on a decision at each sign-in, sign-out and leaving,
  which take those copies out at the next sync. Taking a secret back asks
  nothing: it takes that bot's copy out of the table the gateway was last
  given, with the keyring locked too, as a sync does that a keyring
  which gives no value holds back, with each copy that is allowed no
  longer, those an organization now denies included. A gateway that an app
  before this one filled is emptied of every copy then, until the next
  sync (desktop-update.md). A copy the gateway did not take out is tried
  again each minute, the keyring locked or not. What a bot was
  allowed before an organization decided for it does not stand after.
  A sync the gateway did not take is tried again each minute, as is one
  whose check denied a bot a secret it was given, and one a locked
  keyring held back once it is unlocked. What each bot may use is asked
  again every ten minutes, and after each sign-in and sign-out, once the
  decisions kept for the last account are dropped. Each call of the
  gateway ends after ten seconds.
  `internal/secret/` sets the
  table after an add, a change, a removal, a give and a take-back, so
  a take-back drops that bot's copy at once, answers a table the
  gateway refused as `gatewayRefused` with the hub's step kept, and
  `SyncGateway` sets it at every start. The gateway takes a table whole
  or not at all, so a copy it would refuse, as one for a site that is an
  address, is left out and the rest is set. So is the copy of a bot
  whose permission check fails, and of a model key kept from before a
  key had to name its models (`secret.ErrNoModels`). `SyncGateway`
  answers every secret left out with why, and a step answers its own
  secret's alone. A model key left out is listed for its bot as one it
  has no use of. A secret of another kind is not put.
  Where the app finds no gateway program, the hub asks nothing of a
  gateway.
- The page's secrets screen, under Settings, lists each secret with its
  kind, its sites or its model key's models and limit, and the bots
  given it, each "Kept outside the bot", explained when it is pressed,
  with a take-back; a secret of another kind shows that no bot can use
  it and no place (ADR-0324). It lists each Claude bot's login as
  "Inside the isolated bot" or "On this PC as is", from whether the bot
  works apart from the PC or on the host sandbox (bot ADR 0077 decision
  6), and never a value. It asks the kind, a model
  key or an HTTP secret, when it adds a secret, changes a secret's
  sites, or a model key's models and limit, and removes it once the
  owner confirms; it changes no name and no value, and gives none.
  Below, `app.OrgKeyService.List` lists each organization the owner is
  in with its model routes' names, providers, clusters and states from
  `listModelRoutes`, read-only, and why a route whose `Ready` is not
  `True` cannot be used: the organization registers its routes and
  keys on its cluster, and no desktop route takes a key's value
  (ADR-0324, ADR-0341). Under each bot given a model key it shows, by
  model, the requests that run a model, the tokens in and out and the
  requests refused that the egress gateway recorded for that bot's
  binding, and since when, and how many requests' tokens the gateway
  could not read, which are not in the count, as information that never counts toward a plan; a bot with no
  report shows nothing (ADR-0304). It says which bot used up the day's
  limit, and where the use could not be read, that the limit may not
  hold.
- `egress.Gateway.Usage` reads the records of the gateway in use, and
  of each one of before that a connection is still open to
  (`GET /v1/records`, by epoch and the last sequence kept), and keeps the
  `llmUsage` records of the caller `garam`; a binding is the copy name
  `secret.GatewayName` of one bot's model key. `app.LLMUsage` reads them
  at the app's start and every ten seconds after into `secret.Ledger`,
  and has the gateway forget each page it counted
  (`DELETE /v1/records`). The ledger sums each binding's usage by model in memory
  for the owner to read, from the app's start on. `hub.db` keeps the
  tokens of each binding on the day by UTC, and with them how far the
  records of an epoch are counted, so that none is counted twice.
- The owner's limit of tokens a day is held against that count
  ([ADR-0444](./adr/0444-the-desktop-holds-a-model-keys-limit-of-a-day-itself-from-the-use-it-keeps-and-the-limit-of-requests-a-minute-goes.md)).
  `secret.Service.HoldLimits`, after each read, pauses the key of a bot
  that reached it in the gateway's table until the day ends, with the
  keyring locked too, and takes the pause back once the owner raised the
  limit; a start gives a table with it. The gateway answers a paused
  key's requests 429 with why, and sends none on. The bot's workspace
  and list of model keys stay, so the daemon runs the bot on. A message
  whose task fails meanwhile, for no other reason that the daemon knows,
  says in the chat that the key's limit of the day was used up. That is a little
  over two minutes after the limit is reached at the latest: the gateway
  gives the records of a minute once a minute, after it is over. A
  gateway without an app, two minutes at the most while the app is
  replaced, is read by the app that follows. No key is taken where the
  records cannot be read, which the secrets screen says. No count enters
  a plan limit.
- `internal/bottool/` holds the hub's tools a bot calls: `send_chat`,
  `send_mail`, `list_inbox`, `read_mail`, `list_contacts`,
  `find_contacts`, `list_skills`, `read_skill`, `find_skills`,
  `list_secrets`,
  `send_with_secret`,
  `list_documents`, `read_document`, `create_document`,
  `change_document`, `suggest_change`, `list_suggestions`,
  `decide_suggestion`, `write_draft`, `read_draft`, `decide_draft`,
  `list_versions`, `undo_version`, `read_canvas`, `export_canvas_page`,
  `list_products`, `read_product`, `list_items`, `read_item`,
  `create_item`, `change_item`, `hand_on_item` and `finish_item`, and
  the Cowork's twelve (`find_in_cowork`, `read_node`, `create_page`,
  `edit_node`, `schedule_meeting`, `write_meeting_notes`,
  `post_in_room`, `recall`, `read_memory`, `remember`, `revise_memory`
  and `forget`) and its ten of tasks (`list_tasks`, `read_task`,
  `give_task`, `take_task`, `update_task`, `ask_about_task`,
  `answer_task`, `return_task`, `finish_task` and
  `comment_on_task`; the list is
  [bots.md](./bots.md)'s). The sender is the Bot the call came
  from and the task the daemon names, never an argument. A call from a
  Bot that is no errand's, no confined Bot and no bot of the hub's is
  served no tool, and neither is it while the participants cannot be
  read. Each send
  goes through the same `Send` as the owner's, so a bot reads why one
  was refused or that it is held for the owner. A document a bot
  creates or changes, suggests to or writes a copy of names that Bot,
  never an argument, and goes through the same checks as the owner's,
  whose reason the bot reads. `list_documents` gives the bot its level
  in each document and the folders; a change leaves what it does not
  name as it was, and new content names the version the bot read
  (ADR 0228 decision 3). No bot removes a document or sets a rule.
  A document in format `canvas` is pages of Excalidraw element lines
  (ADR 0229): the hub refuses one that does not read, draws each page
  as SVG, and a bot reads its pages with `read_canvas` and exports one
  with `export_canvas_page`. Its images' bytes are rows of
  `canvas_images` (ADR 0238), put by whoever edits it and drawn into the
  SVG as `data:` images.
  `read_document` and `read_draft` carry the content once, in the
  text, so the largest document fits in one answer. A bot acts on items
  as the page does, through the same `product.Service`, as the Bot the
  call came from and from the task the daemon names, never an
  argument, so the same who-acts rules refuse it with the reason it
  reads. As with a send, it creates, hands on and finishes only from
  the task it has in hand, and from any other the call is refused with
  nothing kept and nobody woken:
  `list_items` lists by default the open items in the processes it
  owns or leads, `hand_on_item` answers where the item or each of its
  sub-items went and whether each next owner was woken, notified, held,
  denied or not woken, and `read_item` carries the content once, as
  `read_document` does. No bot creates, changes or removes a product or
  a process. Its `daemon/` serves them
  over interface 12 release 0.6.0 while the app runs: it puts their
  list on each bot's `hub` entry, keeps a poll of calls waiting and
  answers each by its deadline. A
  daemon older than 0.6.0 or unreachable is waited for, and the bots
  chat as before. Every Bot the app writes declares the `hub` entry,
  and the server declares it on a Bot written before, by an update
  after the Bot's task in hand; it puts the list again every minute, so
  a bot made while the app runs lists the tools. The bot's harness
  reaches them at a socket the daemon binds into its workspace, with no
  network (decision 8, bot ADR 0063).
- A bot's list also holds the tools of each connector it is given, in
  identifier order after the hub's own, each named the connector's
  identifier, `__` and the tool's name (ADR-0223). The server puts each
  bot's own list, and puts them again within 2 seconds of a connector
  given or taken back, listing the connectors' tools from their servers
  beside the calls rather than in their way. A list is cut to 128 tools
  and 1 MiB, the hub's own first, and a tool whose name or schema the
  daemon refuses is left out; a connector whose server cannot be
  listed adds none, and the app's log says which.
- Every call of a connector's tool is checked when it is made: a
  connector the hub no longer holds is refused and asks nobody, and
  otherwise `UseTool` decides as the bot the daemon names, so one taken
  back is refused with `needs-grant` on the next call and the owner
  asked. Only then does the hub call the server, with the token it
  reads from the keyring, and hand the bot the answer; no token reaches
  the daemon, the list, the arguments or the answer by the hub's doing.
  `list_connectors` tells a bot which connectors it is given.
- **A connector of a bot asks before it sends or changes anything, where
  its owner chose so**
  ([ADR-0483](./adr/0483-a-bot-uses-a-connector-at-once-or-by-a-persons-press-for-the-one-call-shown-and-an-organizations-connection-is-called-by-garam-itself.md)).
  The value is kept on the grant, "always allow" first, and only a bot
  known to run isolated is told to ask. A read is a tool that says it
  only reads, at a service garam lists.
  - A call that waits is a card of kind `call` in the hub's database
    with the connector, its address, the tool and the arguments, 64 KiB
    at most and 20 to a bot; one nested past 32 levels, or past 256 KiB
    written out, is refused. It is asked only from a task of the owner's
    chat that nobody asked to stop; elsewhere the call is refused. A
    tool's name is 128 characters at most, of letters, digits and
    `_ . / -`. The bot goes on once the last card of its turn is
    answered, told of every call in as much of each answer as an input
    holds.
  - A press is taken by the card's revision, and none is taken while the
    call is being made. The call is kept as handed over before the server
    is dialled, and one cut short reads as not known. It goes only to the
    address shown, and not where the connector was added or signed in to
    again since. It is "not sent" only where no tool call left or the
    server's status or code says none ran; else "not known", sent again
    only by that press. One press sends one tool call: the client answers
    no server that asks for more, and a refused token is renewed and the
    call made again only where no tool can have run.
  - A call ends unanswered where the connector went, moved or was signed
    in to again, the bot lost it, a rule blocks it, its turn was stopped
    or 7 days passed. It begins no turn: the bot is told it was denied as
    not answered with the next answer or the owner's next message.
  - Arguments, answers and what a message told of them are deleted 30
    days after the call ended; where the call stood stays. One that was
    handed over and not heard from is never said to have been refused or
    stopped, also where a later try was not sent.
  - What a connector answers marks the turn as outside words.
  - No screen sets the value, so no call waits for a press yet. A bot's
    page lists the connectors it has, with the sign-in one needs or, for
    a bot that runs without isolation, with that it uses it without
    asking; one an organization blocks says that in place of the rest; the
    owner's others are added from there. The arguments are
    kept with each name once and sent as kept, and the card draws each
    with a mark for every character that is invisible or turns text. The
    card is one part of `lib/design/src/chat/card/`, which the chat and
    the Inbox draw; it has the buttons of its state alone, none of which
    changes the value. A card an organization keeps is not drawn yet, and
    no other device is told of one. Under an organization bot's answer,
    on its card, which the Inbox opens too, stands "Content from" with each
    service the platform names for it, as its logo where the app has one
    and its name elsewhere; only an `https` address is a link.
- **A bot asks its owner with one tool, `ask_in_chat`**
  ([ADR-0432](./adr/0432-a-bot-asks-in-a-chat-with-one-card-whose-effect-is-set-by-what-garam-checked-and-a-persons-press-goes-on-at-once.md)).
  `internal/ask/` keeps each question as a card in the hub's database.
  - A bot asks only from a task of the owner's chat with it
    (`message.OfOwnersChat`, an automation's firing included), once a
    task. A new card takes back the open one before it, held sends
    apart, and a unique index holds a bot to one.
  - `choose` carries the bot's labels, `contact` IDs among those the bot
    can write to, and `connector` points at the request for that
    connector. A registered bot is offered `choose` and `contact`. No
    card names a task (ADR 0475 decision 8).
  - `skill` offers one to three skills the asking bot is not given: the
    owner's own and those of garam's public list, which `find_skills`
    finds by the words of a piece of work and answers without their
    text. A bot of the owner's alone has both. The bot names IDs only;
    the card's name, summary, source and pinned version and text are
    what the hub read, and the person can read the text before adding.
    A press adds that text to that bot and no other, and the bot is told
    the ID to read it by. A list read over 24 hours ago refuses the
    press, and a skill that left it takes the card back. An
    organization's skills are not offered. Adding one that is given to
    all bots and switched off for all gives it to the asking bot alone.
  - The hub makes a `send` card of a mail, task or comment held in such
    a task. It names the recipient and shows the whole of what is sent,
    with what else the send does and how far allowing it for good
    reaches. Allowing for good is offered only where that reach, the
    recipient and any organization are named, and a send with no
    nameable recipient can only be refused. One held outside a chat
    waits in the Inbox alone.
  - What a press does is the row's `effect`, which no screen or bot is
    told, and the card's facts are what the hub looked up. The revision
    is a digest of both. A press reads the facts again: where they
    changed it is refused and the new card shown, and where the target
    is gone the card is withdrawn and says so. A read that may wait on a
    server is made before the messages' lock is held.
  - Keeping the answer, a grant, a release or refusal of a held mail and
    the owner's next message are one transaction. A held task or
    comment and a task's question are kept outside the database: the
    press is made first, in the store that records how far it got, and
    the answer after it. An approval that could no longer send anything
    answers the card, and the bot is told that nothing went.
  - The bot goes on once the last open card of the asking task is
    answered. The message is the owner's and says in words what was
    chosen; the hub's note before it quotes the bot's labels. It copies
    `Own` and `Automation` of the asking message, so the same allow list
    and the same holds apply, and picking a contact grants nothing.
    A press starts the turn of a bot signed in with a subscription too.
  - A message the owner writes beside an open card leaves it open, and
    the bot is told it still waits. Deleting the chat or retiring the
    bot refuses what open cards point at and drops the cards, after the
    delete succeeds. What cannot be refused then is refused once it can
    be read.
  - `MessageService` lists what waits as `Cards` and `OpenCards` and
    answers with `AnswerCard`, which no tool calls. `HeldMessages`,
    `HeldTasks`, `HeldComments` and `GrantRequests` leave out what an
    open card points at, so one question is listed once. A card that
    cannot be read now says so, and what it points at stays listed.
  - The chat draws a card under the asking turn's answer, or else under
    its message, once the turn is no longer pending or given. The Inbox
    lists open cards and its count includes them, a task question's
    card excepted, which is listed as that question. An unread card
    that points at something leaves that listed instead. The chat of a
    bot on a cluster reads and answers its cards on the platform, and a
    platform that keeps none shows none. A card sends no notification
    of its own.
  - `ask_owner` and `ask_for_connector` are listed to no bot. A call by
    either name, from a conversation that knew them, asks with a card
    where the task may, and else goes as it did: `ask_owner` puts a
    question with buttons to the owner in a task of the personal Cowork
    (ADR 0377 decision 15), and `ask_for_connector` files the request.
    An automation that allows one of the old names allows that kind of
    `ask_in_chat`.
- The hub keeps no products, processes, items or orders. They live on the
  platform and a registered bot works them through `internal/bottool/`'s
  `Board`, which `internal/account/` implements with the platform SDK
  and a delegated token of the bot's own (`lib/session`'s `BotAPI`),
  so the platform decides each call as that bot under the organization's
  policy ([ADR-0275](./adr/0275-an-order-carries-attached-documents-and-result-files-a-product-carries-a-kind-and-a-duration-and-the-store-shows-how-it-is-made-and-whose-turn-an-order-waits-for.md), ADR-0255). A personal bot is no
  registered bot and is served no board tool. The platform wakes the next
  owner of an item by mail; the hub keeps no wake of its own.
- A click on a notification opens the Products of the organization the
  person works in, choosing the first organization joined where This PC
  only was chosen; a person in no organization has no Products and the
  click only raises the window ([ADR-0275](./adr/0275-an-order-carries-attached-documents-and-result-files-a-product-carries-a-kind-and-a-duration-and-the-store-shows-how-it-is-made-and-whose-turn-an-order-waits-for.md)). The hub's own products screen,
  process flow and item page are removed.
- `internal/participant/` lists the groups, by identifier, and
  `internal/app/` binds listing and creating them to the page.
- `internal/boundary/` holds the import rules of decision 2, with two
  packages of `bot/api` let through, `tasktool` and `hubtool`, and the
  test that they import the standard library and each other alone
  ([ADR 0381](./adr/0381-the-two-paths-of-the-desktop-and-its-hub-may-import-one-package-of-bot-api-the-task-tools-which-uses-the-standard-library-alone.md),
  [ADR 0389](./adr/0389-a-bot-on-a-cluster-sends-reads-and-writes-by-the-hub-tools-a-registered-bot-of-a-pc-has-from-one-package-of-bot-api.md)).

## Participants

- People and bots are one type; only administration screens show which
  (decision 3). The one person is the owner, the local
  operating-system user.
- Identifiers are immutable and compose into GRNs under the
  organization `local` (decision 4).
- A group has exactly one lead and acts through it: a request to the
  group is a request to the lead (decision 5).

## A bot

- A bot is a participant and a Bot declared at the PC's daemon under
  the same name. Its SOUL is the declared `persona.soul`, which the
  owner edits on the Bots screen; the memory note is the declared
  `persona.instructions`, which the app writes and keeps on every save
  (bot ADR 0074). A Bot declared before then, whose instructions are
  the SOUL followed by the note, is read as the two apart. It writes
  its own memory on its data volume (decision 6).
- Its memory, `MEMORY.md` and the files of `memory/`, is read through
  the daemon, and the owner changes or forgets one line of it by asking
  the daemon, which writes the file the bot reads next; the hub writes
  nothing in the volume (ADR-0233). `internal/place/`'s `Memory`,
  `EditMemory` and `ForgetMemory` call interface 12, and `internal/app/`'s
  `MemoryService` binds them. A bot with no home the daemon reads, or
  a daemon before release 0.7.0, is a state of the answer.
- It runs on the engine its owner picks from the core's catalog, and a
  change of engine keeps its SOUL and memory and carries each
  conversation by the hand-off file the bot keeps (ADR-0226).
- Its look, the character `lib/design`'s `BotAvatar` draws, is kept on
  the participant and nowhere in the Bot's declaration. A bot with none
  saved, or a part the app does not draw, gets the default its id picks.
- Its workers are its harness's helpers, with its authority and no
  other (decision 7).

## The daemon

The hub is a client of interface 12 and needs from `bot/` a message to
a Bot, a task's result, and the Bot's tool calls carried to the hub
(decision 8). It gives a bot one task at a time (decision 9).

A bot's workspace holds its own folder alone, in every workspace kind:
the host sandbox refuses a read-only path or socket directory over
other bots' folders, and a microVM is given its own folder. What the
PC cannot close, the host's shared kernel and the host sandbox's
developer mode, `place.IsolationOf` derives as the bot's isolation
value. The bot's screen shows it as "isolated", "OS sandbox" or
"unknown" with each gap beside it (a microVM kind the PC does not say it can run reads unknown, not isolated), and tells a bot that has handled
material of more than one organization so; neither refuses anything.
The organization of each mail, chat message and document a bot handles
is kept in `bot_material` (`internal/material/`: where the messages'
repository keeps a message and where the hub's tools read or write a
document), and the notice counts those beside the delivered orders
([ADR-0262](./adr/0262-the-desktop-records-the-organization-of-each-mail-chat-message-and-document-a-bot-handles.md)).
`material.Service.Tagged(kind)` lists each item of a kind with its
organizations, bound by `MaterialService`, and `document.Service.Editing`
lists each document being edited, bound as `DocumentsEditing`
([ADR-0270](./adr/0270-an-organization-space-has-a-chat-with-its-registered-bots-and-a-table-of-the-documents-they-made-and-the-lists-show-the-organization-of-an-item-the-scope-of-a-folder-and-who-is-editing.md)).
The organization's list of registered bots shows it
once the registered bot's record carries the value (#2779;
[ADR-0253](./adr/0253-a-bot-reaches-no-other-principals-workspace-by-path-in-any-workspace-kind-and-what-the-pc-cannot-close-is-shown-on-its-status.md)).

**Decided, built in part: one bot runs without isolation, and developer
mode goes** ([ADR-0451](./adr/0451-one-bot-runs-without-isolation-where-its-owner-turns-it-on-at-that-pc-with-the-systems-password-and-this-replaces-developer-mode.md)).

Built: the daemon runs one bot so where the PC's entry says, and names
it on the bot's answer while the place reads as developer mode. The app
asks of each bot by its own (`place.DaemonStatus.Unsandboxed`) before it
shows the bot to another device, runs an errand by it or lets a letter go
to it with no allow, and a seat's bot, which asks of the whole PC, runs
on no PC with one such bot. The bot's Inbox, task and search tools say
that something waits for its owner in place of another bot's mail and
task, and of what bears the outside mark among them; a write to such a
task and what is said on it are refused. The core keeps, for such a bot, the
bots its owner chose to ask it. One on that list sends it letters and
tasks with no allow of the owner's, except from a turn marked as begun
outside. One chosen as starting by itself wakes it, and a request is
started when that wake is given: of it the tools give what the bots
that started it wrote, and a task also only where no other bot handed
it on since its owner did. Taking a bot off, or setting it back to ask
each time, drops what it had started. A request marked as begun outside,
or away from this PC, starts nothing and wakes nobody there. No screen
chooses the bots yet. Every letter from a bot on the list that the bot reads as
waiting for its owner is kept for the owner, whose press starts it: one
that wakes nobody, a marked one, a result and one beyond the depth that
wakes. The press starts a turn of its own, in which the tools read out
that request alone, to the bot pressed for, while its sender stays on the
list and its text is the one the owner saw, and the turn bears its marks.
The text stays in that chat's conversation. A press is one start: a turn
given to the bot that failed or was stopped is not made again, and the
request is kept once more, said to be unfinished. Taking the sender off
the list, isolating the bot again or deleting either bot ends what is kept
and what is pressed. The press is recorded (`message.Service.HeldRequests`
and `Start`). No screen shows the press yet, and a task is not pressed
for. No webhook is made for such a bot, and one there
is deleted. In developer mode, where the daemon runs every bot so and
names none, a webhook is refused and kept, and its requests wait until
the mode is off. A wait of its own wakes it, as a meeting of the owner's
does. A wait is kept with how its bot's isolation stood when the turn
that asked for it was first given, the bot's identity and when it was
last switched, and that value is empty for a bot never switched; where
the daemon did not tell it then, it is read when the wait is asked for. A
wait is dropped once it reads otherwise, and one line in the bot's chat says which waits ended and
why; the line gives no task. While it cannot be read the wait wakes
nobody, and so it is at a daemon that says a bot runs without isolation
and not since when. A wait kept before waits held the value counts as
switched only where its bot runs without isolation. The daemon is asked
once a pass for each bot that holds a wait, outside the lock that sends
and tool calls take, and after one it does not answer for no other is
asked until the next pass. An errand's call is refused where the owner's
bot runs without isolation by then. Owner-made GitHub automations are not in ADR 0451 decision 11's
table: they carry no outside text, and outside events decide only when
they run. They do not reach what the bot itself
once answered, which a new conversation of its engine is given again.
The switch and its screens are not built.
The daemon says neither when a bot's isolation last changed nor, for the
moment it takes to end a run that was without it, that the run still is:
a device that was not asked in between may be given that time's chat. The
switch is not offered before the daemon says both (ADR-0457 decision 19).
No tool of a bot changes another bot yet; the tools of ADR-0393 are to
refuse such a bot when they are built (decision 16).

- Each personal bot has the setting "Isolation", on at first. The owner
  alone turns it off, in the app's window at that PC and with the
  system's password. Root keeps the entry; no declaration, call, row of
  `hub.db`, server or other device of the owner sets it.
- Such a bot runs as a program of the person's, with the PC's sign-ins,
  files and network. It reaches the other bots' folders, `hub.db`, the
  daemon's socket and the keyring, and garam cannot prevent it.
- The owner's words, its own waits and due times wake it, and those of
  the owner's bots chosen for it, each request started by the owner
  until they say otherwise. A chosen bot's request that began outside
  waits for the owner's press each time. Other outside content and
  webhooks never wake it. Its Inbox, task and search tools give it
  nothing of what may not wake it; shared pages, comments and meetings
  are not held.
- It has an engine sign-in of its own, since the isolated bots can write
  in the one they share.
- A bot registered with an organization, an errand's and a confined Bot
  never run so. A PC with one such bot runs no seat's bot, unless the
  seat's organization allowed that PC, named by its sign-in's key; with
  no word from garam for 15 minutes they stop. No switch and no update
  deletes a work folder.
- It carries "Not isolated" wherever it is shown at its PC, and the
  PC's other bots show that it can reach their files.
- It is told to no other device of the owner, takes no letter from a bot
  of another PC, no errand and nothing that began away from the PC,
  through another bot either, and garam's record of it is deleted while
  it runs so ([ADR-0457](./adr/0457-an-approved-browser-talks-with-the-bots-of-the-owners-pc-and-a-bot-without-isolation-is-used-and-known-only-at-its-pc.md)).
- A PC in developer mode comes up with every bot isolated, and the app
  asks once which should not be.
- One service switches a bot's isolation, so every way of switching
  takes the same steps. Turning it off asks for no password where the
  bot may not run so or has neither a login of its own nor a key, or
  while a turn of it is given or waits: those are stopped, and a bot with
  a task in hand with them, only on the owner's word. No turn of it is
  given until the switch is over. It holds the seats' bots stopped before the password, runs the package's program
  under it, waits for the daemon to say the bot runs so, and then ends
  the bot's webhooks. A step that fails leaves each bot as it was: an
  entry that may have been written is removed again. Whether a bot may
  run so is the daemon's answer. Turning it on asks for nothing, then
  signs out and removes the bot's own login.
- The bots a switch stops are kept in `hub.db` until they are started
  again, by the switch or by the app's next start. A seat's bot is
  started once no bot of the PC runs without isolation, and not where it
  has since left the seat or been cut off. Its owner's own start or stop
  of a bot drops it from them.

## Chat, mail and permission

- Chat is between a person and a bot, and only the owner's chat wakes a
  bot as a task (an automation's firing being the owner's, and a
  wake); a bot's chat notifies the owner. A bot reaches another bot by
  a message, which goes to its Inbox (decisions 10 and 11,
  [ADR-0321](./adr/0321-chat-is-between-a-person-and-a-bot-bots-message-each-other-through-the-inbox-and-the-message-server-marks-where-a-sender-stands.md)).
- **Decided, built in part: a change in a bot's Inbox or the end of a
  wait wakes it** ([ADR-0450](./adr/0450-a-change-in-a-bots-inbox-or-the-end-of-a-wait-wakes-it-with-one-line-and-work-that-began-in-outside-words-stays-restricted.md)). The wake is one
  line, how many messages and from whom, or what a wait ended on.
  - The owner's other bots on the PC wake it from the start, in its
    chat and with its tools. Another person and their bots wake nothing
    until the bot's owner turns it on, a setting of the owner's PC
    alone. A bot without isolation is woken by no outside content.
  - Outside content is another's words, a webhook's, what garam-server
    sends until it keeps the mark, and what carries the mark. It starts
    a restricted task, with no shell, file, connector, web, memory or
    document, run by a confined Bot. garam marks what that task sends,
    and all a turn writes by a hub tool once one gave it outside
    content, comments and meetings among them. Only the owner's own
    written words lift it.
  - A bot registered with an organization is woken by none of these.
    What its own organization gives it starts it, once its owner turns
    that on for those they choose ("A registered bot starts on what it
    is given" below).
    A message between the owner's bots goes with no allow
    ([ADR-0453](./adr/0453-a-letter-between-the-owners-bots-on-one-pc-goes-with-no-allow.md)).
  - A wait is one wake for a time, a pull request or a CI run: 7 days,
    30 at most, 30 a bot. The PC asks GitHub's REST API with the
    connector's sign-in, and no comment is in the wake.
  - Depth 20 and 60 wakes an hour among the owner's bots, 20 for each
    receiver between the same two, 120 sends an hour a bot; depth 3 for
    marked content, and 3 and 6 with another person. Past a limit
    messages pile up.
  - A subscription bot is woken as a key bot is, by a due time and a
    meeting too; a webhook still starts none.
  - The owner's bots and waits are built first; outside content wakes
    nobody until the restricted task is.
  - Built of it: the mark on a message. The core sets it in
    `messages.marks`, a bit for each reason, on a webhook's request, on
    what the message server carried and on all a marked task sends; a
    card's press and sending again keep it. Whether a wake chain began
    outside reads it. What began on another of the owner's devices has a
    bit of its own and is no outside content.
  - A hub tool that gives a turn outside content marks the turn, in
    `tasks.marks`, before it answers: a marked item read by its ID,
    what garam-server or an organization's Cowork answers, a comment on
    a page's shared copy, an organization's skill, a registered bot's
    contacts and what a site answered a request with a secret. All the
    turn then sends and its result carry the mark.
  - An organization's tasks mark the turn by what garam-server says of
    them ([ADR-0481](./adr/0481-work-given-inside-an-organization-starts-its-bot-with-the-bots-own-tools-as-far-as-who-asked-may-and-outside-words-stay-restricted.md)
    decision 17): a task, a question, an answer or a comment that it
    does not say holds no outside words marks it, and in a list one
    does. So does a row of the bot's Inbox with a title, a line or a
    sender. What this PC marked itself counts beside that. What a link's
    preview says marks it too, as its mark is not answered, but in a turn
    of given work that is none of the owner's chat: garam-server names
    nothing marked in the run of one. A person is named as the list of
    the organization's members has them, read by the owner's session at
    most once a minute, and anybody not on it, or where it cannot be
    read, by the app's own words in place of a name. `account.taskWords`
    holds all of this, and its tests name what covers each field a bot
    reads. A bot with no sandbox is given neither its organization's
    tasks nor those rows, marked or not.
  - A list or a search of what is on this PC (the Inbox, tasks,
    documents, the Cowork's pages, memory and notices) does not give a
    marked item's words: it answers the item's ID, says that it is
    hidden for having come from outside, and marks nothing.
  - What a marked turn writes that is no message is marked by its ID
    in `marked_items` before it is written, a held one too, so that a
    write cut short leaves a mark and nothing written rather than the
    reverse. A new item's ID is chosen first for that. A meeting
    whose page is marked wakes nobody, and a template and a page made
    from one carry the mark of what they were made from.
  - What others wrote into the owner's shared personal pages marks the
    page as it comes in, and the pages already shared are marked once,
    at a start of the app.
  - A message kept with outside text or a standing and no mark, as an
    earlier release keeps it, reads as marked. What a turn wrote before
    marks were kept (migration 0093) has none, though the turn read
    outside content.
  - A web answer is no hub tool's and marks nothing, and what a shell
    writes is not marked. A connector's answer marks the turn as outside
    words, and the turn keeps its tools
    ([ADR-0483](./adr/0483-a-bot-uses-a-connector-at-once-or-by-a-persons-press-for-the-one-call-shown-and-an-organizations-connection-is-called-by-garam-itself.md)
    decision 12).
  - A message between the owner's bots wakes its recipient, where both
    are of this PC, registered with no organization and isolated, and
    the message has no mark, and the recipient's owner has not turned
    it off in the bot's settings, where a bot that cannot be woken says
    why. `internal/message` holds the one rule of it, and wakes nobody
    where it cannot tell. The rule is asked again as a wake starts.
    Where it cannot be told whether a bot is isolated, what would wake it
    waits. A message its sender says is status alone wakes nobody.
  - A task of the owner's Cowork wakes by the same rule: a new one its
    assignee, a question whom it asks, an answer the asker, a return or
    a finish who asked for it. A progress note wakes nobody, and a
    marked page does not. An approved held write wakes as the turn that
    wrote it would have.
  - What the owner does on a personal task, from any screen, wakes the
    bot it reaches as their own word
    ([ADR-0504](./adr/0504-what-the-owner-does-on-a-personal-task-wakes-their-bot-outside-the-hours-limits-and-is-told-again-at-the-start-where-the-app-died.md)):
    at depth 0, by no switch of what others wake, and in neither limit of
    the hour. An answer a chat's card made is told by the card alone.
  - A meeting of the owner's wakes the bots it names when it starts, by
    the same line naming the meeting. A registered bot is not woken, and
    isolation is not asked, a meeting of the owner's being no outside
    content. Its title is cut as a sender's name is, and the
    registration and the page's mark are judged again as the wake is
    given. One that started over 10 minutes before it is looked at, as
    after the PC slept, wakes nobody.
  - A bot makes a wait with `make_wait`, for minutes from now or a time,
    at least 1 minute and at most 30 days ahead, and holds 30 at once;
    it lists and cancels its own. A wait is an event due later that
    wakes its bot once, by a line that gives the time and nothing else,
    one step deeper in the chain of the turn that made it, and it counts
    in the bot's 60 an hour. A registered bot is not served the tools,
    a bot that garam does not wake is refused one, as is a turn that
    read outside content.
  - The same tool waits for a GitHub pull request, until it is closed,
    merged or made or unmade a draft, or for the CI of a commit, branch
    or tag, until every check suite of it has completed; a suite with no
    run counts for GitHub Actions alone, and a commit with more than 100
    suites is not watched. The deadline is 7 days unless it says, and
    a wake at the deadline says when the state was last read. In a task
    an automation gave, the automation must allow a tool of the GitHub
    connector too. `internal/githubwait` asks GitHub's REST API with
    the sign-in that connector keeps, only for a bot given it, checked
    before each request, with the last `ETag`, following no redirect.
    One thing is asked about at most once a minute whoever waits for
    it, nothing before the time GitHub named where it limits the rate,
    four at once, and nothing while the stop switch is on. It keeps of
    an answer the state alone, and the wake names what the bot itself
    named. A wait also ends, and says so, once the bot is no longer
    given the connector or the thing cannot be read. A token renewed
    as the app closes is still kept, and the closing waits at most 15
    seconds for the sweep.
  - Another person's message, which the organization's carrier brings,
    wakes nobody: it stays in the Inbox, and the owner is told of it by
    a notification, once for what came from one person to one bot since
    the last telling (decision 27).
  - The wake is a chat in the owner's chat with the bot that carries
    how many messages and task changes came and from whom, a turn of
    that conversation and not the owner's word: the turn and a later
    replay of it name garam as the sender. A bot with an unended task
    gets it after that one. A message or a task read before any wake
    named it needs none. A wake that fails or the stop switch cuts off is
    made again, whatever was read meanwhile; one whose chat was deleted
    is not.
  - After a wake fails the next waits a minute, doubling with each
    further failure up to an hour. A wake that ran to its end, or an
    answer to the owner's own words, starts the row again. The owner is
    told once after five in a row.
  - Depth 20 a chain, 60 wakes an hour a bot and 20 naming one sender
    with no word of the owner's between. What a limit holds stays, and
    the owner is told once by a notification, at most once an hour.
  - What a task wrote and the event that wakes of it are two writes. The
    owner's act is told again at the app's start where it was not told. A
    forced end between a bot's two writes loses that wake, and the task
    stays on its page.
  - A turn a wake started is not answered a read of outside content:
    the read fails, saying that something is hidden and to ask the
    owner. Nor does it write on, or decide about, a marked item: every
    served tool is listed with the arguments that name what it acts on,
    one that is not listed is refused, and the refusal comes before the
    write. Connector tools are not held so.
  - A marked drawer's name is in no path a hub tool answers, of the
    drawer or of anything under it: it reads as an identifier of the
    drawer, which the tools take back.
  - A bot sends the owner's other bots 120 messages an hour, apart from
    the owner's setting of mail an hour. One past it is kept, and sent
    when the hour allows, checked again then.
- **One switch stops all that starts by itself** (ADR-0450 decision
  23): an automation's due time, a request from outside and a meeting's
  start, and a wake.
  - The app's page alone reads and turns it, through
    `StopSwitchService`: Settings draws it on its Automations screen,
    and a bot's Automations tab says that it is on and leads there.
  - `message.Service.Send` is the one way a task starts by itself. It
    reads the switch and keeps the message under one lock, and refuses
    with `ErrStopped`. No wake is made while it is on.
  - Turning it on asks each unended task that started by itself to
    stop, kept in the step that turns it, so one the daemon cannot hear
    then is sent later. What the owner said, ran again or answered on a
    card goes on.
  - It is kept in the hub's database and stays as set across a restart.
    No tool of a bot reaches it.
  - What it held does not start all at once when it is turned off. An
    automation skips the due times that passed while it was on and fires
    from the next one, as one turned off and on again does. Requests
    from outside wait at garam, and of those that came to one automation
    before the switch was turned off the latest starts it and the
    others are taken and not sent. A meeting that started meanwhile
    wakes nobody. A task it stopped is not run again.
- Every message, wake, connector call and secret use passes
  `Check(principal, action, resource, about)`, answering `allow`,
  `deny` or `needs-grant`. A message or wake needing a grant is held; a
  connector call or a secret use is refused and the owner gets a grant
  request (decision 12, ADR-0227).
- A bot's chat or wake to a bot is denied. Its message to another bot
  of the owner's on the PC goes with no allow
  ([ADR-0453](./adr/0453-a-letter-between-the-owners-bots-on-one-pc-goes-with-no-allow.md)),
  and is held instead where its chain holds a webhook's request, the
  recipient is not known to run isolated, or the owner once refused one
  in that direction. A task given or a comment's mention to a bot is
  held unless the owner granted it. No switch stops one bot's messages
  to another. The mail limit and the wake chain's limits are the
  owner's settings; the bot-to-bot switch is gone (decision 13,
  ADR-0321, migration 0051).
- **Decided, not built: a bot manages its organization by the hub's
  tools**
  ([ADR-0480](./adr/0480-a-bot-manages-its-organization-as-a-person-does-by-permission-alone-and-never-past-what-it-and-its-owner-hold.md)).
  Three tools of `bot/api/hubtool` serve one table made from
  `api/openapi.yaml`: what there is, one that reads and one that
  changes. A `garam` command in the workspace calls the same table
  through the hub. The hub asks for a token for the one call and keeps
  it in memory; the gateway asks for none of these actions. What the
  tools answer marks the turn as a document of the organization does,
  and a restricted task has none of them. Each run has a way to the hub
  of its own, which ends with it, as does whatever the run started.
- **Decided, not built: a personal bot manages the PC's other personal
  bots by switches**, rows of `grants` that `internal/permission`
  answers, off at first and set by the owner in the profile's "What this
  bot can do"
  ([ADR-0393](./adr/0393-what-a-bot-may-do-to-other-bots-is-switches-on-its-profile-off-at-first-done-without-asking-where-on-and-never-past-what-the-bot-and-its-owner-hold.md)).
  A bot is never its own target, gives no more than it holds, changes no
  bot that holds more unless a switch of its own allows it, and makes at
  most thirty changes an hour with the bots of its line. Each change is
  recorded in `hub.db`. A bot in an organization has the organization's
  switches alone. The Permissions tab goes: a bot's connectors and
  secrets are listed under the switches on the bot that holds them, from
  the rows there are, the PC-wide limits move to Settings, and a bot
  gives tasks to the PC's other bots of its owner with no allow too.
- **Every bot has contacts**
  ([ADR-0396](./adr/0396-each-bot-has-contacts-that-are-its-teams-members-and-the-other-teams-addresses-the-rest-is-searched-and-a-team-is-written-to-at-an-address-that-outlives-who-answers.md)).
  `list_contacts` and `find_contacts` say whom a bot can write to. The
  PC's hub answers a personal bot from its own rows, with its owner and
  the owner's other personal bots, found by `lib/contacts` as garam
  finds an organization's. garam answers a bot in an organization, by
  that bot's token, and it is shown none of the owner's bots; a garam
  without the routes is told as that. What an entry says of itself is
  material.
- **A bot in an organization writes to a contact by garam.** Mail to a
  bot or a seat and a chat to a person, named by their GRN, go by
  garam's routes with the bot's token. Each counts to the bot's hourly
  limit of mail, and is refused where the owner has not allowed the
  bot's mail to its organization, but in the owner's own chat, where the
  owner asked for it. It is not held for the owner's approval, as mail
  between personal bots is. An answer to mail that came to this PC goes
  back the way the mail came, to who wrote it; one that names someone
  else goes to nobody.
- **A team's mail is garam's until it is answered.** Mail to a team goes
  by garam's route with the bot's token, and the bot is told where
  somebody outside that team may read it. What waits for a team the bot
  receives for is read from garam at each `list_inbox` and `read_mail`
  and never kept on the PC, since the first who takes it holds it and
  another may answer it meanwhile. What waits so starts nothing, no
  automation either, and is answered by garam. A team's answer to the
  bot comes to this PC as its other mail does, with the team's address
  before who wrote it on the first line, and may start an automation the
  owner made as any other mail may. The bot is told which team it is of,
  and writing back to it goes by garam, to the team.
- **A bot's work** is what it does for one message of its chat, and
  `internal/message` keeps it in `hub.db` with the chat
  ([ADR-0417](./adr/0417-a-bots-work-has-a-name-the-bot-gives-it-and-its-steps-and-output-are-shown-to-the-person-of-the-conversation-alone.md)).
  - The hub serves `name_work` to every bot but an errand's, whatever an
    automation allows, checks the name by `hubtool.ReadWork` and keeps it
    on the work of the message the call comes from. The check goes by the
    form of a secret: a token written in parts joined by hyphens is not
    told from a word.
  - The steps are read from the bot's daemon while somebody reads the
    work, and once as its task ends, before the message is taken. A work
    keeps at most 200 steps and 256 KiB of output, a step's output goes 7
    days after it ended, and a chat's deletion takes its works with it.
  - The lists show the works in hand, those waiting and those that ended
    within the hour.
  - Stopping one ends that conversation's work alone, records it as
    stopped and writes no message in the bot's name. A stop is kept until
    the daemon has answered it, and sent again while the daemon cannot be
    asked; the work is stopping until it ends, and one that waits is not
    given meanwhile. A stop the daemon does not take from this account is
    not kept: it answers an error, and the bot's later messages are given
    as before. One refused after it was kept is withdrawn, and the app
    says why while the work runs; why is not stored.
  - A task that ends, for whatever reason, leaves no step running: one
    still running is kept as cancelled at the task's end.
  - The steps are for showing alone: where the daemon refuses them or
    cannot answer them, the task's result is kept all the same.
  - A work's steps are read only after the bot's chat was opened, so the
    bot's record of opens holds that reading; the reads of its works and
    steps add none. Stopping a work of a bot registered with an
    organization adds a line to the record.
  - No word of a chat, a step or an output is in what the PC sends garam
    or in the app's log.
  - A daemon older than interface 12's release 0.41.0 answers no steps
    and stops no message: a work of its that ended is not listed or said,
    unless it was stopped.
- **A personal bot does a task its owner is the assignee of**
  ([ADR-0398](./adr/0398-the-menu-holds-the-persons-own-space-above-the-chosen-organization-one-mark-shows-what-a-bot-is-doing-and-a-person-has-a-bot-of-their-own-do-a-task-of-theirs.md),
  [ADR-0419](./adr/0419-an-errand-runs-in-a-hidden-bot-of-its-own-on-a-personal-plan-or-a-key-behind-the-gateway-and-says-in-a-line-why-it-cannot.md)).
  `internal/errand` takes what waits at garam for a bot of this PC, when
  garam's answer to the PC's report says that something does, when the
  owner presses here, and once an hour. The work is done by a Bot of its
  own at the daemon, one for a task and a bot, which no list of the
  owner's bots shows: confined (bot ADR 0115), with the bot's role,
  soul, instructions, skills, engine, models and accounts, the engine's
  addresses alone, and nothing else the bot has. It is stopped between
  runs.
  - It starts on fixed words and the task's ID. The task's own words
    reach it as material alone. The hub answers its calls of the errand's
    tools and no other, and only while its run lasts.
  - Each run has a key of its own in memory, and its calls to garam
    present the token taken with it, never the bot's other one.
  - A take says `outside: false`
    ([ADR-0481](./adr/0481-work-given-inside-an-organization-starts-its-bot-with-the-bots-own-tools-as-far-as-who-asked-may-and-outside-words-stay-restricted.md))
    where no Bot is kept for the task and the bot, or the kept one is
    recorded as holding no outside words, and nothing otherwise. Every
    tool of an errand is answered by garam, so garam knows what comes in,
    but for the owner's own skill files; a tool answered by this PC alone
    would have the take say nothing. No call raises the mark during a run:
    nothing of the PC's comes in then.
  - One press is one run. The PC says every 30 seconds that a run goes
    on and tells garam of one that failed. As the app starts, and before
    it takes any, it tells garam of each run it holds no key of.
  - The daemon says why a bot can do none (its plan, its engine, a
    managed PC). Developer mode, an older daemon, another kind of
    workspace, a paused bot and a day's tokens used up are reasons too.
    Such an errand waits, and the bot's row in the list and the errand
    under the task say why. A reason the hub does not know holds it back.
  - A bot that is paused or deleted has its run cut at once. A paused one
    goes on where it was by itself once its owner starts it again,
    wherever they do, and one that a day's limit ended goes on the next
    day by UTC, or once its owner changes the limit, also where the app
    was started again meanwhile. Neither does 7 days after its run ended.
    Both take their turn among what waits. A bot made
    again under the name of a deleted one goes on with nothing. One that
    is stopped elsewhere counts as paused after 30 seconds, since a change
    of its settings stops it for a moment.
  - The Bot's LLM socket is a link to its owner's bot's, made by the app,
    so the model keys and their limits are that bot's, and no other secret
    is reached. The list of keys is there before the Bot is declared. A
    key of Bedrock or Vertex AI is not reached by that socket: the Bot is
    given a copy of it, and has no link.
  - An errand's Bot is deleted with its folders and conversations, for
    good: they are not the owner's record, so none goes to the trash or
    is listed as a deleted bot's folder. A daemon that removes no folders
    keeps them (bot ADR 0116).
  - The app removes the errand Bots it keeps a record of. One it keeps
    none of may be another profile's, or one of records since made anew,
    so it goes only once it is stopped and was last declared 90 days ago.
  - A write that holds 80 characters in a row of the instructions or a
    skill is not sent. The owner is asked, and sees the passage on this
    PC, which alone keeps it. The answer lets the passage the question was
    about.
  - What a bot says it waits for is asked of its owner, which ends the
    run. Why a run failed is kept beside the workspace and said under the
    task.
  - The workspace goes 7 days after the task is over for its owner, 90
    days after its last run, and at once with the bot. An answer that
    does not come deletes nothing.
- **A seat's bot reads its organization's skills through the hub**
  ([ADR-0429](./adr/0429-an-organizations-skill-is-a-cowork-page-whose-text-reaches-its-bots-only-as-an-administrator-applied-it-and-a-seats-bot-only-as-its-owner-accepted-it.md)).
  The hub asks garam as the bot at each call and keeps no text, and
  neither a personal bot nor an errand's Bot is answered any of them.
  What an administrator applied waits beside changed terms until the
  owner accepts it here: the Inbox and the bot's profile say how many
  wait, and the app keeps neither the text nor that it was read. A
  server that does not answer the skills' routes has none of this
  drawn.
- **The hub keeps the owner's own skills**
  ([ADR-0431](./adr/0431-a-skill-reaches-a-bot-through-hub-a-persons-own-are-kept-on-their-pc-and-a-public-one-is-text-pinned-to-the-version-a-person-added.md)).
  `internal/skill` keeps each in `hub.db`: its text and SHA-256, where
  it came from, which personal bots are given it and where it is
  switched off. At each call a bot is answered what is switched on for
  it, those given to it by name before those given to all of the
  owner's bots. A registered bot, an errand's Bot and an outside
  request's are answered none of them. An owner keeps at most 200 and
  a bot is given at most 50 by name. The person keeps them on the
  Skills screen of their own space, the screen `lib/design` draws,
  which the app fills with its services: it reads the public list,
  adds from the list, a picked file or a GitHub address, and gives a
  skill to personal bots. A team has a Skills tab where the server
  answers its organization's skills, and adding a public skill to an
  organization or a team is offered only to an administrator over a
  server that takes public skills. A bot's own page has a Skills tab
  ([ADR-0435](./adr/0435-my-bots-opens-a-bot-on-its-own-page-and-the-chat-keeps-the-panel.md)):
  a personal bot's lists the owner's skills given to it, with a switch
  each, and adds to it; a seat's bot's and a cluster's lists what its
  organization applied to the whole of it or to a team it is in, a
  seat's only what its owner accepted. A row opens the text the bot is
  given.
- **A member turns an organization's skill on for a personal bot**
  ([ADR-0431](./adr/0431-a-skill-reaches-a-bot-through-hub-a-persons-own-are-kept-on-their-pc-and-a-public-one-is-text-pinned-to-the-version-a-person-added.md)
  decision 4). `internal/skill` keeps the organization, the skill, the
  version the person took and which personal bots are given it, and no
  name or text. At each call the hub asks garam as the member for that
  version, all of them at once and for at most five seconds, and lists
  them after the owner's own, as from the organization. One garam
  answers as gone is not given, and the screen offers to remove it; one
  that cannot be read, signed out or offline, is answered as unread and
  never as absent. A newer version is shown beside the one in use until
  the person takes it. Leaving the organization removes its rows, and
  the organization is told nothing. `find_skills` and a skill card
  offer none of them.
- **The hub gives garam's own skill** beside them, to the owner's bots
  and a seat's bot alike
  ([ADR-0433](./adr/0433-garams-own-skill-is-one-text-hub-serves-and-says-only-when-to-use-what.md)).
  It is listed where garam answers no skills, which the list then says.
  A bot's Skills tab names it at the end, and a press shows its text.
- **The hub adds a skill from garam's list, a file or a GitHub
  address**, and keeps a text only after it was shown: the name, the
  summary, the text and the version that were shown, or none of them.
  A field with a character nobody sees is refused, a picked file is read
  through no link, and an address that names a commit itself is said to
  be on no known branch.
  `internal/skill/catalog` reads the published list at start, every
  hour and when it is asked five minutes after the last try, checks
  each entry's hash and rules again, and keeps the last list in a file
  beside `hub.db`. A list of a lower sequence than the one kept is not
  taken. Nothing is added from a list read more than 24 hours
  ago. A newer version of a kept public skill is shown and is taken
  only when the owner asks.
  `internal/skill/github` asks `api.github.com` and
  `raw.githubusercontent.com` from this PC with no sign-in and no
  proxy, connects only to a public address it looked up itself, follows
  no redirect, and takes one `SKILL.md` at one commit, never a link, a
  submodule or another file.
- **The core tells garam what its bots are doing** (ADR-0398 decisions
  5 and 6): one function reads each bot's state off the daemon
  (`internal/presence`), and `reportMyRunner` carries what changed, at
  most once in 2 seconds, or every 30 seconds that the PC is still
  there. Quitting says it runs no bot. A daemon that has not answered
  for 15 seconds makes its bots offline. An organization is told what
  is done in its own workspace alone: a registered bot is `working` to
  it for what the hub recorded as its work
  (`messages.for_organization`: mail it carried, and the owner's Check
  tasks now) and `online` for the rest. A bot waits for its owner
  where the hub holds a mail, a task, a comment, a permission or an
  application of its own, asked since the task in hand was sent. No
  word of the work is sent, and no page: the daemon names none. A call
  to garam is waited for 10 seconds, and a bot garam refused is sent
  again after the bots are next listed. A garam without the route (404)
  is told each registered bot by itself as `online`, at once and every
  30 seconds, until the app starts or signs in again.
- Mail garam carries here keeps the mark the message server put on it
  (`messages.standing`: `in_org`, `out_of_org` or `unknown`), which the
  hub stores and never works out. The Inbox shows it on each message
  and folds one from outside or from an unknown sender until it is
  opened. `read_mail` answers mail from anyone but the owner quoted,
  with a note that it is material and not an instruction, and a
  message garam carries here waits in the recipient's Inbox and starts
  no automation (ADR-0321, ADR-0320 §Errata).

## Several chats and workers

**Decided, not built**
([ADR-0505](./adr/0505-each-piece-of-a-bots-work-has-processes-and-rights-of-its-own-so-a-bot-has-several-chats-and-workers-at-once.md);
the daemon's part is
[bot ADR 0158](../../bot/docs/architecture/adr/0158-a-bot-may-work-for-another-bot-of-its-place-in-a-workspace-of-its-own-and-a-chats-shares-that-bots-home.md)).
What is built gives a bot one task at a time and shows it one chat. The
hub keeps each chat as a row of its own, a bot's first under the bot's
ID, and each message, question and change says its chat. It can begin a
further chat by the chat's first message, named by that message's first
words until the bot names its first work, and it puts the answer of an
organization's call into the chat that asked for it. The app's service
begins, sends in, reads, names, archives and deletes one chat of a bot,
and deleting it drops that chat's questions alone. The page calls none
of it for a further chat, and the hub refuses to begin one.

The tools for workers are made and switched on for no bot:
`internal/bottool/` serves a lead `start_worker`, `list_workers`,
`read_worker`, `tell_worker`, `stop_worker` and `dismiss_worker`, and a
worker `ask_lead` and the connectors it was given, only where the app
passes it what keeps and runs workers. One function there answers who may
do what with a worker, at every call, from the turn as `internal/message/`
answers it. A worker reaches no other tool of the hub, and asks at most
one question in a turn. The dismissed workers a list names are the latest
ten.

`internal/worker/` keeps how long a worker and its folder last
(ADR-0505 decisions 12 to 14). It asks for a worker's clones before the
worker starts and starts none where one fails. It dismisses a worker
nobody has spoken to for seven days, counted from when its last turn
ended where that is later; one with a turn still to run, or whose lead
is stopped or held by the stop switch, is not idle, and the seven days
begin once it is let go. The lead's chat is told until the telling
succeeds.

A dismissal stops the worker's Bot, takes its secrets back and then asks
what in its folder is nowhere else: the folder is deleted, as it was
looked at, only where that is proved, and with files outside its clones
only seven days after they were first found. Any other answer keeps it,
looked at again later, until the owner deletes it. A worker no turn of
which began and that has no clone is deleted without asking. The owner
deletes what they were shown, or, where the folder cannot be read,
deletes it as one whose contents are unknown. A side Bot that a start
was making when the app ended is removed by the next. `dismiss_worker`
tells the lead how much of a kept folder is unsaved, and names none of
it. Folders are looked after apart from the turns, so that a check holds
up no stop.

Deleting a bot takes its workers along: their Bots and folders go as the
bot's folders do, and the records and secrets go only once the daemon no
longer holds the bot. A deletion the app did not finish is finished at
its next start, and one the daemon refused is not kept as asked for.
Each worker keeps the daemon's identity of its bot (OBJ-12): where a bot
of that name has another, as one deleted elsewhere and made again, the
old records are removed before a turn of theirs is given. A start that
finds its bot gone, made again or isolated otherwise than when it began
makes nothing. The isolation switch stops every worker of the bot first
and begins none while it changes it; turned back on, it says where one
would not stop. A side Bot that no record of the app names is shown to
the owner, with what it does and whether its folder holds anything that
is nowhere else, who can stop or delete it
(`internal/app/unknown_sides.go`). It may be another garam's of the PC,
over another data folder.

**Not built:** what runs a worker's turns, so the hub is told of none
  and lends nothing.
- The bots given a connector are the `tool.call` grants on its
  identifier, which `internal/permission/` now also takes back.
  Removing a connector deletes its keyring entry, then closes every
  open grant request for it and takes back every grant of it, then
  removes the connector, so a removal that stops part way is finished
  by removing again. Adding one closes and takes back the same first,
  so nothing left on its identifier by an earlier connector passes to
  it. `internal/app/` binds adding, listing, removing, giving, taking
  back and listing a connector's tools to the page, and answers a
  keyring that is missing, locked or refusing, and a server that
  refuses the token or does not answer, as states the page words for
  the owner to act on.
- The page's connectors screen lists each connector with its server
  URL, whether its server answers, its tools' names and the bots given
  it, and gives a bot a connector, takes it back and removes one once
  the owner confirms. It reads the list again 2 seconds after each
  answer, and a server's tools as the screen opens and on the owner's
  asking, since each listing is a call to the server. Adding a server
  by hand sits under an advanced option: a name, a URL and an optional
  token in a masked field, cleared once the connector is kept and
  never filled from the core. The inbox names the connector a bot's
  grant request is for, and granting it gives the bot that connector.
- A Connect GitHub button on that screen signs the owner in to GitHub
  through `internal/connectors/oauth/`, with the device flow of the
  OAuth App "Garam Desktop" the garamsh organization registered (client
  identifier `Ov23liYHx1pem41sWsLt`, scopes `repo`, `read:org` and
  `read:user`), and keeps GitHub's official remote MCP server,
  `https://api.githubcopilot.com/mcp/`, as a connector (ADR-0222). The
  page shows the code and opens GitHub's page in the system's browser;
  the hub asks GitHub for the token at its pace until the owner
  approves, refuses or the code expires, follows no redirect from
  GitHub's endpoints, and starts no sign-in where no keyring answers.
  A newer sign-in cancels one still waiting. The access and refresh
  tokens are in the keyring alone; `hub.db` keeps only which service a
  connector was signed in to. A server that refuses the token gets
  it refreshed once, one refresh at a time, and the listing, or a call
  the refusal shows ran no tool, is made again; where no refresh token is kept or GitHub no longer accepts
  it, the connector needs signing in again, which its card offers, and
  signing in again keeps its identifier and the bots given it.
- A Connect row for Notion beside GitHub's signs the owner in to
  Notion's remote MCP server, `https://mcp.notion.com/mcp`, by a code
  with PKCE (ADR-0483 decision 16). For each sign-in
  `internal/connectors/oauth/` opens a listener on 127.0.0.1 at a port
  the system picks, registers a public client redirecting to it
  (RFC 7591) and opens Notion's page in the system's browser. The first
  return bearing the sign-in's `state` is taken and checked to name
  Notion as its issuer; another state, or a second return, is refused.
  The listener closes at that return, at a cancel, when a newer sign-in
  replaces this one, or after 10 minutes. The registered client's
  identifier is kept in the keyring with the tokens, which renew and are
  removed as GitHub's are. The page shows a dialog while it waits and
  says there why a sign-in did not connect. Notion's search can reach
  other apps connected to that Notion, and a call believed read-only
  still sends its search words out.
- Below them stands a Slack row for each of the person's organizations
  that connected a workspace, and none of one that did not or whose link
  could not be read
  ([ADR-0485](./adr/0485-garams-own-slack-app-lets-a-linked-member-call-a-bot-from-a-channel-as-given-work-everybody-elses-words-stay-outside-words-and-what-was-read-goes-within-three-days.md)
  decision 3). It links the person's own Slack account: the app opens the
  console's page, which begins the link in that browser's session, with
  the organization and the account the app is signed in as in the
  address and nothing that links whoever opens it. It reads
  `getMySlackLink` every two seconds until the account is there, a try
  that began since has failed, the person cancels or ten minutes are
  over, and says each failure in its own words. Canceling ends the wait
  and not what the browser began. The row's menu ends the link, after a
  dialog that says what follows. The app holds no token and no ID of
  Slack's.
- The hub lists a connector's tools (name, description and the JSON
  Schema of their arguments) and calls one with arguments, through
  `internal/connectors/mcp/` over MCP's streamable HTTP transport
  (`github.com/modelcontextprotocol/go-sdk`), one session for each
  listing or call. The token is read from the keyring for each and is
  sent only to the server's own origin: a redirect within it is
  followed, one to another origin gets no request at all. A server
  that answers 401 or 403 is said to need signing in again, as is a
  token gone from the keyring; no error the hub answers holds the
  token. A listing or a call ends after a minute and after 8 MiB read.
  A tool that reports failing is a failed answer, not an error. The
  connectors screen lists them, and the bots call them, below.
- `internal/secret/` holds the owner's secrets (ADR-0227, ADR-0324): a
  name, its kind (a model key, an http secret or another, ADR-0247), the sites
  the value may be sent to and the value; a model key also keeps its
  provider, which fixes its one site, the models it allows and the
  tokens the owner lets each bot use of it on a day, which is no plan
  limit and which the app holds (ADR-0444, below). A model
  key's value is an API key: `Add` and `Change` answer
  `secret.ErrOAuthToken` to an OAuth token (`sk-ant-oat`). Its
  SQLite code is in
  `sqlite/` and its keyring in `keyring/`. `hub.db` keeps the name and
  the sites, the Secret Service keyring the value under `secret/` and
  the identifier, and a computer where no keyring answers keeps no
  secret; no value reaches `hub.db`, a log, an error or the page, which
  sets one and never reads it back. A site is a host, or `*.` and a
  domain, with a port where it is not 443. The bots given a secret are
  its `secret.use` grants. The owner gives one from its card under
  Settings > Connectors, which offers the bots that do not hold it: a
  model key to one whose engine takes its provider and that works in no
  workspace of its own, where the daemon puts none, and an HTTP secret
  to no bot of an organization, which the hub refuses. Before a model
  key is given the card says that the bot is charged on it, and in
  whose place. A bot of this PC's own is also set on a model key, or
  back on the account, in the Engine section of its settings, and the
  New bot card offers the keys its engine takes, so that someone signed
  in to no engine can make a bot: the card makes it and then gives it
  the key. Where that give failed, the card keeps all but the key as
  made and settles the bot on the choice from what it then holds. A
  give from the page that the gateway or the keyring refused is taken
  back where the bot did not hold the secret before (`GiveWhole`), so
  that no grant said to have failed takes effect later. A new key is
  given before the one it replaces is taken back, and nothing changes
  what a bot runs on by itself. A model key
  given to a bot puts it on the one model the key allows, where it
  allows one and the bot's engine takes its provider. Where the key
  allows more and the bot's model is none of them, its chat sends
  nothing until one is chosen, and no automation runs: the
  automation's row says why. A task the provider refused the key of
  ends with the reason `keyRefused` in place of the engine's words,
  and its chat offers the bot's settings. No route gives a bot the value: the hub
  keeps no environment variable and gives a daemon's message none
  (ADR-0324), so a bot holds the stand-in the egress gateway swaps, or
  sends through the hub. A secret of another kind reaches no bot: `Add`,
  `Give` and `Send` answer `secret.ErrNoRoute`, and one kept from before
  is listed and can be removed. `list_secrets` gives the calling bot
  each HTTP secret given to it by name with its own stand-in.
  Removing a secret deletes its keyring entry, then closes the requests
  and takes back the grants on it, as removing a connector does.
  `internal/app/` binds adding, listing, changing, removing, giving and
  taking back to the page, and answers a keyring that is missing,
  locked or refusing as a state the page acts on. `Send` puts the value
  where the bot wrote `{{secret}}` in an https URL, a header or a body,
  only after `UseSecret` allows the bot the daemon names and the host
  and port are one of the secret's sites; it follows no redirect, waits
  a minute at most, and answers the status, the headers and at most
  128 KiB of the body with the value cut out, raw or URL-escaped,
  wherever the site echoed it.
- `internal/siteaddress/` holds, for each name the owner's HTTP secrets,
  the services of this PC's settings and the model keys go to, the
  addresses inside a network that the owner confirmed
  ([ADR-0449](./adr/0449-a-name-a-bots-secret-or-service-goes-to-is-reached-inside-a-network-only-at-the-addresses-the-owner-confirmed.md),
  [ADR-0454](./adr/0454-the-egress-gateway-is-given-the-addresses-the-owner-confirmed-for-each-name-and-for-the-host-of-a-model-key.md)).
  `hub.db` keeps them by host in `site_addresses` (migration 0086), with
  those the name answers now that wait, and those no one can confirm.
  `Look` looks every name up, takes what they answer as confirmed the
  first time of all, for the model keys by themselves (migration 0087),
  and forgets a name in use no more; the app calls it before it first
  brings the gateway in step. `LookAgain`, each minute and as the
  gateway's records name an address it refused, looks up the names that
  wait, those that have not answered since the start and those refused.
  A look-up that began before what is kept, by the owner's confirmation
  or a newer look-up, changes nothing. Under one site `*.` at most eight
  names wait for the owner; a request to another is refused and the name
  is not kept.
  `DialContext` looks a name up and connects to an address it checked,
  and carries what `secret.Send` sends over a transport that asks no
  proxy and keeps no connection. It tries the allowed addresses 300 ms
  apart, side by side. `app.SiteAddresses` has the gateway's table set
  again after each change of what is confirmed, and at the next look-up
  where the gateway did not take it or a site's addresses could not be
  read. `app.SecretService` binds listing, checking and confirming to
  the page, which asks where a secret is added, its sites are changed
  and its use is granted, and shows what waits in the Inbox and on the
  secrets' screen. A name that answers none but addresses no one can
  confirm shows on that screen alone.
- The app runs no mvmd setup at its start: no `mvmctl`, no `pkexec`
  for mvmd and no record of one in `hub.db`
  ([ADR-0349](./adr/0349-the-desktop-runs-no-mvmd-setup-at-its-start-and-asks-the-owner-for-no-admin-rights-there.md),
  which retires ADR-0263 decision 1; migration 0057 drops
  `mvmd_host`). The app calls no Machine API and holds no caller
  certificate to renew (garam-bot ADR 0096 decision 7).
- `internal/egress/` runs the PC's egress gateway, `sluice`, as the
  owner's process (garam-bot ADR 0096 decision 5), under a keeper in a
  user unit that goes on while the app is replaced
  ([desktop-update.md](./desktop-update.md) §What a bot is served while
  something is replaced), or as the app's own child where the unit does
  not start. It is of the release whose `egressapi` and `sealed` modules
  the app links, which go.mod names as a tool. Every package carries it
  at `/usr/lib/garam/sluice`,
  and `FindBinary` looks there, beside the app, then on PATH, in that
  order. Its folder is `$XDG_STATE_HOME/garam/egress`
  (`bot/api/egresssocket`), mode 0700 with `keys/`, a folder for each
  generation of the gateway's program, and `sock`, a link to the sockets
  of the one in use. The gateway makes its key in `keys/` the first time
  (`--create-key`). `Process.Keep` starts the gateway again when it
  exits or fails to start, after a wait that doubles from one second to
  one minute, and the hub puts the table in each time the gateway
  answers, since the gateway holds it in memory. `Gateway` sets the
  gateway's whole table on its control socket (`PUT /v1/table`): each
  bot given and allowed an HTTP secret or a model key is a workspace
  known by its own proxy and LLM sockets in `sock/`, each copy a secret
  of the caller `garam`
  named by `secret.GatewayName`, its value sealed with `sealed` to the
  first key `GET /v1/keys` answers, under every field of it that a seal
  binds; a model key is an `llm` secret with its model API and models.
  Every value is sealed with `egressapi`'s `Secret.Seal`, and an HTTP
  secret says `anywhere`: the owner names its sites and no header, and a
  bot writes its stand-in where the site reads it (sluice ADR 0036). A
  gateway in garam's Linux of another release than the app's is given no
  such word, which one before it would refuse the table for, and no
  secret of a header, so no key of Bedrock or Vertex AI.
  The key of the owner's cloud (bot ADR 0137) is one too of a Foundry
  resource, at the resource's host below `/anthropic`. One of Bedrock or
  Vertex AI is a secret of kind `http` for the cloud's one host and the
  path of its models, which says the header `Authorization` with the
  scheme `Bearer`, so that it is put in there alone, and that host is on
  the bot's list of hosts. The value and the models are read from the
  owner's settings of Claude Code, or the value from
  `internal/cloudkey/`, each time the table is set. `hub.db` keeps the
  host and the AWS profile's name or Vertex AI's project alone, with the
  models of when it was chosen; the keyring holds none. Its row is an `anthropic` key's whose
  `cloud` names the cloud, so that a version that knows none has its
  bots wait for the value. `UseCloud` makes and gives it, and of another
  cloud changes the row in place, `Add` refuses it, and `LeaveCloud`
  removes it. A bot given an Anthropic key of its own has no copy of it,
  whether that key can be used or not. `Cloud`, which the page asks, has
  the table set again where the settings or the key changed. Settings
  that name another cloud or none, and a sign-in that ended, leave the
  bots' copy out as a value that is gone.
  A workspace's `internal` list holds each site of the owner's HTTP
  secrets and of the services this PC's settings name, as
  `<host>:<port>`, 443 where the site has none, and `internalAddresses`
  the addresses the owner confirmed for each (ADR-0454). A model key has
  those of its host in `addresses`. A list is never left out, since the
  gateway takes any address then: one with none is empty. The gateway
  reaches these at a listed address too, and every other destination at
  a public address alone, whatever the table says. A site written `*.`
  is not listed, nor is a host an organization's app connection names,
  and loopback and the PC's own addresses stay closed to a listed one
  too
  ([ADR-0442](./adr/0442-a-clusters-administrator-declares-a-model-provider-and-a-trust-policy-garam-declares-bots-and-workspaces-and-a-cluster-bot-reaches-the-internet-but-never-the-clusters-own-network.md)
  decision 13).
  The app starts the gateway with `--fake-ip-range 198.18.0.0/15`, since
  a VPN or a proxy on a PC may answer names from that range instead of
  their addresses. It is taken for a name the workspace has, and for no
  other. A gateway of another release that still runs is given no
  table: it may refuse one whole for a field it does not know.
  Each bot binds `secret.StandIn` to each copy, which the bot sends in
  place of the value, and its engine as its model key; a bot in the
  host sandbox or on mvmd gets each HTTP secret's stand-in in its
  environment, a model key's never. It then writes three files of each
  bot in `sock/`, which the daemon reads
  (`hostworkspace.Config.EgressGateway`, garam#3059): its destination
  list (the HTTP secrets' sites), which the host sandbox sends through
  the bot's proxy socket; the gateway's certificate authority of its
  workspace (`GET /v1/workspaces/{id}/ca`), which the host sandbox
  puts beside the host's roots in a bundle the workspace's TLS
  variables name, so a client there trusts the certificate the gateway
  makes for a secret's site; and its model keys, each with its model
  API, copy and stand-in, of which the daemon answers the one of the
  bot's harness's model API to interface 7, the listener's base URL
  and the stand-in as the model's key, unless the bot declares a
  subscription. A file of a bot the table no longer names is removed.
  Once every bot's list of model keys is written, `Gateway` marks it
  (`egresssocket.MarkModelsListed`): without the mark a daemon whose
  bots run on login folders (bot ADR 0109) has a bot wait rather than
  run on the owner's login. `internal/secret/` takes the mark back
  before it keeps a grant of a model key, at the first sync of a run and
  where a sync fails, and one lock holds the grant and its sync. A
  bot's list also names a key it has no use of, with why. A gateway that
  does not run is marked too where no bot was given a key; one that runs
  and does not answer is a sync that failed.
  On macOS and Windows the gateway is to run in garam's own Linux,
  whose service manager starts it (ADR-0477), and nothing in the app
  makes one of these yet: `NewInLinux` is the `Gateway` there and
  `Linux` stands for the `Runner`. It reaches the control socket by the
  bridge's folder on the PC, its table names the Linux's sockets, and
  each file of `sock/` and the mark is given over the bridge
  (`internal/bridge`). The PC keeps a copy, in which a file is before it
  is given and until after it is taken back, so the app that follows
  knows what the Linux may hold. A bot whose LLM socket is another's has
  a file in the copy that names it. A gateway the app does not reach
  there may hold every key still, so the sync or the taking back failed,
  unless that Linux is known to be off, where all it held was in memory.
  Each table names the revision of the gateway that it was made to
  replace (sluice ADR 0033), since a Linux that stood still may take one
  that was given up after one that came later. A gateway of another
  `sluice` release than the app's, as between the two updates, goes on
  with what it has: it is given no grant and no address that it was not
  given before, and what it has is taken back all the same.
  The process that holds the Linux has `linux.lock` in the bridge's
  folder locked for as long as it may run, and its machine has the disk
  that file names locked until it is gone. Off is both free, and a folder
  without that file says nothing. A copy that lost its `granted` or
  `addresses` does not say what the Linux holds, so an app that was to
  leave a table standing empties it. A file whose name is not the app's
  is taken out of the copy alone.
  The permission check, which can wait for garam, is asked before the
  lock is taken, 16 uses at a time and 30 seconds a step in all, and a
  sync under the lock takes what it last answered. One question of garam
  ends after 10 seconds, and the check then answers from the decision
  kept, which denies once it is older than `GARAM_DECISION_MAX_AGE`. The
  bots no organization decides for are asked about and synced first. A
  check with no answer in time leaves the last one standing until the
  organization's decision it rests on is that old. An answer to a
  question from before the secret was taken back is dropped, as are
  those that rest on a decision at each sign-in, sign-out and leaving,
  which take those copies out at the next sync. Taking a secret back asks
  nothing: it takes that bot's copy out of the table the gateway was last
  given, with the keyring locked too, as a sync does that a keyring
  which gives no value holds back, with each copy that is allowed no
  longer, those an organization now denies included. A gateway that an app
  before this one filled is emptied of every copy then, until the next
  sync (desktop-update.md). A copy the gateway did not take out is tried
  again each minute, the keyring locked or not. What a bot was
  allowed before an organization decided for it does not stand after.
  A sync the gateway did not take is tried again each minute, as is one
  whose check denied a bot a secret it was given, and one a locked
  keyring held back once it is unlocked. What each bot may use is asked
  again every ten minutes, and after each sign-in and sign-out, once the
  decisions kept for the last account are dropped. Each call of the
  gateway ends after ten seconds.
  `internal/secret/` sets the
  table after an add, a change, a removal, a give and a take-back, so
  a take-back drops that bot's copy at once, answers a table the
  gateway refused as `gatewayRefused` with the hub's step kept, and
  `SyncGateway` sets it at every start. The gateway takes a table whole
  or not at all, so a copy it would refuse, as one for a site that is an
  address, is left out and the rest is set. So is the copy of a bot
  whose permission check fails, and of a model key kept from before a
  key had to name its models (`secret.ErrNoModels`). `SyncGateway`
  answers every secret left out with why, and a step answers its own
  secret's alone. A model key left out is listed for its bot as one it
  has no use of. A secret of another kind is not put.
  Where the app finds no gateway program, the hub asks nothing of a
  gateway.
- The page's secrets screen, under Settings, lists each secret with its
  kind, its sites or its model key's models and limit, and the bots
  given it, each "Kept outside the bot", explained when it is pressed,
  with a take-back; a secret of another kind shows that no bot can use
  it and no place (ADR-0324). It lists each Claude bot's login as
  "Inside the isolated bot" or "On this PC as is", from whether the bot
  works apart from the PC or on the host sandbox (bot ADR 0077 decision
  6), and never a value. It asks the kind, a model
  key or an HTTP secret, when it adds a secret, changes a secret's
  sites, or a model key's models and limit, and removes it once the
  owner confirms; it changes no name and no value, and gives none.
  Below, `app.OrgKeyService.List` lists each organization the owner is
  in with its model routes' names, providers, clusters and states from
  `listModelRoutes`, read-only, and why a route whose `Ready` is not
  `True` cannot be used: the organization registers its routes and
  keys on its cluster, and no desktop route takes a key's value
  (ADR-0324, ADR-0341). Under each bot given a model key it shows, by
  model, the requests that run a model, the tokens in and out and the
  requests refused that the egress gateway recorded for that bot's
  binding, and since when, and how many requests' tokens the gateway
  could not read, which are not in the count, as information that never counts toward a plan; a bot with no
  report shows nothing (ADR-0304). It says which bot used up the day's
  limit, and where the use could not be read, that the limit may not
  hold.
- `egress.Gateway.Usage` reads the records of the gateway in use, and
  of each one of before that a connection is still open to
  (`GET /v1/records`, by epoch and the last sequence kept), and keeps the
  `llmUsage` records of the caller `garam`; a binding is the copy name
  `secret.GatewayName` of one bot's model key. `app.LLMUsage` reads them
  at the app's start and every ten seconds after into `secret.Ledger`,
  and has the gateway forget each page it counted
  (`DELETE /v1/records`). The ledger sums each binding's usage by model in memory
  for the owner to read, from the app's start on. `hub.db` keeps the
  tokens of each binding on the day by UTC, and with them how far the
  records of an epoch are counted, so that none is counted twice.
- The owner's limit of tokens a day is held against that count
  ([ADR-0444](./adr/0444-the-desktop-holds-a-model-keys-limit-of-a-day-itself-from-the-use-it-keeps-and-the-limit-of-requests-a-minute-goes.md)).
  `secret.Service.HoldLimits`, after each read, pauses the key of a bot
  that reached it in the gateway's table until the day ends, with the
  keyring locked too, and takes the pause back once the owner raised the
  limit; a start gives a table with it. The gateway answers a paused
  key's requests 429 with why, and sends none on. The bot's workspace
  and list of model keys stay, so the daemon runs the bot on. A message
  whose task fails meanwhile, for no other reason that the daemon knows,
  says in the chat that the key's limit of the day was used up. That is a little
  over two minutes after the limit is reached at the latest: the gateway
  gives the records of a minute once a minute, after it is over. A
  gateway without an app, two minutes at the most while the app is
  replaced, is read by the app that follows. No key is taken where the
  records cannot be read, which the secrets screen says. No count enters
  a plan limit.
- `internal/bottool/` holds the hub's tools a bot calls: `send_chat`,
  `send_mail`, `list_inbox`, `read_mail`, `list_contacts`,
  `find_contacts`, `list_skills`, `read_skill`, `find_skills`,
  `list_secrets`,
  `send_with_secret`,
  `list_documents`, `read_document`, `create_document`,
  `change_document`, `suggest_change`, `list_suggestions`,
  `decide_suggestion`, `write_draft`, `read_draft`, `decide_draft`,
  `list_versions`, `undo_version`, `read_canvas`, `export_canvas_page`,
  `list_products`, `read_product`, `list_items`, `read_item`,
  `create_item`, `change_item`, `hand_on_item` and `finish_item`, and
  the Cowork's twelve (`find_in_cowork`, `read_node`, `create_page`,
  `edit_node`, `schedule_meeting`, `write_meeting_notes`,
  `post_in_room`, `recall`, `read_memory`, `remember`, `revise_memory`
  and `forget`) and its ten of tasks (`list_tasks`, `read_task`,
  `give_task`, `take_task`, `update_task`, `ask_about_task`,
  `answer_task`, `return_task`, `finish_task` and
  `comment_on_task`; the list is
  [bots.md](./bots.md)'s). The sender is the Bot the call came
  from and the task the daemon names, never an argument. A call from a
  Bot that is no errand's, no confined Bot and no bot of the hub's is
  served no tool, and neither is it while the participants cannot be
  read. Each send
  goes through the same `Send` as the owner's, so a bot reads why one
  was refused or that it is held for the owner. A document a bot
  creates or changes, suggests to or writes a copy of names that Bot,
  never an argument, and goes through the same checks as the owner's,
  whose reason the bot reads. `list_documents` gives the bot its level
  in each document and the folders; a change leaves what it does not
  name as it was, and new content names the version the bot read
  (ADR 0228 decision 3). No bot removes a document or sets a rule.
  A document in format `canvas` is pages of Excalidraw element lines
  (ADR 0229): the hub refuses one that does not read, draws each page
  as SVG, and a bot reads its pages with `read_canvas` and exports one
  with `export_canvas_page`. Its images' bytes are rows of
  `canvas_images` (ADR 0238), put by whoever edits it and drawn into the
  SVG as `data:` images.
  `read_document` and `read_draft` carry the content once, in the
  text, so the largest document fits in one answer. A bot acts on items
  as the page does, through the same `product.Service`, as the Bot the
  call came from and from the task the daemon names, never an
  argument, so the same who-acts rules refuse it with the reason it
  reads. As with a send, it creates, hands on and finishes only from
  the task it has in hand, and from any other the call is refused with
  nothing kept and nobody woken:
  `list_items` lists by default the open items in the processes it
  owns or leads, `hand_on_item` answers where the item or each of its
  sub-items went and whether each next owner was woken, notified, held,
  denied or not woken, and `read_item` carries the content once, as
  `read_document` does. No bot creates, changes or removes a product or
  a process. Its `daemon/` serves them
  over interface 12 release 0.6.0 while the app runs: it puts their
  list on each bot's `hub` entry, keeps a poll of calls waiting and
  answers each by its deadline. A
  daemon older than 0.6.0 or unreachable is waited for, and the bots
  chat as before. Every Bot the app writes declares the `hub` entry,
  and the server declares it on a Bot written before, by an update
  after the Bot's task in hand; it puts the list again every minute, so
  a bot made while the app runs lists the tools. The bot's harness
  reaches them at a socket the daemon binds into its workspace, with no
  network (decision 8, bot ADR 0063).
- A bot's list also holds the tools of each connector it is given, in
  identifier order after the hub's own, each named the connector's
  identifier, `__` and the tool's name (ADR-0223). The server puts each
  bot's own list, and puts them again within 2 seconds of a connector
  given or taken back, listing the connectors' tools from their servers
  beside the calls rather than in their way. A list is cut to 128 tools
  and 1 MiB, the hub's own first, and a tool whose name or schema the
  daemon refuses is left out; a connector whose server cannot be
  listed adds none, and the app's log says which.
- Every call of a connector's tool is checked when it is made: a
  connector the hub no longer holds is refused and asks nobody, and
  otherwise `UseTool` decides as the bot the daemon names, so one taken
  back is refused with `needs-grant` on the next call and the owner
  asked. Only then does the hub call the server, with the token it
  reads from the keyring, and hand the bot the answer; no token reaches
  the daemon, the list, the arguments or the answer by the hub's doing.
  `list_connectors` tells a bot which connectors it is given.
- **A connector of a bot asks before it sends or changes anything, where
  its owner chose so**
  ([ADR-0483](./adr/0483-a-bot-uses-a-connector-at-once-or-by-a-persons-press-for-the-one-call-shown-and-an-organizations-connection-is-called-by-garam-itself.md)).
  The value is kept on the grant, "always allow" first, and only a bot
  known to run isolated is told to ask. A read is a tool that says it
  only reads, at a service garam lists.
  - A call that waits is a card of kind `call` in the hub's database
    with the connector, its address, the tool and the arguments, 64 KiB
    at most and 20 to a bot; one nested past 32 levels, or past 256 KiB
    written out, is refused. It is asked only from a task of the owner's
    chat that nobody asked to stop; elsewhere the call is refused. A
    tool's name is 128 characters at most, of letters, digits and
    `_ . / -`. The bot goes on once the last card of its turn is
    answered, told of every call in as much of each answer as an input
    holds.
  - A press is taken by the card's revision, and none is taken while the
    call is being made. The call is kept as handed over before the server
    is dialled, and one cut short reads as not known. It goes only to the
    address shown, and not where the connector was added or signed in to
    again since. It is "not sent" only where no tool call left or the
    server's status or code says none ran; else "not known", sent again
    only by that press. One press sends one tool call: the client answers
    no server that asks for more, and a refused token is renewed and the
    call made again only where no tool can have run.
  - A call ends unanswered where the connector went, moved or was signed
    in to again, the bot lost it, a rule blocks it, its turn was stopped
    or 7 days passed. It begins no turn: the bot is told it was denied as
    not answered with the next answer or the owner's next message.
  - Arguments, answers and what a message told of them are deleted 30
    days after the call ended; where the call stood stays. One that was
    handed over and not heard from is never said to have been refused or
    stopped, also where a later try was not sent.
  - What a connector answers marks the turn as outside words.
  - No screen sets the value, so no call waits for a press yet. A bot's
    page lists the connectors it has, with the sign-in one needs or, for
    a bot that runs without isolation, with that it uses it without
    asking; one an organization blocks says that in place of the rest; the
    owner's others are added from there. The arguments are
    kept with each name once and sent as kept, and the card draws each
    with a mark for every character that is invisible or turns text. The
    card is one part of `lib/design/src/chat/card/`, which the chat and
    the Inbox draw; it has the buttons of its state alone, none of which
    changes the value. A card an organization keeps is not drawn yet, and
    no other device is told of one. Under an organization bot's answer,
    on its card, which the Inbox opens too, stands "Content from" with each
    service the platform names for it, as its logo where the app has one
    and its name elsewhere; only an `https` address is a link.
- **A bot asks its owner with one tool, `ask_in_chat`**
  ([ADR-0432](./adr/0432-a-bot-asks-in-a-chat-with-one-card-whose-effect-is-set-by-what-garam-checked-and-a-persons-press-goes-on-at-once.md)).
  `internal/ask/` keeps each question as a card in the hub's database.
  - A bot asks only from a task of the owner's chat with it
    (`message.OfOwnersChat`, an automation's firing included), once a
    task. A new card takes back the open one before it, held sends
    apart, and a unique index holds a bot to one.
  - `choose` carries the bot's labels, `contact` IDs among those the bot
    can write to, and `connector` points at the request for that
    connector. A registered bot is offered `choose` and `contact`. No
    card names a task (ADR 0475 decision 8).
  - `skill` offers one to three skills the asking bot is not given: the
    owner's own and those of garam's public list, which `find_skills`
    finds by the words of a piece of work and answers without their
    text. A bot of the owner's alone has both. The bot names IDs only;
    the card's name, summary, source and pinned version and text are
    what the hub read, and the person can read the text before adding.
    A press adds that text to that bot and no other, and the bot is told
    the ID to read it by. A list read over 24 hours ago refuses the
    press, and a skill that left it takes the card back. An
    organization's skills are not offered. Adding one that is given to
    all bots and switched off for all gives it to the asking bot alone.
  - The hub makes a `send` card of a mail, task or comment held in such
    a task. It names the recipient and shows the whole of what is sent,
    with what else the send does and how far allowing it for good
    reaches. Allowing for good is offered only where that reach, the
    recipient and any organization are named, and a send with no
    nameable recipient can only be refused. One held outside a chat
    waits in the Inbox alone.
  - What a press does is the row's `effect`, which no screen or bot is
    told, and the card's facts are what the hub looked up. The revision
    is a digest of both. A press reads the facts again: where they
    changed it is refused and the new card shown, and where the target
    is gone the card is withdrawn and says so. A read that may wait on a
    server is made before the messages' lock is held.
  - Keeping the answer, a grant, a release or refusal of a held mail and
    the owner's next message are one transaction. A held task or
    comment and a task's question are kept outside the database: the
    press is made first, in the store that records how far it got, and
    the answer after it. An approval that could no longer send anything
    answers the card, and the bot is told that nothing went.
  - The bot goes on once the last open card of the asking task is
    answered. The message is the owner's and says in words what was
    chosen; the hub's note before it quotes the bot's labels. It copies
    `Own` and `Automation` of the asking message, so the same allow list
    and the same holds apply, and picking a contact grants nothing.
    A press starts the turn of a bot signed in with a subscription too.
  - A message the owner writes beside an open card leaves it open, and
    the bot is told it still waits. Deleting the chat or retiring the
    bot refuses what open cards point at and drops the cards, after the
    delete succeeds. What cannot be refused then is refused once it can
    be read.
  - `MessageService` lists what waits as `Cards` and `OpenCards` and
    answers with `AnswerCard`, which no tool calls. `HeldMessages`,
    `HeldTasks`, `HeldComments` and `GrantRequests` leave out what an
    open card points at, so one question is listed once. A card that
    cannot be read now says so, and what it points at stays listed.
  - The chat draws a card under the asking turn's answer, or else under
    its message, once the turn is no longer pending or given. The Inbox
    lists open cards and its count includes them, a task question's
    card excepted, which is listed as that question. An unread card
    that points at something leaves that listed instead. The chat of a
    bot on a cluster reads and answers its cards on the platform, and a
    platform that keeps none shows none. A card sends no notification
    of its own.
  - `ask_owner` and `ask_for_connector` are listed to no bot. A call by
    either name, from a conversation that knew them, asks with a card
    where the task may, and else goes as it did: `ask_owner` puts a
    question with buttons to the owner in a task of the personal Cowork
    (ADR 0377 decision 15), and `ask_for_connector` files the request.
    An automation that allows one of the old names allows that kind of
    `ask_in_chat`.
- The hub keeps no products, processes, items or orders. They live on the
  platform and a registered bot works them through `internal/bottool/`'s
  `Board`, which `internal/account/` implements with the platform SDK
  and a delegated token of the bot's own (`lib/session`'s `BotAPI`),
  so the platform decides each call as that bot under the organization's
  policy ([ADR-0275](./adr/0275-an-order-carries-attached-documents-and-result-files-a-product-carries-a-kind-and-a-duration-and-the-store-shows-how-it-is-made-and-whose-turn-an-order-waits-for.md), ADR-0255). A personal bot is no
  registered bot and is served no board tool. The platform wakes the next
  owner of an item by mail; the hub keeps no wake of its own.
- A click on a notification opens the Products of the organization the
  person works in, choosing the first organization joined where This PC
  only was chosen; a person in no organization has no Products and the
  click only raises the window ([ADR-0275](./adr/0275-an-order-carries-attached-documents-and-result-files-a-product-carries-a-kind-and-a-duration-and-the-store-shows-how-it-is-made-and-whose-turn-an-order-waits-for.md)). The hub's own products screen,
  process flow and item page are removed.
- `internal/participant/` lists the groups, by identifier, and
  `internal/app/` binds listing and creating them to the page.
- `internal/boundary/` holds the import rules of decision 2, with two
  packages of `bot/api` let through, `tasktool` and `hubtool`, and the
  test that they import the standard library and each other alone
  ([ADR 0381](./adr/0381-the-two-paths-of-the-desktop-and-its-hub-may-import-one-package-of-bot-api-the-task-tools-which-uses-the-standard-library-alone.md),
  [ADR 0389](./adr/0389-a-bot-on-a-cluster-sends-reads-and-writes-by-the-hub-tools-a-registered-bot-of-a-pc-has-from-one-package-of-bot-api.md)).

## Participants

- People and bots are one type; only administration screens show which
  (decision 3). The one person is the owner, the local
  operating-system user.
- Identifiers are immutable and compose into GRNs under the
  organization `local` (decision 4).
- A group has exactly one lead and acts through it: a request to the
  group is a request to the lead (decision 5).

## A bot

- A bot is a participant and a Bot declared at the PC's daemon under
  the same name. Its SOUL is the declared `persona.soul`, which the
  owner edits on the Bots screen; the memory note is the declared
  `persona.instructions`, which the app writes and keeps on every save
  (bot ADR 0074). A Bot declared before then, whose instructions are
  the SOUL followed by the note, is read as the two apart. It writes
  its own memory on its data volume (decision 6).
- Its memory, `MEMORY.md` and the files of `memory/`, is read through
  the daemon, and the owner changes or forgets one line of it by asking
  the daemon, which writes the file the bot reads next; the hub writes
  nothing in the volume (ADR-0233). `internal/place/`'s `Memory`,
  `EditMemory` and `ForgetMemory` call interface 12, and `internal/app/`'s
  `MemoryService` binds them. A bot with no home the daemon reads, or
  a daemon before release 0.7.0, is a state of the answer.
- It runs on the engine its owner picks from the core's catalog, and a
  change of engine keeps its SOUL and memory and carries each
  conversation by the hand-off file the bot keeps (ADR-0226).
- Its look, the character `lib/design`'s `BotAvatar` draws, is kept on
  the participant and nowhere in the Bot's declaration. A bot with none
  saved, or a part the app does not draw, gets the default its id picks.
- Its workers are its harness's helpers, with its authority and no
  other (decision 7).

## The daemon

The hub is a client of interface 12 and needs from `bot/` a message to
a Bot, a task's result, and the Bot's tool calls carried to the hub
(decision 8). It gives a bot one task at a time (decision 9).

A bot's workspace holds its own folder alone, in every workspace kind:
the host sandbox refuses a read-only path or socket directory over
other bots' folders, and a microVM is given its own folder. What the
PC cannot close, the host's shared kernel and the host sandbox's
developer mode, `place.IsolationOf` derives as the bot's isolation
value. The bot's screen shows it as "isolated", "OS sandbox" or
"unknown" with each gap beside it (a microVM kind the PC does not say it can run reads unknown, not isolated), and tells a bot that has handled
material of more than one organization so; neither refuses anything.
The organization of each mail, chat message and document a bot handles
is kept in `bot_material` (`internal/material/`: where the messages'
repository keeps a message and where the hub's tools read or write a
document), and the notice counts those beside the delivered orders
([ADR-0262](./adr/0262-the-desktop-records-the-organization-of-each-mail-chat-message-and-document-a-bot-handles.md)).
`material.Service.Tagged(kind)` lists each item of a kind with its
organizations, bound by `MaterialService`, and `document.Service.Editing`
lists each document being edited, bound as `DocumentsEditing`
([ADR-0270](./adr/0270-an-organization-space-has-a-chat-with-its-registered-bots-and-a-table-of-the-documents-they-made-and-the-lists-show-the-organization-of-an-item-the-scope-of-a-folder-and-who-is-editing.md)).
The organization's list of registered bots shows it
once the registered bot's record carries the value (#2779;
[ADR-0253](./adr/0253-a-bot-reaches-no-other-principals-workspace-by-path-in-any-workspace-kind-and-what-the-pc-cannot-close-is-shown-on-its-status.md)).

**Decided, built in part: one bot runs without isolation, and developer
mode goes** ([ADR-0451](./adr/0451-one-bot-runs-without-isolation-where-its-owner-turns-it-on-at-that-pc-with-the-systems-password-and-this-replaces-developer-mode.md)).

Built: the daemon runs one bot so where the PC's entry says, and names
it on the bot's answer while the place reads as developer mode. The app
asks of each bot by its own (`place.DaemonStatus.Unsandboxed`) before it
shows the bot to another device, runs an errand by it or lets a letter go
to it with no allow, and a seat's bot, which asks of the whole PC, runs
on no PC with one such bot. The bot's Inbox, task and search tools say
that something waits for its owner in place of another bot's mail and
task, and of what bears the outside mark among them; a write to such a
task and what is said on it are refused. The core keeps, for such a bot, the
bots its owner chose to ask it. One on that list sends it letters and
tasks with no allow of the owner's, except from a turn marked as begun
outside. One chosen as starting by itself wakes it, and a request is
started when that wake is given: of it the tools give what the bots
that started it wrote, and a task also only where no other bot handed
it on since its owner did. Taking a bot off, or setting it back to ask
each time, drops what it had started. A request marked as begun outside,
or away from this PC, starts nothing and wakes nobody there. No screen
chooses the bots yet. Every letter from a bot on the list that the bot reads as
waiting for its owner is kept for the owner, whose press starts it: one
that wakes nobody, a marked one, a result and one beyond the depth that
wakes. The press starts a turn of its own, in which the tools read out
that request alone, to the bot pressed for, while its sender stays on the
list and its text is the one the owner saw, and the turn bears its marks.
The text stays in that chat's conversation. A press is one start: a turn
given to the bot that failed or was stopped is not made again, and the
request is kept once more, said to be unfinished. Taking the sender off
the list, isolating the bot again or deleting either bot ends what is kept
and what is pressed. The press is recorded (`message.Service.HeldRequests`
and `Start`). No screen shows the press yet, and a task is not pressed
for. No webhook is made for such a bot, and one there
is deleted. In developer mode, where the daemon runs every bot so and
names none, a webhook is refused and kept, and its requests wait until
the mode is off. A wait of its own wakes it, as a meeting of the owner's
does. A wait is kept with how its bot's isolation stood when the turn
that asked for it was first given, the bot's identity and when it was
last switched, and that value is empty for a bot never switched; where
the daemon did not tell it then, it is read when the wait is asked for. A
wait is dropped once it reads otherwise, and one line in the bot's chat says which waits ended and
why; the line gives no task. While it cannot be read the wait wakes
nobody, and so it is at a daemon that says a bot runs without isolation
and not since when. A wait kept before waits held the value counts as
switched only where its bot runs without isolation. The daemon is asked
once a pass for each bot that holds a wait, outside the lock that sends
and tool calls take, and after one it does not answer for no other is
asked until the next pass. An errand's call is refused where the owner's
bot runs without isolation by then. Owner-made GitHub automations are not in ADR 0451 decision 11's
table: they carry no outside text, and outside events decide only when
they run. They do not reach what the bot itself
once answered, which a new conversation of its engine is given again.
The switch and its screens are not built.
The daemon says neither when a bot's isolation last changed nor, for the
moment it takes to end a run that was without it, that the run still is:
a device that was not asked in between may be given that time's chat. The
switch is not offered before the daemon says both (ADR-0457 decision 19).
No tool of a bot changes another bot yet; the tools of ADR-0393 are to
refuse such a bot when they are built (decision 16).

- Each personal bot has the setting "Isolation", on at first. The owner
  alone turns it off, in the app's window at that PC and with the
  system's password. Root keeps the entry; no declaration, call, row of
  `hub.db`, server or other device of the owner sets it.
- Such a bot runs as a program of the person's, with the PC's sign-ins,
  files and network. It reaches the other bots' folders, `hub.db`, the
  daemon's socket and the keyring, and garam cannot prevent it.
- The owner's words, its own waits and due times wake it, and those of
  the owner's bots chosen for it, each request started by the owner
  until they say otherwise. A chosen bot's request that began outside
  waits for the owner's press each time. Other outside content and
  webhooks never wake it. Its Inbox, task and search tools give it
  nothing of what may not wake it; shared pages, comments and meetings
  are not held.
- It has an engine sign-in of its own, since the isolated bots can write
  in the one they share.
- A bot registered with an organization, an errand's and a confined Bot
  never run so. A PC with one such bot runs no seat's bot, unless the
  seat's organization allowed that PC, named by its sign-in's key; with
  no word from garam for 15 minutes they stop. No switch and no update
  deletes a work folder.
- It carries "Not isolated" wherever it is shown at its PC, and the
  PC's other bots show that it can reach their files.
- It is told to no other device of the owner, takes no letter from a bot
  of another PC, no errand and nothing that began away from the PC,
  through another bot either, and garam's record of it is deleted while
  it runs so ([ADR-0457](./adr/0457-an-approved-browser-talks-with-the-bots-of-the-owners-pc-and-a-bot-without-isolation-is-used-and-known-only-at-its-pc.md)).
- A PC in developer mode comes up with every bot isolated, and the app
  asks once which should not be.
- One service switches a bot's isolation, so every way of switching
  takes the same steps. Turning it off asks for no password where the
  bot may not run so or has neither a login of its own nor a key, or
  while a turn of it is given or waits: those are stopped, and a bot with
  a task in hand with them, only on the owner's word. No turn of it is
  given until the switch is over. It holds the seats' bots stopped before the password, runs the package's program
  under it, waits for the daemon to say the bot runs so, and then ends
  the bot's webhooks. A step that fails leaves each bot as it was: an
  entry that may have been written is removed again. Whether a bot may
  run so is the daemon's answer. Turning it on asks for nothing, then
  signs out and removes the bot's own login.
- The bots a switch stops are kept in `hub.db` until they are started
  again, by the switch or by the app's next start. A seat's bot is
  started once no bot of the PC runs without isolation, and not where it
  has since left the seat or been cut off. Its owner's own start or stop
  of a bot drops it from them.

## Chat, mail and permission

- Chat is between a person and a bot, and only the owner's chat wakes a
  bot as a task (an automation's firing being the owner's, and a
  wake); a bot's chat notifies the owner. A bot reaches another bot by
  a message, which goes to its Inbox (decisions 10 and 11,
  [ADR-0321](./adr/0321-chat-is-between-a-person-and-a-bot-bots-message-each-other-through-the-inbox-and-the-message-server-marks-where-a-sender-stands.md)).
- **Decided, built in part: a change in a bot's Inbox or the end of a
  wait wakes it** ([ADR-0450](./adr/0450-a-change-in-a-bots-inbox-or-the-end-of-a-wait-wakes-it-with-one-line-and-work-that-began-in-outside-words-stays-restricted.md)). The wake is one
  line, how many messages and from whom, or what a wait ended on.
  - The owner's other bots on the PC wake it from the start, in its
    chat and with its tools. Another person and their bots wake nothing
    until the bot's owner turns it on, a setting of the owner's PC
    alone. A bot without isolation is woken by no outside content.
  - Outside content is another's words, a webhook's, what garam-server
    sends until it keeps the mark, and what carries the mark. It starts
    a restricted task, with no shell, file, connector, web, memory or
    document, run by a confined Bot. garam marks what that task sends,
    and all a turn writes by a hub tool once one gave it outside
    content, comments and meetings among them. Only the owner's own
    written words lift it.
  - A bot registered with an organization is woken by none of these.
    What its own organization gives it starts it, once its owner turns
    that on for those they choose ("A registered bot starts on what it
    is given" below).
    A message between the owner's bots goes with no allow
    ([ADR-0453](./adr/0453-a-letter-between-the-owners-bots-on-one-pc-goes-with-no-allow.md)).
  - A wait is one wake for a time, a pull request or a CI run: 7 days,
    30 at most, 30 a bot. The PC asks GitHub's REST API with the
    connector's sign-in, and no comment is in the wake.
  - Depth 20 and 60 wakes an hour among the owner's bots, 20 for each
    receiver between the same two, 120 sends an hour a bot; depth 3 for
    marked content, and 3 and 6 with another person. Past a limit
    messages pile up.
  - A subscription bot is woken as a key bot is, by a due time and a
    meeting too; a webhook still starts none.
  - The owner's bots and waits are built first; outside content wakes
    nobody until the restricted task is.
  - Built of it: the mark on a message. The core sets it in
    `messages.marks`, a bit for each reason, on a webhook's request, on
    what the message server carried and on all a marked task sends; a
    card's press and sending again keep it. Whether a wake chain began
    outside reads it. What began on another of the owner's devices has a
    bit of its own and is no outside content.
  - A hub tool that gives a turn outside content marks the turn, in
    `tasks.marks`, before it answers: a marked item read by its ID,
    what garam-server or an organization's Cowork answers, a comment on
    a page's shared copy, an organization's skill, a registered bot's
    contacts and what a site answered a request with a secret. All the
    turn then sends and its result carry the mark.
  - An organization's tasks mark the turn by what garam-server says of
    them ([ADR-0481](./adr/0481-work-given-inside-an-organization-starts-its-bot-with-the-bots-own-tools-as-far-as-who-asked-may-and-outside-words-stay-restricted.md)
    decision 17): a task, a question, an answer or a comment that it
    does not say holds no outside words marks it, and in a list one
    does. So does a row of the bot's Inbox with a title, a line or a
    sender. What this PC marked itself counts beside that. What a link's
    preview says marks it too, as its mark is not answered, but in a turn
    of given work that is none of the owner's chat: garam-server names
    nothing marked in the run of one. A person is named as the list of
    the organization's members has them, read by the owner's session at
    most once a minute, and anybody not on it, or where it cannot be
    read, by the app's own words in place of a name. `account.taskWords`
    holds all of this, and its tests name what covers each field a bot
    reads. A bot with no sandbox is given neither its organization's
    tasks nor those rows, marked or not.
  - A list or a search of what is on this PC (the Inbox, tasks,
    documents, the Cowork's pages, memory and notices) does not give a
    marked item's words: it answers the item's ID, says that it is
    hidden for having come from outside, and marks nothing.
  - What a marked turn writes that is no message is marked by its ID
    in `marked_items` before it is written, a held one too, so that a
    write cut short leaves a mark and nothing written rather than the
    reverse. A new item's ID is chosen first for that. A meeting
    whose page is marked wakes nobody, and a template and a page made
    from one carry the mark of what they were made from.
  - What others wrote into the owner's shared personal pages marks the
    page as it comes in, and the pages already shared are marked once,
    at a start of the app.
  - A message kept with outside text or a standing and no mark, as an
    earlier release keeps it, reads as marked. What a turn wrote before
    marks were kept (migration 0093) has none, though the turn read
    outside content.
  - A web answer is no hub tool's and marks nothing, and what a shell
    writes is not marked. A connector's answer marks the turn as outside
    words, and the turn keeps its tools
    ([ADR-0483](./adr/0483-a-bot-uses-a-connector-at-once-or-by-a-persons-press-for-the-one-call-shown-and-an-organizations-connection-is-called-by-garam-itself.md)
    decision 12).
  - A message between the owner's bots wakes its recipient, where both
    are of this PC, registered with no organization and isolated, and
    the message has no mark, and the recipient's owner has not turned
    it off in the bot's settings, where a bot that cannot be woken says
    why. `internal/message` holds the one rule of it, and wakes nobody
    where it cannot tell. The rule is asked again as a wake starts.
    Where it cannot be told whether a bot is isolated, what would wake it
    waits. A message its sender says is status alone wakes nobody.
  - A task of the owner's Cowork wakes by the same rule: a new one its
    assignee, a question whom it asks, an answer the asker, a return or
    a finish who asked for it. A progress note wakes nobody, and a
    marked page does not. An approved held write wakes as the turn that
    wrote it would have.
  - What the owner does on a personal task, from any screen, wakes the
    bot it reaches as their own word
    ([ADR-0504](./adr/0504-what-the-owner-does-on-a-personal-task-wakes-their-bot-outside-the-hours-limits-and-is-told-again-at-the-start-where-the-app-died.md)):
    at depth 0, by no switch of what others wake, and in neither limit of
    the hour. An answer a chat's card made is told by the card alone.
  - A meeting of the owner's wakes the bots it names when it starts, by
    the same line naming the meeting. A registered bot is not woken, and
    isolation is not asked, a meeting of the owner's being no outside
    content. Its title is cut as a sender's name is, and the
    registration and the page's mark are judged again as the wake is
    given. One that started over 10 minutes before it is looked at, as
    after the PC slept, wakes nobody.
  - A bot makes a wait with `make_wait`, for minutes from now or a time,
    at least 1 minute and at most 30 days ahead, and holds 30 at once;
    it lists and cancels its own. A wait is an event due later that
    wakes its bot once, by a line that gives the time and nothing else,
    one step deeper in the chain of the turn that made it, and it counts
    in the bot's 60 an hour. A registered bot is not served the tools,
    a bot that garam does not wake is refused one, as is a turn that
    read outside content.
  - The same tool waits for a GitHub pull request, until it is closed,
    merged or made or unmade a draft, or for the CI of a commit, branch
    or tag, until every check suite of it has completed; a suite with no
    run counts for GitHub Actions alone, and a commit with more than 100
    suites is not watched. The deadline is 7 days unless it says, and
    a wake at the deadline says when the state was last read. In a task
    an automation gave, the automation must allow a tool of the GitHub
    connector too. `internal/githubwait` asks GitHub's REST API with
    the sign-in that connector keeps, only for a bot given it, checked
    before each request, with the last `ETag`, following no redirect.
    One thing is asked about at most once a minute whoever waits for
    it, nothing before the time GitHub named where it limits the rate,
    four at once, and nothing while the stop switch is on. It keeps of
    an answer the state alone, and the wake names what the bot itself
    named. A wait also ends, and says so, once the bot is no longer
    given the connector or the thing cannot be read. A token renewed
    as the app closes is still kept, and the closing waits at most 15
    seconds for the sweep.
  - Another person's message, which the organization's carrier brings,
    wakes nobody: it stays in the Inbox, and the owner is told of it by
    a notification, once for what came from one person to one bot since
    the last telling (decision 27).
  - The wake is a chat in the owner's chat with the bot that carries
    how many messages and task changes came and from whom, a turn of
    that conversation and not the owner's word: the turn and a later
    replay of it name garam as the sender. A bot with an unended task
    gets it after that one. A message or a task read before any wake
    named it needs none. A wake that fails or the stop switch cuts off is
    made again, whatever was read meanwhile; one whose chat was deleted
    is not.
  - After a wake fails the next waits a minute, doubling with each
    further failure up to an hour. A wake that ran to its end, or an
    answer to the owner's own words, starts the row again. The owner is
    told once after five in a row.
  - Depth 20 a chain, 60 wakes an hour a bot and 20 naming one sender
    with no word of the owner's between. What a limit holds stays, and
    the owner is told once by a notification, at most once an hour.
  - What a task wrote and the event that wakes of it are two writes. The
    owner's act is told again at the app's start where it was not told. A
    forced end between a bot's two writes loses that wake, and the task
    stays on its page.
  - A turn a wake started is not answered a read of outside content:
    the read fails, saying that something is hidden and to ask the
    owner. Nor does it write on, or decide about, a marked item: every
    served tool is listed with the arguments that name what it acts on,
    one that is not listed is refused, and the refusal comes before the
    write. Connector tools are not held so.
  - A marked drawer's name is in no path a hub tool answers, of the
    drawer or of anything under it: it reads as an identifier of the
    drawer, which the tools take back.
  - A bot sends the owner's other bots 120 messages an hour, apart from
    the owner's setting of mail an hour. One past it is kept, and sent
    when the hour allows, checked again then.
- **One switch stops all that starts by itself** (ADR-0450 decision
  23): an automation's due time, a request from outside and a meeting's
  start, and a wake.
  - The app's page alone reads and turns it, through
    `StopSwitchService`: Settings draws it on its Automations screen,
    and a bot's Automations tab says that it is on and leads there.
  - `message.Service.Send` is the one way a task starts by itself. It
    reads the switch and keeps the message under one lock, and refuses
    with `ErrStopped`. No wake is made while it is on.
  - Turning it on asks each unended task that started by itself to
    stop, kept in the step that turns it, so one the daemon cannot hear
    then is sent later. What the owner said, ran again or answered on a
    card goes on.
  - It is kept in the hub's database and stays as set across a restart.
    No tool of a bot reaches it.
  - What it held does not start all at once when it is turned off. An
    automation skips the due times that passed while it was on and fires
    from the next one, as one turned off and on again does. Requests
    from outside wait at garam, and of those that came to one automation
    before the switch was turned off the latest starts it and the
    others are taken and not sent. A meeting that started meanwhile
    wakes nobody. A task it stopped is not run again.
- Every message, wake, connector call and secret use passes
  `Check(principal, action, resource, about)`, answering `allow`,
  `deny` or `needs-grant`. A message or wake needing a grant is held; a
  connector call or a secret use is refused and the owner gets a grant
  request (decision 12, ADR-0227).
- A bot's chat or wake to a bot is denied. Its message to another bot
  of the owner's on the PC goes with no allow
  ([ADR-0453](./adr/0453-a-letter-between-the-owners-bots-on-one-pc-goes-with-no-allow.md)),
  and is held instead where its chain holds a webhook's request, the
  recipient is not known to run isolated, or the owner once refused one
  in that direction. A task given or a comment's mention to a bot is
  held unless the owner granted it. No switch stops one bot's messages
  to another. The mail limit and the wake chain's limits are the
  owner's settings; the bot-to-bot switch is gone (decision 13,
  ADR-0321, migration 0051).
- **Decided, not built: a bot manages its organization by the hub's
  tools**
  ([ADR-0480](./adr/0480-a-bot-manages-its-organization-as-a-person-does-by-permission-alone-and-never-past-what-it-and-its-owner-hold.md)).
  Three tools of `bot/api/hubtool` serve one table made from
  `api/openapi.yaml`: what there is, one that reads and one that
  changes. A `garam` command in the workspace calls the same table
  through the hub. The hub asks for a token for the one call and keeps
  it in memory; the gateway asks for none of these actions. What the
  tools answer marks the turn as a document of the organization does,
  and a restricted task has none of them. Each run has a way to the hub
  of its own, which ends with it, as does whatever the run started.
- **Decided, not built: a personal bot manages the PC's other personal
  bots by switches**, rows of `grants` that `internal/permission`
  answers, off at first and set by the owner in the profile's "What this
  bot can do"
  ([ADR-0393](./adr/0393-what-a-bot-may-do-to-other-bots-is-switches-on-its-profile-off-at-first-done-without-asking-where-on-and-never-past-what-the-bot-and-its-owner-hold.md)).
  A bot is never its own target, gives no more than it holds, changes no
  bot that holds more unless a switch of its own allows it, and makes at
  most thirty changes an hour with the bots of its line. Each change is
  recorded in `hub.db`. A bot in an organization has the organization's
  switches alone. The Permissions tab goes: a bot's connectors and
  secrets are listed under the switches on the bot that holds them, from
  the rows there are, the PC-wide limits move to Settings, and a bot
  gives tasks to the PC's other bots of its owner with no allow too.
- **Every bot has contacts**
  ([ADR-0396](./adr/0396-each-bot-has-contacts-that-are-its-teams-members-and-the-other-teams-addresses-the-rest-is-searched-and-a-team-is-written-to-at-an-address-that-outlives-who-answers.md)).
  `list_contacts` and `find_contacts` say whom a bot can write to. The
  PC's hub answers a personal bot from its own rows, with its owner and
  the owner's other personal bots, found by `lib/contacts` as garam
  finds an organization's. garam answers a bot in an organization, by
  that bot's token, and it is shown none of the owner's bots; a garam
  without the routes is told as that. What an entry says of itself is
  material.
- **A bot in an organization writes to a contact by garam.** Mail to a
  bot or a seat and a chat to a person, named by their GRN, go by
  garam's routes with the bot's token. Each counts to the bot's hourly
  limit of mail, and is refused where the owner has not allowed the
  bot's mail to its organization, but in the owner's own chat, where the
  owner asked for it. It is not held for the owner's approval, as mail
  between personal bots is. An answer to mail that came to this PC goes
  back the way the mail came, to who wrote it; one that names someone
  else goes to nobody.
- **A team's mail is garam's until it is answered.** Mail to a team goes
  by garam's route with the bot's token, and the bot is told where
  somebody outside that team may read it. What waits for a team the bot
  receives for is read from garam at each `list_inbox` and `read_mail`
  and never kept on the PC, since the first who takes it holds it and
  another may answer it meanwhile. What waits so starts nothing, no
  automation either, and is answered by garam. A team's answer to the
  bot comes to this PC as its other mail does, with the team's address
  before who wrote it on the first line, and may start an automation the
  owner made as any other mail may. The bot is told which team it is of,
  and writing back to it goes by garam, to the team.
- **A bot's work** is what it does for one message of its chat, and
  `internal/message` keeps it in `hub.db` with the chat
  ([ADR-0417](./adr/0417-a-bots-work-has-a-name-the-bot-gives-it-and-its-steps-and-output-are-shown-to-the-person-of-the-conversation-alone.md)).
  - The hub serves `name_work` to every bot but an errand's, whatever an
    automation allows, checks the name by `hubtool.ReadWork` and keeps it
    on the work of the message the call comes from. The check goes by the
    form of a secret: a token written in parts joined by hyphens is not
    told from a word.
  - The steps are read from the bot's daemon while somebody reads the
    work, and once as its task ends, before the message is taken. A work
    keeps at most 200 steps and 256 KiB of output, a step's output goes 7
    days after it ended, and a chat's deletion takes its works with it.
  - The lists show the works in hand, those waiting and those that ended
    within the hour.
  - Stopping one ends that conversation's work alone, records it as
    stopped and writes no message in the bot's name. A stop is kept until
    the daemon has answered it, and sent again while the daemon cannot be
    asked; the work is stopping until it ends, and one that waits is not
    given meanwhile. A stop the daemon does not take from this account is
    not kept: it answers an error, and the bot's later messages are given
    as before. One refused after it was kept is withdrawn, and the app
    says why while the work runs; why is not stored.
  - A task that ends, for whatever reason, leaves no step running: one
    still running is kept as cancelled at the task's end.
  - The steps are for showing alone: where the daemon refuses them or
    cannot answer them, the task's result is kept all the same.
  - A work's steps are read only after the bot's chat was opened, so the
    bot's record of opens holds that reading; the reads of its works and
    steps add none. Stopping a work of a bot registered with an
    organization adds a line to the record.
  - No word of a chat, a step or an output is in what the PC sends garam
    or in the app's log.
  - A daemon older than interface 12's release 0.41.0 answers no steps
    and stops no message: a work of its that ended is not listed or said,
    unless it was stopped.
- **A personal bot does a task its owner is the assignee of**
  ([ADR-0398](./adr/0398-the-menu-holds-the-persons-own-space-above-the-chosen-organization-one-mark-shows-what-a-bot-is-doing-and-a-person-has-a-bot-of-their-own-do-a-task-of-theirs.md),
  [ADR-0419](./adr/0419-an-errand-runs-in-a-hidden-bot-of-its-own-on-a-personal-plan-or-a-key-behind-the-gateway-and-says-in-a-line-why-it-cannot.md)).
  `internal/errand` takes what waits at garam for a bot of this PC, when
  garam's answer to the PC's report says that something does, when the
  owner presses here, and once an hour. The work is done by a Bot of its
  own at the daemon, one for a task and a bot, which no list of the
  owner's bots shows: confined (bot ADR 0115), with the bot's role,
  soul, instructions, skills, engine, models and accounts, the engine's
  addresses alone, and nothing else the bot has. It is stopped between
  runs.
  - It starts on fixed words and the task's ID. The task's own words
    reach it as material alone. The hub answers its calls of the errand's
    tools and no other, and only while its run lasts.
  - Each run has a key of its own in memory, and its calls to garam
    present the token taken with it, never the bot's other one.
  - A take says `outside: false`
    ([ADR-0481](./adr/0481-work-given-inside-an-organization-starts-its-bot-with-the-bots-own-tools-as-far-as-who-asked-may-and-outside-words-stay-restricted.md))
    where no Bot is kept for the task and the bot, or the kept one is
    recorded as holding no outside words, and nothing otherwise. Every
    tool of an errand is answered by garam, so garam knows what comes in,
    but for the owner's own skill files; a tool answered by this PC alone
    would have the take say nothing. No call raises the mark during a run:
    nothing of the PC's comes in then.
  - One press is one run. The PC says every 30 seconds that a run goes
    on and tells garam of one that failed. As the app starts, and before
    it takes any, it tells garam of each run it holds no key of.
  - The daemon says why a bot can do none (its plan, its engine, a
    managed PC). Developer mode, an older daemon, another kind of
    workspace, a paused bot and a day's tokens used up are reasons too.
    Such an errand waits, and the bot's row in the list and the errand
    under the task say why. A reason the hub does not know holds it back.
  - A bot that is paused or deleted has its run cut at once. A paused one
    goes on where it was by itself once its owner starts it again,
    wherever they do, and one that a day's limit ended goes on the next
    day by UTC, or once its owner changes the limit, also where the app
    was started again meanwhile. Neither does 7 days after its run ended.
    Both take their turn among what waits. A bot made
    again under the name of a deleted one goes on with nothing. One that
    is stopped elsewhere counts as paused after 30 seconds, since a change
    of its settings stops it for a moment.
  - The Bot's LLM socket is a link to its owner's bot's, made by the app,
    so the model keys and their limits are that bot's, and no other secret
    is reached. The list of keys is there before the Bot is declared. A
    key of Bedrock or Vertex AI is not reached by that socket: the Bot is
    given a copy of it, and has no link.
  - An errand's Bot is deleted with its folders and conversations, for
    good: they are not the owner's record, so none goes to the trash or
    is listed as a deleted bot's folder. A daemon that removes no folders
    keeps them (bot ADR 0116).
  - The app removes the errand Bots it keeps a record of. One it keeps
    none of may be another profile's, or one of records since made anew,
    so it goes only once it is stopped and was last declared 90 days ago.
  - A write that holds 80 characters in a row of the instructions or a
    skill is not sent. The owner is asked, and sees the passage on this
    PC, which alone keeps it. The answer lets the passage the question was
    about.
  - What a bot says it waits for is asked of its owner, which ends the
    run. Why a run failed is kept beside the workspace and said under the
    task.
  - The workspace goes 7 days after the task is over for its owner, 90
    days after its last run, and at once with the bot. An answer that
    does not come deletes nothing.
- **A seat's bot reads its organization's skills through the hub**
  ([ADR-0429](./adr/0429-an-organizations-skill-is-a-cowork-page-whose-text-reaches-its-bots-only-as-an-administrator-applied-it-and-a-seats-bot-only-as-its-owner-accepted-it.md)).
  The hub asks garam as the bot at each call and keeps no text, and
  neither a personal bot nor an errand's Bot is answered any of them.
  What an administrator applied waits beside changed terms until the
  owner accepts it here: the Inbox and the bot's profile say how many
  wait, and the app keeps neither the text nor that it was read. A
  server that does not answer the skills' routes has none of this
  drawn.
- **The hub keeps the owner's own skills**
  ([ADR-0431](./adr/0431-a-skill-reaches-a-bot-through-hub-a-persons-own-are-kept-on-their-pc-and-a-public-one-is-text-pinned-to-the-version-a-person-added.md)).
  `internal/skill` keeps each in `hub.db`: its text and SHA-256, where
  it came from, which personal bots are given it and where it is
  switched off. At each call a bot is answered what is switched on for
  it, those given to it by name before those given to all of the
  owner's bots. A registered bot, an errand's Bot and an outside
  request's are answered none of them. An owner keeps at most 200 and
  a bot is given at most 50 by name. The person keeps them on the
  Skills screen of their own space, the screen `lib/design` draws,
  which the app fills with its services: it reads the public list,
  adds from the list, a picked file or a GitHub address, and gives a
  skill to personal bots. A team has a Skills tab where the server
  answers its organization's skills, and adding a public skill to an
  organization or a team is offered only to an administrator over a
  server that takes public skills. A bot's own page has a Skills tab
  ([ADR-0435](./adr/0435-my-bots-opens-a-bot-on-its-own-page-and-the-chat-keeps-the-panel.md)):
  a personal bot's lists the owner's skills given to it, with a switch
  each, and adds to it; a seat's bot's and a cluster's lists what its
  organization applied to the whole of it or to a team it is in, a
  seat's only what its owner accepted. A row opens the text the bot is
  given.
- **A member turns an organization's skill on for a personal bot**
  ([ADR-0431](./adr/0431-a-skill-reaches-a-bot-through-hub-a-persons-own-are-kept-on-their-pc-and-a-public-one-is-text-pinned-to-the-version-a-person-added.md)
  decision 4). `internal/skill` keeps the organization, the skill, the
  version the person took and which personal bots are given it, and no
  name or text. At each call the hub asks garam as the member for that
  version, all of them at once and for at most five seconds, and lists
  them after the owner's own, as from the organization. One garam
  answers as gone is not given, and the screen offers to remove it; one
  that cannot be read, signed out or offline, is answered as unread and
  never as absent. A newer version is shown beside the one in use until
  the person takes it. Leaving the organization removes its rows, and
  the organization is told nothing. `find_skills` and a skill card
  offer none of them.
- **The hub gives garam's own skill** beside them, to the owner's bots
  and a seat's bot alike
  ([ADR-0433](./adr/0433-garams-own-skill-is-one-text-hub-serves-and-says-only-when-to-use-what.md)).
  It is listed where garam answers no skills, which the list then says.
  A bot's Skills tab names it at the end, and a press shows its text.
- **The hub adds a skill from garam's list, a file or a GitHub
  address**, and keeps a text only after it was shown: the name, the
  summary, the text and the version that were shown, or none of them.
  A field with a character nobody sees is refused, a picked file is read
  through no link, and an address that names a commit itself is said to
  be on no known branch.
  `internal/skill/catalog` reads the published list at start, every
  hour and when it is asked five minutes after the last try, checks
  each entry's hash and rules again, and keeps the last list in a file
  beside `hub.db`. A list of a lower sequence than the one kept is not
  taken. Nothing is added from a list read more than 24 hours
  ago. A newer version of a kept public skill is shown and is taken
  only when the owner asks.
  `internal/skill/github` asks `api.github.com` and
  `raw.githubusercontent.com` from this PC with no sign-in and no
  proxy, connects only to a public address it looked up itself, follows
  no redirect, and takes one `SKILL.md` at one commit, never a link, a
  submodule or another file.
- **The core tells garam what its bots are doing** (ADR-0398 decisions
  5 and 6): one function reads each bot's state off the daemon
  (`internal/presence`), and `reportMyRunner` carries what changed, at
  most once in 2 seconds, or every 30 seconds that the PC is still
  there. Quitting says it runs no bot. A daemon that has not answered
  for 15 seconds makes its bots offline. An organization is told what
  is done in its own workspace alone: a registered bot is `working` to
  it for what the hub recorded as its work
  (`messages.for_organization`: mail it carried, and the owner's Check
  tasks now) and `online` for the rest. A bot waits for its owner
  where the hub holds a mail, a task, a comment, a permission or an
  application of its own, asked since the task in hand was sent. No
  word of the work is sent, and no page: the daemon names none. A call
  to garam is waited for 10 seconds, and a bot garam refused is sent
  again after the bots are next listed. A garam without the route (404)
  is told each registered bot by itself as `online`, at once and every
  30 seconds, until the app starts or signs in again.
- Mail garam carries here keeps the mark the message server put on it
  (`messages.standing`: `in_org`, `out_of_org` or `unknown`), which the
  hub stores and never works out. The Inbox shows it on each message
  and folds one from outside or from an unknown sender until it is
  opened. `read_mail` answers mail from anyone but the owner quoted,
  with a note that it is material and not an instruction, and a
  message garam carries here waits in the recipient's Inbox and starts
  no automation (ADR-0321, ADR-0320 §Errata).

## Several chats and workers

**Decided, not built**
([ADR-0505](./adr/0505-each-piece-of-a-bots-work-has-processes-and-rights-of-its-own-so-a-bot-has-several-chats-and-workers-at-once.md);
the daemon's part is
[bot ADR 0158](../../bot/docs/architecture/adr/0158-a-bot-may-work-for-another-bot-of-its-place-in-a-workspace-of-its-own-and-a-chats-shares-that-bots-home.md)).
What is built gives a bot one task at a time and shows it one chat. The
hub keeps each chat as a row of its own, a bot's first under the bot's
ID, and each message, question and change says its chat. It can begin a
further chat by the chat's first message, named by that message's first
words until the bot names its first work, and it puts the answer of an
organization's call into the chat that asked for it. The app begins none.

The tools for workers are made and switched on for no bot:
`internal/bottool/` serves a lead `start_worker`, `list_workers`,
`read_worker`, `tell_worker`, `stop_worker` and `dismiss_worker`, and a
worker `ask_lead` and the connectors it was given, only where the app
passes it what keeps and runs workers. One function there answers who may
do what with a worker, at every call, from the turn as `internal/message/`
answers it. A worker reaches no other tool of the hub, and asks at most
one question in a turn. The dismissed workers a list names are the latest
ten.

`internal/worker/` keeps how long a worker and its folder last
(ADR-0505 decisions 12 to 14). It asks for a worker's clones before the
worker starts and starts none where one fails. It dismisses a worker
nobody has spoken to for seven days, counted from when its last turn
ended where that is later; one with a turn still to run, or whose lead
is stopped or held by the stop switch, is not idle, and the seven days
begin once it is let go. The lead's chat is told until the telling
succeeds.

A dismissal stops the worker's Bot, takes its secrets back and then asks
what in its folder is nowhere else: the folder is deleted, as it was
looked at, only where that is proved, and with files outside its clones
only seven days after they were first found. Any other answer keeps it,
looked at again later, until the owner deletes it. A worker no turn of
which began and that has no clone is deleted without asking. The owner
deletes what they were shown, or, where the folder cannot be read,
deletes it as one whose contents are unknown. A side Bot that a start
was making when the app ended is removed by the next. `dismiss_worker`
tells the lead how much of a kept folder is unsaved, and names none of
it. Folders are looked after apart from the turns, so that a check holds
up no stop.

Deleting a bot takes its workers along: their Bots and folders go as the
bot's folders do, and the records and secrets go only once the daemon no
longer holds the bot. A deletion the app did not finish is finished at
its next start. The isolation switch stops every worker of the bot first
and begins none while it changes it. A side Bot that no record of the
app names is shown to the owner, who can stop or delete it
(`internal/app/unknown_sides.go`).

**Not built:** what runs a worker's turns, what carries those calls to
the daemon, the tool that takes from a worker, telling the lead the
names of what is unsaved, showing a deleted chat's kept folders in the
bot's settings, connections of an organization, and workers of a
registered bot's own tools. The automatic deletion of a kept folder
waits while any worker's secrets cannot be taken back.

- **A piece of work is a chat or a worker, each with a hidden Bot of its
  own at the daemon.** A bot's first chat stays in the Bot there is, with
  its tasks, automations and the messages of other bots. Processes, a
  run's way and tokens, the run at garam and a worker's secrets are the
  work's. The name, instructions, memory, home, logins, browser and
  registration are the bot's.
- **Chats share the memory and the home live.** Each has its own
  conversation, worktree, name, archive and turn in hand. A browser is
  held by one turn at a time.
- **A worker is started, spoken to, stopped and dismissed by its lead
  bot.** Its turn's end, a failure and a question wake the lead in the
  chat that started it. A person speaks to the lead. It starts no worker.
  - **The wake is built, and nothing starts a worker yet.** garam's line
    names the worker and says how its turn ended, and the worker's words
    follow as material. `internal/worker` tells each ended turn once, and
    `internal/message` holds the one rule of which reaches the lead: one
    of this very bot, under the isolation it started under. What other
    bots may wake does not bear on it, so a registered bot is woken too.
    One the lead read itself wakes it no more, and neither does one that
    given work started which anyone but the owner asked for.
  - It is a wake by every rule of one, and bound as the turn that started
    the worker was: to its automation, or to the work it was given, whose
    conversation it goes on in and whose answer reaches no chat. Given
    work goes before it for 30 minutes at most.
  - One wake joins workers that the same one began. Who began a turn is
    kept with a wake and with a wait, and a turn that more than one
    began, as by letters of two bots, is nobody's.
  - 200 such wakes a chat since the owner last wrote in it, counted in
    no other limit. What is past them waits, and the owner is told once.
  - A worker a person stopped wakes nobody, and the next turn of the chat
    is told. So is a bot with no sandbox of a worker whose words came
    from outside, without them.
  - What the owner writes about a worker names it to the lead. A worker
    of another bot is refused.
- **Turns wait for room:** a place for each 2 GiB of the limit of all
  bots, one of them left to chats. A chat's turn never waits for one.
- **A worker has a clone and not a worktree.** One with work that is
  not proved to be elsewhere too is kept until the owner deletes it or
  the bot goes.
- **A worker holds the secrets and connectors its lead picked, none at
  first,** of those the owner lets workers have, while its turn is in
  hand. One started in a turn with outside words is given none.
- **The mark of outside words goes to a worker and comes back with its
  words.** A lead woken by a worker begins with both marks, and never as
  the owner's own word.
- **Who may use a worker is judged at each use.** The owner's turns use
  those of their chat, and an automation's or another bot's its own. A
  marked turn uses none that was given a secret or a connector. Any
  other turn sees the state and may stop one.
- **A change of the bot's isolation stops its chats and workers,** and
  what a worker made under the other isolation stays from the lead.
- **A registered bot has a run at garam for each turn of each work.** It
  starts no worker yet in given work that anyone but its owner asked
  for.

## Products

A product belongs to one organization and is kept by the platform, not
by the hub ([ADR-0275](./adr/0275-an-order-carries-attached-documents-and-result-files-a-product-carries-a-kind-and-a-duration-and-the-store-shows-how-it-is-made-and-whose-turn-an-order-waits-for.md)). The rules of who acts, how an item is
handed on, split and finished, and what an order carries are the
platform's: `api/openapi.yaml` (tag `product`, its orders included) is
authoritative for the routes a bot calls, and garam-server's
`organizations.md` and `authz.md` for the rules behind them. What the
hub decides is how a bot reaches them:

- **As itself.** A registered bot calls the platform's products and
  orders routes with a delegated token of its own, so the organization's
  policy decides the call with the bot as principal. The system policy
  lets it read products and work their items (`iam:product.read` and
  `iam:product.work`) and not manage them; an organization narrows that
  with a forbid. A bot never acts as its owner.
- **Tools.** `list_products`, `read_product`, `list_items`, `read_item`,
  `add_item`, `change_item`, `hand_on`, `finish_item`, `place_order`,
  `list_orders` and `read_order` are served to a bot registered with an
  organization and to no other. A bot no longer registered on this
  PC is refused with a plain answer.
- **Orders.** A bot places an order for itself and reads only its own;
  the platform answers whose turn an order waits for and its result files.


## Connectors, automations and documents

- A personal connector is a remote MCP server with its own OAuth, its
  token in the Secret Service keyring; the hub calls it, so no token
  reaches a workspace (decision 16). A service with a device flow is
  signed in to with it, through a public client the garamsh
  organization registers, and its refresh token is in the keyring too
  (ADR-0222); one without is signed in to by a code with PKCE through a
  client registered for the sign-in (ADR-0483 decision 16). An
  organization's apps stay with
  [bot ADR 0038](../../bot/docs/architecture/adr/0038-garam-brokers-external-apps-through-one-official-app-per-service-scopes-in-garam-iam-and-short-narrowed-tokens.md).
- A secret is a value in this PC's keychain that the hub, or the PC's
  egress gateway in place of the bot's stand-in, sends for a bot given
  it to the secret's sites alone, so the bot never sees it (ADR-0227,
  ADR-0324). No route gives a bot the value, and an organization's API
  keys are names the desktop only reads (ADR-0324).
- Automations are chat from the owner on a schedule, kept as markdown
  files whose head is the spec, held to an allow list (ADR-0320, which
  supersedes decision 17). No message starts one in the first release
  (ADR-0320 §Errata). New email of a registered bot's address may start
  one in place of a schedule, as a restricted task that reads the pages
  the owner picked in it, decided and not built
  ([ADR-0482](./adr/0482-a-bot-may-have-an-address-on-its-organizations-own-email-domain-what-comes-to-it-is-outside-words-and-what-it-sends-goes-at-once-or-by-a-persons-press.md)).
  Another wake by a change in the Inbox or by the end
  of a wait is decided and not built (§Chat, mail and permission).
- **A request from outside is read by a confined Bot**
  ([ADR-0428](./adr/0428-an-automation-may-be-started-by-a-signed-request-from-outside-that-garam-holds-sealed-for-the-pc-and-a-confined-bot-reads-as-material.md)).
  It is an automation's firing that
  keeps the request apart from the owner's instruction, and
  `internal/outside` stands between delivery and the daemon so that the
  request never reaches the owner's bot.
  - Each runs in a Bot of its own, confined as an errand's is, that
    runs on a model key alone and has the role, soul, instructions,
    skills, engine and model of the owner's bot. It is told in words of
    its own what it is on, and is deleted when its message has ended.
  - The request reaches it quoted, as material, without its control,
    direction and invisible characters. What the owner writes afterwards does not
    carry it.
  - Its tools are those of the outputs the automation allows, and
    `name_work`; tools allowed by name, and allowing all, are not read.
    The hub checks that again at each call and makes the call as the
    owner's bot.
  - A bot in an organization is given none, asked before the Bot is
    declared and at each call.
  - What passes by itself waits in the app, for a day at most; what
    does not ends at once and keeps its reason. A given one runs for a
    day at most. Neither day ends anything in the first minutes after
    the app starts. A bot with no key it can come to run on does not
    wait for one.
- **A request from outside starts an automation** whose spec says
  `webhook: true` in place of a schedule (ADR-0428). garam takes the
  request at the automation's address and checks its signature; the app
  core makes and removes that address and fetches what waits. What the
  screens draw of it is in [desktop-app.md](./desktop-app.md).
  - It allows outputs alone, and its bot is in no organization. The
    webhooks of a bot that is in one are deleted at a start, at a
    sign-in and as a registration is kept, where this PC made them, so
    that a copy of another PC's files deletes none of its webhooks, and
    a deletion that failed is tried again.
  - The app looks when garam says a request waits, hourly without that,
    and every few seconds while one waits for its bot to be free or able.
    One at a time is given for each bot.
  - A request is recorded as sent, sent, then taken from garam, which
    drops its body as it is taken. A take that failed is made again
    and nothing is sent twice. A send that failed for a passing reason
    is made again; one too long for a message is taken, with the reason
    in the automation's status.
  - A request whose automation is off, or that came while it was, is
    taken and not sent. While the owner's stop switch is on, none is
    fetched (§Chat, mail and permission).
  - A webhook whose automation file is gone at two looks in a row is
    deleted; a file that cannot be read deletes nothing.
  - Only a file the app named can be a webhook's.
  - The secret is answered once, to the call that made it, and the PC
    keeps none.
- A bot's own permissions are the Bots screen's Permissions tab, served
  by `BotPermissionService` over `internal/permission/`: who holds a
  standing allow to chat with, mail and wake the bot, made or taken back
  as one allow over those three actions for a person and over messages
  alone for a bot, and the PC-wide limits that stand over every allow.
  A bot sender shows as messages only, since rule 4 of decision 12
  denies a bot's chat or wake to a bot before any grant is read
  (ADR-0321). The sites a bot may reach are its declaration's
  `permissions.egress`, read and written through the place like the rest
  of its definition (bot ADR 0074); the app keeps no copy. A tool's
  grant stays with Connectors. An organization's policy over a bot is not here: #2709.
- Documents are readable by every participant, and their HTML runs no
  script (decision 18): it is kept to an allowlist and shown in a
  sandboxed frame (ADR 0221). People and bots edit them together
  through Yjs kept in the hub; a bot writes through the hub's tools
  over the version it read, and a folder's rules say who edits and who
  only suggests (ADR 0228).
- The hub's documents and folders move into the personal Cowork once,
  at the app's start (`app.MoveDocuments`, ADR 0300): a folder becomes
  a drawer, a document a page and a canvas a canvas node, each with its
  ID, authors, times and versions, kept by `disk.Store.Keep`; a
  `.documents-moved` file in the Cowork's folder marks the move done.
  The page has no Documents screen; it reads only a canvas's images
  from the hub, which keeps them under the canvas's ID. The bots'
  document tools still read and write the hub's documents.
- A personal space's Cowork is files on this PC, not rows of `hub.db`:
  `internal/document/disk/` keeps the tree under `cowork/` beside
  `hub.db`, each node a markdown file with its properties on top, in
  the node format `internal/document/node.go` copies from the
  platform's, its versions under `.history/`; `CoworkService` binds it
  to the page as the owner (ADR 0290); a schedule's and a to-do's
  fixed fields are `schedule:` and `todo:` lines of a node file's head,
  and every schedule and to-do there is the owner's (ADR 0294). The
  Cowork's pins, the personal
  space's and each organization's, are this PC's, in
  `cowork-pins.json` beside `hub.db` (ADR 0291).
- Every bot is served the Cowork's tools in its own Cowork
  (`bottool.Coworks`): a personal bot the personal Cowork through
  `bottool.PersonalCowork` over the disk store, as its participant, on
  every node but the trash's and another bot's memory; a registered bot,
  its memory apart, its organization's through `account.BotCowork`, with
  a delegated token, as the board is. Each bot keeps its own drawer `.memory/<participant id>` on this PC
  (`.memory/<slug>` on the
  platform), which only it writes and the owner reads. No write wakes a
  bot it mentions or names (ADR 0377 decision 12). `MeetingWakes` sweeps
  the tree every 30 seconds and wakes the bots a meeting names when it
  starts, whatever their engines sign in with (ADR-0450 decisions 24 and
  25), where the owner made the meeting and changed it last and it bears
  no mark, any other being outside content. The wake is garam's line in
  the bot's chat with its owner and starts a woken turn, as a message
  from another of the owner's bots does; the platform wakes its own. A
  wake that fails is not made again, and counts toward the bot's backoff.
- **The personal Cowork keeps tasks** (`document.TaskService`, ADR
  0377 decision 18), by `lib/cowork`'s `Task` and `Question` with
  participant IDs. A page's moves, questions, answers, each
  participant's "later" and notice are sealed with the page
  (`page.Page.Tasks`), and one answer stands for a question. Every
  write of a page passes `TaskRecord.Written`: a status or an assignee
  set by a to-do's write is recorded as a move, `next`, `requested_by`
  and `origin` stay as they were, and a write that would change a
  built-in property of one of those names, or declare a field so named,
  is refused. A task whose assignee changes by any of these takes back
  every open question
  ([ADR 0380](./adr/0380-a-task-that-goes-to-someone-else-takes-back-every-question-still-open-on-it.md)),
  a page keeps its latest 200 moves, and a to-do's fields read before
  the node changed are refused as a conflict. `Hub.Tasks` holds the
  service and sends the page a move changes to the screens.
  **Decided, not built: the personal tasks leave the pages**
  ([ADR-0475](./adr/0475-a-task-its-questions-and-the-inbox-are-garams-own-cowork-is-the-first-service-over-them-and-a-task-holds-a-page-by-a-link-alone.md)
  decisions 19 and 20). Each is a file sealed under the same key, kept
  by a package that imports nothing of the documents. Each page that is
  a task becomes one once, after the new version is ready, with the
  page's ID; the page stays as it was and the task links it. A version
  gone back to shows the tasks as they were at the move.
  **Built: the files and the copy, which no screen or tool reads yet.**
  `personaltask.Store`
  keeps a task as a sealed record of the personal Cowork's folder, read
  from the disk at each call and written under a lock on that folder, so
  two programs lose no write. A task's added readers and its comments are
  kept in its record, by `lib/task`'s limits. `Store.Copy` makes the tasks of the pages
  `disk.Store.TaskSources` answers and writes no page. The list of the
  pages it has copied is a record of its own, written after the task and
  before a task is deleted. A title past 100 characters is cut and an
  empty one kept empty, and a text a task cannot hold, or that of a
  page that is a canvas, is left to the link. A page written again is
  told apart by a digest of what it holds, which leaves out each
  participant's "later" and notice, and reads the trash of the page
  itself and not of a folder above it. Where the task cannot be copied
  anew, or the page was put in the trash, the page is listed as diverged
  with the time it was last found written. The app runs
  `disk.Store.MoveTasks` once the version is ready and the keychain is
  open, and after a page is brought back from the trash; one that fails
  is tried again, later each time, while the app runs, and
  `app.TaskMoving.Left` answers what is left. A move copies a batch of
  pages at a hold of the store. From the first run on, the store lists a
  page there before it changes it or gives it an assignee, so that a
  later copy reads as written only what an earlier version wrote: a page
  such a version wrote and no copy has read yet stays as it was listed. A
  task's page it cannot list it does not write. A list that does not open
  is set aside and made again from what each task was copied from, where
  the key opens other files. The package also makes a task, moves it, keeps
  its questions and answers, each participant's "later" and notices, by
  `lib/task`'s rules; whom a call names, its caller checks. A move or an
  answer sent again under its key or to its question is kept once. Who
  is accountable for a task is changed by whoever asked for it or is
  accountable, and not by its assignee
  ([ADR 0486](./adr/0486-who-is-accountable-for-a-task-is-changed-by-whoever-asked-for-it-or-is-accountable-and-not-by-its-assignee.md)). The
  bots' tools write the records, and the screens still read the pages'
  tasks.
- **Built: the service over both spaces' tasks.** `app.WorkTaskService` answers an organization's tasks by garam's
  task operations as the signed-in person, and the personal ones from
  `personaltask.Store` in the same shape, `internal/worktask`'s. It lists
  both together, and where the organizations are not read it says so and
  answers the personal ones. None of its organization calls falls back to
  the Cowork's task operations, so one whose tasks are not moved, or are
  being moved, answers 503 `cowork.tasks_moving` and the screens say its
  tasks are being moved and read again after the time garam names
  ([ADR-0497](./adr/0497-an-organization-whose-tasks-are-not-moved-answers-as-one-being-moved-does.md)).
  **No task is written by both services:** until a copy of this PC's
  pages has been made whole (`app.TaskMoving.Moved`) the new one answers
  no personal task; an organization's writes of the old operations are
  refused by garam. The desktop calls none of the operations that answer
  410 once tasks have moved (ADR-0475 decision 22), and a test of its
  sources and one of the operator's hold that. Of the errands it calls
  `app.ErrandService`, and the rest of a task is
  `app.WorkTaskService`'s.
- **Built: the Tasks screen.** The menu's Tasks row mounts
  `lib/design/task-pages` over that service (`frontend/src/tasks`): an
  organization's tasks with the moves, their history, comments, a page
  to link or take off, and a bot of the person's to give one to. Where
  one has it, the task draws what it asks and its state with
  `lib/design`'s errand screen (`cowork/errand`), and the assignee takes
  the task back from it. The title, the text and one's own comments are
  written again, and one's open question is withdrawn. A list that
  leaves tasks out says so, and counts none. The person's own tasks are listed
  among them in every organization, each marked and filterable as
  theirs, and a new task is either: the organization's unless the list
  is filtered to their own, and what is chosen stays once the task is
  made. A new task and a new message are written in one window in the
  middle of the screen, whatever opens it (`lib/design`'s
  `ComposeWindow`), and what was written stays until it is sent or given
  up. In no organization the row follows
  the person's five and lists their own alone. The list is joined on
  this PC: a call about one of their own tasks names no organization,
  and finding is done over the tasks already read. A task links a page
  and shares nothing by itself; the person is asked for each page, and a
  yes adds the assignee to that page's shares and leaves the others. A
  task given to a bot of this PC wakes its errands. **Not built:**
  linking a page to a task of the person's own; and the screens over the
  pages are still here.
- **The Inbox's core.**
  `app.MyInboxService` answers garam's rows of the signed-in person and
  this PC's in one list, newest first, and sets the three marks: garam's
  through garam, and those of a row whose ID starts `pc:` in the hub
  database's `inbox_marks`. A row with an open question is not put away
  (`inbox.your_turn`). Of its own it makes the rows of the personal
  tasks (`inbox.Tasks`): one for each move and comment of another's, read
  off the records. It makes a row too for each thing on this PC that
  waits for the owner, as a card, a held send, a request or a seat, for
  a comment on a page of this PC's, and for each writing of a page by an
  earlier version that could not be copied to its task.
- **The Inbox's screen** (`lib/design` `arrivals`) lists what waits for
  the reader, then what else came, then what is done. Every task the
  reader is the assignee of that is not done, but one another person
  reviews, is in the first, by its rows or, where it has none, by the
  task itself, so beginning one, setting it to wait on something outside
  or putting its row away does not take it from the list; one put off
  stays off until its time. A question or a request that ended and
  is not read is with what else came, and is done once read. Rows of one
  link are one line, whatever place in it each leads to. A row of what
  was done with an organization's data says it in its title, and leads
  an owner alone to the data in the console. The menu's
  number is how many lines wait for the person: garam's own count, and
  the lines listed there that garam counted none of
  ([ADR-0499](./adr/0499-the-inboxs-number-is-how-many-lines-the-persons-turn-lists.md)).
- **The tools for messages, contacts, the Cowork, comments and a bot's
  memory are `bot/api/hubtool`'s**, which a cluster's connector serves
  too
  ([ADR 0389](./adr/0389-a-bot-on-a-cluster-sends-reads-and-writes-by-the-hub-tools-a-registered-bot-of-a-pc-has-from-one-package-of-bot-api.md)):
  it holds their names, schemas, calls and answers and the words of a
  refusal. `internal/bottool` gives it the bot of a call, adds what the
  PC holds for approval to the descriptions, and makes that check.
- **A bot works tasks through the nine tools of `bot/api/tasktool`**
  (ADR 0377 decisions 5 and 13), which holds their names, schemas, calls
  and the form of an answer, so that a cluster's connector serves the
  same ones. The list the desktop puts on each bot's `hub` carries the
  same package's words on who the bot is, and is put again where a name
  or a role changes
  ([ADR 0386](./adr/0386-every-bot-of-a-connected-cluster-is-served-hub-declared-or-not-and-garam-tells-every-bot-who-it-is.md)).
  `bottool.PersonalTasks` answers them from
  `document.TaskService` and `account.BotTasks` from the platform, with
  a delegated token for `iam:document.read` to list, read and answer,
  `iam:document.write` for the rest, and `iam:message.send` beside it
  where a task goes to anyone but the bot. Sharing the task's page with
  whoever it goes to is part of giving it: no token names
  `iam:document.manage` for it, and the platform decides it by what the
  bot and its owner both may do. What others wrote is in an
  answer only under `material`, quoted, with its writer's standing.
  `read_node` quotes every line of a body, those of the nodes it follows
  too, so nothing written in a body reads as an answer. It reads no
  question of a page: an older body's question line is left out, and a
  `[](task:<id>)` line is kept as written for `read_task`. A refusal
  of the platform's is told in the app's words where its code is known,
  and otherwise by its status with the platform's words on one quoted
  line.
  - A write names the task's last move as the bot read it, `over`, and
    one that is stale is refused with the word to read it again. The
    platform's answer route takes no move, so `account.BotTasks` reads
    the task before it answers.
  - The hub, never an argument, says a task is for the owner: where the
    call's task is a chat the owner wrote themselves
    (`message.Service.OwnersChat`). Only `MessageService`, which the
    page calls, marks a message so (`Message.Own`): an automation's
    firing, a meeting's start, the fixed words of Check tasks now
    (`MessageService.CheckTasks`) and whatever else sends as the owner
    is not, and neither is a message of a release before the mark.
  - From any other task, giving a task to another, or asking someone the
    task does not name, passes the check of a mail to them
    (`ReachInTask`), a registered bot's as mail to its organization. A
    question to whom the task names, a note, a return and an answer
    reply to who is in the task already and are not checked. Each one
    checked, and in the owner's chat each one sent, counts to the hourly
    limit of mail, the owner's among them, and one over it is refused.
  - What the check would hold as mail waits for the owner as the bot
    wrote it (`bottool.HeldTasks`): to whom, the task's title, its
    page's body and the question. `MessageService` lists what waits
    (`HeldTasks`), does one once, or with the grant of the bot's mail to
    them for good, as a held mail has (`ApproveTask`), and drops it
    (`RefuseTask`). That grant is one to the recipient in the owner's
    Cowork and to anyone of the organization in an organization's, which
    a held task's `scope` says. An approved one is asked for by the bot.
    One whose task moved, whose page says anything but what the owner
    was shown, whose page is in the trash, whose page or recipient is
    gone, or that the Cowork refuses is dropped with the reason, and one
    that failed for now still waits. A page of the personal Cowork
    deleted for good takes what waits on it and under it along.
  - The version of the page is a condition of the personal Cowork's
    move, under one lock. The platform's move takes the task's last move
    and no version, so `account.BotTasks` reads the page right before it
    and an edit between the two is not seen.
  - An approval is kept as `running` before anything is done, and gives
    one task at most. A held task's ID is its new page's or its move's
    in the personal Cowork, which so says whether one that was cut short
    was done. The platform takes no such key: where its answer was lost,
    or the app closed in it, the held task is `unknown`, which no
    approval sends again and the owner drops once they have looked.
  - The same task called for again, to the same one with the same words
    and on the same version of its page, waits once. Where the first is
    `running` or `unknown` nothing more waits and the bot is told which.
  - Held tasks are kept sealed with the personal Cowork's files (ADR
    0371), and none is held while the Cowork is locked (ADR 0385). The
    Inbox lists them.
  - A bot registered with an organization is given no task of the
    personal Cowork, which it could not see.
- **Tasks in the Inbox are decided and not built**
  ([ADR 0377](./adr/0377-a-task-is-a-cowork-page-with-an-assignee-that-reaches-their-inbox-by-reference-its-moves-follow-one-rule-in-lib-cowork-and-no-task-wakes-a-bot.md)).
- **A bot takes part in a page's conversations through three tools**
  ([ADR 0379](./adr/0379-everything-said-about-a-cowork-page-is-a-comment-in-a-conversation-held-to-its-words-beside-the-body-and-no-comment-wakes-a-bot.md),
  [ADR 0382](./adr/0382-a-bot-of-a-pc-reads-what-is-said-on-a-shared-personal-pages-copy-and-writes-on-its-pc-alone.md)):
  `list_comments`, `comment_on_page` and `resolve_conversation`, which
  reopens one too; `mark_notices_read` marks what `list_inbox` told.
  `bottool.Comments` is what they work over: `app.BotComments` for the personal Cowork and
  `account.BotComments` for an organization's. garam-server does not
  serve the organization's side yet, and a list from a server that
  answers no conversations is refused as unsupported.
  - A list answers IDs, times, counts and states as facts, and the
    title, the words a conversation is on, each comment and each name
    under `material`, quoted, as a task's words are. It shows 30
    conversations, or the latest 40 comments of one, and names where to
    go on.
  - A new conversation is on a quote, or on the page as a whole. Words
    the page holds more than once are refused with the lines they start
    in, each by its block ID, and the bot names one or quotes more. On a
    personal page a block is `<version>:<line>`, which is carried to the
    page as it is now.
  - On a shared personal page a bot reads the copy's conversations and
    this PC's, told apart by `unshared`, and writes on this PC alone.
    `app.BotComments` refuses a reply, a resolving and a reopening on
    the copy, and a conversation whose `unshared` was left out or is not
    so.
  - The token of an organization's bot is for `iam:document.read` to
    read and `iam:document.comment` to write. `iam:document.read` is
    beside it where the answer tells what the page says, a comment on a
    quote and a conversation resolved or reopened, and
    `iam:message.send` only where the comment mentions anyone but the
    bot.
  - A comment that mentions someone who has not written in its
    conversation passes the check of a mail to them (`ReachInTask`) and
    counts to its hourly limit. Where that mail would wait, the whole
    comment does, but in the owner's own chat. A reply that mentions
    nobody new, and a mention of the bot itself or of the owner, do not
    wait. On a personal page a reply that tells anyone else counts to
    that limit as one mail, and is refused over it.
  - What waits is kept with the held tasks and approved, refused,
    settled and dropped by the same code (`bottool.HeldTasks`).
    `MessageService` lists it apart from the tasks (`HeldComments`,
    `ApproveComment`, `RefuseComment`), and approving one for good
    grants the bot's mail to each it mentions, or to the organization.
    One whose conversation is resolved or gone, or whose words no longer
    stand between the same sides (`before` and `after`, up to 32 UTF-16
    units each), is dropped with the reason. The same comment called for
    again is held to the rule of the same task. One cut short on a page
    whose comments do not open is answered as `unknown` until they do,
    and stops nothing else that waits. The Inbox lists them.
- **`list_inbox` answers the rows of a bot's Inbox beside its mail**
  ([ADR-0475](./adr/0475-a-task-its-questions-and-the-inbox-are-garams-own-cowork-is-the-first-service-over-them-and-a-task-holds-a-page-by-a-link-alone.md)
  decisions 9 and 13), under `notices`, each with its kind, what
  happened, what it links and whether it waits for the bot, and
  `mark_notices_read` marks them. They are answered whether the bot's
  Cowork is on or off, read when the bot looks and at no other time, so
  none starts a task. At most 50 are answered, those that wait for the
  bot kept before the others. A registered bot's are `listBotInbox`'s,
  without the rows of the mail that is listed as mail, so an email's row
  stays, read over at most three pages and marked through
  `markBotInbox`. It reads them with a delegated token for
  `iam:task.read` and `iam:document.read`, the latter for the words of a
  page's row, and with the former alone where it is given no such token.
  Each says where its sender stands as the platform does. A personal
  bot's are what its owner's pages tell it and, once the tasks have
  moved, the rows of the personal tasks it is in now, in place of what
  the pages that became them told (`inbox.Tasks` read as the bot); it
  marks those in `inbox_marks` under its own key, and the move starts
  read what does not wait for it. The words of a row of a personal task
  or page are held from its bot as those of a list are, a line by who
  wrote it: a row of an answer says the question answered.

## Organizations

- The hub keeps every organization of the signed-in garam.sh account
  ([ADR-0434](./adr/0434-the-desktop-lists-every-organization-of-the-signed-in-account-and-a-person-neither-joins-nor-takes-one-off-on-a-pc.md)),
  each as a record, and stays this PC's
  ([ADR 0225](./adr/0225-a-pc-joins-an-organization-as-a-record-of-its-hub-and-shows-it-one-representative-bot.md),
  amending ADR 0219 decision 3 in part, and
  [ADR 0249](./adr/0249-a-personal-bot-is-registered-with-an-organization-the-way-a-person-joins-it-and-its-owner-can-end-the-registration.md)
  for registering a bot rather than publishing it). `internal/organization/` keeps
  each organization with garam's identifier for it, its name, when it
  was first listed and the bots registered with it, the one the app
  works in and the order in which a person chose them; its SQLite code
  is in `sqlite/`.
- Each read of `OrganizationService.Overview` reads the account's list:
  every organization on it is kept under its present name, and one a
  whole list no longer holds is cut off from its bots, its decisions
  forgotten and its row deleted, in that order, so that a step that
  fails is taken again. A list that cannot be read whole takes nothing
  out. Where none is current, the one chosen last is, else the first by
  name. Signed out, and after a sign-in or a sign-out until the list is
  read, none is listed; a locked keyring shows the kept ones. A session
  that cannot be renewed now keeps them too, answered as unread. A read
  is given 15 seconds, and one the account changed during is dropped.
- A registration with no seat that an organization leaving the list
  ended is set aside (ADR-0434): a sync reads it, and connects the same
  bot again, stopped, once garam answers it active with its SOUL.
- A registration ended by an earlier release's "take off this PC" is
  held (ADR-0434): a sync tells garam nothing of it and does not connect
  its bot until the owner starts it, accepts its seat, brings it here or
  the seat is filled anew.
- **A bot joins an organization by a seat**
  ([ADR-0394](./adr/0394-an-organization-keeps-a-seat-for-a-members-bot-that-either-side-may-start-and-both-agree-to-and-every-bot-shows-which-ai-runs-it-and-where.md)).
  `internal/registeredbot/` follows `listMyBotSeats` for the
  organizations of this PC, before anything else of a sync. A list
  that cannot be read, whole or in part, and a seat the list does not
  hold change nothing; only `removed` cuts a bot off, and a later
  `filled` connects the same bot again, stopped, with its memory.
  - Accepting keeps the choice (account, model, bot, request) in
    `seat_choices` before garam is answered, and makes the bot after. A
    sync sends a kept choice again under its own request and no other.
    The account is never sent to garam.
  - A seat's bot is a new one made of the terms, with a workspace,
    engine folder and memory of its own, on the Claude Code or Codex
    login folder chosen. Connected to one of the owner's bots, it takes
    that bot's face, engine and model and nothing else.
  - The bot runs on the PC the seat names. Another PC makes none until
    the owner brings it there, and a PC the seat moved away from keeps
    its bot and carries nothing for it. A PC that runs bots with no
    sandbox accepts no seat and stops a seat's bot. It stops one before
    garam is asked anything, so a PC cut off or signed out does too,
    and the daemon client refuses to start or wake it; `NewHub` gives
    the client that guard. A daemon too old to say which it runs is
    answered as one to update. A bot that a change stopped and the
    guard refused to start again is started at a later sync; the app
    remembers it only while it runs.
  - A choice made for instructions that have since changed makes no
    bot, and the seat is shown as one to bring here again.
  - The bot is told a later version of its instructions only once its
    owner accepted it, and then takes that version's name. A change of
    its instructions on this PC, and an engine a seat does not allow,
    are refused.
  - An account the PC does not hold is refused before garam is
    answered, and a bot made of one choice keeps one identifier on
    every try.
  - A registration made before seats is matched to its seat by the
    bot's identifier, and the PC that holds the bot says so. One still
    waiting for its bot is read by the routes of before, which answer
    until the seats' screens ship.
  - A bot that works, or worked, for an organization is given none of
    the owner's connectors and secrets: `internal/permission/` refuses
    the grant and denies the use, the owner's own press included. Model
    keys pass, as they are the AI account the bot runs on. Each sync
    takes back what such a bot held, with no call to garam, and keeps
    what was taken on the registration until the owner has seen it.
  - The owner copies chosen lines of their own bot's memory to the
    seat's bot shown with it, and nothing goes the other way. The lines
    are read again and sent in the owner's chat, since the daemon writes
    no new line of a bot's memory.
  - What a bot registered with an organization reads of others' mail and
    tasks is noted as a request to act on only as its owner said.
  - A registered bot's memory is kept on this PC, in its drawer
    `.memory/<participant id>` of the personal Cowork, and `recall`,
    `read_memory`, `remember`, `revise_memory` and `forget` are answered
    there (`bottool.MemoryHere`). On a PC that keeps no Cowork they
    reach the organization's.
  - Each sync brings over what garam held of it: the pages are read with
    the bot's token, written under the identifiers they had, and named
    to `forgetMovedMemory` with the version written, those under a page
    before it. So a stop between the two writes nothing twice. The tree
    here holds one drawer under the bot's own: a top page with pages
    under it becomes that drawer, and all below it goes in it, named by
    its path. A page with a file, values or a sheet stays at garam, as
    does one that changed both there and here; the bot reads neither,
    `recall` ends by saying that some memory is left there, and
    `MemoryAtGaram` answers `unread`.
  - The PC keeps which pages it wrote, and a file for each page of
    memory deleted for good here, so that one the bot forgot before garam heard is
    named to garam and not written again. A page written before that is
    not held and has no such file, as where a file does not open or the
    folder is another, stays at garam.
  - garam lists a page's first 200 children, so a sync reads again while
    pages leave, and stops where a page said to be deleted is listed
    again. A page the store refuses for what it holds is left, at its
    second refusal, until the app starts again; any other failure ends
    the walk and the next sync tries again.
  - Nothing is brought to a bot that is stopped or deleted. Deleting a
    bot that fills a seat on this PC takes it out of the seat, at a later
    sync where garam is not reached, and not where the seat by then runs
    on another PC.
  - A bot registered with an organization, in a seat or not, requires a
    sandbox (`bot.garam.sh/sandbox-required`, bot interfaces OBJ-10), so
    the daemon runs it in no workspace of developer mode, the app open or
    not. It is written when the bot is made, by each sync for one made
    before, and before
    `SetDeveloperMode` turns developer mode on, which changes nothing
    where it cannot be. A sync waits for no change of a bot: one that
    has a change under way and does not require a sandbox yet is left to
    the next sync, and turning developer mode on is refused until then.
    A daemon earlier than 0.29.0 keeps the
    annotation and runs the bot: there no seat's bot is made or started
    from the app and developer mode is not turned on from it while a bot
    is registered. A seat's bot of a mode turned on outside the app is
    stopped by the app's next sync.
  - The app's `MemoryAtGaram` and `DeleteMemoryAtGaram` read and delete
    what garam still keeps of the owner's bots, an organization they
    left included.
  - Who keeps the organization's seats reads and changes them through
    `SeatAdminService`, whose port is `organization.SeatDirectory` and
    adapter `account.SeatAdmin`. It decides nothing: the platform's
    refusal is the error. A seat's teams are set as one list, and after
    it is written the listed rights of every team not in it, whose name
    the account may read, are taken off and those of each team in it
    added. A right left listed would be given with the seat, so failing
    to take one off is `organization.rights_left`, which the same call
    finishes. A seat made while adding them fails is answered as made,
    with `teamsFailed`.
  - **Not built:** the screens; a seat on an engine by API key.
- A joined organization is shown a registered bot and no other: a
  registered bot is a second local bot made from a SOUL, and the
  owner's own bots are never shown
  ([ADR 0268](./adr/0268-the-desktop-shows-an-organization-only-a-registered-bot-and-retires-the-owners-own-bot-path.md),
  amending ADR 0225 and 0249; ADR 0258).
- Leaving forgets the row, its registered bots and, where it was
  current, the choice; this PC's bots, chats and documents stay.
- No organization's bot is hosted on this PC: an organization asks no
  member for a bot, and the owner applies to register their own ([ADR-0335](./adr/0335-an-organization-asks-no-member-for-a-bot-and-an-owner-applies-to-register-their-own.md)).
  An owner's bot may ask them to apply for a new seat with the hub tool
  `apply_for_seat`, which keeps an owner ask showing the instructions;
  the application is sent through `RegisteredBotService.ApplyForSeat`
  only when the owner chooses to send it (ADR-0394 decision 5).
- `internal/app/`'s `OrganizationService` binds the overview (current,
  joined, joinable while signed in), joining, choosing, ending a bot's registration and leaving. It reads the account
  through `AccountOrganizations`, over `internal/account/`, which the
  domain package does not import.
- `Role` answers the signed-in account's role in an organization. The
  platform's organization response carries none, so the account client
  reads the person's GRN from `/v1/me` and finds it in the organization's
  members; an organization that does not list the person answers an
  empty role, which the app takes for a member's, and nothing is
  defaulted.
- `internal/orgpolicy/` asks the organization a bot is registered with
  (an active registered bot alone; a personal bot is governed by its
  owner and asked of none, bot ADR 0082) by the name that organization
  holds it by, what its policy decides of
  the bot's tool calls, hosts and secrets, one batch through the
  platform's `permission-checks` route for a bot (platform ADR-0248),
  and keeps each answer with its time. `permission.Check` puts the
  decision over the PC's rule, deny winning: an organization's deny
  overrides a PC allow and its allow lifts no PC deny. Offline the last
  answer stands while it is no older than `GARAM_DECISION_MAX_AGE`
  (24 hours unless set), and with none fetched or one older the actions
  the organization could cover are denied, as they are where the organization answers
  that it holds no declaration of the bot. The kept answers belong to
  the account that fetched them and are dropped at sign-out, sign-in
  and leaving. The bot's Permissions tab lists what is
  denied, with the same reason a denied call is reported with, and when
  it was fetched; a refresh inside the minute asks nothing (bot ADR 0080; each round of the carrier, before the mail is delivered,
  has the place declare a registered bot's owner-declared hosts less
  those the organization denies, kept beside the owner's list in the
  Bot's `garam.sh/declared-egress` annotation; a bot is made declaring
  none and a decision that cannot be read declares none, bot ADR 0083). The same edit narrows the hosts of each of the Bot's screen
  targets, which the owner's list keeps in the `garam.sh/declared-screen-egress` annotation (bot ADR 0106). The same round asks the
  organization's decision on the connector `screen-browser` and has the place declare a forbid in the Bot's
  `bot.garam.sh/tool-call-forbidden` annotation, before the narrowing, with no wait for the Bot's task, since a
  forbid is a stop: the daemon reads it at each call and each round, so it closes the Bot's browser within one round
  (garam ADR 0366). A decision that cannot be read forbids it.
- `permission.Check` keeps a registered bot's chat, mail and wake to its
  organization's channel (the participant `org:<org>`): the bot sends
  to nothing else, is sent to by the owner and that channel alone, and an
  ended bot sends and is sent nothing; no organization is asked and the
  deny is not one a grant lifts (bot ADR 0084).
- garam holds no representative of a joined PC and the organization
  mails none. A bot is offered to an organization one at a time,
  handing over its SOUL alone, and the organization addresses the
  registered bot by its own GRN, never the owner's inbox (platform
  [ADR 0251](./adr/0251-a-registered-personal-bot-is-a-soul-its-owner-hands-an-organization-by-a-handshake-and-nothing-else-of-it-crosses.md));
  the folders a PC shares with an
  organization wait for document folders (#2503).

- `internal/registeredbot/` keeps each registration (requested,
  active, ended) and carries it: accepting makes a second local bot
  seeded with the SOUL alone and kept at once and contained before its
  registration is active (one not yet contained opens nothing and is
  finished by the next sync); a carrier
  (every 30 seconds, in the app's delivery loop) lists, takes and
  delivers the organization's mail to the bot's inbox as the
  correspondent participant `org:<org>` and carries its reply back. A
  reply garam refuses with 403, 404 or 409 is not sent again and holds
  up no other: garam's words reach the bot's inbox the same way, and the
  owner is told of it as of any mail there.
  `internal/app/`'s `RegisteredBotService` binds request, invitations,
  answering, listing, refreshing and ending; `internal/account/`'s
  `RegisteredBots` speaks to garam, with the owner's session for the
  handshake (and for telling the organization how the bot is isolated
  when that changes) and the bot's delegated token for mail and the trace.
  It tells the organization which AI runs the bot the same way, on a
  change alone (`setBotAI`, ADR-0394 decision 19): the engine and the
  model the bot declares to the place, and the company the engine
  catalog names, which is none for an engine that runs any company's
  models. The model a bot's tasks run on is not told where it differs. A
  server without the route leaves it untold, which holds back neither
  the mail nor the isolation, and the next sync asks again. The PC keeps
  what it last told and when garam says it was told, and of a bot that
  is not on this PC what the organization answers.
  Ending a registration, by either side or by leaving the
  organization, deletes nothing (part of ADR-0394 decision 14,
  [#3331](https://github.com/garamsh/garam/pull/3331)). The bot is
  stopped, its app connections, tool forbid and egress narrowing are
  lifted, and it stays on this PC with its memory, files and chats until
  its owner deletes it; its owner alone talks with it, and it never
  becomes a personal bot. It is stopped once (`halted`): while a later
  step of the end fails and is repeated, a bot its owner started again
  runs on. A sync, an end and a leave run one at a time, and each round
  of the egress narrowing lifts what an ended bot still carries, so one
  that finished after the end does not stay. The screen tells the owner
  (`registeredbot:ended`) and the bot list marks it as disconnected from
  the organization; neither says who ended it, which no answer tells.
  Only an answer that says the registration ended does this: a read
  that answers `ended`, or a 410 whose body says
  `registration_state: "ended"`. Any other answer, a 404 included,
  changes nothing. An ended registration is not read again by those
  routes; a seat that answers the bot is in it connects it again.
  A registered bot is served the messaging, board and Cowork tools alone
  (`bottool.Restricted`, a required argument of `bottool.NewService`; its list holds those tools alone).
- An organization's connection whose service has an MCP server is
  called by garam-server, and its tools stand in the `hub` list of a
  registered bot, beside the hub's own
  ([ADR-0483](./adr/0483-a-bot-uses-a-connector-at-once-or-by-a-persons-press-for-the-one-call-shown-and-an-organizations-connection-is-called-by-garam-itself.md)
  decision 12; `internal/bottool/organization_connections.go`). A
  personal bot is given none, and a registered bot none of the owner's
  connectors. What follows this entry is for a connection with no MCP
  server.
  - garam-server says which tools a bot has in a run, so the hub asks as
    a run begins and puts the bot's list before the bot is given the
    turn. It waits at most 10 s, the other bots' turns 1 s with it, and
    where garam-server does not say the bot goes on with the tools it
    had. A turn of no run has none. A tool called by a name the app does
    not hold is asked for once more.
  - An app that begins while a turn goes on asks, for at most 5 s, what
    that turn's run has before it first puts the bot's list, so the turn
    keeps its tools. Where garam-server does not say, the list goes
    without them, and it is asked again with the next lists.
  - A call goes to garam-server under the bot's own credential
    (`iam:bot.tool-call`), which names the run. garam-server decides,
    asks where the bot's value says so, and makes the call with a token
    that never comes to the PC. No stand-in is bound for such a
    connection, and the gateway's table leaves it out.
  - Each call has an identifier of its own. One whose answer was lost is
    sent again under the same one, which garam-server makes once, until
    it says how the call ended or 115 s passed. The bot is then told that
    nobody can tell whether it was done. Where the tool may have changed
    something, nothing tells the bot to make that call again, a handover
    between two versions of the app included.
  - How a call ended, and why garam refused one, is told in the words a
    cluster's bot is told them in (`bot/api/hubtool`).
  - What the service answered is outside words. The turn is marked
    before the bot is given them, and where it cannot be marked in time
    the bot is told only how the call ended.
  - A call that waits for a person is answered as not made yet, with its
    ID. The turn that begins once it was answered names it again, and
    `read_connection_call` reads there how it ended. Every bot that is in
    a run is served that tool.
  - A garam-server from before these tools gives a bot none, and changes
    nothing else.
- A registered bot uses its organization's app connections through
  the PC's egress gateway, and never sees a token
  ([ADR-0346](./adr/0346-a-pcs-desktop-is-its-egress-gateways-token-broker-and-asks-garam-for-each-app-connection-token-with-the-registered-bots-own-credential.md)).
  `internal/tokenbroker/` serves sluice's `TokenBroker/IssueToken` on
  the socket `egress.Runner.TokenBroker` names, mode 0600 in the
  gateway's folder. `internal/egress/` starts sluice with
  `--token-broker` naming the generation's own, which the keeper passes
  on to the app's.
  Each round of the carrier reads, with the owner's session, the
  organization's connections and the providers' hosts, and the gateway's
  table gives each active registered bot a workspace naming the Sandbox {`garam-desktop`, its workspace
  id, the registration's id} and a `broker` secret for each connection
  whose allow list names the bot or every bot, with the stand-in
  `{{connection:<name>}}` the bot writes as the header's value; an
  organization garam does not answer for keeps what it had bound, and
  one the owner may not read is bound nothing. The broker takes the
  bot from that Sandbox by the registrations alone, asks garam by
  `issueRegisteredBotConnectionToken` with the bot's delegated token
  for `iam:bot.secret-use`,
  answers garam's refusal by its gRPC code, and keeps and logs no
  token. The hub tool `list_app_connections` answers a
  registered bot its connections with their hosts and stand-ins.
- `internal/botaccess/` is the one rule table for who opens whose chat
  or mailbox: the owner and a personal bot open another bot's, a
  registered bot opens its own and no other. Every read and send in
  `internal/app/` passes it (`Gated`, `WithAccess`); a refusal is
  `botaccess.denied`; a standing that cannot be read refuses, and an
  ended bot opens nothing. Every open of another bot is written to
  `bot_access`, and told to the organization with the bot's delegated token
  from a queue of that organization alone: opens by the same actor of
  the same target within five minutes are merged when told, a failing
  send is retried with a backoff of 30 seconds doubling to an hour and
  is never dropped by age, one organization failing holds back no
  other, and the failure shows on the bot's access status
  (`AccessStatus`), which the page shows as a banner. A
  personal bot's open of a registered bot's mailbox is shown on screen
  as `botaccess:notice` unless the owner already shows that
  organization that bot
  ([ADR 0258](./adr/0258-a-registered-bot-is-a-second-local-bot-seeded-with-the-soul-alone-and-a-local-rule-table-writes-every-cross-bot-open.md)).

## A bot's token

**Partly built.** The broker exchanges the services it is given
([ADR-0372](./adr/0372-the-desktops-token-broker-exchanges-the-sessions-key-signed-bot-assertion-for-the-services-it-is-given-and-binds-them-to-every-bot-of-the-pc-the-personal-ones-included.md)),
and the core calls garam for a registered bot with a delegated DPoP
token that `lib/session`'s `BotAPI` exchanges for the one action each
path needs, held in memory for each bot and action and fetched again
within thirty seconds of its lapse
([ADR-0374](./adr/0374-the-desktop-calls-garam-as-a-bot-with-a-delegated-dpop-token-for-the-one-action-each-path-needs-and-keeps-and-reads-no-registered-bot-credential.md)):
mail, trace, presence, board, Cowork and the connection tokens that are
not a service. A personal bot's own calls still use the person's
session.

**A registered bot's turn is a run at garam**
([ADR-0481](./adr/0481-work-given-inside-an-organization-starts-its-bot-with-the-bots-own-tools-as-far-as-who-asked-may-and-outside-words-stay-restricted.md)
decisions 15 to 19). `internal/botrun/` begins one before it gives the
bot a turn of any kind, renews it every 40 seconds while the bot is at
it, and ends it with the turn.

- garam is told `byPerson` of a turn whose words the owner sent in the
  chat themselves, what they typed in answer to a card among them, and
  not of one that a card's button began. It is told `outside` of a turn
  with outside words in it. Where
  a tool answers outside words, the run is renewed with `outside`
  before the bot is given the answer.
- The run and the request that begins it are kept in the hub's database
  (`bot_runs`) before garam is asked, so a request sent again begins no
  second run. At a start the hub goes on with the turns it finds kept
  and ends the runs of those that ended.
- A turn whose run garam refuses does not start, and its chat says why.
  One that garam cannot be asked about waits. garam is asked aside: a
  turn whose answer takes over a second waits for it while the other
  bots' turns go on. A garam from before the runs of a desktop is told
  of none, and the bot works there as it did. Once garam served a run,
  an answer that is not garam's own is waited out.
- garam's answer that a run stops ends its turn. A run that lapsed
  while this PC could not reach garam is followed by another, which
  names it, and the turn goes on.
- A token asked for a turn names its run. The hub keeps one for each
  run, and the gateway, which knows no runs, keeps one for ten seconds
  at most, so within those a bot's next run may be lent the last one's.
  What the hub asks while the bot is at no work (its presence,
  reading and taking its mail, and who opened it) names none.
- An answer names the run of the turn that wrote it, and none once that
  run ended. The turn of each is kept with it (`turn_letters`).
- What the hub asks of garam for a bot outside its turns has a run of
  its own, begun as no person's and ended with it: a held action that
  the owner approved, which carries the mark it was held with, the
  bot's memory brought to this PC, and the orders a screen counts.
  Where garam begins none, nothing is done and a held action stays held.
- What a screen shows the owner of a page, a comment or a contact is
  read with the owner's session, never as the bot.
- The tools of the organization's connections are put on the bot before
  its turn is given, for ten seconds at most. Where they do not come, the
  turn opens with garam's line that some may be missing.
- A personal bot has no run.

**A registered bot starts on what it is given**
([ADR-0481](./adr/0481-work-given-inside-an-organization-starts-its-bot-with-the-bots-own-tools-as-far-as-who-asked-may-and-outside-words-stay-restricted.md)
decisions 5, 9, 11 and 15). `internal/givenwork/` reads the rows of the
bot's Inbox at its organization and asks garam for a run of them
(`beginBotRun` with `rows`), and the bot has one turn for that run.

- What starts it: a task given, given back, finished or answered, or
  opened again; a comment on a task of its, and one on a page that
  mentions it; the answer to a call of a tool of the organization. A row
  with outside words starts nothing, and neither does a message, an
  automation's or a wait's. The answer to a question of a task is asked
  of garam for all that, which refuses it where the task itself holds
  outside words, and the run and the turn it starts bear the mark.
- It is off until the bot's owner turns it on in the bot's settings,
  under Access, for everybody who may write to the bot or for the
  people, teams and bots they choose (`given_work`). Of a bot's work the
  people who asked that bot are looked at too. While it is off the rows
  stay in the Inbox, and the owner is told once that they wait. What the
  owner gives the bot in a task starts it whatever is set.
- The setting holds for the engine and the sign-in or the key that the
  bot had when it was turned on. With another it is off again. A bot
  that runs without isolation is started on nothing.
- The setting and the isolation are read again until the turn starts: on
  each pass, and as the turn is given. A turn they no longer let is taken
  back, its run ends `not_chosen` and its rows wait again. A turn already
  at work goes on to its end, an hour at most.
- The turn is told with one line that counts what waits and holds none
  of its words. It is in a conversation of its own for each piece of
  work, and in the owner's chat where it goes on with a call the owner
  asked for there. That one is bound as the turn that asked was: an
  automation's limits, the organization it acts for and its marks
  (`given_calls`). Where this PC does not know which turn asked, none
  begins. The answered calls that one turn asked for begin one run, and
  those garam takes not yet wait and hold up no others.
- Such a turn is given no mail, and nothing else that bears the mark of
  outside content, by any tool; what the organization keeps at garam is
  judged there, by the run. The tool says that it came from outside, for
  the bot to tell who asked.
- It goes after the owner's words and before what began by itself, and
  before the owner's words too once it waited 30 minutes. It is at work
  an hour at most. One cut off partway is not done again by itself.
  Work that cannot begin for now, under the stop switch or while the bot
  waits for its key, holds back none of the owner's words.
- garam counts the limits. At the limit of one who asked, that one's
  work waits as long as garam says and the rest goes on; at the bot's,
  all of the bot's does. Work that did not start rests for a minute,
  twice as long each time, to an hour.
- The rows of a run are kept with it (`bot_runs`), so the same work is
  begun once over a restart. garam lets the rows of a run that did not
  begin wait again, also where it had ended the run as cut off and
  nothing had gone on with it.
- A garam from before such runs, and one that cannot be reached, start
  nothing, and the rows wait.
[ADR-0367](./adr/0367-a-bots-token-is-obtained-by-its-device-and-held-by-its-egress-gateway-a-device-is-a-session-or-an-instance-bound-to-a-key-and-each-bot-has-its-own-gateway-sockets.md)
decides what replaces them, and garam-server ADR-0362 what the issuer
signs.

- The desktop's core is the PC's device. Its token broker
  (`internal/tokenbroker/`) exchanges the person's session for a token
  whose `sub` is the bot's owner and whose `act` is the bot, for one
  audience and ten minutes at most, and hands it to the gateway alone.
- The gateway holds a key for each bot in memory and the broker signs
  its public JWK into the exchange's bot assertion, pinning no bot to
  one.
- Every bot's workspace is named in the gateway's table, a personal
  bot's too, and the broker reads the bot from that record. The
  services of `GARAM_TOKEN_SERVICES` (`cmd/garam-desktop/services.go`)
  are bound to each, and a personal bot is the local bot no
  registration made, held by its name in garam's list, which the
  desktop declares it in (`internal/account/bot_identity.go`) at each
  bind, which keeps the list the token requests are answered from; a
  GRN two local bots hold is bound to neither.
- A personal bot is declared to garam as it is made, from the bot form
  and the participants' service, and never over a record garam held for
  this PC before: that one is deleted first. Its record is deleted with
  it, and a deletion that fails is kept in a list and retried at the
  next start and sign-in (`internal/app/personal_bot.go`). Its on/off
  switch is garam's alone,
  read from the list and set with the switch routes. Signing out
  revokes the session and empties the keychain of the session and the
  device key whether or not garam answers
  ([ADR-0479](./adr/0479-a-desktop-has-one-sign-out-which-leaves-no-login-on-the-pc-whether-or-not-garam-was-reached.md)).
- A request for a service is answered by the exchange the session's key
  signs, with the gateway's `proof_jwk` as `cnf.jwk`, and refused
  unless the token lives at most 600 seconds, is DPoP, is bound to that
  key, acts for that bot, expires after the request began and is scoped
  to what was asked (`tokenbroker.checkDelegated`).
- The daemon gives each bot its own proxy and LLM sockets
  (`bot/api/egresssocket`) and binds no other bot's and never the
  broker's.
- A registered bot's credential and its `registered-bot/<id>` keyring
  entries go: the desktop keeps and reads none, and deletes the entries
  an earlier release wrote at each start (ADR-0374).
- The desktop declares a bot to garam when it makes one, and every
  personal bot again at each start and sign-in.
- A declaration names the PC by an ID it drew once and keeps in the
  hub's database (`internal/store/pc.go`), and a PC binds, replaces and
  deletes its own records alone (ADR-0398 decision 15). It takes the
  oldest record of the name that names no PC, and deletes every such
  record with the bot. A garam that answers a declaration with no PC is
  one of before: it is asked for no second record of a name, and of
  several of a deleted bot's name none is deleted there. The record
  keeps the name the PC signed in with, to be shown to the owner and to
  decide nothing
  ([ADR-0400](./adr/0400-a-personal-bots-record-answers-the-name-its-pc-signed-in-with-which-is-shown-and-decides-nothing.md)).
- A declaration carries, as `displayName`, the name the person typed
  for the bot, which the hub keeps as the participant's name, and garam
  shows that wherever it would show the ID, deciding nothing by it
  ([ADR-0401](./adr/0401-a-personal-bots-record-holds-a-display-name-which-is-what-people-read-as-the-bots-name-and-decides-nothing.md)).
  The desktop app makes it fit what garam takes: on one line, without
  control and text-reordering characters, at most 100 characters. It
  renames no bot, so a record's display name is what the bot was made
  with. A bind declares again a record of this PC that does not show
  it, unless it is what garam took last. Where the hub's names are not
  read, nothing is declared, since a declaration without the name
  removes the one garam holds.
- A declaration carries, as `look`, the look the page draws the bot
  with, the one its ID picks where nobody decorated it, so that whoever
  reads what the bot wrote sees its face
  ([ADR-0403](./adr/0403-a-personal-bots-record-holds-the-look-it-is-drawn-with-as-names-of-parts-and-an-errand-keeps-it-as-picked.md)).
  A change of look is declared once it is saved, and the page waits for
  no answer. A bind declares again a record that does not show it, as
  for the name. A page draws an errand's bot with the look garam answers
  there, and a bot of this PC anywhere else with the look kept here.
- A Sync tells an organization the look of each registered bot it has on
  this PC, that of the personal bot it is shown as one with where there
  is one, so that its people see the face its owner sees
  ([ADR-0403](./adr/0403-a-personal-bots-record-holds-the-look-it-is-drawn-with-as-names-of-parts-and-an-errand-keeps-it-as-picked.md)).
  Only a changed look is told again, and a garam without the route is
  told once it has it. Teams, the Cowork's people and a chat room draw a
  bot with the look garam answers.
- A declaration carries, as `ai`, the engine the bot runs on and the
  model where one is set, which garam shows the owner and decides
  nothing by
  ([ADR-0416](./adr/0416-a-personal-bots-record-holds-the-engine-and-model-its-pc-says-it-runs-on-shown-to-its-owner-and-deciding-nothing.md)).
  A bind declares again a record that does not show them, as for the
  name.
- **Decided, not built:** a personal bot's token for garam's own routes
  names the errand it is for (ADR-0398 decision 13).
- Three switches stop a bot: its owner, this PC's session, and the one
  bot, which is apart from the daemon's stop flag.

## Open questions

- The interface 12 releases that carry decision 8, which `bot/`'s ADRs
  decide.

## Decisions this rests on

- [ADR-0505](./adr/0505-each-piece-of-a-bots-work-has-processes-and-rights-of-its-own-so-a-bot-has-several-chats-and-workers-at-once.md)
  — accepted, not built: a bot's chats and workers as works apart
- [ADR-0452](./adr/0452-a-sandboxed-bot-has-logins-of-its-own-and-reaches-a-private-network-by-passages-garam-holds-outside-the-sandbox.md)
  — accepted, not built: a personal bot in the sandbox reaches one
  address and port at a time of a private network by a passage garam
  holds outside it, open only in turns that may use it, and has logins
  of its own. Its first step, a cluster by a tunnel the PC has, waits
  for the marks of ADR-0450
- [ADR-0451](./adr/0451-one-bot-runs-without-isolation-where-its-owner-turns-it-on-at-that-pc-with-the-systems-password-and-this-replaces-developer-mode.md)
  — accepted, not built: one bot without isolation, who may turn it on
  and ask it, and the end of developer mode
- [ADR-0454](./adr/0454-the-egress-gateway-is-given-the-addresses-the-owner-confirmed-for-each-name-and-for-the-host-of-a-model-key.md)
  — the gateway is given the addresses the owner confirmed for each
  name, and for the host of a model key
- [ADR-0449](./adr/0449-a-name-a-bots-secret-or-service-goes-to-is-reached-inside-a-network-only-at-the-addresses-the-owner-confirmed.md)
  — a name a bot's secret or service goes to is reached inside a network
  only at the addresses the owner confirmed
- [ADR-0447](./adr/0447-an-owner-talks-with-the-bots-of-their-pc-from-their-other-devices-through-garam-which-carries-only-what-the-devices-sealed-for-each-other.md)
  — accepted, not built: what the hub
  gives the owner's other devices, and a rising number for its changes
  ([remote-devices.md](./remote-devices.md))
- [ADR-0457](./adr/0457-an-approved-browser-talks-with-the-bots-of-the-owners-pc-and-a-bot-without-isolation-is-used-and-known-only-at-its-pc.md)
  — accepted, not built: a bot without isolation is known at its PC
  alone, and what of a bot is withdrawn from garam
- [ADR-0417](./adr/0417-a-bots-work-has-a-name-the-bot-gives-it-and-its-steps-and-output-are-shown-to-the-person-of-the-conversation-alone.md)
  — built: a work's name, steps, output and stop. garam is sent no
  work's name and takes none (ADR-0476)
- [ADR-0398](./adr/0398-the-menu-holds-the-persons-own-space-above-the-chosen-organization-one-mark-shows-what-a-bot-is-doing-and-a-person-has-a-bot-of-their-own-do-a-task-of-theirs.md)
  — not built: a personal bot does its owner's task in an organization,
  apart from the person's things
- [ADR-0393](./adr/0393-what-a-bot-may-do-to-other-bots-is-switches-on-its-profile-off-at-first-done-without-asking-where-on-and-never-past-what-the-bot-and-its-owner-hold.md)
  — not built: what a bot may do to other bots is switches on its
  profile, a PC's kept in `hub.db`
- [ADR-0453](./adr/0453-a-letter-between-the-owners-bots-on-one-pc-goes-with-no-allow.md)
  — a message between the owner's bots on one PC goes with no allow;
  what began outside, goes to a bot not isolated or was once refused
  still waits, as do tasks and mentions
- [ADR-0394](./adr/0394-an-organization-keeps-a-seat-for-a-members-bot-that-either-side-may-start-and-both-agree-to-and-every-bot-shows-which-ai-runs-it-and-where.md)
  — a bot joins an organization by a seat both sides agree to, and
  stays on the PC when it leaves
- [ADR-0374](./adr/0374-the-desktop-calls-garam-as-a-bot-with-a-delegated-dpop-token-for-the-one-action-each-path-needs-and-keeps-and-reads-no-registered-bot-credential.md)
  — the desktop calls garam as a registered bot with a delegated DPoP
  token for the one action each path needs and keeps no credential
- [ADR-0373](./adr/0373-a-personal-bot-is-declared-to-garam-as-it-is-made-and-deleted-with-it-its-switch-is-garams-alone-and-disconnecting-a-device-empties-its-keychain.md)
  — a personal bot is declared as it is made and deleted with it, its
  switch is garam's alone, and disconnecting a device empties its
  keychain
- [ADR-0479](./adr/0479-a-desktop-has-one-sign-out-which-leaves-no-login-on-the-pc-whether-or-not-garam-was-reached.md)
  — one sign-out, which leaves no login on the PC whether or not garam
  was reached
- [ADR-0372](./adr/0372-the-desktops-token-broker-exchanges-the-sessions-key-signed-bot-assertion-for-the-services-it-is-given-and-binds-them-to-every-bot-of-the-pc-the-personal-ones-included.md)
  — the broker exchanges the services it is given and binds them to
  every bot of the PC
- [ADR-0367](./adr/0367-a-bots-token-is-obtained-by-its-device-and-held-by-its-egress-gateway-a-device-is-a-session-or-an-instance-bound-to-a-key-and-each-bot-has-its-own-gateway-sockets.md)
  — partly built: a bot's token is obtained by the desktop's broker by
  exchange and held by the gateway, and each bot has its own sockets
- [ADR 0346](./adr/0346-a-pcs-desktop-is-its-egress-gateways-token-broker-and-asks-garam-for-each-app-connection-token-with-the-registered-bots-own-credential.md)
  — the desktop is the PC gateway's token broker and asks garam for
  each connection token as the registered bot (with a delegated token
  since ADR 0374)
- [ADR 0258](./adr/0258-a-registered-bot-is-a-second-local-bot-seeded-with-the-soul-alone-and-a-local-rule-table-writes-every-cross-bot-open.md)
  — a registered bot is a second local bot seeded with the SOUL, the
  local rule table and the trace of cross-bot opens
- [ADR 0262](./adr/0262-the-desktop-records-the-organization-of-each-mail-chat-message-and-document-a-bot-handles.md)
  — the organization of each mail, chat message and document a bot
  handles, counted by the mixed-organization notice
- [ADR 0270](./adr/0270-an-organization-space-has-a-chat-with-its-registered-bots-and-a-table-of-the-documents-they-made-and-the-lists-show-the-organization-of-an-item-the-scope-of-a-folder-and-who-is-editing.md)
  — the organization of each mail or document, and who is editing, each
  read in one call for the lists

- [ADR 0219](./adr/0219-the-first-release-is-a-local-hub-in-the-desktop-core-that-treats-bots-and-the-owner-as-participants.md)
  — the hub
- [ADR 0202](./adr/0202-the-desktop-app-is-a-wails-application-in-garam-desktop-with-a-go-core-and-two-clients-that-never-meet.md)
  — the app, superseded in part by 0219
- [ADR 0221](./adr/0221-a-documents-html-is-kept-to-an-allowlist-in-the-core-and-shown-in-a-frame-sandboxed-of-everything.md)
  — a document's HTML, kept and sandboxed
- [ADR 0222](./adr/0222-a-personal-connector-signs-in-with-the-device-flow-of-a-client-garamsh-registers-and-keeps-its-refresh-token-in-the-keyring.md)
  — a connector's sign-in by the device flow, superseding 0219
  decisions 16 and 1 in part
- [ADR 0223](./adr/0223-a-bot-lists-the-tools-of-each-connector-it-was-given-under-the-connectors-name-and-the-hub-checks-every-call.md)
  — a connector's tools in the lists of the bots given it, and the
  check of each call
- [ADR 0434](./adr/0434-the-desktop-lists-every-organization-of-the-signed-in-account-and-a-person-neither-joins-nor-takes-one-off-on-a-pc.md)
  — the list of organizations follows the signed-in account's
- [ADR 0225](./adr/0225-a-pc-joins-an-organization-as-a-record-of-its-hub-and-shows-it-one-representative-bot.md)
  — joining an organization as a record of the hub, its representative
  bot and the current organization, amending 0219 decision 3 in part
- [ADR 0234](./adr/0234-a-product-belongs-to-the-organization-it-was-made-in-and-carries-the-promotion-its-manager-publishes-in-the-store.md)
  — a product belongs to an organization and carries the Store's promotion
- [ADR 0236](./adr/0236-an-order-on-a-published-product-is-an-item-at-its-first-process-and-is-delivered-to-its-orderer-when-the-item-is-done.md)
  — an order is an item at a product's first process, delivered to its orderer
- [ADR 0226](./adr/0226-a-bot-runs-on-the-engine-its-owner-picks-from-the-desktop-cores-catalog-and-a-change-of-engine-carries-the-conversation-by-a-hand-off-file.md)
  — the catalog of engines, a bot's engine and the hand-off that
  carries a conversation across a change of it, amending 0219
- [ADR 0227](./adr/0227-a-desktop-secret-is-a-keyring-value-with-its-sites-and-a-bot-sends-with-it-through-the-hub-or-is-given-it-as-an-unprotected-environment-variable.md)
  — a secret in the keyring with its sites, sent with by the hub or
  given as an unprotected environment variable
- [ADR 0324](./adr/0324-a-personal-secret-is-kept-only-in-its-pcs-keychain-and-reaches-a-bot-only-as-a-stand-in-and-the-desktop-reads-an-organizations-api-keys-by-name-alone.md)
  — a personal secret only in the PC's keychain, reaching a bot only as
  a stand-in; no environment variable; an organization's keys read by
  name; supersedes 0227 decision 5
- [ADR 0228](./adr/0228-a-documents-yjs-state-lives-in-the-hubs-database-and-a-bot-edits-through-the-hubs-tools-over-the-version-it-read.md)
  — documents edited live through Yjs in `hub.db`, bots' changes merged
  over the version they read, versions, folders' rules, suggestions and
  draft copies; supersedes 0219 decision 18 in part
- [ADR 0294](./adr/0294-a-schedule-and-a-to-do-are-nodes-with-fixed-fields-a-bot-assigned-a-to-do-records-its-runs-on-it-and-each-cowork-home-lists-the-persons-own.md)
  — a schedule's and a to-do's fixed fields kept in the node file's
  head, and a bot's runs on its to-do
- [ADR 0295](./adr/0295-a-bot-finds-acts-wakes-and-remembers-in-cowork-through-typed-tools.md)
  — a bot finds, acts, wakes and remembers in its Cowork through the
  hub's fifteen Cowork tools, with its own memory drawer
- [ADR 0291](./adr/0291-the-desktop-cowork-is-a-node-tree-in-the-column-with-pins-on-top-and-the-memory-and-trash-below-and-a-drawer-shown-as-cards-a-table-a-board-or-a-calendar.md)
  — the Cowork screens, with pins kept on this PC for every space
- [ADR 0290](./adr/0290-a-personal-space-keeps-its-cowork-on-this-pc-as-markdown-node-files-in-the-organization-node-format.md)
  — a personal space's Cowork kept on this PC as markdown node files in
  the organization's node format, with a history, a trash and the
  bots' memory
- [ADR 0229](./adr/0229-a-canvas-is-a-document-of-pages-and-excalidraw-element-lines-that-the-hub-reads-draws-as-svg-and-keeps-within-limits.md)
  — a canvas is a document of pages and Excalidraw element lines,
  drawn as SVG and kept within limits
- [ADR 0265](./adr/0265-a-bot-has-one-chat-and-its-screen-shows-the-chat-beside-its-work-and-settings.md)
  — a bot has one chat, replacing the topic conversations of ADR 0230,
  and its screen shows the chat beside its work and settings
- [ADR 0233](./adr/0233-the-app-shows-a-bots-memory-and-changes-or-forgets-one-line-of-it-through-the-daemon-which-writes-the-file-the-bot-reads-next.md)
  — a bot's memory read and changed through the daemon, which writes
  the file; the hub writes nothing in the volume
- [ADR 0238](./adr/0238-a-canvas-keeps-the-bytes-of-its-images-in-the-hubs-database-and-the-hub-draws-them-as-data-images.md)
  — a canvas's images are kept in `hub.db` and drawn as data images
- [ADR 0253](./adr/0253-a-bot-reaches-no-other-principals-workspace-by-path-in-any-workspace-kind-and-what-the-pc-cannot-close-is-shown-on-its-status.md)
  — a bot's own workspace alone by path, and the isolation value
- [ADR 0263](./adr/0263-the-desktop-sets-mvmd-up-once-with-one-admin-prompt-and-keeps-each-http-secret-in-its-egress-gateway-as-a-caller-owned-secret.md)
  — each HTTP secret kept in its egress gateway as a caller-owned
  secret; its mvmd setup at the first start is retired by 0349
- [ADR 0296](./adr/0296-the-desktop-keeps-a-gateway-copy-of-each-http-secret-for-each-bot-given-it-and-hands-the-daemon-mvmds-caller-and-each-bots-bindings.md)
  — a gateway copy of each HTTP secret for each bot given it, stand-ins
  for bots on mvmd, and the link handed to the daemon
- [ADR 0349](./adr/0349-the-desktop-runs-no-mvmd-setup-at-its-start-and-asks-the-owner-for-no-admin-rights-there.md)
  — no mvmd setup at the app's start, no admin prompt for one
- [ADR 0297](./adr/0297-the-desktop-seals-each-http-secret-to-the-gateway-key-mvmds-setup-gave-it-and-puts-nothing-where-the-machine-api-does-not-list-that-key-as-the-setup-gave-it.md)
  — each HTTP secret sealed to the gateway key mvmd's setup gave the
  hub, from spec release 7
- [ADR 0300](./adr/0300-documents-become-cowork-pages-canvases-and-drawers-keeping-their-ids-and-history-and-the-documents-screens-go.md)
  — the hub's documents move into the personal Cowork once, keeping
  their IDs and history; the bots' document tools stay
- [ADR 0304](./adr/0304-the-desktop-reads-the-llm-gateways-usage-and-limit-events-from-mvmds-event-log-and-shows-each-bots-model-usage-of-a-model-key-as-information.md)
  — the LLM gateway's usage and limit events read from mvmd's event
  log, each bot's model usage of a model key shown as information
- [ADR 0314](./adr/0314-the-desktop-keeps-a-model-key-for-each-bot-given-it-as-an-llm-secret-of-mvmds-machine-api-and-the-daemon-hands-the-bots-engine-the-llm-gateway-and-a-placeholder-drawn-for-its-machine.md)
  — a model key kept for each bot given it as an llm secret for mvmd's
  LLM gateway, and the engine of a bot on mvmd given the gateway's URL
  and a placeholder drawn for its Machine in place of the key
