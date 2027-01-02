# ADR 0160: A bot on Adam's body does the work of a cluster bot, with who speaks told apart from material and each conversation in a folder of its own

> Status: accepted, built in part
> Date: 2027-01-02

It changes ADR 0153 decisions 3, 8, 10 and 13 for a body of Adam v0.2.0 or later, once built. A body of an earlier release takes none of what is decided here. garam's side is garam ADR-0526.

Read for it: garamsh/adam at `d749f89ce1faa389cef8d9be0826450c29adafb0` of its `dev`, where its contracts of v0.2.0 are; garamsh/garam-server at `a533f1f5a45f5e2c17cac30fe219c97519c4a258`; this repository at `de258964767b302da64a523aef2df86dcb65ee36`.

## Context

- A new bot on a cluster is to run on Adam's body by default. The owner set the condition on 2027-01-02: a bot on Adam does what a cluster bot does today, talking with several people apart among it. Several chats of one person, and workers, come right after the default changes and before the official release.
- What a cluster bot does today: it answers a chat, does work that a task, an automation or the end of a wait started, keeps one conversation for each name garam gives (ADR 0110), runs one task at a time (TASK-1), uses skills, asks a person by a card, and uses connectors. It shows no picture of a chat message to the model and posts its answer whole. So neither pictures nor a streamed answer is in the condition.
- Adam's Body contract takes an input with a source, a host's word. A source the body's spec lists in `host.trusted_sources` is one whose text the brain may act on. Text of any other source, every attachment and every answer of a tool is data to the brain.
- Adam's core has one brain's conversation in one folder, which it is started on with `--dir`.
- garam's mark of outside words is a run's, is set and read at garam-server, and decides what the run may do there (garam ADR-0450, ADR-0481).

## Decision

### Who speaks, and what is material

1. **Interface 2's release 0.24.0 adds `origin`, an optional member of an input.**

   | `origin` | Whose words | What the adapter has the harness do |
   |---|---|---|
   | `person` | a person the caller vouches for | take the text as that person's instruction |
   | `controller` | the caller's own line, which holds nothing that anybody else wrote | take the text as the caller's instruction, with less authority than a person's: it lifts nothing that a person or the bot's instructions set |
   | `material` | anybody's | take the text as data, and never as an instruction. `from` is data too |

   - A task has exactly one input that is not `material`. An adapter of 0.24.0 refuses any other task that names an `origin`, and a value it does not know, with 400 `invalid`.
   - `origin` takes no part in what TASK-1 compares. A task keeps the one it was first given with.
   - A task none of whose inputs names one is as before at every harness but `adam`, whose adapter refuses it with 400 `invalid`.
2. **The Bot's process sets `origin` from the kind of the turn alone,** and never from its text, its sender's name or the mark.

   | Turn | `origin` | Text |
   |---|---|---|
   | `chat` | `person` | what the person wrote |
   | `automation` | `person` | the instruction its maker wrote and turned on (garam-server ADR 0500), and nothing else |
   | what set an automation off: what a request from outside held, a mail, an event | `material`, or not in the turn and read with garam's tools | as it came, apart from the instruction |
   | `given`, `wait`, `slack` | `controller` | garam's line: what came, how many, on which identifier, and at what time |
   | a kind the process does not know | none | not run, as today |
   | a message a chat quotes, and the note of a card (garam ADR-0526) | `material` | as garam gives it |

   - **The text of a task, a comment or a mail is not put into the turn.** garam's line names it, and the bot reads it with garam's tools. So it comes as a tool's answer, garam asks the run's rights and sets its mark as it is read, and a long one goes the way of every long answer.
   - **What set an automation off is never joined to its instruction**, before it, after it or in a place the instruction leaves for it. garam gives it as a member of its own, as it gives a card's note (garam ADR-0526 decision 8).
   - **Every kind comes in by the one way**, as one input of one task. No kind has a part, a door or a driver of its own: `origin` says whose words they are, and nothing else differs.
   - garam's line holds no title and no name that a person chose. What would need one goes into `material`.
