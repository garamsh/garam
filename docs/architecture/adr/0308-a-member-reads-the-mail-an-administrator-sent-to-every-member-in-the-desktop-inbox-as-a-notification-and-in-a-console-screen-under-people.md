# ADR 0308: A member reads the mail an administrator sent to every member, in the desktop Inbox as a notification and in a console screen under People

> Status: accepted
> Date: 2026-12-14

Drafted for #2926, under #2839. It completes
[ADR-0282](./0282-an-organization-lists-what-happened-in-it-beyond-the-audit-an-administrator-mails-every-member-and-reads-every-registered-bots-access-log-in-one-call.md),
which kept the mail and left its reading to its own issue, and applies
[ADR-0289](./0289-the-desktop-inbox-holds-messages-one-thread-for-each-counterpart-and-notifications-what-needs-the-owner-on-top-and-notices-that-point-elsewhere.md)
to it.

## Context

- A member is sent the mail every member of an organization is sent
  (ADR-0282) and has no screen to read it: `listMyOrgMail` answers it,
  newest first, with no permission, from every organization.
- The desktop's Inbox holds Messages, one thread for each counterpart,
  and Notifications: what needs the owner on top, and notices that point
  elsewhere (ADR-0289). Org mail is neither a thread nor a thing the
  owner must answer: it has no counterpart to reply to, since it goes to
  every member and takes no reply.
- The console is organization-scoped; People is where a member looks up
  who belongs to the organization.

## Decision

1. **In the desktop it is a notification that only informs.** The
   Inbox's Notifications list carries each mail as a row of its own,
   tagged "Organization mail", with the organization's name, the subject
   and when, below what needs the owner and with the bot answers; it
   adds nothing to the count of what needs the owner and takes no
   "Needs you" dot. Opening one shows who sent it, from which
   organization, when, its subject and its body, and says that it takes
   no reply. There is no compose, reply or mark-read: the platform keeps
   no read state for it and the desktop invents none.
2. **The core reads it with one call.** `account.Client.MyOrgMail` reads
   `listMyOrgMail` (100 at most, the platform's limit) and
   `OrgMailService.List` answers it to the Inbox, which polls it with
   the rest of its reads. A read that failed is said in the Inbox and is
   never shown as no mail.
3. **In the console it is a screen below People.** `/console/orgs/{org}/mail`
   lists the mail the organization sent to the signed-in member, newest
   first, each with its subject, sender, time and body; mail of another
   organization the member belongs to is left out, since each organization
   has its own screen. It is listed in People's list column and the
   command palette to whoever may read the organization, which every
   member may, and it needs no permission of its own. A read that was not
   answered is said and never shown as an empty list.
4. **Every word is from the catalogue** (ADR-0256), in English and
   Korean: the desktop's `inbox.orgMail*` and the console's `orgMail.*`,
   `nav.mail` and `shell.mail.mail`.

## Consequences

- A member who reads mail on one surface sees it on the other: neither
  keeps a read state, so nothing is "unread" and nothing is marked.
- The Inbox's list is the newest 100 mails across organizations; an older
  one is reached by the cursor the API holds (`before`, `beforeId`) once
  a screen asks for it. None does yet, and no one is sent an outbound
  email (#2862).
- The console's screen reads the member's whole list and keeps the
  organization's own, so it shows fewer than 100 when another
  organization's mail is newer.
- No API, migration or permission changes; the generated desktop
  bindings gain `OrgMailService`.
