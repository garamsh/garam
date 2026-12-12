import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import { CheckIcon, ChevronDownIcon, MonitorIcon } from "lucide-react";

import { useT } from "./i18n";

// An organization as the sidebar names it.
export interface Org {
  id: string;
  name: string;
}

// An organization's mark, or this PC's where there is no organization.
export function OrgBadge({ org }: { org?: Org }) {
  return (
    <span
      aria-hidden
      className="flex size-6 shrink-0 items-center justify-center rounded-md bg-sidebar-primary text-xs font-semibold text-sidebar-primary-foreground uppercase"
    >
      {org ? [...org.name][0] : <MonitorIcon className="size-3.5" />}
    </span>
  );
}

// The sidebar's first row: the current organization, and the list to
// change it from.
export function OrgSwitcher({
  orgs,
  current,
  compact,
  choose,
  settings,
  join,
}: {
  orgs: Org[];
  current?: Org;
  // The rail shows the badge alone.
  compact: boolean;
  choose: (id: string) => void;
  settings: () => void;
  join: () => void;
}) {
  const t = useT();
  const name = current?.name ?? t("org.thisPcOnly");
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        aria-label={t("org.switcher", { name })}
        className="flex h-row min-w-0 items-center gap-2 rounded-md px-2 text-sm font-semibold hover:bg-sidebar-accent"
      >
        <OrgBadge org={current} />
        {!compact && (
          <>
            <span className="truncate">{name}</span>
            <ChevronDownIcon
              aria-hidden
              className="size-4 shrink-0 text-muted-foreground"
            />
          </>
        )}
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="w-60">
        {[...orgs, undefined].map((org) => (
          <DropdownMenuItem
            key={org?.id ?? ""}
            onSelect={() => choose(org?.id ?? "")}
            aria-current={org?.id === current?.id}
          >
            <OrgBadge org={org} />
            <span className="truncate">{org?.name ?? t("org.thisPcOnly")}</span>
            {org?.id === current?.id && (
              <CheckIcon aria-hidden className="ml-auto" />
            )}
          </DropdownMenuItem>
        ))}
        <DropdownMenuSeparator />
        {current && (
          <DropdownMenuItem onSelect={settings}>
            {t("org.settings")}
          </DropdownMenuItem>
        )}
        <DropdownMenuItem onSelect={join}>
          {t("org.join")}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
