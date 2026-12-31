# ADR 0484: An owner downloads what the company made together after signing in again, and garam's staff read only what a company allowed, for a few days

> Status: accepted, not built; amends
> [ADR-0480](./0480-a-bot-manages-its-organization-as-a-person-does-by-permission-alone-and-never-past-what-it-and-its-owner-hold.md)
> (decision 5: both are the owner's own acts); garam-server's part is its
> ADR-0479
> Date: 2026-12-31

The owner (sauce) decided that a company can take its data out, that this
is for an owner in person and no bot, that personal chats and documents
are left out, and that garam's staff see nothing a company did not allow.
They confirmed the drawings.

## Contents
- Context
- Decision
- What earlier ADRs keep
- Consequences
- Signs the decision was wrong
- Options considered

## Context

- **A page is exported one at a time** (garam-server ADR-0299). A company
  that wants all it has made has no way to take it.
- **What is in an organization is not all the company's.** Members chat
  with bots and with each other, and keep documents of their own there.
- **An owner may not read each thing in it.** A task is read by its
  parties, and a team's page by whom it is shared with.
- **To help a company, somebody at garam may have to look** at a task or
  at why a bot stopped. There is no way made for that.

## Decision

### Company data

1. **An owner prepares a download of the company's data, in person and in
   a browser.** It is asked of the owner's role alone, and of no bot, no
   administrator, no command line and no app. So a program on the owner's
   PC cannot take it with a session it finds there. It is one of the
   owner's own acts of ADR-0480 decision 5, which no rule gives to anybody
   else.
2. **They sign in again to prepare it, and again to download it.** A
   sign-in counts for 10 minutes, as for deleting an account (ADR-0420).
3. **It holds what the company made together:**

   | In it | Left out |
   |---|---|
   | documents of the organization and of its teams and projects, with their comments and files | "My documents" of each person, shared ones among them |
   | tasks, with their comments, questions and answers | chats and messages, between people and with bots |
   | email to and from the bots' addresses, with attachments | email in the spam folder |
   | members, teams, roles and rules | how a person signs in |
   | the records of access and of changes | what bots on members' computers keep |
   | bots, their settings and the names of their connections | keys, passwords, tokens and a bot's memory |

   - **What the owner could not open otherwise is in it too.** The screen
     says so, and names both columns.
   - What is new in garam is in neither column until a record puts it in
     one. A test fails for a kind of data that is in none.
4. **Every owner and administrator is told at once**, as it is asked for
   and at each download, in their Inbox. Who did it is told too, so that
   the one owner of a company learns what somebody did with their session.
   The record has both, and who did it.
   - Any owner can cancel one that is being prepared, or delete one that
     is ready. A download under way ends with it.
5. **Who prepared it downloads it, for 3 days.** Then it is deleted, and
   the row says when. It goes at once where they are no longer an owner or
   are suspended. There is one file: a new one that is ready takes the
   place of the one before. 3 a day are prepared.
   - The page says how many things could not be put in, where there are
     any, and "See which" lists them: the kind and a link of each, and its
     title only where that owner may read it.
   - The form of the file has a version, and other programs may rely on
     it.

### Garam's staff

6. **Garam's staff open no content of a company unless an owner allowed
   it.** The server refuses them, whatever they hold at garam. The screen
   says "Garam staff cannot open Seum's content unless you allow it".
   - **It says beside it what they can see all the same**: names, settings
     and permission rules, which are not sealed.
   - Neither the page nor that sentence is shown in a deployment where
     garam-server's ADR-0479 decision 9 is not met. The download does not
     wait for that.
7. **An owner allows it, for what they choose**, for what reason, and for
   1, 3 or 7 days. There is none without an end.
   - **A team or project opens its documents and the settings and records
     of its bots. A task is picked by itself**, since a task has no team
     and its people are of several. It is found by its title among those
     the owner may read, or by its link. One they may not read is shown as
     "Not shared with you", with the last six letters of the link.
   - It is allowed in person, in a browser, after signing in again, and no
     bot allows it. Every owner and administrator is told. An owner ends
     it at once, with no new sign-in, and what is being read then is cut.
   - It ends too where who allowed it is no owner any more.
   - Staff can ask for it in words, by the company's usual way to reach
     garam. No request in the product opens anything.
8. **They read and change nothing.** Chats, messages, "My documents",
   email, secrets and the download of decision 1 are not among what can
   be allowed.
9. **Each thing they read is a line the company sees**: when, who by
   name, and what. It is written before they are shown it, stays after
   the access ended, and nobody deletes it.

### Words

10. **The screens say this, in these words:**

    | Where | Korean | English |
    |---|---|---|
    | The page | 회사 자료 | Company data |
    | What is in it | 구성원, 권한, 기록, 팀의 문서와 태스크, 회사 주소로 오간 메일이 한 파일에 들어갑니다. 평소에 열 수 없는 팀 자료도 들어갑니다. | One file with members, permissions, records, team documents and tasks, and mail sent to or from company addresses. It includes team content you cannot normally open. |
    | What is not | 채팅과 메시지, 개인 문서, 구성원의 컴퓨터에 있는 봇의 기록, 봇의 열쇠와 비밀번호는 들어가지 않습니다. | Not included: chats and messages, personal documents, records of bots on members' computers, and bot keys and passwords. |
    | Who is told | 누군가 준비하거나 내려받으면 모든 소유자와 관리자에게 알립니다. | Every owner and admin is told when someone prepares or downloads it. |
    | Waiting | 차례를 기다립니다 | Waiting to start |
    | Not all of it | 3개를 넣지 못했습니다 | 3 items could not be included |
    | Beside it | 어떤 것인지 보기 | See which |
    | The other page | 가람 직원의 접근 | Garam staff access |
    | Its rule | 허락하지 않으면 가람 직원은 내용을 열 수 없습니다. 읽기만 할 수 있고 때가 되면 저절로 끝납니다. | Garam staff cannot open your content unless you allow it. They can only read, and access ends by itself. |
    | Beside it | 허락하지 않아도 이름, 설정, 권한 규칙은 가람 직원이 볼 수 있습니다. | Without access, they can still see names, settings and permission rules. |
    | Under a team | 문서와 봇 설정이 열립니다. 태스크는 들어가지 않습니다. | Opens its documents and bot settings. Tasks are not included. |
    | Picking tasks | 태스크: 제목으로 찾거나 태스크 링크를 붙여 넣으세요 | Tasks: Find by title or paste a task link |
    | A task they may not read | 나에게 공유되지 않음 | Not shared with you |

## What earlier ADRs keep

| ADR | Changed | Stands |
|---|---|---|
| 0480 | 5: two more of the owner's own acts | all else |
| 0475 | nothing: nobody reads a task by their role, and this is no reading on a screen | all |
| 0482 | nothing: nobody reads email by their role; the download holds it as the organization's | all |

## Consequences

- A company can leave garam with what it made.
- **One owner can take all of it out.** The others know at once and can
  cut a download, and cannot undo what was downloaded.
- Members' chats stay theirs. A decision made in a chat alone is not in
  the file.
- What somebody wrote to a bot's address is in the file. The privacy
  notice of a deployment says so.
- An owner without a browser at hand cannot prepare it: neither app does.
- Support is slower: nobody at garam looks before an owner answered.
- An organization whose only owner is gone gets neither.

## Signs the decision was wrong

- A download is prepared that no owner asked for.
- Something in the right column is found in a file.
- Owners share a screen or a password with garam's staff in place of
  allowing it.
- Access is allowed for 7 days each time, for everything.
- Something was read by staff with no line.

## Options considered

| Option | Why not |
|---|---|
| An administrator may prepare it | it holds more than an administrator reads, and an owner answers for the company |
| Only what the owner can read | the company would leave without what its teams made |
| Chats too | what a member said to a bot is theirs in the eyes of who wrote it |
| Another owner has to agree first | most companies have one owner |
| A day's wait before it can be downloaded | it stops only a thief of a session, whom the new sign-in stops already |
| A link sent by email | whoever has the mailbox would have the company |
| A team opening the tasks of its people | somebody in two teams would open the other team's |
| Staff as a guest member of the organization | they would stand in its lists, and what members may do would be theirs |
| Access that staff open by themselves and that is recorded | the company would learn of it after |
