import type { AnsweredLook } from "../../lib/bot-look";
import type { Party, TaskButton } from "../port/model";

// A task its assignee has a bot of their own do (ADR-0398), as
// `CoworkErrand` of the API has it, with times in milliseconds.

export interface ErrandPerson {
  id: string;
  name: string;
  // The bot's, as it was when it was picked.
  look?: AnsweredLook | null;
}

export type ErrandState =
  "waiting" | "working" | "asking" | "stopped" | "given";

export type ErrandPress = "let" | "start_over";

export interface ErrandReader {
  kind: "person" | "team" | "organization" | "link";
  id?: string;
  // Empty where none is kept.
  name?: string;
}

export interface ErrandHandBack {
  // Empty where it did nothing.
  done: string;
  left: string;
  why: string;
}

export interface ErrandAnswer {
  by: ErrandPerson;
  at: number;
  press?: ErrandPress;
  button?: number;
  label?: string;
  words?: string;
}

export interface ErrandQuestion {
  id: string;
  kind: "question" | "read" | "readers" | "copy" | "handed_back";
  by: ErrandPerson;
  at: number;
  // Whether it is open and the caller may answer it now.
  yours: boolean;
  text?: string;
  buttons?: TaskButton[];
  // The title is empty where the owner may not read the page any more.
  pages?: { id: string; title: string; unreadable?: boolean }[];
  // Empty where nobody new would come to read, and absent where they are
  // too many to name.
  readers?: ErrandReader[];
  // garam's own buttons the owner may press now; absent where the server
  // does not say.
  presses?: ErrandPress[];
  skill?: string;
  length?: number;
  handedBack?: ErrandHandBack;
  answer?: ErrandAnswer;
}

export interface Errand {
  id: string;
  bot: Party | ErrandPerson;
  owner: Party | ErrandPerson;
  state: ErrandState;
  since?: number;
  run?: number;
  question?: ErrandQuestion;
}

// Exactly one of the three, as `ErrandAnswerDraft` of the API.
export type ErrandAnswerDraft =
  { press: ErrandPress } | { button: number } | { words: string };

export type ErrandBotStatus = "online" | "working" | "offline";

// One of the person's own bots, as a task can be given to it.
export interface AssignBot {
  id: string;
  name: string;
  // The id its face is drawn from, where it is not `id`.
  face?: string;
  // The look it is drawn with where this app keeps none for it.
  look?: AnsweredLook | null;
  // Its PC's name or what it is for, under its name, where known.
  line?: string;
  // Absent where it is not told; no mark is drawn then.
  status?: ErrandBotStatus;
  // Why it cannot be picked: it is switched off, the engine it runs on
  // takes no task yet, or what its PC says of it, as the app puts it.
  // A bot whose PC is off can be picked.
  unavailable?:
    | { why: "off" }
    | { why: "engine"; engine: string }
    | { why: "pc"; said: string };
}
