import { cn } from "@garam/design/lib/utils";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import { PlusIcon, XIcon } from "lucide-react";

import { useT } from "./i18n";

export interface Tab {
  key: string;
  label: string;
  // The first letter of the space the screen is in.
  initial: string;
  // The tab is the Store's, which has its own colour.
  store: boolean;
  current: boolean;
  // The last tab left stays open.
  closable: boolean;
}

// The strip above the screen: the screens open, the current one
// joined to the screen below, and a way to open another.
export function TabBar({
  tabs,
  select,
  close,
  more,
  open,
}: {
  tabs: Tab[];
  select: (key: string) => void;
  close: (key: string) => void;
  // The screens that can still be opened.
  more: { key: string; label: string }[];
  open: (key: string) => void;
}) {
  const t = useT();
  return (
    <div className="flex h-topbar shrink-0 items-end gap-0.5 border-b bg-muted/50 px-2.5 pt-1.5">
      <div
        role="tablist"
        aria-label={t("shell.tabs")}
        className="flex min-w-0 flex-1 items-end gap-0.5 overflow-hidden"
      >
        {tabs.map((tab) => (
          <div
            key={tab.key}
            className={cn(
              "-mb-px flex h-9 min-w-24 max-w-50 flex-[0_1_12.5rem] items-center rounded-t-lg border border-transparent",
              tab.current && "border-border border-b-background bg-background",
            )}
          >
            <button
              type="button"
              role="tab"
              aria-selected={tab.current}
              title={tab.label}
              onClick={() => select(tab.key)}
              className={cn(
                "flex h-full min-w-0 flex-1 items-center gap-2 pr-1.5 pl-2.5 text-sm text-muted-foreground",
                tab.current && "font-semibold text-foreground",
              )}
            >
              <span
                aria-hidden
                className={cn(
                  "flex size-4.5 shrink-0 items-center justify-center rounded-sm text-xs font-bold text-primary-foreground uppercase",
                  tab.store ? "bg-ok" : "bg-primary",
                )}
              >
                {tab.initial}
              </span>
              <span className="truncate">{tab.label}</span>
            </button>
            {tab.closable && (
              <button
                type="button"
                aria-label={t("shell.closeTab", { name: tab.label })}
                onClick={() => close(tab.key)}
                className="mr-1.5 flex size-5 shrink-0 items-center justify-center rounded-sm text-muted-foreground hover:bg-muted"
              >
                <XIcon aria-hidden className="size-3.5" />
              </button>
            )}
          </div>
        ))}
      </div>
      {more.length > 0 && (
        <DropdownMenu>
          <DropdownMenuTrigger
            aria-label={t("shell.newTab")}
            className="mb-1 flex size-7 shrink-0 items-center justify-center rounded-md text-muted-foreground hover:bg-muted"
          >
            <PlusIcon aria-hidden className="size-4" />
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            {more.map((one) => (
              <DropdownMenuItem key={one.key} onSelect={() => open(one.key)}>
                {one.label}
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
      )}
    </div>
  );
}
