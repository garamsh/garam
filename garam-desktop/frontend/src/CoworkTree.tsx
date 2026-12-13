import { cn } from "@garam/design/lib/utils";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import {
  ArchiveIcon,
  BrainIcon,
  CalendarIcon,
  ChevronRightIcon,
  EllipsisIcon,
  FileTextIcon,
  FilesIcon,
  GlobeIcon,
  MessagesSquareIcon,
  MonitorIcon,
  PaperclipIcon,
  PenToolIcon,
  PinIcon,
  PlusIcon,
  SquareCheckBigIcon,
  Trash2Icon,
  type LucideIcon,
} from "lucide-react";

import { type CoworkNode, NodeType } from "./cowork";
import { useT } from "./i18n";

// The icon of each type of node (mockup 14's icon board).
export const TYPE_ICONS: Record<NodeType, LucideIcon> = {
  [NodeType.$zero]: FileTextIcon,
  [NodeType.NodeDrawer]: ArchiveIcon,
  [NodeType.NodePage]: FileTextIcon,
  [NodeType.NodeChatRoom]: MessagesSquareIcon,
  [NodeType.NodeSchedule]: CalendarIcon,
  [NodeType.NodeTodo]: SquareCheckBigIcon,
  [NodeType.NodeFile]: PaperclipIcon,
  [NodeType.NodeCanvas]: PenToolIcon,
};

// What the column has selected: a node, the top drawer (""), the trash
// or the bots' memory.
export type Place =
  | { at: "drawer"; path: string }
  | { at: "node"; id: string }
  | { at: "trash" }
  | { at: "memory" };

export const samePlace = (a: Place, b: Place) =>
  a.at === b.at &&
  (a.at === "drawer"
    ? a.path === (b as { path: string }).path
    : a.at === "node"
      ? a.id === (b as { id: string }).id
      : true);

// The place a node opens: a drawer's children, or the node itself.
export const placeOf = (n: CoworkNode): Place =>
  n.type === NodeType.NodeDrawer
    ? { at: "drawer", path: n.path }
    : { at: "node", id: n.id };

const byName = (a: CoworkNode, b: CoworkNode) => a.name.localeCompare(b.name);

// The column of a space's Cowork: where it is stored, the pinned nodes,
// the tree, a new node at the top, and the bots' memory and the trash
// at the bottom, above them the documents not yet moved into Cowork.
// Hovering or focusing a row shows its + (on a drawer)
// and its ⋯; the selected row always shows them.
export function CoworkTree({
  title,
  storage,
  organization,
  nodes,
  pinned,
  open,
  selected,
  select,
  toggle,
  add,
  pin,
  unpin,
  rename,
  remove,
  documents,
}: {
  // The space's name, which heads its tree.
  title: string;
  storage: "pc" | "server";
  organization: string;
  nodes: CoworkNode[];
  // The pinned nodes, in the order they were pinned.
  pinned: CoworkNode[];
  // The drawers shown open, by path.
  open: ReadonlySet<string>;
  selected: Place;
  select: (place: Place) => void;
  toggle: (path: string) => void;
  // Asks for a new node in the drawer at path.
  add: (path: string) => void;
  pin: (n: CoworkNode) => void;
  unpin: (n: CoworkNode) => void;
  rename: (n: CoworkNode) => void;
  remove: (n: CoworkNode) => void;
  // Opens the Documents screen, which the space's menu no longer lists,
  // until its documents move into Cowork (#2890).
  documents?: () => void;
}) {
  const t = useT();
  const pinnedIds = new Set(pinned.map((n) => n.id));
  const level = (parent: string, depth: number): React.ReactNode =>
    nodes
      .filter((n) => n.parent === parent)
      .sort(byName)
      .map((n) => {
        const drawer = n.type === NodeType.NodeDrawer;
        const shown = drawer && open.has(n.path);
        return (
          <li key={n.id}>
            <Row
              node={n}
              depth={depth}
              expanded={drawer ? shown : undefined}
              active={samePlace(selected, placeOf(n))}
              pinned={pinnedIds.has(n.id)}
              select={() => select(placeOf(n))}
              toggle={() => toggle(n.path)}
              add={drawer ? () => add(n.path) : undefined}
              pin={() => pin(n)}
              unpin={() => unpin(n)}
              rename={() => rename(n)}
              remove={() => remove(n)}
            />
            {shown && <ul role="group">{level(n.path, depth + 1)}</ul>}
          </li>
        );
      });

  const StorageIcon = storage === "pc" ? MonitorIcon : GlobeIcon;
  return (
    <div className="flex min-h-full flex-col gap-1">
      <p className="flex h-8 items-center gap-2 px-2 text-xs text-muted-foreground">
        <StorageIcon aria-hidden className="size-3.5" />
        {storage === "pc"
          ? t("cowork.storedOnPc")
          : t("cowork.storedOnServer", { organization })}
      </p>
      {pinned.length > 0 && (
        <section aria-labelledby="cowork-pinned">
          <h3
            id="cowork-pinned"
            className="px-2 pt-2 pb-1 text-xs font-semibold tracking-wide text-muted-foreground uppercase"
          >
            {t("cowork.pinned")}
          </h3>
          <ul>
            {pinned.map((n) => {
              const Icon = TYPE_ICONS[n.type];
              return (
                <li key={n.id} className="group flex items-center">
                  <button
                    type="button"
                    onClick={() => select(placeOf(n))}
                    aria-current={
                      samePlace(selected, placeOf(n)) ? "page" : undefined
                    }
                    className="flex h-9 min-w-0 flex-1 items-center gap-2 rounded-lg px-2 text-left text-sm hover:bg-sidebar-accent aria-[current]:bg-sidebar-accent aria-[current]:font-semibold"
                  >
                    <Icon aria-hidden className="size-4 shrink-0" />
                    <span className="truncate">{n.name}</span>
                  </button>
                  <button
                    type="button"
                    onClick={() => unpin(n)}
                    aria-label={t("cowork.unpinNamed", { name: n.name })}
                    title={t("cowork.unpin")}
                    className="flex size-7 shrink-0 items-center justify-center rounded-md text-muted-foreground hover:bg-sidebar-accent"
                  >
                    <PinIcon aria-hidden className="size-3.5" />
                  </button>
                </li>
              );
            })}
          </ul>
        </section>
      )}
      <nav aria-label={title}>
        <h3 className="px-2 pt-2 pb-1 text-xs font-semibold tracking-wide text-muted-foreground uppercase">
          {title}
        </h3>
        <ul aria-label={t("cowork.tree")}>{level("", 0)}</ul>
        <button
          type="button"
          onClick={() => add("")}
          className="flex h-9 w-full items-center gap-2 rounded-lg px-2 text-left text-sm text-muted-foreground hover:bg-sidebar-accent"
        >
          <PlusIcon aria-hidden className="size-4" />
          {t("cowork.new")}
        </button>
      </nav>
      <div className="mt-auto flex flex-col gap-0.5 border-t border-sidebar-border pt-2">
        {documents && (
          <button
            type="button"
            onClick={documents}
            className="flex h-9 w-full items-center gap-2 rounded-lg px-2 text-left text-sm hover:bg-sidebar-accent"
          >
            <FilesIcon aria-hidden className="size-4" />
            {t("menu.documents")}
          </button>
        )}
        {(
          [
            ["memory", BrainIcon, t("cowork.memory")],
            ["trash", Trash2Icon, t("cowork.trash")],
          ] as const
        ).map(([at, Icon, label]) => (
          <button
            key={at}
            type="button"
            onClick={() => select({ at })}
            aria-current={selected.at === at ? "page" : undefined}
            className="flex h-9 w-full items-center gap-2 rounded-lg px-2 text-left text-sm hover:bg-sidebar-accent aria-[current]:bg-sidebar-accent aria-[current]:font-semibold"
          >
            <Icon aria-hidden className="size-4" />
            {label}
          </button>
        ))}
      </div>
    </div>
  );
}

