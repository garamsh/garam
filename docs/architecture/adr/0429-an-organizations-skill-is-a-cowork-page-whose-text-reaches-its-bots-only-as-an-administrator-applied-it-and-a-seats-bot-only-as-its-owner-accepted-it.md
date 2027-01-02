# ADR 0429: An organization's skill is a Cowork page whose text reaches its bots only as an administrator applied it, and a seat's bot only as its owner accepted it

> Status: accepted, not built; adds to ADR-0386 and ADR-0394; added to
> by
> [ADR-0431](./0431-a-skill-reaches-a-bot-through-hub-a-persons-own-are-kept-on-their-pc-and-a-public-one-is-text-pinned-to-the-version-a-person-added.md)
> (decision 15's member turning a skill on for a bot of their own is
> decided, and an administrator may apply a public skill);
> superseded in part by
> [ADR-0480](./0480-a-bot-manages-its-organization-as-a-person-does-by-permission-alone-and-never-past-what-it-and-its-owner-hold.md)
> (decisions 3 and 5: a bot with the right applies and switches one) and
> by
> [ADR-0523](./0523-a-skill-is-given-to-a-bot-a-team-all-of-a-persons-bots-or-a-whole-organization-and-what-several-places-give-only-adds.md)
> (decision 4: one bot is named by itself, and the count of places)
> Date: 2026-12-26

This is the whole decision, garam-server's part included.

## Contents
- Context
- Decision
- Consequences
- Signs the decision was wrong
- Options considered

## Context

- **sauce decided the shape** (2026-12-26): a skill is written in Cowork
  and applied in the settings, only what is applied goes to the bots,
  and both menus get a row "Skills" together with the feature and not
  before.
- **A bot has skills today, and they are its owner's.** They are files
  of its declaration at `skills/<name>/` (bot ADR 0074), which its
  harness reads. An organization has nothing of the kind.
- **Who writes a page is not who instructs a bot.** Many members may
  write in Cowork. Words in a bot's instructions decide what it does
  with the rights it has, so only some may change them (ADR-0393), and a
  changed instruction of a seat waits for the bot's owner (ADR-0394
  decision 10).
- **A change of a declaration costs a bot its work.** It reaches a bot
  through a restart of its session, and on a cluster a replaced Pod cuts
  what the bot is doing (ADR-0386 decision 3).
- **Every bot of an organization already asks garam through one server
  of tools, `hub`**: the connector serves it at a cluster and the
  desktop on a PC, with the tools and words of `bot/api/hubtool`
  (ADR-0386, ADR-0389).
- **Pages are sealed under the organization's key**, and garam-server
  opens one to answer it (ADR-0379).

## Decision

1. **A skill is one page.** Its title is the skill's name, its first
   paragraph says when to use it, and its body is what to do. Nobody
   fills in a form or writes a file's head.
   - The skills are the pages directly under one top page, which garam
     makes with the first skill and keeps from then on, reserved as the
     page of the bots' memory is. It is not renamed, moved or deleted.
     Its access starts as the organization's default and is shared as
     any page's.
   - A page moved elsewhere later keeps what was applied of it. The
     settings list every skill that was applied, wherever its page is.
   - It is written, shared, commented on and versioned as a page is. No
     editor, kind of page or property is added.
2. **A skill is text, and the first release takes the page's own text
   alone.**
   - No program, hook, command, tool list or permission is part of one,
     and nothing in the text is read as such: a line that looks like a
     file's head or a command is words. A skill gives a bot no tool and
     no right.
   - A file, a picture, a page under it and a page it names are not
     carried. The text keeps their names, and the dialog that applies a
     skill says how many the bots do not get. What a bot must know is
     written in the page.
3. **An administrator applies a version, and only that text reaches a
   bot.**
   - Applying copies the name, the first paragraph and the body as they
     are then to a row that is never rewritten, numbered from 1 for the
     skill, with who applied it and when. Bots read that row and never
     the page.
   - It asks `iam:bot.configure` on the organization, which the owner
     and the administrators hold, and `iam:document.read` on the page.
     It takes a person's session alone: no bot applies a skill, whatever
     a policy grants it. No action is added.
   - **The dialog shows what the bots will be given, as the bare text**,
     and against the version in use what was taken out and put in. What
     a page draws can hide what it holds. A control character other than
     tab and line feed, and one that nobody sees or that turns the
     direction of the text, is refused, and the dialog says on which
     line.
   - It names the page's version it showed, and the version in use it
     was compared with. Where either has changed since it is refused
     with 409, and the dialog shows what is there now. Every other
     change of a skill names the version in use it saw, and is refused
     the same way, but for one: switching a skill off, with nothing else
     asked, names none and is always taken.
   - **A later edit of the page changes nothing for a bot.** The
     settings and the page say that there are changes and which version
     the bots use.
   - An older version is taken up again without a new copy. It is the
     one that was applied, under its number.
