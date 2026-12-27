// Reading of a word's JSON as spec 10.1 says, which JSON.parse alone
// does not: it takes a repeated name and half a character.
import { wellFormed } from "./shape";
import { refuse } from "./refusal";

const MAX_DEPTH = 10_000;

// A string, a structural character or a number, whose group holds what
// it has of a fraction or an exponent.
const token = /"(?:[^"\\]|\\.)*"|[{}[\]:]|-?\d+((?:\.\d+)?(?:[eE][+-]?\d+)?)/g;

/**
 * Parses JSON that repeats no name at any depth, holds no ill-formed
 * Unicode, starts with no byte order mark and nests no deeper than
 * 10,000 levels, or refuses it with `word`.
 *
 * A number written with a fraction or an exponent is answered as 0.5,
 * which no member takes: `lib/remote/` reads `1.0` as no integer.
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
  // The text is JSON, so only what names, strings and numbers it has is
  // left.
  const open: (Set<string> | null)[] = [];
  let last: string | undefined;
  let rewritten = "";
  let copied = 0;
  for (const match of text.matchAll(token)) {
    const [found, fraction] = match;
    if (found === "{" || found === "[") {
      open.push(found === "{" ? new Set() : null);
      if (open.length > MAX_DEPTH) refuse("word");
    } else if (found === "}" || found === "]") {
      open.pop();
    } else if (found === ":") {
      const names = open[open.length - 1];
      if (!names || last === undefined || names.has(last)) refuse("word");
      names.add(last);
    } else if (found.startsWith('"')) {
      last = JSON.parse(found) as string;
      if (!wellFormed(last)) refuse("word");
    } else if (fraction) {
      rewritten += `${text.slice(copied, match.index)}0.5`;
      copied = match.index + found.length;
    }
  }
  return copied === 0 ? value : JSON.parse(rewritten + text.slice(copied));
}
