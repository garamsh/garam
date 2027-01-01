# ADR 0491: An organization's bot names what its task failed for with its answer, and a screen says it in the reader's language

> Status: accepted
> Date: 2027-01-01

## Context

Where the credit of an organization's key was spent, the chat showed the
engine's own words, `Credit balance is too low`, as the bot's answer. The
person was not told that the bot had failed, nor in their language, and
the words are of the account that pays (#3408).

A bot of a PC has this already: its daemon names a failed message's reason
from an open enumeration (interface 12's MSG-12), and the desktop says it
under the message. A cluster's bot has no daemon. All that garam holds of
its turn is the answer, and a report that says it failed, which may be lost.

## Decision

1. **The reason goes with the answer.** `replyBotChat` takes `failure`, with
   a `reason` and whether it stands `alone`, and garam keeps it with the
   message. The reasons are the daemon's names: `balanceEmpty`,
   `credentialRefused` and `usageLimit`. The enumeration is open.
2. **It is told by the kind of the engine's error, else by its status,** and
   never by its words. Claude Code gives a refusal a kind on the line of its
   notice. A 400 is told only by that kind, a 401, 402 and 429 by the status
   too. Where neither tells, the answer is as before.
3. **What the engine said of it is not sent.** The answer holds what the model
   had said by then. Where it had said nothing, `body` is a fixed English
   sentence, for a garam and a screen of before, and `alone` says so.
4. **A screen says a reason it knows in the reader's language,** as the line of
   a failed message, below what the bot said, or in place of a body that
   stands alone. For one it does not know it shows `body`.

## Rejected alternatives

- **The reason in the report of the work.** A report is sent at most every two
  seconds and may be lost, and a screen of before shows none of it.
- **garam reading the reason from the answer's words.** The words are the
  engine's and change with it, and a bot that writes of a spent credit would
  read as one.
- **No body where the reason stands alone.** A garam of before refuses an empty
  one, and a screen of before would draw nothing.

## Consequences

- An engine that names no kind and no status has no reason shown. The ACP
  bridge tells a refused credential alone.
- A key that is taken but may not do what was asked, a 403, is not told
  apart from other failures.

## Signs the decision was wrong

- Failed turns of organizations' bots mostly carry no reason.
- An engine's own words are again read in a chat.
