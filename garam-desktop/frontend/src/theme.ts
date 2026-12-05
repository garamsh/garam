import { applyTheme } from "@garam/design/lib/theme";

// followSystemTheme sets the theme class the tokens key on, and sets it
// again whenever the desktop's colour scheme changes.
export function followSystemTheme(): void {
  const apply = () => applyTheme("system");
  apply();
  window
    .matchMedia("(prefers-color-scheme: dark)")
    .addEventListener("change", apply);
}
