import { marked } from "../../lib/hidden-marks";

/** A text with a mark drawn where each hidden character stands. */
export function Marked({
  text,
  lines = true,
}: {
  text: string;
  lines?: boolean;
}) {
  return marked(text, lines).map((piece, at) =>
    piece.mark ? (
      <span
        key={at}
        data-hidden-mark
        className="mx-px rounded-sm border px-0.5 font-mono text-[0.8em] font-normal text-muted-foreground"
      >
        {piece.text}
      </span>
    ) : (
      piece.text
    ),
  );
}
