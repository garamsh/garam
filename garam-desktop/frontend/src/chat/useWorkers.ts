import type {
  Worker,
  WorkerDetail,
  WorkerState,
  WorkerWhy,
} from "@garam/design/chat/workers/model";
import { useCallback, useEffect, useState } from "react";

import type { HubWorker, HubWorkerDetail } from "../core/hub";
import type { Core } from "../core/place";
import { useT } from "../i18n";
import { message } from "../lib/message";
import { usePolled } from "../lib/usePolled";
import { drawnStep, ONCE } from "./works";
import { atWork } from "@garam/design/chat/workers/model";

export type WorkersPort = Pick<
  Core,
  | "workersOn"
  | "workers"
  | "worker"
  | "onWorkersChanged"
  | "stopWorker"
  | "stopWorkers"
  | "deleteWorkerFiles"
  | "workerLeft"
  | "workerSteps"
>;

const toWorker = (held: HubWorker): Worker => ({
  id: held.id,
  name: held.name,
  state: held.state as WorkerState,
  // A reason the screens have no word for is a program's own text,
  // which their line of why leaves unsaid.
  why: (held.why as WorkerWhy | undefined) || undefined,
  until: held.until ?? undefined,
  // The turn that runs counts on from its own beginning.
  since: held.runningSince ?? held.since,
  workedMs: held.workedMs,
  kept: held.keptBytes ?? undefined,
});

const toDetail = (held: HubWorkerDetail): WorkerDetail => ({
  ...toWorker(held),
  work: held.work,
  steps: [],
  questions: (held.questions ?? []).map((one, index) => ({
    id: String(index),
    text: one.text,
    asked: one.asked,
    answer: one.answer || undefined,
  })),
  given: (held.given ?? []).map((one) => ({
    id: `${one.kind}:${one.name}`,
    kind: one.kind as WorkerDetail["given"][number]["kind"],
    name: one.name,
  })),
  result: held.result || undefined,
});

// Reads anew each time the workers change, keeping the last answer
// where a read fails. read must keep its identity between renders.
function useLive<T>(
  port: WorkersPort | undefined,
  read: (() => Promise<T>) | undefined,
) {
  const t = useT();
  const [held, setHeld] = useState<{ of: unknown; data: T }>();
  const [failure, setFailure] = useState<string>();
  useEffect(() => {
    if (!port || !read) return;
    // Only the newest read answers: an earlier one may come after it.
    let asked = 0;
    const again = () => {
      const mine = ++asked;
      read().then(
        (data) => {
          if (mine !== asked) return;
          setHeld({ of: read, data });
          setFailure(undefined);
        },
        (error: unknown) => mine === asked && setFailure(message(error, t)),
      );
    };
    setFailure(undefined);
    again();
    const off = port.onWorkersChanged(again);
    return () => {
      asked = -1;
      off();
    };
  }, [port, read, t]);
  return { data: held?.of === read ? held?.data : undefined, failure };
}

// The workers of one chat of a bot, the newest first, and the one that
// is open. Nothing where the app has workers off.
export function useWorkers(
  port: WorkersPort | undefined,
  bot: string,
  open: string | undefined,
  // The first chat's ID is the bot's.
  chat = bot,
) {
  const [on, setOn] = useState(false);
  useEffect(() => {
    let current = true;
    port?.workersOn().then(
      (answer) => current && setOn(answer),
      () => {},
    );
    return () => {
      current = false;
    };
  }, [port]);
  const readList = useCallback(
    async () => (await port!.workers(bot, chat)).reverse(),
    [port, bot, chat],
  );
  const readOne = useCallback(
    async () => toDetail(await port!.worker(open!)),
    [port, open],
  );
  const list = useLive(port, on ? readList : undefined);
  const one = useLive(port, on && open ? readOne : undefined);
  // The steps are told of by nothing, so they are read again while the
  // worker works.
  const readSteps = useCallback(
    async () => ({
      of: open,
      steps: on && open ? (await port!.workerSteps(open)).map(drawnStep) : [],
    }),
    [port, on, open],
  );
  const working = one.data?.state === "working";
  const steps = usePolled(readSteps, working ? undefined : ONCE);
  // Counted up to look at the files again.
  const [looked, setLooked] = useState(0);
  const dismissed =
    on && open && one.data?.kept !== undefined && !atWork(one.data);
  const readLeft = useCallback(
    async () => ({ looked, left: await port!.workerLeft(open!) }),
    [port, open, looked],
  );
  const files = useLive(port, dismissed ? readLeft : undefined);
  const lookAgain = useCallback(() => setLooked((n) => n + 1), []);
  return {
    workers: list.data?.map(toWorker) ?? [],
    // Those one turn of the lead started, named by its message.
    of: (work: string) =>
      list.data?.filter((held) => held.workId === work).map(toWorker) ?? [],
    opened: one.data && {
      ...one.data,
      steps: steps.data?.of === open ? steps.data!.steps : [],
    },
    // What is left of the open worker, once looked at.
    left: files.data?.left,
    lookAgain,
    failure: one.failure ?? list.failure ?? steps.failure ?? files.failure,
  };
}
