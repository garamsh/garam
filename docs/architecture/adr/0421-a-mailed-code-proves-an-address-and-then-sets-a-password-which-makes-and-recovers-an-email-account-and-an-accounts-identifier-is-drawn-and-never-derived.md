# ADR 0421: A mailed code proves an address and then sets a password, which makes and recovers an email account, and an account's identifier is drawn and never derived

> Status: accepted, not built; superseded in part by
> [ADR-0462](./0462-a-person-adds-and-takes-off-ways-to-sign-in-by-proving-both-sides-and-an-address-in-common-only-tells-them-of-the-account-they-have.md)
> (decision 3, and that an address cannot be added to an account);
> supersedes in part
> [ADR-0041](./0041-a-password-is-garams-own-credential-verified-by-argon2id.md)
> (the identifier made from a username, and signing up with a username
> where garam sends mail); decision 21 superseded in part by
> [ADR-0463](./0463-sign-up-asks-the-address-password-and-name-together-with-a-box-for-the-age-and-one-for-the-terms.md)
> Date: 2026-12-25

This is the whole decision, garam-server's part included (garam#2510).

## Contents
- Context
- Decision
- Consequences
- Signs the decision was wrong
- Options considered

## Context

- **A person signs in with Google, with Apple, or with a username and a
  password.** Someone with neither account has to make a username, and
  who forgets its password has no way back.
- **garam sends mail** through one SMTP port, and keeps the hash of an
  address and never the address (garam-server ADR-0359).
- **An account's identifier is made from how it signs in**: the
  provider's subject, or `local-` and the username. The same Google
  account therefore always makes the same identifier, which an erased
  account's would then be given again
  ([ADR-0420](./0420-a-person-deletes-their-account-after-signing-in-again-it-is-cut-off-at-once-and-erased-after-seven-days-and-what-they-wrote-for-an-organization-stays-without-their-name.md)
  decision 10).

## Decision

### Accounts and ways to sign in

1. **An account's identifier is drawn at random and says nothing.** A
   way to sign in is a row of its own that leads to the account: its
   kind (Google, Apple, username or email) and the hash of the
   provider's subject, the username or the address. One such row exists
   for a kind and value, and it goes with the account. A provider's
   subject is shown nowhere: an account whose provider gives no name is
   called "사용자" or "User" until its person writes one.
2. **Accounts made before keep their identifiers.** Each gets the row of
   the way it signs in, and nothing changes for its person. **This step
   is not undone**: an older server finds no account made after it, so a
   fault is mended by a later release and never by going back.
   - It is filled only where every identifier has a shape it knows, and
     otherwise stops and changes nothing.
   - Taking the rows out is refused once an account with a drawn
     identifier exists.
3. **Two ways to sign in are never joined by themselves.** An email
   account and a Google account of one address are two accounts. Joining
   by address would hand one to whoever holds the other.
4. **An address is written one way before anything is done with it.** It
   is ASCII alone, and any other is refused; the spaces round it go and
   its letters are made small. That one value is hashed, compared and
   mailed to, so the mailbox that gets a code is the one whose hash is
   kept. A test holds letters that only look like, or fold to, an ASCII
   one.

### Signing up and forgetting a password

5. **Signing up and forgetting a password are one path of two steps.**
   - `POST /v1/auth/email/code` takes an address, mails a code to it and
     answers a random `flow`.
   - `POST /v1/auth/email/verify` takes the address again, the `flow`,
     the code and a new password, and a name to sign up with. With a
     name it makes an account, and without one it replaces the password
     of the account there is. Both sign the browser in.

   Both take JSON alone and refuse a request another site's page made,
   by its `Origin`, so no page signs somebody in to an account that is
   not theirs.
6. **Only who holds the mailbox learns whether an account exists.** The
   first step does not look: the answer, the mail and the time taken are
   the same. At the second, a right code with a name for an address that
   has an account is answered `account_exists`, and one with no name for
   an address that has none `account_absent`. Nothing has changed then
   and the code is still good, so the screen says so and asks: replace
   the password, or give a name. Nobody replaces a password by signing
   up twice without being told.
7. **The code is eight digits, good for ten minutes and five tries.** A
   try is counted before it is compared. A wrong code, one that lapsed,
   one that is spent, another address and an unknown `flow` are one
   refusal. Another code does not end one asked for elsewhere, so nobody
   can spoil another's.
