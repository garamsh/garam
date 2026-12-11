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

// The sidebar's last row: the account's menu, or the way to sign in.
export function AccountMenu({
  signedIn,
  person,
  compact,
  signIn,
  signOut,
}: {
  signedIn: boolean;
  // Absent until the core answers, or where it could not read it.
  person?: Person;
  // The rail shows the icon alone.
  compact: boolean;
  signIn: () => void;
  signOut: () => void;
}) {
  if (!signedIn) {
    return (
      <Button
        variant="outline"
        size={compact ? "icon" : "sm"}
        aria-label={compact ? "Sign in" : undefined}
        onClick={signIn}
      >
        {compact ? <LogInIcon aria-hidden /> : "Sign in"}
      </Button>
    );
  }
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        aria-label="Account"
        className="flex h-row min-w-0 items-center gap-2 rounded-md px-2 text-sm hover:bg-sidebar-accent"
      >
        <span className="flex size-6 shrink-0 items-center justify-center rounded-full border bg-muted text-muted-foreground">
          <UserIcon aria-hidden className="size-3.5" />
        </span>
        {!compact && <span className="truncate">{person?.name}</span>}
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" side="top" className="w-56">
        {person && (
          <>
            <DropdownMenuLabel className="max-w-64">
              <span className="block truncate">{person.name}</span>
              <span className="block truncate text-xs font-normal text-muted-foreground">
                {person.orgs?.map((org) => org.name).join(", ") ||
                  "No organization"}
              </span>
            </DropdownMenuLabel>
            <DropdownMenuSeparator />
          </>
        )}
        <DropdownMenuItem onSelect={signOut}>Sign out</DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
