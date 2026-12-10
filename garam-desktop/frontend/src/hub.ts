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
  harness: string;
  // The hosts the bot may reach.
  internet: string[];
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

const PARTICIPANTS =
  "github.com/garamsh/garam/garam-desktop/internal/app.ParticipantService";
const MESSAGES =
  "github.com/garamsh/garam/garam-desktop/internal/app.MessageService";

// What the page asks of the hub.
export const hubCore = {
  participants: async () =>
    ((await Call.ByName(`${PARTICIPANTS}.Participants`)) ??
      []) as Participant[],
  createBot: async (bot: NewBot) =>
    (await Call.ByName(`${PARTICIPANTS}.CreateBot`, bot)) as Participant,
  conversation: async (bot: string) =>
    ((await Call.ByName(`${MESSAGES}.Conversation`, bot)) ?? []) as Entry[],
  send: async (bot: string, body: string) => {
    await Call.ByName(`${MESSAGES}.SendMessage`, bot, body);
  },
};

export type HubCore = typeof hubCore;
