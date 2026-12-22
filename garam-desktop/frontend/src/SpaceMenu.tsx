import { UnreadDot } from "@garam/design/components/unread-dot";
import { cn } from "@garam/design/lib/utils";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import {
  BotIcon,
  BotMessageSquareIcon,
  CheckIcon,
  ChevronRightIcon,
  ChevronsUpDownIcon,
  InboxIcon,
  NotebookTextIcon,
  PackageIcon,
  PlusIcon,
  SearchIcon,
  SettingsIcon,
  StoreIcon,
  UsersIcon,
  type LucideIcon,
} from "lucide-react";
import { useContext } from "react";

import { useT } from "./i18n";
import { RowSlotTarget, SlotTarget } from "./ListColumn";
import { DESKTOP, MENU_WORDS, type MenuKey, NESTS, YOU } from "./shellMenu";
import { COMMANDS } from "./TabBar";

// The icon set of mockup 14's icon board: Lucide, one stroke.
export const MENU_ICONS: Record<MenuKey, LucideIcon> = {
  chat: BotMessageSquareIcon,
  cowork: NotebookTextIcon,
  products: PackageIcon,
  bots: BotIcon,
  people: UsersIcon,
  inbox: InboxIcon,
  admin: SettingsIcon,
};

export interface Space {
  id: string;
  name: string;
  // The letter its badge shows, where it is not the name's first.
  initial?: string;
}

