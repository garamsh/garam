import type { HubCore } from "./hub";

// A hub that holds nobody, for the tests of what is no chat.
export const stubHub: HubCore = {
  participants: async () => [],
  createBot: async () => {
    throw new Error("no hub");
  },
  conversation: async () => [],
  send: async () => {},
};
