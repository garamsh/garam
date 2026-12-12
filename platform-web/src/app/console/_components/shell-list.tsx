"use client";

import { ChevronLeft, ChevronRight, Menu, Plus } from "lucide-react";
import { usePathname } from "next/navigation";
import { useState } from "react";

import { Button } from "@garam/design/ui/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetTitle,
  SheetTrigger,
} from "@garam/design/ui/sheet";
import { cn } from "@garam/design/lib/utils";
import { useTranslator } from "@/lib/messages/locale-context";

import { IntentLink } from "./intent-link";
import {
  isUnknownOrg,
  orgHref,
  parseConsolePath,
  type ConsoleOrg,
} from "./navigation";
import type { OrgRole } from "./org-role";
import { useOrgShell } from "./org-shell";
import {
  SHELL_MENU,
  entryOf,
  itemHref,
  mayAdminister,
  type ShellEntry,
} from "./shell-menu";

type Props = {
  orgs: readonly ConsoleOrg[] | null;
  /** Called when a link of the column is followed. */
  onNavigate?: () => void;
};

const ROW =
  "flex h-9 items-center gap-3 rounded-lg px-3 text-sm outline-none hover:bg-accent focus-visible:ring-3 focus-visible:ring-ring/50 aria-[current=page]:bg-accent aria-[current=page]:font-medium aria-[current=page]:text-primary";

/**
 * Whether the caller sees an entry: Admin to administrators, and any
 * entry unless the server denies every list it holds. A role that was
 * not read leaves Admin to the denials alone.
 */
function visible(
  entry: ShellEntry,
  role: OrgRole | null,
  hidden: ReadonlySet<string>,
): boolean {
  if (entry.adminOnly && role !== null && !mayAdminister(role)) return false;
  return entry.items.some((item) => !hidden.has(item.segment));
}

/**
 * The list column's content (mockup 8, decision 3): the organization's
 * menu on the first screen, and once an entry is opened that entry's
 * list under a "‹ name" row that returns to the menu. The row is as
 * tall as the page's top bar so the underline runs through both.
 */
function ColumnContent({ orgs, onNavigate }: Props) {
  const t = useTranslator();
  const location = parseConsolePath(usePathname());
  const shell = useOrgShell();
  if (location.kind !== "org" || isUnknownOrg(location, orgs)) return null;

  const hidden = new Set(shell?.hidden);
  const role = shell?.role ?? null;
  const entry = entryOf(location.section.segment);
  const name =
    orgs?.find((org) => org.slug === location.org)?.name ?? location.org;

  if (entry === undefined || !visible(entry, role, hidden)) {
    return (
      <>
        <div className="flex h-topbar shrink-0 items-center border-b px-4">
          <span className="truncate font-semibold">{name}</span>
        </div>
        <ul aria-label={t("shell.menu")} className="flex flex-col gap-1 p-3">
          {SHELL_MENU.filter((candidate) =>
            visible(candidate, role, hidden),
          ).map((candidate) => (
            <li key={candidate.id}>
              <IntentLink
                href={orgHref(location.org, candidate.home)}
                onClick={onNavigate}
                className={ROW}
              >
                <candidate.icon className="size-[1.125rem] text-muted-foreground" />
                <span className="flex-1">{t(candidate.label)}</span>
                <ChevronRight
                  aria-hidden
                  className="size-4 text-muted-foreground"
                />
              </IntentLink>
            </li>
          ))}
        </ul>
      </>
    );
  }

  return (
    <>
      <div className="flex h-topbar shrink-0 items-center gap-1 border-b pr-2 pl-2">
        <IntentLink
          href={orgHref(location.org, "")}
          onClick={onNavigate}
          aria-label={t("shell.back")}
          className="flex min-w-0 flex-1 items-center gap-1 rounded-lg px-1 py-1.5 outline-none focus-visible:ring-3 focus-visible:ring-ring/50"
        >
          <ChevronLeft aria-hidden className="size-4 text-muted-foreground" />
          <span className="truncate font-semibold">{t(entry.label)}</span>
        </IntentLink>
        {entry.action && !hidden.has(entry.action.segment) && (
          <Button asChild variant="ghost" size="icon">
            <IntentLink
              href={orgHref(location.org, entry.action.segment)}
              onClick={onNavigate}
              aria-label={t(entry.action.label)}
              title={t(entry.action.label)}
            >
              <Plus />
            </IntentLink>
          </Button>
        )}
      </div>
      <ul aria-label={t(entry.label)} className="flex flex-col gap-1 p-3">
        {entry.items
          .filter((item) => !hidden.has(item.segment))
          .map((item) => (
            <li key={item.segment}>
              <IntentLink
                href={itemHref(location.org, item)}
                onClick={onNavigate}
                aria-current={
                  location.section.segment === item.segment ? "page" : undefined
                }
                className={cn(ROW, "text-foreground")}
              >
                {t(item.label)}
              </IntentLink>
            </li>
          ))}
      </ul>
    </>
  );
}

/** The list column beside the rail; an organization's pages only. */
export function ShellList(props: Props) {
  const location = parseConsolePath(usePathname());
  if (location.kind !== "org" || isUnknownOrg(location, props.orgs)) {
    return null;
  }
  return (
    <aside className="sticky top-0 hidden h-svh w-64 shrink-0 flex-col overflow-y-auto border-r bg-sidebar md:flex">
      <ColumnContent {...props} />
    </aside>
  );
}

/** The same column in a sheet, for the widths that have no room beside the page. */
export function ShellListSheet(props: Props) {
  const [open, setOpen] = useState(false);
  const t = useTranslator();
  const location = parseConsolePath(usePathname());
  if (location.kind !== "org" || isUnknownOrg(location, props.orgs)) {
    return null;
  }
  return (
    <Sheet open={open} onOpenChange={setOpen}>
      <SheetTrigger asChild>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          className="md:hidden"
          aria-label={t("shell.menu")}
        >
          <Menu />
        </Button>
      </SheetTrigger>
      <SheetContent side="left" className="w-64 gap-0 p-0">
        <SheetTitle className="sr-only">{t("shell.menu")}</SheetTitle>
        <SheetDescription className="sr-only">
          {t("shell.menu")}
        </SheetDescription>
        <ColumnContent {...props} onNavigate={() => setOpen(false)} />
      </SheetContent>
    </Sheet>
  );
}