// The column (menu A): the space and the way to another at the top,
// the search, the space's menu as one tree, and the account, the
// Store and Settings at the bottom. The menu shown folds its screen's
// list out under its row; folded, its row keeps a faint mark, so where
// the person is stays in sight.
export function SpaceMenu({
  spaces,
  space,
  choose,
  join,
  home,
  homeCurrent,
  items,
  current,
  open,
  fold,
  pick,
  waiting,
  yours,
  unread,
  action,
  search,
  account,
  store,
  storeCurrent,
  settings,
  settingsCurrent,
}: {
  // The person's own space first, then each organization.
  spaces: Space[];
  space: string;
  choose: (space: string) => void;
  join: () => void;
  // Opens the organization's home; absent in the person's own space.
  home?: () => void;
  homeCurrent: boolean;
  items: MenuKey[];
  current?: MenuKey;
  // Whether the list of the menu shown is folded out.
  open: boolean;
  fold: (open: boolean) => void;
  pick: (item: MenuKey) => void;
  // How many items wait in the Store, shown beside Products.
  waiting: number;
  // How many tasks wait for the person, shown beside Inbox.
  yours: number;
  // How many chats are unread, marked on Chat while its list is away.
  unread: number;
  // What the menu shown offers beside its row, as a new chat.
  action?: React.ReactNode;
  search: () => void;
  account: React.ReactNode;
  // Absent where there is no account to order with.
  store?: () => void;
  storeCurrent: boolean;
  settings: () => void;
  settingsCurrent: boolean;
}) {
  const t = useT();
  const setSlot = useContext(SlotTarget);
  const setRowSlot = useContext(RowSlotTarget);
  const here = spaces.find((one) => one.id === space) ?? spaces[0];
  const top = items.filter((item) => DESKTOP.includes(item));
  const rest = items.filter((item) => !DESKTOP.includes(item));

  // Up and Down walk the rows, Right folds the menu shown out or
  // opens another, Left folds it back.
  const keys = (item: MenuKey) => (event: React.KeyboardEvent) => {
    const rows = [
      ...(event.currentTarget
        .closest("nav")
        ?.querySelectorAll<HTMLElement>("[data-row]") ?? []),
    ];
    const at = rows.indexOf(event.currentTarget as HTMLElement);
    const step = { ArrowDown: 1, ArrowUp: -1 }[event.key];
    if (step) {
      event.preventDefault();
      rows[(at + step + rows.length) % rows.length]?.focus();
    } else if (event.key === "ArrowRight" && NESTS.has(item)) {
      event.preventDefault();
      if (item !== current) pick(item);
      else if (!open) fold(true);
    } else if (event.key === "ArrowLeft" && item === current && open) {
      event.preventDefault();
      fold(false);
    }
  };

  const row = (item: MenuKey) => {
    const Icon = MENU_ICONS[item];
    const [count, counted] =
      item === "products"
        ? [waiting, "store.waitingCount" as const]
        : [item === "inbox" ? yours : 0, "inbox.yoursCount" as const];
    const shown = item === current;
    const nests = NESTS.has(item);
    const out = shown && nests && open;
    // Cowork's row carries its own actions, which its screen places,
    // and no chevron.
    const carries = shown && item === "cowork";
    return (
      <li key={item} className="group/row">
        <div className="relative">
          <button
            type="button"
            data-row
            onClick={() => (shown && nests ? fold(!open) : pick(item))}
            onKeyDown={keys(item)}
            aria-current={shown ? "page" : undefined}
            aria-expanded={shown && nests ? out : undefined}
            className={cn(
              "flex h-8 w-full items-center gap-2.5 rounded-md pr-1.5 pl-2.5 text-left text-sm transition-colors duration-150 outline-none hover:bg-sidebar-accent focus-visible:ring-2 focus-visible:ring-sidebar-ring active:scale-[0.99]",
              shown &&
                !nests &&
                "bg-sidebar-accent font-semibold text-sidebar-accent-foreground",
              // A row whose list is out leaves the mark to the list's
              // own chosen row; folded in, it keeps a faint one.
              shown && nests && "font-semibold text-sidebar-accent-foreground",
              shown && nests && !out && "bg-sidebar-accent/60",
              // Its screen says where no page of it is chosen.
              carries && "group-has-[[data-unchosen]]/row:bg-sidebar-accent/60",
            )}
          >
            <Icon
              aria-hidden
              className={cn(
                "size-4.5 shrink-0",
                shown ? "text-foreground" : "text-muted-foreground",
              )}
            />
            <span className="flex-1 truncate">{t(MENU_WORDS[item])}</span>
            {count ? (
              <span className="text-xs font-normal text-muted-foreground">
                <span aria-hidden>{count}</span>
                <span className="sr-only">{t(counted, { count })}</span>
              </span>
            ) : null}
            {item === "chat" && unread > 0 && !out && (
              <UnreadDot label={t("chat.unread", { count: unread })} />
            )}
            {shown && action && <span aria-hidden className="w-6" />}
            {carries && <span aria-hidden className="w-12" />}
            {nests && item !== "cowork" && (
              <ChevronRightIcon
                aria-hidden
                className={cn(
                  "size-3.75 shrink-0 text-muted-foreground opacity-0 transition-[opacity,rotate] duration-200 ease-out group-focus-within/row:opacity-100 group-hover/row:opacity-100 motion-reduce:transition-none",
                  out && "rotate-90 opacity-100",
                )}
              />
            )}
          </button>
          {shown && action && (
            <div
              className={cn(
                "absolute top-1/2 -translate-y-1/2",
                nests ? "right-7" : "right-1",
              )}
            >
              {action}
            </div>
          )}
          {carries && (
            <div
              ref={setRowSlot}
              className="absolute top-1/2 right-1.5 flex -translate-y-1/2 gap-0.5"
            />
          )}
        </div>
        {shown && nests && (
          // The fold grows from nothing to its list's height.
          <div
            inert={!out}
            className={cn(
              "grid transition-[grid-template-rows,opacity] duration-200 ease-out motion-reduce:transition-none",
              out ? "grid-rows-[1fr] opacity-100" : "grid-rows-[0fr] opacity-0",
            )}
          >
            <div className="min-h-0 overflow-hidden">
              <div ref={setSlot} className="pt-0.5 pb-1.5 pl-4.5 empty:p-0" />
            </div>
          </div>
        )}
      </li>
    );
  };

  const badge = (one: Space) => (
    <span
      aria-hidden
      className={cn(
        "flex size-6 shrink-0 items-center justify-center text-xs font-bold uppercase",
        one.id === YOU
          ? "rounded-full border bg-background text-foreground"
          : "rounded-md bg-primary text-primary-foreground",
      )}
    >
      {one.initial ?? [...one.name][0]}
    </span>
  );
  const switcher = (trigger: React.ReactNode) => (
    <DropdownMenu>
      {trigger}
      <DropdownMenuContent align="start" className="w-60">
        <DropdownMenuLabel className="text-xs text-muted-foreground">
          {t("shell.spaces")}
        </DropdownMenuLabel>
        {spaces.map((one) => (
          <DropdownMenuItem key={one.id} onSelect={() => choose(one.id)}>
            {badge(one)}
            <span className="min-w-0 flex-1 truncate">{one.name}</span>
            {one.id === space && <CheckIcon aria-hidden className="size-4" />}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  );
  const name = (
    <>
      {badge(here)}
      <span className="min-w-0 flex-1 truncate text-left text-sm font-semibold">
        {here.name}
      </span>
    </>
  );

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="flex items-center gap-0.5 px-2 pt-2.5">
        {home ? (
          <>
            <button
              type="button"
              onClick={home}
              aria-label={t("shell.home", { name: here.name })}
              aria-current={homeCurrent ? "page" : undefined}
              className="flex h-9 min-w-0 flex-1 items-center gap-2 rounded-md px-2 transition-colors hover:bg-sidebar-accent aria-[current]:bg-sidebar-accent"
            >
              {name}
            </button>
            {switcher(
              <DropdownMenuTrigger
                aria-label={t("shell.switchSpace")}
                title={t("shell.switchSpace")}
                className="flex size-8 shrink-0 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-sidebar-accent"
              >
                <ChevronsUpDownIcon aria-hidden className="size-4" />
              </DropdownMenuTrigger>,
            )}
          </>
        ) : (
          switcher(
            <DropdownMenuTrigger
              aria-label={t("shell.switchSpace")}
              className="flex h-9 min-w-0 flex-1 items-center gap-2 rounded-md px-2 transition-colors hover:bg-sidebar-accent"
            >
              {name}
              <ChevronsUpDownIcon
                aria-hidden
                className="size-4 shrink-0 text-muted-foreground"
              />
            </DropdownMenuTrigger>,
          )
        )}
        <button
          type="button"
          onClick={join}
          aria-label={t("shell.joinOrg")}
          title={t("shell.joinOrg")}
          className="flex size-8 shrink-0 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-sidebar-accent hover:text-foreground"
        >
          <PlusIcon aria-hidden className="size-4" />
        </button>
      </div>
      <div className="px-2 pt-2">
        <button
          type="button"
          onClick={search}
          className="flex h-8 w-full items-center gap-2 rounded-md border border-sidebar-border bg-background px-2.5 text-sm text-muted-foreground shadow-xs transition-colors hover:text-foreground"
        >
          <SearchIcon aria-hidden className="size-4" />
          <span className="flex-1 text-left">{t("shell.search")}</span>
          <kbd className="rounded border bg-muted px-1 font-sans text-xs leading-4">
            {COMMANDS.replace("+", " ")}
          </kbd>
        </button>
      </div>
      <nav
        aria-label={t("shell.menu", { name: here.name })}
        className="min-h-0 flex-1 overflow-y-auto px-2 pt-3 pb-2"
      >
        <ul className="flex flex-col">{top.map(row)}</ul>
        {rest.length > 0 && (
          <>
            <div aria-hidden className="mx-2.5 my-2 border-t" />
            <ul className="flex flex-col">{rest.map(row)}</ul>
          </>
        )}
      </nav>
      <div className="flex items-center gap-1 border-t border-sidebar-border px-2 py-2">
        <div className="min-w-0 flex-1">{account}</div>
        {store && (
          <Corner
            label={t("menu.store")}
            current={storeCurrent}
            onClick={store}
          >
            <StoreIcon aria-hidden className="size-4" />
          </Corner>
        )}
        <Corner
          label={t("shell.settings")}
          current={settingsCurrent}
          onClick={settings}
        >
          <SettingsIcon aria-hidden className="size-4" />
        </Corner>
      </div>
    </div>
  );
}

function Corner({
  label,
  current,
  onClick,
  children,
}: {
  label: string;
  current: boolean;
  onClick: () => void;
  children: React.ReactNode;
}) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      aria-current={current || undefined}
      onClick={onClick}
      className="flex size-8 shrink-0 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-sidebar-accent hover:text-foreground aria-[current]:bg-sidebar-accent aria-[current]:text-foreground"
    >
      {children}
    </button>
  );
}