4. **It goes to every bot of the organization or to teams**, at most 20
   of them, chosen where it is first applied and changed later by
   whoever may apply it.
   - A team's are the bots that are members of that team, not of those
     beneath it (ADR-0396). Who is in it is read at each call, so a bot
     that joins has the skill and one that leaves has not.
   - A team the reader may not read is left out of what they are told,
     which says only that there are others. A change they make to the
     teams, in applying a version too, leaves those as they are. A team
     that was deleted is not counted among them.
   - No bot is named by itself. A team of one does it.
5. **A switch takes a whole skill from every bot at once, and nothing
   else does.** Off, no bot is given any version of it, one that a
   seat's owner accepted among them. A corrected version is no quick
   stop: a seat's bot keeps the one it has until its owner accepts the
   new one. Off deletes nothing, and on, the skill is as it was. It asks
   `iam:bot.configure` on the organization, from a person's session.
6. **A bot reads the skills through `hub`, at garam, each time.**
   - Two tools join `bot/api/hubtool`: `list_skills` answers the name
     and the first paragraph of each skill the bot is given, and
     `read_skill` the text of one. The instructions of `hub` say, where
     the tools are served, that the organization has ways it wants some
     work done and to look at the list before a piece of work.
   - The tools say what a skill is: how the organization wants work of
     that kind done, to be followed within the bot's own instructions,
     what its owner said and what it may do. It is not quoted as
     material, as a page is, since an administrator applied it to be
     followed.
   - garam decides which skills a bot has from the bot that calls. No
     action is asked, since a bot asks for its own, and a skill not
     given to it is not found, like one that does not exist.
   - **Nothing is installed.** No declaration, image, Pod or engine
     folder changes, the text is written to no file by garam, and
     giving, changing and stopping are garam's rows alone. What a bot
     read before stays in that conversation until it ends, and the
     screens promise no more than that.
7. **Each bot's own way:**

   | Bot | Is given | From |
   |---|---|---|
   | one declared on a cluster | the version in use | the next call after it is applied |
   | one in a seat, on a member's PC | the version its owner accepted (decision 8) | the next call after the owner accepts |
   | a person's bot on a task of the organization's (ADR-0398) | none | - |
   | a person's bot otherwise | none | - |

   A task that needs a skill names its page. The bot reads that as it
   reads any page there, as material and by the rule of ADR-0398
   decision 13. Its skills stay its owner's own, and no text of the
   organization's is an instruction to it.
8. **The owner of a seat's bot accepts each version before it reaches
   the bot.** It runs on their PC and their account, and what it is told
   is what both agreed to (ADR-0394).
   - The desktop shows what waits where it shows changed terms: each
     skill's name, who applied it, and its text, or what changed since
     the version the bot has. One press accepts what is shown, by skill
     and version. A version applied since is not accepted by it.
   - **The bot is given the newest version its owner accepted that is
     not newer than the one in use, and where there is none, not the
     skill.** An older version taken up again so takes the newer one
     from every bot at once. A bot whose owner accepted only the newer
     one has none until they accept the one in use.
   - Taking an older version up again deletes, in the same transaction,
     every acceptance of a newer one. A version applied later does so
     not bring back one that was taken from the bots.
   - There is no answer that declines: not accepting is that.
   - The owner has a row in the Inbox with how many skills wait, and no
     name of one. The row goes when nothing waits any more: accepted,
     switched off, or the bot out of the team.
   - A bot that comes into a team with skills waits the same way. An
     acceptance is of one bot and is deleted when it leaves its seat.
9. **It does not replace a bot's own skills.** Those stay files of its
   declaration, its owner's, and are read by its harness. garam never
   writes an organization's skill among them. Where the two disagree,
   the bot's own instructions come first, and the tools say so.
10. **What is applied is sealed as pages are.** The name, the first
    paragraph and the body of each row are sealed under the
    organization's space key, bound to the skill, the column and the
    version (ADR-0379), and join what is resealed when the key changes.
    A row names its organization, so that it is resealed when its page
    is gone. What writes one holds the key's row until it has committed,
    so that no key is deleted under it, and only the call that unwraps
    the key is made outside that transaction.
    The target, the switch, the numbers, and who and when are in
    plaintext. No text of a skill is in a log or a trace. Where the key
    cannot be had, the tools say that skills cannot be read now, and not
    that there are none.
11. **Applying shows the text to more people, and the dialog says so.**
    A bot can tell what it read to whoever writes to it, whoever may
    read the page. The dialog says: "The bots can tell anyone who writes
    to them what this says." garam does not compare the page's readers
    with the bots'.
