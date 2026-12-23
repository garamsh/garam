import { Button } from "../ui/button";

import { useT } from "./env";
import type { Person } from "./use-teams";

const KINDS = ["all", "people", "bots"] as const;
export type Kind = (typeof KINDS)[number];

export const ofKind = (person: Person, kind: Kind) =>
  kind === "all" || person.bot === (kind === "bots");

// Which of a list of members to show: all, people or bots.
export function KindChoice({
  kind,
  choose,
}: {
  kind: Kind;
  choose: (kind: Kind) => void;
}) {
  const t = useT();
  return (
    <div role="group" aria-label={t("team.kind")} className="flex gap-1">
      {KINDS.map((one) => (
        <Button
          key={one}
          size="sm"
          variant={kind === one ? "secondary" : "ghost"}
          className={
            kind === one ? "rounded-full" : "rounded-full border-border"
          }
          aria-pressed={kind === one}
          onClick={() => choose(one)}
        >
          {t(`team.kind.${one}`)}
        </Button>
      ))}
    </div>
  );
}
