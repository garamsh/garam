import { useId, useLayoutEffect, useRef, useState } from "react";

import { cn } from "../../lib/class-names";
import { hides, marked, written } from "../../lib/hidden-marks";
import { Button } from "../../ui/button";
import { factOf, type PartProps } from "./port";
import { cardBox, cardButton } from "./row";

// The lines of a text that are shown before "show all" is pressed.
const LINES = 6;

/**
 * A held send: who gets it, the whole of what is sent, and how far
 * allowing it for good reaches. Where the text is folded, nothing sends
 * it until it has been unfolded, and where the reach is not known there
 * is no button that allows for good.
 */
export function SendPart({ card, port, busy, press }: PartProps) {
  const id = useId();
  const to = factOf(card, "name");
  const title = factOf(card, "title");
  const text = factOf(card, "text");
  const move = factOf(card, "move");
  const scope = factOf(card, "scope");
  const reach =
    scope === "recipient"
      ? port.say("card.send.scope.recipient")
      : scope === "organization" && factOf(card, "organization")
        ? port.say("card.send.scope.organization", {
            organization: written(factOf(card, "organization")!),
          })
        : undefined;
  const details = (
    [
      ["card.send.due", "due"],
      ["card.send.parent", "parent"],
      ["card.send.thread", "thread"],
      ["card.send.question", "question"],
    ] as const
  ).flatMap(([word, name]) => {
    const value = factOf(card, name);
    return value ? [{ word, value }] : [];
  });
  const options = card.facts.filter((fact) => fact.name === "button");
  const links = card.facts.filter((fact) => fact.name === "link");
  const quote = factOf(card, "quote");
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
  const hidden = folded && !open;
  // A name or a title is one line, so a break in one is hidden too.
  const invisible =
    [to, title, factOf(card, "organization")].some(
      (one) => one !== undefined && hides(one, false),
    ) ||
    [
      text,
      quote,
      factOf(card, "before"),
      factOf(card, "after"),
      ...details.map((one) => one.value),
      ...options.map((one) => one.value),
      ...links.map((one) => one.value),
    ].some((one) => one !== undefined && hides(one));
  const button = (
    pick: string,
    word: "card.send" | "card.send.always" | "card.send.not",
    variant: "default" | "outline" | "ghost",
    sends: boolean,
    described = `${id}to`,
  ) =>
    card.choices.some((choice) => choice.const === pick) && (
      <Button
        type="button"
        variant={variant}
        className={cardButton}
        aria-describedby={described}
        disabled={busy || (sends && hidden)}
        onClick={() => press({ action: "accept", pick })}
      >
        {port.say(word)}
      </Button>
    );
  return (
    <div className={cn(cardBox, "flex w-full max-w-138 flex-col gap-2 py-3")}>
      <p id={`${id}to`} className="text-xs text-muted-foreground">
        {to ? (
          <>
            {port.say("card.send.to")}{" "}
            <bdi className="font-semibold wrap-anywhere text-foreground">
              <Marked text={to} lines={false} />
            </bdi>
          </>
        ) : (
          port.say("card.send.unnamed")
        )}
      </p>
      {(move === "assign" || move === "ask") && (
        <p className="text-xs text-muted-foreground">
          {port.say(
            move === "assign" ? "card.send.move.assign" : "card.send.move.ask",
          )}
        </p>
      )}
      {title && (
        <p className="text-sm font-semibold wrap-anywhere">
          <bdi>
            <Marked text={title} lines={false} />
          </bdi>
        </p>
      )}
      {text !== undefined && (
        <div
          ref={body}
          dir="auto"
          className={cn(
            "text-sm wrap-anywhere whitespace-pre-wrap [unicode-bidi:isolate]",
            !open && "line-clamp-6",
          )}
        >
          <Marked text={text} />
        </div>
      )}
      {hidden && (
        <button
          type="button"
          className="w-fit rounded-sm text-xs underline underline-offset-2 outline-none focus-visible:ring-3 focus-visible:ring-ring/50 max-md:min-h-10"
          onClick={() => setOpen(true)}
        >
          {port.say("card.send.showAll")}
        </button>
      )}
      {(details.length > 0 || options.length > 0 || links.length > 0) && (
        <dl className="flex flex-col gap-1 text-xs">
          {details.map(({ word, value }) => (
            <Detail key={word} label={port.say(word)} value={value} />
          ))}
          {links.map((link, index) => (
            <Detail
              key={`link ${index}`}
              label={port.say("card.send.link")}
              value={link.value}
            />
          ))}
          {options.map((option, index) => (
            <Detail
              key={`button ${index}`}
              label={port.say("card.send.option")}
              value={option.value}
            />
          ))}
        </dl>
      )}
      {quote && (
        <figure className="flex flex-col gap-1 text-xs">
          <figcaption className="text-muted-foreground">
            {port.say("card.send.quote")}
          </figcaption>
          <blockquote
            dir="auto"
            className="border-l-2 pl-2 wrap-anywhere whitespace-pre-wrap text-muted-foreground [unicode-bidi:isolate]"
          >
            <Marked text={factOf(card, "before") ?? ""} />
            <mark className="bg-muted font-semibold text-foreground">
              <Marked text={quote} />
            </mark>
            <Marked text={factOf(card, "after") ?? ""} />
          </blockquote>
        </figure>
      )}
      {factOf(card, "unshown") && (
        <p className="text-xs text-muted-foreground">
          {port.say("card.send.unshown")}
        </p>
      )}
      {invisible && (
        <p className="text-xs font-semibold">{port.say("card.send.hidden")}</p>
      )}
      <div className="flex flex-wrap gap-2 pt-1">
        {button("allow_once", "card.send", "default", true)}
        {reach &&
          button(
            "allow_always",
            "card.send.always",
            "outline",
            true,
            `${id}to ${id}reach`,
          )}
        {button("reject_once", "card.send.not", "ghost", false)}
      </div>
      {reach && card.choices.some((one) => one.const === "allow_always") && (
        <p id={`${id}reach`} className="text-xs text-muted-foreground">
          <bdi className="wrap-anywhere">{reach}</bdi>
        </p>
      )}
    </div>
  );
}

/** A text with a mark drawn where each hidden character stands. */
function Marked({ text, lines = true }: { text: string; lines?: boolean }) {
  return marked(text, lines).map((piece, at) =>
    piece.mark ? (
      <span
        key={at}
        data-hidden-mark
        className="mx-px rounded-sm border px-0.5 font-mono text-[0.8em] font-normal text-muted-foreground"
      >
        {piece.text}
      </span>
    ) : (
      piece.text
    ),
  );
}

function Detail({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex gap-2">
      <dt className="shrink-0 text-muted-foreground">{label}</dt>
      <dd className="min-w-0 wrap-anywhere whitespace-pre-wrap">
        <bdi>
          <Marked text={value} />
        </bdi>
      </dd>
    </div>
  );
}
