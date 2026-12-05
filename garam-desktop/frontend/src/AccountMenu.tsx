import { Button } from "@garam/design/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@garam/design/ui/dropdown-menu";
import { UserIcon } from "lucide-react";

// The top bar's end: the account's menu, or the way to sign in. The
// core names no person, so the avatar carries no initial.
export function AccountMenu({
  signedIn,
  signIn,
  signOut,
}: {
  signedIn: boolean;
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
        className="flex size-7 items-center justify-center rounded-full bg-primary text-primary-foreground"
      >
        <UserIcon aria-hidden className="size-4" />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuItem onSelect={signOut}>Sign out</DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
