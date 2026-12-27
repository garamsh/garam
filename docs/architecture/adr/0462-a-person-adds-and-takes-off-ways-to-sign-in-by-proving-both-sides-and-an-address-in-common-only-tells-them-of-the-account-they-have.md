# ADR 0462: A person adds and takes off ways to sign in by proving both sides, and an address in common only tells them of the account they have

> Status: accepted, not built; supersedes in part
> [ADR-0421](./0421-a-mailed-code-proves-an-address-and-then-sets-a-password-which-makes-and-recovers-an-email-account-and-an-accounts-identifier-is-drawn-and-never-derived.md)
> (decision 3, and that an address cannot be added to an account);
> adds to
> [ADR-0420](./0420-a-person-deletes-their-account-after-signing-in-again-it-is-cut-off-at-once-and-erased-after-seven-days-and-what-they-wrote-for-an-organization-stays-without-their-name.md)
> (Apple is told of a deletion)
> Date: 2026-12-27

The rules are here. The tables and the order of locks that keep them are
garam-server's ADR-0453.

## Context

- **An account has one way to sign in**, and one of the same address is
  another account (ADR-0421 decision 3). Somebody who signed up with
  Apple on an iPhone and moves to Android, or who meets a screen with no
  Apple button, has no other way in.
- **People forget which button they used.** They press another and get
  an empty account.
- **The same address does not prove the same person.** Google's guide to
  verifying an ID token says Google is authoritative for an address that
  ends in `@gmail.com`, and for a verified one where `hd` is present,
  and that the ownership of any other may have changed since it was
  verified. A company gives the address of somebody who left to somebody
  else.
- **Apple may give an address of its own** in place of the person's. It
  forwards to them on any device until they turn it off, and takes mail
  only from domains registered with Apple.
- **A person who first comes by a provider is sent back to confirm their
  age** and has to press the provider's button a second time.
- **Apple asks that its tokens be revoked when an account is deleted**
  (technote TN3194, and "Revoke tokens" of its REST API, which takes a
  refresh token or an access token).
