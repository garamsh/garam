# ADR 0417: A bot's work has a name the bot gives it, and its steps and output are shown to the person of the conversation alone

> Status: accepted, not built; supersedes in part
> [ADR-0398](./0398-the-menu-holds-the-persons-own-space-above-the-chosen-organization-one-mark-shows-what-a-bot-is-doing-and-a-person-has-a-bot-of-their-own-do-a-task-of-theirs.md)
> (decision 6, "never in words", for a bot's owner alone) and
> [ADR-0413](./0413-a-chat-is-named-archived-and-deleted-where-it-lives-and-deleting-it-removes-the-engines-record.md)
> (decision 7); superseded in part by
> [ADR-0447](./0447-an-owner-talks-with-the-bots-of-their-pc-from-their-other-devices-through-garam-which-carries-only-what-the-devices-sealed-for-each-other.md)
> (decision 10: a PC with remote use on tells garam no name);
> superseded in part by
> [ADR-0476](./0476-the-web-keeps-the-console-alone-of-its-screens-for-work-and-an-organization-is-managed-there-alone.md)
> (decision 10: no name leaves a PC for garam; not built);
> superseded in part by
> [ADR-0513](./0513-a-list-on-the-same-pc-calls-an-unnamed-work-what-the-conversation-does.md)
> (decision 1: what a list of the same PC calls an unnamed work)
> Date: 2026-12-24

This is the whole decision. The bot's contracts are bot ADR-0117's and
the server's part is garam-server's ADR-0418.

## Context

A person sees that a bot works and not what it does, for how long, or
whether it still moves, and cannot stop one piece of work without
stopping the bot. The engines tell a different amount: all say which
tool runs, Claude Code and OpenCode also a phrase the model wrote for a
command, and none counts the progress of a running command.

## Decision

A **work** is what a bot does for one message. A **step** is one tool
call of it.

1. **The bot names its work** with a tool of garam's, `name_work`,
   called together with its first other tool: a short phrase in the
   person's language and, where the bot knows them, how many are done of
   how many. garam starts no model to write a name.
   - The tool's description is one or two lines and says to write
     nothing personal, such as a person's name, a contact or a secret
     value, and to copy nobody's text. The tool changes nothing, so it
     is marked as such and no engine reviews it, and an automation's
     list of allowed tools always admits it.
   - A name is one line of at most 60 characters, and a longer one is
     cut. One that holds what has the form of a secret is dropped, and
     the work has no name.
   - Without a name, the conversation's own screen shows the first line
     of the person's message, which it already holds. A list shows
     "Working". That line is never sent to garam as a name.
   - A bot doing a task of its owner's organization (ADR-0398
     decision 13) is not given the tool: its list is closed, and its
     work is named by the task's title.
2. **A step is said in a person's words**: the phrase the call carries,
   or the word of the table below with what it acts on, such as "Edit
   file retry.yaml". A tool that is not in the table is shown by the
   title or name it gives itself, and one with neither as "Working".
   - Its times are read off the clock of the place that runs the bot.
   - It failed where the engine says so or its command ended with a code
     other than 0, which is shown.
   - A count is shown only where the bot gave one with `name_work`.
     garam reads none out of an output.
   - The card shows the newest five steps and one line for those before.
     `name_work` is no step.
3. **A step's output is kept, capped and with secrets taken out.** One
   step keeps 32 KiB, its beginning and its end, one work 256 KiB and
   200 steps. Past that the oldest go, everywhere by the same rule, and
   the work keeps the number of all its steps.
   - Output is kept 7 days. A work's name, steps and times are kept as
     long as the chat, and all of it goes with the chat in the same
     deletion.
   - Secrets are taken out before anything leaves the bot's own process
     or daemon: the values the place gave the bot, whatever has the form
     of a key or token, and the whole content of a file that holds
     secrets. It covers names and commands too, and a secret that
     arrives in two pieces.
   - What garam-server keeps of a name, a step and an output is sealed
     under the organization's space key. Where the key cannot be had the
     words are dropped, never kept open.
   - In an organization's chat the output of the bot's own shell and
     file tools is shown and no other, and not where it repeats what a
     garam tool or a connector answered the bot, in this conversation or
     another's: its reader may not be allowed what the bot is. A name
     and the words of a step are held to the same.
   - Where garam has no output while a command runs, the step says that
     the output comes at the end. So it does for Claude Code, whose
     running output is in a file it does not document; reading it is
     left for later.
4. **Who sees what** is the table below. A work is of one conversation,
   and only the person of that conversation is shown its words. In an
   organization's chat, steps and output ask that the person may still
   chat with the bot.
5. **A number beside a work is the number of rows it opens**, always.
   In a list the rows are the work in hand, the works that wait, and
   those that ended within the last hour. One that waits has no name yet
   and is shown as "Waiting", "기다림". Subagents are steps of the
   chat's card and are not counted in a list. With one running and none
   other there is no number and no arrow. A bot still does one work
   at a time; doing several at once is a decision of its own.
6. **Stop ends the work of that conversation alone.** While the bot
   works and the message box is empty its button stops; with text in it,
   it sends, and the message waits its turn. The bot goes on with what
   waits, and what it had said is kept, with "Stopped" on its work and
   no message of garam's in the bot's name. Stopping the whole bot stays
   where it is. Deleting a chat stops its work first, on a cluster too,
   which replaces ADR-0413 decision 7.
