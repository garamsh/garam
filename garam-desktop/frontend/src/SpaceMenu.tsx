import { cn } from "@garam/design/lib/utils";
import {
  BotIcon,
  BotMessageSquareIcon,
  ChevronRightIcon,
  FilesIcon,
  InboxIcon,
  LayoutGridIcon,
  PackageIcon,
  SettingsIcon,
  UsersIcon,
  type LucideIcon,
} from "lucide-react";

import { useT } from "./i18n";
import { MENU_WORDS, type MenuKey } from "./shellMenu";

// The icon set of mockup 14's icon board: Lucide, one stroke.
export const MENU_ICONS: Record<MenuKey, LucideIcon> = {
  chat: BotMessageSquareIcon,
  cowork: LayoutGridIcon,
  documents: FilesIcon,
  products: PackageIcon,
  bots: BotIcon,
  people: UsersIcon,
  inbox: InboxIcon,
  admin: SettingsIcon,
};

// The column's first view: the space's menu. Admin, where the person
// has it, stands apart at the bottom.
export function SpaceMenu({
  title,
  items,
  current,
  waiting,
  pick,
}: {
  title: string;
  items: MenuKey[];
  current?: MenuKey;
  // How many items wait in the Store, shown beside Products.
  waiting: number;
  pick: (item: MenuKey) => void;
}) {
  const t = useT();
  const main = items.filter((item) => item !== "admin");
  const admin = items.includes("admin");
  const row = (item: MenuKey) => {
    const Icon = MENU_ICONS[item];
    const count = item === "products" ? waiting : 0;
    return (
      <li key={item}>
        <button
          type="button"
          onClick={() => pick(item)}
          aria-current={item === current ? "page" : undefined}
          className={cn(
            "flex h-10 w-full items-center gap-2.5 rounded-md px-3 text-left text-sm hover:bg-sidebar-accent",
            item === current &&
              "bg-sidebar-accent font-semibold text-sidebar-accent-foreground",
          )}
        >
          <Icon aria-hidden className="size-4.5 shrink-0" />
          <span className="flex-1 truncate">{t(MENU_WORDS[item])}</span>
          {count ? (
            <span
              aria-label={t("store.waitingCount", { count })}
              className="flex h-5 min-w-5 items-center justify-center rounded-full bg-primary px-1.5 text-xs font-semibold text-primary-foreground"
            >
              {count}
            </span>
          ) : null}
          <ChevronRightIcon
            aria-hidden
            className="size-4 shrink-0 text-muted-foreground"
          />
        </button>
      </li>
    );
  };
  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="flex h-topbar shrink-0 items-center border-b border-sidebar-border px-4">
        <h2 className="truncate text-sm font-semibold">{title}</h2>
      </div>
      <ul
        aria-label={t("shell.menu", { name: title })}
        className="flex flex-col gap-1 p-2"
      >
        {main.map(row)}
      </ul>
      <div className="flex-1" />
      {admin && <ul className="p-2">{row("admin")}</ul>}
    </div>
  );
}
