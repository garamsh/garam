import { Call } from "@wailsio/runtime";

// A person or a bot. The kind is on the wire for administration
// screens, and the chat reads it only to know who answers.
export interface Participant {
  id: string;
  kind: "person" | "bot";
  name: string;
  role: string;
  soul: string;
}

// What a person gives to create a bot.
export interface NewBot {
  name: string;
  role: string;
  soul: string;
  // Empty is the standard size.
  size: string;
  sessionFiles: boolean;
}

// One message of a conversation. The task says how far the answer to it
// has come, and is empty for a message that asks for none.
export interface Entry {
  id: string;
  sender: string;
  recipient: string;
  body: string;
  repliedTo: string;
  sentAt: string;
  task: "" | "pending" | "given" | "done" | "failed";
}

// One message as the hub keeps it.
export interface Sent {
  id: string;
  sender: string;
  recipient: string;
  body: string;
  sentAt: string;
}

// The chat a participant has with another: who that is, and the last
// message either sent.
export interface Conversation {
  with: string;
  last: Sent;
}

// One mail of an inbox, read being whether its recipient has read it.
export interface Mail extends Sent {
  read: boolean;
}

// What a bot asks the owner to grant it: the action on the resource.
export interface GrantRequest {
  id: string;
  principal: string;
  action: string;
  resource: string;
}

// Whether bots may message each other, and the limits on a sender's mail
// and on a wake chain.
export interface Settings {
  botToBot: boolean;
  mailsPerHour: number;
  wakeDepth: number;
  wakes: number;
}

// When an automation is due: every interval minutes or hours, daily at
// at, or weekly on days at at. at is "HH:MM" in the computer's local
// time, and a day is 0 for Sunday to 6 for Saturday.
export interface Schedule {
  every: "minutes" | "hours" | "daily" | "weekly";
  interval: number;
  at: string;
  days: number[] | null;
}

// What the owner says of an automation: the text the hub chats to the
// bot on the schedule, as the owner, while on.
export interface AutomationDraft {
  bot: string;
  schedule: Schedule;
  text: string;
  on: boolean;
}

// An automation as the hub keeps it, with when it last fired and when
// it fires next, null for never and for one turned off.
export interface Automation extends AutomationDraft {
  id: string;
  lastFiredAt: string | null;
  nextAt: string | null;
}

// The owner's participant id, as the core fixes it.
export const OWNER = "owner";

const PARTICIPANTS =
  "github.com/garamsh/garam/garam-desktop/internal/app.ParticipantService";
const MESSAGES =
  "github.com/garamsh/garam/garam-desktop/internal/app.MessageService";
const SETTINGS =
  "github.com/garamsh/garam/garam-desktop/internal/app.SettingsService";
const AUTOMATIONS =
  "github.com/garamsh/garam/garam-desktop/internal/app.AutomationService";

// What the page asks of the hub.
export const hubCore = {
  participants: async () =>
    ((await Call.ByName(`${PARTICIPANTS}.Participants`)) ??
      []) as Participant[],
  createBot: async (bot: NewBot) =>
    (await Call.ByName(`${PARTICIPANTS}.CreateBot`, bot)) as Participant,
  conversation: async (bot: string) =>
    ((await Call.ByName(`${MESSAGES}.Conversation`, bot)) ?? []) as Entry[],
  // The chat between two participants, which the owner only reads.
  conversationBetween: async (a: string, b: string) =>
    ((await Call.ByName(`${MESSAGES}.ConversationBetween`, a, b)) ??
      []) as Entry[],
  // Every chat the participant takes part in, the latest first.
  conversations: async (participant: string) =>
    ((await Call.ByName(`${MESSAGES}.Conversations`, participant)) ??
      []) as Conversation[],
  send: async (bot: string, body: string) => {
    await Call.ByName(`${MESSAGES}.SendMessage`, bot, body);
  },
  // repliedTo is the mail this one answers, empty for none.
  sendMail: async (recipient: string, body: string, repliedTo: string) => {
    await Call.ByName(`${MESSAGES}.SendMail`, recipient, body, repliedTo);
  },
  // The participant's mail, oldest first.
  inbox: async (participant: string) =>
    ((await Call.ByName(`${MESSAGES}.Inbox`, participant)) ?? []) as Mail[],
  // Marks one of the owner's mails read.
  markRead: async (mail: string) => {
    await Call.ByName(`${MESSAGES}.MarkRead`, mail);
  },
  heldMessages: async () =>
    ((await Call.ByName(`${MESSAGES}.HeldMessages`)) ?? []) as Sent[],
  // forGood also grants the sender what the message needed.
  approveMessage: async (id: string, forGood: boolean) => {
    await Call.ByName(`${MESSAGES}.ApproveMessage`, id, forGood);
  },
  refuseMessage: async (id: string) => {
    await Call.ByName(`${MESSAGES}.RefuseMessage`, id);
  },
  grantRequests: async () =>
    ((await Call.ByName(`${MESSAGES}.GrantRequests`)) ?? []) as GrantRequest[],
  approveGrantRequest: async (id: string) => {
    await Call.ByName(`${MESSAGES}.ApproveGrantRequest`, id);
  },
  refuseGrantRequest: async (id: string) => {
    await Call.ByName(`${MESSAGES}.RefuseGrantRequest`, id);
  },
  settings: async () => (await Call.ByName(`${SETTINGS}.Settings`)) as Settings,
  setSettings: async (settings: Settings) => {
    await Call.ByName(`${SETTINGS}.SetSettings`, settings);
  },
  // Every automation, in the order they were created.
  automations: async () =>
    ((await Call.ByName(`${AUTOMATIONS}.Automations`)) ?? []) as Automation[],
  createAutomation: async (draft: AutomationDraft) =>
    (await Call.ByName(`${AUTOMATIONS}.CreateAutomation`, draft)) as Automation,
  changeAutomation: async (id: string, draft: AutomationDraft) =>
    (await Call.ByName(
      `${AUTOMATIONS}.ChangeAutomation`,
      id,
      draft,
    )) as Automation,
  removeAutomation: async (id: string) => {
    await Call.ByName(`${AUTOMATIONS}.RemoveAutomation`, id);
  },
};

export type HubCore = typeof hubCore;
