import { useCallback, useEffect, useRef, useState } from "react";

import type { Made, Said } from "./made";

/** A page of a chat read for what was made in it. */
export type SaidPage = { said: readonly Said[]; next: string };

/**
 * Every message of a chat seen while the panel stands, so that none is
 * lost as the latest page moves on, with the way to read earlier ones
 * where there are more. `read` answers the latest page, or with a token
 * the older one it names, and rejects where it could not; absent, `said`
 * is the whole chat. A read that failed is asked again by `more`.
 */
export function useEarlier(
  said: readonly Said[],
  read?: (token: string) => Promise<SaidPage>,
) {
  const [seen, setSeen] = useState<ReadonlyMap<string, Said>>(new Map());
  const [next, setNext] = useState("");
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState<{ token: string; error: unknown }>();
  // Kept in the render, so a message is never drawn late.
  const fresh = said.filter((one) => !seen.has(one.id));
  if (fresh.length) {
    setSeen(new Map([...seen, ...fresh.map((one) => [one.id, one] as const)]));
  }
  const load = useCallback(
    (token: string) => {
      if (!read) return;
      setBusy(true);
      setFailed(undefined);
      read(token)
        .then(
          (page) => {
            setSeen(
              (now) =>
                new Map([
                  ...now,
                  ...page.said.map((one) => [one.id, one] as const),
                ]),
            );
            setNext(page.next);
          },
          (error: unknown) => setFailed({ token, error }),
        )
        .finally(() => setBusy(false));
    },
    [read],
  );
  // The latest page is read once for where the earlier ones start.
  const asked = useRef(false);
  useEffect(() => {
    if (asked.current) return;
    asked.current = true;
    load("");
  }, [load]);
  const token = failed ? failed.token : next || undefined;
  return {
    said: [...seen.values()].sort(
      (a, b) => Date.parse(a.sentAt) - Date.parse(b.sentAt),
    ),
    more: token === undefined ? undefined : () => load(token),
    busy,
    failed,
  };
}

/**
 * What of `made` the bot `bot` made itself: a page it only links is
 * another's. `authorOf` answers who made a page, rejecting where it
 * could not be read; absent, no page is listed, since who made one is
 * not known.
 */
export function useMadeByBot(
  made: readonly Made[],
  bot: string,
  authorOf?: (page: string) => Promise<string>,
) {
  const [own, setOwn] = useState<ReadonlyMap<string, boolean>>(new Map());
  const asked = useRef(new Set<string>());
  const unread = made
    .flatMap((one) => (one.kind === "page" && !own.has(one.id) ? [one.id] : []))
    .join(" ");
  useEffect(() => {
    if (!authorOf) return;
    for (const id of unread.split(" ")) {
      if (!id || asked.current.has(id)) continue;
      asked.current.add(id);
      authorOf(id).then(
        (author) => setOwn((now) => new Map(now).set(id, author === bot)),
        // Asked again when the list next changes.
        () => asked.current.delete(id),
      );
    }
  }, [authorOf, bot, unread]);
  return made.filter((one) => one.kind === "file" || own.get(one.id));
}
