import { prefixed } from "./prefixed";
import { coworkWordsEn } from "./cowork/messages.coworkUi.en";
import { canvasEn } from "./cowork/messages.canvas.en";
import { coworkEn } from "./cowork/messages.cowork.en";
import { inboxEn } from "./inbox/messages.inbox.en";
import { emailEn } from "./inbox/messages.email.en";
import { tasksEn } from "./tasks/messages.tasks.en";
import { arrivalsEn } from "./inbox/messages.arrivals.en";
import { enginesEn } from "./engines/messages.engines.en";
import { linuxEn } from "./linux/messages.linux.en";
import { settingsEn } from "./settings/messages.settings.en";
import { botsEn } from "./bots/messages.bots.en";
import { chatEn } from "./chat/messages.chat.en";
import { farEn } from "./far/messages.far.en";
import { seatsEn } from "./teams/messages.seats.en";
import { orgEn } from "./orgs/messages.org.en";
import { frameEn } from "./frame/messages.frame.en";
import { shellEn } from "./menu/messages.shell.en";
import { storeEn } from "./store/messages.store.en";
import { taskWordsEn } from "./cowork/messages.tasks.en";
import { commentWordsEn } from "./cowork/messages.comments.en";

// The app's words in English, the language every other is written from.
// A key is where the word is used; {name} is filled in by the caller.
export const en = {
  "menu.chat": "Chat",
  "menu.products": "Products",
  "menu.mybots": "My bots",
  "menu.documents": "My documents",
  "menu.skills": "Skills",
  "menu.teams": "Teams",
  "menu.tasks": "Tasks",
  "team.reading": "Reading the teams…",
  "menu.bots": "Bots",
  "chat.myBot": "My bot",
  "chat.moreTeams": "+{count}",
  "menu.people": "People",
  "menu.inbox": "Inbox",
  "menu.store": "Store",

  "shell.mine": "My space",
  "shell.organization": "Organization",
  "shell.you": "You",
  "shell.joinOrg": "Join or create an organization",
  "shell.newOrg": "New organization",
  "shell.back": "Back",
  "shell.resizeMenu": "Menu width",
  "shell.settings": "Settings",
  "shell.console": "Garam Console",
  "shell.menu": "Menu",
  "shell.switchOrg": "{name}, switch organization",
  "shell.search": "Search",
  "commands.title": "Commands",
  "commands.viewAs": "View: {view}",
  "commands.findInCowork": "Find, go, create…",
  "commands.find": "Find a page, bot, person or setting",
  "commands.found": "Found",
  "commands.none": "Nothing found",
  "commands.pages": "Pages",
  "commands.bots": "Bots",
  "commands.people": "People",
  "commands.settings": "Settings",
  "commands.goTo": "Go to",

  "account.signIn": "Sign in",
  "account.account": "Account",
  "account.noOrganization": "No organization",
  "account.signOut": "Sign out",

  "aiAccounts.forbidden": "Only this PC's owner can sign accounts in.",
  "aiAccounts.signIn": "Sign in",
  "aiAccounts.signInAgain": "Sign in again",
  "aiAccounts.code": "Paste the code",
  "aiAccounts.console": "Sign in with a Claude Console account",
  "aiAccounts.consoleBilled": "You pay for what you use",
  "aiAccounts.consoleName": "Console",
  "aiAccounts.consoleOlder":
    "Update garam-bot on this PC to sign in with a Console account.",
  "aiAccounts.subscription": "Sign in with a Claude subscription",
  "aiAccounts.openAgain": "Open the browser again",
  "aiAccounts.useCode": "Use a code instead",
  "aiAccounts.codeNotSent": "The code did not get through. Send it again.",
  "aiAccounts.wrongCode": "That code did not work",
  "aiAccounts.signInFailed": "Could not sign in",
  "aiAccounts.signInUnsupported": "This sign-in cannot be used now",
  "aiAccounts.needed": "{engine} needs a sign-in",
  "help.menu": "Help",
  "help.get": "Get help",
  "help.keywords": "help contact",
  "aiAccounts.old": "Claude Code needs an update",
  "aiAccounts.oldHow":
    "Run claude update in a terminal, and the bot goes on with its answer.",
  "aiAccounts.settingsNeeded": "sign-in needed",
  "aiAccounts.add": "Add an account",
  "aiAccounts.ofPc": "This PC's login",
  "aiAccounts.risk":
    "Bots can read this login. Use an API key if you would rather they did not.",
  "aiAccounts.apiKey": "API key",
  "aiAccounts.inUse": "In use",
  "aiAccounts.use": "Switch",
  "aiAccounts.cloudLeave": "Stop using",
  "aiAccounts.cloudGone":
    "Claude Code’s settings do not name this cloud or cannot be read, so the bots wait.",
  "aiAccounts.cloudNext":
    "Claude Code’s settings now name {next}. The bots wait until you switch to it.",
  "aiAccounts.cloudEveryModel":
    "Bots can use every model this cloud account can, not only those the settings name.",
  "aiAccounts.cloudSignIn":
    "You are signed out of this cloud, so no bot can work on it.",
  "aiAccounts.cloudSignInSelf":
    "You are signed out of this cloud. Sign in to it with its own tool, in a terminal.",
  "aiAccounts.cloudUnusable.sign_in":
    "Cannot be used: {setting} signs in in a way the app does not.",
  "aiAccounts.cloudUnusable.address":
    "Cannot be used: {setting} sends requests to another address.",
  "aiAccounts.cloudUnusable.several":
    "Cannot be used: {setting} names another cloud or setup beside this one.",
  "aiAccounts.cloudUnusable.region":
    "Cannot be used: {setting} names no region the app can use.",
  "aiAccounts.cloudUnusable.project":
    "Cannot be used: {setting} names no project the app can use.",
  "aiAccounts.cloudUnusable.region_unsupported":
    "Cannot be used: the region {setting} names is not supported.",
  "aiAccounts.cloudUnusable.credentials":
    "Cannot be used: {setting} names credentials the app does not use.",
  "aiAccounts.cloudUnusable.model":
    "Cannot be used: the settings name no model.",
  "aiAccounts.ofBot": "AI account",
  "aiAccounts.kept": "This bot stays on this account",
  "aiAccounts.keptSeveral": "This bot stays on the accounts set for it",
  "aiAccounts.keptGone": "The account set for this bot was removed",
  "aiAccounts.follow": "Follow the account in use",
  "aiAccounts.following": "Changing",
  "aiAccounts.more": "More for {account}",
  "aiAccounts.move": "Move {account}",
  "aiAccounts.up": "Move up",
  "aiAccounts.down": "Move down",
  "aiAccounts.remove": "Disconnect",
  "aiAccounts.removeTitle": "Disconnect {account}?",
  "aiAccounts.removeWarning": "This account's login is deleted from this PC.",
  "aiAccounts.cancel": "Cancel",
  "aiAccounts.autoRegistered":
    "Also applies to bots registered to organization seats.",
  "aiAccounts.cloudRegistered":
    "Switching also moves bots registered to organization seats to this cloud.",
  "aiAccounts.auto": "Move to the next account at a usage limit",
  "aiAccounts.autoAsk":
    "When on, work goes on with the next account at a limit.",
  "aiAccounts.openaiTerms": "OpenAI's terms forbid circumventing usage limits.",
  "aiAccounts.turnOn": "Turn on",
  "aiAccounts.fiveHour": "5 hours",
  "aiAccounts.week": "Week",
  "aiAccounts.month": "Month",
  "aiAccounts.resets": "Back at {time}",
  "aiAccounts.asOf": "As of {time}",
  "aiAccounts.limited": "Limit reached",
  "aiAccounts.command": "Sign in with “{command}” in a terminal on this PC.",
  "aiAccounts.loadFailed": "Could not load the accounts",
  "aiAccounts.changeFailed": "Could not change it. Try again.",
  "aiAccounts.retry": "Try again",
  "aiAccounts.openRecords": "Open the records that could not be moved",
  "aiAccounts.openRecordsFailed": "Could not open the folder.",
  "transcript.notBegun": "Not started. Write it anew on this PC",
  "transcript.noSandbox":
    "Stopped, since it runs without isolation. Write it anew on this PC",
  "transcript.byAutomation": "Started by an automation: {task}",
  "transcript.automationOnLogin":
    "Stopped: the bot runs on a login now, and an automation needs an API key",
  "transcript.woke": "Started on seeing {what} from {names}",
  "transcript.woke.stopped":
    "Not started, as what starts by itself is stopped: {what} from {names}",
  "transcript.woke.unnamed": "Started on seeing {what}",
  "transcript.woke.stopped.unnamed":
    "Not started, as what starts by itself is stopped: {what}",
  "transcript.woke.wait": "Started as its wait ended",
  "transcript.woke.andWait": "{seen}, and as its wait ended",
  "transcript.woke.workers": "Started on word from its workers: {names}",
  "transcript.woke.idle":
    "Its worker {name} was dismissed after seven days with nothing said to it",
  "transcript.woke.meeting": "Started as the meeting {title} began",
  "transcript.woke.switched":
    "Its isolation was switched, so these waits ended with no wake: {waits}",
  "transcript.woke.message": "1 message",
  "transcript.woke.messages": "{count} messages",
  "transcript.woke.task": "1 task change",
  "transcript.woke.tasks": "{count} task changes",
  "transcript.woke.both": "{messages} and {tasks}",
  "transcript.signInLost": "The login was lost, so this stopped",
  "transcript.balanceEmpty":
    "This key has too little credit. Top it up, then send again.",
  "transcript.orgBalanceEmpty":
    "The bot could not answer: the API credit it runs on is used up. Tell your organization’s administrator",
  "transcript.orgKeyRefused":
    "The bot could not answer: the key it runs on was refused. Tell your organization’s administrator",
  "transcript.orgUsageLimit":
    "The bot could not answer: its AI reached a usage limit. Send it again later",
  "transcript.keyRefused": "This key can’t be used.",
  "transcript.changeKey": "Change the key",
  "transcript.keyLimit":
    "The bot could not answer: its key’s limit for the day was used up",
  "transcript.keysUnread": "Waiting: the keys can’t be read yet",
  "transcript.keyNotFound": "Waiting: the saved key can’t be found",
  "transcript.keyNotUsable": "Waiting: this bot can’t use its key now",
  "transcript.noKey": "Waiting: this bot has no key yet",
  "transcript.noModelOrKey":
    "Waiting: this bot runs on a model key alone. Give it a model key, or choose a free model",
  "transcript.engineUnanswered": "The AI is not answering. Checking again",
  "transcript.organizationUnreached":
    "Waiting: this bot works for an organization, and garam.sh can’t be reached",
  "transcript.organizationSignedOut":
    "Waiting: this bot works for an organization. Sign in to garam.sh",
  "transcript.organizationRefused":
    "Not started: the organization doesn’t allow this bot to work now",
  "transcript.organizationStopped":
    "Not started: the organization stopped this work",
  "transcript.restarted": "Started again",
  "transcript.stoppedForMemory": "A command was stopped for memory",
  "transcript.outOfMemory": "Stopped for memory",
  "transcript.forgot":
    "The bot no longer remembers the older part of this chat",
  "transcript.movedTo": "Switched to {account}",
  "transcript.usageLimit": "Usage limit reached. Waiting for it to end",
  "transcript.usageLimitUntil": "Usage limit reached. Goes on: {time}",
  "claude.invalid": "The code is not one line of text. Check it and try again.",
  "newBot.accountLogin":
    "This bot works on this PC’s {engine} account. If you have not signed in yet, sign in under AI accounts in Settings.",
  "newBot.openAccounts": "Open AI accounts",
  "newBot.runsOnKey":
    "{engine} runs on a model key, not on your login. The free models of opencode need no key.",
  "newBot.engineLogin":
    "This bot uses this PC’s own {engine} login, as you use it yourself. If you have not signed in yet, run “{command}” on this PC.",
  "settings.permissions": "Permissions",
  "settings.connectors": "Connectors",

  "look.languageFailed": "Couldn’t change the language: {reason}",

  "notifications.chats": "Chats",
  "notifications.chatsHint": "A bot writes to you or replies.",
  "notifications.faults": "Bot problems",
  "notifications.faultsHint": "A bot stops responding or fails to start.",
  "notifications.readFailed":
    "Couldn’t read the notification settings: {reason}",
  "notifications.changeFailed": "Couldn’t change the notifications: {reason}",
  "advanced.updates": "Updates",
  "advanced.checks": "Check garam.sh for a new version",
  "advanced.checking": "Checking…",
  "advanced.checkFailed": "Couldn’t check for a new version: {reason}",
  "advanced.devBuild":
    "This is a development build, so it asks garam.sh nothing.",
  "advanced.newest": "This is the newest version.",
  "advanced.available": "garam {latest} is available.",
  "advanced.download": "Download from garam.sh",
  "advanced.checkNow": "Check now",
  "advanced.daemon": "garam bot service",
  "advanced.daemonReading": "Reading the garam bot service…",
  "advanced.daemonUnisolated": "Bots without isolation: {names}",
  "advanced.daemonBehind":
    "Still working on the version before: {names}. Once the new version has proved to run, each moves after the task it is on.",
  "advanced.daemonVersion": "Version {version}",
  "advanced.providerReady": "{name}: ready",
  "advanced.providerNotReady": "{name}: not ready ({reason})",
  "advanced.providerNotReadyBare": "{name}: not ready",
  "advanced.daemonDown": "Couldn’t read the service: {reason}",
  "advanced.daemonStart": "Start the service",
  "advanced.daemonStarting": "Starting…",
  "advanced.daemonStartFailed": "Couldn’t start the service: {reason}",
  "advanced.daemonNotAdmitted":
    "{user} can’t use the service. Allow this account from the bots screen.",
  "advanced.daemonOlder":
    "The service is older than this app. Update the garam bot service.",
  "advanced.daemonNewer": "This app is older than the service. Update garam.",
  "advanced.daemonRefresh": "Read again",
  "advanced.botsMemory": "Memory limit of all bots",
  "advanced.botsMemoryDetail":
    "The memory bots use together. A lower limit than what is in use takes hold as the use falls.",
  "advanced.botsMemorySize": "{size} GiB",
  "advanced.botsMemoryDefault": "{size} (default)",
  "advanced.botsMemoryFailed": "The limit was not changed: {reason}",
  "advanced.unlimitedNoRunnerUnit":
    "This PC does not let garam limit bots: their work has no unit of its own.",
  "advanced.unlimitedNotDelegated":
    "This PC does not let garam limit bots: their units are given no control group.",
  "advanced.unlimitedNoMemoryController":
    "This PC does not let garam limit bots: your services have no memory controller.",
  "advanced.unlimitedNotInBotsSlice":
    "All bots together have no limit: their units stand outside garam’s slice.",
  "advanced.unlimitedRefused":
    "Some limits are not set: the system did not take them.",
  "advanced.unlimitedOther": "This PC does not let garam limit bots: {reason}",
  "earlier.title": "Developer mode is gone",
  "earlier.ask": "Which bots should run without isolation?",
  "earlier.alreadyOff":
    "{names} already runs without isolation. Keeping all isolated turns their isolation on.",
  "earlier.reaches":
    "A bot without isolation reaches every file and sign-in on this PC, your other bots' included.",
  "earlier.mayBeOff":
    "Isolation wasn't turned off, and the settings couldn't be taken back. A bot may run without isolation: check the bots' settings and turn isolation on. {reason}",
  "earlier.password": "One password covers the ones you choose.",
  "earlier.act": "Turn off isolation",
  "earlier.keep": "Keep all isolated",
  "earlier.later": "Later",
  "earlier.kept":
    "An earlier version of garam put back on this PC would read the old developer mode setting and open every bot.",
  "earlier.choose": "Choose…",
  "earlier.working": "Changing…",
  "earlier.refused": "No password was given. Nothing changed.",
  "earlier.noPkexec": "This PC has no pkexec, so nothing was changed.",
  "earlier.needsSignIn":
    "{name} needs its own sign-in first. Set it up on the bot’s screen, or leave it out here.",
  "earlier.notAllowed": "{name} can’t run without isolation.",
  "earlier.busy": "{name} is working or has work waiting.",
  "earlier.failed": "It wasn’t changed. {reason}",

  "profile.signIn": "Sign in",
  "profile.disconnectedUnreached":
    "You are signed out here. garam wasn’t reached, so garam still holds this sign-in. End it from the device list on another device or on the web; unused, it ends by itself after 90 days. Sign in to use this PC again.",
  "profile.ways.title": "Sign-in methods",
  "profile.ways.google": "Google",
  "profile.ways.apple": "Apple",
  "profile.ways.email": "Email",
  "profile.ways.emailPassword": "Email and password",
  "profile.ways.username": "Username",
  "profile.ways.other": "Another way",
  "profile.ways.addedOn": "Connected {date}",
  "profile.ways.connect": "Connect",
  "profile.ways.disconnect": "Disconnect",
  "profile.ways.password": "Change password",
  "profile.ways.named": "{action}: {way}, opens in the browser",
  "profile.ways.readFailed": "Couldn’t read how you sign in: {reason}",
  "profile.devices.browser": "Browser",
  "profile.devices.app": "App",
  "profile.devices.usedOn": "Used {date}",
  "profile.devices.signedInOn": "Signed in {date}",
  "profile.devices.askTitle": "Sign out on {name}?",
  "profile.devices.askHere": "You’ll be signed out here.",
  "profile.devices.askHereRemote":
    "This PC’s remote-use keys and device list are deleted too, so your phone has to be connected again.",
  "profile.devices.othersFailed": "Devices not signed out: {count}. {reason}",
  "profile.devices.askElsewhere":
    "It can’t be used again from its next request.",
  "profile.devices.readFailed": "Couldn’t read your devices: {reason}",
  "profile.renameFailed": "Couldn’t change the name: {reason}",

  "here.section": "Leave the organization",
  "here.title": "Danger zone",
  "here.leaveMembership": "Leave {name}",
  "here.leaveMembershipAsk": "Leave {name}?",
  "here.leaveMembershipLoses":
    "You lose access to {name} on every PC and are out of its groups and projects. Someone there has to invite you again. This PC’s bots and documents stay.",
  "here.leaveMembershipConfirm": "Leave",
  "here.leaveMembershipFailed": "Could not leave {name}: {reason}",
  "here.leftNotForgotten":
    "You left {name}, but the list on this PC could not be changed: {reason}. Open the app again.",
  "here.leaveShort": "Leave",
  "here.line": "Leaving ends your access on every PC.",

  "join.createOnGaram": "Create on garam.sh",
  "join.signInFirst": "Sign in to see your organizations.",
  "join.unread":
    "Your organizations could not be read. Check your connection and open the app again.",

  "membership.title": "Your membership",
  "membership.role": "Role",
  "membership.joined": "Added to this PC",
  "membership.owner": "Owner",
  "membership.admin": "Admin",
  "membership.member": "Member",

  "groups.groups": "Groups",
  "groups.title": "Groups on this PC",
  "groups.new": "New group",
  "groups.lead":
    "A group acts through its lead: what it manages or owns is its lead’s to act on.",
  "groups.unreadable": "Couldn’t read the groups: {reason}",
  "groups.none": "No groups yet.",
  "groups.leadOf": "Lead: {name}",
  "groups.membersOf": "Members: {names}",
  "groups.createFailed": "Couldn’t create the group: {reason}",
  "groups.name": "Name",
  "groups.leadLabel": "Lead",
  "groups.chooseLead": "Choose the lead",
  "groups.members": "Members",
  "groups.cancel": "Cancel",
  "groups.creating": "Creating…",
  "groups.create": "Create group",
  "groups.chooseWho": "Choose who",
  "groups.participants": "Participants",
  "groups.leadShort": "A group acts through its lead.",
  "error.app.unanswered": "no answer in time",
  "error.task.assignee_changed":
    "The assignee has changed, so nothing was shared.",
  "error.email.address_reserved":
    "Email services use this name. Choose another.",
  "error.email.address_used":
    "This name has been used already. Choose another.",
  "error.email.domain_state":
    "Email has stopped on this domain. An administrator has to check it again.",
  "error.email.reader": "Someone you added is no longer in the organization.",
  "error.email.registration_ended":
    "The bot is no longer registered with the organization.",
  "error.email.settings_changed":
    "Somebody else changed this. Look again and try once more.",
  "error.skill.changed": "The text changed since you saw it. Read it again.",
  "error.skill.tooMany": "You keep as many skills as can be kept.",
  "error.skill.botFull": "A bot is given as many skills as it can take.",
  "error.skill.botFullReferred":
    "A bot is given as many skills as it can take, counting organization skills turned on on this PC by any account.",
  "error.skill.text":
    "This text can’t be a skill. A skill has a name of up to 100 characters and a text of up to 64 KB, with no hidden characters.",
  "error.skill.textLine": "Line {line} of the text holds a hidden character.",
  "error.skill.listOld": "Read the list again before you add from it.",
  "error.skill.notListed": "This skill is no longer in the list.",
  "error.skill.address":
    "Enter the address of a repository, a folder or a SKILL.md on github.com.",
  "error.skill.githubNotFound": "There is nothing public at that address.",
  "error.skill.githubNoSkill": "There is no SKILL.md at that address.",
  "error.skill.githubWide":
    "The repository is too large to list. Enter the address of a folder in it.",
  "error.skill.githubLimited":
    "GitHub is not taking requests for now. Try again in a few minutes.",
  "error.skill.githubUnreached": "Couldn’t reach GitHub.",
  "error.skill.tooBig": "The file is too large for a skill.",
  "error.skill.fileKind": "Choose a .md or .txt file.",
  "error.skill.fileRead": "Couldn’t read the file.",
  "error.unreached.garam": "Couldn’t reach garam.sh.",
  "error.unreached": "Couldn’t reach the server.",
  "error.cloud.sign_in": "Sign in to the cloud again with its own tool.",
  "error.cloud.no_refresh":
    "Claude Code’s settings name no command that signs in to the cloud.",
  "error.cloud.signing_in": "A sign-in to the cloud is already running.",
  "error.cloud.by_hand": "Sign in to the cloud with its own tool.",
  "error.cloud.unusable": "Claude Code’s settings of the cloud cannot be used.",
  "error.secret.no_cloud":
    "Claude Code’s settings name no cloud the bots can use.",
  "error.secret.no_cloud_key": "Sign in to the cloud with its own tool.",
  "error.internal": "The app hit an internal error. Restart it and try again.",
  ...linuxEn,
  ...enginesEn,
  ...settingsEn,
  ...chatEn,
  ...farEn,
  ...botsEn,
  ...canvasEn,
  ...storeEn,
  ...inboxEn,
  ...emailEn,
  ...tasksEn,
  ...arrivalsEn,
  ...shellEn,
  ...frameEn,
  ...orgEn,
  ...seatsEn,
  ...coworkEn,
  ...prefixed("cowork.ui.", coworkWordsEn),
  ...prefixed("cowork.task.", taskWordsEn),
  ...prefixed("cowork.", commentWordsEn),
  "errand.read.tooMany": "Too many people would read this to allow it.",
} as const;

// A word of the app.
export type Word = keyof typeof en;
