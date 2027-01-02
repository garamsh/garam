import { CheckIcon } from "lucide-react";
import type { ReactNode } from "react";

import { cn } from "../../lib/class-names";

// The white card a question and everything asked of the person stands
// in (ADR-0520).
export function AskShell({
  closed = false,
  children,
}: {
  // Answered or taken back, so it holds the question and no more.
  closed?: boolean;
  children: ReactNode;
}) {
  return (
    <div
      className={cn(
        "flex w-full max-w-147.5 min-w-0 flex-col items-start rounded-[24px] bg-ask-card break-keep wrap-anywhere shadow-ask",
        closed
          ? "px-6 py-5 max-md:px-5 max-md:py-4.5"
          : "px-7 pt-7 pb-6.5 max-[1200px]:px-5.5 max-[1200px]:pt-6 max-[1200px]:pb-5.5",
      )}
    >
      {children}
    </div>
  );
}

// The question and the situation it is decided from, both the bot's
// words as they are.
export function AskWords({
  id,
  question,
  context,
}: {
  id: string;
  question: string;
  context?: string;
}) {
  return (
    <>
      <p
        id={id}
        dir="auto"
        className="max-w-full text-xl leading-[1.36] font-bold tracking-tight whitespace-pre-wrap [unicode-bidi:isolate] max-[1200px]:text-lg"
      >
        {question}
      </p>
      {context && (
        <p
          dir="auto"
          className="mt-2 max-w-full text-read leading-[1.58] whitespace-pre-wrap text-ask-text [unicode-bidi:isolate]"
        >
          {context}
        </p>
      )}
    </>
  );
}

// What an ended card holds: the question, and each line of what was
// chosen.
export function AskEnded({
  id,
  question,
  lines,
  when,
  children,
}: {
  id: string;
  question?: string;
  lines: readonly string[];
  when?: ReactNode;
  // Said in place of lines where nothing was chosen.
  children?: ReactNode;
}) {
  return (
    <AskShell closed>
      {question && (
        <p
          id={id}
          dir="auto"
          className="max-w-full text-read leading-normal font-medium whitespace-pre-wrap text-ask-text [unicode-bidi:isolate]"
        >
          {question}
        </p>
      )}
      {lines.map((line, place) => (
        <p
          key={place}
          className="mt-1.5 flex max-w-full items-start gap-2 text-lead leading-[1.45] font-[650]"
        >
          <CheckIcon
            aria-hidden
            className="mt-1 size-4 shrink-0 text-ask-picked-mark"
          />
          <bdi className="min-w-0 wrap-anywhere">{line}</bdi>
        </p>
      ))}
      {children}
      {when}
    </AskShell>
  );
}
