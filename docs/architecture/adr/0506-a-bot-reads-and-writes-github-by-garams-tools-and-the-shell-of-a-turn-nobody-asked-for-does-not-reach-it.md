# ADR 0506: A bot reads and writes GitHub by garam's tools, and the shell of a turn its owner did not ask for does not reach it

> Status: accepted, not built; amends
> [ADR-0505](./0505-each-piece-of-a-bots-work-has-processes-and-rights-of-its-own-so-a-bot-has-several-chats-and-workers-at-once.md)
> (decision 8, the sites a worker reaches)
> Date: 2027-01-02

## Contents
- Context
- Decision
- Consequences
- Signs the decision was wrong
- Options considered

## Context

- A bot that builds software works on GitHub all day: it reads pull
  requests, checks and logs, writes pull requests and comments, and
  merges.
- Much of what stands there is written by people who are not the bot's
  owner, and some of it by anyone at all.
- A turn that garam starts runs with nobody watching.
- The shell of a bot reaches GitHub by `git`, `gh` and any HTTP client.

## Decision

### The tools

1. **garam has its own tools for GitHub,** for a personal bot on a PC.
   The hub calls GitHub with the owner's sign-in, which enters no turn.
   They serve **the repositories the owner picked** and no other.
   - They read pull requests, checks, CI runs, issues and a
     repository's history and files.
   - They write pull requests, issues, comments and reviews, control a
     CI run, merge, start a workflow and publish a release.
   - They fetch and push branches, by fixed commands of the daemon's in
     a sandbox that sees the one repository, with no hook and no
     command of the repository's settings run.
   - None passes a query of the bot's to GitHub, searches outside the
     picked repositories, widens the sign-in, changes a repository's
     settings, people or secrets, or deletes an issue.

### What is read

2. **A text is given only where everyone who wrote it may write to the
   repository:** its author, whoever edited it, and for a title whoever
   renamed it. Where that cannot be read, the text is hidden.
   - A commit's message is written by every author it names and by its
     committer. A merge's message, into which GitHub puts names and
     titles of what was merged, is not given.
   - The owner says for each repository which apps they trust. At first
     none is. An app is known by GitHub's number of it, not by its name.
   - An answer says how much was hidden and why, and neither the words
     nor the names.
   - A branch's name, its paths and its diff are given where the branch
     is in the repository itself and the pull request's author may
     write; else the changes are only counted. Commit messages are given
     where the branch is in the repository itself.
   - A branch other than the default one is neither read nor named where
     a pull request from it is by someone who may not write, whoever
     opened that pull request. A branch a merge queue made is neither,
     ever. A branch no pull request is from is read as the repository's
     own, whoever pushed it: an app the owner does not trust among them.
   - No title or body is given of an issue moved from another
     repository.
   - A repository's files and history are read at a branch or a tag of
     it, by the commit that name points to, and never at a commit or a
     ref the bot names.
   - Of a binary file, a link, a submodule or an entry of a mode garam
     does not know only the kind is given, but a diff shows where a link
     leads as its text. A release's text is not given: GitHub words one from the titles of
     pull requests.
   - The state of a check or a job is always given, and a run is told by
     its workflow's file, never by the name the workflow words for it.
     A run's branch and its jobs' names are given where decision 3 holds
     for the run, the owner's allowance aside; another check's name
     where the commit is the repository's own. Else a name is given only
     where a check of the default branch's own has it.
3. **A CI log or a file a run left is given only where all of these are
   read and hold,** and else the state and job names alone:
   - the run's head is in the repository itself;
   - its event is `push`, `pull_request`, `merge_group`, `schedule` or
     `workflow_dispatch`;
   - who began it and who ran it last may both write. GitHub's merge
     queue counts on the default branch and a protected one;
   - for a pull request, everyone who wrote or renamed its title and
     body may write;
   - for a merge group, the pull request's branch is in the repository
     too, its title and body are so written, and what it was queued on
     is already in the branch it lands on;
   - the owner allowed the workflow. Until the owner chooses, those are
     allowed that only these events begin, a scheduled one left out.

   A trusted app's notes on a check are given only for the head of a
   branch of the repository other than the merge queue's. GitHub shows
   a private app's number to its owner alone, so the notes of one the
   owner trusts and does not own stay hidden.
4. **What was read so bears a narrow mark, "the writers of this
   repository".** It stays narrow through a wait, the start of a worker
   and the wake they bring. Words of another repository or any other
   outside words beside it make it the mark of outside words
   ([ADR-0450](./0450-a-change-in-a-bots-inbox-or-the-end-of-a-wait-wakes-it-with-one-line-and-work-that-began-in-outside-words-stays-restricted.md)),
   and elsewhere it counts as that mark.

