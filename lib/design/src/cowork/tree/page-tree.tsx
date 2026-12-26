import {
  BookOpenIcon,
  ChevronRightIcon,
  FileTextIcon,
  FolderIcon,
  MoreHorizontalIcon,
  PlusIcon,
  TriangleAlertIcon,
  UploadIcon,
  UsersIcon,
} from "lucide-react";
import { pageTitle } from "./title";
import {
  type ComponentType,
  type ReactNode,
  useState,
  type CSSProperties,
} from "react";

import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuTrigger,
} from "../../ui/dropdown-menu";
import { cn } from "../../lib/utils";
import { droppedFiles } from "../files/folder-uploads";
import { useKeeps } from "../files/use-keeps";
import { useUploads } from "../files/upload";
import { useLongPress } from "../../hooks/use-long-press";
import { reveal } from "../env/design";
import { useDesign, useEnv, useT } from "../env/env";
import { MenuEntries } from "../page/menu-entries";
import { trashEntry } from "../page/more";
import type { Page, Role } from "../port/model";
import {
  canEdit,
  childrenOf,
  dropPlacement,
  moveChangesAccess,
  type Pages,
  type Place,
  placement,
} from "./tree";

type Drop = { id: string; where: "before" | "inside" | "after" };

// A page moved: under `parent`, before `before` (last where null), and
// whether it now takes its access from other pages, which the app says
// after the move with the way back, rather than asking before it.
export interface TreeMove {
  id: string;
  parent: string | null;
  before: string | null;
  changesAccess: boolean;
  // A folder went under a page, where it is drawn as a page (ADR-0388).
  folderNested: boolean;
}