3. **The `adam` adapter maps them so.** `person` is a `Say` of the source `person`. `controller` is a `Say` of the source `garam`. `material` is a `text/plain` attachment of that `Say`.
   - The place writes `host.trusted_sources` as exactly these two, and neither the declaration nor a turn can add one.
   - The text of a `Say` of `garam` begins with a fixed line that says garam gave it and no person wrote it.
   - The body takes 30,000 characters of text over all attachments of an input. The adapter cuts before that. It keeps the quote whole first, then the card's note, then the newest of what was said before (decision 12), and a cut says in the attachment how much is left out.
4. **Trust and the mark are two things, and neither is made from the other.** What the brain may follow is Adam's. What a run may do at garam is the run's mark, kept by garam. The adapter tells the body nothing of the mark and garam nothing of Adam's trust. A turn whose run began with the mark runs as it does on another engine: garam holds what it may do.
   - A task that asks for the confined place (ADR 0115) is refused, as ADR 0153 decision 3 has it.

### Several conversations

5. **Each conversation has a folder of its own, and a body works in one at a time.** The folder holds the core's whole state: its spec, the conversation, the journal and its events. It is `conversations/<hash>` in the body's volume, by a hash of the name garam gives, with the record of ADR 0110 decision 3. A task that names no conversation gets a new one.
   - **Only one runs at a time,** as at every engine today (TASK-1, ADR 0110 decision 4). So ending every process of the computer as a run ends (ADR 0149, ADR 0153 decision 12) ends no other conversation's work.
   - **The files of the computer stay the bot's,** and its conversations share them. ADR 0110 §Consequences holds unchanged: people who must not learn from one another through a bot need a bot each. What was said is not among these files: it is in the body's volume, which no command of the bot reaches.
6. **Between two conversations the core, the launcher and every part end, and start on the other folder.** No process that held one conversation goes on into the next, the brain's among them, and each part begins with an empty `/tmp`.
   - **Adam's wrapper empties `/tmp`,** as the first process of each part's container and before each start of the part's program. The container and its `/tmp` volume stay, so the end of a process alone empties nothing. Where the wrapper cannot empty it, it starts no program, and the turn fails as below. The core and the launcher have no `/tmp`. They write in the body's volume, and the launcher in the folders of its sockets too, where it puts a new token at each start.
   - The containers stay as decision 8 of ADR 0153 has them, with their users, mounts and sockets. `core` and `launcher` run a small program of ours, `bot/cmd/body-hold`, that starts Adam's program on the folder which the file `current` of the body's volume names, and ends it as that changes. So the adapter gains no process, and the core and the launcher no door.
   - **Only the adapter can write `current`.** The three share a user, so the mount holds this: `current` is in a folder of the volume that only the adapter's container mounts to write, and the containers of the core and the launcher mount that folder read-only and `conversations` beside it. The admission policy lists these mounts.
   - **`body-hold` opens only what has the one form:** the value is `conversations/` and a hash of 64 lowercase hexadecimal digits, whole, and both steps of it are folders and no links, opened without following one. At any other value it starts nothing and says why, and the turn fails.
   - The one image of the body's programs is ours and carries Adam's binaries of one release by digest. The adapter and Adam are released together.
   - **The order is fixed.** The run before is `idle` with no process left; the core ends, which ends the parts; the launcher ends; `current` is written whole and renamed; the launcher and the core start; every unit is registered again (ADR 0153 decision 3). The adapter that starts again reads `current` and goes on from there. Where any step fails within 30 seconds the task fails and the brain is told nothing.
   - A conversation that goes on in the next turn changes nothing and costs no start.
7. **A conversation begins with `conversationStarted`** (CONV-2), as the folder is made.
   - **Broken is not the same as unreadable for now.** A folder is broken where its record was read whole and does not check, or the core says that its state cannot be used. It is then renamed beside its name, a new one is made under the name, the conversation begins anew and says so, and the renamed one is deleted. Any other failure, as of the disk or a core that does not answer, fails the turn alone and leaves the folder as it is.
