import type { Core } from "./place";
import { type Registration, RegistrationState } from "./registeredBots";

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
  removed: false,
  credentialed: false,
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
> = {
  registrations: async () => [],
  invitations: async () => [],
  offerBot: async (organization, name) =>
    registrationOf({ organization, name }),
  answerInvitation: async (id, name) => registrationOf({ id, name }),
  refreshRegistrations: async () => {},
  endRegistered: async () => {},
};
