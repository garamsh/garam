// The words of the bots' list and the tabs of a bot that do not need
// its state, in English. Merged into `en` in messages.en.ts.
export const botsEn = {
  "botList.none": "No bots on this PC yet",
  "bot.back": "Back",

  "state.working": "Working",
  "state.ready": "Ready",
  "state.starting": "Starting",
  "state.notReady": "Not ready",
  "state.pausing": "Pausing",
  "state.paused": "Paused",
  "state.notRunning": "Not running",
  "state.unreported": "Unknown",
  "state.unresponsive": "Not responding",
  "state.failed": "Failed to start",

  "usage.title": "Bot usage",
  "usage.used": "Bot hours used",
  "usage.hours": "{used} of {limit} hours this month",
  "usage.usedUp":
    "The limit is used up; the bots stay stopped until next month.",
  "usage.close": "Close to the limit.",
  "usage.notices": "Notices",
  "usage.warning": "Warning",
  "usage.limit": "Limit reached",
  "usage.stopped": "Bots stopped",
  "usage.readFailed": "Couldn’t read the bot usage: {reason}",

  "botConnectors.title": "Connectors",
  "botConnectors.none": "No connectors yet.",
  "botConnectors.give": "Give",
  "botConnectors.takeBack": "Take back",
  "botConnectors.giveNamed": "Give {name}",
  "botConnectors.takeBackNamed": "Take back {name}",
  "botConnectors.giveFailed": "Couldn’t give it: {reason}",
  "botConnectors.takeBackFailed": "Couldn’t take it back: {reason}",
  "botConnectors.readFailed": "Couldn’t read the connectors: {reason}",

  "botInbox.title": "{name}’s inbox",
  "botInbox.mailTo": "Mail to {name}",
  "botInbox.mail": "Mail",
  "botInbox.none": "No mail yet.",
  "botInbox.readFailed": "Couldn’t read the inbox: {reason}",

  "instructions.title": "Instructions",
  "instructions.onThisPc": "These are the instructions on this PC.",
  "instructions.pausing":
    "The bot is pausing, so it can’t be changed now. Start it again first, or wait until it has paused.",
  "instructions.waits":
    "Saving waits for the bot’s current task, then restarts the bot.",
  "instructions.save": "Save",
  "instructions.saving": "Saving…",
  "instructions.readFailed": "Couldn’t read the instructions: {reason}",
  "instructions.saveFailed": "Couldn’t save the instructions: {reason}",

  "botLook.title": "Look",
  "botLook.change": "Change look",
  "botLook.save": "Save look",
  "botLook.saving": "Saving…",
  "botLook.cancel": "Cancel",
  "botLook.saveFailed": "Couldn’t save the look: {reason}",

  "botConversations.title": "{name} with other bots",
  "botConversations.list": "Conversations",
  "botConversations.none": "{name} hasn’t chatted with another bot yet.",
  "botConversations.between": "{name} and {other}",
  "botConversations.only": "Only {name} and {other} write here.",
  "botConversations.readFailed": "Couldn’t read the conversations: {reason}",
  "botConversations.readOneFailed": "Couldn’t read the conversation: {reason}",

  "newBot.workerModel": "Model for its tasks",
  "newBot.workerModelSame": "Same as its model",
} as const;