8. **A password and the sign-ins it gave change together.** One
   transaction spends the code, writes the password, ends every other
   sign-in of the account and every other code of its address, and makes
   the new session. A sign-in by password makes its session only where
   the password it checked is still the one kept.
9. **What is stored opens nothing.** A row holds the hashes of the
   `flow`, of the address, and of the code taken together with the
   `flow`, which only the browser holds. A row is kept a day for
   counting and then deleted.

### Bounds

10. **Codes have bounds of their own**, apart from those of sign-ups,
    and past any it answers 429.

    | Counted by | In an hour | In a day |
    | --- | --- | --- |
    | Address, whether or not it has an account | 5 | 10 |
    | Client: an IPv4 address, or the /64 of an IPv6 one | 10 | 30 |
    | Deployment | 300 | 2,000, the last 200 for known browsers |
    | Known browser of the address (decision 12), in place of the first two | 5 | 10 |

    What stands after a `+` in an address is left out for counting, and
    only for counting.
11. **Wrong passwords are counted by the name and the client together**,
    ten in ten minutes. The name alone has a far looser bound, 500 in
    ten minutes, so one client cannot shut a person out. A name with no
    account is counted as any other. Changing the password while signed
    in is counted by the session, so a stranger's tries never stop it.
12. **A browser that signed in is known, and counted apart.** Signing in
    leaves a random value in a cookie, and garam keeps its hash with the
    way to sign in. Such a browser has a count of its own, for wrong
    passwords and for codes of that address, and a stranger's do not
    fill it. The value opens nothing and skips no check. It lapses after
    180 days without a sign-in and goes with the account.
13. **Each count is taken under a lock of what is counted**, so requests
    that come together count one another.
14. **Where garam sends mail, it is told which proxies are in front of
    it**, and does not start without: every client would otherwise be
    one, and one person would use up everybody's codes.

### Signing in

15. **An email account signs in on the route a username does.** The
    field takes either, and a value with `@` is an address. An address
    with no account and a wrong password are one refusal, at one cost,
    as now.
16. **An email account's address is verified**, so an invitation mailed
    to that address admits it and no other (garam-server ADR-0359
    decision 5). An invitation is accepted after signing in, as with
    Google; the email path takes none.
17. **Where garam sends mail, a new account has an email, Google or
    Apple.** Signing up with a username is refused there, with
    `email_required`. Accounts with a username sign in as before. Where
    garam sends no mail, signing up with a username stays and the email
    path answers `mail_unconfigured`.

### Mail, words and logs

18. **The mail holds the code and no link**, in Korean and then English,
    and the code is not in the subject. It says what the code does and
    when it was asked for, since somebody else may have asked and want
    it read out to them.

    | Part | Korean | English |
    | --- | --- | --- |
    | Subject | [garam] 확인 코드 | Your confirmation code |
    | Code | 확인 코드: 1234 5678 | Your code: 1234 5678 |
    | What it does | 이 코드로 계정을 만들거나 비밀번호를 바꿉니다. 아무에게도 알려 주지 마세요. garam은 코드를 묻지 않습니다. | This code makes an account or changes its password. Give it to nobody. garam never asks for it. |
    | When | {시각}에 요청했습니다. 10분 안에 garam 화면에 입력하세요. | Asked for at {time}. Enter it on the garam page within 10 minutes. |
    | Not asked for | 요청하지 않았다면 이 메일을 무시하세요. 계정은 바뀌지 않습니다. | If you did not ask for this, ignore this mail. Nothing changes. |

19. **A password replaced by a code is told to its address**, which the
    second step has at hand. The mail follows the change, and one that
    cannot be sent does not undo it. A password changed while signed in
    is told to nobody, since garam keeps no address.

    | Part | Korean | English |
    | --- | --- | --- |
    | Subject | [garam] 비밀번호가 바뀌었습니다 | Your password was changed |
    | Text | {시각}에 비밀번호가 바뀌고 다른 기기는 모두 로그아웃되었습니다. 직접 바꾸지 않았다면 로그인 화면의 "비밀번호를 잊었나요?"로 바로 바꾸세요. | Your password was changed at {time} and every other device was signed out. If it was not you, change it now with "Forgot your password?" on the sign-in page. |

