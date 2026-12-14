import { OrgMailService } from "../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type * as account from "../bindings/github.com/garamsh/garam/garam-desktop/internal/account";

// One mail an organization's administrator sent to every member, as
// the core reads it (ADR-0282); the type is generated from Go.
export type OrgMail = account.OrgMail;

// What the Inbox asks of the core for the organizations' mail, newest
// first; the list is never null.
export const orgMailCore = {
  list: async () => (await OrgMailService.List()) ?? [],
  // The mail older than the oldest one held.
  older: async (than: OrgMail) =>
    (await OrgMailService.Older(than.sentAt, than.id)) ?? [],
};

// How many mails one read answers; a read that answers fewer reached
// the oldest.
export const ORG_MAIL_PAGE = 100;
