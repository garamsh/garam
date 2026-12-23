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
 * The messages of a chat, the oldest first: another's on the left under
 * their face and name, the reader's own in a bubble on the right. Each
 * day opens with its date.
 */
export function ChatTranscript({
  lines,
  label,
  currentRef,
}: {
  lines: readonly ChatLine[];
  // What the list is called.
  /** The list's name, where nothing around it already has one. */
  label?: string;
  currentRef?: Ref<HTMLLIElement>;
}) {
  const press = useLongPress();
  return (
    <ol aria-label={label} className="flex flex-col gap-4.5">
      {lines.map((line, at) => {
        const time = (
          <time
            dateTime={line.sentAt}
            title={line.title}
            className="shrink-0 text-caption text-muted-foreground"
          >
            {line.time}
          </time>
        );
        const menu = line.menu && (
          <span
            className={cn(
              "pointer-events-none absolute opacity-0 group-focus-within/said:pointer-events-auto group-focus-within/said:opacity-100 group-hover/said:pointer-events-auto group-hover/said:opacity-100 has-aria-expanded:pointer-events-auto has-aria-expanded:opacity-100",
              line.mine ? "top-0.5 right-full pr-1" : "-top-1 right-0",
            )}
          >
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
              {(at === 0 || lines[at - 1].dayKey !== line.dayKey) && (
                <p className="text-center text-caption text-muted-foreground">
                  {line.day}
                </p>
              )}
              <div className={cn("flex gap-2.5", line.mine && "justify-end")}>
                {!line.mine && line.face && (
                  <span aria-hidden className="shrink-0">
                    {line.face}
                  </span>
                )}
                {/* Focusable, so a tap shows what an app lays over it. */}
                <div
                  tabIndex={-1}
                  {...(line.menu ? press : undefined)}
                  className={cn(
                    "group/said relative flex min-w-0 flex-col gap-1 outline-none",
                    !!line.menu &&
                      "touch:select-none touch:[-webkit-touch-callout:none]",
                    line.mine
                      ? "max-w-4/5 items-end sm:max-w-130"
                      : "flex-1 items-start",
                  )}
                >
                  {line.said && <span className="sr-only">{line.said}</span>}
                  {!line.mine && (
                    <p className="-mb-0.5 flex max-w-full items-baseline gap-2 pr-11">
                      <span
                        aria-hidden={line.said ? true : undefined}
                        className="truncate font-name"
                      >
                        {line.name}
                      </span>
                      {time}
                    </p>
                  )}
                  {line.above}
                  {line.mine ? (
                    <div className="relative flex max-w-full min-w-0 justify-end">
                      <div
                        className={cn(
                          "max-w-full min-w-0 rounded-composer rounded-br-sm bg-muted px-3 py-2 text-sm wrap-anywhere",
                          line.current && "ring-2 ring-ring",
                        )}
                      >
                        {line.body}
                      </div>
                      {menu}
                    </div>
                  ) : (
                    <>
                      <div
                        className={cn(
                          "w-full min-w-0 text-sm wrap-anywhere",
                          line.current && "ring-2 ring-ring",
                        )}
                      >
                        {line.body}
                      </div>
                      {menu}
                    </>
                  )}
                  {line.under}
                  {line.mine && (
                    <span className="-mt-0.25 text-caption">{time}</span>
                  )}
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
