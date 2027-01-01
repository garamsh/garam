import { CheckIcon, XIcon } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { useHeld } from "../hooks/use-held";
import { cn } from "../lib/class-names";
import { Button } from "../ui/button";
import { Input } from "../ui/input";
import { Textarea } from "../ui/textarea";
import type { AskButton, Outcome } from "./model";

// The one filled button keeps its clear border; the rest are outlined.
const press = "h-10 rounded-row px-4 font-choice";
const outlined = "border-foreground/16";

// How a question or a row ended: who answered with what, or that it was
// taken back.
export function Ended({
  outcome,
  takenBack,
  when,
}: {
  outcome: Outcome;
  takenBack: string;
  when: (at: string) => string;
}) {
  return (
    <>
      <p className="mt-5 flex items-center gap-2 text-sm font-choice">
        {outcome.takenBack ? (
          <>
            <XIcon aria-hidden className="size-4 text-muted-foreground" />
            {takenBack}
          </>
        ) : (
          <>
            <CheckIcon aria-hidden className="size-4 text-ok" />
            {outcome.label ?? outcome.words}
            <small className="ml-1 text-xs font-normal text-muted-foreground">
              {outcome.by
                ? `${outcome.by.name}, ${when(outcome.at)}`
                : when(outcome.at)}
            </small>
          </>
        )}
      </p>
      {outcome.note && <Note>{outcome.note}</Note>}
    </>
  );
}

// What is held of a line: its words, and once it was sent and not known
// to have arrived, the ID it went under and what of the reader's the
// exchange held then.
interface Line {
  words: string;
  requestId?: string;
  known?: readonly string[];
}

const EMPTY: Line = { words: "" };

// Where sending it stands: the button that was pressed, or -1 for a
// line, and why it was not taken.
interface Sending {
  which?: number;
  failed?: string;
}

const IDLE: Sending = {};

// Buttons, a finish and one line, answered once: while an answer is on
// its way, and after it has gone, nothing else can be pressed.
export function Answers({
  buttons,
  finish,
  line,
  note,
  why,
  sent: answered,
  low,
  about,
  written,
}: {
  buttons?: readonly (AskButton & { press: () => Promise<void> })[];
  finish?: { label: string; press: () => Promise<void> };
  // `long` makes the line a box of several lines with a button named
  // `send`, which stays open for the next one once it has gone.
  line?: {
    label: string;
    send: (words: string, requestId: string) => Promise<void>;
    long?: { send: string };
  };
  note?: string;
  why: (error: unknown) => string;
  // Told once garam has answered, to read again.
  sent: () => void;
  // The lower row of a card: 36 pixels high, and no space over it.
  low?: boolean;
  // The row or exchange the line is written to, under which it is held
  // while the screen is left.
  about: string;
  // What the reader has written in that exchange, where it is read.
  written?: readonly { id: string; text: string }[];
}) {
  const [held, setHeld, drop] = useHeld<Line>(
    { org: "", screen: "arrivalsLine", id: about },
    EMPTY,
  );
  const [{ which: sending, failed }, setSending, rest] = useHeld<Sending>(
    { org: "", screen: "arrivalsLineSend", id: about },
    IDLE,
  );
  const { words } = held;
  // Other words are another message.
  const setWords = (next: string) => setHeld({ words: next });
  const [gone, setGone] = useState(false);
  const box = useRef<HTMLTextAreaElement>(null);
  const send = async (which: number, call: () => Promise<void>) => {
    setSending({ which });
    try {
      await call();
      drop();
      rest();
      if (which >= 0 || !line?.long) setGone(true);
      answered();
    } catch (error) {
      setSending({ failed: why(error) });
      // Another may have answered first, which the next read says.
      answered();
    }
  };
  const busy = sending !== undefined || gone;
  const submit = () => {
    const said = words.trim();
    if (!line || !said || busy) return;
    const requestId = held.requestId ?? crypto.randomUUID();
    setHeld({
      words,
      requestId,
      known: held.requestId ? held.known : written?.map((one) => one.id),
    });
    void send(-1, () => line.send(said, requestId));
  };
  // One whose answer was lost and that then shows in the exchange has
  // arrived.
  const arrived =
    sending === undefined &&
    !!held.requestId &&
    !!held.known &&
    !!written?.some(
      (one) => one.text === words.trim() && !held.known!.includes(one.id),
    );
  useEffect(() => {
    if (!arrived) return;
    drop();
    rest();
  }, [arrived, drop, rest]);
  if (!buttons && !finish && !line) return null;
  return (
    <>
      <div className={cn("flex flex-wrap gap-2", !low && "mt-5")}>
        {buttons?.map((button, place) => (
          <Button
            key={button.label}
            variant={
              button.kind === "primary"
                ? "default"
                : button.kind === "danger"
                  ? "destructive"
                  : "outline"
            }
            className={cn(
              press,
              low && "h-9",
              button.kind === "default" && outlined,
            )}
            disabled={busy}
            aria-busy={sending === place}
            onClick={() => void send(place, button.press)}
          >
            {button.label}
          </Button>
        ))}
        {finish && (
          <Button
            className={cn(press, low && "h-9")}
            disabled={busy}
            aria-busy={sending === 0}
            onClick={() => void send(0, finish.press)}
          >
            {finish.label}
          </Button>
        )}
        {line?.long && (
          <div className="min-w-0 flex-1 rounded-row border border-foreground/16 focus-within:border-ring">
            <Textarea
              ref={box}
              variant="bare"
              aria-label={line.label}
              placeholder={line.label}
              value={words}
              rows={1}
              // Locked, it keeps the focus for the next one.
              readOnly={busy}
              // Eight lines of 23 pixels, and then it scrolls.
              className="max-h-[202px] overflow-y-auto px-3 pt-2.5 pb-2 text-sm leading-[23px]"
              onChange={(event) => setWords(event.target.value)}
              onKeyDown={(event) => {
                // WebKit reports the Enter that ends a Hangul syllable
                // with isComposing already false and this key code.
                if (
                  event.key !== "Enter" ||
                  event.shiftKey ||
                  event.nativeEvent.isComposing ||
                  event.keyCode === 229
                )
                  return;
                event.preventDefault();
                submit();
              }}
            />
            {words.trim() !== "" && (
              <div className="flex justify-end px-2.5 pb-2.5">
                <Button
                  className={cn(press, "h-8.5")}
                  disabled={busy}
                  aria-busy={sending === -1}
                  onClick={() => {
                    box.current?.focus();
                    submit();
                  }}
                >
                  {line.long.send}
                </Button>
              </div>
            )}
          </div>
        )}
        {line && !line.long && (
          <Input
            aria-label={line.label}
            placeholder={line.label}
            value={words}
            disabled={busy}
            className={cn(
              "h-10 min-w-48 flex-1 rounded-row px-3 py-0 text-sm dark:bg-transparent",
              low && "h-9",
            )}
            onChange={(event) => setWords(event.target.value)}
            onKeyDown={(event) => {
              // Enter that ends a Hangul syllable is not the line's end.
              if (
                event.key === "Enter" &&
                !event.nativeEvent.isComposing &&
                event.keyCode !== 229
              )
                submit();
            }}
          />
        )}
      </div>
      {note && <Note>{note}</Note>}
      {failed && (
        <p role="alert" className="mt-3 text-sm text-danger">
          {failed}
        </p>
      )}
    </>
  );
}

function Note({ children }: { children: string }) {
  return <p className="mt-3 text-sm text-muted-foreground">{children}</p>;
}
