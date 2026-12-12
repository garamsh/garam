// The words of the window around the screens (the places, the sign-in,
// the connect dialog, the notices) and of the errors the core returns by
// code, in English. Merged into `en` in messages.en.ts.
export const shellEn = {
  "shell.readSignInFailed": "Couldn’t read your sign-in: {reason}",
  "shell.readPersonFailed": "Couldn’t read who is signed in: {reason}",
  "shell.signOutFailed": "Couldn’t sign out: {reason}",
  "shell.undoFailed": "Couldn’t undo: {reason}",
  "shell.checkFailedTitle": "Couldn’t check the bots on this PC",
  "shell.checkFailedNow": "Couldn’t check just now: {reason}",
  "shell.checking": "Checking…",
  "shell.tryAgain": "Try again",
  "shell.checkingBots": "Checking the bots on this PC",
  "shell.emptyConnected": "This PC is connected. Put a bot on it from garam.",
  "shell.emptyNotConnected":
    "Connect this PC to garam, then put a bot on it from garam",
  "shell.connectPc": "Connect this PC",
  "shell.alreadyConnected":
    "Already connected this PC? Don’t connect it again; put a bot on it from garam.",

  "toast.undo": "Undo",

  "update.available": "garam {latest} is available.",
  "update.verify":
    "Before installing, check the package against the key fingerprint shown on the download page: run gpg --show-keys on its signing-key.asc and compare the fingerprint, then gpg --verify on the package’s signature.",
  "update.download": "Download",
  "update.later": "Later",

  "signIn.approveTitle": "Approve the sign-in in your browser",
  "signIn.checkCode": "Check that the page shows this code.",
  "signIn.waiting": "Waiting for your approval…",
  "signIn.openAgain": "Open the page again",
  "signIn.cancel": "Cancel",
  "signIn.title": "Sign in to garam",
  "signIn.why":
    "Then you can connect this PC and put bots on it. They run here and use its CPU and memory while it is on.",
  "signIn.failed": "Couldn’t sign in: {reason}",
  "signIn.starting": "Starting…",
  "signIn.signIn": "Sign in",
  "signIn.notNow": "Not now",

  "connect.settingUp": "Setting up {place} on this PC…",
  "connect.creating": "Creating {name} in garam…",
  "connect.thisPc": "this PC",
  "connect.noOrgTitle": "You’re not in an organization yet",
  "connect.noOrgBody":
    "A PC is connected to an organization, and you aren’t in one yet. Create one in garam, or ask someone to invite you, then try again.",
  "connect.notAllowedTitle": "You can’t connect a PC",
  "connect.notAllowedBody":
    "None of your organizations lets you run bots on your own PC. Ask an owner of one to allow it, then try again.",
  "connect.title": "Connect this PC",
  "connect.about":
    "Bots you put here run on this PC and use its CPU and memory while it is on.",
  "connect.orgsFailed": "Couldn’t read your organizations: {reason}",
  "connect.organization": "Organization",
  "connect.loading": "Loading…",
  "connect.name": "Name of this PC",
  "connect.namePlaceholder": "This PC’s host name",
  "connect.failed": "Couldn’t connect this PC. Try again.",
  "connect.details": "Details",
  "connect.cancel": "Cancel",
  "connect.close": "Close",
  "connect.tryAgain": "Try again",
  "connect.connect": "Connect",
  "connect.connecting": "Connecting this PC",
  "connect.checkFailed": "Couldn’t check just now: {reason}",
  "connect.connectedTitle": "This PC is connected",
  "connect.connectedBody": "Put a bot on {place} from garam.",
  "connect.failedTitle": "Couldn’t connect this PC",
  "connect.failedBody":
    "Check the garam bot service on this PC, then try again.",
  "connect.expiredTitle": "The request ran out of time",
  "connect.expiredBody":
    "Nothing on this PC picked it up. Check that the garam bot service is running, then try again.",
  "connect.unknownTitle": "Still connecting",
  "connect.unknownBody":
    "The garam bot service reports a step this app does not know. Updating garam may show it.",
  "connect.openGaram": "Open garam",

  "error.sign_in.not_started": "No sign-in has been started. Start it again.",
  "error.organization.signed_out": "Sign in to read the organization.",
  "error.secret.name_required":
    "A secret needs a name of at most 200 characters.",
  "error.secret.value_required": "A secret needs a value of at most 16 KiB.",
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

  "conversation.topicTitle": "Topic title",
  "conversation.idle": "Idle",
  "conversation.botSettings": "Bot settings",
  "conversation.more": "More",
  "conversation.withBots": "With bots",
  "conversation.inbox": "Inbox",
  "conversation.renameTopic": "Rename topic",
  "conversation.closeTopic": "Close topic",
  "conversation.you": "You",
  "conversation.mailSent": "Mail sent",
  "conversation.mailTo": "Mail to {name}",
  "conversation.messageTo": "Message to {name}",
  "conversation.sendAs": "Send as",
  "conversation.asChat": "Chat",
  "conversation.asMail": "Mail",
  "conversation.send": "Send",
  "star.star": "Star",
  "markdown.copyCode": "Copy code",

  "error.message.body_invalid":
    "A message needs text, and not more than the daemon takes.",
  "error.message.thread_not_found":
    "There is no such conversation with this bot.",
  "error.message.thread_closed": "This conversation is closed.",
  "error.message.thread_title": "A conversation’s title is 1 to 80 characters.",
  "error.message.thread_default":
    "The default conversation can’t be renamed or closed.",
  "error.message.denied":
    "Not sent: over the mail limit or the wake chain’s, or bots may not message each other.",
  "error.message.daemon_unreachable":
    "This PC’s daemon can’t be asked now. Check that the garam bot service is running, then try again.",
  "error.message.gone": "The daemon has no such bot or message.",
  "error.message.refused": "The daemon refuses the message.",
  "error.workspace.kind_unknown": "That is not a kind of workspace.",
  "error.workspace.kind_not_ready": "This PC can’t run that kind of workspace.",
  "error.engine.unknown": "garam supports no such engine.",
  "error.engine.unknown_model": "The engine doesn’t offer that model.",
  "error.permission.action": "There is no such action.",
  "error.permission.limit": "A limit can’t be below zero.",
  "error.update.unreadable":
    "Couldn’t read the list of releases from garam.sh. Try again later.",
  "error.secret.no_keyring":
    "This PC has no Secret Service keyring, and a secret is kept only with one.",
  "error.secret.keyring_locked": "The Secret Service keyring is locked.",
  "error.secret.keyring_refused": "The Secret Service keyring refused.",
  "error.secret.site":
    "A site is a host name or address, or *. and a domain, with :port where it is not 443; at most 64.",
  "error.connector.no_keyring":
    "This PC has no Secret Service keyring, and a connector is kept only with one.",
  "error.connector.keyring_locked": "The Secret Service keyring is locked.",
  "error.connector.keyring_refused": "The Secret Service keyring refused.",
  "error.connector.credential_in_url":
    "The server address holds a user, a password, a query or a fragment. Give a secret as the token instead.",
} as const;
