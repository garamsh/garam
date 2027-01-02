# The phone app

How `garam-mobile/`, the app for iPhone and Android, is built. What it
is for and what a viewer may do are in
[remote-devices.md](./remote-devices.md).

**Built in part, and released to nobody.** The app opens, shows its
bottom menu of Home, Chat and Cowork, draws what waits for the owner,
the list of chats and one chat, takes answers and words written there,
and has an app lock. It reads the organization's Cowork. It makes an
account, signs a person in with Google, Apple or a password, and out
again. It links to no PC, and says so on Home and Chat.

## Current decisions

- **Flutter, one code base for both systems** (ADR-0458). Oldest
  supported: iOS 17 and Android 11. Identifier `sh.garam.mobile`, and
  the name a person reads is `garam`. It is built for the iPhone alone,
  not the iPad.
- **Folders by subject under `lib/`**: `app`, `home`, `chat`, `cowork`,
  `auth`, `settings`, `host`, `tasks`, `inbox`, `messages`, `api`,
  `design`, and `l10n` for the Korean and English words.
- **Every screen reaches a PC's data through one port,**
  `HostPort` (`lib/host/`). `lib/main.dart` is the composition site and
  gives it the implementation of a phone that no PC has approved, or in
  a build with remote use `PhoneHost` (`lib/host/link/phone_host.dart`).
  `demo/main.dart` gives it made-up data, for development and pictures.
- **A person signs in on the app's own screens** (ADR-0452 of
  garam-server), and nothing of the app is shown before. The password is
  sent once and kept nowhere. The session is bound to a P-256 key that
  stays in the Secure Enclave or the Android Keystore; its tokens are in
  the Keychain or sealed under a Keystore key, and move to no other
  phone. The first run after an install forgets what an earlier one left,
  the mark garam knows the phone by with it.
  A build names one deployment (`GARAM_ENDPOINT`), over https.
- **The session is given up only on an answer.** Storage that cannot be
  read is read again and otherwise left for a later launch; only what is
  read and is no session is deleted. Signing out waits ten seconds for
  garam and forgets the session whatever came of it, and what answers
  late changes nothing of a later session. That a sign-out has begun is
  kept before garam is asked, and one the app does not live through is
  finished at its next launch, or before a new session is kept. Device
  keys that would not go are tried again at the next launch. Where the
  key store cannot be used, as before an iPhone's first unlock, what may
  be a first run reads and deletes nothing, and is settled before a
  sign-in. A proof refused for its time is made again by the answer's
  `Date`, and a clock that cannot be set right that way is named to the
  person. A password shown is hidden once the app is not in front, and a
  keyboard is told to learn neither a password nor what is said to a
  bot.
- **No link opens a screen:** Flutter's deep linking is off on both.
- **The first screen offers what the deployment turned on**, read from
  it each time (`listProviders`). Google is asked through the phone's own
  sign-in and Apple, on iPhone alone, with Apple's own button. Each is
  reached through one port, `IdentityProviders` (`lib/auth/`), and the
  token it returns carries a nonce made from the phone's key, so it opens
  a session for that phone alone.
- **A new account is made only once the person says they are 14 or
  older.** The token is held in memory while they are asked, and dropped
  when they leave the app or go back; reading the terms or the privacy
  policy does not count as leaving.
- **An account is made as
  [ADR-0463](./adr/0463-sign-up-asks-the-address-password-and-name-together-with-a-box-for-the-age-and-one-for-the-terms.md)
  says**: under an address proved by a mailed code where the deployment
  mails one, and under a username where it does not. The app reads which
  from the deployment and holds no date. The password and the name stay
  in memory until the code is spent. A provider's button carries the age
  only while both boxes are checked. An address that already has an
  account made with a provider alone is told of with the provider's
  name, and the person signs in to it or asks for another account
  ([ADR-0462](./adr/0462-a-person-adds-and-takes-off-ways-to-sign-in-by-proving-both-sides-and-an-address-in-common-only-tells-them-of-the-account-they-have.md)
  §12). A provider's first sign-in that garam answers the same way is
  not asked about yet.
- **A forgotten password is set again with a mailed code**, offered only
  where the deployment signs in with an address, and signs the person in.
  Where the address has no account, the screen makes one and asks for what
  any new account asks: a name, the age and the terms. An address signed in
  to another way is told so, with that way's button.
- **A request that is given up on is cut**, a refresh after ten seconds
  and a sign-in after thirty, so it cannot reach garam after the app has
  tried again. Where a request that can make an account had no answer,
  the person is told it may have been made.
