// The characters of a text that take no place or turn what is around
// them, so that a screen can draw a mark where each stands. The phone's
// garam-mobile/lib/home/hidden_marks.dart has the same rule.

/** A piece of a text, or the mark that stands for one character of it. */
export type Piece = { text: string; mark: boolean };

const HIDDEN = /[\p{Cc}\p{Cf}\p{Zl}\p{Zp}\p{Default_Ignorable_Code_Point}]/u;
const PICTOGRAPH = /\p{Extended_Pictographic}/u;
const JOINER = "\u200d";
const TEXT_FORM = "\ufe0e";
const EMOJI_FORM = "\ufe0f";
const KEYCAP = "\u20e3";

// Whether the character at `at` of a cluster is a part of an emoji: the
// joiner between two pictures, or what says how one is drawn.
function ofEmoji(cluster: string[], at: number): boolean {
  const code = cluster[at];
  if (code === TEXT_FORM || code === EMOJI_FORM) {
    return (
      at > 0 &&
      (PICTOGRAPH.test(cluster[at - 1]) ||
        cluster.slice(at + 1).includes(KEYCAP))
    );
  }
  return (
    code === JOINER &&
    at + 1 < cluster.length &&
    PICTOGRAPH.test(cluster[at + 1])
  );
}

/**
 * The text in its order, each hidden character a mark that names it.
 * Where lines is false a line break is hidden too.
 */
export function marked(text: string, lines = true): Piece[] {
  const pieces: Piece[] = [];
  let plain = "";
  const end = () => {
    if (plain) pieces.push({ text: plain, mark: false });
    plain = "";
  };
  for (const { segment } of new Intl.Segmenter().segment(text)) {
    const cluster = Array.from(segment);
    cluster.forEach((one, at) => {
      const breaks =
        one === "\n" ||
        one === "\t" ||
        (one === "\r" && cluster[at + 1] === "\n");
      if (!HIDDEN.test(one) || (lines && breaks) || ofEmoji(cluster, at)) {
        plain += one;
        return;
      }
      end();
      const name = one.codePointAt(0)!.toString(16).toUpperCase();
      pieces.push({ text: `[U+${name.padStart(4, "0")}]`, mark: true });
    });
  }
  end();
  return pieces;
}

/** Whether a text holds a hidden character. */
export const hides = (text: string, lines = true) =>
  marked(text, lines).some((piece) => piece.mark);

/** The text with each mark written out, for a text inside a sentence. */
export const written = (text: string) =>
  marked(text, false)
    .map((piece) => piece.text)
    .join("");
