import { useEffect, useRef } from "react";

import type { HubCore } from "../core/hub";
import { useTellKept } from "./KeptNotices";

// Says, once, what a deletion finished while nobody waited left of the
// chats of the bot whose chat is open.
export function useKeptSince(
  core: Pick<HubCore, "takeKept">,
  bot?: { id: string; name: string },
) {
  const tell = useTellKept();
  // The latest teller, so that a new one does not ask again.
  const telling = useRef(tell);
  useEffect(() => {
    telling.current = tell;
  }, [tell]);
  const id = bot?.id;
  const name = bot?.name ?? "";
  useEffect(() => {
    if (!id) return;
    core.takeKept(id).then(
      (left) => telling.current(name, left),
      // It is kept until read, and the chat is opened again.
      () => {},
    );
  }, [core, id, name]);
}
