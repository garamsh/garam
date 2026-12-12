import { ChevronLeftIcon } from "lucide-react";
import { createContext, useContext } from "react";
import { createPortal } from "react-dom";

// The element a screen's own list goes into, set by the column while a
// menu's list is shown.
export const ListSlot = createContext<HTMLElement | null>(null);

// Where a screen puts its list: into the column beside the rail while
// the column shows it, and where it stands otherwise.
export function InColumn({ children }: { children: React.ReactNode }) {
  const slot = useContext(ListSlot);
  return slot ? createPortal(children, slot) : children;
}

// The column's top row while a menu's list is shown: back to the
// menu, the menu's name, and its action. Its height is the tab bar's,
// so the underline runs on.
export function ColumnHeader({
  title,
  back,
  backLabel,
  action,
}: {
  title: string;
  back: () => void;
  backLabel: string;
  action?: React.ReactNode;
}) {
  return (
    <div className="flex h-topbar shrink-0 items-center gap-1 border-b border-sidebar-border px-2">
      <button
        type="button"
        onClick={back}
        aria-label={backLabel}
        className="flex size-8 items-center justify-center rounded-md text-muted-foreground hover:bg-sidebar-accent"
      >
        <ChevronLeftIcon aria-hidden className="size-4" />
      </button>
      <h2 className="min-w-0 flex-1 truncate text-sm font-semibold">{title}</h2>
      {action}
    </div>
  );
}
