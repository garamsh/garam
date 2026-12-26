import {
  ArrowUpToLineIcon,
  FileIcon,
  FileTextIcon,
  PlusIcon,
  RotateCcwIcon,
  ZapIcon,
} from "lucide-react";
import { pageTitle } from "../tree/title";
import { useEffect, useMemo, useRef, useState } from "react";

import {
  Command,
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandItem,
  CommandLineInput,
  CommandList,
  CommandShortcut,
} from "../../ui/command";
import { FLAT_SHADE } from "../env/design";
import { useT } from "../env/env";
import type { Page } from "../port/model";
import type { Named } from "../port/port";
import type { Pages } from "../tree/tree";
import { findPages, findTrashed, pathOf } from "./search";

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
  pages: held,
  open,
  picking,
  close,
  go,
  pick,
  make,
  restore,
  commands,
  start = "",
  under,
  allow,
  top,
}: {
  // The pages the screen holds, trashed ones too.
  pages: Pages;
  open: boolean;
  picking: boolean;
  close: () => void;
  go: (id: string) => void;
  pick: (page: string | { title: string }) => void;
  // Absent where the palette only picks a page: nothing is made from it.
  make?: (title: string) => void;
  // Absent for a reader: the trash is listed with nothing to press.
  restore?: (id: string) => void;
  commands: PaletteCommand[];
  // What the field holds as it opens.
  start?: string;
  // Narrows the field to the pages below one, as `searchUnder` finds
  // them; nothing is made or run then.
  under?: (query: string) => Promise<Named[]>;
  // Which pages may be picked, and the pick of no page above, for a
  // pick that says where a page goes.
  allow?: (page: Page) => boolean;
  top?: () => void;
}) {
  const { t } = useT();
  const [query, setQuery] = useState(start);
  const q = query.trim().toLowerCase();

  const found = useMemo(
    () => findPages(held, q, t, allow),
    [held, q, t, allow],
  );
  // What was found is one page's: `of` says which, so another's is
  // never shown.
  const [below, setBelow] = useState<{
    of: typeof under;
    q: string;
    named: Named[];
  }>();
  if (!open && below) setBelow(undefined);
  useEffect(() => {
    if (!open || !under || !q) return;
    let current = true;
    const answer = (named: Named[]) =>
      current && setBelow({ of: under, q, named });
    // Asked once the typing stops, not at every key.
    const wait = setTimeout(() => under(q).then(answer, () => answer([])), 150);
    return () => {
      current = false;
      clearTimeout(wait);
    };
  }, [open, under, q]);
  const answered = below?.of === under && below?.q === q;
  const pages = under ? [] : found;
  const inside = (under && answered && below?.named) || [];
  const { pages: trashed, all: trashWord } = findTrashed(held, q, t("trash"));
  const shownCommands =
    picking || under
      ? []
      : commands.filter((c) => !q || c.label.toLowerCase().includes(q));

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
      overlayClassName={FLAT_SHADE}
    >
      <Command shouldFilter={false} loop>
        <CommandLineInput
          value={query}
          onValueChange={setQuery}
          placeholder={
            under
              ? t("search")
              : !picking
                ? t("searchHint")
                : allow || top
                  ? t("row.moveTo")
                  : t("linkTo")
          }
        />
        <CommandList className="max-h-96">
          {/* Below one page, nothing is found or missed until the query
              is answered. */}
          {(!under || (q && answered)) && (
            <CommandEmpty>
              {trashWord ? t("trashEmpty") : t("nothingFound")}
            </CommandEmpty>
          )}
          {inside.length > 0 && (
            <CommandGroup heading={t("pages")}>
              {inside.map((p) => (
                <CommandItem
                  key={p.id}
                  value={`page-${p.id}`}
                  onSelect={() => done(() => go(p.id))}
                >
                  {p.file ? <FileIcon /> : <FileTextIcon />}
                  <span className="truncate">{p.name || t("untitled")}</span>
                  {p.where && (
                    <CommandShortcut className="max-w-[45%] truncate pl-3">
                      {p.where}
                    </CommandShortcut>
                  )}
                </CommandItem>
              ))}
            </CommandGroup>
          )}
          {picking && top && (
            <CommandGroup>
              <CommandItem value="top" onSelect={() => done(top)}>
                <ArrowUpToLineIcon />
                {t("row.top")}
              </CommandItem>
            </CommandGroup>
          )}
          {pages.length > 0 && (
            <CommandGroup heading={t("pages")}>
              {pages.map((p) => (
                <CommandItem
                  key={p.id}
                  value={`page-${p.id}`}
                  onSelect={() => done(() => (picking ? pick(p.id) : go(p.id)))}
                >
                  {p.file ? <FileIcon /> : <FileTextIcon />}
                  <span className="truncate">{pageTitle(p, t)}</span>
                  <CommandShortcut className="max-w-[45%] truncate pl-3">
                    {pathOf(held, p, t)}
                  </CommandShortcut>
                </CommandItem>
              ))}
            </CommandGroup>
          )}
          {q && !trashWord && !under && !allow && (picking || make) && (
            <CommandGroup heading={t("make")}>
              <CommandItem
                value="make"
                onSelect={() =>
                  done(() =>
                    picking
                      ? pick({ title: query.trim() })
                      : make?.(query.trim()),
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
          {!picking && !under && trashed.length > 0 && (
            <CommandGroup heading={t("trash")}>
              {trashed.map((p) => (
                <CommandItem
                  key={p.id}
                  value={`trash-${p.id}`}
                  disabled={!restore}
                  onSelect={() => done(() => restore?.(p.id))}
                >
                  {restore ? (
                    <RotateCcwIcon />
                  ) : p.file ? (
                    <FileIcon />
                  ) : (
                    <FileTextIcon />
                  )}
                  {restore && `${t("restore")}: `}
                  {pageTitle(p, t)}
                </CommandItem>
              ))}
            </CommandGroup>
          )}
        </CommandList>
      </Command>
    </CommandDialog>
  );
}
