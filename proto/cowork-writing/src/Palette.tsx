import {
  Command,
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandShortcut,
} from "@garam/design/ui/command";
import { FileTextIcon, PlusIcon, RotateCcwIcon, ZapIcon } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";

import { useT } from "./i18n";
import { type Page, plain } from "./model";
import { useStore } from "./store";

export interface PaletteCommand {
  id: string;
  label: string;
  run: () => void;
  shortcut?: string;
}

// One field that finds a page, goes to it, makes one and runs any
// command, so nothing else needs a button of its own. Asked to pick a
// page, it answers with the page instead of opening it.
export function Palette({
  open,
  picking,
  close,
  go,
  pick,
  make,
  commands,
  start = "",
}: {
  open: boolean;
  picking: boolean;
  close: () => void;
  go: (id: string) => void;
  pick: (page: string | { title: string }) => void;
  make: (title: string) => void;
  commands: PaletteCommand[];
  // What the field holds as it opens.
  start?: string;
}) {
  const { t } = useT();
  const { state, act } = useStore();
  const [query, setQuery] = useState(start);
  const q = query.trim().toLowerCase();

  const pages = useMemo(() => {
    const all = Object.values(state.pages).filter((p) => !p.trashed);
    if (!q) return [...all].sort((a, b) => b.at - a.at).slice(0, 7);
    const scored = all
      .map((p) => {
        const title = (p.title || t("untitled")).toLowerCase();
        const body = p.blocks
          .map((b) => plain(b.text))
          .join(" ")
          .toLowerCase();
        const score = title.startsWith(q)
          ? 0
          : title.includes(q)
            ? 1
            : body.includes(q)
              ? 2
              : -1;
        return { p, score };
      })
      .filter((x) => x.score >= 0)
      .sort((a, b) => a.score - b.score || b.p.at - a.p.at);
    return scored.slice(0, 8).map((x) => x.p);
  }, [state.pages, q, t]);
  // Typing the trash's name lists every page in it; any other words
  // list the trashed pages they match.
  const trashWord = q !== "" && t("trash").toLowerCase().startsWith(q);
  const trashed = q
    ? Object.values(state.pages).filter(
        (p) => p.trashed && (trashWord || p.title.toLowerCase().includes(q)),
      )
    : [];
  const shownCommands = picking
    ? []
    : commands.filter((c) => !q || c.label.toLowerCase().includes(q));

  const path = (p: Page) => {
    const names: string[] = [];
    let at = p.parent ? state.pages[p.parent] : undefined;
    while (at) {
      names.unshift(at.title || t("untitled"));
      at = at.parent ? state.pages[at.parent] : undefined;
    }
    return names.join(" / ");
  };

  // Where the focus was before the window opened. Closing it without
  // going anywhere gives the focus back there; going to a page puts it
  // in that page's title (App's `go` here).
  const before = useRef<Element | null>(null);
  if (before.current === null) before.current = document.activeElement;
  useEffect(() => {
    const from = before.current;
    return () => {
      requestAnimationFrame(() => {
        const lost = () =>
          !document.activeElement || document.activeElement === document.body;
        if (!lost()) return;
        if (from instanceof HTMLElement && document.contains(from))
          from.focus();
        // What held the focus may be out of sight by now (the folded
        // column's Find): its button takes the focus instead, or the
        // page's title.
        if (lost())
          (
            [
              ...document.querySelectorAll<HTMLElement>(
                "[data-nav-button], main [role=textbox]",
              ),
            ].find((el) => el.offsetParent !== null) ?? null
          )?.focus();
      });
    };
  }, []);

  const done = (fn: () => void) => {
    setQuery("");
    close();
    fn();
  };

  return (
    <CommandDialog
      open={open}
      onOpenChange={(o) => {
        if (!o) {
          setQuery("");
          close();
        }
      }}
      title={t("search")}
      description={t("searchHint")}
      className="sm:max-w-xl"
    >
      <Command shouldFilter={false} loop>
        <CommandInput
          value={query}
          onValueChange={setQuery}
          placeholder={picking ? t("linkTo") : t("searchHint")}
        />
        <CommandList className="max-h-96">
          <CommandEmpty>
            {trashWord ? t("trashEmpty") : t("nothingFound")}
          </CommandEmpty>
          {pages.length > 0 && (
            <CommandGroup heading={t("pages")}>
              {pages.map((p) => (
                <CommandItem
                  key={p.id}
                  value={`page-${p.id}`}
                  onSelect={() => done(() => (picking ? pick(p.id) : go(p.id)))}
                >
                  <FileTextIcon />
                  <span className="truncate">{p.title || t("untitled")}</span>
                  <CommandShortcut className="max-w-[45%] truncate pl-3">
                    {path(p)}
                  </CommandShortcut>
                </CommandItem>
              ))}
            </CommandGroup>
          )}
          {q && !trashWord && (
            <CommandGroup heading={t("make")}>
              <CommandItem
                value="make"
                onSelect={() =>
                  done(() =>
                    picking
                      ? pick({ title: query.trim() })
                      : make(query.trim()),
                  )
                }
              >
                <PlusIcon />
                {t("newPageNamed", { name: query.trim() })}
              </CommandItem>
            </CommandGroup>
          )}
          {shownCommands.length > 0 && (
            <CommandGroup heading={t("commands")}>
              {shownCommands.map((c) => (
                <CommandItem
                  key={c.id}
                  value={c.id}
                  onSelect={() => done(c.run)}
                >
                  <ZapIcon />
                  {c.label}
                  {c.shortcut && (
                    <CommandShortcut>{c.shortcut}</CommandShortcut>
                  )}
                </CommandItem>
              ))}
            </CommandGroup>
          )}
          {!picking && trashed.length > 0 && (
            <CommandGroup heading={t("trash")}>
              {trashed.map((p) => (
                <CommandItem
                  key={p.id}
                  value={`trash-${p.id}`}
                  onSelect={() => done(() => act.restore(p.id))}
                >
                  <RotateCcwIcon />
                  {t("restore")}: {p.title || t("untitled")}
                </CommandItem>
              ))}
            </CommandGroup>
          )}
        </CommandList>
      </Command>
    </CommandDialog>
  );
}
