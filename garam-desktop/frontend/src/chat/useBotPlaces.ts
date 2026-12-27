import { useEffect, useState } from "react";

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
  useEffect(() => {
    if (!bots) return;
    let current = true;
    void Promise.allSettled(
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
    ).then((results) => {
      if (!current) return;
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
    });
    return () => {
      current = false;
    };
  }, [core, bots, onCluster, t]);
  useEffect(() => {
    core.engines().then(
      (list) => {
        setSignsHere(
          new Set(
            list
              .filter((one) => one.signIn.kind === SignInKind.SignInPlace)
              .map((one) => one.id),
          ),
        );
        setEnginesFailure(undefined);
      },
      (error) => setEnginesFailure(message(error)),
    );
  }, [core]);
  return { where, whereFailure, signsHere, enginesFailure };
}
