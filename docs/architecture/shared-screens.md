# Shared screens

The screens that both the desktop app here and garam-server's web
console draw, and how one drawing serves both.

## Current decisions

- **A screen both apps have is drawn once, in `lib/design`.** Each app
  mounts it and draws no copy of its own. A screen only one app has is
  moved into `lib/design` when the other needs it, not drawn a second
  time.
- **Data reaches a screen through a port.** The screen names what it
  reads and changes as an interface, and each app answers it with its
  own calls. A screen imports no app's client, router or store. Who may
  change something stays the platform's answer alone.
- **Words reach a screen from the app.** The screen lists the words it
  draws, or takes them through its port, and each app holds every one of
  them in its own messages files, in Korean and English.
- **A pointer behaviour is built once, in the shared screen.** A drag, a
  hover and a right click are the screen's, and a right click opens the
  same menu definition as the row's ⋯.
- **The Inbox takes props, not a port**, as the two apps read what it
  lists and opens differently. A row has one list of actions, opened by
  the ⋯, a right click and a long press, shows at most two as buttons
  under a pointer and is not dragged
  ([ADR-0414](./adr/0414-the-inboxs-lists-are-one-drawing-in-both-apps-and-a-row-offers-one-menu-and-no-drag.md)).
- **Cowork's home takes props, not a port**: the pages that changed
  last, under the day they changed, which the platform lists for the web
  with a bounded number of questions
  ([ADR-0415](./adr/0415-cowork-opens-on-what-changed-last-drawn-once-and-the-server-lists-it-with-a-bounded-question.md)).
- **A screen left holds where the person was.** What they chose, wrote
  and how far they scrolled is held by `hooks/use-held.ts`, by account,
  organization, screen and what on it, in memory alone. It is emptied as
  it is sent or thrown away, and all of it as the person signs out. No
  screen is kept up for it
  ([ADR-0404](./adr/0404-the-desktop-shows-one-screen-at-a-time-with-no-tab-bar-and-holds-where-a-person-was-on-each.md)).
- **What a bot is doing is one drawing in both apps**
  ([ADR-0417](./adr/0417-a-bots-work-has-a-name-the-bot-gives-it-and-its-steps-and-output-are-shown-to-the-person-of-the-conversation-alone.md)):
  the card of steps at the foot of a chat, the line above an answer, the
  record and one step in the side panel, the rows that open from a number
  in the chat list and in My bots, and the message box's stop button.
  They are `lib/design`'s and take works and steps as props; each app
  reads them where the chat is. The desktop mounts them; the web does not
  yet.
- **What one app alone has is not merged**: conversations saved on the
  PC, the bots that run on this PC and the administration of an
  organization.
