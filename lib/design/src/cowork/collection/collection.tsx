import {
  ArrowDownIcon,
  ArrowUpDownIcon,
  ArrowUpIcon,
  MoreHorizontalIcon,
  SearchIcon,
  UploadIcon,
} from "lucide-react";
import { useRef, useState } from "react";

import { cn } from "../../lib/utils";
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
import type { Page, Value, ViewSort, ViewType } from "../port/model";
import type { CollectionActions, Drag } from "./actions";
import { BoardView } from "./board-view";
import { CalendarView } from "./calendar-view";
import { listed } from "./listed";
import { ListView } from "./list-view";
import { NewRow } from "./shared";
import { TableView } from "./table-view";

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
  const shown = folder ? items : listed(items, page.blocks);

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
    sorted: folder && sort.by !== "order",
    ends: !folder,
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
        {folder && (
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
                        <span className="flex-1">{t(`folder.sort.${by}`)}</span>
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
        )}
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
      {folder && !readOnly && (
        <div className="mt-1 flex flex-wrap items-center gap-1">
          <NewRow onClick={() => create()} className="w-auto" />
          {port && keeps && (
            <>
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
              <button
                type="button"
                onClick={() => picker.current?.click()}
                className={BUTTON}
              >
                <UploadIcon aria-hidden className="size-4" />
                {t("folder.addFiles")}
              </button>
            </>
          )}
        </div>
      )}
    </section>
  );
}
