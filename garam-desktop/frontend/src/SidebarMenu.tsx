import { Button } from "@garam/design/ui/button";
import { cn } from "@garam/design/lib/utils";
import {
  ArrowDownIcon,
  ArrowUpIcon,
  BotIcon,
  EyeIcon,
  EyeOffIcon,
  FileTextIcon,
  GripVerticalIcon,
  InboxIcon,
  MessageSquareIcon,
  StoreIcon,
  type LucideIcon,
} from "lucide-react";
import { useState } from "react";

import { WaitingCount } from "./Products";
import { MENU, type MenuId, moved, type SidebarPrefs } from "./sidebarPrefs";

export const MENU_ITEMS: Record<MenuId, { label: string; Icon: LucideIcon }> = {
  chat: { label: "Chat", Icon: MessageSquareIcon },
  documents: { label: "Documents", Icon: FileTextIcon },
  bots: { label: "Bots", Icon: BotIcon },
  inbox: { label: "Inbox", Icon: InboxIcon },
  store: { label: "Store", Icon: StoreIcon },
};

// The Store is an organization's, so with none chosen the menu has no
// such item.
const inMenu = (hasStore: boolean) => (id: MenuId) =>
  hasStore || id !== "store";

// One entry of the sidebar. In the rail it is its icon alone.
export function SidebarEntry({
  label,
  Icon,
  current,
  compact,
  onClick,
  children,
}: {
  label: string;
  Icon: LucideIcon;
  current?: boolean;
  compact: boolean;
  onClick: () => void;
  // A badge after the label.
  children?: React.ReactNode;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-current={current ? "page" : undefined}
      title={compact ? label : undefined}
      className={cn(
        "relative flex h-row shrink-0 items-center gap-2 rounded-md px-2 text-sm text-sidebar-foreground hover:bg-sidebar-accent",
        compact && "w-row justify-center self-center px-0",
        current && "bg-sidebar-accent font-semibold",
      )}
    >
      <Icon aria-hidden className="size-4 shrink-0" />
      {/* Read out in the rail too, before any badge. */}
      <span className={compact ? "sr-only" : "truncate"}>{label}</span>
      {children && (
        <span className={compact ? "absolute -top-1 -right-1" : "ml-auto"}>
          {children}
        </span>
      )}
    </button>
  );
}

// The menu, and the editing of its order and of what it shows.
export function SidebarMenu({
  prefs,
  current,
  compact,
  go,
  change,
  hasStore,
  waiting,
}: {
  prefs: SidebarPrefs;
  current?: MenuId;
  compact: boolean;
  go: (id: MenuId) => void;
  change: (to: Partial<SidebarPrefs>) => void;
  hasStore: boolean;
  // How many items wait in the Store.
  waiting: number;
}) {
  const [editing, setEditing] = useState(false);
  const order = prefs.order.filter(inMenu(hasStore));
  // A hidden Store is back while something waits in it, so the count is
  // never out of reach.
  const listed = order.filter(
    (id) => !prefs.hidden.includes(id) || (id === "store" && waiting > 0),
  );
  const hidden = order.length - listed.length;

  if (editing && !compact)
    return (
      <EditMenu
        prefs={prefs}
        hasStore={hasStore}
        change={change}
        done={() => setEditing(false)}
      />
    );
  return (
    <div className="flex flex-col gap-0.5">
      <div role="group" aria-label="Menu" className="flex flex-col gap-0.5">
        {listed.map((id) => (
          <SidebarEntry
            key={id}
            {...MENU_ITEMS[id]}
            current={current === id}
            compact={compact}
            onClick={() => go(id)}
          >
            {id === "store" && waiting > 0 && <WaitingCount count={waiting} />}
          </SidebarEntry>
        ))}
      </div>
      {!compact && (
        <button
          type="button"
          onClick={() => setEditing(true)}
          className="self-start rounded-md px-2 py-1 text-xs text-muted-foreground hover:text-foreground"
        >
          Edit menu
          {hidden > 0 && ` · ${hidden} hidden`}
        </button>
      )}
    </div>
  );
}

function EditMenu({
  prefs: { order, hidden },
  hasStore,
  change,
  done,
}: {
  prefs: SidebarPrefs;
  hasStore: boolean;
  change: (to: Partial<SidebarPrefs>) => void;
  done: () => void;
}) {
  const [dragged, setDragged] = useState<MenuId>();
  const shown = order.filter(inMenu(hasStore));
  const off = shown.filter((id) => hidden.includes(id)).length;
  // to counts among the items listed; the order holds them all.
  const move = (id: MenuId, to: number) => {
    const other = shown[to];
    if (other) change({ order: moved(order, id, order.indexOf(other)) });
  };

  return (
    <div className="flex flex-col gap-0.5">
      <ul aria-label="Menu items" className="flex flex-col gap-0.5">
        {shown.map((id, at) => {
          const { label, Icon } = MENU_ITEMS[id];
          const out = hidden.includes(id);
          return (
            <li
              key={id}
              draggable
              onDragStart={(event) => {
                setDragged(id);
                // WebKit starts no drag that carries nothing.
                event.dataTransfer?.setData("text/plain", id);
              }}
              onDragOver={(event) => event.preventDefault()}
              onDrop={(event) => {
                event.preventDefault();
                if (dragged) move(dragged, at);
                setDragged(undefined);
              }}
              className="flex h-row cursor-grab items-center gap-1 rounded-md border border-dashed border-sidebar-border pl-1 text-sm"
            >
              <GripVerticalIcon
                aria-hidden
                className="size-4 shrink-0 text-muted-foreground"
              />
              <span
                className={cn(
                  "flex min-w-0 flex-1 items-center gap-2",
                  out && "opacity-50",
                )}
              >
                <Icon aria-hidden className="size-4 shrink-0" />
                <span className="truncate">{label}</span>
              </span>
              <Button
                variant="ghost"
                size="icon-xs"
                aria-label={`Move ${label} up`}
                disabled={at === 0}
                onClick={() => move(id, at - 1)}
              >
                <ArrowUpIcon aria-hidden />
              </Button>
              <Button
                variant="ghost"
                size="icon-xs"
                aria-label={`Move ${label} down`}
                disabled={at === shown.length - 1}
                onClick={() => move(id, at + 1)}
              >
                <ArrowDownIcon aria-hidden />
              </Button>
              <Button
                variant="ghost"
                size="icon-xs"
                aria-label={out ? `Show ${label}` : `Hide ${label}`}
                onClick={() =>
                  change({
                    hidden: out
                      ? hidden.filter((one) => one !== id)
                      : [...hidden, id],
                  })
                }
              >
                {out ? <EyeOffIcon aria-hidden /> : <EyeIcon aria-hidden />}
              </Button>
            </li>
          );
        })}
      </ul>
      <div className="flex items-center gap-1 px-1 pt-1">
        <Button size="xs" onClick={done}>
          Done
        </Button>
        <Button
          size="xs"
          variant="ghost"
          onClick={() => change({ order: [...MENU], hidden: [] })}
        >
          Reset
        </Button>
        {off > 0 && (
          <span className="ml-auto text-xs text-muted-foreground">
            {off} hidden
          </span>
        )}
      </div>
    </div>
  );
}
