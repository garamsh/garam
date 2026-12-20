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
        "inline-flex shrink-0 items-center justify-center rounded-full bg-muted font-semibold text-muted-foreground",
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
