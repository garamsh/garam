import { useCallback, useEffect, useRef, useState } from "react";

import { useEnv } from "../env/env";
import type { TaskDraft } from "../port/model";
import { useWriter } from "../window/unsent";
import { doneSending, useRefused, useSending } from "../window/sending";

// The tasks being written on a page. They are the person's alone: the
// app keeps them on this device, and the page's lines hold none of them
// until one is sent.
export function useDrafts(page: string) {
  const port = useEnv().tasks?.port;
  const writer = useWriter();
  const sending = useSending();
  const refused = useRefused();
  const [held, setHeld] = useState<TaskDraft[]>([]);
  // The page whose drafts could not be read, and the drafts that could
  // not be kept as they are now.
  const [unread, setUnread] = useState<string>();
  const [unkept, setUnkept] = useState<ReadonlySet<string>>(new Set());
  // Those sent or thrown away here, which a slower read may still hold.
  const gone = useRef(new Set<string>());

  useEffect(() => {
    if (!port) return;
    let current = true;
    const read = async () => {
      try {
        const kept = await port.readTaskDrafts(page);
        if (!current) return;
        removeEventListener("focus", again);
        setUnread(undefined);
        setHeld((now) => [
          ...kept.filter(
            (d) => !gone.current.has(d.id) && !now.some((x) => x.id === d.id),
          ),
          ...now,
        ]);
      } catch {
        if (current) setUnread(page);
      }
    };
    // One that failed is tried again as the person comes back.
    const again = () => void read();
    addEventListener("focus", again);
    void read();
    return () => {
      current = false;
      removeEventListener("focus", again);
    };
  }, [port, page]);

  // One after another, so a draft dropped is not kept again by a write
  // that began before.
  const queue = useRef<Promise<void>>(Promise.resolve());
  const inTurn = useCallback((id: string, work: () => Promise<void>) => {
    queue.current = queue.current.then(work).then(
      () =>
        setUnkept((was) =>
          was.has(id) ? new Set([...was].filter((x) => x !== id)) : was,
        ),
      () => setUnkept((was) => new Set(was).add(id)),
    );
  }, []);

  const keep = useCallback(
    (draft: TaskDraft) => {
      setHeld((now) =>
        now.some((x) => x.id === draft.id)
          ? now.map((x) => (x.id === draft.id ? draft : x))
          : [...now, draft],
      );
      if (port) inTurn(draft.id, () => port.keepTaskDraft(draft));
      // Settles once the device holds it, or could not.
      return queue.current;
    },
    [port, inTurn],
  );
  const drop = useCallback(
    (id: string) => {
      gone.current.add(id);
      setHeld((now) => now.filter((x) => x.id !== id));
      doneSending(id);
      if (port) inTurn(id, () => port.dropTaskDraft(id));
    },
    [port, inTurn],
  );
  return {
    // Those of someone else who was signed in here are not shown.
    drafts: held
      .filter((d) => d.page === page && d.writer === writer)
      .map((d) => ({ ...d, sent: d.sent ?? sending.get(d.id)?.made })),
    unread: unread === page,
    unkept,
    sending,
    refused,
    writer,
    keep,
    drop,
  };
}