- **Only the latest sign-in is taken.** The session an earlier one was
  answered is ended at garam. While a request that cannot be taken back
  is out, what it was sent from cannot be changed and the code's screen
  offers no way out.
- **The app lock is off until the person turns it on**
  ([ADR-0512](./adr/0512-the-phone-opens-linking-only-where-the-person-asks-for-it-and-its-app-lock-is-off-until-turned-on.md))
  and reached through one port, `LockPort` (`lib/auth/`). Turned on,
  nothing of the app is shown until the phone has confirmed the person,
  as the app opens and after a minute or more away. What cannot be read
  stays locked, and a phone without a screen lock shows nothing, lock on
  or off. Turning the lock on or off asks for the person once. The keys
  ask at each use whatever the lock is. A clock set back counts as long
  away. Android backs nothing of the app up and moves nothing of it to
  another phone.
- **A locked app is not pictured in the system's list of apps.** Where
  the lock is on, the app covers itself as soon as it stops being the
  one in use. Android 13 and later is also told to keep no picture of
  it. The screens that make an account, take a password or a code and
  confirm an age are covered so with the lock off too. Screenshots the
  person takes are not blocked.
- **The account's deletion is asked for in the app** (garam-server
  ADR-0461), from settings, where `/v1/me/deletion` says it is offered
  or could not be read. The person signs in again first. A new session
  that cannot be told to be theirs is ended and not kept, one of an
  account being deleted included. While a request is out its screen is
  not left. The phone forgets its session and key once garam answers the
  day of erasing; where no answer came, the app says it could not tell
  and reads again after another sign-in. A session a read finds ended is
  forgotten, to sign in from the start. The mark garam knows the phone
  by stays, as at signing out.
- **The settings list the ways the account signs in, and connect one
  or take one off**
  (`lib/sign_ins/`,
  [ADR-0462](./adr/0462-a-person-adds-and-takes-off-ways-to-sign-in-by-proving-both-sides-and-an-address-in-common-only-tells-them-of-the-account-they-have.md)).
  The only way has no button. Where garam asks for a newer sign-in or
  one by another way, the person signs in again and the way is asked
  for once more, not twice. The list is read again after each asking,
  so what it shows is what garam holds. A provider's account is
  connected after the person is asked, and an address by the code
  mailed to it, with a new password where the account has no username.
  No username is added on the phone. A kind is said to be connected
  only where the list read back holds it. An address connected already
  is not said to be added; where an earlier try's answer was lost, the
  person is told the password may be the first one typed. A request a
  401 refuses with a reason is not sent again, and what `/v1/me`
  answers after another has signed in is dropped.
- **Home is not drawn for an account that may be being deleted.** After
  a sign-in, or once such an account was shown, the app waits for the
  read and offers to try again where it fails. A deployment that refuses
  the read with 403 or 404 takes no request from the app, and home is
  drawn. A person signed in to an account being deleted is shown that in
  place of the app, with keeping the account and signing out. Handing
  over or deleting an organization opens the web.
- **A reply is drawn from its Markdown and fetches nothing.** A picture
  it names shows its description.
- **Cowork is read from garam as the person signed in** (`lib/cowork/`),
  through one port, `CoworkPort`, and no PC takes part. Every build has
  it, and changes the title and words of a page alone. The organization is the first by name of the
  person's; the phone has no way to choose another. It is asked for when
  its tab is shown.
- **Nothing of Cowork is kept on the phone.** What was read is held by
  the screens alone and dropped as the app locks, as the session ends and
  as the account changes. The one thing held through a lock is words
  written and not saved yet, which are not drawn while it is shut. No title or words go into a log or an error.
- **A page's words are outside words.** They are read line by line as
  the desktop's editor reads them, no HTML is drawn and no address is
  fetched. A link is opened only when pressed, after its whole address is
  shown, and only an `http` or `https` address or a page of garam.
- **A body to be changed is blocks that keep their bytes**
  (`lib/cowork/page_draft.dart`). Headings, words, lists and checks can
  be changed; a table, a picture, code, columns, a quote and a mark the
  phone does not know are written back as they were read, and so is
  every block nobody changed.
- **A page is changed where its `access` is `edit` or `manage`**
  (`lib/cowork/edit_screen.dart`), one field to a block; a kept block is
  drawn between them. It is saved a while after the last change, on done
  and on leaving, and tried again while it has not arrived. Where the
  right was lost the words can be copied. Undo does not go back past
  words of others.
