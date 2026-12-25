import { useEffect, useRef } from "react";

import type { Core } from "./place";

// How often a held address looks again whether the screen is free.
const LOOK_MS = 500;

// A garam:// address moves the screen, and any web page can open one
// (ADR-0426). So it waits while moving would lose what the person is
// doing: while the screen says it is busy, while a dialog is open, and
// while a field they typed into still holds it.
export function useLinkOpening(
  core: Pick<Core, "onLinkOpened" | "takeLink">,
  busy: boolean,
  open: () => void,
) {
  const now = useRef({ busy, open });
  useEffect(() => {
    now.current = { busy, open };
  });
  const { onLinkOpened, takeLink } = core;
  useEffect(() => {
    const typed = new Set<HTMLInputElement | HTMLTextAreaElement>();
    const note = ({ target }: Event) => {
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
    const tryOpen = () => {
      if (
        now.current.busy ||
        typing() ||
        document.querySelector('[role="dialog"], [role="alertdialog"]')
      )
        return;
      clearInterval(waiting);
      waiting = undefined;
      now.current.open();
    };
    const take = () =>
      takeLink().then(
        (link) => {
          if (!link) return;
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
