import {
  createContext,
  useCallback,
  useEffect,
  useMemo,
  useState,
} from "react";

import type * as app from "../../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type { RemoteCalls, RemoteFarCalls } from "../../core/remote";
import { subjectParticle } from "../../lib/josa";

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
  // Whether this build has remote use.
  built: boolean;
}

const NONE: readonly app.RemoteFarPC[] = [];

// The other PCs of the owner's and their bots; none in a build without
// remote use.
export function useFars({ remote, remoteFar }: FarPart): Fars {
  const [built, setBuilt] = useState<boolean>();
  const [pcs, setPCs] = useState<readonly app.RemoteFarPC[]>();
  useEffect(() => {
    if (!remote || !remoteFar) return;
    void remote.built().then(setBuilt, () => setBuilt(false));
  }, [remote, remoteFar]);
  const read = useCallback(() => {
    void remoteFar?.fars().then(setPCs, () => setPCs((held) => held ?? NONE));
  }, [remoteFar]);
  useEffect(() => {
    if (!built || !remoteFar) return;
    read();
    const timer = setInterval(read, ASK_EVERY_MS);
    const off = remoteFar.onChange(read);
    return () => {
      clearInterval(timer);
      off();
    };
  }, [built, remoteFar, read]);
  const held = !remote || !remoteFar || built === false ? NONE : pcs;
  const bots = useMemo(
    () =>
      (held ?? NONE).flatMap((pc) =>
        (pc.Bots ?? []).map((bot) => ({ id: farID(pc.ID, bot.ID), pc, bot })),
      ),
    [held],
  );
  return useMemo(
    () => ({
      calls: built ? remoteFar : undefined,
      pcs: held,
      bots,
      built: !!built,
    }),
    [built, remoteFar, held, bots],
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
  built: false,
});
