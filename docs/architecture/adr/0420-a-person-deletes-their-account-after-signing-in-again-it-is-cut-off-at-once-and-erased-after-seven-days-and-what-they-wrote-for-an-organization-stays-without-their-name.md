# ADR 0420: A person deletes their account after signing in again, it is cut off at once and erased after seven days, and what they wrote for an organization stays without their name

> Status: accepted, not built; decision 8 amended by
> [ADR-0482](./0482-a-bot-may-have-an-address-on-its-organizations-own-email-domain-what-comes-to-it-is-outside-words-and-what-it-sends-goes-at-once-or-by-a-persons-press.md)
> (the email of a person's registered bots stays, as the organization's)
> Date: 2026-12-25

This is the whole decision, garam-server's part included. It rests on
[ADR-0421](./0421-a-mailed-code-proves-an-address-and-then-sets-a-password-which-makes-and-recovers-an-email-account-and-an-accounts-identifier-is-drawn-and-never-derived.md)
for the identifier of an account.

## Contents
- Context
- Decision
- Consequences
- Signs the decision was wrong
- Options considered

## Context

- **No route or screen deletes an account.** An organization can be
  deleted by its owner, and a member can leave one that keeps another
  owner. The terms have to say what is erased, when, and what happens to
  an organization with one owner.
- **What names a person is of three sorts.** Some is theirs alone: the
  profile, the sign-ins, their personal bots, their chats with bots.
  Some is an organization's, written by them: pages, comments, tasks,
  mail. Some is a record of who did what.
- **Deletion cannot be undone**, and a session can be stolen.
- **A bot of a person's PC is on that PC**: its memory, its folders and
  the personal documents. garam cannot reach them.
- **A deletion crosses transactions**: each organization takes a lock of
  its own, and the policy service hears of a change after the commit.

## Decision

### Asking

1. **One resource holds it all: `/v1/me/deletion`.** `GET` answers what
   a deletion would do and whether one is due, `PUT` asks for it, and
   `DELETE` takes it back. `PUT` again answers the same date.
2. **`PUT` takes a browser session whose person signed in within the
   last ten minutes**, by whichever way they sign in, so an account
   with no password asks as any other. An older sign-in is refused with
   `sign_in_again`, and the screen sends the person to sign in and back.
   A CLI's or a desktop's session, and every bot's token, are refused.
3. **The one active owner of an organization cannot ask.** The request
   is refused with `last_owner`, naming each such organization, whether
   or not anybody else is in it. The person hands it over or deletes it
   first, by what garam has for either. An owner who is suspended is not
   an active one, and garam picks no new owner by itself. A deletion of
   an account therefore never deletes an organization.

### The seven days

4. **The account is cut off when it is asked for, and erased seven days
   later.** In the transaction of the request:
   - Every sign-in ends, on browsers, CLIs and PCs, the one that asked
     included, with the approvals and app connections begun and not
     finished. No bot's token is issued from then on, one issued lapses
     within ten minutes, and garam's own routes refuse it at once.
   - The person is suspended in every organization they are in, so their
     registered bots are too. A suspended owner does not count as one,
     so the other owner cannot leave the organization ownerless
     meanwhile.
   - The apps the person connected for an organization are disconnected
     as by hand: the connection goes, and its tokens are revoked at the
     provider. Nothing acts in the person's name for the seven days. The
     screen says how many there are.
   - Nothing else is erased.
5. **An account being deleted joins and makes nothing.** Making an
   organization, inviting and accepting an invitation each hold the
   account's row and refuse where a deletion was asked for, so none of
   them slips in beside the request.
6. **Signing in again opens one screen**, with the date and two buttons:
   keep the account, or sign out. Such a session reaches
   `/v1/me/deletion` and signing out, and no other route: the lookup of
   a session refuses it, so a route written later refuses it as well.
