import type { Core } from "./place";
import {
  type BotRequest,
  type Registration,
  RegistrationState,
} from "./registeredBots";

// A registration, for a test to build on.
export const registrationOf = (over: Partial<Registration>): Registration => ({
  id: "r1",
  organization: "o1",
  slug: "painter",
  name: "Painter",
  state: RegistrationState.StateRequested,
  startedBy: "owner",
  soulVersion: 1,
  bot: "",
  createdAt: "2026-12-13T10:00:00Z",
  endedAt: "0001-01-01T00:00:00Z",
  isolation: "on_this_pc",
  workspaceKind: "",
  removed: false,
  credentialed: false,
  ...over,
});

// A request to create a bot, for a test to build on.
export const botRequestOf = (over: Partial<BotRequest>): BotRequest => ({
  id: "q1",
  organization: "o1",
  name: "Painter",
  soul: "Paint.",
  requestedBy: "Ada",
  state: "asked",
  createdAt: "2026-12-13T10:00:00Z",
  expiresAt: "2027-01-12T10:00:00Z",
  ...over,
});

// This PC holds no registration and no invitation, for a test to
// override.
export const stubRegisteredBots: Pick<
  Core,
  | "registrations"
  | "invitations"
  | "offerBot"
  | "answerInvitation"
  | "refreshRegistrations"
  | "endRegistered"
  | "botRequests"
  | "acceptBotRequest"
  | "refuseBotRequest"
> = {
  registrations: async () => [],
  invitations: async () => [],
  offerBot: async (organization, name) =>
    registrationOf({ organization, name }),
  answerInvitation: async (id, name) => registrationOf({ id, name }),
  refreshRegistrations: async () => {},
  endRegistered: async () => {},
  botRequests: async () => [],
  acceptBotRequest: async (id) => botRequestOf({ id, state: "accepted" }),
  refuseBotRequest: async (id) => botRequestOf({ id, state: "refused" }),
};
