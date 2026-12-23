import type { MouseEvent } from "react";

// A right click on what has a ⋯ opens that same menu, so the two never
// differ. The ⋯ is the one marked `data-more` inside the thing clicked.
export function openMore(event: MouseEvent<HTMLElement>) {
  const more = event.currentTarget.querySelector<HTMLElement>("[data-more]");
  if (!more) return;
  event.preventDefault();
  if (more.getAttribute("aria-expanded") === "true") return;
  // The menu's trigger opens on a key, and then holds the focus.
  more.dispatchEvent(
    new KeyboardEvent("keydown", { key: "Enter", bubbles: true }),
  );
}