// Cowork's tree of pages (ADR-0362): a page dragged onto another's
// middle goes inside it, onto its edge beside it. The tree is one Tab
// stop, on the page open (or the first row); Up and Down move along the
// rows in sight, Right folds a row's pages out and then enters them,
// Left folds them in and then goes to the parent, Enter opens it. It
// draws every page it is given and hides none: an app with tasks reads
// `pages` without them (`listPages`' `withoutTasks`).
export function PageTree({
  pages,
  current,
  roleOn,
  rules,
  onOpen,
  onNewPage,
  onMove,
  onFolder,
  mayBeFolder = () => true,
  onDuplicate,
  mayDuplicate = () => true,
  onTrash,
  mayTrash,
  onFiles,
  iconOf = () => FileTextIcon,
  skills,
}: {
  pages: Pages;
  current: string | null;
  // The person's role on a page; a row that may not be changed has no
  // controls.
  roleOn: (page: Page) => Role | null;
  // What a move is judged against to say whether it changes access.
  rules: { owner: string; orgDefault: Role };
  onOpen: (id: string) => void;
  onNewPage: (parent: string) => void;
  onMove: (move: TreeMove) => void;
  // Where the app makes folders, a top row's menu makes a page a folder
  // or back. Making a new one is the app's menu and palette.
  onFolder?: (id: string, on: boolean) => void;
  // Whether a top page may be marked: a page's kind is the app's to
  // know, and a file, a canvas or a room is no folder.
  mayBeFolder?: (page: Page) => boolean;
  // Copies a page beside itself. Offered to whoever may write the page,
  // where `mayDuplicate` accepts it.
  onDuplicate?: (id: string) => void;
  mayDuplicate?: (page: Page) => boolean;
  // Where given, a row's menu puts its page in the trash, with the pages
  // inside it; the app says so, with the way back.
  onTrash?: (id: string) => void;
  // Whether this person may: whoever may edit the page, unless the app
  // knows better.
  mayTrash?: (page: Page) => boolean;
  // Files let go on a folder's row, and whether a directory, which is not
  // taken, was among them.
  onFiles?: (id: string, files: File[], directory: boolean) => void;
  // The icon a row's kind has elsewhere in the app: a room, a file and a
  // canvas are pages of the tree too.
  iconOf?: (page: Page) => ComponentType<{ className?: string }>;
  // Given where the server knows skills: the skills' row, drawn while
  // the organization has no page for them yet.
  skills?: { current: boolean; onOpen: () => void };
}) {
  const { t } = useT();
  const { people, teams, files } = useEnv();
  const design = useDesign();
  const keeps = useKeeps(files);
  const [dragging, setDragging] = useState<string | null>(null);
  const [drop, setDrop] = useState<Drop | null>(null);
  const [open, setOpen] = useState<Record<string, boolean>>({});
  // The row whose menu is open, reached from the keyboard with the
  // menu key or Shift+F10.
  const [menuFor, setMenuFor] = useState<string | null>(null);
  const press = useLongPress();

  const move = (id: string, parent: string | null, before: string | null) =>
    onMove({
      id,
      parent,
      before,
      folderNested: !!pages[id]?.folder && parent !== null,
      changesAccess: moveChangesAccess(
        pages,
        id,
        parent,
        { ...rules, teams },
        people.map((p) => p.id),
      ),
    });

  const place = (p: Page, how: Place) => {
    const to = placement(pages, p, how);
    if (!to) return;
    move(p.id, to.parent, to.before);
    if (how === "in" && to.parent) {
      const into = to.parent;
      setOpen((o) => ({ ...o, [into]: true }));
    }
    requestAnimationFrame(() =>
      document.querySelector<HTMLElement>(`[data-tree-row="${p.id}"]`)?.focus(),
    );
  };

  // The row the focus goes to once its own page has left the tree.
  const [after] = useState(() => new Map<string, string>());
  const trash = (p: Page, run: (id: string) => void) => {
    const siblings = childrenOf(pages, p.parent);
    const at = siblings.findIndex((x) => x.id === p.id);
    const next = (siblings[at + 1] ?? siblings[at - 1])?.id ?? p.parent;
    if (next) after.set(p.id, next);
    run(p.id);
  };

  const finish = () => {
    if (dragging && drop) {
      const target = pages[drop.id];
      const to = target && dropPlacement(pages, dragging, target, drop.where);
      if (to) {
        move(dragging, to.parent, to.before);
        if (drop.where === "inside")
          setOpen((o) => ({ ...o, [target.id]: true }));
      }
    }
    setDragging(null);
    setDrop(null);
  };

  // A page's ancestors stay unfolded, so the page open is in sight.
  const shownOpen = (p: Page) => {
    if (open[p.id] !== undefined) return open[p.id];
    let at = current ? pages[current] : undefined;
    while (at) {
      if (at.parent === p.id) return true;
      at = at.parent ? pages[at.parent] : undefined;
    }
    return false;
  };

  // What is on its way into each folder, and what could not be sent:
  // the lines themselves stand on the folder's own page.
  const sendings = useUploads(files).filter((s) => s.folder);
  const sendingInto = (id: string) => {
    const into = sendings.filter((s) => s.host === id && s.state !== "done");
    if (into.some((s) => s.state === "failed" || s.state === "cancelFailed"))
      return "notSent";
    return into.length ? "sending" : null;
  };

  const tops = childrenOf(pages, null);
  // The row Tab lands on: the page open where its row is in sight.
  const inSight = (id: string | null): boolean => {
    const p = id ? pages[id] : undefined;
    if (!p) return false;
    return (
      p.parent === null || (shownOpen(pages[p.parent]) && inSight(p.parent))
    );
  };
  const tabStop = inSight(current) ? current : (tops[0]?.id ?? null);

  const row = (p: Page, depth: number): ReactNode => {
    const kids = childrenOf(pages, p.id);
    const unfolded = shownOpen(p);
    const mark = drop?.id === p.id ? drop.where : null;
    // The skills' page stays where it is, under its own name.
    const kept = p.reserved === "skills";
    const editable = canEdit(roleOn(p));
    const movable = editable && !kept;
    const trashable = !kept && !!onTrash && (mayTrash ? mayTrash(p) : editable);
    const controls = editable || trashable;
    const Icon = kept ? BookOpenIcon : p.folder ? FolderIcon : iconOf(p);
    const takesFiles = !!p.folder && !!onFiles && editable && keeps;
    const into = p.folder ? sendingInto(p.id) : null;
    return (
      // A tree owns items and groups, so the list item says nothing.
      <li key={p.id} role="none">
        <div
          {...press}
          onPointerDown={(e) => {
            // A finger held on a row asks for its menu, not for a drag.
            e.currentTarget.draggable = !kept && e.pointerType !== "touch";
            press.onPointerDown(e);
          }}
          draggable={!kept}
          onDragStart={(e) => {
            e.dataTransfer.effectAllowed = "move";
            setDragging(p.id);
          }}
          onDragOver={(e) => {
            if (takesFiles && e.dataTransfer.types.includes("Files")) {
              e.preventDefault();
              e.dataTransfer.dropEffect = "copy";
              return;
            }
            if (!dragging || dragging === p.id) return;
            e.preventDefault();
            const box = e.currentTarget.getBoundingClientRect();
            const y = (e.clientY - box.top) / box.height;
            const where = y < 0.25 ? "before" : y > 0.75 ? "after" : "inside";
            if (drop?.id !== p.id || drop.where !== where)
              setDrop({ id: p.id, where });
          }}
          onDrop={(e) => {
            if (!takesFiles || !e.dataTransfer.types.includes("Files"))
              return finish();
            e.preventDefault();
            const dropped = droppedFiles(e.dataTransfer);
            onFiles(p.id, dropped.files, dropped.directory);
          }}
          onDragEnd={() => {
            setDragging(null);
            setDrop(null);
          }}
          style={{ paddingLeft: 12 + (depth - 1) * 20 }}
          className={cn(
            "group/item relative flex h-8 cursor-pointer items-center gap-2.5 rounded-md pr-1 text-sm focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none touch:h-11",
            current === p.id
              ? "bg-sidebar-accent font-medium text-sidebar-accent-foreground"
              : "text-sidebar-foreground hover:bg-sidebar-accent/60",
            dragging === p.id && "opacity-40",
            mark === "inside" && "bg-primary/10 ring-1 ring-primary/40",
            mark === "before" && "shadow-[0_-2px_0_0_var(--color-primary)]",
            mark === "after" && "shadow-[0_2px_0_0_var(--color-primary)]",
          )}
          onClick={() => onOpen(p.id)}
          tabIndex={p.id === tabStop ? 0 : -1}
          data-tree-row={p.id}
          role="treeitem"
          aria-level={depth}
          aria-expanded={kids.length ? unfolded : undefined}
          aria-selected={current === p.id}
          aria-current={current === p.id ? "page" : undefined}
          onKeyDown={(e) => {
            if (e.target !== e.currentTarget) return;
            const rows = [
              ...(e.currentTarget
                .closest("[role=tree]")
                ?.querySelectorAll<HTMLElement>("[data-tree-row]") ?? []),
            ];
            const at = rows.indexOf(e.currentTarget);
            const focusRow = (el?: HTMLElement | null) => el?.focus();
            if (e.key === "ContextMenu" || (e.shiftKey && e.key === "F10")) {
              if (!controls) return;
              setMenuFor(p.id);
            } else if (e.altKey && e.key.startsWith("Arrow")) {
              if (!movable) return;
              place(
                p,
                (
                  {
                    ArrowUp: "up",
                    ArrowDown: "down",
                    ArrowRight: "in",
                    ArrowLeft: "out",
                  } as const
                )[e.key as "ArrowUp"],
              );
            } else if (e.key === "Enter" || e.key === " ") onOpen(p.id);
            else if (e.key === "ArrowDown") focusRow(rows[at + 1]);
            else if (e.key === "ArrowUp") focusRow(rows[at - 1]);
            else if (e.key === "Home") focusRow(rows[0]);
            else if (e.key === "End") focusRow(rows.at(-1));
            else if (e.key === "ArrowRight") {
              if (!kids.length) return;
              if (!unfolded) setOpen((o) => ({ ...o, [p.id]: true }));
              else focusRow(rows[at + 1]);
            } else if (e.key === "ArrowLeft") {
              if (kids.length && unfolded)
                setOpen((o) => ({ ...o, [p.id]: false }));
              else if (p.parent)
                focusRow(
                  rows.find((r) => r.dataset.treeRow === p.parent) ?? null,
                );
            } else return;
            e.preventDefault();
          }}
        >
          {/* A page with pages under it gives its icon's place to the
              fold while it is pointed at, and always under a finger,
              which points at nothing. */}
          <span className="relative flex size-4 shrink-0">
            <Icon
              className={cn(
                "size-4 text-muted-foreground",
                kids.length > 0 &&
                  "group-focus-within/item:invisible group-hover/item:invisible touch:invisible",
              )}
            />
            {kids.length > 0 && (
              <button
                type="button"
                tabIndex={-1}
                aria-hidden
                onClick={(e) => {
                  e.stopPropagation();
                  setOpen((o) => ({ ...o, [p.id]: !unfolded }));
                }}
                className="absolute -inset-1 flex items-center justify-center rounded text-muted-foreground opacity-0 group-focus-within/item:opacity-100 group-hover/item:opacity-100 hover:bg-muted touch:-inset-3.5 touch:opacity-100"
              >
                <ChevronRightIcon
                  className={cn(
                    "size-4 transition-transform duration-100",
                    unfolded && "rotate-90",
                  )}
                />
              </button>
            )}
          </span>
          <span
            className={cn(
              "min-w-0 flex-1 truncate",
              !p.title && !kept && "text-muted-foreground",
            )}
          >
            {p.folder && !p.title ? t("untitledFolder") : pageTitle(p, t)}
          </span>
          {into && (
            <span
              role="img"
              aria-label={t(`tree.${into}`)}
              title={t(`tree.${into}`)}
              className={
                into === "notSent"
                  ? "text-destructive"
                  : "text-muted-foreground"
              }
            >
              {into === "notSent" ? (
                <TriangleAlertIcon className="size-3.5" />
              ) : (
                <UploadIcon className="size-3.5" />
              )}
            </span>
          )}
          {(p.shared ?? !!p.share) && (
            <span title={t("shareChanged")} className="text-muted-foreground">
              <UsersIcon className="size-3.5" />
            </span>
          )}
          {controls && (
            // They take no room until the row is pointed at or holds
            // the focus, so a name is cut no sooner than it must be.
            // Under a finger they are not shown: holding the row opens
            // the menu, which hangs from where its button lies.
            <span className="-ml-1 hidden shrink-0 justify-end group-focus-within/item:flex group-hover/item:flex has-data-[state=open]:flex touch:pointer-events-none touch:absolute touch:right-1 touch:flex touch:opacity-0">
              {editable && (
                <button
                  type="button"
                  tabIndex={-1}
                  aria-label={t("block.subpage")}
                  title={t("block.subpage")}
                  onClick={(e) => {
                    e.stopPropagation();
                    setOpen((o) => ({ ...o, [p.id]: true }));
                    onNewPage(p.id);
                  }}
                  className={cn(
                    "flex size-6 items-center justify-center rounded text-muted-foreground hover:bg-muted touch:size-11",
                    reveal(design, "item"),
                  )}
                >
                  <PlusIcon className="size-3.5" />
                </button>
              )}
              <DropdownMenu
                open={menuFor === p.id}
                onOpenChange={(on) => setMenuFor(on ? p.id : null)}
              >
                <DropdownMenuTrigger
                  data-more
                  tabIndex={-1}
                  aria-label={t("pageMenu")}
                  title={t("pageMenu")}
                  onClick={(e) => e.stopPropagation()}
                  className={cn(
                    "flex size-6 items-center justify-center rounded text-muted-foreground hover:bg-muted touch:size-11",
                    reveal(design, "item"),
                  )}
                >
                  <MoreHorizontalIcon className="size-3.5" />
                </DropdownMenuTrigger>
                <DropdownMenuContent
                  align="start"
                  className="w-auto min-w-52"
                  // A click on a line is the menu's, not the row's.
                  onClick={(e) => e.stopPropagation()}
                  onCloseAutoFocus={(e) => {
                    e.preventDefault();
                    const row = after.get(p.id) ?? p.id;
                    after.delete(p.id);
                    document
                      .querySelector<HTMLElement>(`[data-tree-row="${row}"]`)
                      ?.focus();
                  }}
                >
                  <MenuEntries
                    entries={[
                      ...(editable
                        ? [
                            {
                              id: "subpage",
                              label: t("block.subpage"),
                              run: () => {
                                setOpen((o) => ({ ...o, [p.id]: true }));
                                onNewPage(p.id);
                              },
                            },
                          ]
                        : []),
                      ...(movable
                        ? (
                            [
                              ["up", "moveUp", "Alt ↑"],
                              ["down", "moveDown", "Alt ↓"],
                              ["in", "moveIn", "Alt →"],
                              ["out", "moveOut", "Alt ←"],
                            ] as const
                          ).map(([how, word, shortcut]) => ({
                            id: how,
                            label: t(word),
                            shortcut,
                            run: () => place(p, how),
                          }))
                        : []),
                      ...(movable &&
                      onFolder &&
                      p.parent === null &&
                      (p.folder || mayBeFolder(p))
                        ? [
                            {
                              id: "folder",
                              label: t(p.folder ? "makePage" : "makeFolder"),
                              run: () => onFolder(p.id, !p.folder),
                            },
                          ]
                        : []),
                      ...(editable &&
                      !p.reserved &&
                      onDuplicate &&
                      mayDuplicate(p)
                        ? [
                            {
                              id: "duplicate",
                              label: t("duplicate"),
                              run: () => onDuplicate(p.id),
                            },
                          ]
                        : []),
                      ...(trashable
                        ? [trashEntry(t, () => trash(p, onTrash))]
                        : []),
                    ]}
                  />
                </DropdownMenuContent>
              </DropdownMenu>
            </span>
          )}
        </div>
        {unfolded && kids.length > 0 && (
          <ul
            role="group"
            // A line under the icon of the page above, down its pages.
            className="relative before:pointer-events-none before:absolute before:inset-y-0 before:left-(--line) before:w-px before:bg-border"
            style={
              { "--line": `${19.5 + (depth - 1) * 20}px` } as CSSProperties
            }
          >
            {kids.map((k) => row(k, depth + 1))}
          </ul>
        )}
      </li>
    );
  };

  return (
    <ul
      role="tree"
      aria-label={t("pages")}
      className="animate-in duration-200 fade-in-0"
    >
      {tops.map((p) => row(p, 1))}
      {skills && !Object.values(pages).some((p) => p.reserved === "skills") && (
        <li role="none">
          <div
            role="treeitem"
            data-tree-row="skills"
            aria-level={1}
            aria-selected={skills.current}
            aria-current={skills.current ? "page" : undefined}
            tabIndex={skills.current || !tops.length ? 0 : -1}
            onClick={skills.onOpen}
            onKeyDown={(e) => {
              if (e.key === "Enter" || e.key === " ") skills.onOpen();
              else if (e.key === "ArrowUp") {
                const rows = e.currentTarget
                  .closest("[role=tree]")
                  ?.querySelectorAll<HTMLElement>("[data-tree-row]");
                rows?.[rows.length - 2]?.focus();
              } else return;
              e.preventDefault();
            }}
            style={{ paddingLeft: 12 }}
            className={cn(
              "flex h-8 cursor-pointer items-center gap-2.5 rounded-md pr-1 text-sm focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none touch:h-11",
              skills.current
                ? "bg-sidebar-accent font-medium text-sidebar-accent-foreground"
                : "text-sidebar-foreground hover:bg-sidebar-accent/60",
            )}
          >
            <BookOpenIcon className="size-4 shrink-0 text-muted-foreground" />
            <span className="min-w-0 flex-1 truncate">{t("skills")}</span>
          </div>
        </li>
      )}
    </ul>
  );
}
