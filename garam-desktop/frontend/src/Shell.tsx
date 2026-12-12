import { cn } from "@garam/design/lib/utils";
import { useState } from "react";

import { ListSlot } from "./ListColumn";
import { SCREEN, SHOWN_TAB } from "./TabBar";

// The app's frame: the rail at the far left, the list column beside it
// (the space's menu, or the list of the menu opened, under its top
// row), and the tab bar above the screen, with the chats floating over
// the corner.
export function Shell({
  rail,
  menu,
  header,
  tabs,
  dock,
  wide,
  full,
  children,
}: {
  rail: React.ReactNode;
  // The column's first view. Absent while a menu's list shows.
  menu?: React.ReactNode;
  // The top row of the list the column shows then.
  header?: React.ReactNode;
  tabs: React.ReactNode;
  dock?: React.ReactNode;
  // A screen with a list of its own beside it takes more room.
  wide?: boolean;
  // A screen that fills the room with panes of its own, as Bots does,
  // takes the whole of it and scrolls inside.
  full?: boolean;
  children: React.ReactNode;
}) {
  // The element a screen's list goes into, once the column has it.
  const [slot, setSlot] = useState<HTMLElement | null>(null);
  return (
    <div className="flex h-screen">
      {rail}
      <div className="flex w-65 shrink-0 flex-col border-r border-sidebar-border bg-sidebar text-sidebar-foreground">
        {menu ?? (
          <>
            {header}
            <div ref={setSlot} className="min-h-0 flex-1 overflow-y-auto p-2" />
          </>
        )}
      </div>
      <div className="flex min-w-0 flex-1 flex-col">
        {tabs}
        <main
          className={cn(
            "min-h-0 flex-1",
            full
              ? "flex flex-col overflow-hidden"
              : "overflow-y-auto px-4 py-6",
          )}
        >
          <div
            id={SCREEN}
            role="tabpanel"
            aria-labelledby={SHOWN_TAB}
            className={cn(
              "flex flex-col",
              full
                ? "min-h-0 flex-1"
                : cn("mx-auto gap-4", wide ? "max-w-4xl" : "max-w-2xl"),
            )}
          >
            <ListSlot.Provider value={menu ? null : slot}>
              {children}
            </ListSlot.Provider>
          </div>
        </main>
      </div>
      {dock}
    </div>
  );
}
