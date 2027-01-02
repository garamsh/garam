import { marked, type Piece } from "../../lib/hidden-marks";

// The pieces of a text, each run of hidden characters as one mark: a
// text may hold thousands of them.
function runs(text: string, lines: boolean): Piece[] {
  const drawn: Piece[] = [];
  let run: { text: string; times: number }[] = [];
  const end = () => {
    if (run.length > 0)
      drawn.push({
        text: run
          .map((one) => one.text + (one.times > 1 ? `×${one.times}` : ""))
          .join(""),
        mark: true,
      });
    run = [];
  };
  for (const piece of marked(text, lines)) {
    const last = run.at(-1);
    if (!piece.mark) {
      end();
      drawn.push(piece);
    } else if (last?.text === piece.text) last.times += 1;
    else run.push({ text: piece.text, times: 1 });
  }
  end();
  return drawn;
}

/** A text with a mark drawn where hidden characters stand. */
export function Marked({
  text,
  lines = true,
}: {
  text: string;
  lines?: boolean;
}) {
  return runs(text, lines).map((piece, at) =>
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
