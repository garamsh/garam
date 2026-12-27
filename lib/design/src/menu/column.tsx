"use client";

import { type ReactNode, useEffect, useSyncExternalStore } from "react";

import { cn } from "../lib/class-names";
import { useEnv } from "./env";
import { MENU_WIDTH, MENU_WIDTH_COOKIE, menuWidth } from "./width";

export { MENU_WIDTH, MENU_WIDTH_COOKIE, menuWidth };

// Where this device keeps the width a person chose.
const KEY = "garam.menu.width";

const listeners = new Set<() => void>();
// The width of a drag, or of a device that lets nothing be kept.
let unkept: number | undefined;

// The widest the column may be in this window: it leaves the page at
// least half.
function widest(): number {
  const half = Math.floor(window.innerWidth / 2);
  return Math.max(MENU_WIDTH.least, Math.min(MENU_WIDTH.most, half));
}

function within(width: number): number {
  return Math.min(widest(), Math.max(MENU_WIDTH.least, width));
}

// The width chosen, which a narrow window shows less of and keeps.
function chosen(): number {
  if (unkept !== undefined) return unkept;
  try {
    return menuWidth(window.localStorage.getItem(KEY));
  } catch {
    return MENU_WIDTH.start;
  }
}

function shown(): number {
  return Math.min(chosen(), widest());
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  window.addEventListener("storage", listener);
  window.addEventListener("resize", listener);
  return () => {
    listeners.delete(listener);
    window.removeEventListener("storage", listener);
    window.removeEventListener("resize", listener);
  };
}

function draw(width: number | undefined) {
  unkept = width;
  for (const listener of listeners) listener();
}

// Keeps the width; the width the column opens at needs no keeping.
function keep(width: number) {
  try {
    if (width === MENU_WIDTH.start) window.localStorage.removeItem(KEY);
    else window.localStorage.setItem(KEY, String(width));
    draw(undefined);
  } catch {
    draw(width);
  }
}

// The width the column is drawn at, for what is laid out beside it.
// `served` is what a server drew it at.
export function useMenuWidth(served: number = MENU_WIDTH.start): number {
  return useSyncExternalStore(subscribe, shown, () => served);
}

// The column the menu stands in beside a page. Its right edge is dragged
// to widen it, moved with the arrows, and pressed twice to put it back.
export function MenuColumn({
  label,
  className,
  served,
  children,
}: {
  // The width a server read from the cookie and draws the column at.
  served?: number;
  // What the column is, where the app names it.
  label?: string;
  className?: string;
  children: ReactNode;
}) {
  const { t } = useEnv();
  const width = useMenuWidth(served);
  const most = useSyncExternalStore(subscribe, widest, () => MENU_WIDTH.most);
  // What a server draws at follows the width chosen here.
  useEffect(() => {
    const kept = chosen();
    const age = kept === MENU_WIDTH.start ? 0 : 60 * 60 * 24 * 365;
    document.cookie = `${MENU_WIDTH_COOKIE}=${kept}; path=/; max-age=${age}; samesite=lax`;
  }, [width]);

  const drag = (event: React.PointerEvent<HTMLDivElement>) => {
    if (event.button !== 0) return;
    event.preventDefault();
    const edge = event.currentTarget;
    const from = event.clientX;
    const at = width;
    const before = unkept;
    let to = at;
    edge.setPointerCapture?.(event.pointerId);
    const move = (next: PointerEvent) => {
      to = within(at + next.clientX - from);
      draw(to);
    };
    const end = () => {
      edge.removeEventListener("pointermove", move);
      edge.removeEventListener("lostpointercapture", end);
      edge.removeEventListener("pointerup", end);
      // A drag that ends where it began changes nothing.
      if (to !== at) keep(to);
      else draw(before);
    };
    edge.addEventListener("pointermove", move);
    edge.addEventListener("lostpointercapture", end);
    edge.addEventListener("pointerup", end);
  };

  const key = (event: React.KeyboardEvent) => {
    const to = {
      ArrowLeft: width - MENU_WIDTH.step,
      ArrowRight: width + MENU_WIDTH.step,
      Home: MENU_WIDTH.least,
      End: most,
      Enter: MENU_WIDTH.start,
    }[event.key];
    if (to === undefined) return;
    event.preventDefault();
    // A step that moves nothing leaves the chosen width as it is.
    if (within(to) !== width) keep(within(to));
  };

  // A column the app names is a landmark of its own.
  const Column = label ? "aside" : "div";
  return (
    <Column
      aria-label={label}
      className={cn(
        "relative flex shrink-0 flex-col border-r border-sidebar-border bg-sidebar text-sidebar-foreground",
        className,
      )}
      // The server knows no window, so the half is held here too.
      style={{ width, maxWidth: `max(${MENU_WIDTH.least}px, 50vw)` }}
    >
      {children}
      <div
        role="separator"
        tabIndex={0}
        aria-orientation="vertical"
        aria-label={t("shell.resizeMenu")}
        aria-valuemin={MENU_WIDTH.least}
        aria-valuemax={most}
        aria-valuenow={width}
        onPointerDown={drag}
        onDoubleClick={() => keep(MENU_WIDTH.start)}
        onKeyDown={key}
        // Inside the column: over the screen beside it, a sliver of it
        // was seen left undrawn.
        className="absolute inset-y-0 right-0 z-20 w-1 cursor-col-resize touch-none outline-none focus-visible:ring-0 after:absolute after:inset-y-0 after:right-0 after:w-0.5 hover:after:bg-sidebar-border focus-visible:after:bg-sidebar-ring"
      />
    </Column>
  );
}
