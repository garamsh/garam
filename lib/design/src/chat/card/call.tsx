import { CheckIcon, XIcon } from "lucide-react";
import { useId } from "react";

import { ContentFrom } from "../content-from";
import { cn } from "../../lib/class-names";
import { hides, written } from "../../lib/hidden-marks";
import { Button } from "../../ui/button";
import { Marked } from "./marked";
import {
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

// The name before each argument's own in a call's facts.
const ARGUMENT = "argument:";

// Where a call is named: the connector's name and the tool's.
export const callTitle = (card: Card) =>
  `${written(factOf(card, "name") ?? "")}: ${factOf(card, "tool") ?? ""}`;

/**
 * One call of a connector that waits for a press (ADR-0483): where it
 * goes and every argument in full, with a mark for each character that
 * is invisible or turns text. No button of it changes whether the bot
 * asks.
 */
export function CallPart({ card, port, busy, press }: PartProps) {
  const id = useId();
  const state = factOf(card, "state");
  const service = written(factOf(card, "name") ?? "");
  const reason = factOf(card, "reason");
  const failed = factOf(card, "failed") !== undefined;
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
        // The drawing's size, a step taller beside the Inbox's list.
        className={cn(cardButton, "h-9 px-4 in-data-card-pane:h-9.5")}
        aria-describedby={`${id}title`}
        disabled={busy}
        onClick={() => press({ action: "accept", pick })}
      >
        {port.say(word)}
      </Button>
    );
  return (
    <div className={callBox}>
      <Asked card={card} port={port} id={id} />
      <div className="flex flex-wrap gap-2">
        {button("allow_once", "card.call.allow", "default")}
        {button("reject_once", "card.call.deny", "outline")}
        {button("send_again", "card.call.again", "default")}
        {button("end_call", "card.call.end", "outline")}
      </div>
      {state === "handing" && (
        <p role="status" className="text-xs text-muted-foreground">
          {port.say("card.call.doing")}
        </p>
      )}
      {state === "not_sent" && (
        <p className="text-xs text-destructive">
          {port.say("card.call.notSent", { service })}
        </p>
      )}
      {state === "not_known" && (
        <>
          <p className="text-xs text-destructive">
            {port.say(failed ? "card.call.failed" : "card.call.noAnswer", {
              service,
            })}
          </p>
          {failed && reason && (
            <p
              dir="auto"
              className="max-h-40 w-full overflow-y-auto text-xs wrap-anywhere whitespace-pre-wrap text-muted-foreground [unicode-bidi:isolate]"
            >
              <Marked text={reason} />
            </p>
          )}
        </>
      )}
      {state === "waiting" && (
        <p className="text-sm text-muted-foreground">
          {port.say("card.call.why", { service })}{" "}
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

/** A call that waits no longer: what it was and how it ended. */
export function CallEnded({ card, port }: { card: Card; port: CardPort }) {
  const id = useId();
  const answer = card.answer;
  const refused = answer?.pick === "reject_once" || answer?.pick === "end_call";
  const Icon = refused ? XIcon : CheckIcon;
  return (
    <div className={callBox}>
      <Asked card={card} port={port} id={id} />
      {card.state === "withdrawn" || !answer ? (
        <p className="text-xs text-muted-foreground">
          {port.say(card.expired ? "card.call.expired" : "card.call.stopped")}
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
function Asked({ card, port, id }: { card: Card; port: CardPort; id: string }) {
  const rows = card.facts.filter((fact) => fact.name.startsWith(ARGUMENT));
  const server = factOf(card, "server") ?? "";
  const invisible =
    hides(factOf(card, "name") ?? "", false) ||
    rows.some(
      (row) =>
        hides(row.name.slice(ARGUMENT.length), false) || hides(row.value),
    );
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
      {rows.length > 0 && (
        <dl className={cn(cardBox, "w-full divide-y bg-transparent text-sm")}>
          {rows.map((row) => (
            <div key={row.name} className="flex gap-2 py-2">
              <dt className="w-21 shrink-0 wrap-anywhere text-muted-foreground">
                <bdi>
                  <Marked
                    text={row.name.slice(ARGUMENT.length)}
                    lines={false}
                  />
                </bdi>
              </dt>
              <dd
                dir="auto"
                className="min-w-0 flex-1 wrap-anywhere whitespace-pre-wrap [unicode-bidi:isolate]"
              >
                <Marked text={row.value} />
              </dd>
            </div>
          ))}
        </dl>
      )}
      {invisible && (
        <p className="text-xs font-semibold">{port.say("card.send.hidden")}</p>
      )}
      <ContentFrom
        sources={card.contentFrom}
        label={port.say("card.from")}
        open={port.openLink}
      />
    </>
  );
}