- **A change goes over the version it was written over**
  (`lib/cowork/page_edit.dart`,
  [ADR-0518](./adr/0518-the-phone-changes-an-organizations-cowork-pages-over-the-version-read-and-keeps-unsaved-words-locked-until-they-are-saved.md)).
  Only what changed is sent. Where garam answers that the page changed,
  it is read again and the two are put together block by block
  (`page_merge.dart`); where both changed one place, nothing is sent
  until the person chooses, and the choice is for those places alone.
- **What is not saved yet is kept locked on the phone**, and nothing else
  of Cowork is (`lib/cowork/draft_store.dart`, ADR-0518): in the secure
  store the session is in, by organization and page, dropped once saved.
  The page says that words wait, and editing it goes on from them over
  the version they were written over. Where they may no longer be sent
  they can be copied or dropped. Signing out first names them; any end of
  the session, and a new sign-in, drops them. Leaving words that could
  not be kept is asked first.
- **A chat says how far the owner's words got** (ADR-0447 §5) until the
  PC has them.
- **A work is one line under the words that asked for it**: its state,
  how many steps and how long. A press reads the steps from the PC
  (`steps.get`), again as they change while the work is in hand, and a
  step shows what it put out. A work that ended well without a step has
  no line, and with the PC off the line opens nothing.
- **A send that waits under a message is one line there**
  (`sendWaits`), which says nothing of the send. A press opens the
  screen that allows it where one send of the chat can be told, and Home
  otherwise. Where this phone cannot allow it, with the PC off or the
  send answered on the PC alone, the line names the PC instead.
- **Linking opens only where the person asks for it**
  ([ADR-0512](./adr/0512-the-phone-opens-linking-only-where-the-person-asks-for-it-and-its-app-lock-is-off-until-turned-on.md)).
  Where no PC is to be seen, Home and Chat say why one is connected and
  have one button for it (`LinkPrompt`, `lib/devices/`), which also says
  that the approval key is gone or that a new list was not heard to be
  taken, and why a press opened nothing. To link, the camera reads the
  code a PC or another phone shows, the person confirms the device it
  names, and that one allows it too. Linking goes through one port,
  `LinkPort`, which only a build with remote use has an implementation
  of (`PhoneLink`), so a release shows none of these screens.
- **The camera is read by the system's own parts**: AVFoundation on an
  iPhone, CameraX and ZXing core on Android, where neither sends anything
  out. Native code hands Dart the text of a QR code alone and keeps no
  frame; Dart says whether it has the form of a listed device's code. The
  camera stops at the first such code, on leaving the screen and as the
  app goes behind. An Android build without remote use holds neither the
  reader nor the camera permission. An iPhone's holds the reader, which
  nothing opens.
- **Android libraries are pinned by version**, with no file of their
  hashes.
- **The settings list the account's devices and allow a new phone or PC**:
  each device but this phone can be taken away once the person says so.
  The person first chooses a phone or a PC, which the phone's offer and
  the approval at garam name, and a code of another kind of device is
  refused. For a PC this phone reads the new PC's code; for a phone it
  shows one, with the time it has left, and the new phone reads it. Either
  way it says what the device is and what it will get, and signs only
  after the phone's own check; there is no way back while that runs. While
  it asks, the phone keeps looking at garam, and an approval that is over
  there closes the question; it looks again before the check and before it
  gives the entry. A code whose time is over, or that was read, is shown
  no longer. All of it goes through one port, `DevicesPort`, which only a
  build with remote use has an implementation of (`PhoneDevices`).
- **A PC can also be allowed by numbers**, where the camera cannot read
  its code, may not be used or does not open: the person types the number
  the new PC shows, then types into that PC the number this phone shows,
  and says so on the phone, which nothing else tells it. The question and
  the phone's own check follow as for a code. A wrong number ends the
  approval, and so does leaving. The phone counts the wrong ones beside
  the kept list, where signing out does not clear the count; the fifth
  within an hour ends numbers for an hour. An approval the new PC ends
  allows nothing.
- **The device list is read off the kept list.** Names, kinds and when
  each was added come from its entries, and from garam only which are
  connected. The list says where it is behind garam's, and where the two
  have parted nothing is added or taken away. A device taken away since
  this phone joined stays listed until each PC that was in the list then
  has said it knows.
- **A kept list is shown only to its account.** The phone writes down the
  account garam last named and forgets it as any session begins or ends,
  so where garam is not reached and none was named, nothing is shown.
- **The list decides whether a change was made.** An entry given to
  garam is looked for in the list that is followed after it, whether
  garam answered or not. Where the list cannot be read the screen says so
  and can look again.
