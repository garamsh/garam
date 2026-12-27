import { useCallback, useState } from "react";

import { useDaemonRead } from "../lib/useDaemonRead";
import { useT } from "../i18n";
import { type ChatBot, type Participant } from "../core/hub";
import { message } from "../lib/message";
import { SignInKind } from "../core/place";
import { type ChatCore } from "./Chat";

// Where each bot runs and which engines sign in on this PC, on which
// signing in to Claude hangs.
export function useBotPlaces(
  core: ChatCore,
  bots: Participant[] | undefined,
  onCluster: ReadonlyMap<string, ChatBot & { organization: string }>,
) {
  const t = useT();
  // Where each bot runs, once the core says.
  const [where, setWhere] = useState<ReadonlyMap<string, string>>(new Map());
  // The engines whose bots use this PC's login, once the core says.
  const [signsHere, setSignsHere] = useState<ReadonlySet<string>>(new Set());
  // What the core could not say about where the bots run or which
  // engines there are, on which signing in to Claude hangs.
  const [whereFailure, setWhereFailure] = useState<string>();
  const [enginesFailure, setEnginesFailure] = useState<string>();
  const readWhere = useCallback(
    async (current: () => boolean) => {
      if (!bots) return true;
      const results = await Promise.allSettled(
        // A cluster's bot is no bot of this PC: its place is its own.
        bots
          .filter((bot) => !onCluster.has(bot.id))
          .map(async (bot) => {
            const read = await core.readBot(bot.id);
            const { runtime } = read.settings.environment;
            return [
              bot.id,
              runtime
                ? t("place.named", {
                    place: t("place.personalPc"),
                    name: runtime,
                  })
                : t("place.personalPc"),
            ] as const;
          }),
      );
      if (!current()) return true;
      setWhere(
        new Map([
          ...results.flatMap((one) =>
            one.status === "fulfilled" ? [one.value] : [],
          ),
          ...[...onCluster.values()].map(
            (one) =>
              [
                one.grn,
                // By its name, which says which of them it is.
                one.instanceName,
              ] as const,
          ),
        ]),
      );
      const failed = results.find((one) => one.status === "rejected");
      setWhereFailure(failed && message(failed.reason));
      return !failed;
    },
    [core, bots, onCluster, t],
  );
  useDaemonRead(readWhere);
  const readEngines = useCallback(
    async (current: () => boolean) => {
      try {
        const list = await core.engines();
        if (!current()) return true;
        setSignsHere(
          new Set(
            list
              .filter((one) => one.signIn.kind === SignInKind.SignInPlace)
              .map((one) => one.id),
          ),
        );
        setEnginesFailure(undefined);
        return true;
      } catch (error) {
        if (current()) setEnginesFailure(message(error));
        return false;
      }
    },
    [core],
  );
  useDaemonRead(readEngines);
  return { where, whereFailure, signsHere, enginesFailure };
}
