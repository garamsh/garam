import type { CollectionActions } from "@garam/design/cowork/collection/actions";
import { useShownSort } from "@garam/design/cowork/collection/use-shown-sort";
import type { useShownView } from "@garam/design/cowork/collection/use-shown-view";
import type { usePage } from "@garam/design/cowork/page/use-page";
import type { Page, ViewType } from "@garam/design/cowork/port/model";
import { childrenOf, moveTargets } from "@garam/design/cowork/tree/tree";
import { useEffect, useState } from "react";

import type { CoworkSpace, Sheet } from "../core/coworkCore";
import { useT } from "../i18n";
import { message } from "../lib/message";
import { useReturnable } from "../menu/places";
import { follows, isBuiltin } from "./coworkModel";
import type { Port } from "./coworkPort";
import type { useSheetWrites } from "./useSheetWrites";

// The rows of a list drawn at once (ADR-0388 decision 7).
const ROWS = 200;

// The words of a line without its marks, for a card.
const plain = (html: string) =>
  new DOMParser().parseFromString(html, "text/html").body.textContent ?? "";

// The pages inside the open one: which view shows them, in what order
// and how many of them.
export function useInside(
  port: Port,
  id: string,
  all: Record<string, Page>,
  pages: Record<string, Page>,
  shown: ReturnType<typeof useShownView>,
  setFailure: (failure: string) => void,
) {
  const t = useT();
  // The rows the server last answered, and of which page.
  const [items, setItems] = useState<{ of: string; rows: Page[] }>();
  const view = shown.view ?? "list";
  useReturnable("cowork.view", view, shown.showView);
  const { sort, sortBy } = useShownSort(id, port.sorts);
  // The rows drawn of a long list; more as the person asks.
  const [shownRows, setShownRows] = useState(ROWS);
  const inside = childrenOf(all, id);
  // A table or a board is filtered and ordered by the server.
  const sorted = view === "list" && sort.by !== "order";
  useEffect(() => {
    if (view === "list" && !sorted) return;
    let current = true;
    port.queryView(id, view, { sort }).then(
      ({ pages: rows }) => current && setItems({ of: id, rows }),
      (error: unknown) => current && setFailure(message(error, t)),
    );
    return () => {
      current = false;
    };
  }, [port, id, view, pages, sorted, sort.by, sort.desc]);

  // Until the server answers an order just picked, the rows before
  // stay: the ones it answered of this page, or else the page's own.
  const answered = items?.of === id ? items.rows : undefined;
  const rows =
    view === "list"
      ? sorted
        ? (answered ?? inside)
        : inside
      : (answered ?? []);
  // A calendar and a board draw every row; a list and a table draw more
  // as asked.
  const cut = view === "list" || view === "table";
  const showMore = () => setShownRows((n) => n + ROWS);
  return { view, sort, sortBy, shownRows, showMore, inside, rows, cut };
}

type Writes = ReturnType<typeof useSheetWrites>;

