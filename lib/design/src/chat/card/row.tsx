import type { ReactNode } from "react";

import { cn } from "../../lib/utils";
import { Button } from "../../ui/button";

// The box of a card. Every kind is drawn in it.
export const cardBox =
  "w-fit max-w-full min-w-0 rounded-2xl border bg-card px-4 py-0.5 text-read leading-chat";

// The button of a card's row.
export const cardButton =
  "h-8.5 rounded-row border-foreground/16 px-3.25 text-sm leading-none font-choice max-md:h-10";

/**
 * One target of a card: its mark, what garam says of it, and the button
 * that takes it.
 */
export function CardRow({
  mark,
  name,
  nameId,
  tag,
  summary,
  clip = false,
  below,
  button,
}: {
  mark: ReactNode;
  name: string;
  nameId: string;
  tag?: ReactNode;
  summary?: string;
  // Whether a long summary is cut to one line. What tells one target
  // from another is never cut.
  clip?: boolean;
  below?: ReactNode;
  button?: ReactNode;
}) {
  return (
    <li className="flex min-h-16.5 flex-wrap items-center gap-x-3.5 gap-y-2 border-t py-3 first:border-t-0 *:last:ml-auto">
      <span aria-hidden className="shrink-0">
        {mark}
      </span>
      {/* At large text the button goes below rather than squeeze this. */}
      <div className="flex min-w-32 flex-1 flex-col">
        <p className="flex flex-wrap items-center gap-x-2 text-sm leading-5.25 font-semibold">
          <bdi id={nameId} className="min-w-0 wrap-anywhere">
            {name}
          </bdi>
          {tag}
        </p>
        {summary && (
          <p
            title={clip ? summary : undefined}
            className={cn(
              "text-xs leading-4.75 text-muted-foreground",
              clip ? "truncate" : "wrap-anywhere",
            )}
          >
            <bdi>{summary}</bdi>
          </p>
        )}
        {below}
      </div>
      {button}
    </li>
  );
}

export function CardTile({ children }: { children: ReactNode }) {
  return (
    <span className="flex size-9 items-center justify-center rounded-send border text-muted-foreground [&_svg]:size-5">
      {children}
    </span>
  );
}

// A row's button. A screen reader hears it with its target's name.
export function TargetButton({
  target,
  id,
  label,
  disabled,
  press,
}: {
  target: string;
  id: string;
  label: string;
  disabled: boolean;
  press: () => void;
}) {
  return (
    <Button
      id={id}
      type="button"
      variant="outline"
      className={cardButton}
      aria-labelledby={`${id} ${target}`}
      disabled={disabled}
      onClick={press}
    >
      {label}
    </Button>
  );
}
