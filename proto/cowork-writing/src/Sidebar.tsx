import { cn } from "@garam/design/lib/utils";
import {
  BotIcon,
  ChevronRightIcon,
  FileTextIcon,
  InboxIcon,
  type LucideIcon,
  MessageCircleIcon,
  MoreHorizontalIcon,
  NotebookTextIcon,
  PlusIcon,
  SearchIcon,
  UsersIcon,
} from "lucide-react";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuShortcut,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import { useState } from "react";

import { useApp } from "./app-context";
import { reveal } from "./design";
import { useT } from "./i18n";
import {
  canEdit,
  childrenOf,
  isWithin,
  type Page,
  PEOPLE,
  roleOf,
} from "./model";
import { Face, useName } from "./People";
import { useStore } from "./store";

export type Screen = "chat" | "inbox" | "cowork" | "bots";

type Drop = { id: string; where: "before" | "inside" | "after" };

// The desktop's one column (ADR-0362): the space, a search, and the
// menu of Chat, Inbox, Cowork and Bots, Cowork's tree of pages folded
// out under its row. A page dragged onto another's middle goes inside
// it, onto its edge beside it.
export function Sidebar({
  screen,
  goScreen,
  current,
  openPalette,
  footer,
}: {
  screen: Screen;
  goScreen: (screen: Screen) => void;
  current: string | null;
  openPalette: () => void;
  footer: React.ReactNode;
}) {
  const { t } = useT();
  const name = useName();
  const [folded, setFolded] = useState(false);
  const { state, act, undo } = useStore();
  const app = useApp();

  // A page that keeps no access of its own takes it from the page it
  // is put under, so a move can change who sees it. Say so after the
  // move, with the way back, rather than asking before it.
  const warnIfAccessChanges = (id: string, parent: string | null) => {
    const page = state.pages[id];
    if (!page || page.parent === parent) return;
    const moved = structuredClone(state);
    moved.pages[id].parent = parent;
    const changed = PEOPLE.some(
      (p) => roleOf(state, page, p.id) !== roleOf(moved, moved.pages[id], p.id),
    );
    if (changed) app.toast(t("moveChangesAccess"), () => undo(id));
  };
  const [dragging, setDragging] = useState<string | null>(null);
  const [drop, setDrop] = useState<Drop | null>(null);
  const [open, setOpen] = useState<Record<string, boolean>>({});
  // The row whose menu is open, reached from the keyboard with the
  // menu key or Shift+F10.
  const [menuFor, setMenuFor] = useState<string | null>(null);

  // A row's four moves without a pointer (WCAG 2.5.7): up and down
  // among its siblings, into the sibling above it, out beside its
  // parent. The focus stays on the row, wherever it lands.
  const place = (p: Page, how: "up" | "down" | "in" | "out") => {
    const siblings = childrenOf(state, p.parent);
    const at = siblings.findIndex((x) => x.id === p.id);
    if (how === "up" && at > 0)
      act.movePage(p.id, p.parent, siblings[at - 1].id);
    else if (how === "down" && at < siblings.length - 1)
      act.movePage(p.id, p.parent, siblings[at + 2]?.id ?? null);
    else if (how === "in" && at > 0) {
      warnIfAccessChanges(p.id, siblings[at - 1].id);
      act.movePage(p.id, siblings[at - 1].id, null);
      setOpen((o) => ({ ...o, [siblings[at - 1].id]: true }));
    } else if (how === "out" && p.parent) {
      const parent = state.pages[p.parent];
      const above = childrenOf(state, parent.parent);
      const next = above[above.findIndex((x) => x.id === parent.id) + 1];
      warnIfAccessChanges(p.id, parent.parent);
      act.movePage(p.id, parent.parent, next?.id ?? null);
    } else return;
    requestAnimationFrame(() =>
      document.querySelector<HTMLElement>(`[data-tree-row="${p.id}"]`)?.focus(),
    );
  };

  const finish = () => {
    if (
      dragging &&
      drop &&
      drop.id !== dragging &&
      !isWithin(state, drop.id, dragging)
    ) {
      const target = state.pages[drop.id];
      if (drop.where === "inside") {
        warnIfAccessChanges(dragging, target.id);
        act.movePage(dragging, target.id, null);
        setOpen((o) => ({ ...o, [target.id]: true }));
      } else {
        const siblings = childrenOf(state, target.parent);
        const at = siblings.findIndex((p) => p.id === target.id);
        const before =
          drop.where === "before" ? target.id : (siblings[at + 1]?.id ?? null);
        warnIfAccessChanges(dragging, target.parent);
        act.movePage(
          dragging,
          target.parent,
          before === dragging ? null : before,
        );
      }
    }
    setDragging(null);
    setDrop(null);
  };

  // A page's ancestors stay unfolded, so the page open is in sight.
  const shownOpen = (p: Page) => {
    if (open[p.id] !== undefined) return open[p.id];
    let at = current ? state.pages[current] : undefined;
    while (at) {
      if (at.parent === p.id) return true;
      at = at.parent ? state.pages[at.parent] : undefined;
    }
    return false;
  };

  const tops = childrenOf(state, null).filter((p) => !p.botHomes);
  // The row Tab lands on: the page open where its row is in sight.
  const inSight = (id: string | null): boolean => {
    const p = id ? state.pages[id] : undefined;
    if (!p || p.botHomes) return false;
    return (
      p.parent === null ||
      (shownOpen(state.pages[p.parent]) && inSight(p.parent))
    );
  };
  const tabStop = inSight(current) ? current : (tops[0]?.id ?? null);

  const row = (p: Page, depth: number): React.ReactNode => {
    const kids = childrenOf(state, p.id);
    const unfolded = shownOpen(p);
    const mark = drop?.id === p.id ? drop.where : null;
    return (
      <li key={p.id}>
        <div
          draggable
          onDragStart={(e) => {
            e.dataTransfer.effectAllowed = "move";
            setDragging(p.id);
          }}
          onDragOver={(e) => {
            if (!dragging || dragging === p.id) return;
            e.preventDefault();
            const box = e.currentTarget.getBoundingClientRect();
            const y = (e.clientY - box.top) / box.height;
            const where = y < 0.25 ? "before" : y > 0.75 ? "after" : "inside";
            if (drop?.id !== p.id || drop.where !== where)
              setDrop({ id: p.id, where });
          }}
          onDrop={finish}
          onDragEnd={() => {
            setDragging(null);
            setDrop(null);
          }}
          style={{ paddingLeft: 6 + depth * 14 }}
          className={cn(
            "group/item flex h-8 cursor-pointer items-center gap-1 rounded-md pr-1 text-sm focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none touch:h-11",
            current === p.id
              ? "bg-sidebar-accent font-medium text-sidebar-accent-foreground"
              : "text-sidebar-foreground/80 hover:bg-sidebar-accent/60",
            dragging === p.id && "opacity-40",
            mark === "inside" && "bg-primary/10 ring-1 ring-primary/40",
            mark === "before" && "shadow-[0_-2px_0_0_var(--color-primary)]",
            mark === "after" && "shadow-[0_2px_0_0_var(--color-primary)]",
          )}
          onClick={() => app.go(p.id)}
          // A row is reached by Tab: Enter opens it, Right and Left
          // fold its pages out and in.
          // The tree is one Tab stop, on the page open (or the first
          // row); Up and Down move along the rows in sight, Right
          // folds a row's pages out and then enters them, Left folds
          // them in and then goes to the parent, Enter opens it.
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
            const editable = canEdit(app.roleOn(p));
            if (e.key === "ContextMenu" || (e.shiftKey && e.key === "F10")) {
              if (!editable) return;
              setMenuFor(p.id);
            } else if (e.altKey && e.key.startsWith("Arrow")) {
              if (!editable) return;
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
            } else if (e.key === "Enter" || e.key === " ") app.go(p.id);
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
          <button
            type="button"
            tabIndex={-1}
            aria-hidden
            onClick={(e) => {
              e.stopPropagation();
              setOpen((o) => ({ ...o, [p.id]: !unfolded }));
            }}
            className={cn(
              "flex size-6 shrink-0 items-center justify-center rounded text-muted-foreground hover:bg-muted touch:size-11",
              !kids.length && "invisible",
            )}
          >
            <ChevronRightIcon
              className={cn(
                "size-3.5 transition-transform duration-100",
                unfolded && "rotate-90",
              )}
            />
          </button>
          <FileTextIcon className="size-4 shrink-0 text-muted-foreground" />
          <span
            className={cn(
              "min-w-0 flex-1 truncate",
              !p.title && "text-muted-foreground",
            )}
          >
            {p.title || t("untitled")}
          </span>
          {p.share && (
            <span title={t("shareChanged")} className="text-muted-foreground">
              <UsersIcon className="size-3.5" />
            </span>
          )}
          {canEdit(app.roleOn(p)) && (
            <button
              type="button"
              tabIndex={-1}
              aria-label={t("block.subpage")}
              title={t("block.subpage")}
              onClick={(e) => {
                e.stopPropagation();
                setOpen((o) => ({ ...o, [p.id]: true }));
                app.newPage(p.id);
              }}
              className={cn(
                "flex size-6 items-center justify-center rounded text-muted-foreground hover:bg-muted touch:size-11",
                reveal(app.design, "item"),
              )}
            >
              <PlusIcon className="size-3.5" />
            </button>
          )}
          {canEdit(app.roleOn(p)) && (
            <DropdownMenu
              open={menuFor === p.id}
              onOpenChange={(on) => setMenuFor(on ? p.id : null)}
            >
              <DropdownMenuTrigger
                tabIndex={-1}
                aria-label={t("pageMenu")}
                title={t("pageMenu")}
                onClick={(e) => e.stopPropagation()}
                className={cn(
                  "flex size-6 items-center justify-center rounded text-muted-foreground hover:bg-muted touch:size-11",
                  reveal(app.design, "item"),
                )}
              >
                <MoreHorizontalIcon className="size-3.5" />
              </DropdownMenuTrigger>
              <DropdownMenuContent
                align="start"
                className="w-auto min-w-52"
                onCloseAutoFocus={(e) => {
                  e.preventDefault();
                  document
                    .querySelector<HTMLElement>(`[data-tree-row="${p.id}"]`)
                    ?.focus();
                }}
              >
                {(
                  [
                    ["up", "moveUp", "Alt ↑"],
                    ["down", "moveDown", "Alt ↓"],
                    ["in", "moveIn", "Alt →"],
                    ["out", "moveOut", "Alt ←"],
                  ] as const
                ).map(([how, word, key]) => (
                  <DropdownMenuItem key={how} onSelect={() => place(p, how)}>
                    {t(word)}
                    <DropdownMenuShortcut>{key}</DropdownMenuShortcut>
                  </DropdownMenuItem>
                ))}
              </DropdownMenuContent>
            </DropdownMenu>
          )}
        </div>
        {unfolded && kids.length > 0 && (
          <ul role="group">{kids.map((k) => row(k, depth + 1))}</ul>
        )}
      </li>
    );
  };

  const menuRow = (
    id: Screen,
    Icon: LucideIcon,
    label: string,
    extra?: React.ReactNode,
  ) => (
    <div
      className={cn(
        "group/item flex h-8 items-center gap-2 rounded-md pr-1 pl-2 text-sm touch:h-11",
        screen === id
          ? id === "cowork" && !folded
            ? "font-medium text-sidebar-foreground"
            : "bg-sidebar-accent font-medium text-sidebar-accent-foreground"
          : "text-sidebar-foreground/80 hover:bg-sidebar-accent/60",
      )}
    >
      <button
        type="button"
        aria-current={screen === id ? "page" : undefined}
        onClick={() => {
          if (id === "cowork" && screen === "cowork") setFolded((f) => !f);
          else {
            if (id === "cowork") setFolded(false);
            goScreen(id);
          }
        }}
        className="flex h-full min-w-0 flex-1 items-center gap-2 text-left"
      >
        <Icon className="size-4 shrink-0 text-muted-foreground" />
        <span className="flex-1 truncate">{label}</span>
      </button>
      {extra}
    </div>
  );

  return (
    <nav
      aria-label={t("menu")}
      className="flex h-full w-[260px] shrink-0 flex-col border-r border-sidebar-border bg-sidebar px-2 pt-3 pb-2"
    >
      <div className="mb-2 flex h-9 items-center gap-2 px-2">
        <span className="flex size-6 items-center justify-center rounded-md bg-primary text-xs font-semibold text-primary-foreground">
          {t("space.badge")}
        </span>
        <span className="truncate text-sm font-semibold">
          {t("space.name")}
        </span>
      </div>
      <button
        type="button"
        onClick={openPalette}
        className="mb-3 flex h-8 items-center touch:h-11 gap-2 rounded-md border border-sidebar-border px-2 text-sm text-muted-foreground hover:bg-sidebar-accent/60"
      >
        <SearchIcon className="size-4" />
        {t("search")}
        <kbd className="ml-auto font-sans text-xs text-muted-foreground">
          {t("shortcutHint")}
        </kbd>
      </button>
      <div className="min-h-0 flex-1 overflow-y-auto">
        {menuRow("chat", MessageCircleIcon, t("menu.chat"))}
        {menuRow(
          "inbox",
          InboxIcon,
          t("menu.inbox"),
          state.inbox.length > 0 && (
            <span className="px-1 text-xs text-muted-foreground tabular-nums">
              {state.inbox.length}
            </span>
          ),
        )}
        {menuRow(
          "cowork",
          NotebookTextIcon,
          t("menu.cowork"),
          screen === "cowork" &&
            // A page at the top takes the organization's role.
            canEdit(app.roleOn({ parent: null } as Page)) && (
              <button
                type="button"
                aria-label={t("newPage")}
                title={t("newPage")}
                onClick={() => app.newPage(null)}
                className="flex size-6 items-center justify-center rounded text-muted-foreground hover:bg-muted hover:text-foreground touch:size-11"
              >
                <PlusIcon className="size-4" />
              </button>
            ),
        )}
        {screen === "cowork" && !folded && (
          <ul
            role="tree"
            aria-label={t("pages")}
            className="animate-in pb-1 duration-200 fade-in-0"
          >
            {tops.map((p) => row(p, 1))}
          </ul>
        )}
        {menuRow("bots", BotIcon, t("menu.bots"))}
      </div>
      <div className="flex items-center gap-2 pt-2 pl-2">
        <Face id={app.viewer} size={22} />
        <span className="min-w-0 flex-1 truncate text-sm">
          {name(app.viewer)}
        </span>
        {footer}
      </div>
    </nav>
  );
}
