import type { ReactNode } from "react";

import { cn } from "../lib/class-names";
import { useEnv } from "./env";

export type Tab = "rules" | "try";

// The head both tabs of the permissions screen stand under.
export function PermissionsHead({
  tab,
  onTab,
  count,
  action,
}: {
  tab: Tab;
  onTab: (tab: Tab) => void;
  // How many rules there are, once read.
  count?: number;
  action?: ReactNode;
}) {
  const { t } = useEnv();
  const item = (value: Tab, label: string, of?: number) => (
    <button
      type="button"
      aria-current={tab === value ? "page" : undefined}
      onClick={() => onTab(value)}
      className={cn(
        "-mb-px flex h-10 cursor-pointer items-center gap-2 border-b-2 border-transparent text-sm text-muted-foreground outline-none focus-visible:ring-2 focus-visible:ring-ring",
        tab === value && "border-foreground font-semibold text-foreground",
      )}
    >
      {label}
      {of !== undefined && (
        <span className="text-xs font-normal text-muted-foreground">{of}</span>
      )}
    </button>
  );
  return (
    <header className="flex flex-col gap-4">
      <div className="flex min-h-11 flex-wrap items-center gap-3">
        <h1 className="screen-title">{t("rules.title")}</h1>
        {action && (
          <div className="ml-auto flex flex-wrap items-center gap-2">
            {action}
          </div>
        )}
      </div>
      <nav aria-label={t("rules.title")} className="flex gap-8 border-b">
        {item("rules", t("rules.tab.rules"), count)}
        {item("try", t("rules.tab.try"))}
      </nav>
    </header>
  );
}
