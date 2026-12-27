import type { ReactNode } from "react";

import { cn } from "../lib/class-names";

/** What a person can be. Away is drawn as online. */
export type PersonStatus = "online" | "away" | "offline";

/** What a bot can be: what a person can, or at work. */
export type BotStatus = PersonStatus | "working";

// Only a bot is ever at work. A status that is not known draws nothing.
type Who =
  | { kind: "person"; status?: PersonStatus | null }
  | { kind: "bot"; status?: BotStatus | null };

/** The ring's thickness, in pixels. */
const RING = 2;

// The mark grows with the face it sits on: the largest face, in pixels,
// each size serves, and the mark's own size.
const SIZES = [
  { face: 24, className: "size-2", size: 8 },
  { face: 36, className: "size-2.5", size: 10 },
  { face: 48, className: "size-3", size: 12 },
  { face: Infinity, className: "size-4", size: 16 },
];

// The mark in a line of text, with no face.
const INLINE = SIZES[2];

/**
 * Whether someone is online, at work or offline. `label` says it in
 * words, which the colour alone does not. `face` is the size of the face
 * it sits on; without it the mark stands in a line of text.
 *
 * The ground behind it is the page's background; a surface of another
 * colour sets `--status-surface`.
 */
export function StatusMark({
  status,
  label,
  face,
  className,
}: Who & { label: string; face?: number; className?: string }) {
  if (!status) return null;
  const mark = face === undefined ? INLINE : SIZES.find((s) => face <= s.face)!;
  const shown = status === "away" ? "online" : status;
  return (
    <span
      data-slot="status-mark"
      data-status={shown}
      role="img"
      aria-label={label}
      className={cn(
        "block shrink-0 rounded-full",
        mark.className,
        shown === "online" && "bg-ok",
        shown === "offline" && "bg-input",
        shown === "working" &&
          "bg-[color:var(--status-surface,var(--background))]",
        className,
      )}
    >
      {shown === "working" && (
        // Three fifths of the ring are solid; it turns unless the
        // reader asked for less motion.
        <svg
          aria-hidden
          viewBox={`0 0 ${mark.size} ${mark.size}`}
          fill="none"
          strokeWidth={RING}
          className="size-full -rotate-90 animate-spin motion-reduce:animate-none"
        >
          <circle
            className="stroke-info/28"
            cx={mark.size / 2}
            cy={mark.size / 2}
            r={(mark.size - RING) / 2}
          />
          <circle
            className="stroke-info"
            cx={mark.size / 2}
            cy={mark.size / 2}
            r={(mark.size - RING) / 2}
            pathLength={100}
            strokeDasharray="62 38"
          />
        </svg>
      )}
    </span>
  );
}

/**
 * A face with its status mark on its lower corner. `size` is the face's,
 * in pixels, and `children` draws the face at that size.
 */
export function StatusFace({
  size,
  children,
  className,
  ...mark
}: Who & {
  size: number;
  label: string;
  children: ReactNode;
  className?: string;
}) {
  return (
    <span className={cn("relative inline-flex shrink-0", className)}>
      {children}
      <StatusMark
        {...mark}
        face={size}
        className="absolute -right-0.5 -bottom-0.5 outline-2 outline-[color:var(--status-surface,var(--background))]"
      />
    </span>
  );
}
