import { Fragment, type ReactNode, type Ref } from "react";

import { useLongPress } from "../hooks/use-long-press";
import { cn } from "../lib/utils";

/**
 * One message as the transcript draws it. The app formats its times and
 * days, in its own words and the reader's zone.
 */
export interface ChatLine {
  id: string;
  // Whether the reader wrote it.
  mine: boolean;
  // The writer's name, drawn over another's message.
  name: string;
  // Who said it, for a screen reader, where the name alone doesn't say.
  said?: string;
  // Another's face, beside their message.
  face?: ReactNode;
  sentAt: string;
  time: string;
  // The time in full, shown under a pointer.
  title?: string;
  // Messages of one dayKey share one day line, which reads day.
  dayKey: string;
  day: string;
  // Whether that day is today, for the reader.
  today?: boolean;
  body: ReactNode;
  // Whether it is the message asked for, which stands out.
  current?: boolean;
  // What stands over the message and under it, and below the whole
  // row, within its item of the list.
  above?: ReactNode;
  under?: ReactNode;
  // The message's ⋯, a button marked data-more that opens its menu. It
  // shows while the message is pointed at or holds the focus; a right
  // click and a long press open it.
  menu?: ReactNode;
  below?: ReactNode;
  // A list item of the app's own that follows this message's.
  after?: ReactNode;
}

/**
 * The messages of a chat, the oldest first: another's on the left, the
 * reader's own in a bubble on the right. A message's time and ⋯ show
 * while it is pointed at or holds the focus; a screen reader always has
 * the time. Each day opens with its date, except where every message is
 * of today.
 */
export function ChatTranscript({
  lines,
  label,
  currentRef,
  direct = false,
}: {
  lines: readonly ChatLine[];
  // What the list is called.
  /** The list's name, where nothing around it already has one. */
  label?: string;
  currentRef?: Ref<HTMLLIElement>;
  // A chat of two, where another's face and name are not drawn: the
  // head says who it is.
  direct?: boolean;
}) {
  const press = useLongPress();
  const dated = lines.some((line) => !line.today);
  return (
    <ol aria-label={label} className="flex flex-col gap-5.5">
      {lines.map((line, at) => {
        const named = !line.mine && !direct;
        const meta = (
          <span
            className={cn(
              "pointer-events-none absolute flex items-center gap-1 whitespace-nowrap opacity-0 group-focus-within/said:pointer-events-auto group-focus-within/said:opacity-100 group-hover/said:pointer-events-auto group-hover/said:opacity-100 has-aria-expanded:pointer-events-auto has-aria-expanded:opacity-100",
              // Beside a bubble, one over the other where a phone has no
              // room for both; over another's words, in the space
              // between messages.
              line.mine
                ? "top-1.5 right-full pr-1 max-md:top-0 max-md:flex-col-reverse max-md:items-end max-md:gap-0"
                : "-top-5.5 right-0 rounded-md bg-background pl-1 [&_[data-more]]:h-5.5 touch:-top-11 touch:[&_[data-more]]:size-11",
            )}
          >
            <time
              dateTime={line.sentAt}
              title={line.title}
              className="text-caption text-muted-foreground"
            >
              {line.time}
            </time>
            {line.menu}
          </span>
        );
        return (
          <Fragment key={line.id}>
            <li
              key={line.id}
              ref={line.current ? currentRef : undefined}
              aria-current={line.current || undefined}
              className="flex flex-col gap-4.5"
            >
              {dated && (at === 0 || lines[at - 1].dayKey !== line.dayKey) && (
                <p className="text-center text-caption text-muted-foreground">
                  {line.day}
                </p>
              )}
              <div className={cn("flex gap-2.5", line.mine && "justify-end")}>
                {named && line.face && (
                  <span aria-hidden className="shrink-0">
                    {line.face}
                  </span>
                )}
                {/* Focusable, so a tap shows what an app lays over it. */}
                <div
                  tabIndex={-1}
                  {...press}
                  className={cn(
                    "group/said relative flex min-w-0 flex-col gap-1 outline-none",
                    !!line.menu &&
                      "touch:select-none touch:[-webkit-touch-callout:none]",
                    line.mine
                      ? "max-w-75 items-end sm:max-w-130"
                      : "flex-1 items-start",
                  )}
                >
                  {line.said && <span className="sr-only">{line.said}</span>}
                  {named && (
                    <p className="-mb-0.5 max-w-full truncate pr-11">
                      <span
                        aria-hidden={line.said ? true : undefined}
                        className="font-name"
                      >
                        {line.name}
                      </span>
                    </p>
                  )}
                  {line.above}
                  {line.mine ? (
                    <div className="relative flex max-w-full min-w-0 justify-end">
                      <div
                        className={cn(
                          "max-w-full min-w-0 rounded-composer bg-muted px-4.25 py-2.75 text-read break-keep wrap-anywhere",
                          line.current && "ring-2 ring-ring",
                        )}
                      >
                        {line.body}
                      </div>
                      {meta}
                    </div>
                  ) : (
                    <>
                      <div
                        className={cn(
                          "w-full min-w-0 text-read break-keep wrap-anywhere",
                          line.current && "ring-2 ring-ring",
                        )}
                      >
                        {line.body}
                      </div>
                      {meta}
                    </>
                  )}
                  {line.under}
                </div>
              </div>
              {line.below}
            </li>
            {line.after}
          </Fragment>
        );
      })}
    </ol>
  );
}
