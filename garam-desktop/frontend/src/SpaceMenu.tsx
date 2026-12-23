import { UnreadDot } from "@garam/design/components/unread-dot";
import { orgColor } from "@garam/design/lib/org-color";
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
  CheckIcon,
  ChevronRightIcon,
  ChevronsUpDownIcon,
  FileTextIcon,
  InboxIcon,
  LayoutGridIcon,
  MessageCircleIcon,
  PlusIcon,
  SearchIcon,
  SettingsIcon,
  StoreIcon,
  UsersIcon,
  type LucideIcon,
} from "lucide-react";
import { useContext } from "react";

import { useT } from "./i18n";
import { SlotTarget } from "./ListColumn";
import type { Org } from "./OrgBadge";
import { MENU_WORDS, type MenuKey, NESTS, UPPER } from "./shellMenu";
import { useAccounts } from "./signIns";
import { COMMANDS } from "./TabBar";

// The icon set of mockup 14's icon board: Lucide, one stroke. The
// robot marks the person's own bots and nothing else.
export const MENU_ICONS: Record<MenuKey, LucideIcon> = {
  chat: MessageCircleIcon,
  inbox: InboxIcon,
  bots: BotIcon,
  documents: FileTextIcon,
  teams: UsersIcon,
  cowork: LayoutGridIcon,
  admin: SettingsIcon,
};

