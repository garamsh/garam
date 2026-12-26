import { useId, useLayoutEffect, useRef, useState } from "react";

import { cn } from "../../lib/utils";
import { Button } from "../../ui/button";
import { factOf, type PartProps } from "./port";
import { cardBox, cardButton } from "./row";

// The lines of a text that are shown before "show all" is pressed.
const LINES = 6;

/**
 * A held send: who gets it and the whole of what is sent. Where the text
 * is folded, nothing sends it until it has been unfolded.
 */
export function SendPart({ card, port, busy, press }: PartProps) {
  const id = useId();
  const to = factOf(card, "name");
  const title = factOf(card, "title");
  const text = factOf(card, "text");
  const [open, setOpen] = useState(false);
  const [folded, setFolded] = useState(
    () => (text?.split("\n").length ?? 0) > LINES,
  );
  const body = useRef<HTMLDivElement>(null);
  // A long line wraps, so the box is asked as well as the text.
  useLayoutEffect(() => {
    const box = body.current;
    if (!box || open) return;
    const measure = () => {
      if (box.scrollHeight > box.clientHeight + 1) setFolded(true);
    };
    measure();
    if (typeof ResizeObserver === "undefined") return;
    const watch = new ResizeObserver(measure);
    watch.observe(box);
    return () => watch.disconnect();
  }, [open, text]);
  if (!to || text === undefined) return null;
  const hidden = folded && !open;
  const button = (
    pick: string,
    word: "card.send" | "card.send.always" | "card.send.not",
    variant: "default" | "outline" | "ghost",
    sends: boolean,
  ) =>
    card.choices.some((choice) => choice.const === pick) && (
      <Button
        type="button"
        variant={variant}
        className={cardButton}
        aria-describedby={`${id}to`}
        disabled={busy || (sends && hidden)}
        onClick={() => press({ action: "accept", pick })}
      >
        {port.say(word)}
      </Button>
    );
  return (
    <div className={cn(cardBox, "flex w-full max-w-138 flex-col gap-2 py-3")}>
      <p id={`${id}to`} className="text-xs text-muted-foreground">
        {port.say("card.send.to")}{" "}
        <bdi className="font-semibold wrap-anywhere text-foreground">{to}</bdi>
      </p>
      {title && (
        <p className="text-sm font-semibold wrap-anywhere">
          <bdi>{title}</bdi>
        </p>
      )}
      <div
        ref={body}
        dir="auto"
        className={cn(
          "text-sm wrap-anywhere whitespace-pre-wrap [unicode-bidi:isolate]",
          !open && "line-clamp-6",
        )}
      >
        {text}
      </div>
      {hidden && (
        <button
          type="button"
          className="w-fit rounded-sm text-xs underline underline-offset-2 outline-none focus-visible:ring-3 focus-visible:ring-ring/50 max-md:min-h-10"
          onClick={() => setOpen(true)}
        >
          {port.say("card.send.showAll")}
        </button>
      )}
      <div className="flex flex-wrap gap-2 pt-1">
        {button("allow_once", "card.send", "default", true)}
        {button("allow_always", "card.send.always", "outline", true)}
        {button("reject_once", "card.send.not", "ghost", false)}
      </div>
    </div>
  );
}
