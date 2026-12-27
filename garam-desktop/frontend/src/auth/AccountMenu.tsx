import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import { LogInIcon } from "lucide-react";

import type { Person } from "../core/account";
import { useT } from "../i18n";

// The column's foot: the account's menu, or the way to sign in.
export function AccountMenu({
  signedIn,
  person,
  signIn,
  signOut,
  store,
}: {
  signedIn: boolean;
  // Absent until the core answers, or where it could not read it.
  person?: Person;
  signIn: () => void;
  signOut: () => void;
  // Opens the Store, which an account orders from.
  store: () => void;
}) {
  const t = useT();
  if (!signedIn) {
    return (
      <button
        type="button"
        onClick={signIn}
        className="flex h-9 w-full items-center gap-2 rounded-md px-2 text-sm font-medium transition-colors hover:bg-sidebar-accent"
      >
        <LogInIcon aria-hidden className="size-4 text-muted-foreground" />
        {t("account.signIn")}
      </button>
    );
  }
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        aria-label={t("account.account")}
        className="flex min-h-9 w-full min-w-0 items-center gap-2 rounded-md px-2 text-left transition-colors hover:bg-sidebar-accent"
      >
        <span
          aria-hidden
          className="flex aspect-square min-w-6 shrink-0 items-center justify-center rounded-full border bg-background px-1 text-caption leading-none font-normal uppercase"
        >
          {[...(person?.name ?? "")][0]}
        </span>
        <span aria-hidden className="min-w-0 flex-1 truncate text-sm">
          {person?.name}
        </span>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" side="top" className="w-56">
        {person && (
          <>
            <DropdownMenuLabel className="max-w-64">
              <span className="block truncate">{person.name}</span>
              <span className="block truncate text-xs font-normal text-muted-foreground">
                {person.orgs?.map((org) => org.name).join(", ") ||
                  t("account.noOrganization")}
              </span>
            </DropdownMenuLabel>
            <DropdownMenuSeparator />
          </>
        )}
        <DropdownMenuItem onSelect={store}>{t("menu.store")}</DropdownMenuItem>
        <DropdownMenuItem onSelect={signOut}>
          {t("account.signOut")}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
