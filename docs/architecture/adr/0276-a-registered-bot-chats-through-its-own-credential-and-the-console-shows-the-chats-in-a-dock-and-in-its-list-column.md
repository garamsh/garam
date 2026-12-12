# ADR 0276: A registered bot chats through its own credential, and the console shows the chats in a dock and in its list column

> Status: accepted
> Date: 2026-12-13

Drafted for #2846 and #2847, under #2809 and the owner's mockup 8
(`OChat`). It completes [ADR-0274](./0274-an-organization-has-a-chat-between-its-members-and-bots-that-the-console-shows-first-in-its-menu.md),
whose Consequences name both as not built, and it amends
[ADR-0260](./0260-the-console-shell-is-a-rail-of-organizations-and-a-list-column-that-drills-from-the-organizations-menu.md)
decision 3 in one place: what the list column carries under Chat.

## Context

ADR-0274 keeps a message to a registered bot with the conversation, but
the bot has no route through which to read it or answer, so a person
writes to a bot that cannot reply from the console. A registered bot
already acts on the platform with a credential of its own
([ADR-0255](./0255-a-registered-bot-reads-and-answers-its-mail-with-a-credential-of-its-own-and-the-organization-reads-who-opened-it.md)),
which its owner collects and which reaches its mail and its access
record and nothing else.

## Decision

1. **The bot chats with the same four operations a member does, under
   `/orgs/{org}/registered-bots/{bot}/chat`** and presenting its
   credential: `listBotChats`, `listBotChatMessages`, `postBotChatMessage`
   and `readBotChat`. They answer and take what `listChats`,
   `listChatMessages`, `postChatMessage` and `readChat` do, and are the
   same handlers over who is acting, so a conversation, a page, a cursor,
   an unread count and a read mark are one thing for a person and a bot.
2. **The credential is the whole of the bot's authority.** It names the
   bot, so the sender of a post is the bot and a request never names one;
   a credential of another bot or of another organization finds the bot
   not found; a session, the owner's and an administrator's included,
   finds the routes unauthenticated, as ADR-0255 decided for the mail.
   The routes ask no `iam:chat.*` action, since those apply to
   `Iam::User` alone and a bot holds no role in the organization;
   what the bot may do is what the chat lets any participant do.
3. **What the bot sees is what a member sees of their own.** Its direct
   conversations and the groups it is in; a conversation with a
   participant who has left stays readable and closed. A conversation
   between two others is not found by it, and a bot that was never
   written to or by finds nothing.
4. **The credential ends with the registration,** so the bot stops at
   once when its registration ends, and what it said stays in the
   conversation for the member to read, closed.
