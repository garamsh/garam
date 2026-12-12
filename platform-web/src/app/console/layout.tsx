import { Suspense } from "react";

import { Skeleton } from "@garam/design/ui/skeleton";
import { TooltipProvider } from "@garam/design/ui/tooltip";

import { CommandPalette } from "./_components/command-palette";
import { ConsoleBreadcrumb } from "./_components/console-breadcrumb";
import { ConsoleCommand } from "./_components/console-command";
import { ConsoleShell } from "./_components/console-shell";
import { ItemCrumbProvider } from "./_components/item-crumb";
import { ShellRailFallback } from "./_components/shell-rail";

/**
 * The authenticated shell (ADR-0011): the 64px rail and the list
 * column of mockup 8, the command palette on its shortcut, and the
 * page under its breadcrumb. There is no top bar. Every read it needs sits behind
 * `<Suspense>` — the uncached `/me` and `/orgs` reads — because
 * awaiting one at this level would block the whole segment and no
 * route's `loading.tsx` could stream (stack-nextjs.md §App Router file
 * conventions).
 */
export default function ConsoleLayout({
  children,
}: Readonly<{ children: React.ReactNode }>) {
  return (
    <TooltipProvider delayDuration={300}>
      <div className="flex min-h-svh">
        <Suspense fallback={<ShellRailFallback />}>
          <ConsoleShell />
        </Suspense>
        <ItemCrumbProvider>
          <div className="flex min-w-0 flex-1 flex-col">
            <Suspense fallback={<CommandPalette orgs={[]} />}>
              <ConsoleCommand />
            </Suspense>
            <div className="mx-auto flex w-full max-w-content flex-1 flex-col gap-6 px-4 py-6 md:px-8 md:py-8">
              <Suspense fallback={<Skeleton className="h-4 w-40" />}>
                <ConsoleBreadcrumb />
              </Suspense>
              {children}
            </div>
          </div>
        </ItemCrumbProvider>
      </div>
    </TooltipProvider>
  );
}