- **What is split off.** Three layers: `ui` (buttons, fields,
  windows), `components` (a bot's face, a status mark, an empty screen)
  and screens (`chat/`, `inbox/`, `settings/`). A part becomes its own
  when three screens use it with the same meaning; two leave it where it
  is, and a likeness of shape alone merges nothing. A screen both apps
  have is the exception and is one. A piece one screen uses stays in
  that screen's folder, split only when it is too long to read. More
  than three or four switches, or a fork on which app it is, splits the
  screen or has the part put in from outside. A screen already shared is
  brought to this when it is next changed; a screen only one app has is
  not moved.
- **A change to a shared screen lands with its consumer.** The pull
  request here and garam-server's are opened together, garam-server's
  pinning this one's head, and the pin moves to `dev`'s commit once this
  one is merged.

| Screen               | Source in `lib/design/src` | What the app gives                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| -------------------- | -------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Cowork               | `cowork/`                  | a port and its words                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| Teams                | `teams/`                   | `TeamsPort` (`teams/port.ts`) and the words of `teams/words.ts`                                                                                                                                                                                                                                                                                                                                                                                                                  |
| Seats                | `seats/`                   | what each step reads and asks of the app, as props, `SeatsEnv` (`seats/env.tsx`) and the words of `seats/words.ts`; no screen of their own: `useTeamSeats` gives the Teams screen `TeamsEnv.seats` and the list an app draws with its bots, and an Inbox draws `SeatApplication` and `SeatRequest`                                                                                                                                                                               |
| Skills               | `skills/`                  | `SkillsPort` and `SeatSkillsPort` (`skills/port.ts`), `SkillsEnv` (`skills/env.tsx`) and the words of `skills/words.ts`, for the settings, a skill's page and the Inbox; the web does not mount it yet                                                                                                                                                                                                                                                                           |
| Menu                 | `menu/`                    | its rows, organizations and foot buttons as props, `MenuEnv` (`menu/env.tsx`) and the words of `menu/words.ts`                                                                                                                                                                                                                                                                                                                                                                   |
| Bot profile and list | `bots/`                    | its rows and parts as props, `BotsEnv` (`bots/env.tsx`) and the words of `bots/words.ts`                                                                                                                                                                                                                                                                                                                                                                                         |
| The Inbox            | `inbox/`                   | what is read and what each row asks of the app, as props (`inbox/task-list.tsx`, `notice-list.tsx`, `row.tsx`, `heading.tsx`, `org-filter.tsx`, `stage-glyph.tsx`, and beside the list `task-pane.tsx`, `reading.tsx`) and the words of `inbox/words.ts`                                                                                                                                                                                                                         |
| Parts of a chat      | `chat/`                    | the sizes of an open chat (`chat/shape.ts`); each message as drawn, with the message it quotes (`chat/quote.tsx`) and its time, copy, reply and ⋯ under another's and, on hover or focus, under the reader's own, days named once an earlier day's message is there, and no face or name in a chat of two (`chat/transcript.tsx`); the draft and, under it, what is added, the model and sending (`chat/message-box.tsx`); the bots a new chat offers (`chat/new-chat-form.tsx`) |
| Chats of a list      | `chat/list.tsx`            | the chats as rows of data, `ChatListPort` to name, archive and delete them, the element a row is, and its words; a page's own rows and reading a further page are the web's to give                                                                                                                                                                                                                                                                                              |
| Tasks of a chat      | `chat/tasks.tsx`           | `ChatTaskPort`: the cards under each message, how one is read and what keeps a task just made, and its words; inside the app's `CoworkProvider`                                                                                                                                                                                                                                                                                                                                  |
| What a bot does      | `chat/work*.tsx`           | works and steps as props (`chat/work.ts`) and the words of `chat/words.ts`; the Bots table takes a row's works (`bots/table.tsx`)                                                                                                                                                                                                                                                                                                                                                |
| Reading a message    | not yet                    | the pane that reads what an Inbox row opens, and writing a message                                                                                                                                                                                                                                                                                                                                                                                                               |
| Bot settings         | not yet                    | the parts both apps have                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| Connectors           | not yet                    | the parts of the list both apps have                                                                                                                                                                                                                                                                                                                                                                                                                                             |

The menu and the bot screens take rows and no port, as they read and
change nothing themselves. A bot's model is picked in
`components/model-picker.tsx`. Until a "not yet" row is drawn here,
and for the rest of chat, each app draws its own.

`skills/` also holds the screen a person browses and adds skills on,
over a `LibraryPort` (`skills/library-port.ts`) no app mounts yet.

`skills/` draws the "Skills" tab of a bot and of a team as well
(`bot-skills.tsx`, `team-skills.tsx`), over a `BotSkillsPort` and the
`SkillsPort`; the apps mount neither yet.

**Decided, not built:** one more is drawn here. `chat/` gains the card a
bot asks with, which the Inbox draws too
([ADR-0432](./adr/0432-a-bot-asks-in-a-chat-with-one-card-whose-effect-is-set-by-what-garam-checked-and-a-persons-press-goes-on-at-once.md)).

## Rationale

Two drawings of one screen drifted apart in shape and behaviour, and
every change was made twice
([ADR-0402](./adr/0402-a-screen-the-desktop-and-the-web-both-have-is-drawn-once-in-lib-design-and-each-app-gives-it-a-port-and-its-words.md)).

## Open questions

None.
