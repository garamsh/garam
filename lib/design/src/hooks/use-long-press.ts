import { type MouseEvent, type PointerEvent, useEffect, useRef } from "react";

import { openMore } from "../teams/context-menu";

// How long a finger is held before it opens the menu, and how far it
// may drift meanwhile.
const HOLD_MS = 500;
const DRIFT = 10;

// A right click and a long press both open the menu of the ⋯ inside
// what they are put on. Some browsers answer a long press with a right
// click of their own and some with nothing, so the hold is timed here.
export function useLongPress() {
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  const from = useRef({ x: 0, y: 0 });
  // The click that ends a hold opens nothing.
  const held = useRef(false);
  const stop = () => clearTimeout(timer.current);
  useEffect(() => stop, []);

  return {
    onContextMenu: (event: MouseEvent<HTMLElement>) => {
      stop();
      openMore(event);
    },
    onPointerDown: (event: PointerEvent<HTMLElement>) => {
      held.current = false;
      if (event.pointerType !== "touch") return;
      const target = event.currentTarget;
      from.current = { x: event.clientX, y: event.clientY };
      stop();
      timer.current = setTimeout(() => {
        if (!target.querySelector("[data-more]")) return;
        held.current = true;
        openMore({
          currentTarget: target,
          preventDefault: () => {},
        } as MouseEvent<HTMLElement>);
      }, HOLD_MS);
    },
    onPointerMove: (event: PointerEvent<HTMLElement>) => {
      const { x, y } = from.current;
      if (Math.hypot(event.clientX - x, event.clientY - y) > DRIFT) stop();
    },
    onPointerUp: stop,
    onPointerCancel: stop,
    onClickCapture: (event: MouseEvent<HTMLElement>) => {
      if (!held.current) return;
      held.current = false;
      event.preventDefault();
      event.stopPropagation();
    },
  };
}
