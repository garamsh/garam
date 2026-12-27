import {
  type Entry,
  type Event,
  EventKind,
  OWNER,
  TaskState,
} from "../core/hub";

// What a bot did for one of the owner's messages, as far as the hub
// keeps it: the tools of the hub and of connectors it called, and what
// other bots answered it. What it did with its own harness is not kept.
export type Work = {
  // The message the work is for.
  question: string;
  steps: Event[];
};

export type Live = Work & {
  // Working once its start is known; queued behind an earlier message
  // the bot still has in hand; else waiting to start.
  state: "working" | "queued" | "waiting";
  // When the bot started on it.
  since?: string;
};

export type Done = Work & {
  // How long it took, where both the start and the answer are kept.
  seconds?: number;
};

export type Activity = {
  // Drawn above a message: the finished work its answer came of.
  above: Map<string, Done>;
  // Drawn under a message: work in hand, or finished with no answer.
  below: Map<string, Live | Done>;
};

// The activity of the chat of the owner with other, entries and events
// oldest first. A chat with a bot on a cluster has no tasks here, so it
// has none. atWork says other has a task in hand now: a task stays
// given while its bot is stopped or cannot be reached, so its start
// alone does not say it is being worked. Where atWork is not known, a
// started task draws no line.
export function activity(
  entries: Entry[],
  events: Event[],
  other: string,
  atWork: boolean | undefined,
): Activity {
  const found: Activity = { above: new Map(), below: new Map() };
  let ahead = false;
  for (const entry of entries) {
    const { id, sender, task } = entry;
    if (sender !== OWNER || !task) continue;
    const of = events.filter((event) => event.task === id);
    const since = of.find((one) => one.kind === EventKind.EventWorkerStart)?.at;
    const steps = of.filter((one) => one.kind !== EventKind.EventWorkerStart);
    const work = { question: id, steps };
    if (task === TaskState.TaskPending || task === TaskState.TaskGiven) {
      const state = since && atWork ? "working" : ahead ? "queued" : "waiting";
      if (!since || atWork !== undefined) {
        found.below.set(id, { ...work, state, since });
      }
      ahead = true;
      continue;
    }
    const answer = entries.findLast(
      (one) => one.sender === other && one.repliedTo === id,
    );
    const seconds =
      since && answer
        ? Math.max(
            0,
            Math.round((Date.parse(answer.sentAt) - Date.parse(since)) / 1000),
          )
        : undefined;
    if (seconds === undefined && steps.length === 0) continue;
    if (answer) found.above.set(answer.id, { ...work, seconds });
    else found.below.set(id, work);
  }
  return found;
}
