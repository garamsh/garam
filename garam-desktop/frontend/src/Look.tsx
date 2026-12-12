import { useState } from "react";

import { type Language, useLanguage, useT } from "./i18n";
import { message } from "./message";
import type { Word } from "./messages.en";
import { chooseTheme, storedTheme, type ThemePreference } from "./theme";

const CHOICES: [ThemePreference, Word][] = [
  ["system", "look.system"],
  ["light", "look.light"],
  ["dark", "look.dark"],
];

// The languages are named in their own, so a person who cannot read the
// current one can still find theirs.
const LANGUAGES: Language[] = ["system", "en", "ko"];
const OWN_NAME = { en: "English", ko: "한국어" };

// How the app looks and what language it speaks: the colour scheme is
// kept on this PC, the language with the account.
export function Look() {
  const t = useT();
  const { language, choose } = useLanguage();
  const [theme, setTheme] = useState(storedTheme);
  const [failure, setFailure] = useState<string>();
  return (
    <section
      aria-label={t("settings.look")}
      className="flex flex-col gap-4 pt-2"
    >
      <h1 className="text-2xl font-bold tracking-tight">
        {t("settings.look")}
      </h1>
      <fieldset className="flex flex-col gap-2 text-sm">
        <legend className="mb-1 text-sm font-semibold">
          {t("look.theme")}
        </legend>
        {CHOICES.map(([value, word]) => (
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
            {t(word)}
          </label>
        ))}
      </fieldset>
      <fieldset className="flex flex-col gap-2 text-sm">
        <legend className="mb-1 text-sm font-semibold">
          {t("look.language")}
        </legend>
        {LANGUAGES.map((value) => (
          <label key={value} className="flex items-center gap-2">
            <input
              type="radio"
              name="language"
              checked={language === value}
              onChange={() => {
                setFailure(undefined);
                choose(value).catch((error) =>
                  setFailure(
                    t("look.languageFailed", { reason: message(error) }),
                  ),
                );
              }}
              className="accent-primary"
            />
            {value === "system" ? t("look.languageSystem") : OWN_NAME[value]}
          </label>
        ))}
        <p className="text-xs text-muted-foreground">
          {t("look.languageKept")}
        </p>
      </fieldset>
      {failure && (
        <p role="alert" className="text-xs text-danger">
          {failure}
        </p>
      )}
    </section>
  );
}
