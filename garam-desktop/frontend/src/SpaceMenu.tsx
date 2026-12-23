import {
  MENU_CORNER,
  type MenuKey,
  type MenuRow,
  SpaceMenu as Menu,
} from "@garam/design/menu/space-menu";
import { MenuProvider } from "@garam/design/menu/env";
import { cn } from "@garam/design/lib/utils";
import { SettingsIcon } from "lucide-react";
import { useContext, useMemo } from "react";

import { useT } from "./i18n";
import { SlotTarget } from "./ListColumn";
import type { Org } from "./OrgBadge";
import { NESTS, UPPER } from "./shellMenu";
import { useAccounts } from "./accounts";

// The keys that open the search.
const COMMANDS = "Ctrl+K";

// The desktop's column: the shared menu with this app's words and the
// lists its screens fold out under their rows.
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
  const env = useMemo(() => ({ t }), [t]);

  const row = (item: MenuKey): MenuRow => {
    const shown = item === current;
    // Manage keeps a list only for whoever administers the organization.
    const nests = NESTS.has(item) && (item !== "admin" || administers);
    const count = item === "admin" ? waiting : item === "inbox" ? yours : 0;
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
                  className={cn(
                    "pt-0.5 pb-1 empty:p-0",
                    item !== "chat" && "pl-4",
                  )}
                />
              ),
            }
          : undefined,
      count: count
        ? {
            text:
              item === "inbox" && yoursPartial ? `${count}+` : String(count),
            label: t(
              item === "admin" ? "store.waitingCount" : "inbox.yoursCount",
              { count },
            ),
          }
        : undefined,
      unread:
        item === "chat" && unread > 0
          ? t("chat.unread", { count: unread })
          : undefined,
      action:
        shown && action
          ? {
              content: action,
              // Cowork and the person's documents offer a new page and more.
              buttons: item === "cowork" || item === "documents" ? 2 : 1,
            }
          : undefined,
      onSelect: () => (shown && nests ? fold(!open) : pick(item)),
    };
  };

  return (
    <MenuProvider env={env}>
      <Menu
        org={org}
        orgs={orgs.map((one) => ({ ...one, onSelect: () => choose(one.id) }))}
        home={{ onSelect: home, current: homeCurrent }}
        join={{ onSelect: join }}
        search={search}
        shortcut={COMMANDS.replace("+", " ")}
        mine={items.filter((item) => UPPER.includes(item)).map(row)}
        organization={
          org ? items.filter((item) => !UPPER.includes(item)).map(row) : []
        }
        account={account}
        store={store && { onSelect: store, current: storeCurrent }}
        settings={
          <button
            type="button"
            aria-label={t(
              signInNeeded ? "aiAccounts.settingsNeeded" : "shell.settings",
            )}
            title={t(
              signInNeeded ? "aiAccounts.settingsNeeded" : "shell.settings",
            )}
            aria-current={settingsCurrent || undefined}
            onClick={settings}
            className={cn("relative", MENU_CORNER)}
          >
            <SettingsIcon aria-hidden className="size-4" />
            {signInNeeded && (
              <span
                aria-hidden
                className="absolute top-1 right-1 size-1.75 rounded-full bg-brand"
              />
            )}
          </button>
        }
      />
    </MenuProvider>
  );
}
