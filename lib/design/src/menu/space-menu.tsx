import {
  BotIcon,
  CheckIcon,
  ChevronRightIcon,
  ChevronsUpDownIcon,
  FileTextIcon,
  InboxIcon,
  MessageCircleIcon,
  NotebookTextIcon,
  PlusIcon,
  SearchIcon,
  SettingsIcon,
  StoreIcon,
  UsersIcon,
  type LucideIcon,
} from "lucide-react";

import { UnreadDot } from "../components/unread-dot";
import { openMore } from "../teams/context-menu";
import { orgColor, orgInitial } from "../lib/org-color";
import { cn } from "../lib/utils";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "../ui/dropdown-menu";
import { useEnv } from "./env";
import { type MenuPlace, Place } from "./place";
import type { Word } from "./words";

export type MenuKey =
  "chat" | "inbox" | "bots" | "documents" | "teams" | "cowork" | "admin";

export const MENU_WORDS: Record<MenuKey, Word> = {
  chat: "menu.chat",
  inbox: "menu.inbox",
  bots: "menu.mybots",
  documents: "menu.documents",
  teams: "menu.teams",
  cowork: "menu.cowork",
  admin: "menu.admin",
};

// The icon set of mockup 14's icon board: Lucide, one stroke. The
// robot marks the person's own bots and nothing else.
export const MENU_ICONS: Record<MenuKey, LucideIcon> = {
  chat: MessageCircleIcon,
  inbox: InboxIcon,
  bots: BotIcon,
  documents: FileTextIcon,
  teams: UsersIcon,
  cowork: NotebookTextIcon,
  admin: SettingsIcon,
};

export interface MenuRow extends MenuPlace {
  key: MenuKey;
  // The row is what leads to the screen shown.
  current?: boolean;
  // The screen shown is inside this menu.
  here?: boolean;
  // Its screen keeps a list, which folds out under the row.
  nests?: boolean;
  // The list, while the menu is the one shown.
  list?: {
    out: boolean;
    content: React.ReactNode;
    // Absent where the list is out for as long as its screen is shown.
    fold?: (out: boolean) => void;
  };
  // A number beside the row, and what it is said to count.
  count?: { text: string; label: string };
  // What the unread mark says, where something is unread.
  unread?: string;
  // What the menu shown offers beside its row, and how many buttons it
  // is. A right click on the row opens the menu of the one marked
  // `data-more`.
  action?: { content: React.ReactNode; buttons: 1 | 2 };
  // Drawn without showing, while where it leads is still being read.
  held?: boolean;
}

export interface MenuOrg extends MenuPlace {
  id: string;
  name: string;
}

// The look of the small buttons at the column's foot, for an app's own.
export const MENU_CORNER =
  "flex size-8 shrink-0 items-center justify-center rounded-md text-muted-foreground transition-colors outline-none hover:bg-sidebar-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-sidebar-ring aria-[current]:bg-sidebar-accent aria-[current]:text-foreground data-[state=open]:bg-sidebar-accent max-md:size-11";

const SIDE =
  "flex size-8 shrink-0 items-center justify-center rounded-md text-muted-foreground transition-colors outline-none hover:bg-sidebar-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-sidebar-ring max-md:size-11";

