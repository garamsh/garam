import { useCallback, useEffect, useRef, useState } from "react";

import { useEnv } from "../env/env";
import type { TaskDraft } from "../port/model";
import { useWriter } from "../window/unsent";

// The tasks being written on a page. They are the person's alone: the
// app keeps them on this device, and the page's lines hold none of them
// until one is sent.
export function useDrafts(page: string) {
  const port = useEnv().tasks?.port;
  const writer = useWriter();
  const [held, setHeld] = useState<TaskDraft[]>([]);
  // Those sent or thrown away here, which a slower read may still hold.
  const gone = useRef(new Set<string>());

  useEffect(() => {
    if (!port) return;
    let current = true;
    void port.readTaskDrafts(page).then((kept) => {
      if (!current) return;
      setHeld((now) => [
        ...kept.filter(
          (d) => !gone.current.has(d.id) && !now.some((x) => x.id === d.id),
        ),
        ...now,
      ]);
    });
    return () => {
      current = false;
    };
  }, [port, page]);

  // One after another, so a draft dropped is not kept again by a write
  // that began before.
  const queue = useRef<Promise<unknown>>(Promise.resolve());
  const inTurn = useCallback((work: () => Promise<void>) => {
    const done = queue.current.then(work);
    queue.current = done.catch(() => undefined);
    void done;
  }, []);

  const keep = useCallback(
    (draft: TaskDraft) => {
      setHeld((now) =>
        now.some((x) => x.id === draft.id)
          ? now.map((x) => (x.id === draft.id ? draft : x))
          : [...now, draft],
      );
      if (port) inTurn(() => port.keepTaskDraft(draft));
    },
    [port, inTurn],
  );
  const drop = useCallback(
    (id: string) => {
      gone.current.add(id);
      setHeld((now) => now.filter((x) => x.id !== id));
      if (port) inTurn(() => port.dropTaskDraft(id));
    },
    [port, inTurn],
  );
  return {
    // Those of someone else who was signed in here are not shown.
    drafts: held.filter((d) => d.page === page && d.writer === writer),
    writer,
    keep,
    drop,
  };
}
