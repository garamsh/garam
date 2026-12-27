// The words an envelope says (spec 10): who may say each, in which
// class, and reading and writing one.
import { toBase64, utf8, type Bytes } from "./bytes";
import { hosts, type Device } from "./device";
import { parseStrict } from "./json";
import { refuse, type Reason } from "./refusal";
import { DATA, randomId } from "./word-data";

/**
 * How garam and the recipient treat an envelope: `kept` arrives once,
 * `live` is worth something now, and of `latest` only the newest
 * counts.
 */
export type Class = "kept" | "live" | "latest";

/** The most bytes of a word. */
export const MAX_WORD = 65536 - 4;

/** What an opened envelope says. */
export type Word = {
  word: string;
  id: string;
  /** The ID of the word this one answers. */
  answers?: string;
  /** Up to which all of the other device's kept numbers came. */
  received: number;
  /** The lowest kept number the sender still keeps. */
  oldest: number;
  /** By the name; checked against its shape as it was read. */
  data?: Record<string, unknown>;
};

type Way = (from: Device, to: Device) => boolean;

const views = (role: string) => role === "viewer" || role === "both";
const toHost: Way = (from, to) => views(from.role) && hosts(to.role);
const toViewer: Way = (from, to) => toHost(to, from);
const between: Way = (from, to) =>
  from.kind === "pc" && to.kind === "pc" && hosts(from.role) && hosts(to.role);
const either: Way = (from, to) =>
  toHost(from, to) || toViewer(from, to) || between(from, to);
const byBrowser: Way = (from, to) =>
  from.kind === "browser" && toHost(from, to);
const fromHost: Way = (from, to) => toViewer(from, to) || between(from, to);

// Whether a word names one that it answers.
type Answers = "never" | "may" | "must";

type Rule = [Class, Way, Answers];

const WORDS: Record<string, Rule> = {
  "chat.write": ["kept", toHost, "never"],
  "chat.take_back": ["kept", toHost, "never"],
  "card.answer": ["kept", toHost, "never"],
  erased: ["kept", toHost, "never"],
  "view.get": ["live", toHost, "never"],
  "view.open": ["live", toHost, "never"],
  "chat.get": ["live", toHost, "never"],
  "chat.open": ["live", toHost, "never"],
  "chat.read": ["live", toHost, "never"],
  "message.get": ["live", toHost, "never"],
  "steps.get": ["live", toHost, "never"],
  "work.stop": ["live", toHost, "never"],
  "send.open": ["live", toHost, "never"],
  "send.answer": ["live", toHost, "never"],
  opened: ["latest", byBrowser, "never"],
  receipt: ["kept", fromHost, "must"],
  news: ["kept", toViewer, "never"],
  "list.confirmed": ["kept", fromHost, "never"],
  taken_back: ["kept", fromHost, "never"],
  view: ["live", toViewer, "may"],
  "chat.page": ["live", toViewer, "may"],
  "message.part": ["live", toViewer, "must"],
  steps: ["live", toViewer, "may"],
  "work.stopped": ["live", toViewer, "must"],
  "send.value": ["live", toViewer, "must"],
  "send.result": ["live", toViewer, "must"],
  refused: ["live", toViewer, "must"],
  erase: ["latest", toViewer, "never"],
  letter: ["kept", between, "never"],
  names: ["kept", between, "never"],
  resend: ["live", either, "never"],
  ack: ["live", either, "never"],
};

/** A word as it was read, or why it may not be acted on. */
export type ReadWord = {
  /** There where it could be read, so that a receipt can name it. */
  id?: string;
  /** The kept numbers it names, also where it may not be acted on. */
  marks?: { received: number; oldest: number };
} & ({ word: Word; refused?: never } | { word?: never; refused: Reason });

/**
 * Reads a word as spec 10.1 says, and refuses one `from` may not say to
 * `to` in an envelope of `kind`, or whose data has another shape.
 */
export function readWord(
  body: Uint8Array,
  kind: string,
  from: Device,
  to: Device,
): ReadWord {
  let parsed: unknown;
  try {
    parsed = parseStrict(body);
  } catch {
    return { refused: "word" };
  }
  if (typeof parsed !== "object" || !parsed || Array.isArray(parsed)) {
    return { refused: "word" };
  }
  const w = parsed as Record<string, unknown>;
  const has = (name: string) => Object.hasOwn(w, name);
  const id = has("id") && randomId(w.id) ? (w.id as string) : undefined;
  const count = (v: unknown, least: number) =>
    Number.isSafeInteger(v) && (v as number) >= least;
  if (
    typeof w.word !== "string" ||
    id === undefined ||
    !has("received") ||
    !count(w.received, 0) ||
    !has("oldest") ||
    !count(w.oldest, 1) ||
    (has("answers") && !randomId(w.answers))
  ) {
    return { id, refused: "word" };
  }
  const data = has("data") ? w.data : undefined;
  if (data === null) return { id, refused: "word" };
  const marks = w as Word;
  if (!Object.hasOwn(WORDS, w.word)) {
    return { id, marks, refused: "unknown_word" };
  }
  const [wanted, way, answers] = WORDS[w.word];
  const shape = Object.hasOwn(DATA, w.word)
    ? DATA[w.word as keyof typeof DATA]
    : undefined;
  const answered = has("answers");
  if (
    wanted !== kind ||
    !way(from, to) ||
    (answered ? answers === "never" : answers === "must") ||
    (shape ? data === undefined || !shape(data) : data !== undefined)
  ) {
    return { id, marks, refused: "word" };
  }
  return { id, marks, word: w as Word };
}

/** Writes a new word, with an ID of its own and no kept numbers. */
export function newWord(
  name: string,
  data?: Record<string, unknown>,
  answers?: string,
): Word {
  const id = toBase64(crypto.getRandomValues(new Uint8Array(16)));
  return { word: name, id, answers, received: 0, oldest: 1, data };
}

/** A word as it is sealed. */
export function writeWord(word: Word): Bytes {
  const written = utf8(JSON.stringify(word));
  if (written.length > MAX_WORD) refuse("size");
  // Half a character is refused here, before a number is spent on it.
  parseStrict(written);
  return written;
}
