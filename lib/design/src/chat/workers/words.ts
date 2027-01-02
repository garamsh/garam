// The words the workers' screens draw (ADR-0505). Each app answers every
// one of them from its own messages files. `{bot}` is the lead bot and
// `{ga}` the Korean particle after it.
import { particles } from "../../cowork/errand/josa";
import type { Worker, WorkerWhy } from "./model";

export type WorkerWord =
  | "worker.list"
  | "worker.ended"
  | "worker.more"
  | "worker.stop"
  | "worker.stopNamed"
  | "worker.stopAll"
  | "worker.stopAllNamed"
  | "worker.signIn"
  | "worker.seeStopSwitch"
  | "worker.stopAll.title"
  | "worker.stopAll.line"
  | "worker.cancel"
  | "worker.split"
  | "worker.split.count"
  | "worker.work"
  | "worker.progress"
  | "worker.result"
  | "worker.secrets"
  | "worker.connectors"
  | "worker.question"
  | "worker.tell"
  | "worker.quote"
  | "worker.kept"
  | "worker.kept.after"
  | "worker.delete"
  | "worker.delete.title"
  | "worker.delete.line"
  | "worker.delete.unknown"
  | `worker.state.${"working" | "waiting" | "asking" | "done" | "failed" | "stopped" | "dismissed"}`
  | `worker.waits.${"room" | "usage_limit" | "usage_limit_until" | "sign_in" | "sign_in_to" | "stop_switch" | "lead_stopped" | "copying"}`
  | `worker.failed.${"memory" | "too_long" | "engine" | "key_limit" | "refused" | "unknown" | "said"}`
  | `worker.stopped.${"person" | "lead"}`
  | `worker.dismissed.${"lead" | "idle"}`;

export type WorkerSay = (
  word: WorkerWord,
  values?: Record<string, string | number>,
) => string;

export const named = (bot: string) => ({ bot, ga: particles(bot).ga });

const WAITS: Partial<Record<WorkerWhy, WorkerWord>> = {
  room: "worker.waits.room",
  usage_limit: "worker.waits.usage_limit",
  sign_in: "worker.waits.sign_in",
  stop_switch: "worker.waits.stop_switch",
  lead_stopped: "worker.waits.lead_stopped",
  copying: "worker.waits.copying",
};

const FAILED: Partial<Record<WorkerWhy, WorkerWord>> = {
  memory: "worker.failed.memory",
  too_long: "worker.failed.too_long",
  engine: "worker.failed.engine",
  key_limit: "worker.failed.key_limit",
  refused: "worker.failed.refused",
};

/**
 * The short line under a worker that says why it stands so, and what its
 * dismissal left unsaved; none for one at work or done.
 */
export function whyLine(
  worker: Worker,
  bot: string,
  say: WorkerSay,
  time: (at: string) => string,
  // A size in bytes as the screen says one.
  size: (bytes: number) => string,
): string | undefined {
  const why = reasonLine(worker, bot, say, time);
  if (worker.kept === undefined) return why;
  const left = { size: size(worker.kept) };
  return why
    ? say("worker.kept.after", { why, ...left })
    : say("worker.kept", left);
}

function reasonLine(
  worker: Worker,
  bot: string,
  say: WorkerSay,
  time: (at: string) => string,
): string | undefined {
  const values = named(bot);
  const { state, why } = worker;
  if (state === "asking") return say("worker.state.asking", values);
  if (state === "waiting") {
    if (why === "usage_limit" && worker.until)
      return say("worker.waits.usage_limit_until", {
        time: time(worker.until),
      });
    if (why === "sign_in" && worker.engine)
      return say("worker.waits.sign_in_to", { engine: worker.engine });
    const word = why && WAITS[why];
    return word ? say(word, values) : say("worker.state.waiting");
  }
  if (state === "failed") {
    const word = why && FAILED[why];
    const reason = word ? say(word) : worker.said;
    return reason
      ? say("worker.failed.said", { reason })
      : say("worker.failed.unknown");
  }
  if (state === "stopped")
    return say(
      why === "lead" ? "worker.stopped.lead" : "worker.stopped.person",
      values,
    );
  if (state === "dismissed")
    return say(
      why === "idle" ? "worker.dismissed.idle" : "worker.dismissed.lead",
      values,
    );
  return undefined;
}
