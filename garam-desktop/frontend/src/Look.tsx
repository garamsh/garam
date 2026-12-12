import { useState } from "react";

import { chooseTheme, storedTheme, type ThemePreference } from "./theme";

const CHOICES: [ThemePreference, string][] = [
  ["system", "System"],
  ["light", "Light"],
  ["dark", "Dark"],
];

// How the app looks: its colour scheme, kept on this PC.
export function Look() {
  const [theme, setTheme] = useState(storedTheme);
  return (
    <section aria-label="Look" className="flex flex-col gap-4 pt-2">
      <h1 className="text-2xl font-bold tracking-tight">Look</h1>
      <fieldset className="flex flex-col gap-2 text-sm">
        <legend className="mb-1 text-sm font-semibold">Theme</legend>
        {CHOICES.map(([value, label]) => (
          <label key={value} className="flex items-center gap-2">
            <input
              type="radio"
              name="theme"
              checked={theme === value}
              onChange={() => {
                setTheme(value);
                chooseTheme(value);
              }}
              className="accent-primary"
            />
            {label}
          </label>
        ))}
      </fieldset>
    </section>
  );
}
