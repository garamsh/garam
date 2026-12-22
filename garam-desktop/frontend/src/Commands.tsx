import { FLAT_SHADE } from "@garam/design/cowork/env/design";
import { cn } from "@garam/design/lib/utils";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@garam/design/ui/dialog";
import {
  ArrowDownIcon,
  ArrowUpIcon,
  CornerDownLeftIcon,
  SearchIcon,
} from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { useT } from "./i18n";
import type { Word } from "./messages.en";

// The groups the palette lists what it finds under, in this order.
export const GROUPS = {
  pages: "commands.pages",
  bots: "commands.bots",
  people: "commands.people",
  settings: "commands.settings",
  go: "commands.goTo",
  commands: "commands.title",
} as const satisfies Record<string, Word>;

export interface Command {
  key: string;
  label: string;
  group: keyof typeof GROUPS;
  icon?: React.ReactNode;
  // Where it is, written beside it, as "Cowork" for a page.
  where?: string;
  // The keys that run it without the list, as written for a person.
  keys?: string;
  run: () => void;
}

// How many of a group are listed for a query.
const EACH = 6;

// The palette Ctrl+K opens (menu A): pages, bots, people and settings
// found by name, the menus to go to and the window's commands. Up and
// Down choose, Enter opens, Esc closes; nothing needs the pointer.
export function Commands({
  commands,
  open,
  setOpen,
  cowork = false,
}: {
  // Whether Cowork is the menu shown: its pages are listed before a
  // word is typed, on lines the height of its tree's.
  cowork?: boolean;
  commands: Command[];
  open: boolean;
  setOpen: (open: boolean) => void;
}) {
  const t = useT();
  const [query, setQuery] = useState("");
  const [chosen, setChosen] = useState(0);
  const list = useRef<HTMLUListElement>(null);
  const asked = query.trim().toLowerCase();
  // Before a word is typed only the ways to go and the commands show.
  // A word that begins a group's name, as "sett" does Settings, finds
  // the whole group.
  const found = (Object.keys(GROUPS) as (keyof typeof GROUPS)[]).flatMap(
    (group) => {
      const named =
        asked !== "" && t(GROUPS[group]).toLowerCase().startsWith(asked);
      return commands
        .filter(
          (one) =>
            one.group === group &&
            (asked
              ? named || one.label.toLowerCase().includes(asked)
              : group === "go" ||
                group === "commands" ||
                (cowork && group === "pages")),
        )
        .slice(0, asked || group === "pages" ? EACH : undefined);
    },
  );
  const at = Math.min(chosen, Math.max(found.length - 1, 0));
  useEffect(() => {
    list.current
      ?.querySelector("[aria-selected=true]")
      ?.scrollIntoView?.({ block: "nearest" });
  }, [at, asked]);
  const close = (to: boolean) => {
    setOpen(to);
    if (!to) {
      setQuery("");
      setChosen(0);
    }
  };
  const run = (one: Command) => {
    close(false);
    one.run();
  };
  const keys = (event: React.KeyboardEvent) => {
    // A key that ends an input method's word is the word's.
    if (event.nativeEvent.isComposing || event.keyCode === 229) return;
    const step = { ArrowDown: 1, ArrowUp: -1 }[event.key];
    if (step && found.length) {
      event.preventDefault();
      setChosen((at + step + found.length) % found.length);
    } else if (event.key === "Enter" && found[at]) {
      event.preventDefault();
      run(found[at]);
    }
  };
  const ask = t(cowork ? "commands.findInCowork" : "commands.find");
  return (
    <Dialog open={open} onOpenChange={close}>
      <DialogContent
        showCloseButton={false}
        overlayClassName={FLAT_SHADE}
        className="top-1/3 translate-y-0 gap-0 overflow-hidden p-0 shadow-2xl sm:max-w-xl"
      >
        <DialogTitle className="sr-only">{ask}</DialogTitle>
        <DialogDescription className="sr-only">{ask}</DialogDescription>
        <div className="flex items-center gap-3 border-b px-4">
          <SearchIcon
            aria-hidden
            className="size-4.5 shrink-0 text-muted-foreground"
          />
          <input
            autoFocus
            role="combobox"
            aria-expanded
            aria-controls="commands-found"
            aria-activedescendant={found[at] && `command-${found[at].key}`}
            aria-label={ask}
            placeholder={ask}
            value={query}
            onChange={(event) => {
              setQuery(event.target.value);
              setChosen(0);
            }}
            onKeyDown={keys}
            className="h-13 min-w-0 flex-1 bg-transparent text-base outline-none placeholder:text-muted-foreground focus-visible:ring-0"
          />
        </div>
        <ul
          ref={list}
          id="commands-found"
          role="listbox"
          aria-label={t("commands.found")}
          className="max-h-[min(24rem,60vh)] overflow-y-auto p-2"
        >
          {found.map((one, index) => (
            <li key={`${one.group}:${one.key}`} role="presentation">
              {(index === 0 || found[index - 1].group !== one.group) && (
                <p
                  role="presentation"
                  className="px-2.5 pt-2 pb-1 text-xs font-medium text-muted-foreground"
                >
                  {t(GROUPS[one.group])}
                </p>
              )}
              <div
                id={`command-${one.key}`}
                role="option"
                aria-selected={index === at}
                onMouseMove={() => setChosen(index)}
                onClick={() => run(one)}
                className={cn(
                  "flex cursor-default items-center gap-3 rounded-lg px-2.5 text-sm transition-colors duration-75",
                  cowork ? "h-8 touch:h-11" : "h-10",
                  index === at && "bg-muted",
                )}
              >
                {one.icon && (
                  <span
                    aria-hidden
                    className="flex size-5 shrink-0 items-center justify-center text-muted-foreground [&_svg]:size-4"
                  >
                    {one.icon}
                  </span>
                )}
                <span className="min-w-0 flex-1 truncate">
                  <Marked label={one.label} asked={asked} />
                </span>
                {one.where && (
                  <span className="shrink-0 text-xs text-muted-foreground">
                    {one.where}
                  </span>
                )}
                {one.keys && (
                  <kbd className="shrink-0 rounded border bg-background px-1.5 font-sans text-xs text-muted-foreground">
                    {one.keys}
                  </kbd>
                )}
              </div>
            </li>
          ))}
          {found.length === 0 && (
            <li className="px-2.5 py-6 text-center text-sm text-muted-foreground">
              {t("commands.none")}
            </li>
          )}
        </ul>
        <div
          aria-hidden
          className="flex items-center gap-1.5 border-t bg-muted/40 px-4 py-2 text-xs text-muted-foreground"
        >
          <Key>
            <ArrowUpIcon className="size-3" />
          </Key>
          <Key>
            <ArrowDownIcon className="size-3" />
          </Key>
          <Key className="ml-2">
            <CornerDownLeftIcon className="size-3" />
          </Key>
          <span>{t("commands.open")}</span>
          <span className="flex-1" />
          <Key>Esc</Key>
        </div>
      </DialogContent>
    </Dialog>
  );
}

// The part of a label the query matched, marked.
function Marked({ label, asked }: { label: string; asked: string }) {
  const from = asked ? label.toLowerCase().indexOf(asked) : -1;
  if (from < 0) return label;
  return (
    <>
      {label.slice(0, from)}
      <mark className="bg-transparent font-semibold text-primary">
        {label.slice(from, from + asked.length)}
      </mark>
      {label.slice(from + asked.length)}
    </>
  );
}

function Key({
  className,
  children,
}: {
  className?: string;
  children: React.ReactNode;
}) {
  return (
    <kbd
      className={cn(
        "flex h-5 min-w-5 items-center justify-center rounded border bg-background px-1 font-sans",
        className,
      )}
    >
      {children}
    </kbd>
  );
}