// The column (ADR-0398): the organization and the way to another at
// the top, the search, the person's own menu above the organization's,
// and the account, the Store and the settings at the bottom. The menu
// shown folds its screen's list out under its row; folded, its row
// keeps a faint mark, so where the person is stays in sight.
export function SpaceMenu({
  org,
  orgs,
  home,
  join,
  search,
  shortcut,
  mine,
  organization,
  organizationHeld = false,
  after,
  account,
  store,
  settings,
}: {
  // The organization chosen; absent in none.
  org?: { id: string; name: string };
  orgs: readonly MenuOrg[];
  // The organization's first page.
  home: MenuPlace & { current?: boolean };
  // The way into another organization.
  join: MenuPlace;
  search: () => void;
  // The key that opens the search, where the app has one.
  shortcut?: string;
  mine: readonly MenuRow[];
  // The chosen organization's rows: the ones the app has.
  organization: readonly MenuRow[];
  organizationHeld?: boolean;
  // What the app shows under the menu, inside the same scroll.
  after?: React.ReactNode;
  account: React.ReactNode;
  // Absent where there is no account to order with.
  store?: MenuPlace & { current?: boolean };
  settings: React.ReactNode;
}) {
  const { t } = useEnv();

  const badge = (one: { id: string; name: string }, size: string) => (
    <span
      aria-hidden
      className={cn(
        "flex shrink-0 items-center justify-center rounded-md text-xs leading-none font-bold",
        size,
        orgColor(one.id),
      )}
    >
      {orgInitial(one.name)}
    </span>
  );
  const group = (label: string, rows: readonly MenuRow[]) => (
    <>
      <p
        aria-hidden
        className="px-2.5 pt-1 pb-1.5 text-xs text-muted-foreground select-none"
      >
        {label}
      </p>
      <ul aria-label={label} className="flex flex-col">
        {rows.map((row) => (
          <Row key={row.key} row={row} />
        ))}
      </ul>
    </>
  );

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="flex items-center gap-0.5 px-2 pt-2.5">
        {org ? (
          <>
            <Place
              to={home}
              aria-label={t("shell.home", { name: org.name })}
              aria-current={home.current ? "page" : undefined}
              className="flex h-9 min-w-0 flex-1 items-center gap-2 rounded-md px-2 transition-colors outline-none hover:bg-sidebar-accent focus-visible:ring-2 focus-visible:ring-sidebar-ring has-data-[pending=true]:bg-sidebar-accent aria-[current]:bg-sidebar-accent max-md:h-11"
            >
              {badge(org, "size-6")}
              <span className="min-w-0 flex-1 truncate text-left text-sm font-semibold">
                {org.name}
              </span>
            </Place>
            <DropdownMenu>
              <DropdownMenuTrigger
                aria-label={t("shell.switchOrg", { name: org.name })}
                title={t("shell.switchOrg", { name: org.name })}
                className={SIDE}
              >
                <ChevronsUpDownIcon aria-hidden className="size-4" />
              </DropdownMenuTrigger>
              <DropdownMenuContent
                align="end"
                collisionPadding={8}
                className="w-75 p-1.5"
              >
                {orgs.map((one) => (
                  <DropdownMenuItem
                    key={one.id}
                    asChild
                    className="h-9 w-full gap-2.5 px-2.5 aria-[current]:bg-accent max-md:h-11"
                  >
                    <Place
                      to={one}
                      aria-current={one.id === org.id ? "true" : undefined}
                      data-org={one.id}
                    >
                      {badge(one, "size-5")}
                      <span className="min-w-0 flex-1 truncate text-left">
                        {one.name}
                      </span>
                      {one.id === org.id && (
                        <CheckIcon aria-hidden className="size-4" />
                      )}
                    </Place>
                  </DropdownMenuItem>
                ))}
              </DropdownMenuContent>
            </DropdownMenu>
            <Place
              to={join}
              aria-label={t("shell.joinOrg")}
              title={t("shell.joinOrg")}
              className={SIDE}
            >
              <PlusIcon aria-hidden className="size-4" />
            </Place>
          </>
        ) : (
          <Place
            to={join}
            className="flex h-9 min-w-0 flex-1 items-center gap-2 rounded-md px-2 text-sm text-muted-foreground transition-colors outline-none hover:bg-sidebar-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-sidebar-ring max-md:h-11"
          >
            <PlusIcon aria-hidden className="size-4 shrink-0" />
            <span className="truncate">{t("shell.joinOrg")}</span>
          </Place>
        )}
      </div>
      <div className="px-2 pt-2">
        <button
          type="button"
          onClick={search}
          className="flex h-8 w-full items-center gap-2 rounded-md border border-sidebar-border bg-background px-2.5 text-sm text-muted-foreground shadow-xs transition-colors outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-sidebar-ring max-md:h-11"
        >
          <SearchIcon aria-hidden className="size-4" />
          <span className="flex-1 text-left">{t("shell.search")}</span>
          {shortcut && (
            <kbd className="rounded border bg-muted px-1 font-sans text-xs leading-4">
              {shortcut}
            </kbd>
          )}
        </button>
      </div>
      <nav
        aria-label={t("shell.menu")}
        className="min-h-0 flex-1 overflow-y-auto px-2 pt-3 pb-2"
      >
        {group(t("shell.mine"), mine)}
        {organization.length > 0 && (
          <div className={organizationHeld ? "invisible" : undefined}>
            <div aria-hidden className="mx-2.5 my-2 border-t" />
            {group(t("shell.organization"), organization)}
          </div>
        )}
        {after}
      </nav>
      <div className="flex items-center gap-1 border-t border-sidebar-border px-2 py-2">
        <div className="min-w-0 flex-1">{account}</div>
        {store && (
          <Place
            to={store}
            aria-label={t("menu.store")}
            title={t("menu.store")}
            aria-current={store.current || undefined}
            className={MENU_CORNER}
          >
            <StoreIcon aria-hidden className="size-4" />
          </Place>
        )}
        {settings}
      </div>
    </div>
  );
}