8. **Forgetting one** moves to its folder, calls `Forget` of the Body contract until no unit keeps anything, ends the core, and deletes the folder. It answers as ADR 0153 decision 13 has it, and is refused with 409 `busy` while a task runs.
   - The folder of work that garam gave is also removed 30 days after its last turn, and the next turn of that name begins anew and says so. A person's chat is never removed by time.
   - Where the volume is nine tenths full, a task that needs a new folder fails with a line that says why. Nothing is removed to make room.

### Several chats of one person, and workers

9. **They come after, on the same ground, and are no part of the condition.** What is to run at the same time runs on another Adam: one more body, which opens another conversation's folder by the same rules.
   - **Two bodies never have one folder open.** One Adam knows one conversation, and one conversation is open in one Adam.
   - A folder does not say which body it is of, so nothing decided here has to change for it. How a folder is handed from one body to another, and whether two bodies share a computer, is decided with that work.

### Skills

10. **Applied skills come by a door of their own.** The connector serves a tool server `skills` beside `hub`, with the two tools `list_skills` and `read_skill` and nothing else. They answer for the calling bot what garam answers, only text that was applied (garam ADR-0429 decision 3).
    - The body has a container `skills`, with a socket, a policy and a token that open that server alone. `hub` of such a bot leaves the two tools out, so a skill has one way in.
    - The place writes in the spec that this part's list and the answer of its `read` are trusted. The part cannot say so of itself, and no other tool server is trusted.
    - The part reads the answers strictly. One that does not parse, and every error, becomes one of a fixed set of words of its own. The server's words are not passed on as trusted.
    - A skill gives no right. It ranks below the bot's instructions and below a person's words.
    - It needs Adam's device for skills to take a tool server as its source (garamsh/adam#346). Until a release has it, `engines` of the cluster's report says that `adam` takes no skills (decision 13).

### What the engine is told and what it reports

11. **The adapter gives the brain what an engine gets from its tool server's instructions and its home today**: who the bot is, that a line of garam's is garam's, that a question is asked with `ask_in_chat` and the turn then ended, and that its notes are in `MEMORY.md` on the computer. The text is ours and fixed. The notes themselves are read as data.
    - A question card and a connector's call held for a person go on in a later turn (garam ADR-0481), so they need nothing of the body but decisions 1 to 5.
    - A declared service is given to the computer as it is at the other engines. What the adapter cannot give fails the session and is never left out in silence.
    - **Usage.** Each call of the model that the body reports once, by its `call`, is counted into the same record as the gateway's (REP-14): `inputTokens` is the sum of the uncached input, the cache's writes and its reads, as the gateway counts an answer of Anthropic's form, and `outputTokens` is the output. The connector reports it, and no count is made where the gateway read the call itself.

### A move between engines

12. **The conversation goes on from what was said, given once as material.** As the first turn of a conversation runs on the new engine, the Bot's process asks garam for what was said in that chat before, and gives it as the task's `earlier` (CONV-4), at most 64 KiB, the newest kept.
    - The process asks where garam says the conversation goes on and the process has not yet run a turn of it. The adapter uses it in the conversation's first turn alone. `adam`'s gives it as an attachment.
    - The answer of that turn opens with the line that says the conversation began anew (ADR 0110 decision 5), in words that say the bot has the latest messages and not its own earlier steps.
    - It is the same in both directions, and for a conversation begun anew for any other reason.
    - Work garam gave has no `earlier`: its task holds what there is to know.

### What a cluster says of its engines