7. **An ended work is a line above its answer**, how many steps and how
   long, and an entry of the chat's work record in the side panel. Both
   are kept where the chat is: this PC's store or garam-server. They
   outlive a restart of the daemon and of the app.
8. **"No news for 3 minutes"** is shown once the engine has sent nothing
   for 3 minutes: no message, no tool call or result, no output. The
   time is the place's, sent with the work. It says nothing of the
   connection: a daemon that has not answered for 15 seconds, or a bot
   whose report to garam ran out after 90 (ADR-0398), is shown as
   disconnected.
9. **Words go only to an opened conversation.** Steps and output are
   sent while its person has it open, at most once in 2 seconds, and
   once whole at the end. Otherwise a work sends its start, its name and
   its end. A list on screen is read again every 15 seconds, and at once
   when its person writes or stops something; one that is not on screen
   is not read. The presence of a bot stays without words, for everyone.
10. **The owner of a PC's bot sees its works by name wherever they are
    signed in**, in the app on another PC and on the web, and nobody
    else does.
    - The one word that leaves the PC is the short name the bot gave.
      With it go the bot, a random number for the work, whether it runs
      and how long ago it began and ended. No text of a chat, no step,
      no command and no output is sent.
    - A work with no name is not sent. It shows as "Working", never by
      the first line of a message.
    - garam-server keeps the name sealed under the owner's own space key
      and answers it to the owner alone, by a route of its own. An
      organization's admins, teammates and bots get it in no list, no
      error, no log and no audit record, and the presence of the bot
      stays without words.
    - A name is kept while its work runs and for one hour after it
      ends, and one hour after its PC was last heard at the longest.
      The hour is garam-server's own. Deleting the bot deletes its names
      in the same deletion. Deleting the chat on the PC, or signing the
      PC out, takes them back.
    - The PC sends all it has as it starts and after a report that
      failed, which replaces what garam-server held. So an end or a
      taking back that was lost does not leave a name behind.
    - A name is taken from the bot's registered owner alone. Whoever
      else may run the bot on their PC sends none.
    - ADR-0398 decision 6 keeps the daemon's summary at home, as it can
      hold a chat's first line. That stays: the summary is not sent, and
      a name comes from the bot's own call alone.
    - These are tests of the change that builds it, not only words here:
      one name made for the test is looked for in every answer, error,
      log line and audit record that anyone but the owner can reach.
11. **An older daemon or bot process shows what it shows today**,
    "Working" with no card, and nothing fails for it. An older
    garam-server is asked again after an hour.

### The words of a step

| What the tool does  | Korean        | English         | What it acts on   |
| ------------------- | ------------- | --------------- | ----------------- |
| Reads a file        | 파일 읽기     | Read file       | the file's name   |
| Changes a file      | 파일 고치기   | Edit file       | the file's name   |
| Makes a file        | 파일 만들기   | Create file     | the file's name   |
| Searches files      | 파일에서 찾기 | Search files    | what it looks for |
| Runs a command      | 명령 실행     | Run command     | the command       |
| Reads a web page    | 웹 페이지 읽기 | Read web page  | the host          |
| Searches the web    | 웹에서 찾기   | Search the web  | what it looks for |
| Starts a subagent   | 보조 작업     | Subtask         | its description   |
| Uses a skill        | 스킬 쓰기     | Use skill       | the skill's name  |

garam's own tools have their words where the app that serves them has
them.

### Who sees what

| Where                | The person of the conversation                  | Everyone else who may see the bot |
| -------------------- | ----------------------------------------------- | --------------------------------- |
| The chat, its panel  | name, steps, output, record                     | nothing: the chat is not theirs   |
| The chat list        | name, number, times                             | the working mark                  |
| My bots, on the PC that runs the bot | name, number, times             | not shown                         |
| My bots, elsewhere   | name, number, times of the named works, or "Working" | not shown                    |
| Teams and profiles   | "Working"                                       | "Working"                         |

The page a bot works on is told as ADR-0398 has it, its title to those
who may read it.

## Consequences

- A name costs the tokens of one short tool call for each work, and the
  tool's definition in every request.
- An engine that skips the tool leaves its work named by the person's
  own message in the chat, and unnamed in the lists.
- A person who may chat with an organization's bot reads what its shell
  printed, with secrets taken out. A secret of no known form that the
  place did not give the bot is not recognised.
- Away from the PC the owner sees the works their bots named and no
  others, so the number there can be smaller than on the PC.
- A name can still hold something personal that the bot wrote against
  the tool's description; no rule recognises a person's name. The seal
  keeps it from a reader of the database. garam-server opens it to
  answer the owner, so whoever runs garam-server with its keys could.
- garam-server holds output for 7 days. Asking the bot's place for it
  when it is opened was considered: a bot that is off would answer
  nothing, and every opening would wait on the place.
- Live output differs by engine: Codex sends it, and OpenCode and
  Claude Code give it at the end.
- What a bot rewrote of a connector's answer, copied to a file before
  its process last started, or fetched with a program of its shell, is
  not recognised as the connector's, nor is a piece of it shorter than
  24 characters.
- A list can be 15 seconds behind.

## Signs the decision was wrong

- Most works of an engine have no name of the bot's.
- A connector's words are found in the output of an organization's chat.
- A secret is found in a kept step, or a person's name in the name of a
  work.
- "No news" stands over works that end well, or a stuck work never has
  it.
- People stop the whole bot to end one work.
