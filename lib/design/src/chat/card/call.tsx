import { CheckIcon, XIcon } from "lucide-react";
import { useId } from "react";

import { ContentFrom } from "../content-from";
import { cn } from "../../lib/class-names";
import { hides, written } from "../../lib/hidden-marks";
import { Button } from "../../ui/button";
import { Marked } from "./marked";
import {
  CALL_PICKS,
  type Card,
  type CardPort,
  chosen,
  factOf,
  type PartProps,
} from "./port";
import { cardBox, cardButton } from "./row";

// As wide as the drawing has it, which is wider in the Inbox's pane.
const callBox =
  "flex w-full max-w-138 flex-col items-start gap-3 in-data-card-pane:max-w-170";

// The names before each argument's own in a call's facts: a text's,
// and anything else's.
const ARGUMENT = "argument:";
const OTHER = "json:";

// A call that was handed over and not heard from may have been done.
const unsure = (card: Card) =>
  factOf(card, "doubt") !== undefined ||
  ["handing", "not_known"].includes(factOf(card, "state") ?? "");

const service = (card: Card) => written(factOf(card, "name") ?? "");

/** What a screen reader hears of a call once it was pressed. */
export function callNews(card: Card, port: CardPort) {
  if (card.state !== "open") {
    if (card.state === "withdrawn" || !card.answer)
      return port.say(ending(card));
    return chosen(card, port.say);
  }
  const words = standing(card);
  return words ? port.say(words, { service: service(card) }) : "";
}

// What an open call's card says of where it stands.
function standing(card: Card) {
  switch (factOf(card, "state")) {
    case "handing":
      return "card.call.doing";
    case "not_sent":
      return "card.call.notSent";
    case "not_known":
      return factOf(card, "failed") === undefined
        ? "card.call.noAnswer"
        : "card.call.failed";
  }
  return undefined;
}

// How a call ended that no press ended.
function ending(card: Card) {
  if (unsure(card)) return "card.call.unsure";
  return card.expired ? "card.call.expired" : "card.call.stopped";
}

// Where a call is named: the connector's name and the tool's.
export const callTitle = (card: Card) =>
  `${service(card)}: ${written(factOf(card, "tool") ?? "")}`;

/**
 * One call of a connector that waits for a press (ADR-0483): where it
 * goes and every argument in full, with a mark for each character that
 * is invisible or turns text. No button of it changes whether the bot
 * asks.
 */
export function CallPart({ card, port, busy, press }: PartProps) {
  const id = useId();
  const state = factOf(card, "state");
  const name = service(card);
  const reason = factOf(card, "reason");
  const failed = factOf(card, "failed") !== undefined;
  const words = standing(card);
  // What the service or the failure said, where the card quotes it.
  const quoted =
    state === "not_sent" || (state === "not_known" && failed)
      ? reason
      : undefined;
  const offers = (pick: string) =>
    card.choices.some((one) => one.const === pick);
  const button = (
    pick: string,
    word:
      | "card.call.allow"
      | "card.call.deny"
      | "card.call.again"
      | "card.call.end",
    variant: "default" | "outline",
  ) =>
    offers(pick) && (
      <Button
        type="button"
        variant={variant}
        className={cn(cardButton, "h-9 px-4")}
        aria-describedby={`${id}title`}
        disabled={busy}
        onClick={() => press({ action: "accept", pick })}
      >
        {port.say(word)}
      </Button>
    );
  return (
    <div className={callBox}>
      <Asked card={card} port={port} id={id} quoted={quoted} />
      <div className="flex flex-wrap gap-2">
        {button(CALL_PICKS.allow, "card.call.allow", "default")}
        {button(CALL_PICKS.deny, "card.call.deny", "outline")}
        {button(CALL_PICKS.again, "card.call.again", "default")}
        {button(CALL_PICKS.end, "card.call.end", "outline")}
      </div>
      {words && (
        <p
          className={cn(
            "text-xs",
            state === "handing" ? "text-muted-foreground" : "text-destructive",
          )}
        >
          {port.say(words, { service: name })}
        </p>
      )}
      {quoted && (
        <Quoted
          label={
            state === "not_sent"
              ? port.say("card.call.reason")
              : port.say("card.call.answer", { service: name })
          }
          text={quoted}
        />
      )}
      {state === "waiting" && (
        <p className="text-sm text-muted-foreground">
          {port.say("card.call.why", { service: name })}{" "}
          {port.settings && (
            <button
              type="button"
              className="rounded-sm underline underline-offset-2 outline-none focus-visible:ring-3 focus-visible:ring-ring/50"
              onClick={() => port.settings?.(card)}
            >
              {port.say("card.call.settings")}
            </button>
          )}
        </p>
      )}
    </div>
  );
}