7. **The account can be kept until its erasing begins.** Keeping it
   gives back the access and not the sign-ins: the suspensions the
   request made end, and one an administrator made stands, during the
   seven days too. The PCs sign in again, the apps are connected again
   by hand, and a task given to a bot of one's own is over. Once erasing
   has begun a sign-in is refused, with a word that the account is being
   deleted, until it is gone.

### Erasing

8. **What is erased, kept, and when.** "Erased" is on the date of
   decision 4 and within the hour after it, unless the row says else.

   | What | What happens |
   | --- | --- |
   | Name, settings, ways to sign in, password, hash of the address, browsers known to have signed in | erased |
   | Sessions, approvals, PCs signed in | erased when asked |
   | Personal bots' records, looks and switches | erased |
   | Registrations of the person's bots with an organization, with those bots' mail and the memory kept for them | erased, and so is mail those bots wrote that waits at a seat with no bot |
   | The seat such a bot had, with the name and instructions agreed for it | kept as the organization's (ADR-0394), without who wrote them, until the organization deletes the seat; a seat only applied for goes with the application |
   | Chats with bots, their files and read marks | erased in every organization, one the person has left included, and the bot of a cluster is told to forget them (ADR-0413) |
   | Copies of personal pages shared with others, with the comments on them, and their key | erased |
   | The Inbox's notices, mail to every member, what is set aside for later | the person's own are erased |
   | Mail the person wrote to a team or to a bot, and the answers | erased |
   | Membership, teams, projects, shares, roles | ended |
   | App connections the person made for an organization | disconnected and erased when asked |
   | An organization's pages that only the person could manage | kept, and managed by an owner, or by who manages the page above, as when a member leaves |
   | Pages, versions, comments, tasks, messages between people, orders, products, mail to every member | kept, without the name |
   | The person set in a page's property, a view's filter or an organization's policy | the identifier stays, and gives nobody access |
   | Work a personal bot did on an organization's task | kept, without the bot's name and look |
   | Audit records of an organization | kept until the organization is deleted, with the identifier and no name; the policy service's denials 90 days |
   | Server logs | an identifier and no name or address of mail; they go by size |
   | Backups | the database's until its backups lapse, a file's seven days after it is erased and until its copy lapses |
   | Bots, their memory and folders, and personal documents on a PC | not reached; the screen says so |

9. **"Without the name" is that the name is gone, not that rows are
   rewritten.** What is kept holds the account's identifier alone, and
   the one place that gave it a name is erased. A screen that meets an
   identifier with no member behind it says "Former member" and shows no
   identifier in its place. A name somebody else typed in a page or a
   message is that person's writing and stays.
10. **The identifier is never given again.** An account's identifier is
    drawn (ADR-0421), so somebody who comes back with the same Google
    account, address or username is a new account with nothing of the
    old. A username is free again once the account is erased: it is a
    way to sign in and is shown to nobody.
11. **The account's own row is the job, and is erased last.** Every
    server looks each minute for accounts past their date, and one at a
    time takes each. The person leaves each organization, in the
    organization's own lock; then one transaction erases the rest and
    the row. A process that stops leaves the row, and the next takes up
    what is left; each step, done again, changes nothing.
12. **Every organization is looked at before anything is touched.**
    Should the person own any that has no other active owner by then,
    erasing does not begin: nothing is erased or left anywhere, an
    operator is told, and it is tried again later. The person can still
    sign in, sees which organization it is, and can keep the account.
13. **The policy service is not waited for in erasing.** The suspension
    reached it seven days before, by the feed every membership change
    takes. The request waits a few seconds for that, as a suspension
    does, and a feed that is behind does not undo it.
14. **One record is left of a deletion**: the identifier and when it was
    asked for, taken back or done. Everything else is erased, and a test
    holds every stored field that can name a person, one inside a JSON
    value included, to a listed answer, so a field added later cannot be
    forgotten.

### Screens

