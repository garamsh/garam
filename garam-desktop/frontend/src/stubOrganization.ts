import type { Core } from "./place";
import { stubAdministration } from "./stubAdministration";
import { stubSeatAdmin } from "./stubSeatAdmin";
import { stubShop } from "./stubShop";
import { stubTeams } from "./stubTeams";

// This PC joined no organization and an account that has none to join,
// for a test to override.
export const stubOrganization: Pick<
  Core,
  | keyof typeof stubAdministration
  | keyof typeof stubSeatAdmin
  | keyof typeof stubShop
  | keyof typeof stubTeams
  | "organizations"
  | "joinOrganization"
  | "chooseOrganization"
  | "leaveOrganization"
  | "leaveMembership"
  | "organizationRole"
  | "orgProfile"
  | "renameOrganization"
  | "setErrands"
  | "botUsage"
  | "members"
  | "setMemberRole"
  | "removeMember"
  | "transferOwnership"
> = {
  ...stubAdministration,
  ...stubSeatAdmin,
  ...stubShop,
  ...stubTeams,
  organizations: async () => ({
    current: "",
    joined: [],
    joinable: [],
    signedIn: true,
    keyringLocked: false,
    owner: "",
  }),
  joinOrganization: async (id) => ({
    id,
    name: id,
    joinedAt: "2026-12-11T10:00:00Z",
    registered: [],
  }),
  chooseOrganization: async () => {},
  leaveOrganization: async () => {},
  leaveMembership: async () => {},
  organizationRole: async () => "",
  orgProfile: async (id) => ({ name: id, errands: null }),
  renameOrganization: async () => {},
  setErrands: async () => {},
  botUsage: async () => ({ period: "2026-12-01", notices: [] }),
  members: async () => [],
  setMemberRole: async () => {},
  removeMember: async () => {},
  transferOwnership: async () => {},
};

// A core whose PC joined these organizations and works in current, where
// choosing and leaving change what it answers next.
export function organizationsOf(
  all: { id: string; name: string }[],
  current: string,
  role = "admin",
): Pick<Core, keyof typeof stubOrganization> {
  let joined = all;
  let now = current;
  return {
    ...stubOrganization,
    organizations: async () => ({
      current: now,
      joined: joined.map((one) => ({
        ...one,
        joinedAt: "2026-12-11T10:00:00Z",
        registered: [],
      })),
      joinable: [],
      signedIn: true,
      keyringLocked: false,
      owner: "",
    }),
    chooseOrganization: async (id) => {
      now = id;
    },
    leaveOrganization: async (id) => {
      joined = joined.filter((one) => one.id !== id);
      if (now === id) now = "";
    },
    leaveMembership: async (id) => {
      joined = joined.filter((one) => one.id !== id);
      if (now === id) now = "";
    },
    organizationRole: async () => role,
  };
}
