import { useState } from "react";

import { cn } from "../../lib/utils";
import { VIEW_KEYS, VIEWS } from "../editor/keys";
import { useT } from "../env/env";
import type { Page, Value } from "../port/model";
import type { CollectionActions, Drag } from "./actions";
import { BoardView } from "./board-view";
import { CalendarView } from "./calendar-view";
import { ListView } from "./list-view";
import { TableView } from "./table-view";

// A page's children shown as one collection: the same pages as a list,
// a table, a board or a calendar, switched by a word that shows on
// hover. Nothing about the pages changes with the view.
export function Collection({
  page,
  items,
  counts,
  readOnly,
  actions,
}: {
  // The page whose pages inside are shown, and its sheet.
  page: Page;
  // The pages inside, as the view of the page's kind has them: the
  // server filters and orders them.
  items: Page[];
  // How many pages each of them holds.
  counts: Record<string, number>;
  readOnly: boolean;
  actions: CollectionActions;
}) {
  const { t } = useT();
  const [fresh, setFresh] = useState<string>();
  const [drag, setDrag] = useState<Drag | null>(null);

  const create = async (values: Record<string, Value> = {}) => {
    setFresh(await actions.create(values));
  };

  const props = {
    page,
    children: items,
    counts,
    actions,
    readOnly,
    fresh,
    done: () => setFresh(undefined),
    create,
    drag,
    setDrag,
  };

  return (
    <section
      aria-label={t(`view.${page.view}`)}
      className="group/head mt-10 animate-in duration-150 fade-in-0"
      onDragEnd={() => setDrag(null)}
    >
      <div
        role="tablist"
        aria-label={t("viewAs", { view: "" })}
        className="mb-2 flex items-center gap-1 text-sm"
      >
        {VIEWS.map((v, i) => (
          <button
            key={v}
            type="button"
            role="tab"
            aria-selected={page.view === v}
            aria-keyshortcuts={`Control+Alt+${i + 1}`}
            title={`${t(`view.${v}`)} · ${VIEW_KEYS[i]}`}
            onClick={() => actions.setView(v)}
            className={cn(
              "flex h-7 items-center justify-center gap-2 rounded px-2 touch:h-11 touch:min-w-11 touch:px-3",
              page.view === v
                ? "bg-muted font-medium text-foreground"
                : "text-muted-foreground hover:text-foreground",
            )}
          >
            {t(`view.${v}`)}
          </button>
        ))}
      </div>
      <div key={page.view} className="animate-in duration-150 fade-in-0">
        {page.view === "list" && <ListView {...props} />}
        {page.view === "table" && <TableView {...props} />}
        {page.view === "board" && <BoardView {...props} />}
        {page.view === "calendar" && <CalendarView {...props} />}
      </div>
    </section>
  );
}
