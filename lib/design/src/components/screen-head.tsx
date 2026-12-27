import { PlusIcon } from "lucide-react";
import type { ComponentProps, ReactNode } from "react";

import { cn } from "../lib/class-names";
import { Button } from "../ui/button";

// The row a screen opens with: its name, how many it lists, and what it
// offers. Below 768 pixels it is the screen's one bar, so an app that
// draws a bar of its own there gives its menu button as `lead` and its
// bar gives way (`data-own-bar`). The holder pads nothing above the bar
// there, and 16 pixels at each side.
export function ScreenHead({
  title,
  count,
  lead,
  children,
}: {
  title: ReactNode;
  count?: number;
  lead?: ReactNode;
  children?: ReactNode;
}) {
  return (
    <header
      data-own-bar={lead ? "" : undefined}
      className="flex shrink-0 flex-wrap items-center gap-3 max-md:-mx-4 max-md:gap-x-1.5 max-md:gap-y-0 md:min-h-11"
    >
      {lead && <span className="flex md:hidden max-md:pl-3">{lead}</span>}
      <h1
        className={cn(
          "screen-title flex min-w-0 flex-1 items-baseline gap-3 max-md:gap-2 max-md:py-3 max-md:text-base max-md:leading-6 max-md:font-semibold",
          !lead && "max-md:pl-4",
        )}
      >
        <span className="truncate">{title}</span>
        {count !== undefined && (
          <span className="text-sm font-normal text-muted-foreground tabular-nums">
            {count}
          </span>
        )}
      </h1>
      {children}
      {/* The bar's edge: what follows it takes a row of its own. */}
      <span
        aria-hidden
        className="order-1 -mt-px basis-full border-b md:hidden"
      />
    </header>
  );
}

// The screen's own action at the end of its row: a button with its
// words, and in the bar of a narrow screen a plus alone.
export function ScreenAction({
  className,
  children,
  ...props
}: ComponentProps<typeof Button>) {
  return (
    <Button
      variant="outline"
      size="lg"
      className={cn(
        "px-3 max-md:mr-1.5 max-md:size-11 max-md:border-0 max-md:bg-transparent max-md:px-0 max-md:text-muted-foreground",
        className,
      )}
      {...props}
    >
      <PlusIcon aria-hidden className="size-5 md:hidden" />
      <span className="max-md:sr-only">{children}</span>
    </Button>
  );
}
