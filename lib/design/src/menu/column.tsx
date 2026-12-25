"use client";

import { type ReactNode, useSyncExternalStore } from "react";

import { cn } from "../lib/utils";
import { useEnv } from "./env";

// The column's width in pixels: what it opens at, and how far a person
// may take it either way.
export const MENU_WIDTH = { start: 300, least: 240, most: 480, step: 16 };

// Where this device keeps the width a person chose.
const KEY = "garam.menu.width";

const listeners = new Set<() => void>();
// The width of a drag, or of a device that lets nothing be kept.
let unkept: number | undefined;

function within(width: number): number {
  return Math.min(MENU_WIDTH.most, Math.max(MENU_WIDTH.least, width));
}

function read(): number {
  if (unkept !== undefined) return unkept;
  try {
    const kept = Number(window.localStorage.getItem(KEY));
    return kept ? within(kept) : MENU_WIDTH.start;
  } catch {
    return MENU_WIDTH.start;
  }
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  window.addEventListener("storage", listener);
  return () => {
    listeners.delete(listener);
    window.removeEventListener("storage", listener);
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

// The column the menu stands in beside a page. Its right edge is dragged
// to widen it, moved with the arrows, and pressed twice to put it back.
export function MenuColumn({
  label,
  className,
  children,
}: {
  // What the column is, where the app names it.
  label?: string;
  className?: string;
  children: ReactNode;
}) {
  const { t } = useEnv();
  const width = useSyncExternalStore(subscribe, read, () => MENU_WIDTH.start);

  const drag = (event: React.PointerEvent<HTMLDivElement>) => {
    if (event.button !== 0) return;
    event.preventDefault();
    const edge = event.currentTarget;
    const from = event.clientX;
    const at = width;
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
      // A press that moved nothing changes nothing.
      if (to !== at) keep(to);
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
      End: MENU_WIDTH.most,
      Enter: MENU_WIDTH.start,
    }[event.key];
    if (to === undefined) return;
    event.preventDefault();
    keep(within(to));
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
      style={{ width }}
    >
      {children}
      <div
        role="separator"
        tabIndex={0}
        aria-orientation="vertical"
        aria-label={t("shell.resizeMenu")}
        aria-valuemin={MENU_WIDTH.least}
        aria-valuemax={MENU_WIDTH.most}
        aria-valuenow={width}
        onPointerDown={drag}
        onDoubleClick={() => keep(MENU_WIDTH.start)}
        onKeyDown={key}
        className="absolute inset-y-0 -right-1 z-20 w-2 cursor-col-resize touch-none outline-none after:absolute after:inset-y-0 after:left-1/2 after:w-0.5 after:-translate-x-1/2 hover:after:bg-sidebar-border focus-visible:after:bg-sidebar-ring"
      />
    </Column>
  );
}
