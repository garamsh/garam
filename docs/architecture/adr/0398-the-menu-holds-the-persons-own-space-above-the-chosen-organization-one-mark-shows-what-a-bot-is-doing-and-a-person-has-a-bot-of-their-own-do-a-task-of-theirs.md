# ADR 0398: The menu holds the person's own space above the chosen organization, one mark shows what a bot is doing, and a person has a bot of their own do a task of theirs

> Status: accepted, not built; supersedes in part ADR-0362 (decision 2's
> menu for each space), ADR-0365 (Bots as an organization's menu),
> ADR-0377 (decision 18's last sentence) and ADR-0373 (decision 1's
> deletion of a record by its name)
> Date: 2026-12-23

The owner's decisions of 2026-12-23 (sauce), drafted before the code:
the menu's upper part is the person's own and the same whichever
organization is chosen, a team screen takes the place of Bots, a status
is a green dot, a turning ring or a grey dot, and a task in the Inbox is
given to a bot of one's own by picking it. How garam-server keeps,
decides and answers is garam-server ADR-0395. What a bot of an
organization's seat is, is ADR-0394's (#3331, open when this was
written).

An **errand** is a task whose assignee has a bot of their own do it. The
screens never show the word: they say "내 봇에게 할당" ("Assign to my bot").

## Context

- **A person's work is in several organizations and their bots are in
  one place.** To have their own bot do what the Inbox holds, a person
  leaves the organization's tab for their own space.
- **A person's own space is an entry of the organization switch.**
  `shellMenu.ts` keeps it as the space `""` beside the organizations, so
  each menu row exists once for each space.
- **Nobody but the PC knows that a bot is working.** The daemon tells
  the desktop what a bot has in hand (`activity.current`), and the
  desktop reads the list every 5 seconds. garam is told `online` every
  30 seconds for each registered bot and has no word for working.
- **A personal bot can do nothing in an organization.** ADR-0377
  decision 18 gives it no organization's task, and garam's policy
  service refuses it as an actor (garam-server ADR-0368 decision 7).
- **garam finds a personal bot by its name.** A bot made on a second PC
  under a name the first PC uses deletes the first one's record
  (ADR-0373 decision 1).
- **A task's words are other people's.** Any writer of its page may
  change them, before the errand is given and after.
- **A bot may not run by itself on a subscription** (ADR-0377
  decision 12).
- **An engine brings more than the bot's tools.** Signed in with a
  subscription, Claude Code and Codex each ask the provider for the
  connectors of the person's account unless told not to, and Claude Code
  was seen to offer their tools to the model. And a workspace with an
  empty list of destinations is not a closed one: where the PC lets
  workspaces on the network, `newEgressRules` opens every public address
  to it. Both were measured (decision 12).

## Decision

### The menu

1. **The organization switch stays at the top and holds organizations
   alone.** Under it are two groups with a rule between them. The upper
   is the person's own and the same whichever organization is chosen:
   Chat, Inbox, My bots, My documents. The lower is the chosen
   organization's: Teams, Cowork, Manage. A person in no organization
   has no lower group.
   - An organization's Home opens from its name, as now. Its products
     and the management of its members, bots and connectors are under
     Manage, for whoever holds what each asks.
   - Opening something of another organization from the upper group does
     not change the chosen one. It says its organization on itself.
   - A desktop tab holds one screen. A tab of the upper group belongs to
     no organization and carries the person's initial in its place.
   - The console has the same menu. Its upper screens have addresses
     with no organization in them, and the chosen organization is the
     last one the browser opened. Every address of before leads to the
     screen that took its place.
2. **Teams takes the place of Bots and People.** It shows the
   organization's teams as cards or as a tree, and a team as one screen
   of its teams and its members with what each is doing. Whoever is in
   no team is listed under "No team", so nobody is reachable by search
   alone. A bot is made, and several are managed at once, from the list
   there.
   - It is drawn from what contacts are drawn from (ADR-0396). It says
     nothing of who waits for a person: that is in the Inbox.
3. **A counterpart's organization and team belong to the conversation
   and not to the counterpart.** A person or a bot met in two
   organizations is two conversations, each with the team of its own
   organization, one named and the others counted. No screen says that
   somebody is in an organization the reader is not in, nor that two
   conversations are with the same one.

### The mark

4. **One component in `lib/design` draws the state of a person or a
   bot, and both apps use no other.**

   | State | Drawn | Said | Whom |
   |---|---|---|---|
   | `online` | a green dot | "온라인" | both |
   | `working` | a turning ring | "작업 중" | bots |
   | `offline` | a grey dot | "오프라인" | both |

   It sits at the lower right of the face. Its word is its accessible
   name and its tooltip, so colour is never alone. Where motion is
   reduced the ring stands still. No screen counts how many work. A
   person who is `away` is drawn online.
   - `BOT_STATUS` keeps the words of a bot that has a fault. They are
     shown in its profile, and its mark is offline.
5. **The PC that runs a bot decides its state, in one function of the
   desktop's core, from what the daemon says.** The first that holds
   is the state:
   1. the daemon has not answered for 15 seconds, or says the bot is
      `Unresponsive`: `offline`, whatever it had in hand;
   2. the bot is stopped, switched off, or cannot take a task (the
      reasons `state.ts` lists): `offline`;
   3. it has a task in hand and does not wait for a person's answer or
      permission: `working`;
   4. otherwise: `online`. A bot that waits for its owner is online, and
      the Inbox says what it waits for.
6. **A state is sent when it changes, and what keeps it true is one
   short word from the PC for all its bots.** The core sends the bots
   that changed, together, at most once in 2 seconds, and every 30
   seconds says that it is still there. garam holds what a PC said for
   90 seconds after its last word. So a PC that lost power, sleeps or
   was unplugged has no bot working after 90 seconds, and one whose
   daemon died has none after 15.
   - Quitting the app ends it at once, since the hub is in the app and a
     bot can do nothing of an organization without it.
   - A screen that has not heard from garam for 90 seconds shows no
     mark rather than the last one.
   - **What a bot has in hand is told as a page and never in words.**
     The daemon's summary can hold a private chat's first line. A page
     is named to those who may read it, and to others the bot is working
     and nothing more.
   - A bot of the person's own is drawn from the PC itself where it runs
     there, and its state is told to nobody but its owner.
   - **What an organization is told comes from that organization's
     workspace alone.** The daemon answers for each workspace apart, and
     what a bot does for its owner, or for another organization, is no
     `working` here: to this one the bot is online. Its owner sees all
     of it.

### Every organization in one list

7. **Chat and the Inbox show every organization's in one list, and each
   organization is read by its own permissions and fails alone.** garam
   answers what it could read and, for each organization of the reader's
   own, whether it could (garam-server ADR-0395). The desktop joins the
   PC's own chats and the personal Cowork's tasks to it.
   - One that could not be read is a line above the list, "… could not
     be loaded", with "Try again", which reads that one alone. The rest
     is shown at once and is not held back.
   - The menu's number counts what was read. While one is missing, the
     Inbox says so and the number is not shown as whole.
   - An organization the reader may read nothing in is no failure and is
     not mentioned.
   - A filter narrows the list to one organization. It is no other
     space: a new chat or task asks which organization where there is
     more than one.

### Assign to my bot

8. **The assignee picks one of their own personal bots, and the bot
   starts.** The menu lists the bots of the person's own space, the one
   picked last at the top, each with its state and its PC. A bot of an
   organization is not listed, a seat's included: that one is assigned a
   task as anybody is. A bot switched off at garam is listed and cannot
   be picked. One whose PC is off can.
   - Under the list is one line: "이 봇의 기억은 쓰지 않습니다" ("This
     bot's memory is not used").
   - There is no dialog after the pick. It is the owner's own order, so
     decision 12 of ADR-0377 holds as it stands: no task wakes a bot,
     and its owner may.
   - It is offered on a task whose assignee is the reader, on any
     device. It is not offered to a bot, and no bot gives an errand.
9. **The person stays the assignee, and the task says who works for
   them.** The task is in progress. What the bot writes is signed with
   its name and its owner's. The organization sees the bot's name and
   face, its owner and what it did on this task, and nothing else of it.
   - Who may not see a status there sees that the task is given to the
     bot ("맡김"), and not whether it waits or works. Since when is told
     to the owner alone.
   - The bot reports, waits, asks its owner, returns the task and
     finishes it. It does not give the task on, share it, or answer a
     question somebody asked the assignee: it puts a proposal to its
     owner, who presses.
   - Its question is the owner's turn again. It is on the task, where
     whoever reads the page reads it, and the tool's description says
     that to the bot.
10. **What the bot is told is garam's fixed words and the task's ID.**
    The chat that starts it is sent as "check now" is (`Own` unset). The
    title, the body, comments, files, questions and answers reach it
    through the task tools as quoted `material` with their writer, as
    ADR-0377 decision 13 has it, the owner's own among them. No word of
    a task is ever in the instruction.
    - The note is not the boundary. The boundary is what decisions 11
      to 13 leave within reach.
11. **The bot works in a workspace of that task and that bot, and brings
    its craft without its memory.** Its role, its instructions, its
    model, its engine and its skills are its own. What stays behind is
    what it remembers, its other chats, and the files of anything else.
    - **No memory is read or written on an errand**, the person's or an
      organization's. A task that says "write down what you remember"
      finds nothing to be written, and one that says "remember this" has
      no tool for it. The result is on the task.
    - It has none of the person's connectors, secrets, documents, chats
      or other bots, and the PC refuses to give it one, on the owner's
      own press too. A skill that calls one of them does not work there,
      nor does a skill that runs a program (decision 12). The bot says
      so in its result.
    - **The folder and the conversation are those of the task and the
      bot.** After an answer, a new start, and a release followed by the
      same bot, it goes on from where it was. Tokens and rights do not
      go on: each run takes its own. A page the owner let it read is
      asked for again after a release.
    - They are deleted 7 days after the task is finished or its page is
      deleted, at once when the bot is, and 90 days after the last run
      of a task nobody finishes. A PC that is off deletes when it is
      next on. A task opened again within the 7 days goes on.
    - When the person leaves the organization the workspace is stopped,
      cut off and deleted after the same 7 days.
    - The engine's own conversations are kept apart as well. Today the
      bots of a PC share the engine's login folder, so **no errand runs
      before that folder is divided**, as #3331 decides for all bots. A
      PC in developer mode, which has no sandbox, runs none.
    - **A risk stays: the instructions and the skills can be drawn
      out.** The model reads them beside words other people wrote, so a
      task can make it copy them, and no prompt prevents that. The PC
      looks at what an errand is about to write to garam and, where 80
      characters in a row of the instructions or of a skill are in it,
      spaces and punctuation left out, does not send it and asks the
      owner. On the PC they see the passage, and elsewhere its length
      and which skill it is from. This stops a copy. It does not stop a
      summary, a translation, or a copy cut in pieces.
12. **An errand runs on an engine and a sign-in that this table lists,
    with no shell and no tool of the engine's that reaches a file or the
    web.**

    | Engine | Signed in with | An errand | Why |
    |---|---|---|---|
    | Claude Code | subscription | yes | with `--strict-mcp-config` no connector was offered to the model; without it, one was |
    | Claude Code | API key | yes | it asked for no connectors |
    | Codex | ChatGPT subscription | once shown through `codex-acp` | with `apps` off it asked for no connectors; as it comes, it did |
    | Codex | API key | once shown through `codex-acp` | it asked for no connectors |
    | OpenCode | any | no | it reads settings and plugins of its own, and nothing was measured |
    | Antigravity | Google | no | not measured |

    - **The model has garam's tools and `Skill`, and no other.** For
      Claude Code that is `--tools Skill` beside the arguments garam
      gives now. For Codex it is `web_search = "disabled"` and the
      features `apps`, `plugins`, `shell_tool`, `unified_exec`,
      `browser_use`, `browser_use_external`, `computer_use`,
      `in_app_browser`, `image_generation`, `multi_agent`, `hooks` and
      `goals` off. Its `apply_patch` stays, held by the sandbox to the
      workspace, and so do its tools for an MCP server's resources, of
      which garam's is the only one there. A skill's own text files are
      read by a tool of garam's that opens that skill's folder alone.
    - **The workspace reaches the engine's addresses and nothing else**:
      `api.anthropic.com` and `platform.claude.com` for Claude Code,
      `api.openai.com`, `auth.openai.com` and `chatgpt.com` for Codex.
      The list is given as a closed one. An empty list would not do: it
      is open where the PC's network is.
    - **What the shell's absence buys.** The engine's process needs the
      sign-in, so the sign-in is in the workspace. A shell there could
      read it and, at the engine's own address, reach the person's
      account with it, which no list of addresses stops. With no shell
      and no tool that reads a file, the model has no way to it. The
      problem stays for every bot that has a shell, and for an errand
      where the engine itself has a flaw.
    - **Measured** on 2026-12-23 with made-up sign-ins and a server
      standing in for the providers: Claude Code 2.1.354 (`-p`) and
      Codex 0.179.0 (`codex exec`), what each asked for and which tools
      its request to the model held; and `newEgressRules` with an empty
      list, which allowed a public address.
    - **Not checked**, and each to be shown before anybody is offered an
      errand on that engine: Codex through `codex-acp`; the renewal of a
      sign-in inside the closed list; settings that a provider's
      organization or account sends down to the engine, which Claude
      Code asked for with an API key and Codex with a subscription;
      whether `apply_patch` can bring a file's words back to the model
      or change the engine's settings; and that a new version of either
      engine adds no tool, which a test reads from its request each time
      the version is moved.
13. **The bot reaches the one task and no more.** Its tools on an errand
    are `read_task`, `update_task`, `ask_about_task`, `return_task` and
    `finish_task` for this task, and the Cowork's reading and writing
    for the task's page and the pages under it. It lists no Inbox,
    searches no organization, sees no contacts, writes to nobody and
    uses no connection of the organization.
    - **By itself it reads what every reader of the task's page may
      read, and nothing else.** What it writes goes to those readers. A
      page under the task that is shared more narrowly, a page the task
      points to, a guest who has the task's page alone, and a public
      link on it are all one rule: whoever can open the task's page must
      be able to open the other. garam decides it (garam-server
      ADR-0395), and the PC does not.
    - **Anything else needs its owner's press.** "Let it read" shows the
      page's title and who would come to read it if the bot copied from
      it. It gives that page alone, not the pages under it, to read.
      Others who read the task see that the bot asked its owner, and not
      the page's title.
    - **A task shared further while the bot works is checked at each
      write.** garam knows which pages the conversation has read. Where
      somebody who can read what is about to be written cannot read one
      of them, the write is refused and the owner is asked: let the new
      readers have it, or start over with a new conversation. A run that
      begins after the readers grew starts over by itself, unless the
      owner has allowed them.
    - garam holds the limit and not the PC: the token names the errand,
      and each request is checked against it.
14. **One press is one run.** This table is the whole of what starts
    one, whatever the bot is signed in with:

    | What happens | The bot |
    |---|---|
    | The owner picks it | starts, or starts when its PC is next on |
    | The owner answers its question, or lets it read a page | goes on |
    | The owner presses "Start again" | starts |
    | Somebody comments on, changes or answers in the task | does not start; it reads it if it is at work |
    | The run fails, or the PC goes off in the middle | does not start; the task is the owner's turn and says so |
    | A schedule, an event, another bot, a message | never |

    A pick waits 7 days for its PC and is then over, and the task is the
    owner's turn. A start a month late is not what they pressed for. An
    answer, a page let read and "Start again" are presses too, and each
    begins the 7 days again.
    - **A run that was read as stopped stays stopped.** A PC that wakes
      up later cannot go on with it, whatever it still holds. The owner
      presses again.
15. **A personal bot belongs to one PC, and garam's record says which.**
    Each PC draws an ID of its own once, which names no person and no
    machine, and declares its bots with it. A PC binds, replaces and
    deletes the records of its own ID alone. A record of before has
    none, and the first PC that holds a bot of its name takes it.
    - So a pick names the PC as well, two PCs of one person never both
      run it, and a bot named alike on another PC is another bot.
    - A desktop of before, which deletes by the name, is refused where
      the record names a PC.
    - **A copy of the whole disk is not told apart.** It holds the same
      session, the same key and the same ID, so to garam it is the same
      PC, and it may take an errand that waits. What holds is that a run
      is taken once: whichever takes it has it, and the other writes
      nothing in it. Disconnecting the device ends both.
16. **Letting go stops it.** "Unassign", another bot picked, the task
    given to someone else or finished, the bot switched off or deleted,
    the person suspended or gone, and the device disconnected each end
    the errand at garam at once. The PC stops the run when it hears, and
    a request on its way is refused. What the bot had already written
    stays, in its name, and can be taken back as any change.
    - What the bot had read stays in its workspace on the owner's PC
      until decision 11 deletes it. The owner could read it too.
    - A pick pressed twice, or on two devices at once, is one errand:
      the press names it, and the same bot picked again answers the one
      there is. A press sent once more after its errand is over starts
      nothing. Another bot picked at the same time from a screen that
      did not know is refused and shown the one that is at work.
17. **An organization can refuse errands.** They send what a member may
    read to the AI that member chose. A switch in the organization's
    settings, on unless an administrator turns it off, refuses them all,
    and garam-server ADR-0395 adds the action a policy forbids on some
    pages. garam says with the task whether the reader may assign it,
    and why not, and the button is drawn from that.

## What there is and what is new

| | Is there | Is new |
|---|---|---|
| Menu | `Shell.tsx`, `SpaceMenu.tsx`, `shellMenu.ts`, tabs keyed by space and menu | two groups, the switch without the own space |
| State on the PC | `stateOf` in `state.ts`, the daemon's `activity` and `Unresponsive` | one function in the core, the change-only report |
| State at garam | `online`, `away`, `offline`, 90 seconds | `working`, one word for a PC, the stream |
| Inbox of all | `listMyCoworkTasks`, `listMyDoneCoworkTasks`, `listMyCoworkNotices`, `listMyOrgMail` | each organization's outcome |
| Chat of all | one organization at a time | one list |
| Start by the owner's press | `MessageService.CheckTasks` | the errand it is for |
| Task tools | `bot/api/tasktool`, material quoted | a place that holds one task |
| Workspace | a registered bot's second local bot (ADR-0258) | one for a task and a personal bot, with no shell |
| Engine's limits | `limitArgs`, `--strict-mcp-config` | the narrower set, a closed list of addresses |
| Token | the exchange for a bot under `root` | the errand in it |

## Rejected alternatives

- **Assigning the task to the bot itself.** The organization would have
  an assignee it does not know, and the person would lose the task they
  answer for.
- **Registering the bot in the organization first.** It is an
  application and an approval for one task, and gives a bot standing
  rights there.
- **The bot acting with its owner's session, held back by the hub.** The
  only limit would then be the PC's, and garam could take nothing back.
- **The personal bot as it is, with its memory.** A line in a task could
  draw out what a person told it (decision 7 of #3331 is the same
  finding).
- **One memory for all organizations.** What one learned would be in
  another's result.
- **A memory for each organization, used on its errands.** Left for the
  next edition, in an issue of its own: a page only some may read would
  come back in a task others read.
- **Leaving the instructions and the skills behind.** The bot picked
  would then not be the bot that works.
- **Telling people to keep secrets out of instructions, and no more.**
  It costs nothing and stops nothing at the moment it matters.
- **A second model that judges each write.** It costs a turn for each,
  and reads the same words that misled the first.
- **A new folder for each run.** The bot would begin again after every
  answer.
- **A shell with the sign-in hidden from it.** Both engines read the
  sign-in as the user the shell runs as.
- **Asking what the bot may do before it starts.** The owner decided for
  a start with no dialog. The limit is narrow instead.
- **Reading every page the task links to, or every page under it.** See
  decision 13.
- **Starting again after a failure.** On a subscription that is a bot
  running with nobody's press.
- **The PC telling every bot's state on a clock.** A PC of a thousand
  bots would make a thousand requests each 30 seconds to say nothing
  new.
- **The words of what a bot is doing in its state.** They come from
  chats too.
- **The own space kept in the switch as well.** Two ways to one place,
  and the lower group would then have to be empty.
- **A list that waits for every organization.** The slowest would decide
  when anybody sees anything.

## Consequences

- The menu frame, the mark and the team screen for the rows there are
  need no server and come first.
- Nothing of a personal bot is in an organization until its owner
  presses, and nothing but what it wrote after the errand ends.
- An errand waits for the division of the engine's folder and for the
  checks decision 12 lists.
- A bot does worse on an errand than in its owner's chat: it remembers
  nothing and runs no program. That is the price of decisions 11 and 12.
- A bot on OpenCode or Antigravity is listed and cannot be picked, and
  says why. So is one on Codex until it is shown.
- The instructions and the skills of a bot can still leak into a task in
  other words.
- A task that needs a second page stops once for a press.
- Whoever may change a task's page can mislead the bot within that task:
  it may write nonsense there or finish it. It cannot reach another
  page, person, organization or connector.
- The tools of an organization's bot stay as they are.

## Signs the decision was wrong

- People assign a task and then paste into it what their bot knows.
- Most errands stop to ask for a page, or because the readers changed.
- The hold on copied instructions stops ordinary results.
- Errands fail for want of a program to run.
- A bot is seen turning for a PC that is off, for longer than 90
  seconds.
- People look for their own space in the switch.
- Organizations forbid errands as a matter of course.
