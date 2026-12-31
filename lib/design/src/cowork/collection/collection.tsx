import {
  ArrowDownIcon,
  ArrowUpDownIcon,
  ArrowUpIcon,
  LayoutGridIcon,
  ListIcon,
  MoreHorizontalIcon,
  SearchIcon,
  UploadIcon,
} from "lucide-react";
import { useContext, useRef, useState } from "react";
import { createPortal } from "react-dom";

import { cn } from "../../lib/class-names";
import { Button } from "../../ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "../../ui/dropdown-menu";
import { VIEW_KEYS, VIEWS } from "../editor/keys";
import { useEnv } from "../env/env";
import { sendToFolder, useFolderUploads } from "../files/folder-uploads";
import { SendingLine } from "../files/sending-line";
import { uploadsOf } from "../files/upload";
import { useKeeps } from "../files/use-keeps";
import { Cards, Chips, useKind } from "../folder/folder-view";
import { kindOf } from "../folder/kinds";
import { ToolsSlot } from "../folder/tools";
import { useLayout } from "../folder/use-layout";
import type { Page, Value, ViewSort, ViewType } from "../port/model";
import type { CollectionActions, Drag } from "./actions";
import { BoardView } from "./board-view";
import { CalendarView } from "./calendar-view";
import { listed } from "./listed";
import { ListView } from "./list-view";
import { TableView } from "./table-view";
import { ariaKeys, keys } from "../../lib/keys";