20. **An address that bounced or reported garam's mail gets none, and
    can be let in again.** A code for it is refused with
    `mail_suppressed`, and the screen says to use another address or to
    write to garam. An operator lifts it by a command, once the person
    who holds the address asks. Nothing lifts it by itself.

    | Korean | English |
    | --- | --- |
    | 이 주소로는 메일을 보낼 수 없습니다. 다른 주소를 쓰거나 garam에 문의하세요. | garam cannot send mail to this address. Use another one, or contact garam. |

21. **The screens are the site's sign-in and sign-up pages.** Sign-up
    asks a name and an address, then the code and a password. Sign-in
    has "비밀번호를 잊었나요?" ("Forgot your password?"), which asks the
    address. Both say to use Google's or Apple's button where the
    account was made with it. Decision 6's two answers are said so:

    | Where | Korean | English |
    | --- | --- | --- |
    | `account_exists` | 이 주소의 계정이 이미 있습니다. 비밀번호를 바꾸고 로그인할까요? 다른 기기는 모두 로그아웃됩니다. | An account already uses this address. Change its password and sign in? Every other device is signed out. |
    | `account_absent` | 이 주소의 계정이 없습니다. 이름을 적으면 새로 만듭니다. | No account uses this address. Enter a name to create one. |

22. **No password, code, `flow` or address is written to a log**, at any
    level. The code and the `flow` are types that print as a mark, as a
    password is.

## Consequences

- A person needs no Google or Apple account, and an email account can be
  recovered. An account with a username cannot, as before.
- Whoever holds a mailbox holds its email account.
- An address with letters beyond ASCII cannot be used.
- A stranger with many clients can still use up the codes of an address
  for a day, or hold a name at its loose bound. A browser its person has
  signed in on goes on working for both; a new one waits.
- A deployment sends 2,000 codes a day at most, and at most one more
  mail for each code used. A day with more sign-ups than that turns
  people away until the bound is raised.
- An address cannot be changed, or added to another account, in the
  first release.
- An identifier is no longer readable: `local-` and a provider's subject
  mark accounts made before this alone.
- The release that draws identifiers goes out with every server of the
  one before stopped. While both ran, a sign-in answered by the older
  would make an empty account beside the right one.

## Signs the decision was wrong

- People with a Google account make a second one by email and ask where
  their organizations went.
- Codes arrive after they lapse, or more than one in ten is never
  entered.
- Somebody meets a bound while they are signing up, or the deployment
  passes half of its day's codes.
- People write that their address is refused, more than now and then.

## Options considered

- **A link in the mail.** Programs that read mail open links, and the
  link signs in the device that opens it and not the one that asked.
- **Separate routes for signing up and for a forgotten password.** Twice
  the routes, mails and bounds, and each has to hide what the other
  tells.
- **Six digits.** With ten codes a day and five tries, eight leave a
  guess one in two million a day where six leave one in twenty thousand.
- **One bound for each name.** The simplest, and anybody who knows a
  name could keep its person out with a wrong password a minute.
- **A puzzle for people to solve before a code is sent.** It stops
  programs better than a count of clients, and brings a third party's
  script into the sign-in page. It is the next step if the bounds are
  met.
- **Turning an address in other letters to its ASCII form.** Two
  spellings of one mailbox are where a code goes to the wrong one.
- **Keeping the address in the clear.** It would let garam show it and
  mail later news, at the cost of a table of addresses that nothing in
  the first release needs.
- **A list of identifiers used, with the old derivation.** A person who
  comes back with the same Google account would be refused for good.
- **Joining accounts of one verified address.** See decision 3.

## Errata

- **2026-12-25, decisions 10 and 11.** They take an IPv6 /64 for all
  that one customer has. A network may hand a customer a /56 or a /48,
  whose holder has a /64 for each try. The bounds stand, and a /48 has
  ones of its own beside each client's, five times as many: 50 codes an
  hour and 150 a day, and in ten minutes 500 wrong passwords and 50 at
  one username, so that no /48 fills a username's 500 alone.
- **2026-12-25, decision 11.** It takes a session for one sign-in. A web
  client's session is opened from a sign-in, which may open many, so a
  change of a password is counted by the sign-in, ten in ten minutes,
  and by the account, 100 (garam-server ADR-0415).
- **2026-12-26, decision 10.** It keeps the last 200 codes of the
  deployment's day for known browsers and says nothing of its hour, which
  ends for them in the same way. The bounds stand, and the last 60 of an
  hour's 300 are for known browsers too.
