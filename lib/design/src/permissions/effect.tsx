import { BanIcon, CircleCheckIcon } from "lucide-react";

import { cn } from "../lib/class-names";
import { useEnv } from "./env";
import type { Effect } from "./port";

export function EffectMark({ effect }: { effect: Effect }) {
  const { t } = useEnv();
  const allow = effect === "allow";
  const Icon = allow ? CircleCheckIcon : BanIcon;
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1.5 align-middle font-medium whitespace-nowrap",
        allow
          ? "text-[color-mix(in_oklab,var(--ok)_70%,var(--foreground))] dark:text-ok"
          : "text-danger",
      )}
    >
      <Icon aria-hidden className="size-4" />
      {t(allow ? "rules.allow" : "rules.block")}
    </span>
  );
}
