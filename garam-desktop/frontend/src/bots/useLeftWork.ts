import { useCallback } from "react";

import type { LeftWorkPort } from "./LeftWork";
import { OWNER } from "../core/hub";
import type { Core } from "../core/place";
import { usePolled } from "../lib/usePolled";

// The work that workers of the bot's deleted chats left. A worker's chat
// is deleted where the owner's list of chats no longer holds it. Nothing
// is listed until both have been read.
export function useLeftWork(
  core: Core,
  bot: string,
  workersOn: boolean,
): LeftWorkPort {
  const read = useCallback(async () => {
    if (!workersOn) return { bot, items: [] };
    // The workers first: a chat begun in between is then in the list.
    const kept = await core.keptWorkers(bot);
    const chats = await core.conversations(OWNER);
    const there = new Set(chats.map((one) => one.chat || one.with));
    return {
      bot,
      items: kept
        .filter((worker) => !there.has(worker.chat))
        .map((worker) => ({
          id: worker.id,
          worker: worker.name,
          bytes: worker.unread ? undefined : (worker.keptBytes ?? undefined),
          since: worker.since,
          removes: worker.removes ?? undefined,
          unread: worker.unread ?? false,
        })),
    };
  }, [core, bot, workersOn]);
  const { data, refresh } = usePolled(read);
  return {
    // Another bot's answer is not shown while this one's is read.
    items: data?.bot === bot ? data.items : [],
    look: async (id) => {
      const seen = await core.workerLeft(id);
      const unsaved = (seen.clones ?? []).filter(
        (clone) => clone.unreadable || clone.reasons?.length,
      ).length;
      return { ...seen, unsaved };
    },
    open: (id) => core.openWorkerFolder(id),
    remove: (id, checked) =>
      core.deleteWorkerFiles(id, checked).finally(refresh),
  };
}
