import type { ComponentProps, ReactNode } from "react";

import { type Reference, splitReferences } from "../lib/references";
import { cn } from "../lib/class-names";

/** The look of a page's chip and a mention's, shared by both apps. */
export function referenceChipClass(kind: Reference["kind"]) {
  return cn(
    "mx-0.5 inline rounded px-1.5 py-0.5 font-medium",
    kind === "node"
      ? "bg-primary/10 text-primary"
      : "bg-violet-500/10 text-violet-700 dark:text-violet-300",
  );
}

/** What a chip says: `# name` for a page, `@name` for someone. */
export const chipLabel = (kind: Reference["kind"], name: string) =>
  kind === "node" ? `# ${name}` : `@${name}`;

/** A reference drawn as a chip, a button where it opens something. */
export function ReferenceChip({
  kind,
  name,
  onClick,
  className,
  ...props
}: {
  kind: Reference["kind"];
  name: string;
  onClick?: () => void;
} & Omit<ComponentProps<"span">, "onClick" | "children">) {
  const label = chipLabel(kind, name);
  return onClick ? (
    <button
      type="button"
      onClick={onClick}
      className={cn(referenceChipClass(kind), "hover:underline", className)}
    >
      {label}
    </button>
  ) : (
    <span className={cn(referenceChipClass(kind), className)} {...props}>
      {label}
    </span>
  );
}

/**
 * A text whose references are drawn as chips by chip, and whose other
 * runs stay the text they are, line breaks kept.
 */
export function ReferenceText({
  text,
  chip,
  className,
}: {
  text: string;
  chip: (reference: Reference) => ReactNode;
  className?: string;
}) {
  return (
    <span className={cn("break-words whitespace-pre-wrap", className)}>
      {splitReferences(text).map((part, at) =>
        typeof part === "string" ? (
          <span key={at}>{part}</span>
        ) : (
          <span key={at}>{chip(part)}</span>
        ),
      )}
    </span>
  );
}