- **The phone trusts the list it took itself** (`lib/devices/`,
  `specs/remote-devices` §5): entries are kept in
  the Keychain or the Keystore's storage, and only ones that go on from
  them by the rules are added. Where garam's list parted from the kept one
  the phone claims nothing from then on. Another account's list or one
  begun anew changes nothing, and a phone the list removed deletes its
  keys. A sign-out the person asked for, the account's deletion and a new
  install delete keys and list; a session that ran out does not. No build
  runs this yet.
- **A phone joins the list by the code a listed PC shows**
  (`lib/devices/joining.dart`, `specs/remote-devices` §6.3). Reading the
  code changes nothing and gives garam nothing, and a phone that is in
  the offered list by what it keeps is refused, whatever garam says. Once
  the person says to connect, the keys and the list that are here are
  deleted, another account's too, which the screen says first, and new
  keys are made. The list is kept only once it adds this phone, by the PC
  that took part, and beside the keys it names. An error that passes is
  asked again, and the phone gives up only after an answer. An approval
  that fails or that the person leaves ends and takes the new keys with
  it. Its keys are the system's, and the approval is timed by the
  phone's clock that counts its sleep (`lib/devices/phone_joining.dart`).
  No screen reaches it yet.
- **A person with none of their devices left starts a new list** from the
  screen that asks for a PC's code (`lib/devices/new_list.dart`). Nothing
  this phone has is replaced until garam holds the new list: its keys are
  made beside the ones in use, and its first entry is kept, in a file
  written to the disk, until it is known whether garam took it. The list
  is begun only over the one the person was asked about, and the system
  asks for them outside the list's turn. A refusal or a turn back
  destroys the new keys alone. An entry whose new keys are gone is
  dropped and never sent, and a drop forgets the entry before the keys.
  An answer that is lost is settled by reading which list garam holds,
  before the list is next followed. The entry is given up only where
  garam is heard to hold another list, and is sent again only where the
  person asks, which begins no other list. The screen says that one waits,
  and lets it be given up while garam still has the old one. An
  unfinished one of another account is said to go, and goes, before new
  keys are made. Where an account has a list, the person signs in once
  more first. A phone already in the list is led to adding a PC instead,
  unless the system gave up its approval key, and then it may begin anew.
- **A list on garam that is not this phone's is said**, with a press
  that leads to joining it, on the home, over the chat list, where a
  chat's words are written and in the settings' devices, which then show this phone alone
  (`lib/devices/list_differs.dart`, `specs/remote-devices` §5.8).
- **The devices signed in are listed in the settings**
  (`lib/sign_ins/sessions_screen.dart`), this phone first and with no way
  to sign it out there, since that is the settings' own. Each other one
  is signed out after the person is asked, one at a time or all of them,
  and one that is not signed out stays with a line that says so. The end
  of starting over leads there too, for a lost device.
- **A change of the ways to sign in is told over every tab**
  (`lib/sign_ins/change_notice.dart`, garam ADR-0462 decision 16), the
  newest first, from what `GET /v1/me` names. It is read as the app
  opens, on return to it and after the list of ways. A close keeps the
  change's identifier on the phone.
- **Remote use is in a build only by its switch**
  (`lib/devices/remote_build.dart`, `--dart-define=GARAM_REMOTE=true`),
  which no release has: the built release is searched for what only
  remote use holds. With it, a sign-out, a deleted account and a first
  run destroy the phone's device keys and its list.
- **Home is drawn from each PC's latest view** and its waiting entries
  (`specs/remote-devices`). A card offers its buttons only where this
  phone may answer it. A `send` is read whole from the PC before a
  button is offered, and nothing of it is held for a PC that is off. A press
  signs the last read of the card with the approval key
  (`lib/host/link/sends.dart`), no value is read while the person is
  asked, and a space the PC does not know is said to be unknown.
  The screen sends only what was scrolled to its end, draws a mark at each
  invisible character, draws every fact it takes, and leaves to the PC a
  message with a fact it has no words for. The system's prompt for a
  change of devices says whether a device is added or removed, then
  names it as a send's prompt names who is sent to. An answer that was
  signed and given, and not heard of again, is said to be unknown and
  never to have failed.
- **A release holds nothing of `demo/`.** `test/` walks what
  `lib/main.dart` reaches, and `make check-android` searches the built
  app, as `make build-android` searches the bundle to be handed out.
- **What it signs and seals is a package of its own,**
  `garam-mobile/remote/`, which draws, stores and connects nothing
  ([ADR-0461](./adr/0461-the-phone-app-signs-and-seals-with-boringssl-through-one-file-and-writes-only-the-order-that-hpke-gives.md)).
  BoringSSL does the computing and one file calls it. It has what a
  viewer does by `specs/remote-devices/`: the list, key
  documents, both approvals, envelopes, their numbers, and the words.
  What garam or a host alone does is in `lib/remote`. Its tests read the
  specification's vectors in their place, open what `lib/remote` sealed,
  and seal what `lib/remote` then opens. The private keys come in
  through two ports. No screen of the app uses it yet.
