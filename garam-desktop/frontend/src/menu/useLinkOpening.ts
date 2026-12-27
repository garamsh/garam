import { useEffect, useRef } from "react";

import type { SeatLink } from "../../bindings/github.com/garamsh/garam/garam-desktop/internal/app";
import type { Core } from "../core/place";

// How often a held address looks again whether the screen is free.
const LOOK_MS = 500;

// How long an address is held. Past it the person has moved on, and a
// screen that changes by itself would surprise them.
const HOLD_MS = 5 * 60_000;

// An editor the person is writing in: it saves as it goes, so it holds
// them only while the caret is in it.
const writing = () =>
  !!document.activeElement?.closest(
    '[contenteditable]:not([contenteditable="false"])',
  );

// A garam:// address moves the screen, and any web page can open one
// (ADR-0426). So it waits while moving would lose what the person is
// doing: while the screen says it is busy, while a dialog is open, while
// a field they typed into still holds it and while the caret is in an
// editor. One held for [HOLD_MS] is dropped.
export function useLinkOpening(
  core: Pick<Core, "onLinkOpened" | "takeLink">,
  busy: boolean,
  open: (link: SeatLink) => void,
) {
  const now = useRef({ busy, open });
  useEffect(() => {
    now.current = { busy, open };
  });
  const { onLinkOpened, takeLink } = core;
  useEffect(() => {
    const typed = new Set<HTMLInputElement | HTMLTextAreaElement>();
    const note = ({ target }: Event) => {
      // A box ticked holds nothing that was written.
      if (
        target instanceof HTMLInputElement &&
        (target.type === "checkbox" || target.type === "radio")
      )
        return;
      if (
        target instanceof HTMLInputElement ||
        target instanceof HTMLTextAreaElement
      )
        typed.add(target);
    };
    const typing = () => {
      for (const field of typed)
        if (!field.isConnected || !field.value) typed.delete(field);
      return typed.size > 0;
    };
    let waiting: ReturnType<typeof setInterval> | undefined;
    let until = 0;
    // The last address opened, which alone is shown.
    let held: SeatLink;
    const drop = () => {
      clearInterval(waiting);
      waiting = undefined;
    };
    const tryOpen = () => {
      if (Date.now() >= until) return drop();
      if (
        now.current.busy ||
        typing() ||
        writing() ||
        document.querySelector('[role="dialog"], [role="alertdialog"]')
      )
        return;
      drop();
      now.current.open(held);
    };
    const take = () =>
      takeLink().then(
        (link) => {
          if (!link) return;
          held = link;
          until = Date.now() + HOLD_MS;
          waiting ??= setInterval(tryOpen, LOOK_MS);
          tryOpen();
        },
        () => {},
      );
    document.addEventListener("input", note, true);
    const off = onLinkOpened(() => void take());
    void take();
    return () => {
      off();
      document.removeEventListener("input", note, true);
      clearInterval(waiting);
    };
  }, [onLinkOpened, takeLink]);
}
