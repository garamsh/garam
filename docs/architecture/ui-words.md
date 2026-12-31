# UI words

The words the screens show for what garam's code, API and documents
call by other names, and the words a bot's state is shown in. The
screens are the desktop app here and garam-server's console, which
takes the same words; the bot state words are `@garam/design`'s, in
`lib/design/`, which both build on.

**The glossary is built in part.** The console shows the bot state
words below, and "Setup on its place", "Connection", Places, Bots and
Audit log on its pages and menus (ADR-0204, garam-server's). A screen
takes the other words when it is rebuilt; until then it shows the word
it showed before.

## Screen words

| Internal word | Screen word |
|---|---|
| Agent (the console's code, until #2460) | Bot ([ADR-0179](./adr/0179-garam-renames-agent-to-bot-and-agent-means-the-harness.md)) |
| Operator | Cluster |
| Host | PC |
| Operators and Hosts pages | Places |
| Supervisor | Not shown; "runs on <place>" |
| Enrollment, approval | Join request; Approve is "Let it join", Withdraw is "Cancel" |
| Activation | Not shown |
| Provisioning state | Setup on its place |
| Runtime state | Connection |
| GRN | ID, in the detail side panel, with a copy control |
| Controller binding | Not shown; "Connected to garam" |
| Namespace | Not shown |
| Policy | Permission rule |
| Audit | Audit log |
| Delegation | Not shown; "Run by <org>" where another organization runs the place |
| Installation | App |
| Instance | Place |
| Replacing a host | Move to another PC |
| Standalone host | PC; a bot "Joined from the PC <name>" |
| Bot hosting | Can run bots |
| PC, the computer the desktop app runs on | "Mac" on a Mac, "이 Mac" with the particle that fits it; "another PC", "다른 PC" and "이 컴퓨터" stay ([ADR-0477](./adr/0477-on-macos-and-windows-garams-bots-work-in-a-linux-of-garams-own-on-the-pc-which-runs-the-linux-daemon-as-it-is.md)) |
| Mail, a message that wakes nobody | Message; the desktop's screens never say "mail" ([ADR-0289](./adr/0289-the-desktop-inbox-holds-messages-in-a-thread-for-each-counterpart-and-notifications-and-chat-lists-only-the-bots-i-run.md)) |
| Mailbox | Inbox |
| A linked page the reader may not see, or that is gone | "A document you cannot see", "볼 수 없는 문서" ([ADR-0475](./adr/0475-a-task-its-questions-and-the-inbox-are-garams-own-cowork-is-the-first-service-over-them-and-a-task-holds-a-page-by-a-link-alone.md), not built) |
| Grant, permission of a bot | "What this bot can do", a section of its profile ([ADR-0393](./adr/0393-what-a-bot-may-do-to-other-bots-is-switches-on-its-profile-off-at-first-done-without-asking-where-on-and-never-past-what-the-bot-and-its-owner-hold.md), not built) |
| Management switches | "Make bots", "Change other bots", "Start and stop", "Give connectors and secrets", "Change permissions", "Delete bots", "Manage bots with more rights than this one", and "Turn all on" above them (not built) |
| Registration of a personal bot | Seat; "Add" for making or filling one, "Remove" for its end; never "register" ([ADR-0394](./adr/0394-an-organization-keeps-a-seat-for-a-members-bot-that-either-side-may-start-and-both-agree-to-and-every-bot-shows-which-ai-runs-it-and-where.md), not built) |
| What a seat does | "Job"; never "role", which is IAM's (ADR-0394, not built) |
| A seat with no bot | "Empty", with who is responsible for it (ADR-0394, not built) |
| `member_pc`, a declared bot's instance | "Personal PC", "Organization cluster" (ADR-0394, not built) |
| Directory of people, bots and teams | Contacts ([ADR-0396](./adr/0396-each-bot-has-contacts-that-are-its-teams-members-and-the-other-teams-addresses-the-rest-is-searched-and-a-team-is-written-to-at-an-address-that-outlives-who-answers.md), not built) |
| Whoever receives a team's mail | Team contact (not built) |
| The team a team stands under | Parent team (not built) |
| Errand, a task its assignee has their own bot do | "Assign to my bot", "내 봇에게 할당", and the bot's name once picked ([ADR-0398](./adr/0398-the-menu-holds-the-persons-own-space-above-the-chosen-organization-one-mark-shows-what-a-bot-is-doing-and-a-person-has-a-bot-of-their-own-do-a-task-of-theirs.md)) |
| Presence of a person or a bot | "Online", "Working", "Offline": "온라인", "작업 중", "오프라인" (not built) |
| What a bot does for one message, and one tool call of it | "Work", "Step": "작업", "단계"; the record of them "작업 기록", "Work record"; a step in the words of [ADR-0417](./adr/0417-a-bots-work-has-a-name-the-bot-gives-it-and-its-steps-and-output-are-shown-to-the-person-of-the-conversation-alone.md)'s table (not built) |
| Somebody a kept record names who is no member | "Former member", "나간 사람", and never an identifier ([ADR-0420](./adr/0420-a-person-deletes-their-account-after-signing-in-again-it-is-cut-off-at-once-and-erased-after-seven-days-and-what-they-wrote-for-an-organization-stays-without-their-name.md)) |
| Closing an account | "Delete account", "계정 삭제"; taking it back is "Keep account", "계정 유지" (ADR-0420) |
| Way to sign in | "Sign-in method", "로그인 방법"; "Add", "추가", and "Remove", "빼기" ([ADR-0462](./adr/0462-a-person-adds-and-takes-off-ways-to-sign-in-by-proving-both-sides-and-an-address-in-common-only-tells-them-of-the-account-they-have.md), not built) |

## Bot state

`lib/design/src/lib/bot-status.ts` is authoritative for the word and
colour of each state a bot is shown in (`BOT_STATUS`), and its tests
for the set of states. Which state a given bot is in is not decided
here: the screen that shows the bot derives it from what `api/`
answers for it — a bot record's two reports, or a declared bot's
availability and its place's report (`api/openapi.yaml`, tag `bot`).
The console's derivation, the one sentence it shows under the state
and the states only it derives ("Place offline", "Stopped", "No report
yet") are garam-server's; the desktop's organization Bots derives the
same states for a bot on a cluster from its availability as the
console does, and says them in `BOT_STATUS`'s words (ADR-0303).

## Model names

`lib/design/src/lib/models.ts` is authoritative for the name and maker a
model ID is shown by, the models known for an engine that lists none,
and the one chosen ahead. An ID it does not hold is shown as the ID and
can be picked. Which models may be used is not decided there: the screen
takes them from a cluster's model route or from the engine, and
`lib/design/src/components/model-picker.tsx` draws the choice. No
maker's logo is drawn.

## Notices

A problem shows where it is: a screen's own stays on that screen. Only
a problem of the whole app, or news of it, shows above the screens, as
one line with the others behind a count, and news of an organization
only in its space and the person's own.

A notice says what did not work and what the person can do, and where
there is nothing to do and nothing to know, nothing is shown. A failure
the app is already retrying is said only once it lasts, and goes when it
recovers; one that could lose what the person wrote is never held back.
Every notice can be dismissed. The error as returned and internal IDs
are under "Details", with secrets taken out.