- **The phone's device keys are in the system's places**
  (`lib/devices/phone_keys.dart`, `PhoneKeys.swift`, `PhoneKeys.kt`).
  The identity and approval keys are P-256 keys of the Secure Enclave or
  the Keystore, and the approval key has the system ask for the person at
  each signature, so a phone without a screen lock gets no keys.
  A receiving key is held by the Keystore where it can, and is otherwise
  stored sealed and read per use (ADR-0461 decision 7, ADR-0470); it is
  looked for where it was put, whatever the system has become since.
  A locked phone is an error that keeps what waits for the key, and only
  a bad peer gives no agreement. The keys are one account's: beginning
  destroys what there was and names the account last, and signing out
  and a first run must destroy them when a screen uses them.
  `garam-mobile/device/` runs them on Android 11 and 13 emulators and in
  an iPhone simulator. A simulator has no Secure Enclave and asks for
  nobody, so that the iPhone asks is seen on a phone alone.
- **What the phone and a PC tell each other goes in envelopes**
  (`lib/host/link/`, `specs/remote-devices`). For each PC the phone keeps
  the numbers it took and gave, the words it has yet to hand over and
  the words it took that the app has not yet acted on. Each PC's state is
  two files in the app's directory for what no backup takes, sealed
  under a key in the Keychain or the Keystore's storage and written over
  in turn: a send waits for the write, the Android storage plugin returns
  before its own write is on the disk, and Dart cannot flush the
  directory a rename would need. The first write fills both, so a torn one
  takes nothing with it. A state that cannot be read, or is of a later
  form, is an error that asks for the phone to be connected again, never
  a fresh start, and no new key is made while a file is left.
  Words to one PC go one at a time in number order. A word the phone
  writes is stored before it is sent and sent oldest first until it
  expires; what it says to a PC that is there is not stored. An envelope
  refused for something that can pass, such as a locked phone or the
  clock, is left to be opened again. Forgetting the phone, and beginning
  new keys, delete what was kept, and a state of another device ID is
  dropped.
- **`lib/host/link/carrier.dart` carries the envelopes** over the routes
  of `/v1/me/remote`: the phone's event stream, which it opens anew after
  90 seconds of silence, the sending, and the naming of what was taken.
  A live word is acted on as it comes. A kept or a latest one is stored
  and acted on after garam has given all that waited, and what was left
  undone is acted on first when the app starts again. Only what garam
  refused counts as not having reached it. What did not reach garam is
  given again while the stream holds, later each time up to 5 minutes.
  It ends where the list is no longer one the phone is served by: another
  account's or another list, one that parted, or no remote use. Nothing is
  sent from then on, and the screens are emptied. Nothing of one session
  is sent in another, and forgetting the phone waits for the requests that
  are out. The phone does not replace its own keys. The device list waits on a
  removal for each PC until the phone has kept that PC's word that it acts
  by the entry.
- **`PhoneHost` puts them together** while somebody is signed in and the
  phone is in that account's list, which it looks for every 30 seconds,
  and at once after a sign-in or a link. After garam's 429 or 5xx it waits
  as long as was asked, and longer each time up to 5 minutes; a list the
  phone is not served by is looked at again after 15 minutes. Nothing is
  said of the PCs until the list was read, and where garam is not reached
  the kept list names them, so a connected phone is not offered linking. As
  a stream holds anew it reads which PCs are connected and asks for their
  lists whole. A sign-out takes what was on the screen with it as it is
  pressed, and ends while the screen is empty.
- **The system's prompt names who is sent to** as the approval's screen
  does: hidden characters marked, the name set apart from the words beside
  it and cut where long, in a sentence that says whether the send is
  allowed or refused.
  A PC whose kept state cannot be read is named on the home and in its
  chats as one the phone has to be added to again, which takes no words
  until then.
- **The lists are put together from each PC's `view` words**
  (`lib/host/link/views.dart`), held in memory and asked for whole as the
  phone connects. While a screen watches them each PC is told every 30
  seconds. A view with a page missing deletes nothing, and a gap
  in a PC's live numbers asks it for the whole. A space the PC
  does not say is shown as none, never as the owner's own. An open chat
  is put together from its `chat.page` words (`pages.dart`), and asks
  only for what changed where it was read before. What is older is asked
  for near the top of the conversation and drawn from the lowest place
  that runs on unbroken to the latest, and the rest of a cut text on its
  own press. The owner's words show
  from the moment they are written, with how far they got (`outbox.dart`). So does an answer to a card
  until its receipt comes.
