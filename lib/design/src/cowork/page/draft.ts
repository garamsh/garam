// A person's writing the server has not taken, as a record kept on
// their computer holds it, and how it goes back onto the page as read
// later (garam-server ADR-0440). The record holds the new words and
// digests of what stood around them, never a saved line as text.
import {
  commonLines,
  fromMarkdown,
  rereadMarkdown,
  toMarkdown,
} from "../editor/markdown";
import type { Block, Page } from "../port/model";
import type { Change } from "./rebase";

type Text = Pick<Page, "title" | "blocks">;
type Titled = (id: string) => string;

// Lines of the page as it was read, by their digest and their number.
interface Lines {
  digest: string;
  count: number;
}

// One stretch of lines the person wrote over lines of the page.
export interface Run {
  lines: string[];
  // The lines it replaces, none for an insertion, and where they stood.
  old: Lines;
  at: number;
  // The lines it replaces as the write then out would have left them,
  // where that is something else.
  sent?: Lines;
  // The line before and the line after, which neither the person nor
  // that write changed, or the page's start or end.
  before: string;
  after: string;
}

export interface Draft {
  title?: { text: string; read: string; sent?: string };
  runs: Run[];
}

export interface PutBack {
  // What to write over the page.
  change: Change;
  // The writing that has no place on the page, to be shown to the person.
  left: { title?: string; lines?: string[] } | null;
}

const START = "start";
const END = "end";

// A line as it is compared: the number of a numbered list and the title
// a link to a page shows both change without anyone writing the line.
const said = (line: string) =>
  line
    .replace(/\r/g, "")
    .replace(/^\d+[.)](\s)/, "0.$1")
    .replace(/^\[[^[\]\n]*\](\(node:[^()\s]+\))$/, "[]$1");

async function digest(text: unknown): Promise<string> {
  const bytes = new TextEncoder().encode(JSON.stringify(text));
  const hash = await crypto.subtle.digest("SHA-256", bytes);
  return Array.from(new Uint8Array(hash), (b) =>
    b.toString(16).padStart(2, "0"),
  ).join("");
}

// The lines of a body as it is sent and read again, so a block written
// as several lines is the same lines before and after the server has it.
const linesOf = (blocks: Block[], title: Titled): string[] =>
  fromMarkdown(toMarkdown(blocks, title), "").map((b) => b.source!.markdown);

const linesDigest = async (lines: string[]): Promise<Lines> => ({
  digest: await digest(lines.map(said)),
  count: lines.length,
});

const lineAt = (lines: string[], at: number): Promise<string> =>
  at < 0
    ? Promise.resolve(START)
    : at >= lines.length
      ? Promise.resolve(END)
      : digest(said(lines[at]));

async function runsOf(
  read: string[],
  mine: string[],
  sent: string[],
): Promise<Run[]> {
  const keys = read.map(said);
  const kept = commonLines(keys, mine.map(said));
  const out = commonLines(keys, sent.map(said));
  // The lines nobody changed, between which the changed ones lie.
  const anchors = keys
    .map((_, i) => i)
    .filter((i) => kept.has(i) && out.has(i))
    .map((i) => ({ read: i, mine: kept.get(i)!, sent: out.get(i)! }));
  anchors.push({ read: read.length, mine: mine.length, sent: sent.length });
  const runs: Run[] = [];
  let last = { read: -1, mine: -1, sent: -1 };
  for (const next of anchors) {
    const old = read.slice(last.read + 1, next.read);
    const made = mine.slice(last.mine + 1, next.mine);
    const gone = sent.slice(last.sent + 1, next.sent);
    const [was, is, would] = [old, made, gone].map((lines) =>
      JSON.stringify(lines.map(said)),
    );
    // Taken back to what was read while the other words were on their
    // way, it still has to be written where they arrived.
    if (is !== was || is !== would)
      runs.push({
        lines: made,
        old: await linesDigest(old),
        at: last.read + 1,
        ...(would !== was && { sent: await linesDigest(gone) }),
        before: await lineAt(read, last.read),
        after: await lineAt(read, next.read),
      });
    last = next;
  }
  return runs;
}

