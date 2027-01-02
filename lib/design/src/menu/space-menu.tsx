import {
  ArrowLeftIcon,
  ArrowUpRightIcon,
  BookOpenIcon,
  BotIcon,
  CheckIcon,
  ChevronRightIcon,
  ChevronsUpDownIcon,
  createLucideIcon,
  FileIcon,
  InboxIcon,
  MessageCircleIcon,
  NotebookTextIcon,
  SquareCheckIcon,
  PlusIcon,
  SearchIcon,
  UsersIcon,
  type LucideIcon,
} from "lucide-react";
import {
  type ComponentPropsWithRef,
  useCallback,
  useEffect,
  useRef,
} from "react";

import { UnreadDot } from "../components/unread-dot";
import { useLongPress } from "../hooks/use-long-press";
import { openMore } from "../teams/context-menu";
import { orgColor, orgInitial } from "../lib/org-color";
import { cn } from "../lib/class-names";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "../ui/dropdown-menu";
import { MenuGroup, walkRows } from "./entry";
import { useEnv } from "./env";
import { type MenuPlace, Place } from "./place";
import type { Word } from "./words";

export type MenuKey =
  | "chat"
  | "inbox"
  | "bots"
  | "documents"
  | "skills"
  | "teams"
  | "tasks"
  | "cowork";

export const MENU_WORDS: Record<MenuKey, Word> = {
  chat: "menu.chat",
  inbox: "menu.inbox",
  bots: "menu.mybots",
  documents: "menu.documents",
  skills: "menu.skills",
  teams: "menu.teams",
  tasks: "menu.tasks",
  cowork: "menu.cowork",
};

// The icon set of mockup 14's icon board: Lucide, one stroke. The
// robot marks the person's own bots and nothing else.
export const MENU_ICONS: Record<MenuKey, LucideIcon> = {
  chat: MessageCircleIcon,
  inbox: InboxIcon,
  bots: BotIcon,
  documents: FileIcon,
  skills: BookOpenIcon,
  teams: UsersIcon,
  tasks: SquareCheckIcon,
  cowork: NotebookTextIcon,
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
  // `quiet` shows them on approach alone, and where nothing approaches
  // a long press opens the menu.
  action?: { content: React.ReactNode; buttons: 1 | 2; quiet?: boolean };
  // Drawn without showing, while where it leads is still being read.
  held?: boolean;
}

export interface MenuOrg extends MenuPlace {
  id: string;
  name: string;
}

const FOOT_ROW =
  "relative flex h-8 w-full items-center gap-2 rounded-md px-3 text-left text-sm transition-colors outline-none hover:bg-sidebar-accent focus-visible:ring-2 focus-visible:ring-sidebar-ring aria-[current]:bg-sidebar-accent aria-[current]:font-semibold aria-[current]:text-sidebar-accent-foreground data-[state=open]:bg-sidebar-accent max-md:h-11";

// The settings' mark: a hub and eight spokes apart from it.
const SettingsMark = createLucideIcon("settings-mark", [
  ["circle", { cx: "12", cy: "12", r: "3", key: "hub" }],
  [
    "path",
    {
      d: "M12 3v3M12 18v3M3 12h3M18 12h3M5.6 5.6l2.1 2.1M16.3 16.3l2.1 2.1M5.6 18.4l2.1-2.1M16.3 7.7l2.1-2.1",
      key: "spokes",
    },
  ],
]);

// The row that opens the settings, above the person's name. An app
// makes it what opens them: a button, or the trigger of its own menu.
export function SettingsRow({
  label,
  attention,
  className,
  ...props
}: ComponentPropsWithRef<"button"> & {
  // The app's word for them, so the row is drawn by its own menu too.
  label: string;
  // What the mark says where the settings ask for the person.
  attention?: string;
}) {
  return (
    <button
      type="button"
      data-row="settings"
      {...props}
      className={cn(FOOT_ROW, className)}
    >
      <SettingsMark
        aria-hidden
        className="size-4 shrink-0 text-muted-foreground"
      />
      <span className="flex-1 truncate">{label}</span>
      {attention && <UnreadDot label={attention} />}
    </button>
  );
}

// The console's mark: a window with its sidebar lines.
const ConsoleMark = createLucideIcon("console-mark", [
  ["rect", { width: "18", height: "16", x: "3", y: "4", rx: "2.5", key: "w" }],
  ["path", { d: "M3 9.5h18M7.5 13.5h4M7.5 16.5h7", key: "lines" }],
]);

// The row above the settings that opens the organization's console,
// which lives in the browser: the arrow says it leaves the app.
export function ConsoleRow({
  label,
  className,
  ...props
}: ComponentPropsWithRef<"button"> & { label: string }) {
  return (
    <button
      type="button"
      data-row="console"
      {...props}
      className={cn(FOOT_ROW, className)}
    >
      <ConsoleMark
        aria-hidden
        className="size-4 shrink-0 text-muted-foreground"
      />
      <span className="truncate">{label}</span>
      <ArrowUpRightIcon
        aria-hidden
        className="size-3.5 shrink-0 text-muted-foreground"
      />
    </button>
  );
}