// The column (ADR-0398): the organization and the way to another at
// the top, the search, the person's own menu above the organization's,
// and the account, the Store and Settings at the bottom. The menu shown
// folds its screen's list out under its row; folded, its row keeps a
// faint mark, so where the person is stays in sight.
export function SpaceMenu({
  orgs,
  org,
  choose,
  join,
  home,
  homeCurrent,
  items,
  current,
  administers,
  open,
  fold,
  pick,
  waiting,
  yours,
  yoursPartial = false,
  unread,
  action,
  search,
  account,
  store,
  storeCurrent,
  settings,
  settingsCurrent,
}: {
  orgs: readonly Org[];
  // The organization chosen; absent in none.
  org?: Org;
  choose: (org: string) => void;
  join: () => void;
  // Opens the organization's home.
  home: () => void;
  homeCurrent: boolean;
  items: MenuKey[];
  current?: MenuKey;
  // Whether the person administers the organization, without which
  // Manage keeps no list.
  administers: boolean;
  // Whether the list of the menu shown is folded out.
  open: boolean;
  fold: (open: boolean) => void;
  pick: (item: MenuKey) => void;
  // How many items wait in the organization's products, shown beside
  // Manage.
  waiting: number;
  // How many tasks wait for the person, shown beside Inbox.
  yours: number;
  // An organization's are missing, so the count is not the whole.
  yoursPartial?: boolean;
  // How many chat messages are unread, marked on Chat while its list is
  // not out.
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
  const signInNeeded = useAccounts().waiting.size > 0;
  const setSlot = useContext(SlotTarget);
  const top = items.filter((item) => UPPER.includes(item));
  const rest = items.filter((item) => !UPPER.includes(item));
  const nesting = (item: MenuKey) =>
    NESTS.has(item) && (item !== "admin" || administers);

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
    } else if (event.key === "ArrowRight" && nesting(item)) {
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
      item === "admin"
        ? [waiting, "store.waitingCount" as const]
        : [item === "inbox" ? yours : 0, "inbox.yoursCount" as const];
    const shown = item === current;
    const nests = nesting(item);
    const out = shown && nests && open;
    // The open list of chats marks the chat chosen, so its row is left
    // unmarked, and what folds it or starts a chat shows on approach.
    const quiet = out && item === "chat";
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
              "flex h-8.5 w-full items-center gap-2.5 rounded-md px-2.5 text-left text-sm transition-colors duration-150 outline-none hover:bg-sidebar-accent focus-visible:ring-2 focus-visible:ring-sidebar-ring active:scale-[0.99]",
              shown &&
                !nests &&
                "bg-sidebar-accent font-semibold text-sidebar-accent-foreground",
              // A row whose list folds out is marked a step lighter
              // than the list's own chosen row, open or folded.
              shown && nests && "font-semibold text-sidebar-accent-foreground",
              shown && nests && !quiet && "bg-sidebar-accent/60",
            )}
          >
            <Icon
              aria-hidden
              className={cn(
                "size-4 shrink-0",
                shown ? "text-foreground" : "text-muted-foreground",
              )}
            />
            <span className="flex-1 truncate">{t(MENU_WORDS[item])}</span>
            {count ? (
              <span
                aria-label={t(counted, { count })}
                className="text-xs font-normal text-muted-foreground"
              >
                {item === "inbox" && yoursPartial ? `${count}+` : count}
              </span>
            ) : null}
            {item === "chat" && unread > 0 && !out && (
              <UnreadDot label={t("chat.unread", { count: unread })} />
            )}
            {shown && action && <span aria-hidden className="w-6" />}
            {nests && (
              <ChevronRightIcon
                aria-hidden
                className={cn(
                  "size-4 shrink-0 text-muted-foreground opacity-0 transition-[opacity,rotate] duration-200 ease-out group-focus-within/row:opacity-100 group-hover/row:opacity-100 motion-reduce:transition-none",
                  out && "rotate-90",
                  out && !quiet && "opacity-100",
                )}
              />
            )}
          </button>
          {shown && action && (
            <div
              className={cn(
                "absolute top-1/2 -translate-y-1/2",
                nests ? "right-7" : "right-1",
                quiet &&
                  "opacity-0 group-focus-within/row:opacity-100 group-hover/row:opacity-100",
              )}
            >
              {action}
            </div>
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
              {/* The chat rows span the column and indent themselves. */}
              <div
                ref={setSlot}
                className={cn(
                  "pt-0.5 pb-1 empty:p-0",
                  item !== "chat" && "pl-4",
                )}
              />
            </div>
          </div>
        )}
      </li>
    );
  };

  const badge = (one: Org) => (
    <span
      aria-hidden
      className={cn(
        "flex size-6 shrink-0 items-center justify-center rounded-md text-xs font-bold uppercase",
        orgColor(one.id),
      )}
    >
      {[...one.name][0]}
    </span>
  );
  const group = (label: string, rows: MenuKey[]) => (
    <>
      <p
        aria-hidden
        className="px-2.5 pt-1 pb-1.5 text-xs text-muted-foreground select-none"
      >
        {label}
      </p>
      <ul aria-label={label} className="flex flex-col">
        {rows.map(row)}
      </ul>
    </>
  );

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="flex items-center gap-0.5 px-2 pt-2.5">
        {org ? (
          <>
            <button
              type="button"
              onClick={home}
              aria-label={t("shell.home", { name: org.name })}
              aria-current={homeCurrent ? "page" : undefined}
              className="flex h-9 min-w-0 flex-1 items-center gap-2 rounded-md px-2 transition-colors hover:bg-sidebar-accent aria-[current]:bg-sidebar-accent"
            >
              {badge(org)}
              <span className="min-w-0 flex-1 truncate text-left text-sm font-semibold">
                {org.name}
              </span>
            </button>
            <DropdownMenu>
              <DropdownMenuTrigger
                aria-label={t("shell.switchOrg")}
                title={t("shell.switchOrg")}
                className="flex size-8 shrink-0 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-sidebar-accent"
              >
                <ChevronsUpDownIcon aria-hidden className="size-4" />
              </DropdownMenuTrigger>
              <DropdownMenuContent align="start" className="w-60">
                <DropdownMenuLabel className="text-xs text-muted-foreground">
                  {t("shell.organizations")}
                </DropdownMenuLabel>
                {orgs.map((one) => (
                  <DropdownMenuItem
                    key={one.id}
                    onSelect={() => choose(one.id)}
                  >
                    {badge(one)}
                    <span className="min-w-0 flex-1 truncate">{one.name}</span>
                    {one.id === org.id && (
                      <CheckIcon aria-hidden className="size-4" />
                    )}
                  </DropdownMenuItem>
                ))}
              </DropdownMenuContent>
            </DropdownMenu>
            <button
              type="button"
              onClick={join}
              aria-label={t("shell.joinOrg")}
              title={t("shell.joinOrg")}
              className="flex size-8 shrink-0 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-sidebar-accent hover:text-foreground"
            >
              <PlusIcon aria-hidden className="size-4" />
            </button>
          </>
        ) : (
          <button
            type="button"
            onClick={join}
            className="flex h-9 min-w-0 flex-1 items-center gap-2 rounded-md px-2 text-sm text-muted-foreground transition-colors hover:bg-sidebar-accent hover:text-foreground"
          >
            <PlusIcon aria-hidden className="size-4 shrink-0" />
            <span className="truncate">{t("shell.joinOrg")}</span>
          </button>
        )}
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
        aria-label={t("shell.menu")}
        className="min-h-0 flex-1 overflow-y-auto px-2 pt-3 pb-2"
      >
        {group(t("shell.mine"), top)}
        {org && (
          <>
            <div aria-hidden className="mx-2.5 my-2 border-t" />
            {group(t("shell.organization"), rest)}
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
          label={t(
            signInNeeded ? "aiAccounts.settingsNeeded" : "shell.settings",
          )}
          current={settingsCurrent}
          onClick={settings}
        >
          <SettingsIcon aria-hidden className="size-4" />
          {signInNeeded && (
            <span
              aria-hidden
              className="absolute top-1 right-1 size-1.75 rounded-full bg-brand"
            />
          )}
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
      className="relative flex size-8 shrink-0 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-sidebar-accent hover:text-foreground aria-[current]:bg-sidebar-accent aria-[current]:text-foreground"
    >
      {children}
    </button>
  );
}
