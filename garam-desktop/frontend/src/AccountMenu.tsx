import { Button } from "@garam/design/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import { LogInIcon, UserIcon } from "lucide-react";

import type { Person } from "./account";
import { useT } from "./i18n";

// The rail's last entry: the account's menu, or the way to sign in.
export function AccountMenu({
  signedIn,
  person,
  signIn,
  signOut,
}: {
  signedIn: boolean;
  // Absent until the core answers, or where it could not read it.
  person?: Person;
  signIn: () => void;
  signOut: () => void;
}) {
  const t = useT();
  if (!signedIn) {
    return (
      <Button
        variant="outline"
        size="icon"
        aria-label={t("account.signIn")}
        title={t("account.signIn")}
        onClick={signIn}
      >
        <LogInIcon aria-hidden />
      </Button>
    );
  }
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        aria-label={t("account.account")}
        className="flex size-9 items-center justify-center rounded-md hover:bg-sidebar-accent"
      >
        <span className="flex size-6 shrink-0 items-center justify-center rounded-full border bg-muted text-muted-foreground">
          <UserIcon aria-hidden className="size-3.5" />
        </span>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" side="right" className="w-56">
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
        <DropdownMenuItem onSelect={signOut}>
          {t("account.signOut")}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
