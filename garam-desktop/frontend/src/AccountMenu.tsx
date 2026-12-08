import { Button } from "@garam/design/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import { UserIcon } from "lucide-react";

import type { Person } from "./account";

// The top bar's end: the account's menu, or the way to sign in.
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
  if (!signedIn) {
    return (
      <Button variant="outline" size="sm" onClick={signIn}>
        Sign in
      </Button>
    );
  }
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        aria-label="Account"
        className="flex size-7 items-center justify-center rounded-full border bg-muted text-muted-foreground"
      >
        <UserIcon aria-hidden className="size-4" />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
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
