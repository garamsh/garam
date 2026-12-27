import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import { useT } from "../i18n";
import { type ChatBot, type Participant } from "../core/hub";
import { message } from "../lib/message";
import { answeredInTime } from "../core/tasks";
import { type ChatCore } from "./Chat";

// What one organization answered when asked for its clusters' bots.
type Answer = { bots: ChatBot[] } | { error: unknown };
type Placed = ChatBot & { organization: string };

// The bots each organization placed on its clusters that the person may
// chat with (ADR-0303), each organization asked by itself.
export function useClusterBots(
  core: ChatCore,
  organizations: readonly { id: string; name: string }[],
  // The participant of the open chat.
  open?: Participant,
) {
  const t = useT();
  // What each organization answered, by its id; none while it is asked.
  const [answers, setAnswers] = useState<ReadonlyMap<string, Answer>>(
    new Map(),
  );
  // The latest ask of each organization, whose answer alone is kept.
  const turns = useRef(new Map<string, number>());
  const readCluster = useCallback(
    (id: string) => {
      const turn = (turns.current.get(id) ?? 0) + 1;
      turns.current.set(id, turn);
      const answer = (next?: Answer) =>
        turns.current.get(id) === turn &&
        setAnswers((was) => {
          const now = new Map(was);
          if (next) now.set(id, next);
          else now.delete(id);
          return now;
        });
      answer();
      answeredInTime(core.chatBots(id)).then(
        (bots) => answer({ bots }),
        (error: unknown) => answer({ error }),
      );
    },
    [core],
  );
  // Which organizations are asked, so a later read of the same ones
  // asks nothing again.
  const asked = organizations.map((one) => one.id).join(" ");
  useEffect(() => {
    for (const id of asked ? asked.split(" ") : []) readCluster(id);
  }, [asked, readCluster]);
  const pending = organizations.some((one) => !answers.has(one.id));
  const placedBots = useMemo(
    () =>
      (asked ? asked.split(" ") : []).flatMap((id) => {
        const one = answers.get(id);
        return one && "bots" in one
          ? one.bots.map((bot) => ({ ...bot, organization: id }))
          : [];
      }),
    [asked, answers],
  );
  const failed = organizations.flatMap((one) => {
    const answer = answers.get(one.id);
    return answer && "error" in answer
      ? [{ ...one, reason: message(answer.error, t) }]
      : [];
  });
  // Every cluster's bot answered so far.
  const seen = useRef(new Map<string, Placed>());
  // A cluster's bot by its grn, which is the id it is chatted with by.
  // The open one keeps what was last answered of it while its
  // organization is not answering, so its chat stays in that space.
  const onCluster = useMemo(() => {
    for (const one of placedBots) seen.current.set(one.grn, one);
    const now = new Map(placedBots.map((one) => [one.grn, one] as const));
    const kept = open && seen.current.get(open.id);
    if (kept) now.set(kept.grn, kept);
    return now;
  }, [placedBots, open]);
  return { asked, readCluster, pending, placedBots, failed, onCluster };
}
