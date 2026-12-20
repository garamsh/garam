import { BotAvatar } from "@garam/design/components/bot-avatar";
import { BOT_CHARACTERS } from "@garam/design/lib/bot-look";
import { cn } from "@garam/design/lib/utils";

import { useT } from "./i18n";
import { PEOPLE, type Person } from "./model";

const LOOKS: Record<string, (typeof BOT_CHARACTERS)[number]["look"]> = {
  loa: BOT_CHARACTERS[0].look,
  scout: BOT_CHARACTERS[2].look,
};

export const person = (id: string): Person | undefined =>
  PEOPLE.find((p) => p.id === id);

export function useName() {
  const { lang } = useT();
  return (id: string) => person(id)?.name[lang] ?? id;
}

// A person's colour, so a person reads as a colleague beside a bot's
// face and not as a grey placeholder. Each pair clears 4.5:1.
const TINTS = [
  "bg-sky-500/15 text-sky-800 dark:text-sky-200",
  "bg-emerald-500/15 text-emerald-800 dark:text-emerald-200",
  "bg-amber-500/20 text-amber-900 dark:text-amber-200",
  "bg-rose-500/15 text-rose-800 dark:text-rose-200",
  "bg-indigo-500/15 text-indigo-800 dark:text-indigo-200",
];
const tint = (id: string) =>
  TINTS[[...id].reduce((n, c) => n + c.charCodeAt(0), 0) % TINTS.length];

// A person's face: a bot's own look, a person's initial.
export function Face({ id, size = 18 }: { id: string; size?: number }) {
  const name = useName();
  const who = person(id);
  if (who?.bot)
    return (
      <BotAvatar botId={id} look={LOOKS[id]} size={size} className="shrink-0" />
    );
  return (
    <span
      aria-hidden
      style={{ width: size, height: size, fontSize: size * 0.55 }}
      className={cn(
        "inline-flex shrink-0 items-center justify-center rounded-full font-semibold",
        tint(id),
      )}
    >
      {name(id).slice(0, 1)}
    </span>
  );
}

export function PersonChip({ id }: { id: string }) {
  const name = useName();
  return (
    <span className="inline-flex items-center gap-1.5">
      <Face id={id} />
      {name(id)}
    </span>
  );
}
