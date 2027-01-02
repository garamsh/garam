// The words of the window around the screens (the places, the sign-in,
// the notices) and of the errors the core returns by code, in English.
// Merged into `en` in messages.en.ts.
export const shellEn = {
  "shell.readSignInFailed":
    "Can’t read your sign-in on this PC. garam keeps trying; if this stays, close the app and open it again.",
  "shell.readPersonFailed":
    "Can’t read your account from garam.sh. garam keeps trying; check this PC’s internet connection.",
  "shell.switchOrgFailed": "Couldn’t switch organizations. Try again.",
  "shell.leaveAsk": "Leave and discard what you wrote?",
  "shell.leaveLoses": "What you haven’t saved is lost.",
  "shell.leave": "Discard and leave",
  "shell.screenFailed": "This screen can’t be shown.",
  "shell.screenAgain": "Open again",
  "shell.signOutFailed": "You’re still signed in. Try signing out again.",
  "notice.details": "Details",
  "shell.accessNotice":
    "One of your bots opened the Inbox of a bot registered with {organization}; that organization can see it.",
  "shell.registrationEnded":
    "{name}’s connection to {organization} has ended. The bot is paused, and its memory, files and your chats stay on this PC. You can go on using it or delete it.",
  "shell.accessNoticeUnnamed":
    "One of your bots opened the Inbox of a bot registered with an organization; that organization can see it.",
  "shell.registrationEndedUnnamed":
    "{name}’s connection to an organization has ended. The bot is paused, and its memory, files and your chats stay on this PC. You can go on using it or delete it.",
  "shell.accessTrouble":
    "{organization} can’t see yet who opened {name}. garam keeps sending it and nothing is lost; if this stays, check the internet connection.",
  "shell.accessTroubleFull":
    "{organization} can’t see yet who opened {name}, and the waiting list is full. Repeated opens are counted as one and nothing is lost; check the internet connection.",
  "shell.accessTroubleUnnamed":
    "An organization can’t see yet who opened {name}. garam keeps sending it and nothing is lost; if this stays, check the internet connection.",
  "shell.accessTroubleFullUnnamed":
    "An organization can’t see yet who opened {name}, and the waiting list is full. Repeated opens are counted as one and nothing is lost; check the internet connection.",
  "shell.accessFailures": "Sending failed {count} times in a row",
  "shell.unsaved.title": "Some writing is not saved",
  "shell.unsaved.about":
    "Closing garam now loses what you wrote in Cowork that could not be saved.",
  "shell.unsaved.stay": "Stay",
  "shell.unsaved.close": "Close anyway",
  "shell.unsaved.copy": "Copy",
  "shell.unsaved.discard": "Discard this",
  "shell.unsaved.signOut": "Sign out anyway",
  "shell.unsaved.signOutAbout":
    "Signing out loses what you wrote in an organization's Cowork that could not be saved.",
  "shell.undoFailed":
    "{name} is still paused. Start it from its screen in Bots.",
  "shell.checkFailedTitle": "Couldn’t check the bots on this PC",
  "shell.checkFailedNow": "Couldn’t check just now: {reason}",
  "shell.checking": "Checking…",
  "shell.tryAgain": "Try again",
  "shell.checkingBots": "Checking the bots on this PC",
  "shell.noBots.notYetMac": "Bots can’t run on this Mac yet.",
  "shell.noBots.notYetPc": "Bots can’t run on this PC yet.",
  "shell.noBots.notSetUp": "Get this Mac ready for bots",
  "shell.noBots.chip":
    "Bots run only on a Mac with Apple silicon. Everything else in the app works.",
  "shell.noBots.memory":
    "This Mac has less than 8 GB of memory, so it can’t run bots. Everything else in the app works.",
  "shell.noBots.oldSystem":
    "Bots need macOS 14 or later. This is macOS {version}.",
  "shell.reading": "Reading",

  "toast.undo": "Undo",
  "toast.close": "Dismiss",
  "toast.region": "Notifications",

  "update.available": "New version {latest}",
  "update.system": "Get it through your system update.",
  "update.verify":
    "Before installing, check the package against the key fingerprint shown on the download page: run gpg --show-keys on its signing-key.asc and compare the fingerprint, then gpg --verify on the package’s signature.",
  "update.download": "Download",
  "update.install": "Download the package and install it.",
  "update.turnOn": "Update",
  "update.changes": "What changed",
  "update.goesOn": "Your bots go on with their work.",
  "update.cuts": "Installing it ends the work your bots have in hand.",
  "update.wentBack":
    "Version {version} didn’t start, so you’re on the version before it.",
  "update.daemonWentBack":
    "The service that runs your bots didn’t start as version {version}, so it runs the version before it.",
  "update.daemonAgain": "The service is starting as the new version again.",
  "update.missed": "garam couldn’t change to version {version}.",
  "update.tryAgain": "Try again",
  "update.later": "Later",
  "update.asksPassword":
    "It also changes files garam installed on the system, so it asks for an administrator’s password once.",
  "update.installing":
    "It installs once you enter the administrator’s password. Your bots keep working.",
  "update.finishing":
    "Finishing what your bots asked of the app. You can go on working.",
  "update.waiting":
    "It changes once what you have open or are sending is done.",
  "update.copying": "Copying your data…",
  "update.changing": "Changing to garam {version}…",
  "update.unsaved.about":
    "If you update now, what you wrote in Cowork that couldn’t be saved is gone.",
  "update.unsaved.go": "Update anyway",
  "update.managed": "This PC’s administrator manages its updates.",
  "update.signed": "Signed on {date}.",
  "update.urgent": "Please don’t wait with this one: {why}",
  "update.turnedOn": "The app opens as this version the next time.",
  "update.preparing": "Downloading and checking it…",
  "update.ready": "garam {version} is ready on this PC.",
  "update.currentSigned": "You have {version}, signed on {date}.",
  "update.undone":
    "No newer version can run on this PC now. One that didn’t start here isn’t offered again.",
  "update.failed": "The update didn’t work: {reason}",
  "update.packageNone": "This version can’t be updated to inside the app.",
  "update.packageSystem":
    "This version also changes garam’s system files, which the app can’t do.",
  "update.packageKey":
    "This PC’s copy of garam’s signing key is too old to check this version.",
  "update.packageRuns":
    "This PC doesn’t let programs run from your home folder, so the app can’t update itself.",
  "update.packageStart": "This version was tried on this PC and didn’t start.",

  "signIn.continueTitle": "Continue in your browser",
  "signIn.inBrowser":
    "garam opened its sign-in page in your browser. Sign in there, and this window carries on by itself.",
  "signIn.waiting": "Waiting for the browser…",
  "signIn.openAgain": "Open the page again",
  "signIn.copyAddress": "Copy address",
  "signIn.addressCopied": "Address copied",
  "signIn.cancel": "Cancel",
  "signIn.title": "Sign in to garam",
  "signIn.ended": "Your sign-in ended. Sign in again.",
  "signIn.why":
    "Then your organizations show here and you can register your bots with them. Your bots run on this PC and use its CPU and memory while it is on.",
  "signIn.whyNoBots": "Then your organizations show here.",
  "signIn.failed": "Couldn’t sign in: {reason}",
  "signIn.starting": "Starting…",
  "signIn.signIn": "Sign in",
  "signIn.notNow": "Not now",

  "error.worker.files_changed":
    "The work left has changed meanwhile. Look at it again.",
  "error.sign_in.not_started": "No sign-in has been started. Start it again.",
  "error.organization.signed_out": "Sign in to read the organization.",
  "error.secret.name_required":
    "A secret needs a name of at most 200 characters.",
  "error.secret.value_required": "A secret needs a value of at most 16 KiB.",
  "error.secret.oauth_token":
    "A model key takes an API key, not an OAuth token.",
  "error.secret.not_found": "There is no such secret.",
  "error.secret.taken": "Another secret already has this identifier.",
  "error.connector.name_required": "A connector needs a name.",
  "error.connector.server_url":
    "The server address must be an http or https address with a host.",
  "error.connector.insecure": "A token is sent only to an https server.",
  "error.connector.not_found": "There is no such connector.",
  "error.connector.taken": "Another connector already has this identifier.",
  "error.connector.sign_in_again":
    "This connector needs signing in again: its server refused the token, or this PC holds none.",

  "conversation.profile": "Profile",
  "conversation.sendFailed": "Couldn’t send: {reason}",
  "conversation.readFailed": "Couldn’t read the conversation: {reason}",
  "conversation.newBelow": "New reply",
  "chat.startRefused": "The {name} bot couldn’t start.",
  "conversation.empty": "Nothing said yet.",
  "conversation.waiting": "Waiting for {name}…",
  "conversation.attach": "Attach files",
  "conversation.files": "Files to send",
  "conversation.detach": "Leave out {name}",
  "conversation.you": "You",
  "conversation.messageTo": "Message to {name}",
  "conversation.takeSuggestion": "Press Tab to put it in.",
  "conversation.send": "Send",
  "star.favorites": "Favorites",
  "star.starred": "Starred",
  "star.others": "Others",
  "star.star": "Star",
  "star.unstar": "Remove star",
  "markdown.copyCode": "Copy code",

  "error.message.body_invalid":
    "A message needs text, and not more than the daemon takes.",
  "error.message.denied":
    "Not sent: over the message limit or the wake chain’s, or a bot chatting with another bot, which sends it a message instead.",
  "error.message.daemon_unreachable":
    "This PC’s daemon can’t be asked now. Check that the garam bot service is running, then try again.",
  "error.message.stop_unsupported":
    "The garam bot service on this PC is too old to stop work. Update it.",
  "error.message.stop_refused":
    "This account may not stop this bot’s work. Ask the bot’s owner on this PC.",
  "error.message.work_ended": "The work has ended.",
  "error.worker.files_changed":
    "The work left has changed meanwhile. Look at it again.",
  "error.message.gone": "The daemon has no such bot or message.",
  "error.message.refused": "The daemon refuses the message.",
  "error.place.unreachable": "The garam bot service on this PC isn’t running.",
  "error.place.not_admitted": "This account can’t use the garam bot service.",
  "error.place.folders_kept": "Couldn’t remove the bot’s folders. Try again.",
  "error.workspace.kind_unknown": "That is not a kind of workspace.",
  "error.workspace.kind_not_ready": "This PC can’t run that kind of workspace.",
  "error.engine.unknown": "garam supports no such engine.",
  "error.engine.unknown_model": "The engine doesn’t offer that model.",
  "error.permission.action": "There is no such action.",
  "error.permission.limit": "A limit can’t be below zero.",
  "error.server.unsupported":
    "The server does not have this yet. It may need an update.",
  "error.update.refused":
    "What was downloaded is not what garam released, so it was thrown away.",
  "error.update.space":
    "There isn’t enough free space on the disk. Make some room and try again.",
  "error.update.download":
    "The download didn’t finish. It goes on where it stopped the next time.",
  "error.update.launcher":
    "This PC couldn’t get ready to change versions. Try again later.",
  "error.update.password":
    "It wasn’t installed, because no administrator’s password was entered.",
  "error.update.install":
    "The package couldn’t be installed. If something else is being installed, try again once it’s done.",
  "error.update.reopen":
    "garam couldn’t come up again while it changed versions. Close this window and open garam again.",
  "error.update.clock":
    "This PC’s date is before the day the new version was signed. Check the PC’s clock.",
  "error.update.unreadable":
    "Couldn’t read the list of releases from garam.sh. Try again later.",
  "error.secret.no_keyring":
    "This PC has no Secret Service keyring, and a secret is kept only with one.",
  "error.secret.keyring_locked": "The Secret Service keyring is locked.",
  "error.secret.keyring_refused": "The Secret Service keyring refused.",
  "error.secret.unreadable": "The saved value can’t be read. Sign in again.",
  "error.secret.site":
    "A site is a host name or address, or *. and a domain, with :port where it is not 443; at most 64.",
  "error.connector.no_keyring":
    "This PC has no Secret Service keyring, and a connector is kept only with one.",
  "error.connector.keyring_locked": "The Secret Service keyring is locked.",
  "error.connector.keyring_refused": "The Secret Service keyring refused.",
  "error.connector.credential_in_url":
    "The server address holds a user, a password, a query or a fragment. Give a secret as the token instead.",
  "error.automation.schedule":
    "A schedule is every N minutes or hours, daily at a time, or weekly on days at a time.",
  "error.automation.github_done":
    "It is closed, merged or finished already: there is nothing to wait for.",
  "error.automation.text": "An automation needs an instruction.",
  "error.automation.long":
    "The instruction is longer than a message to a bot takes.",
  "error.automation.bot": "An automation is for a bot. Choose one.",
  "error.automation.unknown": "There is no such automation.",
  "error.automation.when":
    "A condition’s scope is the organization or anyone the message server can tell.",
  "error.automation.allow":
    "An allow list names tools and the outputs chat, mail, document and todo, and only an automation from before allows every tool.",
  "error.automation.webhook_id":
    "Only an automation made in the app can start from a request. Make a new one.",
  "error.automation.webhook_bot":
    "A bot in an organization cannot be used. Choose another bot.",
  "error.automation.webhook_developer_mode":
    "No outside request starts a bot while its isolation is off.",
  "error.automation.webhook_unisolated":
    "A bot without isolation cannot be used. Choose another bot.",
  "error.automation.not_webhook":
    "This automation is not started by a request from outside.",
  "error.automation.unserved": "This cannot be used now. Try again later.",
  "error.automation.file":
    "This file holds no automation: it opens with a head between --- lines that names its bot.",
  "error.document.canvas": "This canvas can’t be read as pages of elements.",
  "error.document.unknown_page": "The canvas has no such page.",
  "error.document.title":
    "A document needs a title of at most {max} characters.",
  "error.document.description":
    "A document’s description is at most {max} characters.",
  "error.document.format": "A document’s format is md, html, txt or canvas.",
  "error.document.too_large": "A document’s content is at most {kib} KiB.",
  "error.document.encoding":
    "A document is text in UTF-8, with no control character but a tab or a line break.",
  "error.cowork.locked": "Unlock this PC's keyring to use your Cowork.",
  "error.cowork.key_lost":
    "The keyring no longer holds the key, so your Cowork stays sealed.",
  "error.cowork.key_unreadable":
    "The saved key can’t be read, so your Cowork stays sealed. Sign in to this PC again, then reopen garam.",
  "error.cowork.name":
    "A name is 1 to {max} characters on one line, holds no slash and does not start with a dot.",
  "error.cowork.type":
    "Choose a folder, page, chat room, schedule, to-do, file or canvas.",
  "error.cowork.body": "This type of item keeps no text.",
  "error.cowork.path": "This is not a place in Cowork.",
  "error.cowork.not_drawer": "Only a folder holds other items.",
  "error.cowork.depth": "Folders nest at most {max} deep.",
  "error.cowork.into_itself":
    "A folder cannot move into itself or into what it holds.",
  "error.cowork.field":
    "A folder has at most 30 fields, each with its own name and a kind; a choice field needs its options.",
  "error.cowork.stale": "This page changed since you read it.",
  "error.cowork.schedule":
    "A schedule has a start, an end not before it and at most {max} attendees, each once.",
  "error.cowork.room":
    "A schedule's room is a chat room of this Cowork, outside the trash.",
  "error.cowork.todo":
    "A to-do is planned, in progress, waiting, needs review or done, is due on a day, and is assigned to someone of this space.",
  "error.cowork.accountable":
    "A to-do keeps a participant accountable: a person or a bot.",
  "error.cowork.server_property":
    "Who a task waits on, who asked for it and what it came from change by the task's own steps only.",
  "error.cowork.task_moved": "The task has moved since you read it.",
  "error.held_comment.not_allowed":
    "The comment was made, but “always allow” couldn’t be saved.",
  "error.held_comment.unknown": "This comment is no longer held.",
  "error.held_comment.moved":
    "The conversation, or the text it is on or beside, has changed, so it wasn’t made.",
  "error.held_comment.nobody":
    "The bot, or someone it mentions, is no longer there, so it wasn’t made.",
  "error.held_comment.no_page":
    "The page is gone or in the trash, so the comment wasn’t made.",
  "error.held_comment.unsure":
    "It isn’t known whether this was made. Look in Cowork, then delete it, and have the bot write it again if it wasn’t.",
  "error.held_comment.refused": "Cowork doesn’t take this, so it wasn’t made.",
  "error.held_task.not_allowed":
    "The task was sent, but “always allow” couldn’t be saved.",
  "error.held_task.unknown": "This task is no longer held.",
  "error.held_task.moved":
    "The task or its page has changed since the bot wrote this, so it wasn’t sent.",
  "error.held_task.nobody":
    "The bot, or who it was for, is no longer there, so it wasn’t sent.",
  "error.held_task.no_page":
    "The task’s page is gone or in the trash, so it wasn’t sent.",
  "error.held_task.unsure":
    "It isn’t known whether this was sent. Look in Cowork, then delete it, and have the bot write it again if it wasn’t.",
  "error.held_task.over_limit":
    "The text or the links are more than a task takes now, so it wasn’t sent. It is still here.",
  "error.held_task.refused": "Cowork doesn’t take this, so it wasn’t sent.",
  "error.cowork.answered": "This question already has an answer.",
  "error.cowork.question_withdrawn": "This question was taken back.",
  "error.cowork.not_assignee":
    "Only the bot a to-do is assigned to records a run on it.",
  "error.cowork.run": "A run is done or failed, with a short note.",
  "error.cowork.view": "Choose a table, board, calendar or list.",
  "error.cowork.property":
    "A value belongs to one of the folder's fields and holds what that field takes.",
  "error.cowork.query": "Search for 1 to 200 characters.",
  "error.cowork.trashed":
    "A page in the trash is restored before it is changed.",
  "error.cowork.reserved":
    "The trash and the bots' memory are kept by garam. Restore an item from the trash before you change it.",
  "error.cowork.unknown": "There is no such item.",
  "error.cowork.unknown_parent": "There is no folder there.",
  "error.cowork.taken":
    "This folder already holds an item with that name. Choose another name.",
  "error.cowork.not_trashed":
    "Only an item in the trash is restored or deleted for good.",
  "error.cowork.export_format": "A page is exported to Markdown, PDF or HTML.",
  "error.documentask.empty_question": "Write a question for the bot.",
  "error.documentask.not_a_page":
    "Only a page outside the trash and the bots' memory goes to a bot.",
  "error.documentask.registered_bot":
    "A personal page does not go to a bot registered with an organization.",
  "error.documentask.other_organization":
    "This bot is registered with another organization, so this page does not go to it.",
  "error.documentask.registration_not_active":
    "This bot's registration with the organization is not active.",
  "error.documentask.refused":
    "The organization does not allow this bot to be handed this page.",
  "error.documentask.unreachable":
    "The organization's server could not be reached, so nothing was sent.",
  "error.cowork.not_shareable":
    "Only a page, a schedule or a to-do outside the trash and the bots' memory is shared.",
  "error.cowork.copy_version":
    "Someone changed the shared copy of this page meanwhile. It is brought in step again shortly.",
  "error.cowork.not_file": "Only a file item keeps a file.",
  "error.cowork.file_size": "A file is at most {mib} MiB.",
  "error.cowork.no_file": "This file item has no file yet.",
  "error.cowork.files_full": "There is not enough room for this file.",
  "error.cowork.upload_unknown": "That upload is gone. Send the file again.",
  "error.cowork.upload_incomplete": "The file was not sent in full.",
  "error.cowork.upload_part": "What was sent does not fit the file.",
  "error.cowork.not_room": "Only a chat room holds talk and meetings.",
  "error.cowork.room_message": "A message says something, in at most 32 KiB.",
  "error.cowork.room_member":
    "Only the people and bots of this space join its rooms.",
  "error.cowork.room_members": "A room holds at most {max} people and bots.",
  "error.cowork.not_in_room": "That bot is not in this room.",
  "error.cowork.room_cursor": "The room's messages moved on. Read them again.",
  "error.cowork.meeting_live":
    "A meeting is already on in this room. End it before you start another.",
  "error.cowork.meeting_ended": "This meeting has already ended.",
  "error.cowork.unknown_meeting": "There is no such meeting in this room.",
  "error.cowork.comment": "A comment says something, in at most 8 KiB.",
  "error.cowork.unknown_comment": "There is no such comment on this page.",
  "error.cowork.comment_author": "Only its writer can change a comment.",
  "error.cowork.thread_resolved":
    "This conversation is resolved. Reopen it first.",
  "error.cowork.thread":
    "Only the first comment of a conversation resolves it.",
  "error.cowork.threads": "This page holds as many comments as it can.",
  "error.cowork.place": "A comment's place is some words of the page.",
  "error.cowork.place_gone":
    "The page no longer holds those words there. Read it again.",
  "error.cowork.place_repeated":
    "Those words appear more than once. Say which you mean.",
  "error.cowork.copy_comments":
    "Something new was said on the shared page. Try again.",
  "error.cowork.comments_not_home":
    "No one else can read the page now, but its comments could not all be saved to this PC. Try again.",
  "error.cowork.comments_damaged": "This page’s comments file does not open.",
  "error.cowork.comments_readable": "The comments file opens, so it stays.",
  "error.cowork.share_kept":
    "The shared copy is there. End the sharing instead.",
  "error.cowork.copy_missing":
    "This account has no shared copy of the page. Sign in with the account that shared it.",
  "error.cowork.other_account":
    "Another account shared this page. Sign in as {account}.",
  "error.document.author":
    "Only a participant of this PC can write a document. Sign in as one, then try again.",
  "error.document.unknown": "There is no such document.",
  "error.document.suggest_only":
    "You may only suggest changes to this document. Suggest the change or write a draft copy.",
  "error.document.conflict":
    "The document changed where you wrote since the version you started from. Read the latest version and write it again over that.",
  "error.document.no_change": "This changes nothing.",
  "error.document.owner_only": "Only the owner does this.",
  "error.document.unknown_folder": "There is no such folder.",
  "error.document.folder_name":
    "A folder needs a name of at most {max} characters.",
  "error.document.folder_not_empty":
    "A folder is removed once it holds no document and no folder.",
  "error.document.folder_loop": "A folder cannot be inside itself.",
  "error.document.level": "Choose Edit or Suggest as the level.",
  "error.document.unknown_version": "The document has no such version.",
  "error.document.first_version":
    "The first version created the document. Remove the document instead.",
  "error.document.unknown_suggestion": "There is no such suggestion.",
  "error.document.unknown_copy": "There is no such draft copy.",
  "error.document.decided":
    "This suggestion or draft copy is no longer open. Reload the document to see what became of it.",
  "error.document.not_author":
    "Only the author of this draft copy can change it.",
  "error.document.old":
    "The text to replace must appear exactly once in the document.",
  "error.document.note": "A note is text of at most {max} characters.",
  "error.document.unknown_session":
    "Your editing session has ended. Open the document again to keep editing.",
  "error.document.resync":
    "Your last edit was not accepted. The document reopens, so check your changes.",
  "error.document.image":
    "An image of a canvas is a png, jpeg, gif or webp of at most {mib} MiB.",
  "error.document.stale":
    "The document changed in another process. Read it again.",
  "error.organization.rights_left":
    "The teams are set, but the bot could still be given rights of a team the seat left. Try again.",
  "error.organization.registration_none":
    "The organization keeps no such registration.",
  "error.organization.skill_changed":
    "This skill changed since you read it. Look again.",
  "error.organization.skill_too_many":
    "No more skills can be switched on. Switch one off first.",
  "error.organization.skill_exists": "The organization already has this skill.",
  "error.organization.skill_page_exists":
    "Its page is still there, so the skill is not deleted.",
  "error.organization.skill_text":
    "This page cannot be applied. It is empty or too long, or its title is missing or too long.",
  "error.organization.skill_line":
    "Line {line} holds a character that cannot be seen or turns the text around.",
  "error.organization.unanswered":
    "garam did not answer, so this may have been done. Look before you try again.",
  "error.organization.other_account":
    "Another account is signed in now. Open this screen again.",
  "error.organization.unknown": "This PC does not list that organization.",
  "error.organization.bot":
    "Only this PC’s bots can be registered with an organization.",
  "error.product.name":
    "A product or a process needs a name of at most {max} characters.",
  "error.product.title": "An item needs a title of at most {max} characters.",
  "error.product.too_large": "An item’s content is at most {kib} KiB.",
  "error.product.encoding":
    "A product is text in UTF-8, with no control character but a tab or a line break.",
  "error.product.manager":
    "A product needs a manager: a participant or a group.",
  "error.product.owner": "A process needs an owner: a participant or a group.",
  "error.product.actor":
    "Only a participant can change a product, not a group. Sign in as a participant, then try again.",
  "error.product.not_allowed":
    "Only the owner, the product’s manager or the process’s owner may change it.",
  "error.product.next":
    "A process’s next processes are other processes of its product.",
  "error.product.not_next":
    "An item is handed on to one or more of its process’s next processes.",
  "error.product.not_final":
    "An item is finished only at a final process. Hand it on instead.",
  "error.product.done": "The item is done and is not changed again.",
  "error.product.waiting": "The item waits until its sub-items are done.",
  "error.product.moved": "The item moved meanwhile. Read it again.",
  "error.product.in_use":
    "A process is removed only while it holds no item and no process names it next.",
  "error.product.state": "An item’s state is open, waiting or done.",
  "error.product.promotion":
    "A promotion has a title of at most {title} characters, a short intro of at most {intro} characters and an introduction of at most {kib} KiB.",
  "error.product.image":
    "A cover image is a PNG, JPEG, WebP or GIF as a data: URL of at most {kib} KiB.",
  "error.product.not_publishable":
    "A product is published with a promotion title, a short intro and at least one process.",
  "error.product.published":
    "Unpublish the product before removing its last process.",
  "error.product.no_organization":
    "Choose an organization to make a product in.",
  "error.product.unknown_product": "There is no such product.",
  "error.product.unknown_process": "There is no such process.",
  "error.product.unknown_item": "There is no such item.",
  "error.document.canvas_line":
    "Line {line} of this canvas is not a page or an element that can be kept.",
  "error.session.try_later": "Too many requests. Try again in {minutes} min.",
  "error.session.proof_refused":
    "garam.sh refused this PC's sign-in. Check that the PC's clock is right and that the app is the latest version, then try again.",
  "error.document.image_id":
    "An image’s id is 1 to 64 letters, digits, - or _.",
  "error.document.image_mime": "An image is a png, jpeg, gif or webp.",
  "error.document.image_size": "An image is not empty and at most {mib} MiB.",
  "error.document.image_mismatch":
    "The image’s bytes are not the type it says. Choose the file again.",
  "error.document.image_not_canvas": "Only a canvas holds images.",
  "error.card.answered": "This was already answered.",
  "error.card.withdrawn": "The bot withdrew this.",
  "error.card.changed": "The question changed. Check it again.",
  "error.card.unknown": "This question is no longer there.",
  "error.card.answer": "That answer can’t be given here.",
} as const;