12. **Losing a right or the page takes nothing away by itself.**
    - An applied skill is the organization's. It stays when who applied
      it loses the right, leaves or deletes the account, whose name then
      goes as elsewhere.
    - Deleting the page changes nothing for the bots, or any writer
      could stop a skill. The settings say that the page is in the trash
      or gone.
    - A skill is deleted by whoever may apply it, in the settings, asked
      once, and its versions go with it. Only one whose page is deleted
      for good can be.
    - Closing the page to somebody closes it to them in Cowork. Who may
      apply skills reads every applied version, since they answer for
      what the bots are told. Of a page they may not read they are told
      no more than that: neither its name or text now, nor that it
      changed, when or by whom, and a skill never applied is not in
      their list.
    - Deleting the organization deletes all of it.
13. **The bounds.** 50 skills are on at a time in an organization, so a
    bot's list stays short, counted where one is applied and where one
    is switched on. A name is at most 100 characters, a first paragraph
    is copied up to its 200th, and a body is at most 64 KiB of UTF-8;
    one that is longer or empty is not applied. Every applied version is
    kept.
14. **The screens are the pictures', less what is put off.** Both are of
    `lib/design`, for the console and the desktop.
    - **Settings, under the organization, "Skills"**, for who may apply
      them: the list with the name, the first paragraph, who gets it,
      "Changed" where the page is and they may read it, and the switch;
      and "New skill", which makes the page and opens it in Cowork.
    - **One skill:** "Open the page", the changes with "Apply", who gets
      it, and its versions with "Use this one".
    - **Cowork's menu has "Skills"** with its pages. A skill's page says
      in one line which version the bots use where it differs, with
      "Apply to bots" for who may.
    - Neither row is drawn where the server does not answer for skills.
15. **Put off, each to be decided with a need:** files; a skill a bot
    proposes; members turning one on for bots of their own; a skill that
    names connectors; a single bot as the target.

## Consequences

- A member who may write a page cannot change what a bot is told. They
  can bring an administrator to, and the bare text and the comparison
  are what that administrator judges by.
- An organization has a new version in its cluster bots within a call,
  and in its members' bots only as each owner accepts it. For a while
  bots of one team follow different versions, and the settings do not
  say how many wait.
- A bot decides whether to look at the list. That costs a call in a
  piece of work, and a model may leave it out. A skill is guidance and
  no guard: what must never happen is held by permissions.
- A cluster whose connector is older than the tools gives its bots no
  skills, and nothing breaks. The same holds for a member's older
  desktop. The release that has them says so.
- garam-server gains three tables: the skill with its target and switch,
  its versions, and the acceptances. One reserved top page is added.
- **The consoles come before the page.** The web console refuses a
  whole list of pages when one is reserved as something it does not
  know. It has to accept such a page, and leave it out, in a release
  before the first skills page can be made.
- Each version applied adds at most about 65 KiB of sealed bytes to an
  organization. Nothing bounds how many it keeps.

## Signs the decision was wrong

- Bots given a skill do its kind of work without having read it, in more
  than one case in five of a trial with real work. The names and first
  paragraphs then belong in the instructions of `hub`, at each session.
- Owners leave versions waiting for weeks, so that organizations ask
  members to press without reading. The acceptance is then no
  protection.
- Administrators apply without opening the comparison, seen where a
  harmful edit was applied.
- Teams paste the contents of files into pages to get them to bots.
  Files are then the next thing to build.

## Options considered

- **Writing the skills into each bot's declaration**, as its own are.
  Rejected: a change restarts the session or cuts the work, the bound of
  192 KiB is shared with the owner's own files, a harness without skills
  gets none, and a stopped skill stays until each place has applied the
  change.
- **Bots reading the page itself.** Rejected: whoever may write the page
  would instruct the bots, with nobody asked.
- **A pointer to the page's version in place of a copy.** Rejected: the
  version goes with the page, so deleting the page would stop the skill.
- **Making skills part of a seat's terms.** Rejected: one change for a
  team would be a new version of every seat's terms, written by nobody
  who keeps the seat.
- **Giving them to a person's bot on a task.** Rejected for now: that
  bot would take instructions of the organization's from its owner's one
  press, and what it writes goes to every reader of the task, a guest
  among them. Naming the page works today.
- **Programs in a skill.** Rejected: on a member's PC the organization
  would run a program with that person's account, and at a cluster
  beside the bot's rights. Text needs neither, and a bot that has a
  shell can already be told in words what to run.
- **Files in the first release.** Rejected: each needs a copy, a
  comparison and a reader of its own, and a bot at a cluster has no tool
  to read a file of Cowork's.
- **Keeping the last ten versions.** Rejected for the first release: a
  version a seat's bot still has must stay, so the rule needs to know
  every acceptance, to save little.
- **Giving a seat's bot the version accepted last, whatever is in use.**
  Rejected: a version taken back would stay with the bots of whoever
  accepted it, and the administrator would believe it gone.
- **A permission of its own for skills.** Rejected: who may configure
  every bot already may tell them anything.
