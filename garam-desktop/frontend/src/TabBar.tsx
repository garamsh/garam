import { cn } from "@garam/design/lib/utils";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import { PlusIcon, StoreIcon, XIcon } from "lucide-react";
import { useRef } from "react";

import { useT } from "./i18n";

export interface Tab {
  key: string;
  label: string;
  // The tab's name with the organization it is of, which the strip
  // shows by its mark alone.
  name: string;
  // The first letter of the organization the screen is of, or of the
  // person where it is of none.
  initial: string;
  // The organization's tint; absent for the person's own.
  tint?: string;
  // The tab is the Store's, which has its own colour.
  store: boolean;
  current: boolean;
  // The last tab left stays open.
  closable: boolean;
}

// The tab shown and the screen it is of, which name each other for a
// screen reader.
export const SHOWN_TAB = "shown-tab";
export const SCREEN = "screen";

// The keys that open and close a tab.
export const NEW_TAB = "Ctrl+T";
export const CLOSE_TAB = "Ctrl+W";
export const COMMANDS = "Ctrl+K";

// The strip above the screen: the screens open, the current one
// joined to the screen below, and a way to open another.
export function TabBar({
  tabs,
  select,
  close,
  more,
  open,
  newOpen,
  setNewOpen,
}: {
  tabs: Tab[];
  select: (key: string) => void;
  close: (key: string) => void;
  // The screens that can still be opened.
  more: { key: string; label: string }[];
  open: (key: string) => void;
  // Whether the menu of the screens to open is shown, which Ctrl+T
  // also opens.
  newOpen: boolean;
  setNewOpen: (open: boolean) => void;
}) {
  const t = useT();
  const list = useRef<HTMLDivElement>(null);
  // The arrows, Home and End move between the tabs and open the one
  // reached; Delete closes the one focused. Only the current tab is in
  // the tab order.
  const keys = (event: React.KeyboardEvent) => {
    const at = tabs.findIndex((tab) => tab.current);
    const to =
      event.key === "ArrowRight"
        ? (at + 1) % tabs.length
        : event.key === "ArrowLeft"
          ? (at - 1 + tabs.length) % tabs.length
          : event.key === "Home"
            ? 0
            : event.key === "End"
              ? tabs.length - 1
              : -1;
    if (event.key === "Delete" && tabs[at]?.closable) {
      event.preventDefault();
      close(tabs[at].key);
    }
    if (to < 0 || at < 0) return;
    event.preventDefault();
    select(tabs[to].key);
    list.current?.querySelectorAll<HTMLElement>('[role="tab"]')[to]?.focus();
  };
  return (
    <div className="flex h-topbar shrink-0 items-end gap-0.5 border-b bg-muted/50 px-2.5 pt-1.5">
      <div
        ref={list}
        role="tablist"
        onKeyDown={keys}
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
              tabIndex={tab.current ? 0 : -1}
              id={tab.current ? SHOWN_TAB : undefined}
              aria-controls={tab.current ? SCREEN : undefined}
              title={tab.name}
              aria-label={tab.name}
              onClick={() => select(tab.key)}
              className={cn(
                "flex h-full min-w-0 flex-1 items-center gap-2 pr-1.5 pl-2.5 text-sm text-muted-foreground",
                tab.current && "font-semibold text-foreground",
              )}
            >
              <span
                aria-hidden
                className={cn(
                  "flex size-4.5 shrink-0 items-center justify-center text-xs font-bold uppercase",
                  tab.store
                    ? "rounded-sm bg-ok text-primary-foreground"
                    : tab.tint
                      ? cn("rounded-sm", tab.tint)
                      : "rounded-full border bg-background text-foreground",
                )}
              >
                {tab.store ? <StoreIcon className="size-3" /> : tab.initial}
              </span>
              <span className="truncate">{tab.label}</span>
            </button>
            {tab.closable && (
              <button
                type="button"
                aria-label={t("shell.closeTab", { name: tab.name })}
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
        <DropdownMenu open={newOpen} onOpenChange={setNewOpen}>
          <DropdownMenuTrigger
            aria-label={t("shell.newTab")}
            title={`${t("shell.newTab")} (${NEW_TAB})`}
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
