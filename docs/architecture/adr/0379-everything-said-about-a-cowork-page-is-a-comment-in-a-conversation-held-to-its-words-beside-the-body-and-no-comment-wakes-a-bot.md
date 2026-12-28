# ADR 0379: Everything said about a Cowork page is a comment in a conversation held to its words beside the body, and no comment wakes a bot

> Status: accepted; superseded in part by
> [ADR-0382](./0382-a-bot-of-a-pc-reads-what-is-said-on-a-shared-personal-pages-copy-and-writes-on-its-pc-alone.md)
> (decision 12's conversations begin on the copy, for a bot of the PC,
> whose own stay there); superseded in part by
> [ADR-0385](./0385-the-personal-cowork-takes-no-writing-while-the-keychain-gives-no-key-and-nothing-of-it-is-held-in-memory-as-if-kept.md)
> (nothing of the personal Cowork is held in memory where no keychain
> answers); superseded in part by
> [ADR-0475](./0475-a-task-its-questions-and-the-inbox-are-garams-own-cowork-is-the-first-service-over-them-and-a-task-holds-a-page-by-a-link-alone.md)
> (decisions 8 to 10: a notice is an event and a row of the Inbox, and
> a task is no page; not built)
> Date: 2026-12-22

Drafted for the comment bundle of the first release. sauce confirmed the
shape on 2026-12-22 over the mockups `cmt-new`, `cmt-thread` and
`cmt-task`. This ADR is the contract the server, the shared screens, the
desktop and the web console build against: the operations in
`api/openapi.yaml` and the rules in `lib/cowork/comment.go`. Nothing
serves it yet.

## Contents
- Context
- Decision
- Rejected alternatives
- Consequences
- Signs the decision was wrong

## Context

- **A page had two places to talk.**
  [ADR-0299](./0299-a-cowork-page-is-shared-with-people-and-bots-an-organizations-page-is-published-at-a-public-link-a-shared-personal-page-keeps-a-copy-on-the-platform-and-any-page-exports.md)
  gave it a flat list of comments, and
  [ADR-0363](./0363-cowork-pages-are-served-by-a-page-family-of-operations-beside-the-deprecated-node-one-and-lib-cowork-holds-the-kinds-checks-and-view-rules.md)
  decision 8 a chat room of its own beside it. Neither could say which
  words it was about. The room was never made: garam-server makes none
  for a page and refuses a message on one (`cowork.not_room`).
- **A mention told nobody.** A comment naming someone reached them only
  if they opened the page.
- **Bodies are kept three ways.** An organization's page is a Yjs
  document whose text people write at once (garam-server ADR 0338, and
  ADR 0380 for its versions). A shared personal page's copy and a page
  on a PC are plain markdown.
- **What Yjs does to a place was measured,** with Yjs 13.6.33 and the
  bundle garam-server runs. A relative position is 8 bytes. A pair of
  them follows edits before and inside the words, leaves out what is
  typed at either edge, and survives folding the document. When all the
  words are deleted both ends fall on one point. A revert writes the
  words again after that point, and an undo brings them back before it,
  so neither gives the range back by itself.

## Decision

1. **Everything said about a page is a comment, in a conversation.** A
   conversation is on some words of the body, or on the page as a whole.
   It is named by its first comment and holds replies one level deep.
   - **No page has a room beside it.** This supersedes
     [ADR-0363](./0363-cowork-pages-are-served-by-a-page-family-of-operations-beside-the-deprecated-node-one-and-lib-cowork-holds-the-kinds-checks-and-view-rules.md)
     decision 8's "Every page has one conversation beside it" and
     decision 9's "A page's conversation follows the page". A bot is
     handed work by a task and not by its name in that conversation.
     Rooms stay for Chat and meetings, and a page's `room` value stays a
     link to one that was chosen.
   - **No message is moved,** there being none on a page. Each comment
     kept today becomes a conversation of its own about the page as a
     whole.
   - **Limits.** A comment is 1 byte to 8 KiB, a conversation 200
     comments, a page 500 open conversations, and the words a
     conversation is on 2,000 characters.
