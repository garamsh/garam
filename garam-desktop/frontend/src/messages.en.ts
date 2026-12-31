import { prefixed } from "./prefixed";
import { coworkWordsEn } from "./cowork/messages.coworkUi.en";
import { canvasEn } from "./cowork/messages.canvas.en";
import { coworkEn } from "./cowork/messages.cowork.en";
import { inboxEn } from "./inbox/messages.inbox.en";
import { tasksEn } from "./tasks/messages.tasks.en";
import { settingsEn } from "./settings/messages.settings.en";
import { botsEn } from "./bots/messages.bots.en";
import { chatEn } from "./chat/messages.chat.en";
import { farEn } from "./far/messages.far.en";
import { seatsEn } from "./teams/messages.seats.en";
import { orgEn } from "./orgs/messages.org.en";
import { shellEn } from "./menu/messages.shell.en";
import { storeEn } from "./store/messages.store.en";
import { taskWordsEn } from "./cowork/messages.tasks.en";
import { commentWordsEn } from "./cowork/messages.comments.en";

// The app's words in English, the language every other is written from.
// A key is where the word is used; {name} is filled in by the caller.
export const en = {
  "admin.roleFailed": "Couldn’t read your role: {reason}",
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
    "Claude Code’s settings do not name this resource or cannot be read, so the bots wait.",
  "aiAccounts.cloudComing":
    "Your Claude Code runs on {cloud}. Bots cannot use it yet. They run on an account you sign in to here or an API key.",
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
    "Switching also moves bots registered to organization seats to this resource.",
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
  "transcript.woke.wait": "Started as its wait ended",
  "transcript.woke.andWait": "{seen}, and as its wait ended",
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
  "transcript.keyRefused": "This key can’t be used.",
  "transcript.changeKey": "Change the key",
  "transcript.keyLimit":
    "The bot could not answer: its key’s limit for the day was used up",
  "transcript.keysUnread": "Waiting: the keys can’t be read yet",
  "transcript.keyNotFound": "Waiting: the saved key can’t be found",
  "transcript.keyNotUsable": "Waiting: this bot can’t use its key now",
  "transcript.noKey": "Waiting: this bot has no key yet",
  "transcript.noModelOrKey":
    "Waiting: this bot runs on a model key alone. Choose its model and give it that model’s key",
  "transcript.engineUnanswered": "The AI is not answering. Checking again",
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
  "advanced.newest": "garam {version} is the newest version.",
  "advanced.available": "garam {latest} is available. You have {current}.",
  "advanced.download": "Download from garam.sh",
  "advanced.checkNow": "Check now",
  "advanced.daemon": "garam bot service",
  "advanced.daemonReading": "Reading the garam bot service…",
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
  "advanced.developer": "Developer mode",
  "advanced.developerOn":
    "Developer mode is on: bots’ work runs with no sandbox.",
  "advanced.developerOff":
    "Developer mode is off: bots’ work runs in the sandbox.",
  "advanced.developerUnknown":
    "The service is too old to say whether developer mode is on.",
  "advanced.developerTurnOn": "Turn on developer mode…",
  "advanced.developerTurnOff": "Turn off developer mode…",
  "advanced.developerAskOn": "Turn on developer mode?",
  "advanced.developerAskOff": "Turn off developer mode?",
  "advanced.developerWarnOn":
    "Every bot’s work on this PC will run with no sandbox. Each bot’s harness runs with its permission prompts off and can reach every file and network address of the garam-bot account. Bots registered with an organization do not run while it is on. Use it only to develop garam.",
  "advanced.developerWarnOff":
    "Every bot’s work on this PC will run in the sandbox again.",
  "advanced.developerRestart":
    "The service restarts, which stops the work in progress in the sandbox and starts it again. This PC asks for your password.",
  "advanced.developerConfirmOn": "Turn on",
  "advanced.developerConfirmOff": "Turn off",
  "advanced.developerCancel": "Cancel",
  "advanced.developerWorking": "Changing developer mode…",
  "advanced.developerFailed": "Couldn’t change developer mode: {reason}",
  "advanced.developerStuck":
    "The daemon still runs in developer mode: its settings file in /etc/garam-bot/daemon.env gives the flag.",
  "advanced.developerNotRead":
    "The daemon didn’t answer after the restart. Read again in a moment.",
  "permissions.canUpdate": "Change the organization",
  "permissions.canInvite": "Invite people",
  "permissions.canGroup": "Create groups",
  "permissions.canRule": "Write permission rules",
  "permissions.canCluster": "Register clusters",
  "permissions.canBot": "Create bots",
  "permissions.canAudit": "Read the audit log",
  "computers.failed": "Couldn’t read the computers: {reason}",
  "computers.noClusters":
    "No cluster yet. Register one under Bot clusters in the organization’s Connectors on garam.sh.",
  "computers.registered": "Registered {date}",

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
  "members.owner": "Owner",
  "members.admin": "Admin",
  "members.member": "Member",
  "members.roleTitle": "Change the role of {name}",
  "members.roleAsk":
    "Make {name} {role}? What they may do in the organization changes at once.",
  "members.roleConfirm": "Change role",
  "members.noName": "No name on record",
  "members.remove": "Remove {name}",
  "members.removeAsk":
    "Remove {name} from the organization? They lose their place in every team and project here at once. Their other organizations stay as they are.",
  "members.removeConfirm": "Remove member",
  "members.transfer": "Hand over ownership to {name}",
  "members.transferAsk":
    "Hand your ownership to {name}? They become an owner and you take the role they hold now. Other owners stay as they are.",
  "members.transferConfirm": "Hand over ownership",
  "members.team": "Team",
  "members.addToTeam": "Add to a team…",
  "members.addTitle": "Add {name} to a team",
  "members.add": "Add",
  "members.cancel": "Cancel",
  "members.readFailed": "Couldn’t read the members: {reason}",
  "members.changeFailed": "Couldn’t change the members: {reason}",
  "error.app.unanswered": "no answer in time",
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
  "error.internal": "The app hit an internal error. Restart it and try again.",
  ...settingsEn,
  ...chatEn,
  ...farEn,
  ...botsEn,
  ...canvasEn,
  ...storeEn,
  ...inboxEn,
  ...tasksEn,
  ...shellEn,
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
