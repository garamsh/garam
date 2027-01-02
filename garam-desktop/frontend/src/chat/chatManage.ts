import { useMemo, useState } from "react";

import type { HubCore, Participant } from "../core/hub";
import type { Kept } from "./KeptNotices";
import type { ChatAct } from "./severalChats";
import { message } from "../lib/message";
import { useStars } from "../components/stars";
import { useT } from "../i18n";

// As long as a chat's name may be.
export const CHAT_NAME = 80;

// What the person set on a chat, and its latest message, by which a
// deleted chat stays gone while older reads still hold it.
export interface ChatState {
  name?: string;
  archived?: boolean;
  lastId?: string;
  // A cluster's bot that is deleted, and the name garam keeps of it.
  gone?: boolean;
  withName?: string;
}

// How a delete came out: why not every chat went, which those were, and
// what stayed of one that did.
export interface Removed extends Kept {
  failure?: string;
  left: Participant[];
}

// What the chat list does with chats. rename and archive answer what to
// say where they failed.
export interface ChatManage {
  rename: (one: Participant, name: string) => Promise<string | void>;
  archive: (
    ones: Participant[],
    archived: boolean,
  ) => Promise<string | undefined>;
  remove: (ones: Participant[]) => Promise<Removed>;
}

// Renaming, archiving and deleting the chats the core answered of, each
// kept where the chat is: this PC's here, a cluster bot's by garam.
export function useChatManage({
  core,
  chats,
  changed,
  closed,
  idsOf = (bot) => [bot],
}: {
  core: HubCore;
  // What the last reads say of each chat, by id.
  chats: ReadonlyMap<string, ChatState>;
  // Reads the chats again.
  changed: () => void;
  // Told the chats that are no longer listed where they were.
  closed: (ids: string[]) => void;
  // The chats a bot's row stands for, as what is done reaches them.
  idsOf?: (bot: string, act: ChatAct) => string[];
}) {
  const t = useT();
  const { starred, toggle } = useStars();
  // The latest message each deleted chat had.
  const [deleted, setDeleted] = useState<ReadonlyMap<string, string>>(
    new Map(),
  );
  const shown = useMemo(
    () =>
      new Map([...chats].filter(([id, one]) => deleted.get(id) !== one.lastId)),
    [chats, deleted],
  );
  const gone = useMemo(
    () =>
      new Set(
        [...chats]
          .filter(([id, one]) => deleted.get(id) === one.lastId)
          .map(([id]) => id),
      ),
    [chats, deleted],
  );
  const manage: ChatManage = {
    rename: async (one, name) => {
      try {
        for (const id of idsOf(one.id, "rename"))
          await core.setChat(id, { name });
        changed();
        return undefined;
      } catch (error) {
        return message(error, t);
      }
    },
    archive: async (ones, archived) => {
      let failure: string | undefined;
      const done: string[] = [];
      for (const one of ones) {
        try {
          for (const id of idsOf(one.id, archived ? "archive" : "unarchive"))
            await core.setChat(id, { archived });
          done.push(one.id);
        } catch (error) {
          failure = message(error, t);
        }
      }
      if (archived) closed(done);
      changed();
      return failure;
    },
    remove: async (ones) => {
      const left: Participant[] = [];
      const done = new Map<string, string>();
      let failure: string | undefined;
      let keptBy: string | undefined;
      let missing: string | undefined;
      let retries = false;
      let botRemoved = false;
      for (const one of ones) {
        try {
          for (const id of idsOf(one.id, "delete")) {
            const answer = await core.deleteChat(id);
            keptBy = answer.keptBy || keptBy;
            missing = answer.missing || missing;
            retries ||= answer.retries;
            botRemoved ||= answer.botRemoved;
          }
          done.set(one.id, chats.get(one.id)?.lastId ?? "");
          if (starred("chat", one.id))
            toggle({ kind: "chat", id: one.id, name: one.name });
        } catch (error) {
          left.push(one);
          failure = message(error, t);
        }
      }
      setDeleted((was) => new Map([...was, ...done]));
      closed([...done.keys()]);
      changed();
      return { failure, left, keptBy, missing, retries, botRemoved };
    },
  };
  return { shown, deleted: gone, manage };
}