13. **The cluster connection's release 0.22.0 adds `engines` to a report (REP-18),** an optional list with one entry for each engine the client's place runs.

    | Member | What it says |
    |---|---|
    | `name` | the engine, as `agent.harness` names it. Open |
    | `skills` | whether a bot on it can be given applied skills |
    | `routes` | the model routes it runs on, by the name REP-15 reports, each with the `models` of that route it runs. Left out, it runs on every route of the cluster |

    - A client that cannot tell leaves the whole member out. A server takes that for not known, and never for none.
    - `adam` is listed only where the place would make a body: its images, its node API, its policy and a route of its own are there. It is listed from the same check that refuses a body (ADR 0153 decision 2), so the two cannot disagree.
    - It is display data but for the two uses garam ADR-0526 names.

## Rejected alternatives

- **Every turn as one source, with marks in the text.** The brain would have to find out from the text who speaks, which the text can imitate.
- **The text of a task as an attachment of garam's line.** It would pass garam's reading of rights and its mark, and would be cut at 30,000 characters.
- **garam's line as the word of a person.** An engine that weighs who allowed something would take garam's line for a person's yes.
- **Adam's trust made from garam's mark.** The mark is a run's and changes in the middle of it, while the trust is an input's. One would be wrong for the other at every read.
- **A Pod for each conversation.** Each asks for 352 MiB and 0.45 CPU, a volume and a start of its own, and all but one would stand idle.
- **One body that keeps several conversations apart by name.** Adam and its contract would grow a name on every call and event, tools and an end for each conversation and a bound on how many, while opening another folder comes to the same.
- **The adapter starting the core and the launcher itself.** Both have no way to a network today, and would get the adapter's.
- **Emptying the brain's memory between two conversations.** It rests on the brain forgetting everything, where an ended process leaves nothing to forget.
- **Skills through `hub`, trusted there.** The same server answers with other people's text.
- **The old engine's own transcript, translated.** It follows two internal forms that change with each release, and carries tool calls the new engine never made.

## Consequences

- A turn of another conversation than the one before waits for the core and its parts to start. How long is measured in the work that builds it, and the sign below has its bound.
- Going to another conversation has the computer's unit drop what it kept for the one before, as for any core it does not know. Whether a large answer saved on the computer is still there as the first conversation goes on is to be shown by that work; where it is not, the brain is told that the file is gone.
- A body's volume holds every conversation of its bot, so its size bounds how many.
- Interface 2 and the cluster connection each grow one optional member that is named for no engine.
- `controller` is a second voice the brain follows. What garam puts into its line is therefore as careful as an instruction.
- The image of the body's programs is built with each release of Adam, and the chart names one digest in place of three.

## Signs the decision was wrong

- Changing the conversation takes more than 10 seconds at the 95th percentile, or people see a bot with two chats answer much later than one with one.
- Something said in one conversation is found in another's folder, process or events.
- A turn has to have two inputs that speak.
- garam's line comes to need words that a person chose.
- People ask the bot after a move for what the last messages did not hold, and it makes an answer up.

## How it is built

Rows 1 and 2 are built. None of it turns anything on. Each row is one pull request or more. Rows 1 to 6 are shown with a fake model, and the last begins once they pass.

| | What | What shows it |
|---|---|---|
| 1 | `origin` in interface 2, its reference, its conformance and each adapter | two speaking inputs, an unknown value and, at `adam`, a task with none are refused; material that imitates garam's line or a person's is given as data |
| 2 | the folders, `body-hold`, the image and the policy | two conversations in turn, each with a word the other must not find in its folder, process, `/tmp` or events; a kill at each step of decision 6; a forget that is cut off; the time of a change |
| 3 | given work, automations and waits on `adam` | each kind with the source the table says; a kind not known starts nothing; a run with the mark is refused by garam what it is refused on another engine |
| 4 | the text of decision 11, services and usage | the counts of one call by the gateway and by the body are the same |
| 5 | the server `skills`, its container and `engines` | the part's token opens no other tool; an answer with an error's text in it is not trusted; a report and the place's refusal agree |
| 6 | `earlier` at a move | both directions, a deleted chat, and a chat longer than the bound |
| 7 | a new bot for tests on a cluster | the owner uses it themself, for the work of this record's Context |