15. **The console's Sign-ins page ends with "Delete account".** The
    desktop's Settings, under Profile, has a line that opens it in the
    browser. The site's sign-in page shows the screen of decision 6.

    | Where | Korean | English |
    | --- | --- | --- |
    | The button | 계정 삭제 | Delete account |
    | The dialog's one line | 지금 모든 곳에서 로그아웃되고, 7일 뒤 계정이 영구히 삭제됩니다. | You are signed out everywhere now, and your account is erased for good in 7 days. |
    | Organizations in the way | 먼저 소유권을 넘기거나 삭제하세요: … | Hand over or delete these first: … |
    | What stays | 조직에 쓴 글과 조직에 등록한 봇의 지시문은 내 이름 없이 남습니다. | What you wrote for an organization stays without your name, your bots' instructions there included. |
    | Pages only the person managed, for who is in an organization | 조직에서 나만 보던 문서는 조직 소유자가 볼 수 있게 됩니다. | An owner will be able to see the organization's pages that only you could. |
    | Apps, where there are any | 연결한 앱 {n}개의 연결이 지금 끊깁니다. | {n} apps you connected are disconnected now. |
    | This PC | PC에 있는 봇과 문서는 그대로 남습니다. 앱에서 직접 지우세요. | Bots and documents on your PC stay. Delete them in the app. |
    | On signing in again | 이 계정은 {날짜}에 삭제됩니다. [계정 유지] [로그아웃] | This account will be erased on {date}. [Keep account] [Sign out] |
    | The same, past the date and not begun | 이 조직 때문에 아직 삭제되지 않았습니다: … | Not erased yet because of: … |
    | A person who is gone | 나간 사람 | Former member |

## Consequences

- A wrong press and a stolen session cost seven days without the
  account, not the account.
- **garam mails nobody that a deletion was asked for**, because it keeps
  no address (garam-server ADR-0359). Being signed out everywhere is how
  the person learns of it, and signing in shows it.
- A Google account that is open in the same browser may sign in again
  with no password asked, so whoever sits at an unlocked browser can ask
  for a deletion. The seven days are what covers that.
- An owner alone in an organization deletes it by hand first, which is
  one step more, and that organization has no seven days. In return no
  organization goes as a side effect.
- An app the person connected stops for the whole organization when the
  deletion is asked for, and somebody else connects it again.
- An organization sees the person as suspended for seven days and then
  gone.
- Restoring a backup up to seven days old brings back no erased account
  for long: its row holds the date and it is erased again. An older one
  has to be compared with the accounts erased since.
- An account made before ADR-0421 has an identifier made from its Google
  or Apple account or its username, and what is kept of it holds that
  identifier.
- What another service holds of a person that signed in to it through
  garam is that service's to erase.

## Signs the decision was wrong

- People write to ask why their account is still there, or keep it
  within the seven days more often than one in ten.
- Accounts stand past their date because an organization has no other
  owner.
- An identifier is met on a screen where a name was.
- People ask an organization to remove what they wrote there.

## Options considered

- **Deleting an organization with nobody else in it along with the
  account.** It saves a step, and needs the request to carry a list and
  a guard against who joins meanwhile.
- **Leaving the apps connected for the seven days.** They would act in
  the name of somebody who asked to be gone.
- **Erasing at once.** The least to build and the clearest to say. A
  wrong press and a stolen session would then cost everything, and the
  row that holds the date is needed for the retry in any case.
- **Thirty days.** Longer than a wrong press needs, and what is erased
  would stay in backups that much later.
- **Making the longest-standing administrator the owner.** It would give
  a person bills, members and data they did not ask for.
- **Rewriting every row to a "deleted" identifier.** It has to reach
  sealed text and every backup to mean anything, and an identifier that
  leads to no name already says nothing.
- **Asking for the password.** Accounts of Google and Apple have none.
- **A table of deletion jobs.** The account's row says all that such a
  row would, and is there exactly as long as there is work.
