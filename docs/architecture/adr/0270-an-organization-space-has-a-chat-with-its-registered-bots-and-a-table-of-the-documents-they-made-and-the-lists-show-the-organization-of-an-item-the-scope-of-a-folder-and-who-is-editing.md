# ADR 0270: An organization space has a chat with its registered bots and a table of the documents they made, and the lists show the organization of an item, the scope of a folder and who is editing

> Status: accepted; amends ADR-0264
> Date: 2026-12-13

Drafted for #2808 (part 1) and #2831. The number is the next free
on `dev` when the pull request was pushed (0266 to 0269 are used by dev or
open pull requests).

## Context

- **What the owner decided** (mockups 8 and 9, #2460 comments 7655977994
  and 7656061235; mockup 8 wins over the #2460 body). The shell of
  ADR-0261 shows the same menu in an organization's space as in the You
  space, and the screens of ADR-0264 are the You space's: none knows an
  organization.
- **What the core holds.** ADR-0262 records, in `bot_material`, the
  organization of each mail, chat message and document a bot handles. A
  document is of the organization of the registered bot that made it; a
  document the owner made is of none. The core answers those records for
  a bot, not for one item. A folder's rules and who is editing a
  document (`Editors`) are read one document at a time.
- **What the core does not hold.** No call reads an organization's chat
  with its people or groups, or the documents the organization's people
  made: they are the platform's, and wait for #2503.

## Decision

1. **Chat in an organization's space is the chat screen scoped to the
   bots this PC registered with it** (its representative and the
   registered bots), one chat with each (#2465). Its rows are direct
   chats only: the organization's groups and people are not built, for
   the core has no read of them. With no bot registered, the screen says
   so in place of a chat.
2. **Documents in an organization's space is a table of the documents
   its bots made:** the name with the format, the maker, who is editing
   now, and when it changed, with the folders that hold them (and how
   many each holds) in the column. A document opens in the document
   view of the You space, and a folder shows its access pane under the
   table. It has no + New and no "Move mine here": a document the owner
   makes is of no organization, and the organization's own documents
   wait for #2503.
3. **The core answers the organization of every item of a kind in one
   read.** `material.Service.Tagged(kind)` lists each item with the
   organizations it is recorded under, and `MaterialService` binds it as
   `MailOrganizations` and `DocumentOrganizations`. The lists show the
   organizations this PC joined as a chip on a mail, in an opened mail
   and in an opened document; a tag of one it left shows nothing.
4. **The core answers who is editing in one read.**
   `document.Service.Editing` lists each document with an editor now,
   with its editors, and `DocumentService.DocumentsEditing` binds it. A
   document row of the tree shows a dot, labelled "Editing now", and the
   table lists the avatars.
5. **A folder's scope is derived by the page from what it already
   reads:** the participants a rule at the folder or any folder above it
   names, the owner not counted. None reads "Only you", one reads its
   name, and more read "{count} shared".

## Consequences

- The organization's chat and documents show real data and nothing
  else. Its people, groups and the organization's own documents are
  left out until the platform answers them; each is an issue.
- The lists read two more tables each poll (the tags, the editing
  set), each in one query, where one read for each row would have been
  a call for each document.
