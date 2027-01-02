# ADR 0431: A skill reaches a bot through hub, a person's own are kept on their PC, and a public one is text pinned to the version a person added

> Status: accepted, not built; adds to ADR-0429; superseded in part by
> [ADR-0522](./0522-a-persons-own-documents-tasks-and-skills-are-kept-encrypted-at-garam-and-the-same-on-all-their-devices-which-do-the-merging.md)
> (that a person's own skills are on one PC alone)
> Date: 2026-12-26

## Contents
- Context
- Decision
- Consequences
- Signs the decision was wrong
- Options considered

## Context

- **sauce decided the scope** (2026-12-26): browsing skills, managing
  them from a bot and a team, and adding one from a chat are all in the
  first release. garam's own way of checking public skills is not. It is
  the next step.
- **An organization's skills are decided and partly built**
  ([ADR-0429](./0429-an-organizations-skill-is-a-cowork-page-whose-text-reaches-its-bots-only-as-an-administrator-applied-it-and-a-seats-bot-only-as-its-owner-accepted-it.md)):
  a Cowork page, applied by an administrator, read by bots through
  `list_skills` and `read_skill` of `hub`. A personal bot is given none
  of them.
- **A person has no screen for skills of their own.** A bot's own are
  files of its declaration, read by its harness (bot ADR 0074). A change
  restarts the bot's session, and not every harness reads them.
- **Engines treat a skill file as more than text.** Claude Code runs
  commands written in one, reads hooks and tool lists from its head and
  replaces names in it. Codex leaves the descriptions of skills out of
  its first list by default since CLI 0.176.0. The same file is so not
  the same skill in two engines.
- **A public skill is a stranger's instruction to a bot.** Snyk
  confirmed 76 malicious ones among 3,984 on two sites where anyone
  uploads (2026-02).

## Decision

1. **Every skill garam manages reaches a bot through `hub`**, by the two
   tools of ADR-0429, whoever it comes from and whichever engine the bot
   runs.
   - garam writes none into an engine's folder or a declaration. No
     session restarts, and giving, changing and stopping hold from the
     bot's next call.
   - A skill is text. No engine reads a tool's answer as a skill file,
     so a command, a hook, a tool list and a file name in it are words
     and nothing runs or opens them. A test holds this for each engine.
   - A bot that has a shell can still decide to run what it read. Its
     sandbox and its permissions bound that, as they bound every other
     word it reads.
   - The files a bot has in its declaration stay as they are, and the
     bot's screen lists them as its own.
2. **Four places a skill comes from:**

   | From | Kept | Who adds, changes and stops it |
   |---|---|---|
   | the person: written, from a file, from a GitHub address or public | on their PC, in the hub | the person |
   | an organization or a team | at garam, as ADR-0429 has it | who holds `iam:bot.configure` on it |
   | the bot's declaration | in the declaration | its owner, as now |
   | garam ([ADR-0433](./0433-garams-own-skill-is-one-text-hub-serves-and-says-only-when-to-use-what.md)) | in the release | nobody |

3. **A person gives a skill of theirs to all their bots or to chosen
   ones**, and those are their personal bots alone. A bot in an
   organization's seat is given that organization's skills and no other,
   since what it is told is what both sides agreed to
   ([ADR-0394](./0394-an-organization-keeps-a-seat-for-a-members-bot-that-either-side-may-start-and-both-agree-to-and-every-bot-shows-which-ai-runs-it-and-where.md)).
   A Bot that does an organization's task, and one that reads a request
   from outside, are given none of the skills decided here.
4. **An organization's skill can be turned on by a member for a personal
   bot of theirs.** This takes up what ADR-0429 decision 15 put off.
   - It is a reference and no copy. At each call the hub asks garam, as
     the member, for the version that member accepted.
   - garam answers while the skill is on, that version is not newer than
     the one in use, and the member may read its page. Leaving the
     organization ends it. A newer version is shown as one, and the
     member turns it on.
   - The bot remains the person's. The organization is not told.
5. **The order.** Where two disagree, the narrower one is followed: the
   bot's instructions and what its owner says first, then a skill given
   to this bot, one given to all of the person's bots, a team's, the
   whole organization's, and garam's last. `list_skills` lists them in
   that order, each with where it is from, and the tool says the rule.
   Two of one name are both listed.
6. **The public list is garam's own copy of chosen texts.**
   - It holds 20 to 30 at first, from
     [knowledge-work-plugins](https://github.com/anthropics/knowledge-work-plugins),
     whose licence, Apache-2.0, allows giving them on. What partners
     wrote there, and what works only with a program or a file of its
     own, is not taken.
   - An entry keeps the text unchanged, who wrote it, the address, the
     commit, garam's number for the version, the SHA-256 of the text and
     the licence in full. garam writes only the name and the one line
     that says what it is for, in Korean and English.
   - It is a directory of this repository, changed by pull request, and
     published as one file that the apps and garam-server read at start
     and every hour. **An entry taken out of it is gone from every list
     within the hour.** What was added before stays with the bots.
7. **garam says that it checked none.** A public skill, and one from a
   GitHub address, carries the line "garam has not checked this skill"
   wherever it can be added, in a chat too. No screen says that one is
   checked or safe, or that nothing dangerous was found.
8. **A person adds it, after seeing where it is from and the text the
   bot will read**, as bare text. How many programs and other files were
   left out is said. No bot adds a skill, and none is added by itself.
9. **What is added stays at its version.** The source, the version and
   the SHA-256 are kept from the first release with the text. A newer
   version is shown as a mark. A person who opens it sees what changed
   and takes it, and nothing else changes the text. Stopping a skill in
   the bots that use it, by these three, is the next step's.
10. **A skill from a GitHub address is fetched by the person's PC**, and
    never by garam-server.
    - Only `https://github.com/<owner>/<repository>`, with a branch,
      tag, commit or path, is taken. It is resolved to one commit, which
      is what is kept.
    - The hub asks GitHub's own hosts, named in the code, with no
      credential. A redirect to any other host is refused, and so is an
      address that is not public, checked on the connection itself.
    - One `SKILL.md` is taken as text. Links, submodules and every other
      file are left out and counted.
11. **Every text is held to ADR-0429's bounds**: UTF-8, 64 KiB, a name
    of 100 characters and a line of 200, and none of the characters that
    nobody sees or that turn the direction of the text. The head of a
    file gives its name and line and is not part of the text. 50 skills
    reach one bot at a time.
12. **For an organization or a team, a public skill becomes a skill of
    ADR-0429.** One operation makes the page from the list's text and
    applies it as version 1 with the target chosen, for who may apply
    one. garam-server takes the text from its own copy of the list and
    not from the caller, and keeps the source, version and SHA-256 with
    the version it applied.
13. **The screens are one drawing in `lib/design`.**
    - "Skills" is a row of the person's own space. It opens on what can
      be added, with what is in use beside it. "New skill" is one
      button: write, from a file, from a GitHub address.
    - A bot's and a team's screen have a "Skills" tab, grouped by where
      each is from. What is received has no switch there.
    - What suits a bot is chosen on the device from the bot's role and
      introduction. No conversation is read and nothing is sent.
    - The web console browses, and adds to an organization or a team. A
      person's own skills are on their PC, and it says so.

## Consequences

- One way to give a skill works for every engine. It costs the bot a
  call to look, as ADR-0429 has it.
- Skills of the person's own do not follow them to another PC.
- A member's personal bot can follow an organization's text, by the
  member's choice alone.
- Someone at garam reads each entry of the list for its licence and
  whether it is of use before it is merged. That is no safety check, and
  the screens do not call it one.
- Skills that need their scripts do not work here and are not listed.
- The public texts are in the language they were written in.

## Signs the decision was wrong

- Bots work without looking at the list where a skill was given, in more
  than one case in five of a trial with real work.
- People add public skills without opening the text, seen where a
  harmful one was added. The next step's check is then due at once.
- Most of what people import from GitHub loses files it needs.
- People ask why a skill is missing on their second PC.

## Options considered

- **Writing skills to each engine's folder.** Rejected: engines run what
  is in such a file, each in its own way, one harness reads none, and a
  change restarts the session.
- **Showing a whole public site, ClawHub or skills.sh.** Rejected:
  anyone uploads there. skills.sh gives no right to a skill's text, and
  what ClawHub grants rests on the uploader having owned it.
- **Fetching a public skill from its repository at the press.**
  Rejected: the text could differ from the one shown and could not be
  taken off the list.
- **Keeping a person's skills at garam-server.** Rejected for the first
  release: personal bots run on the PC, and nothing else needs them.
- **garam-server fetching a GitHub address.** Rejected: it would ask an
  address of a stranger's choosing from inside garam's network.