- **Apple tells a server of what a person does at Apple** ("Processing
  changes for Sign in with Apple accounts"): that they stopped using
  their Apple Account with garam, deleted it, or turned the forwarding
  of its address off or on. The notice is a signed token, sent to one
  address.

## Decision

### Joining

1. **An address in common joins nothing.** It is a reason to ask "is
   this account yours?" and no more. A way is added only where both
   sides are proven: the person signed in to the account, and has just
   proven the way they add. Were the address enough, its next holder
   would get the account and the sealed conversations of the last one.
2. **An account has at most one way of each kind**: Google, Apple, email
   and username. garam keeps no address and no provider's name for an
   account, so two of a kind could not be told apart on a screen. No
   username is added.
3. **Two accounts that exist are not merged.** A way that leads to
   another account is refused with `way_elsewhere`, and the screen says
   so.

### Adding and taking off

4. **Both take a person who signed in within the last ten minutes**, as
   deleting an account does (ADR-0420 decision 2). An older sign-in is
   refused with `sign_in_again`.
5. **The console's Sign-ins page lists the ways, and one page of the
   site changes them**, on the host a person signs in on. Google and
   Apple are added by going to them: the start of it is a request of
   garam's own page alone, and is tied to the sign-in it was made on.
   What comes back signs nobody in and makes no account: it is held as
   decision 9 has it, and only that sign-in adds it.
   - The phone app lists, adds and takes off on its own screens. It adds
     Google and Apple by the provider's ID token it holds (decision 14),
     which is checked as a sign-in in the app is, bound to the key of
     its session. No other session gives a token. garam does not store
     it, and the same one sent again changes nothing.
   - Ten minutes are counted from when the person signed in, on a phone
     too, and not from when its tokens were renewed.
   - An account whose deletion was asked for adds and takes off nothing.
   - The question waits for a press. What the page's address says opens
     it at most, and adds nothing by itself.
6. **An email address is added by the code mailed to it**, the code of
   ADR-0421 with its bounds, and a password.
   - An account with a username has a password already. It keeps it, for
     the username and the address alike, and can then be recovered.
   - **For seven days the added address does not reset that password.**
     A forgotten password is refused with `way_added_recently` where the
     address was added less than seven days ago and the username was
     there before it. The two share one password, so a new address that
     replaced it would change the older way, and end its sign-ins. The
     code stays good.
   - The address the provider gave as the person signed in is filled in,
     Apple's own address too, and they may write another. The browser
     holds that address for ten minutes in a cookie no script reads.
     garam stores only its hash. The cookie is good only with the
     sign-in it was made at and as it was made, and each signing in and
     out ends it, so nobody sees the address of who used the browser
     before them, and no notice goes to it.
   - The mail of ADR-0421 decision 18 says what the code does in these
     words: "이 코드로 계정을 만들거나 비밀번호를 바꾸거나 계정에 이
     이메일을 추가합니다.", "This code makes an account, changes its
     password or adds this email to an account."
   - Another person's code proves only the address: it is refused with
     `way_elsewhere` where the address has an account.
7. **A way is taken off by a person who signed in by another one**, just
   now, which shows that they can still get in. A sign-in by the way
   itself is refused with `sign_in_other_way`, and the last way with
   `last_way`. Taking off the last of email and username erases the
   password.
   - **A way added less than seven days ago takes off none that was
     there before it**: a sign-in by it is refused with
     `way_added_recently`. Somebody at an unlocked browser could
     otherwise add their own way, sign in by it and take off every other
     before its owner sees the notice. Decision 6 keeps the password of
     a username from a new address for the same reason.
   - Whether a way is the last is decided under a lock of the account,
     which adding and taking off both take, so two at once leave one.
8. **Adding ends no sign-in. Taking off ends every one that came by that
   way**, with what was opened from it, on browsers, PCs, phones and
   CLIs. One made before garam kept which way it came by counts as one
   of them. What was approved and not yet begun ends too. A session is
   made only while the account has the way it comes by, decided as it is
   stored, so a sign-in under way as its way is taken off opens none.

### Coming with a way garam does not know

9. **A proven sign-in is held for ten minutes, and the person decides
   on one page.** It is held where its account cannot be made at once:
   nobody confirmed the age, or an account has the address and the
   provider vouches for it as decision 13 has it.
   - A row holds the kind, the hash of the subject, the name, the hash
     of the address, where the sign-in was to land and, for decision 5,
     whose sign-in it is for. It holds no token of the provider and no
     address.
   - It is good once, in the browser that holds the value of a cookie of
     that host, whose hash is in the row. The cookie's name begins with
     `__Host-`, so no other host of the site sets it.
   - One that was not held for decision 5 is added only to an account
     that has the address it proved, of those the page told of. On any
     other it is as if there were none: the next person to sign in on
     that browser is not given the way of the last. Signing out erases
     it.
   - Reading it changes nothing. Using it is a JSON request that another
     site's page cannot make.
10. **The page confirms the age and makes the account by one press.** No
    account exists before it. Where the same sign-in got an account
    meanwhile, that account is signed in to.
11. **Where an account has the same address, the page says so first**
    and offers two things: sign in to it and add this way, or make a new
    account. The first goes through signing in and comes back to one
    question that names the account, and the person by the name the
    provider gave. The second is said in the request (`separate`), so no
    client makes a second account without asking.
12. **A right code for an address that only Google or Apple accounts
    have is answered `account_elsewhere`**, for signing up and for a
    forgotten password alike. The code stays good. The screen says which
    button to use and that a password can be added after. It offers a
    new account only to who was signing up.
13. **Which kinds of account they are is told only to who proved the
    mailbox**: by a right code, by Google where it is authoritative for
    the address, or by Apple. Anybody else who comes by Google is told
    nothing. No name, date or number of accounts is told to anyone.
14. **The phone app holds its own proof.** It keeps the provider's ID
    token in memory, is told `age_unconfirmed` or `account_elsewhere`,
    and sends it again with the answer. garam holds nothing for it.

### The address a provider verified

15. **Each way keeps the hash of the address its provider verified**,
    written anew at each sign-in by it, and erased where the provider
    verifies none and when the way is taken off. It is no way to sign
    in.
    - It finds the accounts of decisions 11 and 12.
    - It admits an invitation mailed to that address (garam-server
      ADR-0359), as does an email way's address. With more than one way,
      any of them admits it. Apple's own address is still not one an
      invitation matches.

### Telling the person

16. **A change is recorded, and told on every sign-in of the account**,
    the one that made it and one made later too. An owner who uses one
    browser alone would otherwise never see what somebody else changed
    on it. Each screen of the account shows it, on browsers, PCs and
    phones, for thirty days or until the person closes it there. This is
    what they can rely on. Every change of those thirty days is told,
    each with an identifier it is closed by, so a later one does not
    hide the one before.
17. **It is mailed where garam has an address at hand**: the one the
    person signed in with, held as decision 6 has it. garam keeps none,
    so a change made elsewhere is not mailed.

### A way a client does not know

18. **A client that meets a kind of way it does not know goes on**, and
    shows it by a general name. Phones keep an old version for long, and
    a kind may be added after it.

### Apple and a deleted account

19. **Apple is asked to revoke when the deletion is asked for.** The
    token is the access token of the sign-in the deletion needs. It is
    kept with that sign-in, sealed, for the same ten minutes, and used
    for nothing else. A refusal of Apple's holds nothing up.
20. **Who signed in by another way deletes the account all the same.**
    The dialog then says how to end garam's access in the settings of
    the Apple Account, as TN3194 has it. Taking Apple off an account
    revokes nothing at Apple: the address Apple gave may be the
    account's email way.

### What Apple tells garam

21. **garam takes Apple's notices** at `POST
    /api/v1/auth/apple/notifications` of the site. One is taken with
    Apple's signature, its issuer, an audience garam signs in with, on
    the web or in the app, and a time that is not ahead. Anything else
    changes nothing, and the body is bounded.
22. **Consent taken back, or the Apple Account deleted, ends the
    sign-ins that came by Apple** up to the time the notice gives, with
    what was opened from them, as decision 8 counts them. A later
    sign-in stays. The account and its ways stay: the person may allow
    garam again, and the way is theirs to take off. The same notice sent
    twice ends the same sign-ins, so none is stored to be known again.
23. **Forwarding turned off or on is logged and answered 200.** garam
    keeps no address to mark, and mail that comes back says it where
    somebody mails to it.

### Words

| Where | Korean | English |
| --- | --- | --- |
| The page of decision 11 | 이 이메일로 만든 계정이 있습니다. {Google}로 만들었습니다. 로그인하면 {Apple}도 함께 쓸 수 있습니다. | An account already uses this email. It was made with {Google}. Sign in to it to use {Apple} as well. |
| Its buttons | 로그인해서 연결 · 새 계정 만들기 | Sign in and connect · Create a new account |
| The question on coming back | {닉네임} 계정에 {Google} 로그인을 추가할까요? | Add {Google} sign-in to the account {name}? |
| Under it, with the provider's name for the person | {이름}의 {Google} 계정입니다. 다음부터 {Google}로도 로그인할 수 있습니다. | This is the {Google} account of {name}. You can sign in with {Google} from now on. |
| The buttons of a list of ways | 추가 · 빼기 | Add · Remove |
| Added | {이메일} 로그인을 추가했습니다. | {Email} sign-in was added. |
| `account_elsewhere` by a code | 이미 계정이 있습니다. {Apple}로 만든 계정입니다. 로그인한 뒤 비밀번호를 추가할 수 있습니다. | You already have an account. It was made with {Apple}. Sign in to it to add a password. |
| `way_elsewhere` | 추가할 수 없습니다. 다른 계정에서 쓰는 {Google} 계정입니다. 계정을 합칠 수는 없습니다. | This cannot be added. Another account uses this {Google} account. Accounts cannot be merged. |
| `last_way` | 하나뿐인 방법은 뺄 수 없습니다. | The only method cannot be removed. |
| `sign_in_other_way` | 지금은 뺄 수 없습니다. {Google}로 로그인한 상태입니다. 다른 방법으로 로그인한 뒤 뺄 수 있습니다. | This cannot be removed now. You are signed in with {Google}. Sign in another way first to remove it. |
| `way_added_recently` | 이 방법은 추가한 지 7일이 지나야 다른 방법을 뺄 수 있습니다. | A method can remove others seven days after it was added. |
| `way_added_recently`, for a forgotten password | 이 이메일은 추가한 지 7일이 지나야 비밀번호를 바꿀 수 있습니다. 아이디와 지금 비밀번호로 로그인하세요. | This email can reset the password seven days after it was added. Sign in with your username and password. |
| Taking off | {Google} 로그인을 뺄까요? {Google}로 로그인한 기기는 로그아웃됩니다. | Remove {Google} sign-in? Devices signed in with {Google} are signed out. |
| Taking off an email with no username left | 이메일로 로그인한 기기는 로그아웃되고, 비밀번호도 지워집니다. | Devices signed in with email are signed out, and the password is deleted. |
| The notice | {날짜}에 {Google} 로그인을 추가했습니다. 직접 한 일이 아니면 로그인 방법을 확인하세요. | {Google} sign-in was added on {date}. If this was not you, check your sign-in methods. |
| Deleting, with an Apple way and signed in otherwise | Apple 계정 설정의 ‘Apple로 로그인’에서 garam을 직접 지우세요. | Remove garam under "Sign in with Apple" in your Apple Account settings. |

## Consequences

- Somebody who signed up with Apple adds an email and a password, by
  the address Apple gave where they hid theirs, and gets in anywhere.
- A person can still make a second account by choosing to, and nothing
  joins the two later. They take the way off the one they do not want,
  or delete it.
- An email way on an address Apple gave stops being recoverable when the
  person turns the forwarding off. The password goes on working.
- Mail to such an address needs garam's sending domain registered with
  Apple before "Sign in with Apple" is turned on.
- Whoever sits at an unlocked browser where somebody signed in ten
  minutes ago can add a way. The notice covers that, and for seven days
  the way they added cannot shut the owner out.
- No mail of a change may go out (decision 17). The notice on the
  screens stays all the same.
- Somebody who forgets the password of a username just after adding an
  email waits a week, or signs in by another way.
- Somebody who signs in with Apple alone and adds an email to take
  Apple off waits a week.
- Apple vouches for an address as it was when it verified it. Where the
  address changed hands since, who signs in with Apple learns which
  kinds of account its next holder has, and no more: signing in to one
  takes its own way. That is accepted. Telling nobody who comes by Apple
  would have the many who have an account make a second one unknowing.
- A person with one way cannot take it off, and changes the address of
  an email way by taking it off after signing in by another.
- Somebody whose Google account is of an address Google does not host is
  told of no account, and makes a second one, until they prove that
  mailbox by a code.
- Taking off a way soon after the first release of this may sign out
  more than came by that way (decision 8).

## Signs the decision was wrong

- People go on making a second account by a button they did not mean,
  and write to ask for the two to be merged.
- People who are told of an account make a new one more often than they
  sign in to the one they have.
- Somebody takes a way off and cannot get in.
- A way is added that its person says they did not add.
- People stop at the page that holds their sign-in, or it lapses under
  them.

## Options considered

- **Joining at once where Google or Apple vouches for the address.** The
  fewest steps. The account it would join to may have been made by the
  address's last holder.
- **Saying that an account exists without its kind.** The person is then
  left to try each button, which is what brought them here.
- **Two Google accounts on one garam account.** It needs a stored name
  or address to tell them apart.
- **Taking off a way on any recent sign-in.** A step less, and it lets
  somebody take off the one way they had just proven and keep one that
  no longer works.
- **Holding the proof in the browser, signed or sealed.** Nothing would
  be stored, and nothing would make it good once.
- **Taking the Apple way off when consent is taken back.** An account
  with no other way would be left with none, and its person with no way
  back.
- **Keeping Apple's refresh token from the first sign-in.** Every
  deletion could then revoke. It is a secret for each account, kept for
  years, for one request.
- **Keeping the revocation token in the browser.** A deletion is asked
  for on the console's host, which the cookies of the sign-in's host do
  not reach.
- **Asking the person to sign in with Apple to delete.** Somebody who
  lost their Apple Account could then never delete garam's.
- **Letting a code set the password of a Google or Apple account.** It
  saves a sign-in, and the next holder of the address would enter the
  account by it.
