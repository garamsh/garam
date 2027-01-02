import { ArrowUpIcon } from "lucide-react";
import { useId, useRef, useState } from "react";

import { cn } from "../../lib/class-names";
import { Button } from "../../ui/button";
import { Textarea } from "../../ui/textarea";
import { ContentFrom } from "../content-from";
import { type Card, type CardAnswer, type CardPort, chosenLines } from "./port";
import { KINDS } from "./kinds";
import { cardButton } from "./row";
import { AskEnded, AskShell, AskWords } from "./shell";

/**
 * One question of a bot, drawn under its words. The app gives it a key
 * of the card's identifier, and the card as it now is.
 */
export function ChatCard({
  card,
  asker,
  port,
  composer = false,
}: {
  card: Card;
  // The bot's name, for a screen reader.
  asker: string;
  port: CardPort;
  // Whether the app's own message box takes an answer in other words,
  // so that the card draws no line for one.
  composer?: boolean;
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
  const chooses = card.kind === "choose";
  const ended = card.state !== "open" && !!known && !kind.closed;
  return (
    <section
      aria-label={port.say("card.asks", { bot: asker })}
      aria-describedby={card.message ? said : undefined}
      className="mt-3 flex w-full min-w-0 flex-col items-start gap-3.5 break-keep"
    >
      {/* Kept through every state, so that what a press led to is
          heard, though what was pressed is gone. */}
      {kind?.news && (
        <p role="status" className="sr-only">
          {sent === undefined ? "" : kind.news(card, port)}
        </p>
      )}
      {ended ? (
        <AskEnded
          id={said}
          question={card.message}
          lines={card.state === "answered" ? chosenLines(card, port.say) : []}
          when={
            card.state === "answered" &&
            card.answer && (
              <time
                dateTime={card.answer.at}
                className="mt-1 text-stamp text-ask-note"
              >
                {port.time(card.answer.at)}
              </time>
            )
          }
        >
          {card.state === "withdrawn" && (
            <p className="mt-1.5 text-sm text-ask-note">
              {port.say(card.gone ? "card.gone" : "card.withdrawn")}
            </p>
          )}
          <ContentFrom
            sources={card.contentFrom}
            label={port.say("card.from")}
            open={port.openLink}
          />
        </AskEnded>
      ) : (
        <AskShell>
          {/* The bot's words, as they are: no markup and no links. A
              call carries none. */}
          {card.message && (
            <AskWords
              id={said}
              question={card.message}
              context={card.context}
            />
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
            <p className="mt-3 text-xs text-muted-foreground">
              {port.say("card.needsNewer")}
            </p>
          ) : card.state !== "open" ? (
            kind.closed && <kind.closed card={card} port={port} />
          ) : (
            <div
              className={cn(
                "flex w-full min-w-0 flex-col",
                !chooses && card.message && "mt-3",
              )}
            >
              <kind.part
                key={card.revision}
                card={card}
                port={port}
                busy={busy}
                press={press}
              />
            </div>
          )}
        </AskShell>
      )}
      {known && card.state === "open" && !kind.bare && (
        <Foot
          key={`foot ${card.revision}`}
          port={port}
          words={kind.words && !chooses}
          busy={busy}
          press={press}
        />
      )}
      {known && card.state === "open" && chooses && !composer && (
        <Line
          key={`line ${card.revision}`}
          label={port.say("card.otherwise")}
          send={port.say("card.write.send")}
          busy={busy}
          press={(words) => press({ action: "accept", words })}
        />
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

// An answer in other words, as one line under the card.
export function Line({
  label,
  send,
  busy,
  press,
  held,
}: {
  label: string;
  // What its button is named.
  send: string;
  busy: boolean;
  press: (words: string) => void;
  // What is written, where the caller holds it.
  held?: { words: string; write: (words: string) => void };
}) {
  const [own, setOwn] = useState("");
  const draft = held?.words ?? own;
  const setDraft = held?.write ?? setOwn;
  const words = draft.trim();
  return (
    <form
      className="flex min-h-12.5 w-full max-w-147.5 items-center gap-2 rounded-full border border-ask-box bg-ask-card py-1.5 pr-1.5 pl-5 focus-within:border-ring"
      onSubmit={(event) => {
        event.preventDefault();
        if (words && !busy) press(words);
      }}
    >
      <input
        aria-label={label}
        placeholder={label}
        maxLength={2000}
        value={draft}
        onChange={(event) => setDraft(event.target.value)}
        // Enter that ends a Hangul syllable is not the line's end.
        onKeyDown={(event) => {
          if (
            event.key === "Enter" &&
            (event.nativeEvent.isComposing || event.keyCode === 229)
          )
            event.preventDefault();
        }}
        className="min-w-0 flex-1 bg-transparent text-read outline-none placeholder:text-ask-note"
      />
      <Button
        type="submit"
        size="icon"
        className="size-9 shrink-0 rounded-full bg-ask-go text-ask-go-text disabled:bg-ask-choice-hover disabled:text-ask-note disabled:opacity-100"
        aria-label={send}
        disabled={busy || !words}
      >
        <ArrowUpIcon aria-hidden />
      </Button>
    </form>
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
    <div className="-mt-2 flex gap-1 empty:hidden">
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
