import type { Core } from "../core/place";
import { Paused } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/registeredbot";
import { type Registration, RegistrationState } from "../core/registeredBots";

// A registration, for a test to build on.
export const registrationOf = (over: Partial<Registration>): Registration => ({
  id: "r1",
  organization: "o1",
  slug: "painter",
  name: "Painter",
  state: RegistrationState.StateRequested,
  soulVersion: 1,
  bot: "",
  createdAt: "2026-12-13T10:00:00Z",
  endedAt: "0001-01-01T00:00:00Z",
  ai: { engine: "", company: "", model: "" },
  aiToldAt: "0001-01-01T00:00:00Z",
  isolation: "on_this_pc",
  workspaceKind: "",
  disconnected: false,
  seat: "",
  personal: "",
  paused: Paused.$zero,
  withheld: null,
  ...over,
});

// This PC holds no registration, for a test to override.
export const stubRegisteredBots: Pick<
  Core,
  | "registrations"
  | "refreshRegistrations"
  | "endRegistered"
  | "seenWithheld"
  | "botSwitch"
  | "setBotOn"
  | "personalBotTrouble"
  | "otherPCBots"
  | "deleteOtherPCBot"
  | "seats"
  | "acceptSeat"
  | "bringSeatBot"
  | "declineSeat"
  | "acceptSeatTerms"
  | "declineSeatTerms"
> = {
  registrations: async () => [],
  refreshRegistrations: async () => {},
  endRegistered: async () => {},
  seenWithheld: async () => {},
  seats: async () => [],
  acceptSeat: async () => {},
  bringSeatBot: async () => {},
  declineSeat: async () => {},
  acceptSeatTerms: async () => {},
  declineSeatTerms: async () => {},
  // garam holds no personal bot for this PC.
  botSwitch: async () => ({ declared: false, on: false }),
  setBotOn: async (_bot, on) => ({ declared: true, on }),
  personalBotTrouble: async () => ({ undeclared: [], undeleted: [] }),
  otherPCBots: async () => [],
  deleteOtherPCBot: async () => true,
};