// Up and Down walk the rows, Right folds the menu shown out or opens
// another, Left folds it back.
function walk(row: MenuRow, event: React.KeyboardEvent<HTMLElement>) {
  const rows = [
    ...(event.currentTarget
      .closest("nav")
      ?.querySelectorAll<HTMLElement>("[data-row]") ?? []),
  ];
  const at = rows.indexOf(event.currentTarget);
  const step = { ArrowDown: 1, ArrowUp: -1 }[event.key];
  if (step) {
    event.preventDefault();
    rows[(at + step + rows.length) % rows.length]?.focus();
  } else if (event.key === "ArrowRight" && row.nests) {
    event.preventDefault();
    if (!row.here) event.currentTarget.click();
    else if (row.list && !row.list.out) row.list.fold?.(true);
  } else if (event.key === "ArrowLeft" && row.list?.out && row.list.fold) {
    event.preventDefault();
    row.list.fold(false);
  }
}

function Row({ row }: { row: MenuRow }) {
  const Icon = MENU_ICONS[row.key];
  const { t } = useEnv();
  const { list, action, count } = row;
  const out = !!list?.out;
  const here = !!(row.here ?? row.current);
  // The open list of chats marks the chat chosen, so its row's own mark
  // gives way to that one, and what folds it or starts a chat shows on
  // approach where there is a pointer to approach with.
  const quiet = out && row.key === "chat";
  // The arrow lies over the row's end. A folded row with nothing beside
  // it gives it no room, so its count and unread mark, which give way to
  // the arrow, end where every other row's do. Where nothing can hover
  // the arrow is always shown, and every row gives it room.
  const room = !!row.nests && (out || !!action);
  const giveWay =
    row.nests && !room
      ? "group-focus-within/row:opacity-0 group-hover/row:opacity-0 touch:opacity-100!"
      : undefined;
  return (
    <li className={cn("group/row", row.held && "invisible")}>
      <div className="relative" onContextMenu={openMore}>
        <Place
          to={row}
          data-row
          onKeyDown={(event) => walk(row, event)}
          aria-current={row.current ? "page" : undefined}
          aria-expanded={list?.fold ? out : undefined}
          className={cn(
            "relative flex h-8.5 w-full items-center gap-2.5 rounded-md px-2.5 text-left text-sm transition-colors duration-150 outline-none hover:bg-sidebar-accent focus-visible:ring-2 focus-visible:ring-sidebar-ring active:scale-[0.99] has-data-[pending=true]:bg-sidebar-accent max-md:h-11",
            row.current &&
              !row.nests &&
              "bg-sidebar-accent font-semibold text-sidebar-accent-foreground",
            // A row whose list folds out is marked a step lighter
            // than the list's own chosen row, open or folded.
            here && row.nests && "font-semibold text-sidebar-accent-foreground",
            row.current && row.nests && "bg-sidebar-accent/60",
            row.current &&
              quiet &&
              "group-has-[[data-list]_[aria-current]]/row:not-hover:not-has-data-[pending=true]:bg-transparent",
          )}
        >
          <Icon
            aria-hidden
            className={cn(
              "size-4 shrink-0",
              here ? "text-foreground" : "text-muted-foreground",
            )}
          />
          <span className="flex-1 truncate">{t(MENU_WORDS[row.key])}</span>
          {count && (
            <>
              <span
                aria-hidden
                className={cn(
                  "text-xs font-normal text-muted-foreground tabular-nums",
                  giveWay,
                )}
              >
                {count.text}
              </span>
              <span className="sr-only">{count.label}</span>
            </>
          )}
          {row.unread && !out && (
            <UnreadDot label={row.unread} className={giveWay} />
          )}
          {action && (
            <span
              aria-hidden
              className={
                action.buttons === 2 ? "w-13 max-md:w-23" : "w-6 max-md:w-11"
              }
            />
          )}
          <span
            aria-hidden
            data-room
            className={cn("size-4 shrink-0", !room && "hidden touch:block")}
          />
          {row.nests && (
            <ChevronRightIcon
              aria-hidden
              className={cn(
                "absolute right-2.5 size-4 text-muted-foreground opacity-0 transition-[opacity,rotate] duration-200 ease-out group-focus-within/row:opacity-100 group-hover/row:opacity-100 touch:opacity-100 motion-reduce:transition-none",
                out && "rotate-90",
                out && !quiet && "opacity-100",
              )}
            />
          )}
        </Place>
        {action && (
          <div
            className={cn(
              "absolute top-1/2 flex -translate-y-1/2 items-center gap-1",
              row.nests ? "right-7" : "right-1",
              quiet &&
                "opacity-0 group-focus-within/row:opacity-100 group-hover/row:opacity-100 max-md:opacity-100 touch:opacity-100",
            )}
          >
            {action.content}
          </div>
        )}
      </div>
      {list && (
        // The fold grows from nothing to its list's height.
        <div
          data-list
          inert={!out}
          className={cn(
            "grid transition-[grid-template-rows,opacity] duration-200 ease-out motion-reduce:transition-none",
            out ? "grid-rows-[1fr] opacity-100" : "grid-rows-[0fr] opacity-0",
          )}
        >
          <div className="min-h-0 overflow-hidden">{list.content}</div>
        </div>
      )}
    </li>
  );
}