- **A phone is woken only once its owner said so** (`lib/notices`). An
  iPhone and Android 13 and on ask by their own prompt; Android 11 and
  12, which show notifications unasked, by the app's screen. Each asks
  once the phone is connected. An iPhone registers with APNs only once
  allowed, and shows what garam's push says. Firebase's own provider and
  every collection of its are out of the Android manifest, and it is
  begun only to ask for a token or to delete one, so a phone that was
  not allowed makes no installation ID and sends Google nothing. garam
  is told the token and the language of its one sentence, and both go as
  notifications are turned off, here or in the phone's settings, or
  nobody is signed in. An Android push shows the app's own words,
  whatever it holds: the fields of a `notification` message are taken
  out before Firebase reads them, and Google Play services is told to
  draw none in the app's place. The Firebase project is read at build
  time from the file `GARAM_FIREBASE_CONFIG` names, which is never
  committed, and an Android build without it has no notifications. The
  team that signs an iPhone build is not committed either.
- **Colours are generated** from `lib/design`'s stylesheet and the
  desktop's primary colour into `lib/design/tokens.g.dart`, and
  `check-gen` keeps it current. Bot characters are copied from
  `lib/design` at build time. The text sizes and spacing are those of
  the approved drawings, which `lib/design`'s scale does not hold, each
  named in `lib/design/measures.dart`. The colours and places the
  stylesheet does not hold are in `lib/design/drawn.dart`.
- **One part draws every see-through surface**,
  `lib/design/glass.dart`, for what floats over a list and for nothing in
  one. It is solid with no blur while the iPhone's Reduce Transparency or
  the phone's high contrast is on, and from the moment the phone has drawn
  late often enough behind one until the app starts again
  (`lib/design/translucency.dart` holds the counts).
  The font is Pretendard.
- **The test build holds remote use and is handed to nobody.**
  `.github/workflows/mobile-testing.yml` starts by hand, on `dev` alone,
  reads its secrets from the environment `mobile-testing` and signs both
  apps. A public repository's run leaves no signed file that another
  can read: it keeps neither app unless `keep_locked` is chosen at the
  start, and then each for one day, locked (`tool/lock.sh`) to the
  certificates in the environment's variable `GARAM_LOCK_CERTS`, whose
  keys the workflow does not hold. Who opens one compares its SHA-256
  with the one the run said, as the lock itself does not show a changed
  file. It also starts the signed Android release on an emulator
  and waits for the first screen. A release is still refused remote use
  (`build-android`).
- **The app's version is garam's** without `-dev.N` or `-rc.N`
  (`tool/version.sh`), and both stores' builds of one run take one build
  number, the minutes since 2026 began, which grows whichever workflow
  builds.
- **An Android release is signed with the store's upload key**, taken
  from the environment at build time, and is not built without it. CI
  reads a profile build, which is handed to nobody. The versions of the
  iPhone's Swift packages are committed, and `make build-ios` fails on
  others.
- **A saved password of garam.sh fills the app's screen**: the app and
  `garam.sh` name each other, through asset links on Android and
  associated domains on iPhone.
- **CI checks and builds it** (`.github/workflows/ci.yml`): the module
  gate, pictures of the screens measured against the drawing, a profile
  build for Android, an unsigned one for iPhone and pictures from an
  iPhone simulator. It runs what the app seals with on an Android 11
  emulator and in the simulator. It keeps pictures and no build.
- **The Inbox and tasks are garam's, read over the session the person
  signed in with**
  ([ADR-0475](./adr/0475-a-task-its-questions-and-the-inbox-are-garams-own-cowork-is-the-first-service-over-them-and-a-task-holds-a-page-by-a-link-alone.md)),
  by the same operations and rows as the desktop. `InboxPort`
  (`lib/inbox/`) reads `listMyInbox` and marks rows read, `TasksPort`
  (`lib/tasks/`) reads and writes tasks, and `lib/api/` is what both ask
  through. Nothing read is kept on the phone but the marks on an
  organization's mail (below), and neither a log nor an error holds an
  ID or a word of it. The web has neither.
- **A list is read a page at a time,** the next once its end is in
  sight, and again when the app returns to the front, when Home is
  chosen and when a screen over it closes. Nothing asks by the clock.
- **Nothing is not the same as not there.** A server that answers 404,
  and an organization it answers as unavailable, are said to have none
  yet; one that answers slowly is named; and a list that cannot be read
  says so, over what the PC holds.
