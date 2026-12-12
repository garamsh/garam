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
} as const;
