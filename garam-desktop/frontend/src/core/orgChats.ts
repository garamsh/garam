import type * as account from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/account";
import type { OrgRead } from "./orgReads";

export type OrgChat = account.OrgChat;
export interface OrgChats {
  chats: OrgChat[];
  orgs?: OrgRead[];
}

// The core's answer, whose lists are never null to the page.
export const orgChatsOf = (read: account.OrgChats): OrgChats => ({
  chats: read.chats ?? [],
  orgs: read.orgs ?? [],
});

// A cluster's bot, whose chat is the one kind the desktop opens of an
// organization's.
export const CLUSTER_BOT = /^grn:[^/]+\/iam\/bot\/./;

export const botChats = (read: OrgChats | undefined): OrgChat[] =>
  (read?.chats ?? []).filter((one) => !one.group && CLUSTER_BOT.test(one.with));

// How long after one answer the organizations are asked again, of their
// chats and of who is there: what is said or read here asks at once.
export const ORG_REFRESH_MS = 30_000;

export const latestChat = (a: OrgChat, b: OrgChat) =>
  Date.parse(b.lastAt as string) - Date.parse(a.lastAt as string);