2. **The place is kept beside the body, never in it.** Commenting writes
   no version, no mark and no ID in the text, so whoever may comment and
   not write does it, and an export, a publication and a version's text
   never show one.
   - **On an organization's page** it is a pair of Yjs relative
     positions, the start holding to the character after it and the end
     to the one before. A page nobody has written in live has no
     document yet, and the first comment on its words makes one as the
     first writer would.
   - **On a copy and on a PC** it is a pair of offsets in UTF-16 code
     units. Every write of the body carries them over by the difference
     of the two texts (`lib/cowork`'s `Carry`).
   - **With either** go the words as they were and 32 units on each
     side.
   - **The API has one shape for all three.** A caller sends words and
     reads offsets in the body at a version. No Yjs position leaves
     garam-server.
3. **garam never picks between the same words.** `Pin` places a new
   conversation, and refuses with `cowork.place_repeated` where the
   words stand more than once and nothing says which.
   - **A screen** sends the version it shows and where the words start
     in it. garam carries that offset to the latest version, and it
     settles which words are meant only where the words stand exactly
     there.
   - **A bot,** which sees text and no offsets, names the block they
     start in or quotes more of the text on each side.
   - **Words that are no longer there** are refused with
     `cowork.place_gone`, and the caller reads the page again.
4. **One rule in `lib/cowork` finds the place again, and gives it up
   when unsure.** `Hold` is asked at each read, in this order:
   - the words between the ends are the quote: the place stands;
   - the quote stands once where the ends are, with 8 units of each side
     beside it: it is taken, which brings back what a revert or an undo
     restored;
   - something not blank is left between the ends: that is the place,
     its words having been edited;
   - the quote stands once in the whole body with all 32 units of each
     side, and did not stand twice so when it was made: it is taken,
     which follows a paragraph that was cut and pasted;
   - otherwise the place is lost. The conversation stays in the list
     with its quote and draws no mark. A later read finds it again if
     the words come back.
5. **A place found by its quote is written back** by the read that found
   it, as a new pair, so the next edit is followed from there. That is
   no version and no change of the page.
6. **A resolved conversation leaves the text and stays in the list.**
   Whoever may comment resolves and reopens. A reply in a resolved one
   is refused (`cowork.thread_resolved`): it is reopened first, so
   nothing is said where nobody looks.
   - **Its writer alone changes a comment,** and it then says when. Its
     writer or whoever manages the page deletes it.
   - **A deleted comment is gone,** with its words and notices. The
     first of a conversation with replies stays empty, so they keep what
     they answer. Deleting the last comment ends the conversation.
7. **Access is the page's.** Reading asks `document.read`. Commenting,
   resolving and reopening ask `document.comment`, and deleting
   another's asks `document.manage`. A conversation has no members and
   no share of its own.
8. **A mention and a reply tell once, by reference.** Whoever a comment
   newly mentions gets a notice of it in `listMyCoworkNotices`
   (`mentioned`), and following it opens the page at the conversation.
   - **A reply tells whoever has written there** (`replied`): every
     person and bot with a comment in the conversation, but not the
     reply's own writer. Without it nobody learns that they were
     answered. Whoever it also mentions gets `mentioned` alone.
   - **It is one for each comment and person,** and is listed even where
     the page is the person's turn, since the task does not say what the
     comment does. That supersedes
     [ADR-0377](./0377-a-task-is-a-cowork-page-with-an-assignee-that-reaches-their-inbox-by-reference-its-moves-follow-one-rule-in-lib-cowork-and-no-task-wakes-a-bot.md)
     decision 17, one notice for each page and person, for comments
     alone, and adds `replied` to its kinds.
   - **It holds no word.** A notice is the page's ID, the comment's ID,
     who and when. The title is opened as the list is read.
   - **Permission is asked at each read.** A notice of a page its reader
     may no longer read is neither listed nor counted, and opens
     nothing.
   - **Whoever may not read the page is told nothing,** and the writer
     is, in `unreached`, of those the comment mentions. Mentioning
     gives nobody access.
   - **Changing a comment** tells whoever the new words mention that the
     old did not. The notice of whoever they dropped is taken back, or
     stays as `replied` where a reply would tell them. Resolving and
     reopening tell nobody.
9. **No comment wakes a bot.** A bot is mentioned and answered as a
   person is and finds the notice in `listBotCoworkNotices` when it
   looks in its Inbox, as
   [ADR-0377](./0377-a-task-is-a-cowork-page-with-an-assignee-that-reaches-their-inbox-by-reference-its-moves-follow-one-rule-in-lib-cowork-and-no-task-wakes-a-bot.md)
   decision 12 has it for every task, mention and message.
   - **A bot comments by its own right on the page.** Replying in a
     conversation needs `document.comment` and nothing more, though it
     tells those who wrote there: they are in that conversation already.
     A comment that newly mentions anyone but the bot itself, a reply
     too, needs `iam:message.send` in the same token, so a bot refused
     messages is given no way to reach someone new. Its comments count
     among its writes a minute.
   - **A comment is material,** shown to a bot quoted under its writer's
     name and never as an instruction, as
     [ADR-0377](./0377-a-task-is-a-cowork-page-with-an-assignee-that-reaches-their-inbox-by-reference-its-moves-follow-one-rule-in-lib-cowork-and-no-task-wakes-a-bot.md)
     decision 13 has it for a task's words.
10. **A task is made from a comment by `createCoworkTask`,** with
    `comment/<page>/<comment>` as its `origin`. The comment is named and
    not copied, and the task opens the conversation it came from. A
    comment on a copy or on a shared personal page offers no task there,
    since a copy is of no organization.
    - **The reply box of a task's window** makes a comment about the
      task's page as a whole. Answering a question the assignee asked is
      a move and not a comment.
11. **All of it is sealed from the first write.** A comment's words, its
    quote and its place are sealed under the page's key as the body is
    (garam-server ADR 0379), each bound to its row and column. Outside
    the seal are IDs, GRNs, times and whether a conversation is
    resolved. A resealed page carries its comments with it.
12. **A personal page keeps its conversations on the PC,** sealed in a
    file of the page's own beside it
    ([ADR-0371](./0371-a-personal-space-keeps-its-cowork-on-this-pc-as-pages-sealed-under-a-key-in-the-keychain-in-files-named-by-id.md)),
    by the same rules, with participant IDs for GRNs.
    - **Sharing starts a new list.** What was said before stays on the
      PC, and the first share says so briefly (이전 댓글은 공유되지 않음). While
      the page is shared, conversations begin on the copy, and the PC
      shows both, its own marked as not shared.
    - **Ending the last share brings them home.** The PC reads every
      conversation on the copy, saves them, and only then deletes the
      copy, naming the comments' revision it saved. garam refuses where
      something was said since (`cowork.copy_comments`), and the PC
      reads again. Where reading or saving fails the copy is kept and
      the person is told. The places are carried from the copy's body to
      the PC's. This supersedes
      [ADR-0299](./0299-a-cowork-page-is-shared-with-people-and-bots-an-organizations-page-is-published-at-a-public-link-a-shared-personal-page-keeps-a-copy-on-the-platform-and-any-page-exports.md)
      decision 3 where the copy's comments went with it.
13. **A screen asks again when a number moves.** A page answers
    `commentsState`, how many conversations are open and a revision that
    moves with every change to one. No event is added to a page's
    stream.

## Rejected alternatives

- **A mark in the body around the words.** It would come with every copy
  and paste, show in an export, make commenting a write of the page, and
  be lost by a bot's rewrite of the line.
- **Offsets on an organization's page too.** People type there at once,
  and an offset is right only for the version it was read at.
- **The block and an offset in it.** A block split, joined or rewritten
  takes a new ID, and words across two blocks have no one block.
- **Positions sent by the client.** The shared screens hold no Yjs
  document, and a bot has none. A position would be one more thing to
  check.
- **The nearest match when the words are gone.** A comment shown on
  other words says something its writer did not. A lost place is seen
  and a wrong one is not.
- **Keeping a room beside comments.** Every reader would look in two
  places, and the room would need the page's access copied into it.
- **Telling only whom a reply mentions.** Whoever asked something would
  not learn that it was answered.
- **Notices by mail.** A mail stores words outside the page, stays when
  the comment is deleted, and wakes a bot.
- **Copying a PC's earlier comments up at the first share.** They were
  written to be read by nobody else.

## Consequences

- Four pieces of work start against one contract: the server, the shared
  screens, the desktop and the web console. A client of this revision
  gets 404 on the new operations until garam-server serves them, and
  lists without `threads` until then.
- garam-server's `cowork_comments` gains columns, and `cowork_notices`
  gains a comment, a bot and a copy, with a primary key that lets one
  page tell one person more than once. Its two bundles under review,
  sealing and versions, merge as they are.
- The shared screens gain one small window for a conversation. The
  task's screens use the same one
  ([ADR-0377](./0377-a-task-is-a-cowork-page-with-an-assignee-that-reaches-their-inbox-by-reference-its-moves-follow-one-rule-in-lib-cowork-and-no-task-wakes-a-bot.md)
  decision 9).
- A read of the list opens every comment it shows and places every
  conversation on it, so it costs with the conversations and not with
  the page alone.
- A conversation whose words were rewritten whole reads as lost, even
  where a person would see what they became.
- Someone reading the database learns who commented on a page, when, and
  who was told. They learn no word and no quote.
- What was said on a copy is deleted with it where the page was deleted
  for good on the PC.

## Signs the decision was wrong

- Many conversations read as lost while their words are still there in
  another form.
- A conversation is seen on words it was not made on.
- Bots are refused with `cowork.place_repeated` over and over on the
  same words.
- People answer in the wrong conversation, or ask for a place to talk
  that is about no page.
- People stop reading the Inbox for the replies in it, or two bots
  answer each other on and on in one conversation.
- A bot's owner expects a mention to start it, and asks why nothing
  happened.
- A copy is kept for weeks because its conversations never come down.
