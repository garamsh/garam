import { type ChatState } from "./chatManage";
import { useCallback, useMemo } from "react";

import { OWNER, type Sent } from "../core/hub";
import { filled, useKept, useOrgsAlone } from "../orgs/orgAlone";
import {
  botChats,
  latestChat,
  ORG_REFRESH_MS,
  type OrgChats,
} from "../core/orgChats";
import { unreadOrg } from "../core/orgReads";
import { answeredInTime } from "../core/tasks";
import { usePolled } from "../lib/usePolled";
import { type ChatCore } from "./Chat";

// The latest message of each chat, of this PC and of the organizations,
// and what the person set on it.
export function useChatReads(core: ChatCore, asked: string) {
  const chatsRead = usePolled(
    useCallback(() => core.conversations(OWNER), [core]),
  );
  // The latest message of each chat, which the list shows and orders
  // by.
  const last = useMemo(
    () =>
      new Map<string, Sent>(
        (chatsRead.data ?? []).map((one) => [one.with, one.last] as const),
      ),
    [chatsRead.data],
  );
  const unread = useMemo(
    () =>
      new Map(
        (chatsRead.data ?? []).map((one) => [one.with, one.unread] as const),
      ),
    [chatsRead.data],
  );
  // The chats kept by the platform, of every organization in one read;
  // one it could not read is asked again by itself (ADR-0398).
  // Which organizations an answer was read for goes with it.
  const readOrgChats = useCallback(
    async (): Promise<OrgChats & { asked: string }> => ({
      ...(asked
        ? await answeredInTime(core.orgChats(asked.split(" ")))
        : { chats: [], orgs: [] }),
      asked,
    }),
    [core, asked],
  );
  const orgChats = usePolled(readOrgChats, ORG_REFRESH_MS);
  const readOne = useCallback(
    (org: string) => answeredInTime(core.chatsOfOrg(org)),
    [core],
  );
  const alone = useOrgsAlone(readOne, ORG_REFRESH_MS);
  useKept(alone.keep, orgChats.data?.orgs ?? []);
  const placedChats = useMemo(
    () =>
      botChats(
        alone.parts.reduce<OrgChats | undefined>(
          (all, part) => filled(all, [part], "chats", latestChat),
          orgChats.data,
        ),
      ),
    [orgChats.data, alone.parts],
  );
  const orgsUnread = (orgChats.data?.orgs ?? []).filter(
    (one) =>
      unreadOrg(one) &&
      !alone.parts.some((part) =>
        part.orgs?.some((o) => o.org === one.org && !unreadOrg(o)),
      ),
  );
  // What the person set on each chat, and its latest message.
  const chatStates = useMemo(
    () =>
      new Map<string, ChatState>([
        ...(chatsRead.data ?? []).map(
          (one) =>
            [
              one.with,
              { name: one.name, archived: one.archived, lastId: one.last.id },
            ] as const,
        ),
        ...placedChats.map((one) => [one.with, one] as const),
      ]),
    [chatsRead.data, placedChats],
  );
  return {
    chatsRead,
    orgChats,
    alone,
    last,
    unread,
    placedChats,
    orgsUnread,
    chatStates,
  };
}