// What takes the menu's place once a screen with a menu of its own is
// entered, as Cowork and the settings (ADR-0423).
export interface MenuInside {
  title: string;
  // Back to the menu and the screen it was entered from.
  back: MenuPlace;
  // What stands at the end of the title's line, as a new page.
  action?: React.ReactNode;
  // Looking through what the menu holds.
  find?: { label: string; run: () => void };
  content: React.ReactNode;
}

// The column (ADR-0398, ADR-0423): the organization and the way to
// another at the top, the search, the person's own menu above the
// organization's, and the settings and the account at the bottom. The
// menu shown folds its screen's list out under its row; folded, its row
// keeps a faint mark, so where the person is stays in sight. A screen
// entered puts its own menu where the two groups stood.
export function SpaceMenu({
  org,
  orgs,
  listOpened,
  join,
  search,
  mine,
  organization,
  organizationHeld = false,
  after,
  inside,
  account,
  settings,
  plain = false,
}: {
  // One group with no names over it, the search a row above it: `mine`
  // holds every row and `organization` none.
  plain?: boolean;
  // The organization chosen; absent in none.
  org?: { id: string; name: string };
  orgs: readonly MenuOrg[];
  // Told each time the list of organizations opens, for the app to read
  // it again.
  listOpened?: () => void;
  // The way into another organization.
  join: MenuPlace;
  search: () => void;
  mine: readonly MenuRow[];
  // The chosen organization's rows: the ones the app has.
  organization: readonly MenuRow[];
  organizationHeld?: boolean;
  // What the app shows under the menu, inside the same scroll.
  after?: React.ReactNode;
  inside?: MenuInside;
  account: React.ReactNode;
  // A SettingsRow, with a ConsoleRow above it where one is offered;
  // absent inside the settings.
  settings?: React.ReactNode;
}) {
  const { t } = useEnv();

  const badge = (one: { id: string; name: string }, size: string) => (
    <span
      aria-hidden
      className={cn(
        "flex aspect-square shrink-0 items-center justify-center rounded-md px-1 text-xs leading-none font-normal",
        size,
        orgColor(one.id),
      )}
    >
      {orgInitial(one.name)}
    </span>
  );
  const group = (label: string, rows: readonly MenuRow[]) => (
    <MenuGroup label={label}>
      {rows.map((row) => (
        <Row key={row.key} row={row} />
      ))}
    </MenuGroup>
  );

  // Entering a screen's own menu by a row of this one puts the focus on
  // the way back; entering it some other way leaves the focus. Coming
  // out puts it on the row it was entered by, or, entered some other
  // way, on the row of the screen come back to.
  const root = useRef<HTMLDivElement>(null);
  const by = useRef<string>(undefined);
  // A row or a row's menu was pressed, and nothing outside the column
  // has been since.
  const asked = useRef(false);
  useEffect(() => {
    const away = (event: Event) => {
      if (!root.current?.contains(event.target as Node)) asked.current = false;
    };
    const events = ["pointerdown", "keydown"];
    for (const event of events) document.addEventListener(event, away, true);
    return () => {
      for (const event of events)
        document.removeEventListener(event, away, true);
    };
  }, []);
  const entered = !!inside;
  const was = useRef(entered);
  useEffect(() => {
    if (was.current === entered) return;
    was.current = entered;
    const find = (to: string) => root.current?.querySelector<HTMLElement>(to);
    if (entered) {
      if (asked.current) find("[data-back]")?.focus();
      asked.current = false;
      return;
    }
    const row = by.current;
    by.current = undefined;
    const at = document.activeElement;
    // Only where the menu had the focus, or lost it with its rows.
    if (at && at !== document.body && !root.current?.contains(at)) return;
    const left = row && find(`[data-row="${row}"]`);
    (left || find("[data-row][aria-current]"))?.focus();
  }, [entered]);

  // The groups come back scrolled as they were left. A list an app
  // fills in after them is waited for.
  const scrolled = useRef(0);
  const restoring = useRef(false);
  const restore = useCallback((list: HTMLElement | null) => {
    if (!list) return;
    const to = scrolled.current;
    list.scrollTop = to;
    if (list.scrollTop >= to) return;
    restoring.current = true;
    // A list arrives in the tree, or grows as it unfolds.
    const grown = ["animationend", "transitionend"];
    // The person scrolling for themselves ends the wait.
    const taken = ["wheel", "pointerdown", "keydown"];
    const again = () => {
      list.scrollTop = to;
      if (list.scrollTop >= to) done();
    };
    const watch = new MutationObserver(again);
    const done = () => {
      restoring.current = false;
      watch.disconnect();
      for (const event of grown) list.removeEventListener(event, again);
      for (const event of taken) list.removeEventListener(event, done);
    };
    watch.observe(list, { childList: true, subtree: true });
    for (const event of grown) list.addEventListener(event, again);
    for (const event of taken) list.addEventListener(event, done);
    return done;
  }, []);

  return (
    <div
      ref={root}
      className="flex min-h-0 flex-1 flex-col"
      onClickCapture={(event) => {
        const target = event.target as Element;
        // A row's menu is drawn outside the column, and its items are
        // the column's still.
        if (!inside && !event.currentTarget.contains(target))
          asked.current = true;
        const row = target.closest?.("[data-row]");
        const key = row?.getAttribute("data-row");
        if (!inside && key) {
          by.current = key;
          asked.current = true;
        }
      }}
    >
      <div className="px-2 pt-2">
        {org ? (
          <DropdownMenu
            onOpenChange={(out) => {
              if (out) listOpened?.();
            }}
          >
            <DropdownMenuTrigger
              aria-label={t("shell.switchOrg", { name: org.name })}
              className="flex h-10 w-full min-w-0 items-center gap-2 rounded-lg px-2 transition-colors outline-none hover:bg-sidebar-accent focus-visible:ring-2 focus-visible:ring-sidebar-ring data-[state=open]:bg-sidebar-accent"
            >
              {badge(org, "min-w-6.5")}
              <span className="min-w-0 truncate text-left text-name font-semibold text-foreground">
                {org.name}
              </span>
              <ChevronsUpDownIcon
                aria-hidden
                className="size-3.5 shrink-0 text-muted-foreground"
              />
            </DropdownMenuTrigger>
            <DropdownMenuContent
              align="start"
              collisionPadding={8}
              className="w-(--radix-dropdown-menu-trigger-width) p-1.5 max-md:mt-1"
            >
              {orgs.map((one) => (
                <DropdownMenuItem
                  key={one.id}
                  asChild
                  className="h-9 w-full gap-2 px-2 aria-[current]:bg-accent max-md:h-11"
                >
                  <Place
                    to={one}
                    aria-current={one.id === org.id ? "true" : undefined}
                    data-org={one.id}
                  >
                    {badge(one, "min-w-6")}
                    <span className="min-w-0 flex-1 truncate text-left">
                      {one.name}
                    </span>
                    {one.id === org.id && (
                      <CheckIcon aria-hidden className="size-4" />
                    )}
                  </Place>
                </DropdownMenuItem>
              ))}
              <DropdownMenuSeparator />
              <DropdownMenuItem
                asChild
                className="h-9 w-full gap-2 px-2 max-md:h-11"
              >
                <Place to={join}>
                  <span className="flex size-6 shrink-0 items-center justify-center">
                    <PlusIcon aria-hidden className="size-4" />
                  </span>
                  <span className="truncate">{t("shell.newOrg")}</span>
                </Place>
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        ) : (
          <Place
            to={join}
            className="flex h-10 w-full min-w-0 items-center gap-2 rounded-lg px-2 text-sm text-muted-foreground transition-colors outline-none hover:bg-sidebar-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-sidebar-ring max-md:h-11"
          >
            <PlusIcon aria-hidden className="size-4 shrink-0" />
            <span className="truncate">{t("shell.joinOrg")}</span>
          </Place>
        )}
      </div>
      {inside && (
        <div className="flex h-11 shrink-0 items-center gap-0.5 px-2 pt-2">
          <Place
            to={inside.back}
            data-back
            aria-label={t("shell.back")}
            title={t("shell.back")}
            className="relative flex size-8 shrink-0 items-center justify-center rounded-md text-muted-foreground transition-colors outline-none hover:bg-sidebar-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-sidebar-ring max-md:after:absolute max-md:after:-inset-1.5"
          >
            <ArrowLeftIcon aria-hidden className="size-4.25" />
          </Place>
          <h2 className="min-w-0 flex-1 truncate text-name font-semibold text-sidebar-accent-foreground">
            {inside.title}
          </h2>
          {inside.action}
        </div>
      )}
      {plain && !inside && (
        <div className="px-2 pt-2">
          <button type="button" onClick={search} className={FOOT_ROW}>
            <SearchIcon
              aria-hidden
              className="size-4 shrink-0 text-muted-foreground"
            />
            <span className="flex-1 truncate">{t("shell.search")}</span>
          </button>
        </div>
      )}
      {(inside ? inside.find : !plain) && (
        <div className="px-2 pt-2">
          <button
            type="button"
            onClick={inside?.find ? inside.find.run : search}
            className="flex h-8 w-full items-center gap-2 rounded-md border border-sidebar-border px-3 text-sm text-muted-foreground transition-colors outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-sidebar-ring max-md:h-10"
          >
            <SearchIcon aria-hidden className="size-4 shrink-0" />
            <span className="flex-1 truncate text-left">
              {inside?.find ? inside.find.label : t("shell.search")}
            </span>
          </button>
        </div>
      )}
      <nav
        // Each menu has a scroll of its own.
        key={inside?.title ?? ""}
        ref={inside ? undefined : restore}
        onScroll={
          inside
            ? undefined
            : (event) => {
                // A list still short holds the place lower than it was.
                if (!restoring.current)
                  scrolled.current = event.currentTarget.scrollTop;
              }
        }
        aria-label={inside ? inside.title : t("shell.menu")}
        className="min-h-0 flex-1 overflow-y-auto px-2 pt-3 pb-2"
      >
        {inside ? (
          inside.content
        ) : plain ? (
          <>
            <ul aria-label={t("shell.menu")} className="flex flex-col gap-0.5">
              {mine.map((row) => (
                <Row key={row.key} row={row} />
              ))}
            </ul>
            {after}
          </>
        ) : (
          <>
            {group(t("shell.mine"), mine)}
            {organization.length > 0 && (
              <div className={organizationHeld ? "invisible" : undefined}>
                <div aria-hidden className="mx-2 my-2 border-t" />
                {group(t("shell.organization"), organization)}
              </div>
            )}
            {after}
          </>
        )}
      </nav>
      {settings && <div className="px-2 pb-px">{settings}</div>}
      <div className="border-t border-sidebar-border px-2 pt-1.5 pb-2 max-md:py-0.5">
        {account}
      </div>
    </div>
  );
}

