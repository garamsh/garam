import { CheckIcon, CopyIcon, ReplyIcon } from "lucide-react";
import { Fragment, type ReactNode, type Ref, useState } from "react";

import { useLongPress } from "../hooks/use-long-press";
import { cn } from "../lib/class-names";
import { Button } from "../ui/button";
import { ChatQuote } from "./quote";

/**
 * One message as the transcript draws it. The app formats its times and
 * days, in its own words and the reader's zone.
 */
export interface ChatLine {
  id: string;
  // Whether it is a line the app says in a message's place: no one
  // wrote it, so it has no bubble, time, copy or reply.
  note?: boolean;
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
  // Messages of one dayKey share one day line, which reads day; an empty
  // day draws none.
  dayKey: string;
  day: string;
  // Whether that day is today, for the reader.
  today?: boolean;
  body: ReactNode;
  // The earlier message this one quotes, drawn at its head.
  quote?: { author?: string; text: string };
  // What was written, which the message's copy button takes.
  text?: string;
  // Whether it is the message asked for, which stands out.
  current?: boolean;
  // What stands over the message and under it, and below the whole
  // row, within its item of the list.
  above?: ReactNode;
  under?: ReactNode;
  // The message's ⋯, a button marked data-more that opens its menu. A
  // right click and a long press on the message open it.
  menu?: ReactNode;
  below?: ReactNode;
  // A list item of the app's own that follows this message's.
  after?: ReactNode;
}

/**
 * The messages of a chat, the oldest first: another's on the left, the
 * reader's own in a bubble on the right. Under another's message stand
 * its time, copy and ⋯; under the reader's own they show while it is
 * pointed at or holds the focus, and a screen reader always has them.
 * Each day opens with its date, except where every message is of today.
 */
export function ChatTranscript({
  lines,
  label,
  currentRef,
  direct = false,
  copy,
  reply,
}: {
  lines: readonly ChatLine[];
  // What the list is called.
  /** The list's name, where nothing around it already has one. */
  label?: string;
  currentRef?: Ref<HTMLLIElement>;
  // A chat of two, where another's face and name are not drawn: the
  // head says who it is.
  direct?: boolean;
  // How a message's words are copied, and what that button is called.
  // Without it, no message has one.
  copy?: CopyWords;
  // Starts a reply that quotes a message, and what that button is
  // called. Without it, no message has one.
  reply?: { label: string; start: (id: string) => void };
}) {
  const press = useLongPress();
  const dated = lines.some((line) => !line.today);
  return (
    <ol aria-label={label} className="flex flex-col gap-3">
      {lines.map((line, at) => {
        const named = !line.mine && !direct;
        const meta = (
          <span
            className={cn(
              "flex h-8 items-center gap-0.5 whitespace-nowrap text-muted-foreground max-md:h-10 [&_[data-more]]:size-7 max-md:[&_[data-more]]:size-10",
              // Under the reader's own it takes no room, and lies over
              // the space between messages while it shows.
              line.mine
                ? "pointer-events-none absolute top-full right-0 z-10 -mt-4 rounded-md opacity-0 max-md:static max-md:mt-0 max-md:h-1 max-md:overflow-hidden max-md:group-focus-within/said:h-10 max-md:has-aria-expanded:h-10 group-focus-within/said:pointer-events-auto group-focus-within/said:opacity-100 group-hover/said:pointer-events-auto group-hover/said:opacity-100 has-aria-expanded:pointer-events-auto has-aria-expanded:opacity-100"
                : "mt-1",
            )}
          >
            <time
              dateTime={line.sentAt}
              title={line.title}
              className={cn(
                "text-stamp",
                line.mine ? "order-last pl-1.5" : "pr-1.5",
              )}
            >
              {line.time}
            </time>
            {copy && line.text !== undefined && (
              <CopyButton text={line.text} copy={copy} />
            )}
            {reply && line.text !== undefined && (
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                className="rounded-action max-md:size-10"
                aria-label={reply.label}
                title={reply.label}
                onClick={() => reply.start(line.id)}
              >
                <ReplyIcon aria-hidden />
              </Button>
            )}
            {line.menu}
          </span>
        );
        return (
          <Fragment key={line.id}>
            <li
              key={line.id}
              ref={line.current ? currentRef : undefined}
              aria-current={line.current || undefined}
              className="flex flex-col gap-4"
            >
              {dated &&
                line.day &&
                (at === 0 || lines[at - 1].dayKey !== line.dayKey) && (
                  <p className="text-center text-caption text-muted-foreground">
                    {line.day}
                  </p>
                )}
              {line.note ? (
                <div className="flex flex-col items-center gap-1">
                  {line.above}
                  <p className="text-center text-caption text-muted-foreground">
                    {line.body}
                  </p>
                  {line.under}
                </div>
              ) : (
                <div className={cn("flex gap-2", line.mine && "justify-end")}>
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
                      "group/said relative flex min-w-0 flex-col outline-none",
                      !!line.menu &&
                        "touch:select-none touch:[-webkit-touch-callout:none]",
                      line.mine
                        ? "max-w-75 items-end sm:max-w-130"
                        : "flex-1 items-start",
                    )}
                  >
                    {line.said && <span className="sr-only">{line.said}</span>}
                    {named && (
                      <p className="mb-0.5 max-w-full truncate">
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
                      <div className="relative flex max-w-full min-w-0 flex-col items-end md:pb-1">
                        <div
                          className={cn(
                            "max-w-full min-w-0 rounded-composer bg-muted px-4 py-3 text-read leading-chat break-keep wrap-anywhere",
                            line.current && "ring-2 ring-ring",
                          )}
                        >
                          {line.quote && (
                            <ChatQuote
                              {...line.quote}
                              className="mb-2 max-w-115"
                            />
                          )}
                          {line.body}
                        </div>
                        {meta}
                      </div>
                    ) : (
                      <>
                        <div
                          className={cn(
                            "w-full min-w-0 text-read leading-chat break-keep wrap-anywhere",
                            line.current && "ring-2 ring-ring",
                          )}
                        >
                          {line.quote && (
                            <ChatQuote
                              {...line.quote}
                              className="mb-2 max-w-115"
                            />
                          )}
                          {line.body}
                        </div>
                        {meta}
                      </>
                    )}
                    {line.under}
                  </div>
                </div>
              )}
              {line.below}
            </li>
            {line.after}
          </Fragment>
        );
      })}
    </ol>
  );
}

export interface CopyWords {
  label: string;
  write: (text: string) => Promise<unknown>;
}

// Copies a message's words, and says so by its icon for a moment. A
// refused copy leaves the icon as it was.
function CopyButton({ text, copy }: { text: string; copy: CopyWords }) {
  const [done, setDone] = useState(false);
  return (
    <Button
      type="button"
      variant="ghost"
      size="icon-sm"
      className="rounded-action max-md:size-10"
      aria-label={copy.label}
      title={copy.label}
      onClick={() => {
        // A write that throws at once is caught as a refused one is.
        void new Promise((resolve) => resolve(copy.write(text))).then(
          () => {
            setDone(true);
            setTimeout(() => setDone(false), 1500);
          },
          () => setDone(false),
        );
      }}
    >
      {done ? <CheckIcon aria-hidden /> : <CopyIcon aria-hidden />}
    </Button>
  );
}
