// What a Cowork body refers to (ADR-0298). A reference is a
// markdown link, so a bot reads it as text: `[name](node:<id>)` links
// the node <id> and `[@name](person:<id>)` mentions <id>, a GRN in an
// organization and a participant of the hub on the PC. The editors write
// it from `#` and `@`; `# ` at the start of a line stays a heading.

/** A node a body links, or someone it mentions, with the text written. */
export interface Reference {
  kind: "node" | "person";
  id: string;
  name: string;
}

const REFERENCE = /\[(@?)([^\]\n]*)\]\((node|person):([^)\s]+)\)/g;

/** A text cut into its plain runs and the references between them. */
export function splitReferences(text: string): (string | Reference)[] {
  const out: (string | Reference)[] = [];
  let at = 0;
  for (const m of text.matchAll(REFERENCE)) {
    const start = m.index ?? 0;
    if (start > at) out.push(text.slice(at, start));
    out.push({
      kind: m[3] as Reference["kind"],
      id: m[4],
      name: m[3] === "person" ? m[2] : `${m[1]}${m[2]}`,
    });
    at = start + m[0].length;
  }
  if (at < text.length) out.push(text.slice(at));
  return out;
}

// What a name loses as a link's text: what would end the text or the
// line.
const linkText = (name: string) =>
  name.replace(/[[\]\r]/g, "").replace(/\n/g, " ");

/** The markdown that links the node id named name. */
export const linkTo = (name: string, id: string) =>
  `[${linkText(name)}](node:${id})`;

/** The markdown that mentions the person or bot id named name. */
export const mentionOf = (name: string, id: string) =>
  `[@${linkText(name)}](person:${id})`;

/** A `#` or `@` being typed: where it stands and what follows it. */
export interface Trigger {
  kind: "#" | "@";
  // The index of the # or the @.
  start: number;
  query: string;
}

// The # or @ just before the caret, after the start, a space or a
// bracket, and what is typed after it up to the caret.
const TYPED = /(^|[\s(])([#@])([^\s#@[\]()]*)$/;

/**
 * The trigger the text holds just before the caret, if any. A `#` at the
 * start of a line opens the picker only once a letter follows it, so
 * `# ` there stays a markdown heading.
 */
export function triggerAt(text: string, caret: number): Trigger | undefined {
  const before = text.slice(0, caret);
  const m = TYPED.exec(before);
  if (!m) return undefined;
  const start = before.length - m[3].length - 1;
  const lineStart = start === 0 || before[start - 1] === "\n";
  if (m[2] === "#" && lineStart && m[3] === "") return undefined;
  return { kind: m[2] as Trigger["kind"], start, query: m[3] };
}

/**
 * Puts markup where the trigger stood, up to the caret, with a space
 * after it where none follows, and answers the text and where the caret
 * goes.
 */
export function putReference(
  text: string,
  trigger: Trigger,
  caret: number,
  markup: string,
): { text: string; caret: number } {
  const rest = text.slice(caret);
  const head = `${text.slice(0, trigger.start)}${markup}${/^\s/.test(rest) ? "" : " "}`;
  return { text: `${head}${rest}`, caret: head.length };
}
