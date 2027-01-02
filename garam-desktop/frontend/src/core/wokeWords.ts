import type { Entry } from "./hub";
import type { useFormat, useT } from "../i18n";

type Woke = NonNullable<Entry["woke"]>;

// What the app says in place of a wake's line: the meeting that started,
// that the bot's wait ended, the waits a switch of its isolation ended, or how many messages and task changes the bot started on seeing, and
// from whom.
export function wokeWords(
  woke: Woke,
  t: ReturnType<typeof useT>,
  format: ReturnType<typeof useFormat>,
) {
  if (woke.switched?.length) {
    const waits = woke.switched.map(
      (one) =>
        one.for ||
        format.date(one.at, {
          month: "short",
          day: "numeric",
          hour: "numeric",
          minute: "2-digit",
        }),
    );
    return t("transcript.woke.switched", { waits: waits.join(", ") });
  }
  if (woke.idle) {
    return t("transcript.woke.idle", { name: woke.idle });
  }
  if (woke.meeting) {
    return t("transcript.woke.meeting", { title: woke.meeting });
  }
  if (woke.workers) {
    return t("transcript.woke.workers", {
      names: (woke.workers.ended ?? []).map((one) => one.name).join(", "),
    });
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
    return names
      ? t("transcript.woke.stopped", { what, names })
      : t("transcript.woke.stopped.unnamed", { what });
  }
  const seen = names
    ? t("transcript.woke", { what, names })
    : t("transcript.woke.unnamed", { what });
  return woke.waits ? t("transcript.woke.andWait", { seen }) : seen;
}
