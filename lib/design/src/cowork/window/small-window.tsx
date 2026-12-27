import { XIcon } from "lucide-react";
import { Dialog } from "radix-ui";
import { type ReactNode, useCallback, useState } from "react";

import { Button } from "../../ui/button";
import { useIsMobile } from "../../hooks/use-mobile";
import { cn } from "../../lib/class-names";
import { holdFocus } from "../editor/caret";
import { useT } from "../env/env";
import { placeWindow } from "./place";

// What a window was opened from: a line, a button or some words.
export interface Opener {
  // The element that was pressed, or that holds the words.
  element: HTMLElement;
  // The words, where it was opened from some and not the whole element.
  words?: Pick<Range, "getBoundingClientRect">;
  // What takes the focus when the window closes, where the element
  // cannot.
  back?: HTMLElement;
}

const isComposing = (e: KeyboardEvent) => e.isComposing || e.keyCode === 229;

// The small window something in a page opens in: a task, a conversation.
// It stands in the empty space beside the page's column, or under what
// was pressed, and leaves the page as it is: nothing is dimmed or moved
// and the page is still written in. On a narrow screen it fills the
// screen. A press outside it or Escape closes it, and the focus goes
// back to where it was opened from. It is open for as long as it is
// mounted.
export function SmallWindow({
  label,
  opener,
  close,
  children,
}: {
  // What a screen reader calls it.
  label: string;
  opener: Opener;
  close: () => void;
  children: ReactNode;
}) {
  const { t } = useT();
  const fills = useIsMobile();
  const [restoreFocus] = useState(() =>
    holdFocus(() => opener.back ?? opener.element),
  );

  const { element, words } = opener;
  // Puts the window in its place once it is drawn, a turn after this
  // part is, and again whenever something moves.
  const stand = useCallback(
    (node: HTMLDivElement | null) => {
      if (!node || fills) return;
      const place = () => {
        // Another writer may take the line away while the window is open:
        // it then stays where it was.
        if (!element.isConnected) return;
        const pressed = (words ?? element).getBoundingClientRect();
        const column = element.closest("article") ?? element;
        const at = placeWindow(
          pressed,
          column.getBoundingClientRect(),
          // Its whole height, and not what a limit set before leaves.
          {
            width: node.offsetWidth,
            height: node.scrollHeight + node.offsetHeight - node.clientHeight,
          },
          { width: innerWidth, height: innerHeight },
        );
        node.style.left = `${at.left}px`;
        node.style.top = `${at.top}px`;
        node.style.maxHeight = `${at.maxHeight}px`;
      };
      place();
      const sizes = new ResizeObserver(place);
      sizes.observe(node);
      for (const child of node.children) sizes.observe(child);
      const page = element.closest("article");
      if (page) sizes.observe(page);
      addEventListener("resize", place);
      addEventListener("scroll", place, true);
      return () => {
        sizes.disconnect();
        removeEventListener("resize", place);
        removeEventListener("scroll", place, true);
        node.removeAttribute("style");
      };
    },
    [element, words, fills],
  );

  return (
    <Dialog.Root open modal={false} onOpenChange={(on) => !on && close()}>
      <Dialog.Portal>
        <Dialog.Content
          ref={stand}
          aria-describedby={undefined}
          onEscapeKeyDown={(e) => {
            const from = e.target instanceof Element ? e.target : null;
            // Escape first ends a character being composed, or the list
            // open under the box being written in.
            if (
              isComposing(e) ||
              from?.closest(
                "[role=combobox][aria-expanded=true], [data-list-open]",
              )
            )
              e.preventDefault();
          }}
          // The page beside it is written in while it is open, from the
          // keyboard too: only a press closes it.
          onFocusOutside={(e) => e.preventDefault()}
          onPointerDownOutside={(e) => {
            // What opened it decides what another press on it does.
            const at = e.target instanceof Node ? e.target : null;
            if (!words && element.contains(at)) e.preventDefault();
          }}
          onCloseAutoFocus={(e) => {
            e.preventDefault();
            // A press that put the focus elsewhere keeps it there.
            const now = document.activeElement;
            const window = e.currentTarget;
            if (
              !now ||
              now === document.body ||
              (window instanceof Node && window.contains(now))
            )
              restoreFocus();
          }}
          className={cn(
            "fixed z-50 overflow-y-auto overscroll-contain bg-card text-sm text-card-foreground outline-none",
            fills
              ? "inset-0 p-4"
              : "w-93 max-w-[calc(100vw-2rem)] rounded-2xl border border-edge p-4 shadow-lg",
          )}
        >
          <div className="flex flex-col gap-3">
            <Dialog.Title className="sr-only">{label}</Dialog.Title>
            {fills && (
              <Dialog.Close asChild>
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label={t("close")}
                  className="self-end touch:size-11"
                >
                  <XIcon />
                </Button>
              </Dialog.Close>
            )}
            {children}
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
