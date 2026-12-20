import { createContext, useContext } from "react";
import { createPortal } from "react-dom";

// The element a screen's own list goes into: the fold under its
// menu's row, while the screen shown is of a menu that keeps one.
export const ListSlot = createContext<HTMLElement | null>(null);

// How the fold under the menu's row hands the column its element.
export const SlotTarget = createContext<(slot: HTMLElement | null) => void>(
  () => {},
);

// Where a screen puts its list: into the fold under its menu's row,
// and where it stands otherwise, in a pane of its own where pane names
// one.
export function InColumn({
  pane,
  children,
}: {
  pane?: string;
  children: React.ReactNode;
}) {
  const slot = useContext(ListSlot);
  if (slot) return createPortal(children, slot);
  return pane ? <div className={pane}>{children}</div> : children;
}
