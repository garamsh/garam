import { MoreHorizontalIcon } from "lucide-react";
import { useState } from "react";

import { cn } from "../../lib/utils";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "../../ui/dropdown-menu";
import { VIEW_KEYS, VIEWS } from "../editor/keys";
import { useT } from "../env/env";
import type { Page, Value, ViewType } from "../port/model";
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
  view = page.view,
  items,
  counts,
  readOnly,
  actions,
}: {
  // The page whose pages inside are shown, and its sheet.
  page: Page;
  // The view this person looks at, where it is not the page's own.
  view?: ViewType;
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
    isDefault: view === page.view,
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
      aria-label={t(`view.${view}`)}
      className="group/head mt-10 animate-in duration-150 fade-in-0"
      onDragEnd={() => setDrag(null)}
    >
      <div className="mb-2 flex items-center gap-1 text-sm">
        <div
          role="tablist"
          aria-label={t("viewAs", { view: "" })}
          className="flex items-center gap-1"
        >
          {VIEWS.map((v, i) => (
            <button
              key={v}
              type="button"
              role="tab"
              aria-selected={view === v}
              aria-keyshortcuts={`Control+Alt+${i + 1}`}
              title={`${t(`view.${v}`)} · ${VIEW_KEYS[i]}`}
              onClick={() => actions.showView(v)}
              className={cn(
                "flex h-7 items-center justify-center gap-2 rounded px-2 touch:h-11 touch:min-w-11 touch:px-3",
                view === v
                  ? "bg-muted font-medium text-foreground"
                  : "text-muted-foreground hover:text-foreground",
              )}
            >
              {t(`view.${v}`)}
            </button>
          ))}
        </div>
        {!readOnly && view !== page.view && (
          <DropdownMenu>
            <DropdownMenuTrigger
              aria-label={t("more")}
              className="flex size-7 items-center justify-center rounded text-muted-foreground hover:bg-muted touch:size-11"
            >
              <MoreHorizontalIcon className="size-4" />
            </DropdownMenuTrigger>
            <DropdownMenuContent align="start" className="w-auto min-w-44">
              <DropdownMenuItem onSelect={() => actions.setView(view)}>
                {t("makeDefaultView")}
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        )}
      </div>
      <div key={view} className="animate-in duration-150 fade-in-0">
        {view === "list" && <ListView {...props} />}
        {view === "table" && <TableView {...props} />}
        {view === "board" && <BoardView {...props} />}
        {view === "calendar" && <CalendarView {...props} />}
      </div>
    </section>
  );
}