// Words that are not garam's: what a service or a failure said.
function Quoted({ label, text }: { label: string; text: string }) {
  return (
    <figure className="flex w-full min-w-0 flex-col gap-1">
      <figcaption className="text-xs text-muted-foreground">{label}</figcaption>
      <blockquote
        dir="auto"
        className="max-h-40 overflow-y-auto border-l-2 pl-2 font-mono text-xs wrap-anywhere whitespace-pre-wrap [unicode-bidi:isolate]"
      >
        <Marked text={text} />
      </blockquote>
    </figure>
  );
}

/**
 * A call that waits no longer: what it was, where that is still kept,
 * and how it ended.
 */
export function CallEnded({ card, port }: { card: Card; port: CardPort }) {
  const id = useId();
  const answer = card.answer;
  const refused =
    answer?.pick === CALL_PICKS.deny || answer?.pick === CALL_PICKS.end;
  const Icon = refused ? XIcon : CheckIcon;
  return (
    <div className={callBox}>
      {factOf(card, "tool") !== undefined && (
        <Asked card={card} port={port} id={id} />
      )}
      {card.state === "withdrawn" || !answer ? (
        <p className="text-xs text-muted-foreground">
          {port.say(ending(card))}
        </p>
      ) : (
        <p className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
          <Icon aria-hidden className="size-4 shrink-0" />
          <span className="font-semibold text-foreground">
            {chosen(card, port.say)}
          </span>
          <span>
            {port.me && `${port.me}, `}
            <time dateTime={answer.at}>{port.time(answer.at)}</time>
          </span>
        </p>
      )}
    </div>
  );
}

// The title and table of a call, the same while it waits and after.
function Asked({
  card,
  port,
  id,
  quoted = "",
}: {
  card: Card;
  port: CardPort;
  id: string;
  // Words drawn under the table, which the line above it covers too.
  quoted?: string;
}) {
  const rows = card.facts.flatMap(({ name, value }) => {
    const text = name.startsWith(ARGUMENT);
    if (!text && !name.startsWith(OTHER)) return [];
    const key = name.slice((text ? ARGUMENT : OTHER).length);
    return [{ key, value, text }];
  });
  // What stands for a text nothing of which would be seen.
  const blank = (value: string) =>
    value.trim()
      ? undefined
      : port.say(value ? "card.call.spaces" : "card.call.empty");
  const server = factOf(card, "server") ?? "";
  const invisible =
    [factOf(card, "name"), factOf(card, "tool"), server].some((one) =>
      hides(one ?? "", false),
    ) ||
    hides(quoted) ||
    rows.some((row) => hides(row.key, false) || hides(row.value));
  return (
    <>
      <div className="flex min-w-0 flex-col gap-0.5">
        <p
          id={`${id}title`}
          className="text-base font-semibold wrap-anywhere in-data-card-pane:text-lg"
        >
          <bdi>{callTitle(card)}</bdi>
        </p>
        <p className="text-xs wrap-anywhere text-muted-foreground">
          <bdi>{written(server)}</bdi>
        </p>
      </div>
      {invisible && (
        <p className="text-xs font-semibold">{port.say("card.send.hidden")}</p>
      )}
      {rows.length > 0 && (
        <dl className={cn(cardBox, "w-full divide-y bg-transparent text-sm")}>
          {rows.map((row) => (
            <div key={`${row.text} ${row.key}`} className="flex gap-2 py-2">
              <dt className="w-21 shrink-0 wrap-anywhere text-muted-foreground">
                <bdi>
                  {blank(row.key) ? (
                    <i>{blank(row.key)}</i>
                  ) : (
                    <Marked text={row.key} lines={false} />
                  )}
                </bdi>
              </dt>
              <dd
                dir="auto"
                className={cn(
                  "min-w-0 flex-1 wrap-anywhere whitespace-pre-wrap [unicode-bidi:isolate]",
                  !row.text && "font-mono",
                )}
              >
                {blank(row.value) ? (
                  <i className="text-muted-foreground">{blank(row.value)}</i>
                ) : (
                  <Marked text={row.value} />
                )}
              </dd>
            </div>
          ))}
        </dl>
      )}
      <ContentFrom
        sources={card.contentFrom}
        label={port.say("card.from")}
        open={port.openLink}
      />
    </>
  );
}
