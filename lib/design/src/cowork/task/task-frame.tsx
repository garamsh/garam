import type { ComponentProps, ReactNode, Ref } from "react";

import { Face } from "../env/env";
import type { Stage } from "../port/model";
import { StageIcon } from "./stage";

const FRAME = "flex flex-col gap-3 rounded-card border border-edge px-5 py-4.5";

function Head({
  stage,
  mark,
  title,
  state,
  heading: Title = "span",
  headingRef,
}: {
  stage?: Stage;
  // Drawn in place of the stage's icon.
  mark?: ReactNode;
  title: string;
  state?: string;
  heading?: "h2" | "span";
  headingRef?: Ref<HTMLHeadingElement>;
}) {
  return (
    <span className="flex w-full items-center gap-2.25">
      {mark ?? (stage && <StageIcon stage={stage} />)}
      <Title
        ref={headingRef}
        tabIndex={headingRef ? -1 : undefined}
        className="min-w-0 text-base font-semibold wrap-anywhere"
      >
        {title}
      </Title>
      {state && (
        <span className="ml-auto shrink-0 text-xs font-normal text-muted-foreground">
          {state}
        </span>
      )}
    </span>
  );
}

// A task as a card: its stage, title and state over what it asks.
export function TaskFrame({
  stage,
  mark,
  title,
  state,
  headingRef,
  children,
}: {
  stage: Stage;
  mark?: ReactNode;
  title: string;
  state: string;
  // Where the title takes the focus.
  headingRef?: Ref<HTMLHeadingElement>;
  children?: ReactNode;
}) {
  return (
    <div className={`${FRAME} max-w-140 min-w-0 bg-transparent`}>
      <Head
        stage={stage}
        mark={mark}
        title={title}
        state={state}
        heading="h2"
        headingRef={headingRef}
      />
      {children}
    </div>
  );
}

// A task made in a chat, as its card there; pressed, it opens the
// task's window.
export function TaskChatCard({
  stage,
  title,
  state,
  who,
  ...button
}: {
  stage?: Stage;
  title: string;
  state?: string;
  // Whose it is, and the words that say so.
  who?: { id: string; called: string; line: string };
} & Omit<ComponentProps<"button">, "title">) {
  return (
    <button
      type="button"
      {...button}
      className={`${FRAME} w-full max-w-117.5 min-w-0 text-left [&_span]:leading-read outline-none hover:bg-muted/60 focus-visible:ring-3 focus-visible:ring-ring/50`}
    >
      <Head stage={stage} title={title} state={state} />
      {who && (
        <span className="flex items-center gap-2 text-xs text-muted-foreground">
          <Face id={who.id} called={who.called} size={20} />
          <span className="min-w-0 truncate">{who.line}</span>
        </span>
      )}
    </button>
  );
}
