// A work is what a bot does for one message, and a step one tool call of
// it (ADR-0417). An app gives both as its place told them, with times as
// that place's clock read them.
import { useEffect, useState } from "react";

import type { Say, Word } from "./words";

export type StepState = "running" | "done" | "failed" | "cancelled";

export interface WorkStep {
  id: string;
  // The step of the subagent this one is of.
  parent?: string;
  kind?: string;
  // The phrase the call carries, and the title the tool gives itself.
  label?: string;
  title?: string;
  name?: string;
  // What the call acts on, and a command's own words in its place.
  subject?: string;
  command?: string;
  state: StepState;
  startedAt: string;
  endedAt?: string;
  output?: string;
  // The size the output had, and where in it the middle was left out. A
  // cut with no output is of an output that is no longer kept.
  outputCut?: { at?: number; bytes: number };
  exitCode?: number;
}

export type WorkState = "running" | "waiting" | "done" | "failed" | "stopped";

export interface Work {
  id: string;
  // The name the bot gave it.
  name?: string;
  state: WorkState;
  startedAt: string;
  endedAt?: string;
  // The person asked to stop it, and it has not ended.
  stopping?: boolean;
  // When the engine last sent something.
  newsAt?: string;
  // How many are done of how many, where the bot said.
  progress?: { done: number; count: number };
}

const TITLES: Record<WorkState, Word> = {
  running: "work.working",
  waiting: "work.waiting",
  done: "work.done",
  failed: "work.failed",
  stopped: "work.stopped",
};

// What a work is called: its name, or else how it stands.
export const workTitle = (work: Pick<Work, "name" | "state">, say: Say) =>
  work.name || say(TITLES[work.state]);

// The newest steps a card shows.
export const CARD_STEPS = 5;
// With nothing from the engine this long, a card says so.
export const QUIET_AFTER = 3 * 60_000;
// How long an ended work stays among a list's rows.
export const LISTED_FOR = 60 * 60_000;

const KIND_WORDS: Record<string, Word> = {
  read: "step.read",
  edit: "step.edit",
  create: "step.create",
  search: "step.search",
  command: "step.command",
  fetch: "step.fetch",
  webSearch: "step.webSearch",
  subagent: "step.subagent",
  skill: "step.skill",
};

// A file is said by its name and a web page by its host.
function shortened(kind: string, subject: string) {
  if (kind === "read" || kind === "edit" || kind === "create")
    return subject.split(/[/\\]/).filter(Boolean).pop() ?? subject;
  if (kind === "fetch") {
    try {
      return new URL(subject).host || subject;
    } catch {
      return subject;
    }
  }
  return subject;
}

// A step in a person's words: what it is, and what it acts on.
export function stepText(
  step: WorkStep,
  say: Say,
): { title: string; target?: string } {
  const kind = step.kind ?? "";
  const word = KIND_WORDS[kind];
  const acted = step.command || step.subject;
  const target = acted ? shortened(kind, acted) : undefined;
  if (step.label) return { title: step.label, target };
  if (word) return { title: say(word), target };
  return {
    title: step.title || step.name || say("work.working"),
    target,
  };
}

export function duration(ms: number, say: Say) {
  const seconds = Math.max(0, Math.floor(ms / 1000));
  if (seconds < 60) return say("work.seconds", { seconds });
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) {
    const rest = seconds % 60;
    const said = say("work.minutes", { minutes });
    return rest ? `${said} ${say("work.seconds", { seconds: rest })}` : said;
  }
  const rest = minutes % 60;
  const said = say("work.hours", { hours: Math.floor(minutes / 60) });
  return rest ? `${said} ${say("work.minutes", { minutes: rest })}` : said;
}

export function lasted(
  from: { startedAt: string; endedAt?: string },
  now: number,
) {
  return (
    (from.endedAt ? Date.parse(from.endedAt) : now) - Date.parse(from.startedAt)
  );
}

// The rows a list shows of one bot's works: the one in hand, those that
// wait, and those that ended within the last hour, which stand last.
export function listedWorks(works: readonly Work[], now: number) {
  const open = (work: Work) =>
    work.state === "running" || work.state === "waiting";
  return works
    .filter(
      (work) =>
        open(work) ||
        (!!work.endedAt && now - Date.parse(work.endedAt) < LISTED_FOR),
    )
    .sort((a, b) => Number(open(b)) - Number(open(a)));
}

// The number beside a work, which is the number of rows it opens. With
// one running and no other there is none.
export function rowCount(listed: readonly Work[]) {
  if (listed.length === 1 && listed[0].state === "running") return 0;
  return listed.length;
}

// The time now, read again each second while something counts, and each
// minute while only an ended work waits to leave a list.
export function useNow(ticking: boolean, waiting = false) {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (!ticking && !waiting) return;
    const read = () => setNow(Date.now());
    read();
    const every = setInterval(read, ticking ? 1000 : 60_000);
    return () => clearInterval(every);
  }, [ticking, waiting]);
  return now;
}
