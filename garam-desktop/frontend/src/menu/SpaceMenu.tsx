import {
  ConsoleRow,
  type MenuInside,
  type MenuKey,
  type MenuRow,
  SettingsRow,
  SpaceMenu as Menu,
} from "@garam/design/menu/space-menu";
import { MenuProvider } from "@garam/design/menu/env";
import { cn } from "@garam/design/lib/class-names";
import { useContext, useMemo } from "react";

import { useT } from "../i18n";
import { SlotTarget } from "./ListColumn";
import type { Org } from "./OrgBadge";
import { NESTS, UPPER } from "./shellMenu";
import { useAccounts } from "../auth/accounts";

// The desktop's column: the shared menu with this app's words and the
// lists its screens fold out under their rows.
export function SpaceMenu({
  orgs,
  org,
  choose,
  listOpened,
  join,
  home,
  items,
  current,
  open,
  fold,
  pick,
  waiting,
  yours,
  yoursPartial = false,
  unread,
  action,
  newChat,
  search,
  account,
  settings,
  settingsCurrent,
  openConsole,
  entered,
  coworkMore,
  list,
}: {
  // The new frame: four rows with nothing folding under them, and the
  // list of the screen shown below them under its name.
  list?: { label?: string; action?: React.ReactNode };
  orgs: readonly Org[];
  // The organization chosen; absent in none.
  org?: Org;
  choose: (org: string) => void;
  // Told each time the list of organizations opens.
  listOpened?: () => void;
  join: () => void;
  // Opens the organization's home, from the organization chosen again.
  home: () => void;
  items: MenuKey[];
  current?: MenuKey;
  // Whether the list of the menu shown is folded out.
  open: boolean;
  fold: (open: boolean) => void;
  pick: (item: MenuKey) => void;
  // How many items wait in the organization's products, marked on
  // Settings, which holds them.
  waiting: number;
  // How many tasks wait for the person, shown beside Inbox.
  yours: number;
  // An organization's are missing, so the count is not the whole.
  yoursPartial?: boolean;
  // How many chat messages are unread, marked on Chat while its list is
  // not out.
  unread: number;
  // What the menu shown offers beside its row, as a new document.
  action?: React.ReactNode;
  // What starts a chat, beside the chats' row on every screen.
  newChat?: React.ReactNode;
  search: () => void;
  account: React.ReactNode;
  // Opens Settings, on the screen given where one asks for attention.
  settings: (section?: "products") => void;
  settingsCurrent: boolean;
  // Opens the organization's console in the browser; absent for who does
  // not administer it, or where that is not known.
  openConsole?: () => void;
  // A screen with a menu of its own, which puts its list in the menu's
  // place.
  entered?: Omit<MenuInside, "content">;
  // What Cowork's row offers without being entered.
  coworkMore?: React.ReactNode;
}) {
  const t = useT();
  const signInNeeded = useAccounts().waiting.size > 0;
  const setSlot = useContext(SlotTarget);
  const env = useMemo(() => ({ t }), [t]);

  const row = (item: MenuKey): MenuRow => {
    const shown = item === current;
    if (list)
      return {
        key: item,
        current: shown,
        count:
          item === "inbox" && yours
            ? {
                text: yoursPartial ? `${yours}+` : String(yours),
                label: t("inbox.yoursCount", { count: yours }),
              }
            : undefined,
        unread:
          item === "chat" && !shown && unread > 0
            ? t("chat.unread", { count: unread })
            : undefined,
        onSelect: () => pick(item),
      };
    const nests = NESTS.has(item);
    const count = item === "inbox" ? yours : 0;
    return {
      key: item,
      current: shown,
      nests,
      list:
        shown && nests
          ? {
              out: open,
              fold,
              // The chat rows span the column and indent themselves.
              content: (
                <div
                  ref={setSlot}
                  // A page tree meets the rows above and below it.
                  className={cn(
                    "empty:p-0",
                    item !== "cowork" && item !== "documents" && "pt-0.5 pb-1",
                    item !== "chat" && "pl-4",
                  )}
                />
              ),
            }
          : undefined,
      count: count
        ? {
            text: yoursPartial ? `${count}+` : String(count),
            label: t("inbox.yoursCount", { count }),
          }
        : undefined,
      unread:
        item === "chat" && unread > 0
          ? t("chat.unread", { count: unread })
          : undefined,
      action:
        item === "cowork" && coworkMore
          ? { content: coworkMore, buttons: 1, quiet: true }
          : item === "chat" && newChat
            ? { content: newChat, buttons: 1 }
            : shown && action
              ? {
                  content: action,
                  // The person's documents offer a new page and more.
                  buttons: item === "documents" ? 2 : 1,
                }
              : undefined,
      onSelect: () => (shown && nests ? fold(!open) : pick(item)),
    };
  };

  return (
    <MenuProvider env={env}>
      <Menu
        org={org}
        orgs={orgs.map((one) => ({
          ...one,
          onSelect: () => (one.id === org?.id ? home() : choose(one.id)),
        }))}
        listOpened={listOpened}
        join={{ onSelect: join }}
        search={search}
        plain={!!list}
        mine={items
          .filter((item) => !!list || !org || UPPER.includes(item))
          .map(row)}
        organization={
          org && !list
            ? items.filter((item) => !UPPER.includes(item)).map(row)
            : []
        }
        after={
          list && (
            <>
              {list.label && (
                <div className="mt-4 flex min-h-8 items-center justify-between gap-1 px-3">
                  <p className="truncate text-caption text-muted-foreground">
                    {list.label}
                  </p>
                  <div className="flex shrink-0 items-center gap-1">
                    {list.action}
                  </div>
                </div>
              )}
              <div ref={setSlot} />
            </>
          )
        }
        account={account}
        inside={
          entered && {
            ...entered,
            content: <div ref={setSlot} className="flex h-full flex-col" />,
          }
        }
        // Inside the settings the menu is theirs, and holds no way in.
        settings={
          settingsCurrent ? undefined : (
            <>
              {openConsole && !list && (
                <ConsoleRow label={t("shell.console")} onClick={openConsole} />
              )}
              <SettingsRow
                label={t("shell.settings")}
                attention={
                  signInNeeded
                    ? t("aiAccounts.settingsNeeded")
                    : waiting > 0
                      ? t("store.waitingCount", { count: waiting })
                      : undefined
                }
                onClick={() =>
                  settings(
                    !signInNeeded && waiting > 0 ? "products" : undefined,
                  )
                }
              />
            </>
          )
        }
      />
    </MenuProvider>
  );
}
