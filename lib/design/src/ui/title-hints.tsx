"use client";

import * as React from "react";

import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "./tooltip";

// The browser's own wait before it shows a title.
const WAIT = 500;

type Held = { element: Element; title: string; labelled: boolean };
type At = { text: string; box: DOMRect };

/**
 * Draws every `title` under the document as this library's tooltip, in
 * place of the browser's own box. Mounted once by each app. The attribute
 * is taken off while the pointer or the focus is on the element and put
 * back afterwards, and names the element by `aria-label` meanwhile where
 * nothing else does.
 */
export function TitleHints() {
  const [at, setAt] = React.useState<At>();
  React.useEffect(() => {
    let held: Held | undefined;
    let timer: number | undefined;
    const release = () => {
      window.clearTimeout(timer);
      setAt(undefined);
      if (!held) return;
      const { element, title, labelled } = held;
      // A redraw may have set a newer one.
      if (!element.hasAttribute("title")) element.setAttribute("title", title);
      if (labelled) element.removeAttribute("aria-label");
      held = undefined;
    };
    const take = (event: Event) => {
      const target = event.target instanceof Element ? event.target : null;
      if (held && target && held.element.contains(target)) return;
      release();
      const element = target?.closest("[title]");
      const title = element?.getAttribute("title");
      // A frame's title is its name, and no hover shows it.
      if (!element || !title || element.tagName === "IFRAME") return;
      const labelled =
        !element.hasAttribute("aria-label") &&
        !element.hasAttribute("aria-labelledby") &&
        !element.textContent?.trim();
      if (labelled) element.setAttribute("aria-label", title);
      element.removeAttribute("title");
      held = { element, title, labelled };
      timer = window.setTimeout(() => {
        if (element.isConnected) {
          setAt({ text: title, box: element.getBoundingClientRect() });
        }
      }, WAIT);
    };
    // Pressing or scrolling puts the hint away; the title stays off
    // until the element is left, or the browser's box would come back.
    const hide = () => {
      window.clearTimeout(timer);
      setAt(undefined);
    };
    const out = (event: PointerEvent | FocusEvent) => {
      const to = event.relatedTarget;
      if (held && !(to instanceof Node && held.element.contains(to))) release();
    };
    document.addEventListener("pointerover", take);
    document.addEventListener("focusin", take);
    document.addEventListener("pointerout", out);
    document.addEventListener("focusout", out);
    document.addEventListener("pointerdown", hide, true);
    document.addEventListener("keydown", hide, true);
    document.addEventListener("scroll", hide, true);
    return () => {
      release();
      document.removeEventListener("pointerover", take);
      document.removeEventListener("focusin", take);
      document.removeEventListener("pointerout", out);
      document.removeEventListener("focusout", out);
      document.removeEventListener("pointerdown", hide, true);
      document.removeEventListener("keydown", hide, true);
      document.removeEventListener("scroll", hide, true);
    };
  }, []);
  if (!at) return null;
  const { x, y, width, height } = at.box;
  return (
    <TooltipProvider>
      <Tooltip open>
        <TooltipTrigger asChild>
          <span
            aria-hidden
            className="pointer-events-none fixed"
            style={{ left: x, top: y, width, height }}
          />
        </TooltipTrigger>
        <TooltipContent>{at.text}</TooltipContent>
      </Tooltip>
    </TooltipProvider>
  );
}
