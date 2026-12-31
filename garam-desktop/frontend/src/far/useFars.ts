import {
  createContext,
  useCallback,
  useEffect,
  useMemo,
  useState,
} from "react";

import type * as app from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type { RemoteCalls, RemoteFarCalls } from "../core/remote";
import { useRemoteOffered } from "../lib/useRemoteOffered";
import { subjectParticle } from "../lib/josa";

// The id of the chat list's row for what was not delivered and has no
// chat left.
export const LOST = "far:lost";

// A time another PC said, or the start of 1970 where no date is that far.
export const atDate = (at: number) => {
  const date = new Date(at);
  return Number.isNaN(date.getTime()) ? new Date(0) : date;
};

const turns =
  /[\u0590-\u08ff\ufb1d-\ufdff\ufe70-\ufefc\u200e\u200f\u202a-\u202e\u2066-\u2069]/;

// A name for where only text goes, set apart so that it turns nothing
// but itself.
export const isolated = (name: string) =>
  turns.test(name)
    ? `\u2068${name.replace(/[\u061c\u200e\u200f\u202a-\u202e\u2066-\u2069]/g, "")}\u2069`
    : name;

// How often the other PCs are asked for what they have, which also keeps
// them saying what changes.
const ASK_EVERY_MS = 30_000;

export type FarPart = { remote?: RemoteCalls; remoteFar?: RemoteFarCalls };

// One bot of another PC, under the id the chat screens know it by.
export interface FarBot {
  id: string;
  pc: app.RemoteFarPC;
  bot: app.RemoteFarBot;
}

export const isFar = (id: string) => id.startsWith("far:");

export const farID = (pc: string, bot: string) => `far:${pc}:${bot}`;

export interface Fars {
  calls?: RemoteFarCalls;
  // Undefined until the first answer of a build that may have them.
  pcs?: readonly app.RemoteFarPC[];
  bots: readonly FarBot[];
  lost: readonly app.RemoteFarLost[];
  // Whether remote use is offered to who is signed in.
  offered: boolean;
}

const NONE: readonly app.RemoteFarPC[] = [];
const NOTHING: readonly app.RemoteFarLost[] = [];

// The other PCs of the owner's and their bots; none where remote use is
// not offered.
export function useFars({ remote, remoteFar }: FarPart): Fars {
  const offered = useRemoteOffered(remoteFar ? remote : undefined);
  const [pcs, setPCs] = useState<readonly app.RemoteFarPC[]>();
  const [lost, setLost] = useState(NOTHING);
  // This PC has remote use off, which it says without asking garam. It
  // then holds nothing of another PC, and nothing waits for the offer.
  const [off, setOff] = useState(false);
  useEffect(() => {
    if (!remote || !remoteFar) return;
    let over = false;
    void remote.status().then(
      (status) => !over && setOff(!status.on),
      () => !over && setOff(true),
    );
    return () => {
      over = true;
    };
  }, [remote, remoteFar]);
  // Reads what is held, asking nothing of the other PCs.
  const read = useCallback(() => {
    if (!remoteFar) return;
    void Promise.all([
      remoteFar.fars().catch(() => undefined),
      remoteFar.lost().catch(() => undefined),
    ]).then(([pcs, lost]) => {
      setPCs((held) => pcs ?? held ?? NONE);
      if (lost) setLost(lost);
    });
  }, [remoteFar]);
  useEffect(() => {
    if (!offered || !remoteFar) return;
    // Showing asks the other PCs, whose answers are changes; a change
    // only reads, or each answer would ask again.
    const show = () =>
      void remoteFar
        .show()
        .catch(() => {})
        .finally(read);
    show();
    const timer = setInterval(show, ASK_EVERY_MS);
    const off = remoteFar.onChange(read);
    return () => {
      clearInterval(timer);
      off();
      // What was read of them goes with the offer: it may be of an
      // account that signed out.
      setPCs(undefined);
      setLost(NOTHING);
    };
  }, [offered, remoteFar, read]);
  const none = offered === false || (offered === undefined && off);
  const held = !remote || !remoteFar || none ? NONE : pcs;
  const bots = useMemo(
    () =>
      (held ?? NONE).flatMap((pc) =>
        (pc.Bots ?? []).map((bot) => ({ id: farID(pc.ID, bot.ID), pc, bot })),
      ),
    [held],
  );
  return useMemo(
    () => ({
      calls: offered ? remoteFar : undefined,
      pcs: held,
      bots,
      lost,
      offered: !!offered,
    }),
    [offered, remoteFar, held, bots, lost],
  );
}

// The Korean particle that marks name the subject, which the English
// words leave out. "PC" is said with a vowel at its end.
export const ga = (name: string) =>
  /pc$/i.test(name.trim()) ? "가" : subjectParticle(name);

// The other PCs' bots as the app read them, none outside it.
export const FarsContext = createContext<Fars>({
  pcs: NONE,
  bots: [],
  lost: [],
  offered: false,
});
