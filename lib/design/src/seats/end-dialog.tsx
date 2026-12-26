import { particles } from "../cowork/errand/josa";
import { SeatDialog } from "./dialog";
import { useT } from "./env";

// Taking the bot out of a seat, or deleting the seat: what waits, and
// where it goes (ADR-0394 decision 13).
export function EndSeatDialog({
  title,
  action,
  deletes,
  bot,
  waiting,
  run,
  close,
}: {
  title: string;
  action: string;
  // The seat itself goes, not the bot alone.
  deletes?: boolean;
  // The bot in a seat that is deleted, which leaves with it.
  bot?: string;
  // What the platform counts; absent where it told the caller none.
  waiting?: { tasks: number; messages: number };
  run: () => Promise<unknown>;
  close: (done: boolean) => void;
}) {
  const t = useT();
  return (
    <SeatDialog
      title={title}
      action={action}
      destroys
      complete
      run={run}
      close={close}
    >
      {bot && (
        <p className="text-sm">
          {t("seat.delete.bot", { bot, ga: particles(bot).ga })}
        </p>
      )}
      {waiting && (waiting.tasks > 0 || (deletes && waiting.messages > 0)) && (
        <ul className="flex flex-col gap-1.5 text-sm">
          {waiting.tasks > 0 && (
            <li>
              {t(deletes ? "seat.waiting.back" : "seat.waiting.next", {
                count: String(waiting.tasks),
              })}
            </li>
          )}
          {deletes && waiting.messages > 0 && (
            <li>
              {t("seat.waiting.messages", {
                count: String(waiting.messages),
              })}
            </li>
          )}
        </ul>
      )}
    </SeatDialog>
  );
}
