import { CheckIcon } from "lucide-react";
import { useId, useRef, useState } from "react";

import { cn } from "../../lib/class-names";
import { Button } from "../../ui/button";
import { Textarea } from "../../ui/textarea";
import { ContentFrom } from "../content-from";
import { type Card, type CardAnswer, type CardPort, chosen } from "./port";
import { KINDS } from "./kinds";
import { cardBox, cardButton } from "./row";

/**
 * One question of a bot, drawn under its words. The app gives it a key
 * of the card's identifier, and the card as it now is.
 */
export function ChatCard({
  card,
  asker,
  port,
}: {
  card: Card;
  // The bot's name, for a screen reader.
  asker: string;
  port: CardPort;
}) {
  const said = useId();
  // The revision an answer is on its way for.
  const [sent, setSent] = useState<string>();
  const held = useRef<string>(undefined);
  const [problem, setProblem] = useState<{ error: unknown }>();
  const busy = sent === card.revision;
  const press = async (answer: CardAnswer) => {
    // Two presses of one frame see one `busy`.
    if (held.current === card.revision) return;
    held.current = card.revision;
    setSent(card.revision);
    setProblem(undefined);
    try {
      await port.answer(card, card.revision, answer);
    } catch (error) {
      held.current = undefined;
      setSent(undefined);
      setProblem({ error });
    }
  };
  const kind = KINDS.get(card.kind);
  const known =
    kind &&
    (kind.draws?.(card) ?? true) &&
    (card.state === "open" ||
      card.state === "answered" ||
      card.state === "withdrawn");
  return (
    <section
      aria-label={port.say("card.asks", { bot: asker })}
      aria-describedby={card.message ? said : undefined}
      className="mt-3 flex w-full min-w-0 flex-col items-start gap-3 break-keep"
    >
      {/* Kept through every state, so that what a press led to is
          heard, though what was pressed is gone. */}
      {kind?.news && (
        <p role="status" className="sr-only">
          {sent === undefined ? "" : kind.news(card, port)}
        </p>
      )}
      {/* The bot's words, as they are: no markup and no links. A call
          carries none. */}
      {card.message && (
        <p
          id={said}
          dir="auto"
          className="max-w-full text-read leading-chat wrap-anywhere whitespace-pre-wrap [unicode-bidi:isolate]"
        >
          {card.message}
        </p>
      )}
      {/* A call draws its own, between its table and its buttons. */}
      {!kind?.bare && (
        <ContentFrom
          sources={card.contentFrom}
          label={port.say("card.from")}
          open={port.openLink}
        />
      )}
      {!known ? (
        <p className="text-xs text-muted-foreground">
          {port.say("card.needsNewer")}
        </p>
      ) : card.state === "open" ? (
        <>
          <kind.part
            key={card.revision}
            card={card}
            port={port}
            busy={busy}
            press={press}
          />
          {!kind.bare && (
            <Foot
              key={`foot ${card.revision}`}
              port={port}
              words={kind.words}
              busy={busy}
              press={press}
            />
          )}
        </>
      ) : kind.closed ? (
        <kind.closed card={card} port={port} />
      ) : (
        <div
          className={cn(
            cardBox,
            "flex items-center gap-2 py-3 text-sm text-muted-foreground",
          )}
        >
          {card.state === "withdrawn" ? (
            port.say(card.gone ? "card.gone" : "card.withdrawn")
          ) : (
            <>
              <CheckIcon aria-hidden className="size-4 shrink-0" />
              <p className="min-w-0 wrap-anywhere">
                <bdi>
                  {port.say("card.chosen", { choice: chosen(card, port.say) })}
                </bdi>
              </p>
              {card.answer && (
                <time dateTime={card.answer.at} className="shrink-0 text-stamp">
                  {port.time(card.answer.at)}
                </time>
              )}
            </>
          )}
        </div>
      )}
      {problem && (
        <p role="alert" className="text-xs text-destructive">
          {port.changed(problem.error)
            ? port.say("card.changed")
            : port.why(problem.error)}
        </p>
      )}
    </section>
  );
}

// The answer in the person's own words, and closing without one.
function Foot({
  port,
  words,
  busy,
  press,
}: {
  port: CardPort;
  words: boolean;
  busy: boolean;
  press: (answer: CardAnswer) => void;
}) {
  const [writing, setWriting] = useState(false);
  const [draft, setDraft] = useState("");
  const small = "text-muted-foreground max-md:h-10";
  if (writing)
    return (
      <form
        className="flex w-full max-w-138 flex-col gap-2"
        onSubmit={(event) => {
          event.preventDefault();
          if (draft.trim()) press({ action: "accept", words: draft.trim() });
        }}
      >
        <Textarea
          autoFocus
          aria-label={port.say("card.write.label")}
          maxLength={2000}
          value={draft}
          onChange={(event) => setDraft(event.target.value)}
        />
        <div className="flex gap-2">
          <Button
            type="submit"
            className={cardButton}
            disabled={busy || !draft.trim()}
          >
            {port.say("card.write.send")}
          </Button>
          <Button
            type="button"
            variant="ghost"
            className={cardButton}
            onClick={() => setWriting(false)}
          >
            {port.say("card.write.back")}
          </Button>
        </div>
      </form>
    );
  return (
    <div className="-mt-2 flex gap-1">
      {words && (
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className={small}
          disabled={busy}
          onClick={() => setWriting(true)}
        >
          {port.say("card.write")}
        </Button>
      )}
      <Button
        type="button"
        variant="ghost"
        size="sm"
        className={small}
        disabled={busy}
        onClick={() => press({ action: "cancel" })}
      >
        {port.say("card.close")}
      </Button>
    </div>
  );
}
