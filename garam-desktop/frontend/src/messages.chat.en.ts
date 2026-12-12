// The words of Chat, its dialogs and what waits for the owner, in
// English. Merged into `en` in messages.en.ts.
export const chatEn = {
  "chat.list": "Chat list",
  "chat.new": "New",
  "chat.find": "Find a bot",
  "chat.noMatch": "No bot matches",
  "chat.bots": "Bots",
  "chat.chats": "Chats",
  "chat.working": "Working",
  "chat.newTopic": "New topic",
  "chat.newBot": "New bot",
  "chat.tryAgain": "Try again",
  "chat.missing": "{name} is no longer here. Choose another bot from the list.",
  "chat.topicFailed": "Couldn’t start a topic with {bot}: {reason}",
  "chat.whereFailed": "Couldn’t read where the bots run: {reason}",
  "chat.enginesFailed": "Couldn’t read which engines there are: {reason}",
  "chat.workingFailed": "Couldn’t read which bots are working: {reason}",
  "chat.topicsFailed": "Couldn’t read the topics: {reason}",
  "chat.topicUnread": "Couldn’t read this topic: {reason}",
  "chat.hereFailed": "Couldn’t read who is here: {reason}",

  "transcript.title": "Conversation",
  "transcript.said": "{name} said",
  "transcript.failed": "{name} couldn’t answer this.",

  "waiting.title": "Waiting for you",
  "waiting.readFailed": "Couldn’t read what waits for you: {reason}",
  "waiting.requestFrom": "Grant request from {name}",
  "waiting.useConnector": "{name} asks to use the connector {connector}",
  "waiting.asksFor": "{name} asks for {action} on {resource}",
  "waiting.refuse": "Refuse",
  "waiting.grant": "Grant",
  "waiting.refuseFailed": "Couldn’t refuse the request: {reason}",
  "waiting.grantFailed": "Couldn’t grant the request: {reason}",

  "ask.busy": "It is in the middle of a task right now.",
  "ask.idle": "It reports no task right now.",
  "ask.doing": "Doing now · {age}",
  "ask.cancel": "Cancel",

  "age.minutes": "{count} min",
  "age.hours": "{count} h",
  "age.days": "{count} d",

  "restart.title": "Restart {name}?",
  "restart.action": "Restart {name}",
  "restart.working": "Restarting…",
  "restart.cutsOff":
    "Restarting cuts this task off. It starts over, and work not yet saved or posted is lost.",
  "restart.idle": "It stops, then starts again after a few seconds.",

  "pause.title": "Pause {name}?",
  "pause.now": "Pause now",
  "pause.afterTask": "Pause after this task",
  "pause.when": "When to pause",
  "pause.afterLabel": "After this task",
  "pause.afterDetail": "Finishes the task, then takes no new work.",
  "pause.nowLabel": "Now",
  "pause.nowDetail": "Stops mid-task. Work not yet saved or posted is lost.",
  "pause.tooOld":
    "Nothing was paused: the garam bot service on this PC is too old to pause after a task. You can pause now instead.",
  "pause.note":
    "Messages sent to {name} while paused wait in its inbox. You can start it again any time.",
  "pause.willPause": "{name} will pause after this task",
  "pause.isPaused": "{name} is paused",
} as const;
