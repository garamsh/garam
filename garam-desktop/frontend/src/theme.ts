import {
  applyTheme,
  parseThemePreference,
  THEME_STORAGE_KEY,
  type ThemePreference,
} from "@garam/design/lib/theme";

export type { ThemePreference };

// The colour scheme the person chose, kept on this PC; system where
// none was chosen or the store refuses.
export function storedTheme(): ThemePreference {
  try {
    return parseThemePreference(window.localStorage.getItem(THEME_STORAGE_KEY));
  } catch {
    return "system";
  }
}

// chooseTheme keeps the choice and puts it on the page at once.
export function chooseTheme(preference: ThemePreference): void {
  try {
    window.localStorage.setItem(THEME_STORAGE_KEY, preference);
  } catch {
    // The choice still applies until the app closes.
  }
  applyTheme(preference);
}

// followSystemTheme sets the theme class the tokens key on from the
// stored choice, and sets it again whenever the desktop's colour scheme
// changes.
export function followSystemTheme(): void {
  const apply = () => applyTheme(storedTheme());
  apply();
  window
    .matchMedia("(prefers-color-scheme: dark)")
    .addEventListener("change", apply);
}
