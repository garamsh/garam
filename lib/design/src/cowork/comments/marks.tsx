import {
  type MouseEvent,
  type ReactNode,
  useCallback,
  useLayoutEffect,
  useState,
} from "react";

import { cn } from "../../lib/class-names";
import { rangeOf } from "../editor/caret";
import type { Drawn } from "../editor/places";

// Where the words of each conversation are drawn, by its ID, and where
// they start in the body.
export type Marked = Map<string, { start: number; drawn: Drawn[] }>;

// The line of the page the first of some words are in.
export const lineOf = (root: HTMLElement, drawn: Drawn[]) =>
  drawn.length
    ? root.querySelector<HTMLElement>(
        `[data-block="${drawn[0].block}"] [data-marks]`,
      )
    : null;

export const boxesOf = (root: HTMLElement, drawn: Drawn[]): DOMRect[] =>
  drawn.flatMap((d) => {
    const line = lineOf(root, [d]);
    if (!line) return [];
    return [...rangeOf(line, d.from, d.to).getClientRects()].filter(
      (r) => r.width > 0,
    );
  });

// Underlines the words of the open conversations over the lines of a
// page, which are left as they are: the marks are drawn beside them and
// take no press of their own. A press on the words opens the
// conversation that starts nearest before it.
export function CommentMarks({
  marked,
  active,
  press,
  rootRef,
  children,
}: {
  marked: Marked;
  // The one whose window is open.
  active?: string;
  press: (id: string) => void;
  rootRef: (root: HTMLElement | null) => void;
  children: ReactNode;
}) {
  const [root, setRoot] = useState<HTMLDivElement | null>(null);
  const [over, setOver] = useState<HTMLDivElement | null>(null);
  const hold = useCallback(
    (node: HTMLDivElement | null) => {
      setRoot(node);
      rootRef(node);
    },
    [rootRef],
  );

  const draw = useCallback(() => {
    if (!root || !over) return;
    const from = root.getBoundingClientRect();
    over.replaceChildren(
      ...[...marked].flatMap(([id, { drawn }]) =>
        boxesOf(root, drawn).map((box) => {
          const mark = document.createElement("span");
          mark.dataset.commentMark = id;
          mark.className = cn(
            "absolute border-b-2 border-warn/60",
            id === active ? "bg-warn/25" : "bg-warn/10",
          );
          mark.style.left = `${box.left - from.left}px`;
          mark.style.top = `${box.top - from.top}px`;
          mark.style.width = `${box.width}px`;
          mark.style.height = `${box.height}px`;
          return mark;
        }),
      ),
    );
  }, [root, over, marked, active]);
  // The words move with every change of the lines around them.
  useLayoutEffect(draw);
  useLayoutEffect(() => {
    if (!root) return;
    const sizes = new ResizeObserver(draw);
    sizes.observe(root);
    return () => sizes.disconnect();
  }, [root, draw]);

  const pressed = (e: MouseEvent<HTMLDivElement>) => {
    const at = e.target as HTMLElement;
    // A link goes where it points, and words being chosen are no press.
    if (!root || at.closest("a, button, input, label")) return;
    if (!at.closest("[data-block]") || getSelection()?.isCollapsed === false)
      return;
    const under = [...marked]
      .filter(([, { drawn }]) =>
        boxesOf(root, drawn).some(
          (b) =>
            b.left <= e.clientX &&
            e.clientX <= b.right &&
            b.top <= e.clientY &&
            e.clientY <= b.bottom,
        ),
      )
      .sort(([, a], [, b]) => b.start - a.start);
    if (under.length) press(under[0][0]);
  };

  return (
    <div ref={hold} onClick={pressed} className="relative">
      <div
        ref={setOver}
        aria-hidden
        className="pointer-events-none absolute inset-0"
      />
      {children}
    </div>
  );
}
