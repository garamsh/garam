# ADR 0364: The desktop's empty panes say one line, an organization's home lists today or gives way to Chat, screens change at once, dialogs grow in, and the first bot is made from its name

> Status: accepted; the icon of decision 1 and the opening on the home
> in decision 2 superseded by
> [ADR-0430](./0430-the-desktop-opens-on-chat-and-an-empty-pane-is-one-line-and-an-outlined-button-without-an-icon.md)
> Date: 2026-12-21

Drafted for the desktop's side of the second UI review's visual
choices (round 2, choices S2, S3, S8, S9 and S10). The number is the
PM's reservation, after 0363 (#3212). The web console's side of the
same choices is garam-server's ADR-0358; each points at the other.

## Context

- **What was chosen.** Of two or three mockups for each choice, the
  owner's delegate (Cupa) took the first of S2 (empty panes), S3 (an
  organization's home) and S10 (the desktop's first screen), the second
  of S8 (motion) and the third of S9 (type). Two conditions came with
  them: the words of S2 and S3 are one line each, and a home with
  nothing for today shows Chat rather than three empty lines.
- **What the panes were.** A pane with nothing in it said so in a
  heading and a sentence or two, each in its own size and place, and
  the Inbox showed "Choose a message" beside a list that held none.
- **What the home was.** [ADR-0362](./0362-the-desktop-shell-is-one-column-holding-the-space-a-search-and-a-tree-menu-whose-shown-menu-folds-its-list-out-and-an-organization-opens-on-its-home.md)
  decision 4 opened an organization on its bots as cards and the five
  items changed last: a catalogue of the organization, which a member
  read to find the one thing that was theirs.
- **What moved.** A screen faded in over 150 ms on every change, and
  the dialogs, whose motion classes keyed on `data-open` where Radix
  sets `data-state="open"`, appeared without any.
- **What the titles were.** A screen's title and a page's headings were
  each set by hand; a page's first heading was barely larger than its
  text, so a long page had no visible parts.
- **What the first screen was.** A card asked for a name, what the bot
  is for, a note, the Claude login and a look before anything existed,
  and the service being off was told as "Turn it back on" to a person
  who had never turned it on.
- **What the menu marked.** ADR-0362 decision 3 marked a row with a
  list faintly where folded in and by its list's own selection where
  folded out; the review found that a row folded out with nothing in
  its list chosen showed no mark at all (D1).

## Decision

1. **An empty pane is one line under one icon, centred,** with the one
   action that fills it where there is one (`EmptyPane.tsx`). A pane
   whose list holds nothing to choose from stays blank: the Inbox with
   no message draws no right-hand pane.
2. **An organization's home lists today:** the person's first to-do,
   their next meeting and the page a bot changed last, a line each,
   and, for an administrator, what waits on them, under the
   organization's name and size. Where it holds none of these once
   everything is read, the space opens on Chat in its place. This
   supersedes ADR-0362 decision 4.
3. **A screen changes at once; a dialog grows in.** No screen fades.
   A dialog and its overlay open in 120 ms, from 96 % of their size
   and from clear, and close at once; where the person asks for less
   motion, they do not move. The motion is keyed on `data-state=open`,
   the attribute Radix sets (`lib/design`'s `dialog.tsx` and
   `alert-dialog.tsx`).
4. **A screen's title is 28 px at weight 700; a page's headings are
   23 px and 18 px at 550.** The title is the `screen-title` utility in
   `lib/design`'s `globals.css`; a page drawn by `Markdown` with
   `page` sizes its headings, and a message's stay the size of its text.
5. **The desktop's first screen asks for one name.** A bot is made from
   the name alone, on the first engine installed and the default
   workspace, with a look drawn at random; where the bot service is
   off, the same press turns it on first, and the screen says "Turn on"
   where it cannot. The Claude sign-in is asked after the bot is made,
   with Later, and the chat opens either way. What the bot is for, its
   note and the rest stay on the New bot card that Bots opens.
6. **A menu row with a list is marked as shown whether its list is
   folded in or out.** This supersedes the marking of ADR-0362
   decision 3; the rest of that decision stands.

## Consequences

- A member opening an organization sees what is theirs today or the
  chats, never a list to read; an organization in which nothing is
  theirs opens where the person can act.
- The home reads the person's to-dos and schedule and the space's tree
  on opening, as before it read the tree; the decision to give way
  waits for every read, so a slow read delays it rather than skipping
  it.
- `screen-title` and the dialog motion live in `lib/design`, so the web
  console takes them with the package; its own screens adopt them under
  garam-server's ADR-0358.
- A first bot has no role and no SOUL until the person writes them on
  its screen; the first screen no longer offers them.

## Signs the decision was wrong

- People open an organization and go straight to another menu without
  reading the home, or ask where its bots went: the bots would then
  belong back on it, as one line.
- First bots stay without a role, and their chats show people asking
  what the bot is for: the first screen would then need the second
  field it gave up.
- People read a change of screen as nothing having happened, or click
  twice: a short fade would then belong back on screens.
