import type { OrgRead } from "./orgReads";
import { OrgMailService } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as account from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/account";

// One mail an organization's administrator sent to every member, as
// the core reads it (ADR-0282); the type is generated from Go.
export type OrgMail = account.OrgMail;

// One page of that mail, newest first, and the token of the older page
// after it, absent at the oldest.
export type OrgMailPage = {
  mail: OrgMail[];
  nextPageToken?: string;
  // How each organization went, where garam says.
  orgs?: OrgRead[];
};

// What the Inbox asks of the core for the organizations' mail, newest
// first; a page's mail is never null.
export const orgMailCore = {
  list: async (): Promise<OrgMailPage> => pageOf(await OrgMailService.List()),
  // The newest page of one organization's mail, read alone.
  ofOrg: async (org: string): Promise<OrgMailPage> =>
    pageOf(await OrgMailService.OfOrg(org)),
  // The page of older mail the last page read named.
  older: async (pageToken: string): Promise<OrgMailPage> =>
    pageOf(await OrgMailService.Older(pageToken)),
};

const pageOf = (page: account.OrgMailPage): OrgMailPage => ({
  mail: page.mail ?? [],
  nextPageToken: page.nextPageToken || undefined,
  orgs: page.orgs ?? [],
});