const SORTS = ["order", "title", "changed", "type", "size"] as const;
const BUTTON =
  "flex h-7 items-center gap-1.5 rounded px-2 text-muted-foreground hover:bg-muted hover:text-foreground touch:h-11 touch:min-w-11";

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
  sort = { by: "order" },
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
  // The order the app asked for the pages of a folder in.
  sort?: ViewSort;
}) {
  const env = useEnv();
  const { t, files: port } = env;
  const [fresh, setFresh] = useState<string>();
  const [drag, setDrag] = useState<Drag | null>(null);

  const folder = !!page.folder;
  const sendings = useFolderUploads(folder ? page.id : null, actions.kept);
  const keeps = useKeeps(port);
  const picker = useRef<HTMLInputElement>(null);
  const all = folder ? items : listed(items, page.blocks);
  const [kind, pick] = useKind(all);
  const shown =
    kind === "all" ? all : all.filter((item) => kindOf(item) === kind);
  const [layout, showLayout] = useLayout(page.id, actions.layouts);
  // A folder's list is looked at as cards until its person picks a list.
  const cards = folder && view === "list" && layout === "cards";
  const slot = useContext(ToolsSlot);
  const upload = port && keeps && !readOnly && folder;
  const choose = () => picker.current?.click();

  const create = async (values: Record<string, Value> = {}) => {
    setFresh(await actions.create(values));
  };

  const props = {
    page,
    isDefault: view === page.view,
    children: shown,
    counts,
    actions,
    readOnly,
    fresh,
    done: () => setFresh(undefined),
    create,
    drag,
    setDrag,
    // Some left out, no row can be dragged to a place among them.
    sorted: folder && (sort.by !== "order" || kind !== "all"),
    ends: !folder,
  };

  const tools = folder && (
    <div className="flex items-center gap-2">
      <div role="group" aria-label={t("viewAs", { view: "" })} className="flex">
        {(["cards", "list"] as const).map((way) => {
          const Way = way === "cards" ? LayoutGridIcon : ListIcon;
          const on = view === "list" && layout === way;
          return (
            <button
              key={way}
              type="button"
              aria-pressed={on}
              aria-label={t(`folder.${way}`)}
              title={t(`folder.${way}`)}
              onClick={() => {
                showLayout(way);
                if (view !== "list") actions.showView("list");
              }}
              className={cn(
                "flex size-8 items-center justify-center rounded-md touch:size-11",
                on
                  ? "bg-accent text-foreground"
                  : "text-muted-foreground hover:text-foreground",
              )}
            >
              <Way aria-hidden className="size-4" />
            </button>
          );
        })}
      </div>
      <DropdownMenu>
        <DropdownMenuTrigger aria-label={t("folder.views")} className={BUTTON}>
          <MoreHorizontalIcon aria-hidden className="size-4" />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="w-auto min-w-44">
          {VIEWS.filter((v) => v !== "list").map((v) => (
            <DropdownMenuItem
              key={v}
              aria-current={view === v || undefined}
              onSelect={() => actions.showView(v)}
            >
              {t(`view.${v}`)}
            </DropdownMenuItem>
          ))}
          {!readOnly && view !== page.view && (
            <DropdownMenuItem onSelect={() => actions.setView(view)}>
              {t("makeDefaultView")}
            </DropdownMenuItem>
          )}
        </DropdownMenuContent>
      </DropdownMenu>
      {upload && (
        <button
          type="button"
          onClick={choose}
          className="flex h-8 items-center gap-2 rounded-md border border-border px-3 text-sm hover:bg-muted touch:h-11"
        >
          <UploadIcon aria-hidden className="size-4" />
          {t("folder.upload")}
        </button>
      )}
      {!readOnly && (
        <Button onClick={() => create()} className="px-3 touch:h-11">
          {t("newPage")}
        </Button>
      )}
    </div>
  );

  return (
    <section
      aria-label={t(`view.${view}`)}
      className={cn(
        "group/head animate-in duration-150 fade-in-0",
        folder ? "mt-5" : "mt-10",
      )}
      onDragEnd={() => setDrag(null)}
    >
      {folder ? (
        <>
          {slot ? (
            createPortal(tools, slot)
          ) : (
            <div className="mb-3 flex justify-end">{tools}</div>
          )}
          <div className="mb-5 flex flex-wrap items-center gap-2 text-sm">
            <Chips items={all} picked={kind} pick={pick} />
            <span className="ml-auto flex items-center gap-1">
              {actions.sortBy && (
                <DropdownMenu>
                  <DropdownMenuTrigger className={BUTTON}>
                    <ArrowUpDownIcon aria-hidden className="size-4" />
                    {t(`folder.sort.${sort.by}`)}
                    {sort.by !== "order" && (
                      <span className="sr-only">
                        {t(`folder.way.${sort.desc ? "desc" : "asc"}`)}
                      </span>
                    )}
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="end" className="w-auto min-w-40">
                    {SORTS.map((by) => {
                      const on = sort.by === by;
                      const Way = sort.desc ? ArrowDownIcon : ArrowUpIcon;
                      return (
                        <DropdownMenuItem
                          key={by}
                          aria-current={on || undefined}
                          // Picked again, it turns the other way about.
                          onSelect={() =>
                            actions.sortBy?.({
                              by,
                              desc: on && by !== "order" && !sort.desc,
                            })
                          }
                        >
                          <span className="flex-1">
                            {t(`folder.sort.${by}`)}
                          </span>
                          {on && by !== "order" && (
                            <>
                              <span className="sr-only">
                                {t(`folder.way.${sort.desc ? "desc" : "asc"}`)}
                              </span>
                              <Way aria-hidden />
                            </>
                          )}
                        </DropdownMenuItem>
                      );
                    })}
                  </DropdownMenuContent>
                </DropdownMenu>
              )}
              {actions.find && (
                <button
                  type="button"
                  aria-label={t("folder.find")}
                  title={t("folder.find")}
                  onClick={actions.find}
                  className={BUTTON}
                >
                  <SearchIcon className="size-4" />
                </button>
              )}
            </span>
          </div>
        </>
      ) : (
        <div className="mb-2 flex items-center gap-1 text-sm">
          <div
            role="tablist"
            aria-label={t("viewAs", { view: "" })}
            // Narrower than its names, it scrolls rather than break one.
            className="flex min-w-0 items-center gap-1 overflow-x-auto"
          >
            {VIEWS.map((v, i) => (
              <button
                key={v}
                type="button"
                role="tab"
                aria-selected={view === v}
                aria-keyshortcuts={ariaKeys(`Control+Alt+${i + 1}`)}
                title={`${t(`view.${v}`)} (${keys(VIEW_KEYS[i]!)})`}
                onClick={() => actions.showView(v)}
                className={cn(
                  "flex min-h-7 shrink-0 items-center justify-center gap-2 rounded px-2 whitespace-nowrap touch:h-11 touch:min-w-11 touch:px-3",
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
      )}
      <div key={view} className="animate-in duration-150 fade-in-0">
        {cards && (
          <Cards
            items={shown}
            counts={counts}
            fresh={fresh}
            done={props.done}
            actions={actions}
            readOnly={readOnly}
            choose={upload ? choose : undefined}
          />
        )}
        {view === "list" && !cards && <ListView {...props} />}
        {view === "table" && <TableView {...props} />}
        {view === "board" && <BoardView {...props} />}
        {view === "calendar" && <CalendarView {...props} />}
      </div>
      {folder && shown.length === 0 && sendings.length === 0 && (
        <p className="px-1.5 py-2 text-sm text-muted-foreground">
          {t("folder.empty")}
        </p>
      )}
      {port &&
        sendings.map((s) => (
          <SendingLine key={s.key} s={s} uploads={uploadsOf(port)} />
        ))}
      {actions.showMore && (
        <button type="button" onClick={actions.showMore} className={BUTTON}>
          {t("folder.showMore")}
        </button>
      )}
      {upload && (
        <input
          ref={picker}
          type="file"
          multiple
          hidden
          onChange={(e) => {
            const chosen = [...(e.target.files ?? [])];
            // The same one may be chosen again.
            e.target.value = "";
            sendToFolder(env, page.id, chosen);
          }}
        />
      )}
    </section>
  );
}
