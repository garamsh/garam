import { AdministrationService } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as administration from "../bindings/github.com/garamsh/garam/garam-desktop/internal/administration";

// The types of what the administration answers are generated from the
// core's Go types (make -C garam-desktop gen); these are the page's
// names for them.
export type Policy = administration.Policy;
export type Check = administration.Check;
export type Decision = administration.Decision;
export type Computers = administration.Computers;
export type Cluster = administration.Cluster;
export type Bot = administration.Bot;

// What the page asks of the core about the organization an
// administrator reads.
export const administrationCore = {
  policies: async (org: string) =>
    (await AdministrationService.Policies(org)) ?? [],
  checkPermissions: async (org: string, checks: Check[]) =>
    (await AdministrationService.Check(org, checks)) ?? [],
  computers: async (org: string) => {
    const read = await AdministrationService.Computers(org);
    return { clusters: read.clusters ?? [], bots: read.bots ?? [] };
  },
};
