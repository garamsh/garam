import { type HeldAbout, useHeldScroll } from "@garam/design/hooks/use-held";
import { cn } from "@garam/design/lib/class-names";
import { MenuColumn } from "@garam/design/menu/column";
import { MenuProvider } from "@garam/design/menu/env";
import { useMemo, useState } from "react";

import { useT } from "../i18n";
import { ListSlot, SlotTarget } from "./ListColumn";
import { ScreenBoundary } from "../components/ScreenBoundary";

// The app's frame (menu A): one column at the left, the space and its
// menu, a list folding out under the menu shown, and the screen.
export function Shell({
  column,
  nests,
  held,
  banner,
  wide,
  full,
  bleed,
  children,
}: {
  column: React.ReactNode;
  // The screen shown keeps a list, which goes under its menu's row.
  nests: boolean;
  // What the screen shown is, which its scroll is held by.
  held: HeldAbout;
  // What shows above every screen.
  banner?: React.ReactNode;
  // A screen with a list of its own beside it takes more room.
  wide?: boolean;
  // A form that takes the whole width.
  full?: boolean;
  // A screen that fills the room itself, as the chats do, with a
  // header and a composer of its own.
  bleed?: boolean;
  children: React.ReactNode;
}) {
  // The element a screen's list goes into, once the menu has it.
  const [slot, setSlot] = useState<HTMLElement | null>(null);
  const scroll = useHeldScroll(held);
  const t = useT();
  const env = useMemo(() => ({ t }), [t]);
  return (
    // The window never scrolls as a whole: what is placed out of the
    // flow is held by the screen that scrolls it, and clipped here.
    <div className="flex h-screen overflow-clip">
      <MenuProvider env={env}>
        <MenuColumn>
          <SlotTarget.Provider value={setSlot}>{column}</SlotTarget.Provider>
        </MenuColumn>
      </MenuProvider>
      <div className="flex min-w-0 flex-1 flex-col">
        {banner}
        <main
          ref={bleed ? undefined : scroll}
          className={cn(
            "relative flex min-h-0 flex-1 flex-col",
            !bleed && "overflow-y-auto px-10 pt-8 pb-10",
          )}
        >
          {/* A screen changes on the next frame, with no fade (the UI
              review's choice S8·2, ADR-0364). */}
          <div
            className={cn(
              "flex flex-col",
              bleed
                ? "min-h-0 flex-1"
                : cn(
                    "mx-auto w-full gap-4",
                    !full && (wide ? "max-w-4xl" : "max-w-2xl"),
                  ),
            )}
          >
            <ListSlot.Provider value={nests ? slot : null}>
              <ScreenBoundary screen={held.screen} of={held.org}>
                {children}
              </ScreenBoundary>
            </ListSlot.Provider>
          </div>
        </main>
      </div>
    </div>
  );
}
