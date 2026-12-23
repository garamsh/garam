import { Face, useEnv, useName } from "../env/env";
import type { Party } from "../port/model";
import { useTaskEnv } from "./env";

// The name a task shows for someone: garam's where it keeps one, or the
// app's own, and "me" for the person reading.
export function usePartyName() {
  const { viewer } = useEnv();
  const { t } = useTaskEnv();
  const name = useName();
  return (who: Party) => {
    const own = who.name || name(who.id);
    if (who.id !== viewer) return own;
    // The word for "me" takes the name, for an app that shows both; an
    // app may have none for the person.
    return own ? t("task.me", { name: own }) : t("task.myself");
  };
}

export function PartyChip({ who, size }: { who: Party; size?: number }) {
  const called = usePartyName()(who);
  return (
    <span className="inline-flex min-w-0 items-center gap-2.25">
      <Face
        id={who.id}
        called={called}
        bot={who.bot}
        look={who.look}
        size={size}
      />
      <span className="truncate">{called}</span>
    </span>
  );
}
