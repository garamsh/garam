import { useCallback, useEffect, useMemo, useState } from "react";

import { type Participant, Kind } from "../core/hub";
import type { Bot, Core, Listing } from "../core/place";
import { useT } from "../i18n";
import { message } from "../lib/message";
import { useBotsHere } from "../lib/platform";

// How long after one answer the list is asked for again.
const REFRESH_MS = 5_000;

export interface BotsState {
  // The last list read, kept while later reads fail.
  read?: { bots: Bot[]; chatBots?: Listing["chatBots"]; at: number };
  // Why the daemon answers no list, as the latest read found it.
  blocked?: Listing;
  // Why the latest read failed.
  failure?: string;
  busy: boolean;
}

// What stands for the list where this computer runs no bot.
const NONE: BotsState = { read: { bots: [], at: 0 }, busy: false };

// The daemon's bots, read over and over, and the hub's participants,
// read on each change of view and of the bot open.
export function useBotList(core: Core, view?: string, open?: string) {
  const t = useT();
  // Where no bot runs the daemon is not asked, and the list is empty.
  const here = useBotsHere();
  const { listBots, participants } = core;
  // The hub's participants as last read: null where they could not be,
  // absent until the core answers.
  const [hub, setHub] = useState<Participant[] | null>();
  const [state, setState] = useState<BotsState>(() =>
    here ? { busy: true } : NONE,
  );
  const [attempt, setAttempt] = useState(0);
  const retry = useCallback(() => setAttempt((n) => n + 1), []);

  useEffect(() => {
    if (!here) {
      setState(NONE);
      return;
    }
    let current = true;
    let next: ReturnType<typeof setTimeout>;
    const read = () => {
      setState((state) => ({ ...state, busy: true }));
      listBots()
        .then(
          (listing) =>
            current &&
            setState(
              listing.state === "read"
                ? {
                    read: {
                      bots: listing.bots ?? [],
                      chatBots: listing.chatBots,
                      at: Date.now(),
                    },
                    busy: false,
                  }
                : { blocked: listing, busy: false },
            ),
          (error: unknown) =>
            current &&
            setState((state) => ({
              ...state,
              blocked: undefined,
              failure: message(error, t),
              busy: false,
            })),
        )
        .finally(() => {
          if (current) next = setTimeout(read, REFRESH_MS);
        });
    };
    read();
    return () => {
      current = false;
      clearTimeout(next);
    };
  }, [listBots, attempt, here]);

  // Read again on each change of screen and after a bot changes, for
  // the looks the screens draw.
  useEffect(() => {
    let current = true;
    participants().then(
      (all) => current && setHub(all),
      () => current && setHub((old) => old ?? null),
    );
    return () => {
      current = false;
    };
  }, [participants, view, open, attempt]);
  const looks = useMemo(
    () =>
      new Map(
        hub
          ?.filter((one) => one.kind === Kind.KindBot)
          .map((one) => [one.id, one.look]),
      ),
    [hub],
  );
  return { state, retry, hub, setHub, looks };
}