// What `mine` changes of the page `read`, while the change `out` to it
// is on its way. Null where there is nothing the server has to be told.
export async function draftOf(
  read: Text,
  mine: Text,
  out: Change | null,
  title: Titled,
): Promise<Draft | null> {
  const sent = { ...read, ...out };
  const [was, is, would] = [read, mine, sent].map((t) => t.title.trim());
  const draft: Draft = {
    ...((is !== was || is !== would) && {
      title: {
        text: mine.title,
        read: await digest(was),
        ...(would !== was && { sent: await digest(would) }),
      },
    }),
    runs: await runsOf(
      linesOf(read.blocks, title),
      linesOf(mine.blocks, title),
      linesOf(sent.blocks, title),
    ),
  };
  return draft.title || draft.runs.length ? draft : null;
}

// Where a run goes on a page: the lines of it that it takes the place
// of. "done" where its own lines already stand there, null where it has
// no place or more than one.
type Place = { from: number; to: number } | "done" | null;

async function placeOf(
  run: Run,
  page: string[],
  same: boolean,
): Promise<Place> {
  const stands = async (from: number, lines: Lines) =>
    from >= 0 &&
    from + lines.count <= page.length &&
    (await lineAt(page, from - 1)) === run.before &&
    (await lineAt(page, from + lines.count)) === run.after &&
    (await linesDigest(page.slice(from, from + lines.count))).digest ===
      lines.digest;
  // The page is the one the run was made over.
  if (same)
    return (await stands(run.at, run.old))
      ? { from: run.at, to: run.at + run.old.count }
      : null;
  const made = await linesDigest(run.lines);
  let done = 0;
  const found = new Map<string, { from: number; to: number }>();
  for (let from = 0; from <= page.length; from++) {
    if (await stands(from, made)) done++;
    for (const lines of [run.old, run.sent])
      if (lines && (await stands(from, lines)))
        found.set(`${from} ${lines.count}`, { from, to: from + lines.count });
  }
  if (done === 1) return "done";
  return found.size === 1 ? [...found.values()][0] : null;
}

// Puts `draft`, made over the version `version` of a page, onto the page
// as read now. The body goes back whole or not at all, so a line moved
// is never doubled or lost, and nothing writes over a line that changed.
export async function putBack(
  draft: Draft,
  version: number,
  page: Page,
  title: Titled,
  by: string,
): Promise<PutBack> {
  const change: Change = {};
  const left: NonNullable<PutBack["left"]> = {};
  if (draft.title) {
    const { text, read, sent } = draft.title;
    if (text.trim() !== page.title.trim()) {
      const now = await digest(page.title.trim());
      if (now === read || now === sent) change.title = text;
      else left.title = text;
    }
  }
  const lines = linesOf(page.blocks, title);
  const places: { run: Run; from: number; to: number }[] = [];
  let lost = false;
  for (const run of draft.runs) {
    const place = await placeOf(run, lines, page.version === version);
    if (place === null) lost = true;
    else if (place !== "done") places.push({ run, ...place });
  }
  places.sort((a, b) => a.from - b.from || a.to - b.to);
  if (places.some((p, i) => i > 0 && p.from < places[i - 1].to)) lost = true;
  if (lost) left.lines = draft.runs.flatMap((r) => r.lines);
  else if (places.length) {
    const next = [...lines];
    for (const { run, from, to } of places.toReversed())
      next.splice(from, to - from, ...run.lines);
    if (next.map(said).join("\n") !== lines.map(said).join("\n"))
      change.blocks = rereadMarkdown(next.join("\n"), page.blocks, title, by);
  }
  return { change, left: left.title !== undefined || left.lines ? left : null };
}
