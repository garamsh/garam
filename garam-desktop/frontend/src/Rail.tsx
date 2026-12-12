import { BrandMark } from "@garam/design/components/brand-mark";
import { cn } from "@garam/design/lib/utils";
import { PlusIcon, SettingsIcon, StoreIcon } from "lucide-react";

import { useT } from "./i18n";
import type { Org } from "./OrgBadge";
import { YOU } from "./shellMenu";

// The window's far left: the spaces (the person's own and each
// organization), joining another, the Store, Settings and the account.
export function Rail({
  youInitial,
  orgs,
  space,
  choose,
  join,
  openStore,
  storeCurrent,
  settings,
  settingsCurrent,
  account,
}: {
  // The first letter of the person's name, the badge of their own space.
  youInitial: string;
  orgs: Org[];
  // The space shown: YOU or an organization's id.
  space: string;
  choose: (space: string) => void;
  join: () => void;
  // Absent where there is no organization to have a Store.
  openStore?: () => void;
  // The Store is the screen shown.
  storeCurrent: boolean;
  settings: () => void;
  settingsCurrent: boolean;
  account: React.ReactNode;
}) {
  const t = useT();
  return (
    <nav
      aria-label={t("shell.rail")}
      className="flex w-16 shrink-0 flex-col items-center gap-1 border-r border-sidebar-border bg-sidebar py-3 text-sidebar-foreground"
    >
      <BrandMark linkComponent={Mark} className="mb-2 [&>span]:hidden" />
      <ul aria-label={t("shell.spaces")} className="flex flex-col gap-1">
        <li>
          <SpaceBadge
            label={t("shell.you")}
            current={space === YOU && !storeCurrent}
            className="rounded-full bg-muted text-foreground"
            choose={() => choose(YOU)}
          >
            {youInitial}
          </SpaceBadge>
        </li>
        {orgs.map((org) => (
          <li key={org.id}>
            <SpaceBadge
              label={org.name}
              current={space === org.id && !storeCurrent}
              className="rounded-lg bg-primary text-primary-foreground"
              choose={() => choose(org.id)}
            >
              {[...org.name][0]}
            </SpaceBadge>
          </li>
        ))}
      </ul>
      <RailButton
        label={t("shell.joinOrg")}
        onClick={join}
        className="border border-dashed border-sidebar-border"
      >
        <PlusIcon aria-hidden className="size-4" />
      </RailButton>
      {openStore && (
        <RailButton
          label={t("menu.store")}
          onClick={openStore}
          current={storeCurrent}
          className="mt-1"
        >
          <StoreIcon aria-hidden className="size-5 text-ok" />
        </RailButton>
      )}
      <div className="flex-1" />
      <RailButton
        label={t("shell.settings")}
        onClick={settings}
        current={settingsCurrent}
      >
        <SettingsIcon aria-hidden className="size-5" />
      </RailButton>
      {account}
    </nav>
  );
}

// The brand's mark where it links nowhere.
function Mark({
  className,
  children,
}: {
  href: string;
  className?: string;
  children: React.ReactNode;
}) {
  return <span className={className}>{children}</span>;
}

function RailButton({
  label,
  onClick,
  current,
  className,
  children,
}: {
  label: string;
  onClick: () => void;
  current?: boolean;
  className?: string;
  children: React.ReactNode;
}) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      aria-current={current || undefined}
      onClick={onClick}
      className={cn(
        "flex size-9 items-center justify-center rounded-lg text-sidebar-foreground hover:bg-sidebar-accent aria-[current]:bg-sidebar-accent",
        className,
      )}
    >
      {children}
    </button>
  );
}

function SpaceBadge({
  label,
  current,
  className,
  choose,
  children,
}: {
  label: string;
  current: boolean;
  // The badge's shape and colours.
  className: string;
  choose: () => void;
  children: React.ReactNode;
}) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      aria-current={current || undefined}
      onClick={choose}
      className="group relative flex h-10 w-16 items-center justify-center"
    >
      <span
        aria-hidden
        className="absolute top-1/2 left-0 h-2 w-1 -translate-y-1/2 rounded-r-full bg-transparent group-aria-[current]:h-8 group-aria-[current]:bg-sidebar-primary"
      />
      <span
        aria-hidden
        className={cn(
          "flex size-9 items-center justify-center rounded-lg text-sm font-bold uppercase group-aria-[current]:ring-2 group-aria-[current]:ring-sidebar-ring group-aria-[current]:ring-offset-2 group-aria-[current]:ring-offset-sidebar",
          className,
        )}
      >
        {children}
      </span>
    </button>
  );
}