function Row({
  node,
  depth,
  expanded,
  active,
  pinned,
  select,
  toggle,
  add,
  pin,
  unpin,
  rename,
  remove,
}: {
  node: CoworkNode;
  depth: number;
  // Set on a drawer: whether what it holds is shown.
  expanded?: boolean;
  active: boolean;
  pinned: boolean;
  select: () => void;
  toggle: () => void;
  // Set on a node that holds others.
  add?: () => void;
  pin: () => void;
  unpin: () => void;
  rename: () => void;
  remove: () => void;
}) {
  const t = useT();
  const Icon = TYPE_ICONS[node.type];
  // The row's + and ⋯: hidden until the row is hovered or focused, and
  // always shown on the selected row, touch included.
  const tool = cn(
    "flex size-7 shrink-0 items-center justify-center rounded-md text-muted-foreground hover:bg-background/60",
    !active &&
      "opacity-0 group-focus-within:opacity-100 group-hover:opacity-100",
  );
  return (
    <div
      className={cn(
        "group flex h-9 items-center rounded-lg pr-1 text-sm",
        active
          ? "bg-sidebar-accent font-semibold text-sidebar-accent-foreground"
          : "hover:bg-sidebar-accent/60",
      )}
      style={{ paddingLeft: 4 + depth * 14 }}
    >
      {expanded === undefined ? (
        <span aria-hidden className="size-5 shrink-0" />
      ) : (
        <button
          type="button"
          onClick={toggle}
          aria-expanded={expanded}
          aria-label={t(expanded ? "cowork.close" : "cowork.open", {
            name: node.name,
          })}
          className="flex size-5 shrink-0 items-center justify-center rounded text-muted-foreground"
        >
          <ChevronRightIcon
            aria-hidden
            className={cn(
              "size-3.5 transition-transform",
              expanded && "rotate-90",
            )}
          />
        </button>
      )}
      <button
        type="button"
        onClick={select}
        aria-current={active ? "page" : undefined}
        className="flex h-full min-w-0 flex-1 items-center gap-2 px-1 text-left"
      >
        <Icon aria-hidden className="size-4 shrink-0" />
        <span className="truncate">{node.name}</span>
      </button>
      {add && (
        <button
          type="button"
          onClick={add}
          aria-label={t("cowork.addTo", { name: node.name })}
          title={t("cowork.addTo", { name: node.name })}
          className={tool}
        >
          <PlusIcon aria-hidden className="size-4" />
        </button>
      )}
      <DropdownMenu>
        <DropdownMenuTrigger
          aria-label={t("cowork.more", { name: node.name })}
          title={t("cowork.more", { name: node.name })}
          className={tool}
        >
          <EllipsisIcon aria-hidden className="size-4" />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          <DropdownMenuItem onSelect={pinned ? unpin : pin}>
            {t(pinned ? "cowork.unpin" : "cowork.pin")}
          </DropdownMenuItem>
          <DropdownMenuItem onSelect={rename}>
            {t("cowork.rename")}
          </DropdownMenuItem>
          <DropdownMenuItem onSelect={remove}>
            {t("cowork.delete")}
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </div>
  );
}