- **What it encrypts with is listed in
  [mobile-cryptography.md](./mobile-cryptography.md).**
- **The line icons are Lucide's own elements,** each the one the
  desktop uses for the same meaning, at a stroke of 2 on its 24px grid.
  `tool/lucide.mjs` writes `lib/design/lucide.g.dart` and Lucide's
  licence from the `lucide-react` that `lib/design` pins, and
  `check-gen` fails where either differs. `path_parsing` reads the path
  data, and `lib/design/svg_shapes.dart` draws it.
- **Licences are read from Flutter's `LicenseRegistry`.** Settings lists
  what each system's build links, and what the registry does not collect
  is added in `lib/settings/licences.dart`: the font, Lucide, the
  iPhone's and Android's own libraries, and BoringSSL and the scanner's
  in a build with remote use.
- **The icon and the launch screen are drawn in `icon/`**; the two
  systems' resources are made from those files. The app's icon is the
  same in light and dark, the iPhone's dark image being the light one;
  the tinted and themed images are drawn only where the person asks the
  system for them.
- **A build with no `TasksPort` has no way to the task screens,** and
  one with no `InboxPort` lists no news. A release composes both
  (`lib/main.dart`).
- **Home lists the person's turn, then what else came**
  (ADR-0496, which [#4105](https://github.com/garamsh/garam/pull/4105)
  records). The turn is what waits on the PCs, the Inbox's rows that are
  the person's, and every task the port says is in their turn that no
  row stands for, newest first. The rows of one thing are one line, but
  two open questions are two. The bot seats that wait on the person are
  lines of it too (below). A line opens its task's question, its
  comment or its organization's page, and opening it marks it read; a
  row of a kind the build does not know draws its title alone and opens
  nothing. A question or a request that ended before the person read
  it stays in the news until it is read, which pressing it does even
  where the phone has nothing to open. News is counted only where
  every page was read. The header leads to every task.
- **The number of the person's turn is garam's count** of the lines
  that are theirs (`yours`,
  [ADR-0499](./adr/0499-the-inboxs-number-is-how-many-lines-the-persons-turn-lists.md)),
  with what waits on the PCs and the seat lines the phone adds. A task
  is not added to it a second time; only where garam's list was not
  read are the person's tasks counted on the phone. The header and the
  Home button ask one function (`lib/inbox/inbox_sections.dart`).
- **A held line is put off or finished** (`lib/inbox/line_actions.dart`):
  until tomorrow or next week at nine by the phone's clock, moved to
  done, which marks it read, or marked unread. A line with an open question, or for an
  unfinished task assigned to the person, is not moved to done, and a
  line the PC or a seat holds has none of these.
- **One organization is looked at alone** on Home and the task list, by
  a person in more than one. What waits on a PC is of no organization
  and shows under all of them.
- **A bot seat is answered on the phone** (`SeatsPort`, `lib/seats/`).
  garam writes no Inbox row for one, so the phone reads the person's
  seats and each organization's, as the web does, and
  `lib/seats/seat_rows.dart` alone makes lines of them; a server row
  that links the seat's GRN stands in its place. An organization whose
  seats cannot be read is named, and one that refuses them to this
  person is not. An application is approved with the rights shown and
  left on, and no approval is sent while they are unread; an older
  app's application gets none and says so. A seat asked of the person
  is only declined here. A refused answer reads the seat again and is
  not sent again by itself.
- **While an organization's tasks are being moved**
  (`cowork.tasks_moving`) the task screens say so, and the other
  organizations' tasks still list.
- **A bot's card is answered on the phone where it asks for a choice**
  (`CardsPort`, `lib/cards/`). A card's row opens it; its words are
  read as plain outside words. A press sends one of its choices or the
  words written, with the revision read, and nothing else is sent; the
  card is read again after it. A kind the phone knows and does not
  answer says to answer it on the desktop, and only one it does not know
  asks for an update. Under its words it names the services whose
  content was read and ask for it (`contentFrom`), in every state, and
  leads only to an `https` address, once the person said so.
- **An organization's mail is a line of the Inbox,** put together as
  the desktop does: `listMyOrgMail` of each organization, the last
  year's, beside the Inbox's rows. garam holds no mark for it, so read,
  done and put off are kept on the phone by account
  (`lib/inbox/mail_marks.dart`), may differ from the desktop's and are
  cleared at sign-out. Its line's ID is the phone's alone and is never
  sent to the Inbox. Mail that cannot be read is said, and the rest
  lists.
- **What was done with an organization's data is a line too**
  (`lib/inbox/company_screen.dart`): who asked for the file, when it was
  downloaded, and that it could not be made. An owner is led to the data
  in the console; the phone downloads none of it.
- **A comment is read as its line is opened** (`CommentsPort`,
  `lib/comments/`), since a row holds no copy of the words: the page's
  conversation the comment is in, found among the page's latest comments
  where the row does not name it, or the task's comments. One that is
  deleted is said to be gone, and one older than a page answers at once
  to be read in the document. The box to reply in is there where the
  person's rights on the page reach a comment and the conversation is
  open, and on any task they read. A reply is sent once: where no answer
  came the words stay in the box and the conversation is read again. A
  task's comment goes under an ID kept while the words are the same; a
  page takes none. A named person is drawn as words alone, and a link
  opens as one on a page does. A page's comment leads to the page, and
  a task's to the task's screen. The copy of a personal page does not
  open.
- **A comment is changed and deleted on the task's screen,** by the one
  who wrote it; whoever asked for the task may also delete another's. A
  change is written apart from a new comment, whose words are kept, and
  one that did not go keeps its own. A reply calls a person or a bot by
  name: on a task, those in the task; on a page, the organization's
  members and bots. Whom the server did not tell is said.
- **A task has one screen** (`TasksPort.open`, `lib/tasks/`), which
  every row of a task opens: its state, assignee, requester, due date,
  words, question, linked documents and comments. It offers only what
  the contract says this person may do. It takes, hands back with a
  reason, finishes and reopens it; gives it to another; sets or clears
  the due date; links and unlinks a document; and deletes it after
  asking once. A change whose answer is lost, or that finds the task
  changed, is said and the task read again. The task and its comments
  are dropped when the app locks. A linked document opens as its page,
  and one the person cannot read is said to be one. Handing a
  task to the person's own bot is not offered, the phone having no place
  for what the bot then asks.
- **Its title and words are changed on a screen of their own,** saved
  over the version that was read: one changed meanwhile keeps what was
  written and says so, and closing with changes asks first. A question
  the person asked and nobody answered can be taken back, after asking
  once.
- **Sharing the linked documents is asked, never done by itself,** after
  a task is made, given or linked, of those its assignee cannot read and
  the person may share. Sharing adds the assignee as an editor of that
  page alone and keeps everyone else's role and reach; where the task
  has since left them, nothing is shared.
- **A question a notification or Home opens has a screen of its own**:
  the buttons it came with, each by its kind and with its note, a box
  for other words, what it was answered with once it has an answer, the
  titles of the linked documents, which open nothing there, and a way
  to the whole task. Where
  words from outside the organization are in the question, or that
  cannot be told, a line says so; a question that cannot be read is
  asked for again. The port answers as `answerTaskQuestion` takes it,
  one button's place or words, and names a task by its organization and
  ID.
- **A task is made on a screen of its own** as `createTask` takes it, by
  a person who has an organization and into one of theirs; a personal
  task is a PC's record and the phone cannot make one. Only the title
  and the assignee are asked for. With a button the body is the
  question, which goes to another than the maker. The screen draws the
  ID and keeps it while what is sent is the same, so a lost answer is
  asked for again without a second task. What is written is kept
  nowhere, and closing the screen drops it.
- **A message to a person or a bot is garam's** (`MessagesPort`,
  `lib/messages/`,
  [ADR-0498](./adr/0498-people-and-bots-of-an-organization-send-each-other-messages-one-at-a-time-and-only-the-two-read-them.md)).
  Home offers to write one only where the list of recipients answers; a
  garam without the route shows nothing of it. The list is people and
  bots together, and marks the person's own bot from their seats, since
  the list does not say. A message and a reply are sent under a request
  ID kept while the organization, the recipient and the words are the
  same, so sending again after a lost answer sends one. What is being
  written is held in memory while the app runs, one new message and one
  reply for each conversation. An Inbox row of a conversation opens it;
  what was read of it is dropped when the app locks, and nothing of a
  message is logged. Where `canSend` is false there is a line and no box
  to answer in.

## Rationale

A trial of three toolkits chose Flutter on what a person notices: input
delay, memory, selection and the keyboard
([ADR-0458](./adr/0458-the-phone-app-is-a-flutter-app-in-garam-mobile.md)).
The list of what a viewer may do and what the phone shows are
[ADR-0447](./adr/0447-an-owner-talks-with-the-bots-of-their-pc-from-their-other-devices-through-garam-which-carries-only-what-the-devices-sealed-for-each-other.md)'s.

## Open questions

- How the iPhone app is signed, and how each is handed to its store.
- Whether the cover alone is in time for the picture that Android 11 and
  12 keep of a recent app: not yet seen on a device.
