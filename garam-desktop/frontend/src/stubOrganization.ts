import type { Core } from "./place";
import { stubAdministration } from "./stubAdministration";

// This PC joined no organization and an account that has none to join,
// for a test to override.
export const stubOrganization: Pick<
  Core,
  | keyof typeof stubAdministration
  | "organizations"
  | "joinOrganization"
  | "chooseOrganization"
  | "leaveOrganization"
  | "leaveMembership"
  | "setRepresentative"
  | "setPublished"
  | "organizationRole"
  | "botUsage"
  | "members"
  | "setMemberRole"
  | "removeMember"
  | "transferOwnership"
> = {
  ...stubAdministration,
  organizations: async () => ({
    current: "",
    joined: [],
    joinable: [],
    signedIn: true,
  }),
  joinOrganization: async (id) => ({
    id,
    name: id,
    joinedAt: "2026-12-11T10:00:00Z",
    representative: "",
    chosen: false,
    published: [],
  }),
  chooseOrganization: async () => {},
  leaveOrganization: async () => {},
  leaveMembership: async () => {},
  setRepresentative: async (id, bot) => ({
    id,
    name: id,
    joinedAt: "2026-12-11T10:00:00Z",
    representative: bot,
    chosen: bot !== "",
    published: [],
  }),
  setPublished: async (id, bots) => ({
    id,
    name: id,
    joinedAt: "2026-12-11T10:00:00Z",
    representative: "",
    chosen: false,
    published: bots,
  }),
  organizationRole: async () => "",
  botUsage: async () => ({
    period: "2026-12-01",
    hours: 0,
    limit: 100,
    state: "ok",
    notices: [],
  }),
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
        representative: "",
        chosen: false,
        published: [],
      })),
      joinable: [],
      signedIn: true,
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
