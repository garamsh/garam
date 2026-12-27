# ADR 0114: The Bots of an engine run on the account the person has in use, and go on with another only where they allow it

> Status: accepted
> Date: 2026-12-23

It replaces decision 3 of ADR 0070, the choice of an account, and the move to the next account in its decisions 4 and 5. It adds to ADR 0109, which has a refused login move no Bot by itself.

## Context

- Until now a Bot ran on the first account of an order that was ready, its own list's or the place's, and went on with the next by itself at a usage limit. A person with a personal and a company account could not say "all of them on this one now" but by ordering the accounts, and could not see which account a Bot was on.
- Going on by itself at a limit spends another account's limit without a word. OpenAI's terms forbid getting around usage limits, so whether to do it is the person's to decide.
- A Bot's own list may leave an account out on purpose: another company's, or one that is billed otherwise.
- Existing places hold Bots with lists of one account, of several, and mostly none.

## Decision

1. **One account of each engine is in use.** The person chooses it, and the daemon keeps the choice in `accounts/switching.json` of its state directory. Until they choose, it is the first of the place's order that was signed in to, and it is then kept as if chosen: a later sign-in, a new order or the end of its login moves no Bot. Where the account in use is removed, the same rule finds another.
2. **A Bot follows the account in use where its own list is empty or names it,** wherever in the list it stands. The list is not rewritten.
3. **A Bot whose list does not name the account in use stays.** It runs on the first account of its list, since the person may have left the other out for whose it is or what it costs. The daemon answers which account each Bot runs on, and the app shows it in the Bot's profile with one button, "follow the account in use", which empties the list. A Bot whose list names removed accounts alone runs on none, and has the same button.
4. **A Bot ends the task it has in hand first.** It is moved as the task ends, before the next one, and one with no task at once. One that waits for a sign-in to the account it ran on, or for the engine to say whose that login is, moves too: ADR 0109 holds it there so that it does not carry a login it may have changed on to another account by itself, and here the person says where it goes. That holds for every account but the one the person chose, so also for one whose login is refused just after the switch. An account the Bot left holds it again only after a new sign-in there, or once the Bot runs there again.
5. **Going on at a usage limit is a switch of each engine,** off until the person turns it on, save Claude Code's, which is on until they turn it off (ADR 0136). Off, a Bot waits for the limit to end, for the whole account's and for one model's alike. On, it goes on with the next account of its own list, or of the place's order where the list is empty, that rests at no limit and needs no sign-in: one that lost its login is passed over. It never leaves its list, never goes from a subscription to a paid key, never from or to a Claude Console account ([ADR 0137](./0137-claude-code-signs-in-to-a-claude-console-account-without-an-api-key-by-the-request-its-own-sdk-sends.md) decision 7), and changes neither engine nor model. With its first task after the limit of the account in use ended it is back there. Where every account rests it waits for the first to end.
6. **A usage limit alone moves a Bot by itself.** A refused login, an engine that did not answer and any other failure do not.
7. **A paid key is never the account in use,** since a Bot spends money only where its own `paidKeys` allows it.
8. **A move takes nothing from a Bot.** Its workspace, its memory and the records of its runs are its own and not the account's (ADR 0109), so all stay where they are. What a task is given of the conversation before it is the same with a move as without one.
9. **A move the Bot made by itself is said once, in the chat.** The first message that runs on the other account names it, and so does the first one that completes back on the account in use: a try there that meets the limit again is not a return, so a limit of no named time, tried again and again (ADR 0070), says nothing each time. The daemon keeps with each Bot what its last message ran on, so a restart says nothing twice. A move the person made is not said: they made it.

## Consequences

- A Bot whose switch is off waits at a limit, and the app says when the limit ends.
- A Bot whose list names several accounts in an order of its own now follows the account in use, and its order counts only where it goes on at a limit.
- Setting the place's order no longer moves the Bots of a place where an account was signed in to.

## Rejected

- **Moving a Bot outside its list, with a word to the person.** The word comes after the work was done on the wrong company's account.
- **Clearing the lists at the update.** What a person wrote is theirs, and nothing would say what it was.
- **Every engine's switch on by default.** The terms of one provider forbid going on without the person saying so.
