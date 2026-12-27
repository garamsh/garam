// Reading of a word's JSON as spec 10.1 says, which JSON.parse alone
// does not: it takes a repeated name and half a character.
import { wellFormed } from "./shape";
import { refuse } from "./refusal";

const MAX_DEPTH = 10_000;

const token = /"(?:[^"\\]|\\.)*"|[{}[\]:]/g;

/**
 * Parses JSON that repeats no name at any depth, holds no ill-formed
 * Unicode, starts with no byte order mark and nests no deeper than
 * 10,000 levels, or refuses it with `word`.
 */
export function parseStrict(bytes: Uint8Array): unknown {
  let text: string;
  let value: unknown;
  try {
    const decoder = new TextDecoder("utf-8", {
      fatal: true,
      ignoreBOM: true,
    });
    text = decoder.decode(bytes);
    value = JSON.parse(text);
  } catch {
    return refuse("word");
  }
  // The text is JSON, so only what names and strings it has is left.
  const open: (Set<string> | null)[] = [];
  let last: string | undefined;
  for (const [found] of text.matchAll(token)) {
    if (found === "{" || found === "[") {
      open.push(found === "{" ? new Set() : null);
      if (open.length > MAX_DEPTH) refuse("word");
    } else if (found === "}" || found === "]") {
      open.pop();
    } else if (found === ":") {
      const names = open[open.length - 1];
      if (!names || last === undefined || names.has(last)) refuse("word");
      names.add(last);
    } else {
      last = JSON.parse(found) as string;
      if (!wellFormed(last)) refuse("word");
    }
  }
  return value;
}
