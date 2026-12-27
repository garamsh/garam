import type { Entry } from "../core/hub";
import type { useT } from "../i18n";

type Woke = NonNullable<Entry["woke"]>;

// What the app says in place of a wake's line: how many messages and
// task changes the bot started on seeing, and from whom.
export function wokeWords(woke: Woke, t: ReturnType<typeof useT>) {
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
  return t("transcript.woke", { what, names: (woke.names ?? []).join(", ") });
}
