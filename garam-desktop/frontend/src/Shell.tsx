import { cn } from "@garam/design/lib/utils";
import { useLayoutEffect, useRef, useState } from "react";

import { ListSlot, SlotTarget } from "./ListColumn";
import { SCREEN, SHOWN_TAB } from "./TabBar";

// The app's frame (menu A): one column at the left, the space and its
// menu, a list folding out under the menu shown, and the tab bar above
// the screen.
export function Shell({
  screen,
  column,
  nests,
  tabs,
  wide,
  bleed,
  children,
}: {
  // Names the screen shown; the screen fades in as it changes.
  screen: string;
  column: React.ReactNode;
  // The screen shown keeps a list, which goes under its menu's row.
  nests: boolean;
  tabs: React.ReactNode;
  // A screen with a list of its own beside it takes more room.
  wide?: boolean;
  // A screen that fills the room itself, as the chats do, with a
  // header and a composer of its own.
  bleed?: boolean;
  children: React.ReactNode;
}) {
  // The element a screen's list goes into, once the menu has it.
  const [slot, setSlot] = useState<HTMLElement | null>(null);
  // A screen comes in with a short fade rather than at once, and with
  // none where the person asks for less motion. It is played on the
  // panel and not by a key, so what a screen holds is not drawn anew.
  const panel = useRef<HTMLDivElement>(null);
  // biome-ignore lint/correctness/useExhaustiveDependencies: screen is what replays it
  useLayoutEffect(() => {
    if (window.matchMedia?.("(prefers-reduced-motion: reduce)").matches) {
      return;
    }
    panel.current?.animate?.([{ opacity: 0 }, { opacity: 1 }], {
      duration: 150,
      easing: "ease-out",
    });
  }, [screen]);
  return (
    // The window never scrolls as a whole: what is placed out of the
    // flow is held by the screen that scrolls it, and clipped here.
    <div className="flex h-screen overflow-clip">
      <div className="flex w-65 shrink-0 flex-col border-r border-sidebar-border bg-sidebar text-sidebar-foreground">
        <SlotTarget.Provider value={setSlot}>{column}</SlotTarget.Provider>
      </div>
      <div className="flex min-w-0 flex-1 flex-col">
        {tabs}
        <main
          className={cn(
            "relative flex min-h-0 flex-1 flex-col",
            !bleed && "overflow-y-auto px-10 pt-8 pb-10",
          )}
        >
          <div
            ref={panel}
            id={SCREEN}
            role="tabpanel"
            aria-labelledby={SHOWN_TAB}
            className={cn(
              "flex flex-col",
              bleed
                ? "min-h-0 flex-1"
                : cn("mx-auto w-full gap-4", wide ? "max-w-4xl" : "max-w-2xl"),
            )}
          >
            <ListSlot.Provider value={nests ? slot : null}>
              {children}
            </ListSlot.Provider>
          </div>
        </main>
      </div>
    </div>
  );
}