### What is written

5. **The tools are a connector's and follow its rules.** A **heavy**
   write is a merge or an entry of the merge queue, an approving review,
   the start of a workflow and a release.

   | Turn | Read | Write | Heavy write |
   |---|---|---|---|
   | the owner's chat | yes | yes | yes |
   | a wake by a wait or a worker | yes | as the turn that began it | by the repository's switch, else the owner is asked |
   | an automation | where its list names the tool | where named | where named and the switch is on |
   | work of another bot of the owner's | yes | yes | as a wake |
   | a worker given the connector | yes | yes | by the switch, else refused with the word to ask its lead |
   | a turn with the mark of outside words | yes | by the rules for a marked turn | the owner is asked |
   | a marked worker, given work that others asked for, a restricted task | no | no | no |

6. **Each picked repository has three switches for heavy writes,** all
   off at first: merge and approve, start workflows, releases.
   - Also with the switch on, the owner is asked before a merge of a
     fork's pull request or of one with words hidden from the bot.
   - A merge names the reviewed head and is refused where it moved. No
     tool passes a branch's protection.
   - A workflow starts only where the owner allowed it, on the default
     branch.
   - A forced push goes only to a branch of the bot's own and names the
     commit it replaces. No push goes to the default branch, forward or
     forced, and none to a protected branch by force.

   The first version of the writes refuses three that decision 5's table
   lets on, each with a reason the bot can give its owner:
   - every write from a wake, until a wait keeps what kind of turn made
     it;
   - every write of a worker, until a worker's connection to the hub
     opens that cell;
   - every write that needs the owner's confirmation, until a card asks
     them for one of garam's own writes.

### The shell

7. **The shell of a turn that the owner did not ask for reaches no
   GitHub:** a wake by a wait, a worker or another bot's message, an
   automation, given work, and every turn of a worker. The shell of the
   owner's own turn reaches it, and what the turn does from then on
   bears the mark of outside words.
8. **The daemon's proxy of the workspace holds it:** it judges the
   connections to GitHub.
   - A connection is written down for its turn before it is opened, and
     refused where that cannot be written.
   - A connection of an earlier turn carries nothing in a later one.
   - A connection goes only to the place it named.
   - Once the owner who holds the bot's browser has put an input to it,
     that browser reaches GitHub for the owner, recorded for no task. A
     page of GitHub's is shown to the bot only as a connection there
     would be let through.
   - Once a task has ended, no connection is opened until another
     begins.
   - The daemon says on each tool call and on a message's answer that
     the turn reached GitHub, and the hub marks the turn before it acts
     on either.
   - The hub says which message's task must not reach it. A place that
     cannot hold that ends the message unrun, with a reason.
9. **A bot whose shell garam cannot hold so is given neither a wake by a
   review or a comment nor the tools that read what people wrote.** The
   same holds, for the wake, where an engine's own web search cannot be
   turned off in a turn that the owner did not ask for.

## Consequences

- Reading, fetching, pushing and watching CI work in every turn by the
  tools, and mark it no more than narrowly.
- A build that downloads from GitHub by itself is refused in a turn the
  owner did not ask for.
- A `git fetch` in the shell marks the owner's turn.
- The history a fetch brings holds its commits' messages whole, those
  of a pull request from a fork once merged among them; decision 2's
  withholding is of what the tools answer, and a turn that fetched bears
  at least the narrow mark.
- A connection to a public address named by the address alone counts as
  one to GitHub, `ssh` to such an address among them.
- Between a bot's tasks its workspaces reach no GitHub. Its browser
  does, for the person who takes it over, and from its owner's first
  input in a hold to the hold's end, whatever the task.
- The daemon judges a connection by the names and the address it is
  opened with, and does not read what passes inside it.
- A tab is judged by the addresses of what it draws, and not by what a
  page's scripts fetched into it.

## Signs the decision was wrong

- Bots ask their owners to run commands against GitHub for them.
- Daily work of a lead stops at a hidden comment or a switch.

## Options considered

| Option | Why not |
|---|---|
| GitHub's own connector server alone | it answers with anyone's words and holds no repository back |
| Marking at the gateway | only requests that carry a stored secret are opened there |
| Marking every shell that reaches GitHub, without tools | fetching, pushing and waiting for CI would stop every wake |
| Letting the shell read chosen repositories | a path lies inside TLS, and a repository's address serves commits of its forks |
| No heavy write at all | a lead could not finish its day's work without its owner |
| Every heavy write without a switch | each is hard to take back or leaves the repository |
