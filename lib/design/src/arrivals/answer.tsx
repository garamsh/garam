import { CheckIcon, XIcon } from "lucide-react";
import { useState } from "react";

import { cn } from "../lib/class-names";
import { Button } from "../ui/button";
import { Input } from "../ui/input";
import { useEnv } from "./env";
import type { InboxRow } from "./model";
import type { InboxPort } from "./port";

// The one filled button keeps its clear border; the rest are outlined.
const press = "h-9.5 rounded-row px-4.5 font-choice";
const outlined = "border-foreground/16";

// What a row is answered with: its buttons, a finish, one line, or how
// it ended. An answer is sent once; while it is on its way nothing else
// can be pressed.
export function AnswerArea({
  row,
  port,
  answered,
}: {
  row: InboxRow;
  port: InboxPort;
  // Told once garam has the answer, to read the lists again.
  answered: () => void;
}) {
  const { t, why, when } = useEnv();
  const [words, setWords] = useState("");
  // The button that was pressed, or -1 for a line.
  const [sending, setSending] = useState<number>();
  const [sent, setSent] = useState(false);
  const [failed, setFailed] = useState<string>();
  const { outcome } = row;
  const send = async (which: number, call: () => Promise<void>) => {
    setSending(which);
    setFailed(undefined);
    try {
      await call();
      setSent(true);
      answered();
    } catch (error) {
      setFailed(why(error));
      // Another may have answered first, which the next read says.
      answered();
    } finally {
      setSending(undefined);
    }
  };
  const busy = sending !== undefined || sent;
  const line = words.trim();
  const submit = () => {
    if (!line || busy) return;
    void send(-1, () =>
      row.reply === "answer"
        ? port.answer(row, { words: line })
        : port.reply(row, line),
    );
  };
  if (outcome)
    return (
      <>
        <p className="mt-4.5 flex items-center gap-2 text-sm font-choice">
          {outcome.takenBack ? (
            <>
              <XIcon aria-hidden className="size-4 text-muted-foreground" />
              {t("arrivals.answer.takenBack")}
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
  // A question takes no line once it has ended, and a line is offered
  // only where the row says what it becomes.
  const box = row.reply !== "none" && (row.reply !== "answer" || !!row.ask);
  if (!row.ask && !row.finishable && !box) return null;
  return (
    <>
      <div className="mt-4.5 flex flex-wrap gap-2">
        {row.ask?.buttons.map((button, place) => (
          <Button
            key={button.label}
            variant={
              button.kind === "primary"
                ? "default"
                : button.kind === "danger"
                  ? "destructive"
                  : "outline"
            }
            className={cn(press, button.kind === "default" && outlined)}
            disabled={busy}
            aria-busy={sending === place}
            onClick={() =>
              void send(place, () => port.answer(row, { button: place }))
            }
          >
            {button.label}
          </Button>
        ))}
        {row.finishable && !row.ask && (
          <Button
            className={press}
            disabled={busy}
            aria-busy={sending === 0}
            onClick={() => void send(0, () => port.finish(row))}
          >
            {t("arrivals.task.finish")}
          </Button>
        )}
        {box && (
          <Input
            aria-label={placeholderOf(t, row)}
            placeholder={placeholderOf(t, row)}
            value={words}
            disabled={busy}
            className="h-9.5 min-w-48 flex-1 rounded-row py-0 pr-2.5 pl-3 text-sm dark:bg-transparent"
            onChange={(event) => setWords(event.target.value)}
            onKeyDown={(event) => {
              // Enter that ends a Hangul syllable is not the line's end.
              if (event.key === "Enter" && !event.nativeEvent.isComposing)
                submit();
            }}
          />
        )}
      </div>
      {row.ask?.note && <Note>{row.ask.note}</Note>}
      {failed && (
        <p role="alert" className="mt-3 text-sm text-danger">
          {failed}
        </p>
      )}
    </>
  );
}

function placeholderOf(t: ReturnType<typeof useEnv>["t"], row: InboxRow) {
  if (row.reply === "page") return t("arrivals.reply.page");
  if (row.reply === "comment") return t("arrivals.reply.comment");
  if (row.reply === "mail")
    return t("arrivals.reply.mail", { name: row.from?.name ?? "" });
  return t("arrivals.answer.other");
}

function Note({ children }: { children: string }) {
  return <p className="mt-3 text-sm text-muted-foreground">{children}</p>;
}
