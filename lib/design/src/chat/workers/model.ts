// What the screens of a bot's workers are given (ADR-0505 decision 23).
// An app maps what its core answers into these; a value of a secret has
// no place in any of it.
import type { WorkStep } from "../work";

export type WorkerState =
  | "working"
  | "waiting"
  | "asking"
  | "done"
  | "failed"
  | "stopped"
  | "dismissed";

/**
 * What goes with a state: what a worker waits for, why it failed where
 * garam knows it by name, and who stopped or dismissed it.
 */
export type WorkerWhy =
  | "room"
  | "usage_limit"
  | "sign_in"
  | "stop_switch"
  | "lead_stopped"
  | "copying"
  | "memory"
  | "too_long"
  | "engine"
  | "key_limit"
  | "refused"
  | "person"
  | "lead"
  | "idle";

export interface Worker {
  id: string;
  name: string;
  state: WorkerState;
  why?: WorkerWhy;
  // A failure's reason in the person's language, where garam has no
  // name for it. Never a program's own error text.
  said?: string;
  // The engine it waits to be signed in to, as the person knows it.
  engine?: string;
  // When a usage limit ends, where that is known.
  until?: string;
  // When it came to stand as it does, and how long it had worked then.
  since: string;
  workedMs: number;
  // The size of the unsaved files its dismissal left behind.
  kept?: number;
}

export interface WorkerQuestion {
  id: string;
  text: string;
  asked: string;
  answer?: string;
}

export interface WorkerGiven {
  id: string;
  kind: "secret" | "connector" | "connection";
  name: string;
}

export interface WorkerDetail extends Worker {
  // The work as it was given.
  work: string;
  // In the order they started, as a chat's work has them.
  steps: readonly WorkStep[];
  questions: readonly WorkerQuestion[];
  given: readonly WorkerGiven[];
  result?: string;
}

// A worker whose work is not over: it is listed among the workers and
// can be stopped.
export const atWork = (worker: Worker) =>
  worker.state === "working" ||
  worker.state === "waiting" ||
  worker.state === "asking";

export const workedFor = (worker: Worker, now: number) =>
  worker.workedMs +
  (worker.state === "working" ? now - Date.parse(worker.since) : 0);

// How many of the ended ones a list draws before the rest are asked for.
export const ENDED_SHOWN = 5;
