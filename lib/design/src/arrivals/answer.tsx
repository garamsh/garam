import { Answers, Ended } from "./answers";
import { useEnv } from "./env";
import { Mentions } from "./said";
import type { InboxRow } from "./model";
import type { Answering } from "./port";

// What a row is answered with: its buttons, a finish, one line, or how
// it ended.
export function AnswerArea({
  row,
  port,
  answered,
  about,
  written,
}: {
  row: InboxRow;
  port: Answering;
  // Told once garam has the answer, to read the lists again.
  answered: () => void;
  // The exchange the line goes on, where it is one's, so that a newer
  // row of it takes nothing of what is written.
  about?: string;
  written?: readonly { id: string; text: string }[];
}) {
  const { t, why, when } = useEnv();
  if (row.outcome)
    return (
      <Ended
        outcome={row.outcome}
        takenBack={t("arrivals.answer.takenBack")}
        when={when}
      />
    );
  if (row.closed)
    return (
      <p className="mt-5 text-sm text-muted-foreground">
        {t(
          row.closed === "bot"
            ? "arrivals.reply.closedBot"
            : "arrivals.reply.closed",
        )}
      </p>
    );
  // A question takes no line once it has ended, and a line is offered
  // only where the row says what it becomes.
  const box = row.reply !== "none" && (row.reply !== "answer" || !!row.ask);
  const asked = row.ask?.text;
  return (
    <Answers
      card={
        asked
          ? {
              question: <Mentions text={asked} />,
              context: row.ask!.context,
              multiple: row.ask!.multiple,
              words: {
                recommended: t("arrivals.answer.recommended"),
                answer: t("arrivals.answer.press"),
                answerWith: (count) =>
                  t("arrivals.answer.with", { n: String(count) }),
                send: t("arrivals.reply.send"),
              },
              press: (places) =>
                port.answer(
                  row,
                  row.ask!.multiple ? { picks: places } : { button: places[0] },
                ),
            }
          : undefined
      }
      about={about ?? row.id}
      written={written}
      buttons={row.ask?.buttons.map((button, place) => ({
        ...button,
        press: () => port.answer(row, { button: place }),
      }))}
      finish={
        row.finishable && !row.ask
          ? { label: t("arrivals.task.finish"), press: () => port.finish(row) }
          : undefined
      }
      line={
        box
          ? {
              label: placeholderOf(t, row),
              send: (words, requestId) =>
                row.reply === "answer"
                  ? port.answer(row, { words })
                  : port.reply(row, words, requestId),
              // A message is written at length.
              long:
                row.reply === "mail"
                  ? { send: t("arrivals.reply.send") }
                  : undefined,
            }
          : undefined
      }
      note={row.ask?.note}
      why={why}
      sent={answered}
    />
  );
}

function placeholderOf(t: ReturnType<typeof useEnv>["t"], row: InboxRow) {
  if (row.reply === "page") return t("arrivals.reply.page");
  if (row.reply === "comment") return t("arrivals.reply.comment");
  if (row.reply === "mail")
    return t("arrivals.reply.mail", { name: row.from?.name ?? "" });
  return t("arrivals.answer.other");
}
