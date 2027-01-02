import type { Work, WorkStep } from "@garam/design/chat/work";
import type { Say } from "@garam/design/chat/words";
import { useCallback, useState } from "react";

import { plainText } from "../components/Markdown";
import type { HubCore, HubStep, HubWork } from "../core/hub";
import { wokeWords } from "../core/wokeWords";
import { useFormat, useT } from "../i18n";
import { codeOf } from "../lib/message";
import { usePolled } from "../lib/usePolled";

// What a bot does for the person's messages, as the hub holds it
// (ADR-0417), and the shape the shared screens draw it in.

// How long after one answer a list on the screen is read again.
export const LIST_EVERY = 15_000;
// As long as a timer takes, which stands for never again.
export const ONCE = 2_147_483_647;

// The words the shared screens draw works in, from this app's messages.
export function useSay(): Say {
  const t = useT();
  return useCallback<Say>((word, values) => t(word, values), [t]);
}

// Whether a work runs: one being stopped runs until it has ended, where
// it had begun.
export function runs(work: HubWork) {
  return (
    work.state === "running" || (work.state === "stopping" && !!work.startedAt)
  );
}

export const ended = (work: HubWork) =>
  work.state !== "running" &&
  work.state !== "waiting" &&
  work.state !== "stopping";

// Whether a work is said once it has ended. A daemon that tells no steps
// has nothing to say of one, unless the person stopped it (ADR-0417
// decision 11).
export const listable = (work: HubWork) =>
  !ended(work) || told(work) || work.state === "stopped";

// What a screen calls a work: its bot's name for it, else what the app
// says of the wake it is for, else the first line of the owner's message
// (ADR-0513). None where none of those is known.
function workName(
  work: HubWork,
  t: ReturnType<typeof useT>,
  format: ReturnType<typeof useFormat>,
) {
  if (work.name) return work.name;
  if (work.woke) return wokeWords(work.woke, t, format);
  const line = work.asked?.split("\n").find((one) => one.trim());
  return plainText(line ?? "") || undefined;
}

// Draws a work as the screens do. since is when its message was sent,
// which is how long one that waits has waited.
export function useDrawWork() {
  const t = useT();
  const format = useFormat();
  return (work: HubWork, since?: string): Work => ({
    id: work.message,
    name: workName(work, t, format),
    // One being stopped stands as it did, and says that it is stopping.
    state:
      work.state === "stopping"
        ? work.startedAt
          ? "running"
          : "waiting"
        : (work.state as Work["state"]),
    stopping: work.state === "stopping" || undefined,
    startedAt:
      work.startedAt ?? since ?? work.endedAt ?? new Date().toISOString(),
    endedAt: work.endedAt ?? undefined,
    newsAt: work.newsAt ?? undefined,
    progress:
      work.done != null && work.total != null
        ? { done: work.done, count: work.total }
        : undefined,
  });
}

const STEP_STATES = ["running", "done", "failed", "cancelled"] as const;

export function drawnStep(step: HubStep): WorkStep {
  return {
    id: step.id,
    parent: step.parent || undefined,
    kind: step.kind || undefined,
    label: step.label || undefined,
    title: step.title || undefined,
    name: step.name || step.tool || undefined,
    subject: step.subject || undefined,
    command: step.command || undefined,
    // A daemon may say a state this app does not know.
    state:
      STEP_STATES.find((state) => state === step.state) ??
      (step.endedAt ? "done" : "running"),
    startedAt: step.startedAt,
    endedAt: step.endedAt ?? undefined,
    output: step.output || undefined,
    outputCut: step.outputCut ?? undefined,
    exitCode: step.exitCode ?? undefined,
  };
}

// Whether the bot said anything of a work besides that it has it. A
// daemon too old to tell of steps says nothing, and its work is drawn as
// it was before (ADR-0417 decision 11).
export function told(work: HubWork) {
  return !!work.name || work.steps > 0 || !!work.newsAt;
}

export function useStop(core: HubCore, changed: () => void) {
  // The work whose stop did not go, and why.
  const [failure, setFailure] = useState<{ id: string; error: unknown }>();
  const stop = useCallback(
    (id: string) => {
      setFailure(undefined);
      return core.stopWork(id).then(changed, (error) => {
        // A work that ended meanwhile has nothing left to stop.
        if (codeOf(error)?.code !== "message.work_ended")
          setFailure({ id, error });
        changed();
      });
    },
    [core, changed],
  );
  return { stop, failure };
}

// The works of every bot of this PC, for a list on the screen: read
// again as it stays, not while the window is hidden, and at once when
// asked.
export function useWorks(core: HubCore) {
  const [kept] = useState<{ works: HubWork[] }>(() => ({ works: [] }));
  const read = useCallback(async () => {
    if (document.visibilityState !== "hidden") kept.works = await core.works();
    return kept.works;
  }, [core, kept]);
  return usePolled(read, LIST_EVERY);
}

// The steps of one work of the open chat: read again while it runs, and
// once whole when it has ended. None is read where no work is named.
export function useSteps(
  core: HubCore,
  id: string | undefined,
  running: boolean,
) {
  const read = useCallback(
    async () => ({
      id,
      running,
      steps: id ? (await core.workSteps(id)).map(drawnStep) : [],
    }),
    [core, id, running],
  );
  const { data, failure } = usePolled(read, running ? undefined : ONCE);
  return { steps: data?.id === id ? data?.steps : undefined, failure };
}
