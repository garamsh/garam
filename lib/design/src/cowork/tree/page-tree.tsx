import {
  BookOpenIcon,
  ChevronRightIcon,
  EyeIcon,
  FileTextIcon,
  FolderIcon,
  GripVerticalIcon,
  MoreHorizontalIcon,
  PlusIcon,
  TriangleAlertIcon,
  UploadIcon,
  UsersIcon,
} from "lucide-react";
import { pageTitle } from "./title";
import { LitAbove } from "./lit-above";
import {
  useCallback,
  useContext,
  type ComponentType,
  type KeyboardEvent,
  type ReactNode,
  useRef,
  useState,
  type CSSProperties,
} from "react";

import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuTrigger,
} from "../../ui/dropdown-menu";
import { cn } from "../../lib/class-names";
import { droppedFiles } from "../files/folder-uploads";
import { useKeeps } from "../files/use-keeps";
import { SendingLine } from "../files/sending-line";
import { uploadsOf, useUploads } from "../files/upload";
import { useLongPress } from "../../hooks/use-long-press";
import { reveal } from "../env/design";
import { useDesign, useEnv, useT } from "../env/env";
import { MenuEntries } from "../page/menu-entries";
import { trashEntry } from "../page/more";
import type { MenuEntry } from "../page/more";
import type { Page, Role } from "../port/model";
import { SectionHead } from "./section-head";
import {
  isSection,
  type MenuOrder,
  placeSection,
  sectionsOf,
  shownSections,
} from "./sections";
import {
  canEdit,
  childrenOf,
  dropPlacement,
  holdsFolder,
  moveChangesAccess,
  type Pages,
  type Place,
  placement,
} from "./tree";
import { keys } from "../../lib/keys";

type Drop = { id: string; where: "before" | "inside" | "after" };

// A page moved: under `parent`, before `before` (last where null), and
// whether it now takes its access from other pages, which the app says
// after the move with the way back, rather than asking before it.
export interface TreeMove {
  id: string;
  parent: string | null;
  before: string | null;
  changesAccess: boolean;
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
  sections,
  onPickMove,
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
  // Where the app makes folders, a row's menu makes a page a folder
  // or back. Making a new one is the app's menu and palette.
  onFolder?: (id: string, on: boolean) => void;
  // Whether a page may be marked: a page's kind is the app's to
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
  // Given, the menu's shape (ADR-0439 decision 9): each folder at the
  // top is a part under its own title line, and the other pages at the
  // top stand under "Pages". The order, folding and hiding of the parts
  // are the person's own.
  sections?: {
    menu: MenuOrder;
    onMenu: (change: Partial<MenuOrder>) => void;
    // Whether the person may make pages at the top.
    mayCreate: boolean;
    onNewTop: () => void;
    // Absent where the app makes no folders.
    onNewFolder?: (parent: string | null) => void;
    onRename?: (id: string) => void;
    // Given, the tree is one part under this title: the folders at the
    // top are rows of it, in the person's order, folding and hiding.
    heading?: string;
    // What the + of that title is called.
    headingAdd?: string;
  };
  // Where given, "Move…" asks the app for the place, in place of the
  // row menu's in and out.
  onPickMove?: (id: string) => void;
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
  const [showHidden, setShowHidden] = useState(false);
  // What follows the pointer as a part of the menu is dragged.
  const ghost = useRef<HTMLDivElement>(null);
  // The folder whose + asked for files.
  const chooser = useRef<HTMLInputElement>(null);
  const chosenFor = useRef("");
  // Asks for files to go into `into`, the top where that is empty.
  const choose = useCallback((into: string) => {
    chosenFor.current = into;
    chooser.current?.click();
  }, []);

