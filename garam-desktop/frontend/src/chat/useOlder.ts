import {
  type RefObject,
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from "react";

import type { ChatPage, Entry } from "../core/hub";

// A chat of which the screen is given its latest page alone, with the
// older ones read as they are asked for. read answers the latest page, or
// with a token the older one it names; absent, latest is the whole chat.
// A message that leaves the latest page as new ones arrive stays. The view
// in pane stays on what it showed as older messages come above it.
export function useOlder(
  latest: Entry[] | undefined,
  read: ((token: string) => Promise<ChatPage>) | undefined,
  pane: RefObject<HTMLDivElement | null>,
) {
  // Oldest first, which a Map keeps as the order its keys were added in.
  const [held, setHeld] = useState<ReadonlyMap<string, Entry>>(new Map());
  // The token of the page before the oldest read, empty at the start.
  const [next, setNext] = useState("");
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState<{ token: string; error: unknown }>();
  const fresh = read ? (latest ?? []).filter((one) => !held.has(one.id)) : [];
  // Kept in the render, so a message is never drawn late.
  if (fresh.length) {
    setHeld(new Map([...held, ...fresh.map((one) => [one.id, one] as const)]));
  }

  const reading = useRef(false);
  // The view as it was before older messages were put in it.
  const before = useRef<{ height: number; top: number }>(undefined);
  const load = useCallback(
    (token: string) => {
      if (!read || reading.current) return;
      reading.current = true;
      setBusy(true);
      setFailed(undefined);
      read(token)
        .then(
          (page) => {
            const at = pane.current;
            before.current = at
              ? { height: at.scrollHeight, top: at.scrollTop }
              : undefined;
            setHeld((now) => {
              const older = (page.messages ?? []).filter(
                (one) => !now.has(one.id),
              );
              return new Map([
                ...older.map((one) => [one.id, one] as const),
                ...now,
              ]);
            });
            setNext(page.next);
          },
          (error: unknown) => setFailed({ token, error }),
        )
        .finally(() => {
          reading.current = false;
          setBusy(false);
        });
    },
    [read, pane],
  );
  useLayoutEffect(() => {
    const at = pane.current;
    const was = before.current;
    if (!at || !was) return;
    before.current = undefined;
    at.scrollTop = was.top + at.scrollHeight - was.height;
  }, [held, pane]);

  // The latest page is read once for where the older ones start.
  const asked = useRef(false);
  const begun = !!latest?.length;
  useEffect(() => {
    if (asked.current || !begun || !read) return;
    asked.current = true;
    load("");
  }, [begun, read, load]);

  let entries = latest;
  if (read && latest) {
    const all = new Map(held);
    for (const one of latest) all.set(one.id, one);
    entries = [...all.values()];
  }
  const token = failed ? failed.token : next || undefined;
  return {
    entries,
    more: token === undefined ? undefined : () => load(token),
    busy,
    failed,
  };
}