// What the person does to the pages inside and to how they are shown.
export function pageCollection({
  cowork,
  port,
  id,
  p,
  page,
  all,
  inside,
  rows,
  cut,
  shownRows,
  showMore,
  sortBy,
  shown,
  own,
  open,
  find,
  move,
  pickPage,
  trashed,
  write,
  quietly,
  inTurn,
  changeSheet,
  addProp,
  properties,
  addOption,
  setValue,
}: {
  cowork: CoworkSpace;
  port: Port;
  id: string;
  p: ReturnType<typeof usePage>;
  page: Page;
  all: Record<string, Page>;
  inside: Page[];
  rows: Page[];
  cut: boolean;
  shownRows: number;
  showMore: () => void;
  sortBy: CollectionActions["sortBy"];
  shown: ReturnType<typeof useShownView>;
  // Whether a property may be renamed, moved or removed, saying why not.
  own: (prop: string) => boolean;
  open: (to: string | null) => void;
  find: (id: string) => void;
  move: (id: string, parent: string | null) => void;
  pickPage: (
    done: (picked: string | { title: string }) => void,
    narrow?: { allow?: (page: Page) => boolean; top?: () => void },
  ) => void;
  trashed: (id: string, title: string) => void;
} & Writes) {
  const choose = (choice: Parameters<Port["choose"]>[1]) => {
    port.choose(id, choice);
    const now = port.stored(id);
    if (now) p.adopt(port.page(now));
  };
  // Makes a view the one the page opens with: the sheet's first, for
  // everyone. A server that knows no folders holds no list view, so
  // there a list is kept on this PC.
  const opensWith = (next: ViewType) => {
    shown.showView(next);
    if (next === "list" && !port.folders()) return choose({ view: next });
    port.choose(id, { view: undefined });
    quietly(
      changeSheet(id, (sheet) => {
        const views = sheet.views ?? [];
        const held = views.find((v) => String(v.layout) === next);
        const first = {
          ...(held ?? {
            id: next,
            name: next,
            layout: next,
            ...(next === "board" && { groupBy: page.group ?? "status" }),
            ...(next === "calendar" && { dateBy: page.dateProp ?? "when" }),
          }),
        };
        // An untouched table first says nothing, so one chosen takes
        // another ID.
        if (first.id === "table") first.id = "shown";
        return {
          ...sheet,
          views: [first, ...views.filter((v) => v !== held)] as Sheet["views"],
        };
      }),
    );
  };
  const collection: CollectionActions = {
    go: open,
    mayWrite: (child) => {
      const role = port.stored(child.id)?.role;
      return role === "edit" || role === "manage";
    },
    sortBy,
    find: () => find(id),
    layouts: port.layouts,
    peek: (child) =>
      port.getPage(child).then((read) =>
        read.blocks
          .filter((b) => b.type !== "hidden")
          .map((b) => plain(b.text))
          .filter(Boolean)
          .join("\n"),
      ),
    ...(cut &&
      rows.length > shownRows && {
        showMore,
      }),
    trash: (child) =>
      quietly(
        write(port.trashPage(child)).then(() =>
          trashed(child, all[child]?.title ?? ""),
        ),
      ),
    move: (child) =>
      pickPage(
        (picked) => {
          if (typeof picked === "string") move(child, picked);
        },
        {
          allow: moveTargets(all, child, (to) => {
            const role = port.stored(to.id)?.role;
            return role === "edit" || role === "manage";
          }),
          top: () => move(child, null),
        },
      ),
    create: (values) =>
      inTurn(async () => {
        const made = await port.createPage(id, inside.at(-1)?.id);
        if (Object.keys(values).length)
          await port.setPageValues(made.id, values);
        return made.id;
      }),
    showView: shown.showView,
    setView: opensWith,
    setTitle: (child, title) =>
      inTurn(async () => {
        const now = await cowork.pages.get(child);
        await port.changePage(child, { title }, now.version);
      }),
    setValue: (child, prop, value) => setValue(child, prop, value),
    movePage: (child, before) =>
      quietly(
        inTurn(() => port.movePage(child, id, follows(all, id, child, before))),
      ),
    moveProp: (prop, before) => {
      if (!own(prop)) return;
      properties(id, (defs) => {
        const next = defs.filter((d) => d.id !== prop);
        const moved = defs.find((d) => d.id === prop);
        // The built-in columns stand first: before one of them is first
        // of the page's own.
        const at =
          before && isBuiltin(before)
            ? 0
            : next.findIndex((d) => d.id === before);
        if (moved) next.splice(at < 0 ? next.length : at, 0, moved);
        return next;
      });
    },
    addProp: (title, kind) => addProp(id, title, kind),
    renameProp: (prop, title) => {
      if (own(prop))
        properties(id, (defs) =>
          defs.map((d) => (d.id === prop ? { ...d, name: title } : d)),
        );
    },
    removeProp: (prop) => {
      if (own(prop))
        properties(id, (defs) => defs.filter((d) => d.id !== prop));
    },
    addOption: (prop, title) => addOption(id, prop, title),
    setGroup: (group) => choose({ group }),
    setDateProp: (dateProp) => choose({ dateProp }),
    setColumns: (columns) => choose({ columns }),
    handTo: open,
  };

  return { collection, opensWith };
}
