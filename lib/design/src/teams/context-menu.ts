import type { MouseEvent } from "react";

// A right click on what has a ⋯ opens that same menu, so the two never
// differ. The ⋯ is the one marked `data-more` inside the thing clicked,
// or inside `within`: the first that is drawn at this width.
export function openMore(
  event: MouseEvent<HTMLElement>,
  within: Element | null = event.currentTarget,
) {
  const more = [
    ...(within?.querySelectorAll<HTMLElement>("[data-more]") ?? []),
  ].find((one) => one.checkVisibility?.() ?? true);
  if (!more) return;
  event.preventDefault();
  if (more.getAttribute("aria-expanded") === "true") return;
  // The menu's trigger opens on a key, and then holds the focus.
  more.dispatchEvent(
    new KeyboardEvent("keydown", { key: "Enter", bubbles: true }),
  );
}
