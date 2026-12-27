# ADR 0455: The desktop app keeps unsaved writing on a Cowork page in its core, sealed with the Cowork's other files, and closes on what it has kept

> Status: accepted
> Date: 2026-12-27

## Context

The shared screens record what a page's store has not taken through a
`drafts` store on their port (garam-server ADR-0440), which leaves the
desktop's store to be decided here. The app holds unwritten writing in
memory alone: it writes it before it closes, and loses it where the
process is killed or the machine loses power. Its core already seals
what a person has written and not sent, under a key from the OS
keychain, apart for each account.

## Decision

1. **The core keeps the records**, beside what is unsent, in sealed
   files of their own: one for the person's own space and one for the
   organizations', which are the signed-in account's. Nothing is kept in
   the webview's storage, and no key is asked of the server. Where the
   Cowork is locked, nothing is kept and the page says so.
2. **The rules are the web's** (garam-server ADR-0440): a record holds
   1 MiB of writing at most and all of them 10 MiB, is kept seven days
   from its last change, and one of a format the app does not know is
   left until then. What is kept of a page refused twice, a minute or
   more apart, is deleted, and between the two none of it is shown.
3. **An organization's records are one account's.** They are forgotten
   at sign-out and as another account is signed in, and nothing is
   written to them for an account that is not the signed-in one.
4. **The app closes on what it has kept.** Writing that cannot be
   written as the window closes, and that the store holds whole, is
   left there and nothing is asked. The person is asked as before where
   the store does not take it, and of writing on a page they lost.

## Consequences

- Writing survives a killed app and a power cut, up to about its last
  second, and a quit while the server cannot be reached no longer asks.
- A file's records are written whole at each change, which the 10 MiB
  limit bounds.

## Signs the decision was wrong

- People find writing they thought saved waiting on the Cowork home.
- Typing is slow on a PC with much unsaved writing.

## Options considered

- **The webview's storage**, sealed as the web's is. It needs a key from
  the server, which the person's own space has none of, and a second
  sealing beside the core's.
- **Asking at close although the writing is kept.** A question whose
  safe answer loses nothing is a question not to ask.