// Up and Down walk the rows, Right folds the menu shown out or opens
// another, Left folds it back.
function walk(row: MenuRow, event: React.KeyboardEvent<HTMLElement>) {
  if (walkRows(event)) return;
  if (event.key === "ArrowRight" && row.nests) {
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
  const hold = useLongPress();
  const press = action?.quiet ? hold : { onContextMenu: openMore };
  const here = !!(row.here ?? row.current);
  // The open list of chats marks the chat chosen, so its row's own mark
  // gives way to that one, and what folds it shows on approach where
  // there is a pointer to approach with. What starts a chat stays.
  const quiet = out && row.key === "chat";
  // The chats keep no arrow: what starts one stands at their row's end,
  // and pressing the row or Left and Right fold the list.
  const arrow = !!row.nests && row.key !== "chat";
  // The arrow lies over the row's end. A folded row with nothing beside
  // it gives it no room, so its count and unread mark, which give way to
  // the arrow, end where every other row's do. Where nothing can hover
  // the arrow is always shown, and every row gives it room.
  const room = arrow && (out || !!action);
  const giveWay =
    arrow && !room
      ? "group-focus-within/row:opacity-0 group-hover/row:opacity-0 touch:opacity-100!"
      : undefined;
  return (
    <li className={cn("group/row", row.held && "invisible")}>
      <div className="relative" {...press}>
        <Place
          to={row}
          data-row={row.key}
          onKeyDown={(event) => walk(row, event)}
          aria-current={row.current ? "page" : undefined}
          aria-expanded={list?.fold ? out : undefined}
          className={cn(
            "relative flex h-8 w-full items-center gap-2 rounded-md px-3 text-left text-sm transition-colors duration-150 outline-none hover:bg-sidebar-accent focus-visible:ring-2 focus-visible:ring-sidebar-ring active:scale-[0.99] has-data-[pending=true]:bg-sidebar-accent max-md:h-11",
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
                action.buttons === 2
                  ? "w-13 max-md:w-23 md:touch:w-16"
                  : "w-6 max-md:w-11"
              }
            />
          )}
          <span
            aria-hidden
            data-room
            className={cn("size-4 shrink-0", !room && "hidden touch:block")}
          />
          {arrow && (
            <ChevronRightIcon
              aria-hidden
              className={cn(
                "absolute right-2.5 size-4 text-muted-foreground opacity-0 transition-[opacity,rotate] duration-200 ease-out group-focus-within/row:opacity-100 group-hover/row:opacity-100 touch:opacity-100 motion-reduce:transition-none",
                out && "rotate-90 opacity-100",
              )}
            />
          )}
        </Place>
        {action && (
          <div
            className={cn(
              // Two 24px buttons are pressed 40px wide under a finger,
              // so they stand that much further apart.
              "absolute top-1/2 flex -translate-y-1/2 items-center gap-1 md:touch:gap-4",
              arrow ? "right-7" : "right-1",
              // Under a finger it opens by holding the row instead.
              action.quiet &&
                "opacity-0 group-focus-within/row:opacity-100 group-hover/row:opacity-100 has-data-[state=open]:opacity-100 touch:pointer-events-none touch:opacity-0!",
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
