import type { Entry } from "./hub";
import type { useT } from "../i18n";

type Woke = NonNullable<Entry["woke"]>;

// What the app says in place of a wake's line: the meeting that started,
// that the bot's wait ended, or how many messages and task changes the bot started on seeing, and
// from whom.
export function wokeWords(woke: Woke, t: ReturnType<typeof useT>) {
  if (woke.meeting) {
    return t("transcript.woke.meeting", { title: woke.meeting });
  }
  if (woke.waits && !woke.messages && !woke.tasks) {
    return t("transcript.woke.wait");
  }
  const messages =
    woke.messages > 1
      ? t("transcript.woke.messages", { count: woke.messages })
      : t("transcript.woke.message");
  const tasks =
    woke.tasks > 1
      ? t("transcript.woke.tasks", { count: woke.tasks })
      : t("transcript.woke.task");
  const what =
    woke.messages && woke.tasks
      ? t("transcript.woke.both", { messages, tasks })
      : woke.messages
        ? messages
        : tasks;
  const names = (woke.names ?? []).join(", ");
  if (woke.stopped) {
    return t("transcript.woke.stopped", { what, names });
  }
  const seen = t("transcript.woke", { what, names });
  return woke.waits ? t("transcript.woke.andWait", { seen }) : seen;
}
