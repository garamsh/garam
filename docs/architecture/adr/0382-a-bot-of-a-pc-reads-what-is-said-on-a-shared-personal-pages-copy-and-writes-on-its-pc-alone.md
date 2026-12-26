# ADR 0382: A bot of a PC reads what is said on a shared personal page's copy and writes on its PC alone

> Status: accepted
> Date: 2026-12-22

Supersedes
[ADR-0379](./0379-everything-said-about-a-cowork-page-is-a-comment-in-a-conversation-held-to-its-words-beside-the-body-and-no-comment-wakes-a-bot.md)
decision 12's "while the page is shared, conversations begin on the
copy", for a bot of the PC alone.

## Contents
- Context
- Decision
- Rejected alternatives
- Consequences
- Signs the decision was wrong

## Context

A bot of the owner's reads and writes the owner's personal pages, and
what is said about them (ADR-0379 decision 9). A page that is shared
keeps a copy on the platform, where the people it is shared with
comment, and the PC keeps what was said before the share.

The platform's copy is its owner's. The calls that comment on it, and
that resolve a conversation there, are made as the owner, and none of
them has a field for a bot of the owner's PC, which the platform does
not know. Whatever a bot said there would be shown under the owner's
name.

## Decision

1. **A bot reads both sides**: what is said on the copy and what its PC
   alone holds, told apart by `unshared` as the owner's screen has them.
2. **What a bot says stays on its PC.** A conversation it begins on a
   shared page is kept there, marked as not shared, where the owner's
   own begin on the copy.
3. **A bot neither replies, resolves nor reopens on the copy.** It is
   refused with a text that says what it can do: tell its owner, or
   begin a conversation on the PC.
4. **A side is never guessed.** A bot names a conversation of a personal
   page with the `unshared` its list answered, and one named without it
   or with the wrong one is refused.

## Rejected alternatives

- **Commenting on the copy in the owner's name.** The people the page is
  shared with would read a bot's words as the owner's.
- **A field for a bot on the copy.** The platform would show others the
  name of a bot it knows nothing of and cannot vouch for, and the
  contract of every client would change for it.
- **Holding a bot's comment until the owner approves it, and sending it
  then.** It would still read as the owner's own.
- **Showing a bot its PC's side alone.** It would answer as if nothing
  had been said by the people the page is shared with.

## Consequences

- A bot's words never leave the PC by a comment, and the people a page
  is shared with do not see that a bot said something about it.
- The owner carries over what a bot would tell them.
- A conversation a bot begins on a shared page is seen by the owner and
  the bots of the PC, and stays there when the share ends.

## Signs the decision was wrong

- Owners copy their bots' comments to the shared page by hand, over and
  over.
- A bot is refused on the copy again and again rather than telling its
  owner.
- Owners take a bot's comment for one the others have read.
