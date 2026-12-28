import { type ReactNode, type RefObject, useRef } from "react";

import { Popover, PopoverAnchor, PopoverContent } from "../ui/popover";

/**
 * A small window beside a line of a page. Nothing behind it is dimmed,
 * a press elsewhere or Escape closes it, and the focus goes back to
 * where it was.
 */
export function Beside({
  at,
  open,
  close,
  name,
  children,
}: {
  // The line the window stands under.
  at: RefObject<Element | null>;
  open: boolean;
  close: () => void;
  name: string;
  children: ReactNode;
}) {
  const opener = useRef<HTMLElement | null>(null);
  return (
    <Popover open={open} onOpenChange={(next) => !next && close()}>
      <PopoverAnchor virtualRef={at as RefObject<Element>} />
      <PopoverContent
        align="start"
        sideOffset={8}
        aria-label={name}
        className="max-h-(--radix-popover-content-available-height) w-110 max-w-[calc(100vw-2rem)] overflow-y-auto rounded-xl p-5"
        onOpenAutoFocus={() => {
          opener.current = document.activeElement as HTMLElement | null;
        }}
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          opener.current?.focus();
        }}
      >
        {children}
      </PopoverContent>
    </Popover>
  );
}