  const move = (id: string, parent: string | null, before: string | null) =>
    onMove({
      id,
      parent,
      before,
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

  const above = useContext(LitAbove);
  // The row the tree lights: the open page, unless it is lit above.
  const lit = current === above ? null : current;
  const parts = sections && shownSections(pages, sections.menu, current);
  // Every part's ID in the person's order, those hidden too.
  const order = sections
    ? sectionsOf(pages, sections.menu).map((p) => p.id)
    : [];
  const part = (p: Page | undefined) => !!sections && !!p && isSection(p);
  const flat = sections?.heading !== undefined;
  const folded = (p: Page) =>
    !!sections?.menu.collapsed.includes(p.id) &&
    // A hidden part is drawn for the page open in it.
    !sections.menu.hidden.includes(p.id);
  const toggle = (p: Page) =>
    sections?.onMenu({
      collapsed: folded(p)
        ? sections.menu.collapsed.filter((id) => id !== p.id)
        : [...sections.menu.collapsed, p.id],
    });
  const reorder = (id: string, before: string | null) =>
    sections?.onMenu({ order: placeSection(order, id, before) });
  // One place up or down among the parts in sight.
  const step = (p: Page, how: "up" | "down") => {
    const ids = parts!.shown.map((s) => s.id);
    const at = ids.indexOf(p.id);
    if (how === "up" && at > 0) reorder(p.id, ids[at - 1]);
    if (how === "down" && at < ids.length - 1)
      sections!.onMenu({ order: placeSection(order, ids[at + 1], p.id) });
    requestAnimationFrame(() =>
      document.querySelector<HTMLElement>(`[data-tree-row="${p.id}"]`)?.focus(),
    );
  };

  const finish = () => {
    if (dragging && drop) {
      const target = pages[drop.id];
      if (!drop.id) {
        // Let go on "Pages": to the top, or a part to the end.
        if (part(pages[dragging])) reorder(dragging, null);
        else move(dragging, null, null);
      } else if (part(target) && drop.where !== "inside") {
        // Between parts is the person's order; a folder from further in
        // goes to the top there as well.
        const next = order[order.indexOf(target.id) + 1] ?? null;
        reorder(dragging, drop.where === "before" ? target.id : next);
        if (!part(pages[dragging])) {
          const to = dropPlacement(pages, dragging, target, drop.where);
          if (to) move(dragging, to.parent, to.before);
        }
      } else {
        const to = target && dropPlacement(pages, dragging, target, drop.where);
        if (to) {
          move(dragging, to.parent, to.before);
          if (drop.where === "inside")
            setOpen((o) => ({ ...o, [target.id]: true }));
        }
      }
    }
    setDragging(null);
    setDrop(null);
  };

  // A page's ancestors stay unfolded, so the page open is in sight.
  const shownOpen = (p: Page) => {
    // A folder at the top folds as the person left it.
    if (flat && part(p)) return !folded(p);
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

  const startDrag = (p: Page, data: DataTransfer) => {
    data.effectAllowed = "move";
    if (part(p) && ghost.current) {
      ghost.current.lastElementChild!.textContent =
        p.title || t("untitledFolder");
      data.setDragImage?.(ghost.current, 16, 17);
    }
    setDragging(p.id);
  };
  // Where on a row the pointer is, if what is dragged may land there.
  const over = (
    p: Page,
    at: { clientY: number; currentTarget: HTMLElement },
  ): Drop["where"] | null => {
    if (!dragging || dragging === p.id) return null;
    const box = at.currentTarget.getBoundingClientRect();
    const y = (at.clientY - box.top) / box.height;
    const where = y < 0.25 ? "before" : y > 0.75 ? "after" : "inside";
    // A part goes into a folder or between parts, never among pages.
    if (part(pages[dragging]) && !part(p)) return p.folder ? "inside" : null;
    // A page that is no folder does not stand among the parts.
    if (part(p) && !pages[dragging]?.folder) return "inside";
    return where;
  };
  const tops = childrenOf(pages, null);
  const loose = sections ? tops.filter((p) => !isSection(p)) : tops;
  // The row Tab lands on: the page open where its row is in sight.
  const inSight = (id: string | null): boolean => {
    const p = id ? pages[id] : undefined;
    if (!p) return false;
    if (p.parent === null)
      return !part(p) || !!parts?.shown.some((s) => s.id === p.id);
    const up = pages[p.parent];
    return (part(up) ? !folded(up) : shownOpen(up)) && inSight(p.parent);
  };
  const unfold = (p: Page, on: boolean) => {
    if (!(flat && part(p))) setOpen((o) => ({ ...o, [p.id]: on }));
    else if (on === folded(p)) toggle(p);
  };
  const tabStop = inSight(current)
    ? current
    : (parts?.shown[0]?.id ?? loose[0]?.id ?? null);

  const moveEntries = (p: Page, hows: [Place, "moveUp" | "moveDown"][]) =>
    hows.map(([how, word]) => ({
      id: how,
      label: t(word),
      shortcut: keys(how === "up" ? "Alt ↑" : "Alt ↓"),
      run: () => place(p, how),
    }));
  const pickEntry = (p: Page): MenuEntry[] =>
    onPickMove
      ? [{ id: "move", label: t("row.move"), run: () => onPickMove(p.id) }]
      : [];
  const renameEntry = (p: Page): MenuEntry[] =>
    sections?.onRename
      ? [
          {
            id: "rename",
            label: t("rename"),
            run: () => sections.onRename!(p.id),
          },
        ]
      : [];

  // A key on any row or title line that walks the rows in sight.
  const walk = (e: KeyboardEvent<HTMLElement>) => {
    const rows = [
      ...(e.currentTarget
        .closest("[role=tree]")
        ?.querySelectorAll<HTMLElement>("[data-tree-row]") ?? []),
    ];
    const at = rows.indexOf(e.currentTarget);
    const to = {
      ArrowDown: rows[at + 1],
      ArrowUp: rows[at - 1],
      Home: rows[0],
      End: rows.at(-1),
    }[e.key];
    if (!["ArrowDown", "ArrowUp", "Home", "End"].includes(e.key)) return false;
    to?.focus();
    return true;
  };

  const row = (p: Page, depth: number, level = depth): ReactNode => {
    const kids = childrenOf(pages, p.id);
    const unfolded = shownOpen(p);
    const mark = drop?.id === p.id ? drop.where : null;
    // The skills' page stays where it is, under its own name.
    const kept = p.reserved === "skills";
    const editable = canEdit(roleOn(p));
    const movable = editable && !kept;
    const trashable = !kept && !!onTrash && (mayTrash ? mayTrash(p) : editable);
    const controls = editable || trashable || (flat && part(p));
    const Icon = kept ? BookOpenIcon : p.folder ? FolderIcon : iconOf(p);
    // A folder at the top of a tree under one title: its order is the
    // person's, and it may be put away.
    const ordered = flat && part(p);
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
            startDrag(p, e.dataTransfer);
          }}
          onDragOver={(e) => {
            if (takesFiles && e.dataTransfer.types.includes("Files")) {
              e.preventDefault();
              e.dataTransfer.dropEffect = "copy";
              return;
            }
            const where = over(p, e);
            if (!where) return;
            e.preventDefault();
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
          onContextMenu={(e) => {
            if (!controls) return;
            e.preventDefault();
            setMenuFor(p.id);
          }}
          style={{ paddingLeft: 12 + (depth - 1) * 20 }}
          className={cn(
            "group/item relative flex h-8 cursor-pointer items-center gap-2 rounded-md pr-1 text-sm focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none touch:h-11",
            lit === p.id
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
          aria-level={level}
          aria-expanded={kids.length ? unfolded : undefined}
          aria-selected={lit === p.id}
          aria-current={lit === p.id ? "page" : undefined}
          onKeyDown={(e) => {
            if (e.target !== e.currentTarget) return;
            if (e.key === "ContextMenu" || (e.shiftKey && e.key === "F10")) {
              if (!controls) return;
              setMenuFor(p.id);
            } else if (
              ordered &&
              e.altKey &&
              (e.key === "ArrowUp" || e.key === "ArrowDown")
            ) {
              step(p, e.key === "ArrowUp" ? "up" : "down");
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
            else if (walk(e)) {
              // Walked already.
            } else if (e.key === "ArrowRight") {
              if (!kids.length) return;
              if (!unfolded) unfold(p, true);
              else
                walk({
                  ...e,
                  key: "ArrowDown",
                  currentTarget: e.currentTarget,
                });
            } else if (e.key === "ArrowLeft") {
              if (kids.length && unfolded) unfold(p, false);
              else if (p.parent)
                e.currentTarget
                  .closest("[role=tree]")
                  ?.querySelector<HTMLElement>(`[data-tree-row="${p.parent}"]`)
                  ?.focus();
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
                  unfold(p, !unfolded);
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
                    unfold(p, true);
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
                                unfold(p, true);
                                onNewPage(p.id);
                              },
                            },
                          ]
                        : []),
                      ...(ordered
                        ? [
                            {
                              id: "up",
                              label: t("moveUp"),
                              shortcut: keys("Alt ↑"),
                              run: () => step(p, "up"),
                            },
                            {
                              id: "down",
                              label: t("moveDown"),
                              shortcut: keys("Alt ↓"),
                              run: () => step(p, "down"),
                            },
                            {
                              id: "hide",
                              label: t("section.hide"),
                              run: () =>
                                sections!.onMenu({
                                  hidden: [...sections!.menu.hidden, p.id],
                                }),
                            },
                          ]
                        : []),
                      ...(movable
                        ? [
                            ...(ordered
                              ? []
                              : moveEntries(p, [
                                  ["up", "moveUp"],
                                  ["down", "moveDown"],
                                ])),
                            ...(onPickMove
                              ? pickEntry(p)
                              : (
                                  [
                                    ["in", "moveIn", keys("Alt →")],
                                    ["out", "moveOut", keys("Alt ←")],
                                  ] as const
                                ).map(([how, word, shortcut]) => ({
                                  id: how,
                                  label: t(word),
                                  shortcut,
                                  run: () => place(p, how),
                                }))),
                          ]
                        : []),
                      ...(movable ? renameEntry(p) : []),
                      ...(movable &&
                      onFolder &&
                      (p.folder ||
                        (holdsFolder(pages, p.parent) && mayBeFolder(p)))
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
            {kids.map((k) => row(k, depth + 1, level + 1))}
          </ul>
        )}
      </li>
    );
  };

  const skillsRow = (
    <>
      {skills && !Object.values(pages).some((p) => p.reserved === "skills") && (
        <li role="none">
          <div
            role="treeitem"
            data-tree-row="skills"
            aria-level={sections ? 2 : 1}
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
              "flex h-8 cursor-pointer items-center gap-2 rounded-md pr-1 text-sm focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none touch:h-11",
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
    </>
  );

  if (!sections)
    return (
      <ul
        role="tree"
        aria-label={t("pages")}
        className="animate-in duration-200 fade-in-0"
      >
        {tops.map((p) => row(p, 1))}
        {skillsRow}
      </ul>
    );

  // What + offers, on a folder's line and on the line over the pages
  // under none.
  const makeEntries = (parent: string | null): MenuEntry[] => [
    {
      id: "newPage",
      label: t("section.newPage"),
      icon: FileTextIcon,
      run: () => (parent ? onNewPage(parent) : sections.onNewTop()),
    },
    ...(sections.onNewFolder
      ? [
          {
            id: "newFolder",
            label: t("newFolder"),
            icon: FolderIcon,
            run: () => sections.onNewFolder!(parent),
          },
        ]
      : []),
    ...(onFiles && keeps
      ? [
          {
            id: "upload",
            label: t("section.upload"),
            icon: UploadIcon,
            run: () => choose(parent ?? ""),
          },
        ]
      : []),
  ];

  const head = (p: Page) => {
    const kids = childrenOf(pages, p.id);
    const unfolded = !folded(p);
    const editable = canEdit(roleOn(p));
    const trashable = !!onTrash && (mayTrash ? mayTrash(p) : editable);
    const mark = drop?.id === p.id ? drop.where : null;
    const more: MenuEntry[] = [
      // What + offers stands here too, for the keyboard.
      ...(editable ? makeEntries(p.id) : []),
      {
        id: "up",
        label: t("moveUp"),
        shortcut: keys("Alt Shift ↑"),
        run: () => step(p, "up"),
      },
      {
        id: "down",
        label: t("moveDown"),
        shortcut: keys("Alt Shift ↓"),
        run: () => step(p, "down"),
      },
      ...(editable ? pickEntry(p) : []),
      {
        id: "hide",
        label: t("section.hide"),
        run: () => sections.onMenu({ hidden: [...sections.menu.hidden, p.id] }),
      },
      ...(editable ? renameEntry(p) : []),
      ...(editable && onDuplicate && mayDuplicate(p)
        ? [
            {
              id: "duplicate",
              label: t("duplicate"),
              run: () => onDuplicate(p.id),
            },
          ]
        : []),
      ...(trashable ? [trashEntry(t, () => trash(p, onTrash))] : []),
    ];
    return (
      <li key={p.id} role="none">
        <SectionHead
          draggable
          onDragStart={(e) => startDrag(p, e.dataTransfer)}
          onDragOver={(e) => {
            if (onFiles && editable && e.dataTransfer.types.includes("Files")) {
              e.preventDefault();
              return;
            }
            const where = over(p, e);
            if (!where) return;
            e.preventDefault();
            if (drop?.id !== p.id || drop.where !== where)
              setDrop({ id: p.id, where });
          }}
          onDrop={(e) => {
            if (!e.dataTransfer.types.includes("Files")) return finish();
            e.preventDefault();
            const dropped = droppedFiles(e.dataTransfer);
            onFiles?.(p.id, dropped.files, dropped.directory);
          }}
          onDragEnd={() => {
            setDragging(null);
            setDrop(null);
          }}
          onContextMenu={(e) => {
            e.preventDefault();
            setMenuFor(p.id);
          }}
          role="treeitem"
          data-tree-row={p.id}
          tabIndex={p.id === tabStop ? 0 : -1}
          aria-level={1}
          aria-expanded={unfolded}
          aria-selected={lit === p.id}
          aria-current={lit === p.id ? "page" : undefined}
          label={p.title || t("untitledFolder")}
          onOpen={() => onOpen(p.id)}
          onKeyDown={(e) => {
            if (e.target !== e.currentTarget) return;
            if (e.key === "ContextMenu" || (e.shiftKey && e.key === "F10"))
              setMenuFor(p.id);
            else if (e.altKey && e.shiftKey && e.key === "ArrowUp")
              step(p, "up");
            else if (e.altKey && e.shiftKey && e.key === "ArrowDown")
              step(p, "down");
            else if (e.key === "Enter" || e.key === " ") onOpen(p.id);
            else if (e.key === "ArrowRight" && !unfolded) toggle(p);
            else if (e.key === "ArrowLeft" && unfolded) toggle(p);
            else if (!walk(e)) return;
            e.preventDefault();
          }}
          fold={{ open: unfolded, toggle: () => toggle(p) }}
          add={editable ? makeEntries(p.id) : undefined}
          more={more}
          menu={
            menuFor === p.id ? "more" : menuFor === `+${p.id}` ? "add" : null
          }
          setMenu={(which) =>
            setMenuFor(
              which === "more" ? p.id : which === "add" ? `+${p.id}` : null,
            )
          }
          className={cn(
            lit === p.id && "bg-sidebar-accent text-foreground",
            dragging === p.id && "opacity-40",
            mark === "inside" && "bg-primary/10 ring-1 ring-primary/40",
            // The line between two parts stands in the gap above each.
            mark === "before" &&
              "before:absolute before:inset-x-2.5 before:-top-2 before:h-0.5 before:rounded before:bg-sidebar-ring",
            mark === "after" &&
              "after:absolute after:inset-x-2.5 after:-bottom-2 after:h-0.5 after:rounded after:bg-sidebar-ring",
          )}
        />
        {unfolded && kids.length > 0 && (
          <ul role="group" className={cn(dragging === p.id && "opacity-40")}>
            {kids.map((k) => row(k, 1, 2))}
          </ul>
        )}
      </li>
    );
  };

  const away = parts!.hidden;
  return (
    <div className="animate-in duration-200 fade-in-0">
      <ul role="tree" aria-label={sections.heading ?? t("pages")}>
        {!flat && parts!.shown.map(head)}
        <li role="none">
          {/* A tree holds only items and groups of them, so the line
              over the loose pages is an item, and they are its own. */}
          <SectionHead
            role="treeitem"
            data-tree-row=""
            aria-level={1}
            aria-expanded
            aria-selected={false}
            aria-label={sections.heading ?? t("pages")}
            tabIndex={-1}
            onKeyDown={(e) => {
              if (e.target === e.currentTarget && walk(e)) e.preventDefault();
            }}
            label={sections.heading ?? t("pages")}
            add={sections.mayCreate ? makeEntries(null) : undefined}
            addLabel={sections.headingAdd}
            menu={menuFor === "+" ? "add" : null}
            setMenu={(which) => setMenuFor(which ? "+" : null)}
            onDragOver={(e) => {
              if (!dragging) return;
              if (
                !flat &&
                !part(pages[dragging]) &&
                pages[dragging].parent === null
              )
                return;
              e.preventDefault();
              if (drop?.id !== "") setDrop({ id: "", where: "inside" });
            }}
            onDrop={finish}
            className={cn(
              drop?.id === "" && "bg-primary/10 ring-1 ring-primary/40",
            )}
          />
          <ul role="group">
            {flat && parts!.shown.map((p) => row(p, 1, 2))}
            {loose.map((p) => row(p, 1, 2))}
            {skillsRow}
          </ul>
        </li>
      </ul>
      {/* A folder says on its own page what is on its way into it; the
          pages under none have no page, so their files stand here. */}
      {sendings
        .filter((s) => s.host === "")
        .map((s) => (
          <SendingLine key={s.key} s={s} uploads={uploadsOf(files!)} />
        ))}
      {!flat && sections.mayCreate && sections.onNewFolder && (
        <button
          type="button"
          onClick={() => sections.onNewFolder!(null)}
          className="mt-4 flex h-8 w-full items-center gap-1 rounded-lg px-3 text-left text-xs font-[450] text-muted-foreground hover:bg-sidebar-accent hover:text-foreground touch:h-11"
        >
          <PlusIcon className="size-3.5" />
          {t("newFolder")}
        </button>
      )}
      {away.length > 0 && (
        <>
          <button
            type="button"
            aria-expanded={showHidden}
            onClick={() => setShowHidden(!showHidden)}
            className="flex h-8 w-full items-center gap-1 rounded-lg px-3 text-left text-xs text-muted-foreground hover:bg-sidebar-accent hover:text-foreground touch:h-11"
          >
            <ChevronRightIcon
              className={cn("size-3.5", showHidden && "rotate-90")}
            />
            {t("section.hidden", { count: String(away.length) })}
          </button>
          {showHidden && (
            <ul>
              {away.map((p) => (
                <li key={p.id}>
                  <button
                    type="button"
                    aria-label={t("section.show", {
                      name: p.title || t("untitledFolder"),
                    })}
                    onClick={() =>
                      sections.onMenu({
                        hidden: sections.menu.hidden.filter(
                          (id) => id !== p.id,
                        ),
                      })
                    }
                    className="flex h-8 w-full items-center gap-2 rounded-md px-3 text-left text-sm text-muted-foreground hover:bg-sidebar-accent/60 touch:h-11"
                  >
                    <FolderIcon className="size-4 shrink-0" />
                    <span className="min-w-0 flex-1 truncate">
                      {p.title || t("untitledFolder")}
                    </span>
                    <EyeIcon className="size-3.5 shrink-0" />
                  </button>
                </li>
              ))}
            </ul>
          )}
        </>
      )}
      <input
        ref={chooser}
        type="file"
        multiple
        hidden
        onChange={(e) => {
          const chosen = [...(e.target.files ?? [])];
          e.target.value = "";
          if (chosen.length) onFiles?.(chosenFor.current, chosen, false);
        }}
      />
      {/* The browser pictures it as the drag begins, so it is drawn,
          out of sight. */}
      <div
        ref={ghost}
        aria-hidden
        className="pointer-events-none fixed -left-[999px] top-0 flex h-8 w-[15.625rem] -rotate-[1.5deg] items-center gap-2 rounded-lg border bg-popover px-3 text-xs font-[550] shadow-lg"
      >
        <GripVerticalIcon className="size-3.5 text-muted-foreground" />
        <span className="truncate" />
      </div>
    </div>
  );
}
