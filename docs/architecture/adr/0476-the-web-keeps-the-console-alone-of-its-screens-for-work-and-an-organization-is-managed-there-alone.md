# ADR 0476: The web keeps the console alone of its screens for work, and an organization is managed there alone

> Status: accepted, not built; supersedes in part ADR-0123 (a bot's own
> policies alone admit it), ADR-0272 (the console's Store, and decision
> 4), ADR-0308 (decision 3's screen under People), ADR-0370 (decision 2,
> the console's `CoworkPort`), ADR-0417 (decision 10), ADR-0427
> (decisions 1 to 3 and 6) and ADR-0457 (decisions 1 to 16); decision 8
> superseded by
> [ADR-0480](./0480-a-bot-manages-its-organization-as-a-person-does-by-permission-alone-and-never-past-what-it-and-its-owner-hold.md)
> (a bot is bounded by its owner and nobody presses);
> ADR-0393 is not superseded (§Errata)
> Date: 2026-12-28

The owner (sauce) decided on 2026-12-28 that the console is the
administrator's and the desktop the member's: the web's screens for a
member go, and the screens that manage an organization leave the app.
"Console" below is the garam console, and "app" the desktop or phone
program (garam-server ADR-0466 decision 5). What the console's screens
look like is in §The console as drawn, and waits for the owner.

## Contents
- Context
- Decision
- The console as drawn
- What each earlier ADR keeps
- The order of the work
- What is left
- Rejected alternatives
- Consequences
- Signs the decision was wrong

## Context

- **One screen is made several times.** A member's screens are on the
  web, the desktop and, in part, the phone (ADR-0402, ADR-0370), and an
  organization is managed both in the console and in the desktop's
  settings (ADR-0427, garam-server ADR-0466).
- **The console already does nearly all that the app's organization
  screens do.** What it lacks is a list of the organization's AI keys.
  Some of what manages an organization, teams above all, is on the
  web's side for work and not yet in the console.
- **Bots are to take over part of what the app loses.** No bot has a
  tool that manages an organization, and no token of a bot's is taken
  on a route that does.
- **Two accepted records, neither built, let a bot change things with
  nobody asked**: ADR-0123, a bot on the browser API by its own
  policies alone, and ADR-0393, "no act of a switch that is on asks
  anyone". The owner now wants a person's press on each change.

## Decision

### What the web keeps

1. **The web keeps what is not a member's work:**

   | Kept | For |
   |---|---|
   | the console, with creating an organization | managing, and work on a product |
   | sign-up, sign-in and the ways to sign in | an account |
   | an invitation | joining |
   | the landing, download, terms and privacy pages | anyone |
   | a public document, `/p/{token}` | a reader with no app |
   | the device approval page | the CLI and a device |
   | one account screen | decision 2 |

   The `/api` relay stays: every client and webhook passes through it.
   No web chat is made, with the organization's bots or a PC's.
2. **The account screen holds three things**: the ways to sign in, the
   password and deleting the account. A person who has removed the app
   can still do them. The rest of a person's settings is the app's.
3. **Every other screen of the web goes**: chat, the Inbox, tasks,
   Cowork and what was shared with a person, teams as a member sees
   them, a person's bots and skills, the store and orders, and look and
   notification settings.
4. **A screen goes once the app does its work**, bundle by bundle, and
   after the apps for macOS and Windows are released. The screens for
   tasks and the Inbox do not wait for those releases: they go on the
   day tasks move (ADR-0475 decision 23), once the desktop and the
   phone are confirmed to do the same work.
   - Removing a screen deletes no data and no operation of the API.
     ADR-0475 decides which operations end for its own reason.
   - A removed address answers a page that says "이 일은 앱에서 합니다"
     ("This is done in the app"), with the way to get it. An address a
     released app opens keeps leading to what it opened it for.
   - Signing in with nowhere asked for leads to the console who is
     offered it (decision 6), and otherwise to that page.

### Managing an organization

5. **An organization is managed in the console alone.** The app loses
   its screens for the organization's general settings, products,
   members and invitations, permissions, access log, skills and
   connectors, the organization's keys among a person's own
   connectors, and making and changing teams and seats. Each leaves
   the app once the console is confirmed to do the same.
   - The console takes from the web's side for work, or gains: teams
     with their seats and a team's access, the screen of one member, a
     cluster's bots, listed, made and set, and the organization's AI
     keys, read as the clusters report them.
6. **"가람 콘솔" is shown in the app to whoever has at least one thing
   to do in the console**, and opens it in the browser, signed in: who
   manages something, who manages a product or owns a process of one,
   and who may apply a skill. The console shows each only what they may
   do.
7. **What a member does stays in the app**: joining and leaving an
   organization, offering a bot of theirs to a team, taking a seat, and
   the menu of teams, where a person sees their teams and the bots in
   them and speaks to them. The app keeps the Store and a person's
   orders, the buyer's side, and no screen of an organization's
   products: the work board, the received orders, the answers to who
   ordered, the results and the publishing are the console's.
   - Of managing, the app keeps **answering what reaches the Inbox**, a
     request to allow or refuse, and **sharing a document**.

### A bot that manages

8. **A bot may manage an organization too.** It does no more than the
   person who asked it may. A change applies only when that person
   presses to confirm it, and both are recorded. Reading is built
   first. How who asked is known, what the tools are and what is refused
   are ADR-0478's, and until it is decided no bot is given a tool that
   manages.

### Work names

9. **A PC sends garam no name of a work.** The web was where an owner
    read them, and a PC with remote use on already sends none (ADR-0447
    decision 10). `reportMyWorkNames` and what garam keeps by it go. No
    released app calls it, so ADR-0327's ninety days are not owed.

## The console as drawn

The screens were drawn as `uiux-review/console-teams/` and
`uiux-review/app-console/모음-조직키-light.png`, kept outside the
repository. **The menu and the new screens are not built until the
owner confirms them.**

- **The menu**, in three groups: 구성원, 팀, 권한, 접근 기록; then
  클러스터 봇, 스킬, 커넥터, 제품; then 일반.
- **팀 is one screen with two tabs**, teams and seats. It makes and
  changes them; talking, giving a task and sending a team mail are not
  on it.
- **A seat shows one of its four states** (ADR-0394 decision 2,
  `BotSeatState` in `api/openapi.yaml`):

  | State | Shown as |
  |---|---|
  | `open` | 비어 있음 |
  | `applied` | 신청함 |
  | `asked` | 요청함 |
  | `filled` | the bot that is in it |

- **A window for choosing or writing opens under the button pressed**,
  dims nothing and closes on a press outside it. A window in the middle
  is for confirming alone: deleting, removing, refusing and taking back
  a request.
- **Rights that could not be given are one red line**, "주지 못한 권한
  N개", under the seat's row of rights.
- **The organization's AI keys are a part of 커넥터**, read only: a row
  for a key, which opens to its models and addresses.

## What each earlier ADR keeps

| ADR | Changed | Stands |
|---|---|---|
| 0123 | a bot's own policies alone no longer let it change what is managed; what else changes is ADR-0478's | the rest, until ADR-0478 says |
| 0272 | 1 and 2: the console has no Store; 4: the desktop has no screen of an organization's products | the Store and a person's orders in the desktop, the API, what the core reads |
| 0308 | 3: the screen under People to read the mail goes | the mail, sent from the console and read in the desktop |
| 0370 | 2: the console implements no `CoworkPort` | the screens in `lib/design`, the port, the desktop's side |
| 0393 | 2: a switch that is on no longer does without asking; what else changes is ADR-0478's | the rest, until ADR-0478 says |
| 0417 | 10: no name leaves a PC for garam | the rest |
| 0427 | 1 and 2: the settings hold no organization screen; 3: no count of boards; 6: no Members | the settings' shape, the person's screens, the Inbox's requests |
| 0457 | 1 to 16: no browser is a device, and there is no "Use on the web" or chat origin | 17 on: a bot without isolation, and the phone |

- ADR-0459, ADR-0467 and ADR-0468 stand for what phones and PCs
  exchange. What they fix for a browser alone has no caller.
- garam-server's ADR-0392 has each act of a switch applied as it is
  asked, and its ADR-0460 serves the web chat. garam-server changes
  both by records of its own, and its ADR-0466 decisions 2 and 3, which
  offer the console to whoever manages and keep products in a member's
  web settings.

## The order of the work

Each lands alone and can be deployed alone.

| | Where | What | After |
|---|---|---|---|
| 1 | garam-server | in the console: a team's access, one member's screen, a cluster's bots | the menu's drawing is confirmed |
| 2 | garam-server | in the console: teams and seats | the menu's drawing is confirmed |
| 3 | garam-server | in the console: the AI keys | the menu's drawing is confirmed |
| 4 | garam-server | the account screen, the "done in the app" page, redirects and where a sign-in leads | this ADR |
| 5 | garam | the desktop shows the pages shared with a person | this ADR |
| 6 | garam | the app's organization screens go, one at a time, and "가람 콘솔" is shown by what a person may do there | 1 to 3, each for its screens |
| 7 | garam | `reportMyWorkNames` leaves the API, then garam-server | this ADR |
| 8 | garam, garam-server | the web chat goes: the hub's browser side and `lib/remote-ts`, then the chat origin | this ADR |
| 9 | garam-server | the task and Inbox screens of the web go | ADR-0475's order, rows 1 and 12 |
| 10 | garam-server, garam | the other web screens for members go, by bundle | 4, 5, the macOS and Windows apps |
| 11 | garam-server, garam | a bot's tools that read | ADR-0478 |
| 12 | garam-server, garam | a bot's changes, each confirmed by a press | 11, ADR-0475's order, row 12 |

- At once: 4, 5, 7 and 8. The device list and the photo, which the
  desktop also needs before the web's screens go, are in hand apart
  from this order.
- **Before the drawing is confirmed**, with no row added to a menu:
  garam-server answers what a person may do in the console, what the
  screens of 1 share with the work screens is set apart from them, and
  the two windows of the drawing are made as shared parts.

## What is left

- **No work was found without a place**, by garam-server's screens at
  `594bf175`: what a member does with a product and its orders is on
  the console's product screens, and a buyer's side is in the app's
  Store. This holds once the console shows them to such a member:
  `iam:product.work` is every member's, so the permission alone does
  not say who has work there, and the console's menu shows a member no
  screen today.

## Rejected alternatives

- **Keeping the web's member screens beside the apps.** Each change is
  made and checked twice for one person.
- **Keeping the app's organization screens beside the console.** The
  same, and the two drift in what they let a person do.
- **The web's account screen folded into the app.** Deleting an account
  would need the app installed.
- **A change applied at once where a switch is on** (ADR-0393
  decision 2). A deceived bot's act is done before anybody sees it.

## Consequences

- A person works in an app. Where there is none for their machine yet,
  they have the web's screens until there is, and tasks and the Inbox
  on a phone alone from the day tasks move.
- The console is the one place to manage, and it is a web page, so a
  phone manages only by its browser.
- A bot saves the finding and the filling in, and not the press.
- garam-server's chat origin and the browser's code, built for a chat
  that is not offered, are taken away.

## Signs the decision was wrong

- Members ask an administrator to do what they did themselves before.
- Changes a bot asks for are left unconfirmed, or confirmed without
  being read.
- People without the macOS or Windows app cannot do their day's work.

## Errata

- 2026-12-28 — this record says that it changes ADR-0393's decision 2,
  and that the owner wants a press on each change a bot makes to other
  bots. That was wrong when it was written. The owner (sauce) decided on
  2026-12-22 that what a bot may do to other bots is set by the switches
  of its profile, off at first, and that a bot does not ask where one is
  on. The decision of 2026-12-28 is about managing an organization:
  people, teams and rights. So decision 8 stands for that and does not
  reach ADR-0393, which stands whole, and garam-server's ADR-0392 with
  it. What is wrong is in the fourth point of the Context, the row of
  0393 and the line on garam-server's ADR-0392 in §What each earlier ADR
  keeps, and the last rejected alternative.
