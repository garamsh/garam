# ADR 0371: A personal space keeps its Cowork on this PC as pages sealed under a key in the keychain, in files named by ID

> Status: accepted; decision 4 superseded by [ADR-0385](./0385-the-personal-cowork-takes-no-writing-while-the-keychain-gives-no-key-and-nothing-of-it-is-held-in-memory-as-if-kept.md);
> superseded in part by
> [ADR-0522](./0522-a-persons-own-documents-tasks-and-skills-are-kept-encrypted-at-garam-and-the-same-on-all-their-devices-which-do-the-merging.md)
> (that a page is on one PC alone)
> Date: 2026-12-22

Supersedes [ADR-0290](./0290-a-personal-space-keeps-its-cowork-on-this-pc-as-markdown-node-files-in-the-organization-node-format.md).
It is the desktop's half of garam-server ADR-0356 decision 11 and of
[ADR-0363](./0363-cowork-pages-are-served-by-a-page-family-of-operations-beside-the-deprecated-node-one-and-lib-cowork-holds-the-kinds-checks-and-view-rules.md)'s
page model, and the store behind the `CoworkPort` of
[ADR-0370](./0370-the-cowork-screens-live-in-lib-design-and-reach-their-data-through-one-coworkport-which-the-console-and-the-desktop-each-implement.md).

## Context

ADR-0290 kept a personal Cowork as markdown files whose path was the
node's title, in the clear. A file name therefore held a title, and a
file held its body, properties and links, to anything that could read
the user's home folder. ADR-0356 decision 7 seals an organization's
Cowork under a space key and names every stored object by ID, and its
decision 11 asks the PC to do the same with the key held in the
keychain. ADR-0363 replaces the node with the page. The desktop's
`internal/{account,app,bottool}` and the frontend still speak the node
API and cannot all move in one change.

## Decision

1. **The store holds `lib/cowork` pages.** `internal/document/page`
   keeps a page (title, body, values by property ID, a sheet for its
   children, parent and position, a trashed mark) and `internal/document/disk`
   projects pages onto the node API the rest of the desktop still
   calls: a path is the chain of titles, a drawer is a page with a
   sheet, a schedule is a page with a `when` value, a to-do is a page
   with a status or an accountable. `.memory` and `.trash` stay as two
   reserved pages that anchor that projection; a trashed page also
   keeps its parent, as ADR-0363 says.
2. **Every file is sealed and named by ID.** The space key is 32 random
   bytes held in the Secret Service keychain under `cowork-space-key/1`
   through `internal/secret.Keyring`, the port the account vault uses.
   A page's key is HKDF-SHA256 of the space key with the info
   `garam cowork page 1` and the ID. A value is AES-256-GCM under a
   random nonce, with the page ID, the column and the number as
   additional data, so a value moved to another page or slot does not
   open. A file is `<id>.cw` (a page), `<id>.v<n>.cw` (a version),
   `<id>.file.cw` (a file node's bytes), `<id>.log.cw` (a chat room's
   log) or `shares.blob.cw` (the share state, which held a name and a
   body in the clear). Its head holds the format, key version and ID,
   and nothing else. No title, body, property or link is in a file or
   its name. Pins stay a plain JSON file of IDs. The folder is 0700,
   files 0600.
3. **The first start reshapes the old tree.** When the keychain
   answers, `disk.Open` reads ADR-0290's markdown tree (pages, drawers
   with their fields, schedules and to-dos with their runs, chat rooms,
   file nodes, canvases, the trash, versions, the bots' memory, shares),
   seals it as pages, reads every one back, and only then removes the
   plaintext. A value with no slot goes verbatim to the page's `Extra`,
   so none is dropped. A repeated ID gets an ID derived from its path. A
   file that is not a node file is left alone. Each file is written
   to a temporary file, synced, renamed and its folder synced, so a page
   that exists is whole; its file, log and versions are written before
   it. The plaintext goes last, deepest first, and a failed removal stops
   the start with an error. A start cut short is taken up at the next,
   which skips every page already sealed by its ID and finds a node
   whose drawer's file is already gone.
4. **Without a keychain nothing is written.** If no keychain answers,
   or its key cannot be read, or its key is missing while sealed files
   exist, the Cowork is held in memory for the session: no file is
   read, written, sealed or removed, and the old tree is untouched. A
   missing key over existing files is `page.ErrKeyLost`, and no new key
   is made over them, since one would make the files unreadable for
   good. `Store.Kept` states why. Where old notes wait on the disk, `Store.Notice`
   is the line "there is no keychain, so old notes cannot be opened".
   A file that does not open is skipped and logged, and `Store.Damaged`
   names them; where none opens, the start fails. Nothing falls back to a key in a file.
5. **Bots reach the Cowork through `bottool`.** The plaintext tree a
   bot could read is gone; a bot on this PC is served by the same
   operations as the person.

## Consequences

- Any process of the user's account can still use the keychain while it
  is unlocked; the seal protects the files at rest, in a copy, a backup
  or a sync folder, not against the logged-in user's other programs.
- A lost keychain is a lost Cowork. The loss is reported and nothing is
  overwritten, so restoring the keychain restores the Cowork.
- `internal/{account,app,bottool}` still call the node projection by
  path, and the frontend is ADR-0370's `CoworkPort` work: moving them
  onto IDs and the page family, and removing `internal/document/node.go`
  and the reserved `.trash` and `.memory` pages, is left to those
  changes.
- A PC with no keychain (a headless Linux session) has a Cowork that
  lasts one session.

## Signs the decision was wrong

- Users on a Linux session without Secret Service report losing their
  Cowork at each start, in numbers that make a file-held key the lesser
  harm.
- A restored keychain does not open a Cowork it sealed.
- The path projection keeps two pages of one title under one parent
  from being told apart by a consumer, which would mean the consumers
  needed IDs sooner than planned.
