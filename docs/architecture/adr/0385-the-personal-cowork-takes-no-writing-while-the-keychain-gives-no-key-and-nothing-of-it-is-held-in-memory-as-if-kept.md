# ADR 0385: The personal Cowork takes no writing while the keychain gives no key, and nothing of it is held in memory as if kept

> Status: accepted
> Date: 2026-12-22

Supersedes decision 4 of
[ADR-0371](./0371-a-personal-space-keeps-its-cowork-on-this-pc-as-pages-sealed-under-a-key-in-the-keychain-in-files-named-by-id.md),
its consequence that a PC with no keychain has a Cowork that lasts one
session, and what
[ADR-0377](./0377-a-task-is-a-cowork-page-with-an-assignee-that-reaches-their-inbox-by-reference-its-moves-follow-one-rule-in-lib-cowork-and-no-task-wakes-a-bot.md)
and
[ADR-0379](./0379-everything-said-about-a-cowork-page-is-a-comment-in-a-conversation-held-to-its-words-beside-the-body-and-no-comment-wakes-a-bot.md)
say of holding tasks, what is unsent or comments in memory where no
keychain answers.

## Context

ADR-0371 decision 4 held the Cowork in memory where no keychain gave
its key. The screen went on saying "Stored on this PC" and "Saved",
only the log said otherwise, and everything written was gone at the
next start. A keyring left locked at sign-in is an ordinary state of a
Linux desktop, so this lost people's work without telling them
([garamsh/garam#3312](https://github.com/garamsh/garam/issues/3312)).

## Decision

1. **A Cowork with no key is locked.** It is locked where no keychain
   answers, the keychain does not give the key, or the key is missing
   while sealed files exist. A locked Cowork is read from and written to
   by nobody, a person or a bot: pages, the bots' memory, tasks,
   comments and their notices, held tasks and comments, rooms, the share
   state and what is unsent. A call is refused and not answered as
   empty, with the code `cowork.locked`, or `cowork.key_lost`, and words
   a bot can act on. No file is read, written, sealed or removed.
2. **Unreadable is not absent.** A key is made only where the keychain
   answers that it holds no value under its reference and no sealed file
   exists. Any other answer locks the Cowork, so no key is ever made
   over files already sealed.
3. **The person unlocks it without a restart.** The screen of the
   personal space says in one line that the keyring must be unlocked,
   with one button that asks the keychain again. Where it then answers,
   the disk is opened as a start opens it, the earlier release's tree
   reshaped and the hub's documents moved.
4. **The rest of the app goes on.** An organization's Cowork, the chat
   and the Inbox work as before, the Inbox listing nothing of the
   personal Cowork. Which account was signed out of or into while it
   was locked is kept in memory and applied to the unsent records when
   it opens, so that one account never reads another's.

5. **Only the person's own step shows the keyring's prompt.** The app
   asks for a locked keyring once at its start, and again only for a
   step of theirs that needs it: unlocking the keyring or the Cowork,
   signing in or out, or keeping or removing a secret or a connector.
   While it is locked, the account's place says so with a button that
   unlocks it, and so does joining an organization. Every other
   call reads whether the keyring is locked, which shows nothing, and
   is refused as locked. Those who ask at once share one prompt. A
   locked keyring is never answered as holding no sign-in.
6. **A keyring unlocked anywhere resumes what it held back.** While the
   Cowork is shut or the egress gateway out of step for a locked
   keyring, the app reads the keyring's `Locked` property every five
   seconds, and once it is unlocked opens the one and brings the other
   in step. A prompt ends where the keyring's daemon leaves the bus, and
   not by any time limit.

## Consequences

- A PC with no Secret Service, such as a headless Linux session, has no
  personal Cowork.
- A Cowork whose key is lost takes no writing until the keychain is
  restored; its files stay as they are.

## Signs the decision was wrong

- Users on a session without Secret Service need the personal Cowork in
  numbers that make a file-held key the lesser harm.
- Users report a keyring that answers only after a restart.
